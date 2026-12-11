<?php

declare(strict_types=1);

/**
 * @copyright Copyright (c) 2023 Varun Patil <radialapps@gmail.com>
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

namespace OCA\Memories\Db;

use OC\Files\Search\SearchBinaryOperator;
use OC\Files\Search\SearchComparison;
use OC\Files\Search\SearchQuery;
use OCA\Memories\ClustersBackend;
use OCA\Memories\Exceptions;
use OCA\Memories\Settings\SystemConfig;
use OCA\Memories\Util;
use OCP\AppFramework\PublicShareController;
use OCP\Files\File;
use OCP\Files\Folder;
use OCP\Files\IRootFolder;
use OCP\Files\Node;
use OCP\Files\NotFoundException;
use OCP\Files\Search\ISearchBinaryOperator;
use OCP\Files\Search\ISearchComparison;
use OCP\ICache;
use OCP\ICacheFactory;
use OCP\IRequest;
use OCP\ISession;
use OCP\IUser;
use OCP\IUserManager;
use OCP\IUserSession;
use OCP\Share\Exceptions\ShareNotFound;
use OCP\Share\IManager as ShareManager;
use OCP\Share\IShare;

final class FsManager
{
    private ICache $nomediaCache;

    public function __construct(
        private IUserSession $userSession,
        private IRootFolder $rootFolder,
        private AlbumsQuery $albumsQuery,
        private IRequest $request,
        private ShareManager $shareManager,
        private IUserManager $userManager,
        private ISession $session,
        private SystemConfig $systemConfig,
        ICacheFactory $cacheFactory,
    ) {
        $this->nomediaCache = $cacheFactory->createDistributed('memories:nomedia');
    }

    /**
     * Populate TimelineRoot object relevant to the request.
     *
     * @param TimelineRoot $root      Root object to populate (by reference)
     * @param bool         $recursive Whether to get the folders recursively
     * @param ?IUser       $user      User to populate for (default: current session user)
     * @param ?string[]    $paths     Explicit folder paths (default: request or timeline paths)
     */
    public function populateRoot(
        TimelineRoot &$root,
        bool $recursive = true,
        ?IUser $user = null,
        ?array $paths = null,
    ): TimelineRoot {
        $user ??= $this->userSession->getUser();

        // Albums have no folder
        if ($this->hasAlbumToken() && $this->systemConfig->albumsIsEnabled()) {
            if (null !== $user) {
                return $root;
            }
            if (($token = $this->getShareToken()) && $this->albumsQuery->getAlbumByLink($token)) {
                return $root;
            }
        }

        // Public shared folder
        if ($share = $this->getShareNode()) { // can throw
            if (!$share instanceof Folder) {
                throw new \Exception('Share is not a folder');
            }

            // Folder inside shared folder
            if ($path = $this->getRequestFolder()) {
                $sanitized = Util::sanitizePath($path);
                if (null === $sanitized) {
                    throw new \Exception("Invalid parameter path: {$path}");
                }

                // Get subnode from share
                try {
                    $share = $share->get($sanitized);
                } catch (NotFoundException $e) {
                    throw Exceptions::NotFound('Folder not found: '.$e->getMessage());
                }
            }

            // This internally checks if the node is a folder
            $root->addFolder($share);

            return $root;
        }

        // Anything else needs a user
        if (null === $user) {
            throw Exceptions::NotLoggedIn();
        }

        // Get UID and user's folder
        $uid = $user->getUID();
        $userFolder = $this->rootFolder->getUserFolder($uid);

        if (null === $paths) {
            /** @var string[] $paths List of paths to add to root */
            if ($path = $this->getRequestFolder()) {
                $paths = [$path];
            } else {
                $paths = $this->systemConfig->getTimelinePaths($uid);
            }
        }

        // Combined etag, for cache invalidation.
        // This is cheaper and more sensible than the root etag.
        // The only time this breaks down is if the user places a .nomedia
        // outside the timeline path; rely on expiration for that.
        $etag = $uid;

        try {
            foreach ($paths as $path) {
                if ($sanitized = Util::sanitizePath($path)) {
                    $node = $userFolder->get($sanitized);
                    $root->addFolder($node);
                    $etag .= $node->getEtag();
                } else {
                    throw new \Exception("invalid path {$path}");
                }
            }
        } catch (NotFoundException $e) {
            throw Exceptions::NotFound('Timeline root folder not found: '.$e->getMessage());
        }

        // Add shares or external stores inside the current folders
        // if this is a recursive query (e.g. timeline)
        if ($recursive) {
            $root->addMountPoints();

            // Exclude .nomedia folders
            //
            // This is needed to be done despite the exclusion in the CTE to account
            // for mount points inside folders with a .nomedia file. For example:
            //  /user/files/timeline-path/
            //     => subfolder1
            //        => photo1
            //     => subfolder2
            //        => .nomedia
            //        => external-mount   <-- this is a separate topFolder in the CTE
            //           => photo2        <-- this should be excluded, but CTE cannot find this
            $root->excludePaths($this->getNoMediaFolders($userFolder, hash('xxh3', $etag), $user));
        }

        return $root;
    }

    /**
     * Get list of folders with .nomedia file.
     *
     * @param Folder $root root folder
     * @param string $key  cache key
     * @param IUser  $user user to search as
     *
     * @return string[] List of paths
     */
    public function getNoMediaFolders(Folder $root, string $key, IUser $user): array
    {
        if (null !== ($paths = $this->nomediaCache->get($key))) {
            return $paths;
        }

        $comp = new SearchBinaryOperator(ISearchBinaryOperator::OPERATOR_OR, [
            new SearchComparison(ISearchComparison::COMPARE_EQUAL, 'name', '.nomedia'),
            new SearchComparison(ISearchComparison::COMPARE_EQUAL, 'name', '.nomemories'),
        ]);
        $search = $root->search(new SearchQuery($comp, 0, 0, [], $user));

        $paths = array_unique(array_map(static fn (Node $node) => \dirname($node->getPath()), $search));
        $this->nomediaCache->set($key, $paths, 60 * 60); // 1 hour

        return $paths;
    }

    /**
     * Get a file with ID for the current user.
     *
     * @throws \OCA\Memories\HttpResponseException
     */
    public function getUserFile(int $fileId): File
    {
        $file = $this->getUserFileOrNull($fileId);
        if (null === $file) {
            throw Exceptions::NotFoundFile($fileId);
        }

        return $file;
    }

    /**
     * Get a file with ID for the current user.
     */
    public function getUserFileOrNull(int $fileId): ?File
    {
        return $this->resolveUserFile($fileId)[0];
    }

    /**
     * Resolve the file with the ordinary playback permissions. Keep the access
     * source because an album can return someone else's Team Folder node.
     *
     * @return array{File, bool} file and whether its authorization can be delegated
     */
    public function getFileForPlaybackGrant(int $fileId): array
    {
        [$file, $viaAlbum] = $this->resolveUserFile($fileId);
        if (null === $file) {
            throw Exceptions::NotFoundFile($fileId);
        }

        return [$file, !$viaAlbum && $this->supportsPlaybackGrant($file)];
    }

    /**
     * Get a file with ID from user's folder.
     */
    public function getUserFolderFile(int $id): ?File
    {
        $user = $this->userSession->getUser();
        if (null === $user) {
            return null;
        }
        $userFolder = $this->rootFolder->getUserFolder($user->getUID());

        // No need to force permissions when reading
        // from the user's own folder. This includes shared
        // folders and files from other users.
        return $this->getOneFileFromFolder($userFolder, $id);
    }

    /**
     * Get a file with ID from an album.
     *
     * @param int $id FileID
     */
    public function getAlbumFile(int $id): ?File
    {
        $user = $this->userSession->getUser();
        if (null === $user) {
            return null;
        }
        $uid = $user->getUID();

        $owner = $this->albumsQuery->userHasFile($uid, $id);
        if (!$owner) {
            return null;
        }

        $folder = $this->rootFolder->getUserFolder($owner);

        // Album files are always read-only
        // Note that albums have lowest priority, so it means the
        // user doesn't have access to the file in their own folder.
        return $this->getOneFileFromFolder($folder, $id, \OCP\Constants::PERMISSION_READ);
    }

    /**
     * Get a file with ID from a public share.
     *
     * @param int $id FileID
     */
    public function getShareFile(int $id): ?File
    {
        try {
            // Album share
            if ($this->hasAlbumToken() && ($token = $this->getShareToken())) {
                $album = $this->albumsQuery->getAlbumByLink($token);
                if (null === $album) {
                    return null;
                }

                $owner = $this->albumsQuery->hasFile((int) $album['album_id'], $id);
                if (!$owner) {
                    return null;
                }

                $folder = $this->rootFolder->getUserFolder($owner);

                // Public albums are always read-only
                return $this->getOneFileFromFolder($folder, $id, \OCP\Constants::PERMISSION_READ);
            }

            // Folder share
            if ($share = $this->getShareNode()) {
                // Public shares may allow editing
                // Just use the same permissions as the share
                if ($share instanceof File) {
                    return $share->getId() === $id ? $share : null;
                }
                if ($share instanceof Folder) {
                    return $this->getOneFileFromFolder($share, $id, $share->getPermissions());
                }

                return null;
            }
        } catch (\Exception $e) {
        }

        return null;
    }

    public function getShareObject(): ?IShare
    {
        // Get token from request
        $token = $this->getShareToken();
        if (null === $token) {
            return null;
        }

        // Get share by token
        $share = null;

        // This might be invoked for public albums, in this case the token parameter
        // contains the collaborator_id of the album rather than a proper share token.
        //
        // Catch the ShareNotFound exception to enable further processing of the request.
        try {
            $share = $this->shareManager->getShareByToken($token);
        } catch (ShareNotFound $e) {
            return null;
        }
        if (!$this->validateShare($share)) {
            return null;
        }

        // Check if share is password protected
        if (!empty($password = $share->getPassword())) {
            if (!$this->isShareAuthenticated($token, $password)) {
                throw Exceptions::Forbidden('Share is password protected and user is not authenticated');
            }
        }

        return $share;
    }

    /**
     * Get the share node from the request.
     */
    public function getShareNode(): ?Node
    {
        $share = $this->getShareObject();
        if (null === $share) {
            return null;
        }

        // Get node from share
        $node = $share->getNode(); // throws exception if not found
        if (!$node->isReadable() || !$node->isShareable()) {
            throw new \Exception('Share not found or invalid');
        }

        // Force permissions from the share onto the node
        Util::forcePermissions($node, $share->getPermissions());

        return $node;
    }

    /**
     * Validate the permissions of the share.
     */
    public function validateShare(?IShare $share): bool
    {
        if (null === $share) {
            return false;
        }

        // Check if share read is allowed
        if (!($share->getPermissions() & \OCP\Constants::PERMISSION_READ)) {
            return false;
        }

        // If the owner is disabled no access to the link is granted
        $owner = $this->userManager->get($share->getShareOwner());
        if (null === $owner || !$owner->isEnabled()) {
            return false;
        }

        // If the initiator of the share is disabled no access is granted
        $initiator = $this->userManager->get($share->getSharedBy());
        if (null === $initiator || !$initiator->isEnabled()) {
            return false;
        }

        return $share->getNode()->isReadable() && $share->getNode()->isShareable();
    }

    /**
     * Check if the user is allowed to download a node.
     *
     * @param Node $node Node to check
     */
    public function canDownload(Node $node): bool
    {
        // Check if the file is readable
        if (!$node->isReadable()) {
            return false;
        }

        // Share-specific properties
        // https://github.com/nextcloud/server/blob/024f689c97beca74f64db8d25fe82dcb9ef8441d/apps/dav/lib/Connector/Sabre/Node.php#L337-L345
        try {
            if (!class_exists('\OCA\Files_Sharing\SharedStorage')) {
                throw new \Exception('SharedStorage not installed');
            }

            if (($storage = $node->getStorage()) && $storage->instanceOfStorage(\OCA\Files_Sharing\SharedStorage::class)) {
                /** @var \OCA\Files_Sharing\SharedStorage $storage */
                $attributes = $storage->getShare()->getAttributes();

                // Check if download is disabled
                if (false === $attributes?->getAttribute('permissions', 'download')) {
                    return false;
                }
            }
        } catch (\Exception) {
            // Ignore
        }

        return true;
    }

    /**
     * Check whether committed policy changes cover the mount that supplied
     * the already-authorized file.
     */
    private function supportsPlaybackGrant(File $file): bool
    {
        try {
            $mount = $file->getMountPoint();
            $home = \OC\Files\Mount\LocalHomeMountProvider::class;
            // External access-control rules can change without touching
            // file or share rows. Include group-only app enablement here,
            // because public-link requests can run without a user session.
            $enabledApps = \OCP\Server::get(\OCP\App\IAppManager::class)->getEnabledApps();
            if (\in_array('files_accesscontrol', $enabledApps, true)) {
                return false;
            }
            if (null !== $this->getShareToken()) {
                // Expiring links and password challenges stay with Nextcloud.
                $share = $this->getShareObject();

                return null !== $share && null === $share->getExpirationDate()
                    && empty($share->getPassword()) && $mount->getMountProvider() === $home
                    && $this->hasLocalShareOwner($share);
            }

            $user = $this->userSession->getUser();
            if (null === $user || 'Database' !== $user->getBackendClassName()) {
                return false;
            }
            if ($mount->getMountProvider() === $home) {
                return $file->getOwner()?->getUID() === $user->getUID();
            }
            if ($mount instanceof \OCA\GroupFolders\Mount\GroupMountPoint) {
                return $this->systemConfig->get('memories.vod.playback_team_folders')
                    && $this->supportsTeamFolderPlayback($mount);
            }
            if (!$mount instanceof \OCA\Files_Sharing\SharedMount) {
                return false;
            }

            // The aggregated mount share does not identify the recipient.
            // Check the actual share whose changes the database tracks.
            $shares = $mount->getGroupedShares();
            if (1 !== \count($shares)) {
                return false;
            }
            $share = reset($shares);

            return IShare::TYPE_USER === $share->getShareType()
                && $share->getSharedWith() === $user->getUID()
                && null === $share->getExpirationDate()
                && $this->hasLocalShareOwner($share)
                && $share->getNode()->getMountPoint()->getMountProvider() === $home;
        } catch (\Throwable) {
            // An optional provider may expose a different API. The file
            // resolver already authorized the original PHP request.
            return false;
        }
    }

    /**
     * A local home mount can belong to an externally managed identity.
     * The policy revision covers local account changes and original shares.
     */
    private function hasLocalShareOwner(IShare $share): bool
    {
        $owner = $share->getShareOwner();

        return $owner === $share->getSharedBy()
            && 'Database' === $this->userManager->get($owner)?->getBackendClassName();
    }

    /** @return array{?File, bool} File and whether access came from an album. */
    private function resolveUserFile(int $fileId): array
    {
        if ($this->getShareToken()) {
            return [$this->getShareFile($fileId), $this->hasAlbumToken()];
        }

        $file = $this->getUserFolderFile($fileId);

        return null !== $file ? [$file, false] : [$this->getAlbumFile($fileId), true];
    }

    private function supportsTeamFolderPlayback(\OCA\GroupFolders\Mount\GroupMountPoint $mount): bool
    {
        // The admin setting allows delegation only if the live policy view
        // confirms that all Team Folders triggers are present and enabled.
        $connection = \OCP\Server::get(\OCP\IDBConnection::class);
        $policy = $connection->getQueryBuilder()
            ->select('team_folders')
            ->from('memories_playback_policy_active')
            ->executeQuery()
            ->fetchOne()
        ;
        if (1 !== (int) $policy) {
            return false;
        }

        $backends = \OCP\Server::get(\OCP\IGroupManager::class)->getBackends();
        if (1 !== \count($backends) || !reset($backends) instanceof \OC\Group\Database
            || true !== $mount->getStorage()?->isLocal() || $mount->getFolder()->isTeamSpace()) {
            return false;
        }

        $folder = \OCP\Server::get(\OCA\GroupFolders\Folder\FolderManager::class)->getFolder($mount->getFolderId());
        if (null === $folder || !$folder->groups) {
            return false;
        }
        foreach ($folder->groups as $mapping) {
            if ('group' !== $mapping['type']) {
                return false;
            }
        }

        $acl = $connection->getQueryBuilder();
        $acl->select('fileid')->from('group_folders_acl')
            ->where($acl->expr()->notIn('mapping_type', $acl->createNamedParameter(['user', 'group'], \OCP\DB\QueryBuilder\IQueryBuilder::PARAM_STR_ARRAY)))
            ->setMaxResults(1)
        ;

        return false === $acl->executeQuery()->fetchOne();
    }

    /**
     * Helper to get one file or null from a folder.
     *
     * @param Folder $folder Folder to search in
     * @param int    $id     Id of the file
     * @param int    $perm   Permissions to force on the file
     */
    private function getOneFileFromFolder(Folder $folder, int $id, int $perm = -1): ?File
    {
        // Check for permissions and get numeric Id
        $file = $folder->getById($id);
        if (0 === \count($file)) {
            return null;
        }
        $file = $file[0];

        // Check if node is a file
        if (!$file instanceof File) {
            return null;
        }

        // Check read permission
        if (!$file->isReadable()) {
            return null;
        }

        // Force file permissions if required
        if ($perm >= 0) {
            Util::forcePermissions($file, $perm);
        }

        /** @var File */
        return $file;
    }

    /**
     * Check whether the current session is authenticated for a password protected link share.
     *
     * @param string $token        Share token
     * @param string $passwordHash Password hash
     */
    private function isShareAuthenticated(string $token, string $passwordHash): bool
    {
        $allowedTokensJSON = $this->session->get(PublicShareController::DAV_AUTHENTICATED_FRONTEND);
        if (!\is_string($allowedTokensJSON)) {
            return false;
        }

        $allowedTokens = json_decode($allowedTokensJSON, true);
        if (!\is_array($allowedTokens)) {
            return false;
        }

        return ($allowedTokens[$token] ?? null) === $passwordHash;
    }

    private function hasAlbumToken(): bool
    {
        return null !== $this->request->getParam(ClustersBackend\AlbumsBackend::clusterType(), null);
    }

    private function getShareToken(): ?string
    {
        return $this->request->getParam('token', null);
    }

    private function getRequestFolder(): ?string
    {
        return $this->request->getParam('folder', null);
    }
}
