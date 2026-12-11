<?php

declare(strict_types=1);

/**
 * @copyright Copyright (c) 2022 Varun Patil <radialapps@gmail.com>
 * @author Varun Patil <radialapps@gmail.com>
 * @license AGPL-3.0-or-later
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as
 * published by the Free Software Foundation, either version 3 of the
 * License, or (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

namespace OCA\Memories\Controller;

use OCA\Memories\AppInfo\Application;
use OCA\Memories\Db\FsManager;
use OCA\Memories\Db\TimelineQuery;
use OCA\Memories\Exceptions;
use OCA\Memories\Exif;
use OCA\Memories\HttpResponseException;
use OCA\Memories\Service\BinExt;
use OCA\Memories\Service\ServiceManager;
use OCA\Memories\Service\VodBridge;
use OCA\Memories\Settings\SystemConfig;
use OCA\Memories\Util;
use OCP\AppFramework\ApiController;
use OCP\AppFramework\Http;
use OCP\AppFramework\Http\Attribute\NoAdminRequired;
use OCP\AppFramework\Http\Attribute\NoCSRFRequired;
use OCP\AppFramework\Http\Attribute\PublicPage;
use OCP\AppFramework\Http\DataDisplayResponse;
use OCP\AppFramework\Http\JSONResponse;
use OCP\AppFramework\Http\RedirectResponse;
use OCP\Files\File;
use OCP\Http\Client\IClientService;
use OCP\IRequest;
use OCP\ISession;
use OCP\IURLGenerator;
use Psr\Log\LoggerInterface;

final class VideoController extends ApiController
{
    public function __construct(
        IRequest $request,
        protected LoggerInterface $logger,
        protected TimelineQuery $tq,
        protected FsManager $fs,
        protected IClientService $clientService,
        protected SystemConfig $systemConfig,
        protected BinExt $binExt,
        protected Exif $exif,
        protected ServiceManager $serviceManager,
        protected Util $util,
        protected IURLGenerator $urlGenerator,
        protected ISession $session,
        protected VodBridge $vodBridge,
    ) {
        parent::__construct(Application::APPNAME, $request);
    }

    /**
     * Transcode a video to HLS by proxy.
     */
    #[NoAdminRequired]
    #[PublicPage]
    #[NoCSRFRequired]
    public function transcode(string $client, int $fileid, string $profile): Http\Response
    {
        return $this->proxyUpstream($client, $fileid, $profile);
    }

    /**
     * Serve a storyboard VTT or sprite for timeline hover previews.
     */
    #[NoAdminRequired]
    #[PublicPage]
    #[NoCSRFRequired]
    public function storyboard(string $client, int $fileid, string $profile): Http\Response
    {
        return $this->util->guardEx(function () use ($client, $fileid, $profile) {
            if (1 !== preg_match('#^(storyboard\.vtt|storyboard-\d+\.jpg)$#', $profile)) {
                throw Exceptions::BadRequest('Invalid storyboard file');
            }

            return $this->proxyUpstream($client, $fileid, $profile);
        });
    }

    /**
     * Return the live video part of a Live Photo.
     */
    #[NoAdminRequired]
    #[PublicPage]
    #[NoCSRFRequired]
    public function livephoto(
        int $fileid,
        string $liveid = '',
        string $format = '',
        string $transcode = '',
    ): Http\Response {
        return $this->util->guardEx(function () use ($fileid, $liveid, $format, $transcode) {
            // Check file liveid
            if (!$liveid) {
                throw Exceptions::MissingParameter('liveid');
            }

            // go-vod might call back on this endpoint, allow service tokens.
            if ($token = $this->request->getHeader(ServiceManager::SERVICE_TOKEN_HEADER)) {
                $file = $this->serviceManager->getServiceTokenFile($token, $fileid);
            } else {
                $file = $this->fs->getUserFile($fileid);
            }

            /** @var ?File $liveFile separate live video file */
            $liveFile = null;

            // Check if the live video is stored in a separate file (Apple MOV)
            if (!str_starts_with($liveid, 'self__')) {
                $liveFile = $this->tq->getClosestLiveVideo($file);
                if (null === $liveFile) {
                    throw Exceptions::NotFound('live video file');
                }
            }

            // Transcode through go-vod: it fetches the full video back.
            if ($transcode && !$this->systemConfig->get('memories.vod.disable')) {
                if ($liveFile) {
                    return $this->proxyUpstream($transcode, $liveFile->getId(), 'max.mp4');
                }

                return $this->proxyUpstream($transcode, $fileid, 'livephoto.mp4', $liveid);
            }

            // Requested IPhoto object for the live video
            if ('json' === $format) {
                if (!$liveFile) {
                    throw Exceptions::BadRequest('Invalid format');
                }

                return new JSONResponse([
                    'fileid' => $liveFile->getId(),
                    'etag' => $liveFile->getEtag(),
                    'basename' => $liveFile->getName(),
                    'mimetype' => $liveFile->getMimeType(),
                ]);
            }

            if ($liveFile) {
                return new RedirectResponse($this->downloadUrl($liveFile->getId()));
            }

            // Video is inside the file
            $path = $file->getStorage()->getLocalFile($file->getInternalPath())
                ?: throw Exceptions::BadRequest('[Video] File path missing (self__*)');

            // Different manufacturers have different formats
            if ('self__trailer' === $liveid) {
                try { // Get trailer
                    $blob = $this->exif->getBinaryExifProp($path, '-trailer');
                } catch (\Exception) {
                    throw Exceptions::NotFound('file trailer');
                }
            } elseif (str_starts_with($liveid, 'self__exifbin=')) {
                $field = substr($liveid, \strlen('self__exifbin='));

                // Need explicit whitelisting here because this is user input
                if (!\in_array($field, ['EmbeddedVideoFile', 'MotionPhotoVideo'], true)) {
                    throw Exceptions::BadRequest('Invalid binary EXIF field');
                }

                try { // Get embedded video file
                    $blob = $this->exif->getBinaryExifProp($path, "-{$field}");
                } catch (\Exception) {
                    throw Exceptions::NotFound('Could not read binary EXIF field');
                }
            } elseif (str_starts_with($liveid, 'self__traileroffset=')) {
                // Remove prefix
                $offset = (int) substr($liveid, \strlen('self__traileroffset='));
                if ($offset <= 0) {
                    throw Exceptions::BadRequest('Invalid offset');
                }

                // Read file from offset to end
                $blob = file_get_contents($path, false, null, $offset);
            } else {
                throw Exceptions::BadRequest('Invalid liveid');
            }

            // Data not found
            if (!$blob) {
                throw Exceptions::NotFound('live video data');
            }

            // Make and send response
            $response = new DataDisplayResponse($blob, Http::STATUS_OK, []);
            $response->setHeaders([
                'Content-Type' => 'video/mp4',
                'Content-Disposition' => Util::getContentDisposition($file->getName().'.mp4', Util::DISPOSITION_ATTACHMENT),
            ]);
            $response->cacheFor(3600 * 24, false, false);

            return $response;
        });
    }

    /**
     * Serve go-vod file reads over a persistent dial-back connection.
     *
     * Authorized by a service token for the file. Only dials configured
     * go-vod servers, which only accept their own nonce.
     */
    #[PublicPage]
    #[NoCSRFRequired]
    public function bridge(int $fileid, string $nonce, string $server, int $ttl = 30): Http\Response
    {
        return $this->util->guardEx(function () use ($fileid, $nonce, $server, $ttl) {
            if ($this->systemConfig->get('memories.vod.disable')) {
                throw Exceptions::Forbidden('Transcoding disabled');
            }

            $this->serviceManager->verifyServiceToken(
                $this->request->getHeader(ServiceManager::SERVICE_TOKEN_HEADER),
                $fileid,
            );

            if (1 !== preg_match('/^[A-Z2-7]{26}$/', $nonce)) {
                throw Exceptions::BadRequest('Invalid nonce');
            }
            if (!\in_array($server, $this->binExt->getGoVodServers(), true)) {
                throw Exceptions::Forbidden('Unknown go-vod server');
            }

            // Release the session lock while serving
            try {
                $this->session->close();
            } catch (\Throwable) {
                // best effort; serving must not fail on this
            }

            // The worker TTL bounds this request instead
            @set_time_limit(0);

            $ttl = max(1, min($ttl, VodBridge::MAX_TTL));
            $reads = $this->vodBridge->serve($server, $nonce, $ttl);

            return new JSONResponse(['reads' => $reads]);
        });
    }

    private function proxyUpstream(string $client, int $fileid, string $profile, string $liveid = ''): Http\Response
    {
        return $this->util->guardEx(function () use ($client, $fileid, $profile, $liveid) {
            // Make sure transcoding is enabled
            if ($this->systemConfig->get('memories.vod.disable')) {
                throw Exceptions::Forbidden('Transcoding disabled');
            }

            // Check client identifier is 8 characters or more
            if (!preg_match('/^[0-9a-fA-F]{8,128}$/', $client)) {
                throw Exceptions::MissingParameter('client (invalid)');
            }

            // Read the policy epoch before resolving access. A concurrent invalidation
            // then prevents Go-VOD from turning an obsolete decision into a grant.
            $playbackHeaders = $this->playbackIssuanceHeaders($client, $profile, $liveid);

            // Resolve permissions once. Authorized files that are ineligible
            // for a grant still continue through the ordinary proxy.
            if ($playbackHeaders) {
                [$file, $canDelegate] = $this->fs->getFileForPlaybackGrant($fileid);
                $expires = $canDelegate ? $this->playbackAuthenticationExpiry() : null;
                if (null === $expires) {
                    $playbackHeaders = [];
                } elseif ($expires > 0) {
                    $playbackHeaders['X-Memories-Playback-Expires'] = (string) $expires;
                }
            } else {
                $file = $this->fs->getUserFile($fileid);
            }
            // Bind the manager and any new grant to the authorized file revision.
            $etag = $file->getEtag();

            return $this->util->guardExDirect(function (Http\IOutput $out) use ($client, $fileid, $profile, $etag, $liveid, $playbackHeaders): void {
                try {
                    $status = $this->getUpstream(
                        out: $out,
                        client: $client,
                        fileid: $fileid,
                        profile: $profile,
                        etag: $etag,
                        liveid: $liveid,
                        playbackHeaders: $playbackHeaders,
                    );
                    if (303 === $status) {
                        return; // redirect already sent
                    }
                    if (409 === $status || -1 === $status) {
                        // Just a conflict (transcoding process changed)
                        $response = new JSONResponse(['message' => 'Conflict'], Http::STATUS_CONFLICT);

                        throw new HttpResponseException($response);
                    }
                    if (200 !== $status) {
                        throw new \Exception("Transcoder returned {$status}");
                    }
                } catch (\Exception $e) {
                    if ($e instanceof HttpResponseException && Http::STATUS_CONFLICT === $e->response->getStatus()) {
                        throw $e; // Logging this is noise
                    }

                    // We cannot show this error in the user interface, so log it
                    $this->logger->error('Transcode failed: '.$e->getMessage(), ['app' => 'memories']);

                    throw $e;
                }
            });
        });
    }

    /**
     * Return the authentication deadline, zero to use the default grant lifetime,
     * or null when the session cannot be delegated.
     */
    private function playbackAuthenticationExpiry(): ?int
    {
        // The file resolver and grant eligibility already checked public shares.
        if (null !== $this->request->getParam('token')) {
            return 0;
        }

        try {
            $id = $this->session->get('app_password');
            // Ask Nextcloud for the token actually associated with the session.
            // An Authorization header alone does not establish how it logged in.
            $provider = \OCP\Server::get(\OCP\Authentication\Token\IProvider::class);
            $token = $provider->getToken(\is_string($id) ? $id : $this->session->getId());

            return $token instanceof \OC\Authentication\Token\PublicKeyToken ? ($token->getExpires() ?? 0) : null;
        } catch (\Exception) {
            return null;
        }
    }

    /**
     * Collect the private headers Go-VOD needs to issue a grant after the file access check.
     *
     * @return array<string, string> empty when the request must use ordinary playback
     */
    private function playbackIssuanceHeaders(string $client, string $profile, string $liveid): array
    {
        // Issue grants only for HLS media with a policy snapshot from request entry.
        $path = $this->systemConfig->get('memories.vod.playback_key_file');
        if ('' === $path || '' !== $liveid || 'index.m3u8' === $profile
            || !\defined('MEMORIES_PLAYBACK_REQUEST_POLICY')
            || (!str_ends_with($profile, '.m3u8') && !str_ends_with($profile, '.m4s'))) {
            return [];
        }

        if (!$this->systemConfig->get(SystemConfig::PLAYBACK_GRANTS)) {
            return [];
        }

        $key = trim((string) @file_get_contents($path));
        if (\strlen($key) < 32) {
            return [];
        }

        $headers = ['Authorization' => 'Bearer '.$key];

        try {
            $server = $this->binExt->getGoVodServer($client);
            $reply = $this->clientService->newClient()->get("http://{$server}/playback-control/epoch", [
                'headers' => $headers,
                'timeout' => 1,
                'allow_redirects' => false,
                'nextcloud' => ['allow_local_address' => true],
            ]);
            $epoch = (string) $reply->getBody();
            // Nextcloud may have loaded its user session before reaching this
            // controller. Use the snapshot captured before PHP bootstrapped to
            // reject grants across a concurrent change in permissions.
            if (200 === $reply->getStatusCode() && preg_match('/^[A-Za-z0-9_-]{43}$/D', $epoch)
                && hash_equals((string) \constant('MEMORIES_PLAYBACK_REQUEST_POLICY'), $reply->getHeader('X-Memories-Playback-Policy'))) {
                return $headers + ['X-Memories-Playback-Epoch' => $epoch];
            }
        } catch (\Exception) {
            // Continue through ordinary authenticated playback.
        }

        return [];
    }

    private function getUpstream(
        Http\IOutput $out,
        string $client,
        int $fileid,
        string $profile,
        string $etag,
        string $liveid,
        array $playbackHeaders,
    ): int {
        $this->binExt->ensureGoVod();

        $server = $this->binExt->getGoVodServer($client);
        $url = "http://{$server}/vod";

        $data = [
            'client' => $client,
            'fileid' => $fileid,
            'etag' => $etag,
            'serviceToken' => $this->serviceManager->mintServiceToken($fileid),
            'profile' => $profile,
            'goVodAddress' => $server,
            'query' => [
                'albums' => $this->request->getParam('albums'),
                'token' => $this->request->getParam('token'),
                'codecs' => $this->request->getParam('codecs'),
                'liveid' => $liveid,
            ],
            'config' => $this->binExt->goVodTConfig(),
        ];

        ignore_user_abort(true);

        try {
            $response = $this->clientService->newClient()->post($url, [
                'json' => $data,
                'headers' => [
                    'X-Go-Vod-Version' => BinExt::GOVOD_VER,
                ] + $playbackHeaders,
                // Keep the private issuer credential on this connection.
                ...($playbackHeaders ? ['allow_redirects' => false] : []),
                'stream' => true,
                'http_errors' => false,
                'timeout' => 0,
                'nextcloud' => ['allow_local_address' => true],
            ]);
        } catch (\Exception) {
            return 0;
        }

        $returnCode = $response->getStatusCode();

        if (204 === $returnCode && $response->getHeader('X-Go-Vod-Original')) {
            $out->setHeader('HTTP/1.1 303 See Other');
            $out->setHeader('Location: '.$this->downloadUrl($fileid));

            return 303;
        }

        if (200 === $returnCode) {
            // Scope the cookie to the stream and file directory shared by
            // the rendition playlist, initialization fragment, and segments.
            if ($playbackHeaders && preg_match('/^[A-Za-z0-9_-]{43}$/D', $grant = $response->getHeader('X-Memories-Playback-Grant'))) {
                $path = parse_url($this->request->getRequestUri(), PHP_URL_PATH);
                if (\is_string($path) && preg_match('#^(/[a-zA-Z0-9_./-]*/transcode/'.preg_quote($client, '#').'/'.$fileid.'/)[a-zA-Z0-9_.-]+$#D', $path, $match)) {
                    setcookie('memories_playback', $grant, [
                        'path' => $match[1],
                        'expires' => (int) $response->getHeader('X-Memories-Playback-Expires'),
                        'secure' => true,
                        'httponly' => true,
                        'samesite' => 'Strict',
                    ]);
                }
            }
            foreach (['Content-Type', 'Content-Length'] as $name) {
                $value = $response->getHeader($name);
                if ('' !== $value) {
                    $out->setHeader("{$name}: {$value}");
                }
            }

            // Caching headers
            if (str_ends_with($profile, 'mp4') || str_ends_with($profile, '.vtt') || str_ends_with($profile, '.jpg')) {
                // cache full video and storyboards 24 hours
                $out->setHeader('Cache-Control: max-age=86400, public');
            } else {
                // no caching of segments
                $out->setHeader('Cache-Control: no-cache, no-store, must-revalidate');
            }

            $stream = $response->getBody();

            // On Safari with MP4, chunked transfer encoding is not supported
            // So we need to read the whole file into memory and send it.
            if (preg_match('/^((?!chrome|android).)*safari/i', $this->request->getHeader('User-Agent'))) {
                $body = \is_resource($stream) ? stream_get_contents($stream) : (string) $stream;
                if (false !== $body) {
                    $out->setHeader('Content-Length: '.\strlen($body)); // critical
                    $out->setOutput($body);
                }
            } elseif (\is_resource($stream)) {
                $out->setReadfile($stream);
            } else {
                $out->setOutput((string) $stream);
            }

            if (\is_resource($stream)) {
                fclose($stream);
            }
        }

        return $returnCode;
    }

    /**
     * Download URL for the file, preserving share context.
     */
    private function downloadUrl(int $fileid): string
    {
        return $this->urlGenerator->linkToRoute('memories.Download.one', [
            'fileid' => $fileid,
            'albums' => $this->request->getParam('albums'),
            'token' => $this->request->getParam('token'),
        ]);
    }
}
