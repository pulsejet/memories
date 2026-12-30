<?php

declare(strict_types=1);

namespace OCA\Memories\Settings;

use OCA\Memories\AppInfo\Application;
use OCA\Memories\Util;
use OCP\App\IAppManager;
use OCP\AppFramework\Http\ContentSecurityPolicy;
use OCP\Config\IUserConfig;
use OCP\Encryption\IManager as EncryptionManager;
use OCP\IAppConfig;
use OCP\IConfig;
use OCP\IRequest;
use OCP\IUserSession;

final class SystemConfig
{
    public const PLAYBACK_GRANTS = 'memories.vod.playback.enabled';

    // Do not change the next line, it's used by the docs
    // to generate the default config page
    public const DEFAULTS = [
        // Path to exiftool binary
        'memories.exiftool' => '',

        // Do not use packaged binaries of exiftool
        // This requires perl to be available
        'memories.exiftool_no_local' => false,

        // Temporary directory for non-php binaries. The directory must be writable
        // and the webserver user should be able to create executable binaries in it.
        // go-vod temp files are separately configured (memories.vod.tempdir)
        // Defaults to system temp directory if blank
        'memories.exiftool.tmp' => '',

        // How to index user directories
        // 0 = auto-index disabled
        // 1 = index everything
        // 2 = index only user timelines
        // 3 = index only configured path
        'memories.index.mode' => '1',

        // Path to index (only used if indexing mode is 3)
        'memories.index.path' => '/',

        // Blocklist file or folder names by SQL LIKE pattern.
        // % and _ are wildcards, \ escapes
        'memories.index.folder.blocklist' => ['@Recycle', '@eaDir', '.trashed-%'],

        // Blocklist MIME types from indexing, e.g. ['image/png', 'image/gif']
        'memories.index.mime.blocklist' => [],

        // Places database type identifier
        'memories.gis_type' => -1,

        // Base URL of the location search service used by the metadata editor.
        // Must be compatible with the Nominatim search API.
        // Set to an empty string to disable location search.
        'memories.places.search.url' => 'https://nominatim.openstreetmap.org',

        // Available map tile servers for the map view.
        // The first entry is the default for new users.
        'memories.map.tile_servers' => FreeTileServers::TILES,

        // Default timeline path for all users
        // If set to '_empty_', the user is prompted to select a path
        'memories.timeline.default_path' => '_empty_',

        // Default viewer high resolution image loading condition
        // Valid values: 'always' | 'zoom' | 'never'
        'memories.viewer.high_res_cond_default' => 'zoom',

        // Default video autoplay behavior for the photo viewer
        // Valid values: 'true' | 'false' | 'disallow'
        'memories.viewer.video.autoplay' => 'true',

        // Disable transcoding
        'memories.vod.disable' => true,

        // Opt in to serving authorized HLS segments directly from Go-VOD.
        'memories.vod.playback.enabled' => false,

        // Path to the private Go-VOD playback control credential.
        'memories.vod.playback_key_file' => '',
        'memories.vod.playback_team_folders' => false,

        // VA-API configuration options
        'memories.vod.vaapi' => false,  // Transcode with VA-API
        'memories.vod.vaapi.low_power' => false, // Use low_power mode for VA-API
        'memories.vod.vaapi.device' => '/dev/dri/renderD128', // VA-API render node

        // NVENC configuration options
        'memories.vod.nvenc' => false,  // Transcode with NVIDIA NVENC
        'memories.vod.nvenc.temporal_aq' => false,
        'memories.vod.nvenc.scale' => 'cuda', // cuda or npp
        'memories.vod.nvenc.tonemap_cuda' => true, // tonemap_cuda (jellyfin/ffmpeg)

        // Extra streaming configuration
        'memories.vod.use_transpose' => false,
        'memories.vod.use_transpose.force_sw' => false,
        'memories.vod.use_gop_size' => false,

        // Paths to ffmpeg and ffprobe binaries
        'memories.vod.ffmpeg' => '',
        'memories.vod.ffprobe' => '',

        // Path to go-vod binary
        'memories.vod.path' => '',

        // Path to VIPS binary
        'memories.vips.path' => '',

        // Execute the VIPS binary in place instead of copying it to the temp dir
        // Useful e.g. with SELinux, where the copy loses its file label
        'memories.vips.direct' => false,

        // Use the built-in VIPS binary for previews
        'memories.vips.enabled' => true,

        // Use the built-in VIPS binary for camera RAW previews
        'memories.vips.raw.enabled' => true,

        // Path to use for transcoded files (/tmp/go-vod/instanceid)
        // Make sure this has plenty of space
        'memories.vod.tempdir' => '',

        // Path for durable go-vod caches, defaults to system temp go-vod-cache
        'memories.vod.cachedir' => '',

        // Bind address to use when starting the transcoding server
        'memories.vod.bind' => '127.0.0.1:47788',

        // URL go-vod uses to connect back to Nextcloud (internal transcoder only)
        'memories.vod.nc_url' => 'http://localhost:80',

        // Transcoding servers to connect to in external mode.
        // Each client is sticky-routed to one server by hash.
        'memories.vod.connect' => ['127.0.0.1:47788'],

        // Mark go-vod as external. If true, Memories will not attempt to
        // start go-vod if it is not running already.
        'memories.vod.external' => false,

        // Serve go-vod file reads over persistent PHP workers.
        // Only used by the internal transcoder; an external transcoder
        // should use the env var GO_VOD_BRIDGE_ENABLED instead.
        'memories.vod.bridge.enabled' => true,
        // Max concurrent bridge workers; reads wait when all are busy.
        // External transcoder: GO_VOD_BRIDGE_MAX_WORKERS.
        'memories.vod.bridge.max_workers' => 4,
        // Bridge workers kept warm when idle.
        // External transcoder: GO_VOD_BRIDGE_MIN_WORKERS.
        'memories.vod.bridge.min_workers' => 1,
        // Max lifetime of a bridge worker in seconds (at most 300).
        // Keep it below web server timeouts (e.g. fastcgi_read_timeout).
        // External transcoder: GO_VOD_BRIDGE_WORKER_TTL.
        'memories.vod.bridge.worker_ttl' => 30,
        // Seconds that bridge workers above min_workers stay idle.
        // External transcoder: GO_VOD_BRIDGE_IDLE_TIME.
        'memories.vod.bridge.idle_time' => 5,

        // Quality Factor used for transcoding
        // This corresponds to CRF for x264 and global_quality for VA-API
        'memories.vod.qf' => 24,

        // Set the default video quality for a first time user
        //    0 => Auto (default)
        //   -1 => Original (max quality)
        // 1080 => 1080p (and so on)
        'memories.video_default_quality' => '0',

        // Base URL of the Lens daemon (empty = disabled)
        'memories.lens.daemon_url' => '',

        // UID of the dedicated Lens service account (empty = endpoint disabled)
        'memories.lens.service_user' => '',

        // Availability of database features, e.g. triggers
        'memories.db.triggers.fcu' => false,

        // Run in read-only config mode
        'memories.readonly' => false,

        // Memories only provides an admin interface for these
        'enabledPreviewProviders' => [],
        'preview_max_x' => 4096,
        'preview_max_y' => 4096,
        'preview_max_memory' => 128,
        'preview_max_filesize_image' => 50,
        'preview_ffmpeg_path' => '',
        'default_timezone' => '',

        // Placeholders only; these are not touched by the app
        'instanceid' => 'default',
        'debug' => false,
    ];

