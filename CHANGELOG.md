# Changelog

All notable changes to this project will be documented in this file.

## [v11.1.5] - 2026-12-15

- **Security**: Update bundled exiftool to 13.69 for CVE-2026-151084 ([#1879](https://github.com/pulsejet/memories/issues/1879))
- **Feature**: Remember the selected video quality across playbacks ([#1856](https://github.com/pulsejet/memories/issues/1856))
- **Feature**: Option to skip full-res loading for RAW files in the viewer.
- **Feature**: Click on a video to toggle playback.
- **Fix**: Click-to-zoom on images.
- **Fix**: Include live photo videos and keep file mtime in zip downloads.
- **Fix**: Drop stale EXIF thumbnail after rotation.
- **Fix**: Duplicate place names in the file info address.
- **Fix**: Timecode track in transcoded video segments.

## [v11.1.4] - 2026-11-12

- **Feature**: Option to run bundled VIPS in place for SELinux (`memories.vips.direct`) ([#1824](https://github.com/pulsejet/memories/issues/1824))
- **Fix**: Video quality selector on Safari ([#1826](https://github.com/pulsejet/memories/issues/1826))
- **Fix**: Sideways portrait videos with transpose enabled.
- **Fix**: Direct streaming for rotated videos.
- **Fix**: Auto video quality starts on the direct stream when available.
- **Fix**: Exiftool timeouts and detection on some glibc systems ([#1814](https://github.com/pulsejet/memories/issues/1814))

## [v11.1.2] - 2026-11-09

- **Feature**: TLS client certificate (mTLS) support on Android ([#1169](https://github.com/pulsejet/memories/issues/1169))
- **Feature**: Option to disable HDR display on Android ([#1796](https://github.com/pulsejet/memories/issues/1796))
- **Fix**: Black or white screen on startup on Android ([#1796](https://github.com/pulsejet/memories/issues/1796))
- **Fix**: System back button exiting the app on Android ([#1797](https://github.com/pulsejet/memories/issues/1797))
- **Fix**: Name blocklist now applies to files as well as folders ([#1800](https://github.com/pulsejet/memories/issues/1800))
- **Fix**: Failures with `open_basedir` restrictions ([#1806](https://github.com/pulsejet/memories/issues/1806))
- Performance improvements for timeline, indexing, albums, tags and places.

## [v11.0.2] - 2026-11-04

- **Feature**: 2x faster reverse geocoding on MySQL.
  - **Update**: MySQL setups must run `occ memories:places-setup --force` after update.
- **Feature**: Bundled VIPS image decoder with Ultra-HDR, Samsung HDR and ICC profile support ([#1110](https://github.com/pulsejet/memories/issues/1110), [#1645](https://github.com/pulsejet/memories/issues/1645)).
  - VIPS provider is enabled by default, and takes priority over Imagick/Imaginary.
  - To update previews of existing photos, you can use "Refresh Metadata" after selecting photos from the UI.
- **Feature**: Support for AVIF format via VIPS ([#1714](https://github.com/pulsejet/memories/issues/1714)).
  - Existing AVIF and RAW files may need `occ maintenance:mimetype:update-db --repair-filecache` followed by `occ memories:index`.
- **Feature**: Support for camera RAW formats via VIPS.
  - RAW support is enabled by default.
- **Feature**: Fully redesigned image editor backed by VIPS.
  - VIPS is *required* for image editing support.
- **Feature**: Image straightener in photo editor ([#1629](https://github.com/pulsejet/memories/issues/1629), [#1075](https://github.com/pulsejet/memories/issues/1075))
- **Feature**: Support editing metadata of RAW files including stacked JPEG+RAW pairs ([#1222](https://github.com/pulsejet/memories/issues/1222)).
- **Feature**: Direct streaming for HEVC / AV1 / VP9 videos with HLS-fMP4.
- **Feature**: 25x faster storyboard rendering for video timeline previews.
- **Feature**: 2x faster video start and seek with persistent file reads for the transcoder ([config options](https://memories.gallery/system-config/)).
- **Feature**: High precision map markers setting ([#1701](https://github.com/pulsejet/memories/issues/1701))
- **Feature**: Media management grant for silent local file operations on Android ([#1033](https://github.com/pulsejet/memories/pull/1033))
- **Feature**: Option to skip delete confirmation in viewer ([#1687](https://github.com/pulsejet/memories/issues/1687), [#1689](https://github.com/pulsejet/memories/issues/1689), [#1246](https://github.com/pulsejet/memories/issues/1246))
- **Feature**: GPU HDR tone mapping for NVENC with Jellyfin FFmpeg ([#1656](https://github.com/pulsejet/memories/issues/1656), [#1767](https://github.com/pulsejet/memories/pull/1767))
- **Feature**: Directly scroll to a date in timeline by adding `#day/yyyy-mm-dd` to the URL.
- **Feature**: Option to exclude MIME types from indexing (`memories.index.mime.blocklist`).
- **Fix**: Green tint on full-size software-transcoded videos with older FFmpeg ([#1672](https://github.com/pulsejet/memories/issues/1672)).

## [v10.2.0] - 2026-10-23

- **Feature**: Trash view to restore or permanently delete photos ([#208](https://github.com/pulsejet/memories/issues/208))
- **Feature**: Improved scrolling UX on mobile.
- Performance improvements and bug fixes.

## [v10.1.0] - 2026-10-14

- **Feature**: Per-user setting to show photo filename on timeline ([#1557](https://github.com/pulsejet/memories/issues/1557))
- **Feature**: Allow editing Live Photos with a copy ([#456](https://github.com/pulsejet/memories/issues/456))

## [v10.0.1] - 2026-10-13

- Hotfix release

## [v10.0.0] - 2026-10-11

- **Notice**: The next version of the Android app will be incomptible with older versions of Memories.
- **Feature**: Support for PhotoSphere panorama viewing ([#931](https://github.com/pulsejet/memories/issues/931), [#1668](https://github.com/pulsejet/memories/issues/1668), [#1357](https://github.com/pulsejet/memories/pull/1357))
- **Feature**: Scroll position preservation when navigating in the app.
- **Feature**: Ability to directly jump to a day on Timeline from a memory.
- **Feature**: Video transcoding now works with external and object storage.
  - **Important**: Setups using Docker must add `links` to the `go-vod` container (see [docs](https://memories.gallery/hw-transcoding/#external-transcoder))
- **Feature**: Direct play for browser-supported video codecs via codec detection.
- **Feature**: Support multiple external transcoders with automatic load distribution.
- **Feature**: File downloads are now resumable.
- **Feature**: Allow admin and user to disable video autoplay ([#1230](https://github.com/pulsejet/memories/issues/1230))
- **Feature**: Refresh metadata for selected photos ([#1095](https://github.com/pulsejet/memories/issues/1095))
- **Fix**: Improved efficiency for indexing jobs ([#1315](https://github.com/pulsejet/memories/issues/1315))

## [v9.0.1] - 2026-09-15

- **Notice**: The next version of the Android app will be incomptible with older versions of Memories.
- **Notice**: Requires Nextcloud 34 or later.
- **Notice**: go-vod now caches extracted video keyframes in `CACHE_DIR` (`memories.vod.cachedir`). [External transcoder](https://memories.gallery/hw-transcoding/#external-transcoder) setups must mount a persistent volume for it.
- **Notice**: Updated Planet DB is avilable.
- **Feature**: Redesigned Viewer UX on mobile
- **Feature**: Support zooming in on videos ([#1242](https://github.com/pulsejet/memories/issues/1242))
- **Feature**: Timeline hover previews for videos (storyboards generated by go-vod)
- **Feature**: Huawei Moving Picture support
- **Feature**: Configurable location search provider for the metadata editor ([#1500](https://github.com/pulsejet/memories/issues/1500))
- **Feature**: Geolocation for local photos on Android ([#1723](https://github.com/pulsejet/memories/issues/1723))
- **Feature**: Upload selected local photos on Android ([#1505](https://github.com/pulsejet/memories/issues/1505), [#1640](https://github.com/pulsejet/memories/issues/1640))
- **Feature**: Allow selecting map tile server ([#1702](https://github.com/pulsejet/memories/issues/1702), [#1534](https://github.com/pulsejet/memories/issues/1534))
- **Feature**: Configurable VA-API device path for hardware transcoding ([#1658](https://github.com/pulsejet/memories/issues/1658))
- **Fix**: Copied files are now immediately indexed
- **Fix**: Improved and 20x faster planet database setup
- **Fix**: Fix broken cover images on SQLite
- **Fix**: Fix broken sidebar integration
- **Fix**: Password protected link shares ([#1721](https://github.com/pulsejet/memories/pull/1721))
- **Fix**: Allow self-signed CA on Android ([#1330](https://github.com/pulsejet/memories/pull/1330))
- **Fix**: Video upload to public shares ([#1634](https://github.com/pulsejet/memories/issues/1634))
- **Fix**: Google Takeout migration for long file names ([#1559](https://github.com/pulsejet/memories/issues/1559))
- **Fix**: Face cover when person name matches a username ([#1692](https://github.com/pulsejet/memories/issues/1692))
- **Fix**: Washed out HDR video transcoding ([#718](https://github.com/pulsejet/memories/issues/718), [#406](https://github.com/pulsejet/memories/issues/406), [#875](https://github.com/pulsejet/memories/issues/875), [#349](https://github.com/pulsejet/memories/issues/349), [#1465](https://github.com/pulsejet/memories/issues/1465))
- **Dev**: Migrated to Vue 3
- **Dev**: New extensive unit and e2e test suite

## [v8.0.0] - 2026-04-04

- **Update**: Compatibility with Nextcloud 33

## [v7.8.0] - 2026-01-25

- **Feature**: Add download link to folders ([#1552](https://github.com/pulsejet/memories/pull/1552))
- **Feature**: Add upload to public shares ([#1523](https://github.com/pulsejet/memories/pull/1523))

## [v7.7.0] - 2025-10-03

- **Update**: Compatibility with Nextcloud 32 ([#1545](https://github.com/pulsejet/memories/issues/1545))
- **Fix**: Move and organise moves to wrong folder sometimes ([#1544](https://github.com/pulsejet/memories/issues/1544))
- **Fix**: Unusable UI when trying to create face ([#1539](https://github.com/pulsejet/memories/issues/1539))
- **Fix**: Broken album downloading ([#1527](https://github.com/pulsejet/memories/issues/1527))

## [v7.6.2] - 2025-08-17

- **Update**: New reverse geocoding boundaries are available. Run `occ memories:places-setup` to update.
- **Feature**: Shift+F in the viewer on desktop will enter fullscreen ([#1469](https://github.com/pulsejet/memories/issues/1469))
- **Bugfix**: Failing location searches in metadata editor

## [v7.6.1] - 2025-07-14

- **Breaking**: The `--folder` argument to the `occ memories:index` has been changed to `--path`
- **Feature**: Allow right-click on image in viewer ([#1479](https://github.com/pulsejet/memories/issues/1479), [#993](https://github.com/pulsejet/memories/issues/993), [#1398](https://github.com/pulsejet/memories/issues/1398))

## [v7.6.0] - 2025-07-03

- **Feature**: Looping of live photos is now gated behind a user setting ([#1457](https://github.com/pulsejet/memories/issues/1457))
- **Feature**: Option to hide sharing user from timeline ([#1452](https://github.com/pulsejet/memories/issues/1452))
- **Fix**: Hide sharing user from public links ([#1452](https://github.com/pulsejet/memories/issues/1452))
- **Fix**: Broken Google Takeout migration
- **Fix**: Upload button on Nextcloud 31
- **Performance**: Fix broken album loading ([#1446](https://github.com/pulsejet/memories/issues/1446), [#1459](https://github.com/pulsejet/memories/issues/1459))

## [v7.5.1] - 2025-02-26

- **Upgrade**: Please run `occ maintenance:repair` after the upgrade is complete.
- **Feature**: Move to folder can now also copy files ([#1143](https://github.com/pulsejet/memories/pull/1143))
- **Feature**: Move to folder can now organize files by year-month ([#1143](https://github.com/pulsejet/memories/pull/1143))
- **Feature**: Mark shared files with the owner's name ([#1266](https://github.com/pulsejet/memories/pull/1266))
- Compatibility with Nextcloud 31

## [v7.4.1] - 2024-09-19

- **Feature**: Add filter to view all files without location data in places ([#1124](https://github.com/pulsejet/memories/issues/1124))
- **Fix**: Broken indexing of large video files. If you have improperly indexed large files, run `occ memories:index -f` ([#1195](https://github.com/pulsejet/memories/issues/1195))
- Compatibility with Nextcloud 30

## [v7.3.1] - 2024-05-03

- **Security**: Enable code signing and integrity checking
- **Fix**: Always exclude `.trashed-` files from index
- **Fix**: Auto-correct some bad preview settings in `config.php` ([#1168](https://github.com/pulsejet/memories/pull/1168))

## [v7.3.0] - 2024-04-30

- **Feature**: Allow excluding files and folders from indexing with regex pattern ([#1015](https://github.com/pulsejet/memories/pull/1015))
- **Feature**: Allow forcing software-based transpose for transcoding ([#794](https://github.com/pulsejet/memories/issues/794))
- **Note**: Using Imaginary is now discouraged for now due to multiple bugs. The admin panel will show a warning if Imaginary is enabled.
- Various bug fixes.

## [v7.2.0] - 2024-04-05

- **Important**: This release has multiple hotfixes. If you are running v7.1.0, please upgrade as soon as possible.
- **Feature**: Add option to de-duplicate identical files ([#1112](https://github.com/pulsejet/memories/issues/1112)).
- **Feature**: Show current date at top of timeline ([#1116](https://github.com/pulsejet/memories/issues/1116))

## [v7.1.0] - 2024-04-01

- **Notice**: This release significantly overhauls the core querying infrastructure for better performance. If you run into any regressions (including performance), please [file a bug report](https://github.com/pulsejet/memories/issues)
- **Breaking**: If you are running MySQL / MariaDB, you may need some extra configuration for setting up database triggers. Check the admin panel for any errors in the performance section and refer to the documentation [here](https://memories.gallery/troubleshooting/#trigger-compatibility-mode).
- **Feature**: Basic search functionality.
- **Feature**: Allow sorting albums by most recently updated.
- **Feature**: Allow sorting albums in ascending and descending direction.
- **Feature**: Manual upload to folder is now available in the Android app.
- **Documentation**: A Docker Compose example using the community Nextcloud image is now available in the repo.
- **Fix**: Prevent turning off screen when playing videos.
- Support for Nextcloud 29

## [v7.0.2] - 2024-03-19

- **Breaking**: You must run `occ memories:places-setup` again after this update
    - Reverse geocoding lookups with Postgres/MySQL (not MariaDB) are now 100x faster
- **Breaking**: Prevent automatically retrying files that failed to index ([#917](https://github.com/pulsejet/memories/issues/917))
    - The list of files that could not be indexed can be found in the admin panel
    - To retry indexing, you can run `occ memories:index --retry`
- **Feature**: Allow changing cover photos of albums, tags, places and people ([#1071](https://github.com/pulsejet/memories/issues/1071), [#125](https://github.com/pulsejet/memories/issues/125), [#557](https://github.com/pulsejet/memories/issues/557), [#764](https://github.com/pulsejet/memories/issues/764), [#1032](https://github.com/pulsejet/memories/issues/1032))
- **Feature**: Allow direct file upload from web interface ([#69](https://github.com/pulsejet/memories/issues/69))
- **Feature**: Hide files starting with `.` in the timeline
- **Feature**: Support for 3GP videos ([#1055](https://github.com/pulsejet/memories/issues/1055))
- **Feature**: Option to show metadata in slideshow ([#819](https://github.com/pulsejet/memories/issues/819))
- **Feature**: Improve UX of image editor especially on mobile
- **Fix**: The cover photo of clusters will now update automatically when files are moved ([#1071](https://github.com/pulsejet/memories/issues/1071), [#458](https://github.com/pulsejet/memories/issues/458), [#661](https://github.com/pulsejet/memories/issues/661), [#1025](https://github.com/pulsejet/memories/issues/1025), [#761](https://github.com/pulsejet/memories/issues/761), [#665](https://github.com/pulsejet/memories/issues/665))
- **Fix**: Query performance improvements for MySQL and MariaDB with very large folders
- **Fix**: Allow face creation on Android ([#934](https://github.com/pulsejet/memories/issues/934))
- Android app is now available on [F-Droid](https://f-droid.org/packages/gallery.memories/) ([#852](https://github.com/pulsejet/memories/issues/852))

## [v6.2.2] - 2024-01-10

- Hotfix for a bug in request pipelining.

## [v6.2.0] - 2024-01-09

- Nextcloud 28 compatibility
- Various bug fixes

## [v6.1.5] - 2023-11-25

- Hotfix in service worker caching strategy.

## [v6.1.1] - 2023-11-24

- This is an off-cycle hotfix release for some bugs in v6.1.0 ([see](https://github.com/pulsejet/memories/milestone/19?closed=1)).
- **Breaking**: The CUDA scaler is now the default for NVENC. You may need to reconfigure your transcoder. (see [#582](https://github.com/pulsejet/memories/issues/582))
- This release also cuts down a lot of weirdness and improves the usage of dependencies significantly.

## [v6.1.0] - 2023-11-15

- **Feature**: RAW files are now hidden (stacked) when another file with the same basename exists ([#537](https://github.com/pulsejet/memories/issues/537), [#152](https://github.com/pulsejet/memories/issues/152), [#419](https://github.com/pulsejet/memories/issues/419))
- **Feature**: Multiple files can be now selected and shared from the timeline ([#472](https://github.com/pulsejet/memories/issues/472), [#901](https://github.com/pulsejet/memories/issues/901))
- **Feature**: Bulk rotating of images. You can now rotate images losslessly by editing the rotation EXIF metadata. ([#856](https://github.com/pulsejet/memories/issues/856))
- **Feature**: Icon animation when playing live photos ([#898](https://github.com/pulsejet/memories/issues/898))
- **Feature**: Swipe to refresh on timeline ([#547](https://github.com/pulsejet/memories/issues/547))
- **Bugfix**: Allow switching video to direct on Safari ([#650](https://github.com/pulsejet/memories/issues/650))
- Many other [bug fixes](https://github.com/pulsejet/memories/milestone/18?closed=1)
- Android app is now open source ([see](https://github.com/pulsejet/memories/tree/master/android))

## [v6.0.1] - 2023-10-27

- Bug fixes in video streaming.

## [v6.0.0] - 2023-10-25

- This release focuses on improvements in code quality, maintainability and [documentation](https://memories.gallery/install/).
    - New CI/CD [jobs](https://github.com/pulsejet/memories/actions/workflows/static-analysis.yaml) for type checking with [Psalm](https://psalm.dev/) and [vue-tsc](https://www.npmjs.com/package/vue-tsc)
    - Vue templates are now checked and largely type-safe
    - The backend now has native type coverage with PHP 8 type hints. This unearthed multiple bugs that are now fixed.
    - [Developing](https://github.com/pulsejet/memories/#-development-setup) is now easier for new contributors
- **Breaking**: Nextcloud 26+ and PHP 8.0 are now required.
- **Breaking**: The directory containing the `exiftool` and `go-vod` binaries was renamed from `exiftool-bin` to `bin-ext`
- **Feature**: External transcoders are much easier to set up now. See [docs](https://memories.gallery/hw-transcoding) for details.
- **Feature**: Folders view in shares ([#880](https://github.com/pulsejet/memories/pull/880))
- **Feature**: Improved back button navigation on mobile ([#861](https://github.com/pulsejet/memories/issues/861)).
- **Feature**: The transcoding quality factor can now be configured from the admin panel.

## [v5.5.0] - 2023-10-06

- **Important**: This update runs some slow database migrations. It is recommended to upgrade using the CLI (`occ upgrade`) instead of the web interface.
- **Important**: This version corrects some errors in indexing and indexes some new EXIF fields. It is recommended to run `occ memories:index -f` after upgrading.
- **Breaking**: Files in hidden folders are now hidden in the timeline ([#825](https://github.com/pulsejet/memories/issues/825))
- **Feature**: An Android app is now available with early access (https://play.google.com/store/apps/details?id=gallery.memories). Memories v5.5+ is required.
- **Feature**: Support showing full file path in sidebar ([#173](https://github.com/pulsejet/memories/issues/173))
- **Feature**: View file in folder on clicking name in sidebar
- **Feature**: User can leave albums that are shared with them
- **Feature**: Admin can now configure default behavior of loading high resolution image in viewer ([#672](https://github.com/pulsejet/memories/pull/672))
- **Feature**: Shared videos will now be transcoded to be smaller in size
- **Feature**: Confirmation box on deletion ([#798](https://github.com/pulsejet/memories/issues/798))
- **Feature**: Prompt on editing metadata if date will be lost
- **Feature**: Allow changing binary temp directory ([#821](https://github.com/pulsejet/memories/issues/821))
- **Feature**: Support for Samsung HEIC Motion Photos on newer devices
- **Fix**: Support for transcoding MKV files.

## [v5.4.1] - 2023-08-20

- Corrects a versioning error. This version is the same as v5.3.0

## [v5.3.0] - 2023-08-20

- **Feature**: Allow adding photos to multiple albums together ([#752](https://github.com/pulsejet/memories/pull/752))
- **Feature**: Improved layout for albums list view
- **Feature**: Search bar for album picker when adding to album.
- **Feature**: Show albums of photo in metadata ([#752](https://github.com/pulsejet/memories/pull/752))
- **Feature**: Show faces in photo in sidebar metadata
- **Feature**: Allow creation of new tags when editing metadata ([#487](https://github.com/pulsejet/memories/issues/487))
- **Feature**: Allow disabling autoplay of live photo ([#591](https://github.com/pulsejet/memories/issues/591))
- **Feature**: Improvements in admin interface
- **Feature**: A `.nomemories` file will now hide a folder from Memories without affecting other apps ([#777](https://github.com/pulsejet/memories/issues/777))
- **Feature**: More crop options for image editor ([#546](https://github.com/pulsejet/memories/issues/546))
- **Bugfix**: You can now configure the transpose strategy of the transcoder (required for QSV)

## [v5.2.1] - 2023-07-03

- **Feature**: Allow moving unclustered faces to a cluster with Recognize (v4.2.0+)

## [v5.2.0] - 2023-06-30

**Note:** You will need to run `occ memories:places-setup --recalculate` to re-index places (or reindex everything)

- New project home page: https://memories.gallery
- New Discord community: https://discord.gg/7Dr9f9vNjJ
- Nextcloud 27 compatibility
- **Feature**: Hierarchical places view
- **Feature**: Layout improvements especially for mobile.
- **Feature**: Allow downloading entire publicly shared albums.
- **Feature**: Basic preview generation configuration in admin interface.
- **Bugfix**: Prevent keeping original file on metadata edit.
- **Bugfix**: Use correct locale for time in metadata view.
- **Bugfix**: Allow editing metadata on large video files.

## [v5.1.0] - 2023-04-29

- **Feature**: Allow creating new cluster in recognize while moving faces.
- **Feature**: Allow specifying precise coordinates while editing GPS metadata.
- **Feature**: Whitelist x-msvideo mime type.
- **Fix**: Improved handling of duplicate Live Photos.
- **Fix**: Prevent zombie processes when running in Docker.
- **Breaking**: Recognize v3.8 (minimum) is now required.

## [v5.0.0] - 2023-04-16

Note: this is a major release and may introduce breaking changes to your workflow.

- **Feature**: You can now configure Memories from the admin panel.  
  To access the admin panel, go to the admin settings and click on the "Memories" tab.
- **Breaking**: The `memories:video-setup` command has been removed.  
  Transcoding with or without hardware acceleration must now be configured from the admin panel.  
  For running an external go-vod instance, specifying a configuration file is no longer required.
- **Breaking**: The transcoder and exiftool binaries will be copied to the temp directory before execution.  
  Make sure your temp directory is writable by the web server.
- **Breaking**: The `--cleanup` flag to `memories:index` has been removed and is no longer necessary.  
  Folders having a `.nomedia` file will automatically be excluded from the timeline.
- **Feature**: Indexing will now build and check indices automatically in the backgroud.  
  Make sure Nextcloud cron is configured correctly. You can disable automatic indexing in the admin panel.
  Note that files are still indexed immediately on upload.
- **Feature**: You can now choose which folders to index by default.  
  This can be configured from the admin panel. The available options are:
  - All media files (excluding folders with `.nomedia` files, default and recommended)
  - All files in every user's configured timeline folder (not recommended).
  - All files in a given folder for each user (relative path).
- **Feature**: You can now run indexing in parallel on multiple threads.  
  `for i in {1..4}; do (occ memories:index &); done`
- **Feature**: Image editing is now done server-side, and is much faster and more reliable.
  - PHP Imagick extension is now required for image editing.
  - This fixes multiple issues editing images especially in Firefox.
- **Feature**: Significant performance improvements for the timeline view.

## [v4.13.1] - 2023-04-03

- **Feature**: "Direct" video playback will now fall back to HLS (transcoding) if playback fails (e.g. due to lack of browser support).

## [v4.13.0] - 2023-04-03

- **Feature**: Use GPS location data for timezone calculation.  
  Many cameras do not store the timezone in EXIF data. This feature allows Memories to use the GPS location data to calculate the timezone. To take advantage of this, you will need to run `occ memories:places-setup` followed by `occ memories:index --clear` (or `occ memories:index -f`) to reindex your photos.
- **Feature**: You can now specify the user and/or folder to index when running `occ memories:index` ([#184](https://github.com/pulsejet/memories/issues/184)).
- **Feature**: The map view now has a much more flexible layout, especially on mobile.
- **Feature**: Support for Google MVIMG photos ([#468](https://github.com/pulsejet/memories/issues/468))

## [v4.12.5] - 2023-03-23

- These releases significantly overhaul the application logic for better maintainability. If you run into any regressions, please [file a bug report](https://github.com/pulsejet/memories/issues).

## [v4.12.2] - 2023-03-17

- **Feature**: Allow migrating Google Takeout metadata to EXIF ([#430](https://github.com/pulsejet/memories/issues/430))

## [v4.12.1] - 2023-03-15

- **Feature**: Load full image on zoom ([#266](https://github.com/pulsejet/memories/issues/266))

## [v4.12.0] - 2023-03-10

**This release drops support for Nextcloud 24.**

Make sure you run at least Nextcloud 25.0.4  
PHP 7.4 support is now deprecated. Please upgrade to at least PHP 8.0.  
You may need to clear browser cache to use location search.

- **Feature**: Allow editing of GPS coordinates ([#418](https://github.com/pulsejet/memories/issues/418))
- **Feature**: Allow bulk editing of EXIF attributes other than date/time
- **Feature**: Allow (optionally bulk) editing of collaborative tags
- **Feature**: Allow sharing single photo / video ([#307](https://github.com/pulsejet/memories/issues/307))
- **Feature**: Allow sharing photos in high/low resolution.
- **Feature**: Allow sharing videos ([#261](https://github.com/pulsejet/memories/issues/261))
- **Feature**: Show list of tags in sidebar
- **Feature**: Better configurability and feature detection for go-vod ([#450](https://github.com/pulsejet/memories/issues/450))
- **Feature**: Configurable folder/album sorting order ([#371](https://github.com/pulsejet/memories/issues/371))
- **Feature**: Configurable album list sorting order ([#377](https://github.com/pulsejet/memories/issues/377))
- **Feature**: Allow archiving photos through folder view ([#350](https://github.com/pulsejet/memories/issues/350))
- **Feature**: Add search bar to face cluster merge dialog ([#177](https://github.com/pulsejet/memories/issues/177))
- **Bugfix**: Sidebar now shows metadata on albums and public shares ([#320](https://github.com/pulsejet/memories/issues/320)).
- Other fixes and features ([milestone](https://github.com/pulsejet/memories/milestone/9?closed=1))

## [v4.11.0] - 2023-02-10

- **Feature**: Show map of photos ([#396](https://github.com/pulsejet/memories/pull/396))  
  To index existing images, you must run `occ memories:index -f`
- **Feature**: Show list of places using reverse geocoding (MySQL/Postgres only) ([#395](https://github.com/pulsejet/memories/issues/395))  
  To configure this feature, you need to run `occ memories:places-setup` followed by `occ memories:index -f`
- Other minor fixes and features ([milestone](https://github.com/pulsejet/memories/milestone/7?closed=1))

## [v4.10.0] - 2023-01-17

- **Feature**: Allow sharing albums using public links ([#274](https://github.com/pulsejet/memories/issues/274))
- **Feature**: Allow sharing albums with groups ([#329](https://github.com/pulsejet/memories/issues/329))
- **Feature**: Directly move photos from the timeline to any folder ([#321](https://github.com/pulsejet/memories/pull/321))
- **Feature**: Optionally view folders in the recursive timeline view ([#260](https://github.com/pulsejet/memories/pull/260))
- Fix folder share title and remove footer ([#323](https://github.com/pulsejet/memories/issues/323))
- Other minor fixes ([milestone](https://github.com/pulsejet/memories/milestone/6?closed=1))

## [v4.9.0] - 2022-12-08

- **Important**: v4.9.0 comes with an optimization that greatly reduces CPU usage for preview serving. However, for best experience, the preview generator app is now **required** to be configured properly. Please install it from the app store.
- **Feature**: Slideshow for photos and videos ([#217](https://github.com/pulsejet/memories/issues/217))
- **Feature**: Support for GPU transcoding ([#194](https://github.com/pulsejet/memories/issues/194))
- **Feature**: Allow downloading entire albums
- **Feature**: Allow editing more EXIF fields ([#169](https://github.com/pulsejet/memories/issues/169))
- **Feature**: Alpha integration with the face recognition app ([#146](https://github.com/pulsejet/memories/issues/146))
- Fix downloading from albums ([#259](https://github.com/pulsejet/memories/issues/259))
- Fix support for HEVC Live Photos ([#234](https://github.com/pulsejet/memories/issues/234))
- Fix native photo sharing ([#254](https://github.com/pulsejet/memories/issues/254), [#263](https://github.com/pulsejet/memories/issues/263))
- Use larger previews in viewer (please see [these docs](https://memories.gallery/config/#preview-storage)) ([#226](https://github.com/pulsejet/memories/issues/226))

## [v4.8.0] - 2022-11-22

- **Feature**: Support for Live Photos ([#124](https://github.com/pulsejet/memories/issues/124))
  - You need to run `occ memories:index --clear` to reindex Live Photos
  - Only JPEG (iOS with MOV, Google, Samsung) is supported. HEIC is not supported.
- **Feature**: Timeline path now scans recursively for mounted volumes / shares inside it
- **Feature**: Multiple timeline paths can be specified ([#178](https://github.com/pulsejet/memories/issues/178))
- Support for server-side encrypted storage ([#99](https://github.com/pulsejet/memories/issues/99))
- Mouse wheel now zooms on desktop
- Improved caching performance
  - Due to incorrect caching in previous versions, your browser cache may have become very large. You can clear it to save some space.

## [v4.7.0] - 2022-11-14

- **Note**: you must run `occ memories:index -f` to take advantage of new features.
- **Massively improved video performance**
  - Memories now comes with a dedicated transcoding server with HLS support.
  - Read the documentation [here](https://memories.gallery/config/#transcoding) carefully for more details.
- **Feature**: Show EXIF metadata in sidebar ([#68](https://github.com/pulsejet/memories/issues/68))
- **Feature**: Multi-selection with drag (mobile) and shift+click ([#28](https://github.com/pulsejet/memories/issues/28))
- **Feature**: Show duration on video tiles
- **Feature**: Allow editing all image formats (HEIC etc.)
- Fix stretched images in viewer ([#176](https://github.com/pulsejet/memories/issues/176))
- Restore metadata after image edit ([#174](https://github.com/pulsejet/memories/issues/174))
- Fix loss of resolution after image edit

## [v4.6.1] - 2022-11-07

- **Feature**: Native sharing from the viewer (images only)
- **Feature**: Deep linking to photos on opening viewer
- **Feature**: Password protected folder shares ([#165](https://github.com/pulsejet/memories/issues/165))
- **Feature**: Folders view will now show only folders with photos ([#163](https://github.com/pulsejet/memories/issues/163))
- Improvements to viewer UX
- Restore image editor (see v4.6.0)

## [v4.6.0] - 2022-11-06

- **Brand new photo viewer** with improved touch interface and UX
- Improvements from v4.5.4 below
- Known regressions: Photo Editor and Slideshow are not implemented yet
- New layout for Albums view (date ascending, grouped by month)
- Re-enable viewer editing and deletion

## [v4.5.2] - 2022-10-30

- Improved scroller performance
- Improved support for external storage and FreeBSD
- Improved selection of photos

## [v4.5.0] - 2022-10-28

- **Feature**: Album sharing to other Nextcloud users
- **Feature**: Folder sharing with public link [#74](https://github.com/pulsejet/memories/issues/74)
- Performance improvements and bug fixes

## [v4.4.1] - 2022-10-27

- **Feature**: Albums support for Nextcloud 25 (alpha)
- Performance improvements and bug fixes

## [v4.3.8] - 2022-10-26

- **Feature**: Full screen viewer on desktop
- **Feature**: Allow opening people and tags in new tab
- Bugfix: Fix regression in performance with large number of files
- Bugfix: Improve image quality on mobile

## [v4.3.7] - 2022-10-24

- **Feature**: Support for RAW (must run `occ memories:index` after upgrade) with camera raw previews app ([#107](https://github.com/pulsejet/memories/issues/107))
- **Feature**: Better settings experience.
- **Feature**: Better first start experience.
- Bug fixes for postgresql and mysql

## [v4.3.0] - 2022-10-22

- **Note:** you must run `occ memories:index -f` after updating to take advantage of new features.
- **Feature**: **Brand new tiled layout for photos**
- **Feature**: Photos from "On this day" are now shown at the top of the timeline
- **Feature**: Move selected photos from one person to another ([#78](https://github.com/pulsejet/memories/issues/78))
- **Feature**: Highlight faces in People view ([#79](https://github.com/pulsejet/memories/issues/79))
- **Feature**: Choose root folder for Folders view ([#85](https://github.com/pulsejet/memories/issues/85))
- **No longer need to install exiftool**. It will be bundled with the app.
- Improve overall performance with caching
- Basic offline support with cache
- Improve scroller performance
- Improve faces view performance

## [v4.2.2] - 2022-10-12

- Update to mobile layout with improved performance
- Show how old photos are in `On this day`

## [v4.2.1] - 2022-10-11

- Fix incorrect layout of `On this day`

## [v4.2.0] - 2022-10-11

- Allow renaming and merging recognize faces
- Bug fixes

## [v4.1.0] - 2022-10-08

- First release for Nextcloud 25

## [v3.0.0] - 2022-10-07

- People tab with faces from recognize app
- Tags tab with objects from recognize app
- On this day tab
- Bug fixes and performance improvements

## [v2.1.3] - 2022-09-27

- Bug fixes and optimized performance

## [v2.1.2] - 2022-09-25

- Breadcrumb navigation in folder view
- Edit Exif date feature (use with care)
- Archive photos function
- Improved localization and performance

## [v2.0.0] - 2022-09-23

- **Note:** you must re-run `occ memories:index` after updating.
- Support for external storage and shared folders for timeline.
- Localization support. Many languages already available.
- Select and favorite / unfavorite photos

## [v1.1.6] - 2022-09-15

- **New feature:** Select photos from an entire day together
- **Fix:** Timeline with nested folders

## [v1.1.5] - 2022-09-15

- Fix for postgres
- Fix for Exiftool crash

## [v1.1.4] - 2022-09-13

- PHP 7.4 support
- Bug fixes

## [v1.1.0] - 2022-09-13

- Support for external storage
- Favorites and Videos tabs
- Improved performance
- Better support for folder shares

## [v1.0.1] - 2022-09-08

- Initial release