    public function __construct(
        private IConfig $config,
        private IUserConfig $userConfig,
        private IRequest $request,
        private IAppManager $appManager,
        private IAppConfig $appConfig,
        private IUserSession $userSession,
        private EncryptionManager $encryptionManager,
    ) {}

    /**
     * Get a system config key with the correct default.
     *
     * @param string $key     System config key
     * @param mixed  $default Default value
     */
    public function get(string $key, mixed $default = null): mixed
    {
        if (!\array_key_exists($key, self::DEFAULTS)) {
            throw new \InvalidArgumentException("Invalid system config key: {$key}");
        }

        // Use the default value if not provided
        $default ??= self::DEFAULTS[$key];

        // The policy reader sees this setting and its revocation generation
        // in the same database snapshot.
        if (self::PLAYBACK_GRANTS === $key) {
            return '1' === $this->appConfig->getValueString(Application::APPNAME, $key);
        }

        // Get the value from the config
        $value = $this->config->getSystemValue($key, $default);

        // Also accept plain string for a single downstream server
        // https://github.com/pulsejet/memories/issues/1743
        if ('memories.vod.connect' === $key && \is_string($value)) {
            $value = empty(trim($value)) ? $default : [trim($value)];
        }

        // Check if the value has the correct type
        if (($got = \gettype($value)) !== ($exp = \gettype($default))) {
            throw new \InvalidArgumentException("Invalid type for system config {$key}, expected {$exp}, got {$got}");
        }

        return $value;
    }

    /**
     * Set a system config key.
     *
     * @param string $key   System config key
     * @param mixed  $value Value to set
     *
     * @throws \InvalidArgumentException
     */
    public function set(string $key, mixed $value): void
    {
        // Check if the key is valid
        if (!\array_key_exists($key, self::DEFAULTS)) {
            throw new \InvalidArgumentException("Invalid system config key: {$key}");
        }

        // Key belongs to memories namespace
        $isAppKey = str_starts_with($key, Application::APPNAME.'.');

        // Check if the value has the correct type
        if (null !== $value && ($got = \gettype($value)) !== ($exp = \gettype(self::DEFAULTS[$key]))) {
            throw new \InvalidArgumentException("Invalid type for system config {$key}, expected {$exp}, got {$got}");
        }

        // Do not allow null for non-app keys
        if (!$isAppKey && null === $value) {
            throw new \InvalidArgumentException("Invalid value for system config {$key}, null is not allowed");
        }

        if (self::PLAYBACK_GRANTS === $key) {
            $this->appConfig->setValueString(Application::APPNAME, $key, true === $value ? '1' : '0');

            return;
        }

        $config = $this->config;
        if ($isAppKey && ($value === self::DEFAULTS[$key] || null === $value)) {
            $config->deleteSystemValue($key);
        } else {
            $config->setSystemValue($key, $value);
        }
    }

    /**
     * Check if geolocation (places) is enabled and available.
     * Returns the type of the GIS.
     */
    public function gisType(): int
    {
        return $this->get('memories.gis_type');
    }

    /**
     * Get list of timeline paths as array.
     *
     * @return string[] List of paths
     */
    public function getTimelinePaths(string $uid): array
    {
        $paths = $this->userConfig
            ->getValueString($uid, Application::APPNAME, 'timelinePath')
                ?: $this->get('memories.timeline.default_path');

        if ($this->get('debug')) {
            $override = $this->request->getHeader('X-TIMELINE-PATH');
            if (!empty($override)) {
                $paths = $override;
            }
        }

        return array_map(
            static fn ($path) => Util::sanitizePath(trim($path))
                ?? throw new \InvalidArgumentException("Invalid timeline path: {$path}"),
            explode(';', $paths),
        );
    }

    /** Check if albums are enabled for this user */
    public function albumsIsEnabled(): bool
    {
        return $this->appManager->isEnabledForUser('photos');
    }

    /** Check if tags is enabled for this user */
    public function tagsIsEnabled(): bool
    {
        return $this->appManager->isEnabledForUser('systemtags');
    }

    /** Get a user config value for the app or default. */
    public function getUserConfigValue(string $key, string $default): string
    {
        if ($uid = $this->userSession->getUser()?->getUID()) {
            return $this->userConfig->getValueString($uid, Application::APPNAME, $key, $default);
        }

        return $default;
    }

    /** Get the user's selected map tile server URL. */
    public function getUserMapTileServerUrl(): string
    {
        $mapTileServers = $this->get('memories.map.tile_servers');
        $default = $mapTileServers[0]['url'] ?? '';

        $url = $this->getUserConfigValue('mapTileServerUrl', $default);
        if (!\in_array($url, array_column($mapTileServers, 'url'), true)) {
            return $default;
        }

        return $url;
    }

    /** Get the user's map cluster density, clamped to a sane range. */
    public function getUserMapClusterDensity(): int
    {
        $density = (int) $this->getUserConfigValue('mapClusterDensity', '1');

        return min(16, max(1, $density));
    }

    /** Get the effective video autoplay state for a user. */
    public function getUserVideoAutoplay(): string
    {
        $admin = $this->get('memories.viewer.video.autoplay');
        if ('disallow' === $admin) {
            return $admin;
        }

        $value = $this->getUserConfigValue('videoAutoplay', $admin);

        return 'false' === $value ? 'false' : 'true';
    }

    /** Check if recognize is enabled for this user */
    public function recognizeIsEnabled(): bool
    {
        if (!$this->recognizeIsInstalled()) {
            return false;
        }

        if ('true' !== $this->appConfig->getValueString('recognize', 'faces.enabled', 'false')) {
            return false;
        }

        return true;
    }

    /** Check if recognize is installed */
    public function recognizeIsInstalled(): bool
    {
        if (!$this->appManager->isEnabledForUser('recognize')) {
            return false;
        }

        $v = $this->appManager->getAppVersion('recognize');

        return version_compare($v, '3.8.0', '>=');
    }

    /** Check if Face Recognition is enabled by the user */
    public function facerecognitionIsEnabled(): bool
    {
        if (!$this->facerecognitionIsInstalled()) {
            return false;
        }

        try {
            $uid = $this->userSession->getUser()?->getUID();
            if (null === $uid) {
                return false;
            }

            return 'true' === $this->userConfig->getValueString($uid, 'facerecognition', 'enabled', 'false');
        } catch (\Exception) {
            // not logged in
        }

        return false;
    }

    /** Check if Face Recognition is installed and enabled for this user */
    public function facerecognitionIsInstalled(): bool
    {
        if (!$this->appManager->isEnabledForUser('facerecognition')) {
            return false;
        }

        $v = $this->appManager->getAppVersion('facerecognition');

        return version_compare($v, '0.9.10-beta.2', '>=');
    }

    /** Check if preview generator is installed */
    public function previewGeneratorIsEnabled(): bool
    {
        return $this->appManager->isEnabledForUser('previewgenerator');
    }

    /**
     * Check if any encryption is enabled that we can not cope with
     * such as end-to-end encryption.
     */
    public function isEncryptionEnabled(): bool
    {
        if ($this->encryptionManager->isEnabled()) {
            // Server-side encryption (OC_DEFAULT_MODULE) is okay, others like e2e are not
            return 'OC_DEFAULT_MODULE' !== $this->encryptionManager->getDefaultEncryptionModuleId();
        }

        return false;
    }

    /** Get the language code for the current user */
    public function getUserLang(): string
    {
        // Get the default language
        $default = (string) $this->config->getSystemValue('default_language', 'en');

        try {
            $uid = $this->userSession->getUser()?->getUID();
            if (null === $uid) {
                return $default;
            }

            // Get language of the user
            return $this->userConfig->getValueString($uid, 'core', 'lang', $default);
        } catch (\Exception) {
            // Fallback to server language
            return $default;
        }
    }

    /** Get the common content security policy */
    public function getCSP(): ContentSecurityPolicy
    {
        $policy = new ContentSecurityPolicy();

        // Image domains MUST be added to the connect domain list
        // because of the service worker fetch() call
        $addImageDomain = static function (string $url) use (&$policy): void {
            $policy->addAllowedImageDomain($url);
            $policy->addAllowedConnectDomain($url);
        };

        // Create base policy
        $policy->addAllowedWorkerSrcDomain("'self'");
        $policy->addAllowedScriptDomain("'self'");
        $policy->addAllowedFrameDomain("'self'");
        $policy->addAllowedImageDomain("'self'");
        $policy->addAllowedMediaDomain("'self'");
        $policy->addAllowedConnectDomain("'self'");

        // Video player
        $policy->addAllowedWorkerSrcDomain('blob:');
        $policy->addAllowedScriptDomain('blob:');
        $policy->addAllowedMediaDomain('blob:');

        // Image editor
        $policy->addAllowedConnectDomain('data:');

        // Allow CSP domains of configured map tile servers
        foreach ($this->get('memories.map.tile_servers') as $tile) {
            foreach ((array) ($tile['csp'] ?? []) as $csp) {
                $addImageDomain((string) $csp);
            }
        }

        // Native communication
        $addImageDomain('http://127.0.0.1');

        // Allow configured location search provider
        $searchHost = parse_url((string) $this->get('memories.places.search.url'), PHP_URL_HOST);
        if (\is_string($searchHost) && '' !== $searchHost) {
            $policy->addAllowedConnectDomain($searchHost);
        }

        return $policy;
    }
}
