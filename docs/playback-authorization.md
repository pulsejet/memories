# Authorization for HLS playback

The current Memories endpoint checks file access before proxying each segment.
On Xavier NX, eight matched direct-play requests had median times of 200 ms
from PHP worker start to the handler, 178 ms for file lookup and ETag, and
15 ms for the internal Go-VOD request. The following designs address different
parts of that cost.

| Implementation | How a private segment is served | Lesson for Memories |
|---|---|---|
| [PeerTube private HLS middleware](https://github.com/Chocobozzz/PeerTube/blob/develop/server/core/middlewares/validators/static.ts) | The handler requires credentials and caches a rights decision keyed by the video and credentials. A hit reuses that decision across segments. Its video-file tokens resolve to a video and, when available, a user. | Keep playback credentials narrow. Treat expiry and invalidation of a cached rights decision as separate from the lifetime of the credential. |
| [Jellyfin dynamic HLS controller](https://github.com/jellyfin/jellyfin/blob/master/Jellyfin.Api/Controllers/DynamicHlsController.cs) | The HLS video segment endpoint belongs to an authorized controller. The play-session identifier is a separate request parameter carried into the transcoding job. | A client-supplied stream ID can identify an encoder job. Possession of that identifier alone should never grant access to its output. |
| [Kaltura access-control profiles](https://knowledge.kaltura.com/help/create-and-manage-access-profiles) | In its tokenized playback configuration, the application checks entitlement and issues a limited-lifetime playback session. Kaltura also supports tokenizing URLs used for CDN delivery. | Nextcloud can own the access decision while another service delivers the bytes. A time limit alone cannot promise immediate revocation. |

PeerTube's development branch defines a [10-second rights cache and an
eight-hour file-token lifetime](https://github.com/Chocobozzz/PeerTube/blob/develop/server/core/initializers/constants.ts).
Its [token manager](https://github.com/Chocobozzz/PeerTube/blob/develop/server/core/lib/video-tokens-manager.ts)
handles user invalidation during concurrent lookups. These details describe
the observed implementation. They establish neither universal defaults nor
a bound on revocation latency for all three products.

## Existing Nextcloud APIs

The [Direct Download API](https://docs.nextcloud.com/server/stable/developer_manual/client_apis/OCS/ocs-api-overview.html#direct-download)
issues a temporary URL for an original file. Nextcloud's DAV server consumes
that URL. It has no mapping to Go-VOD's HLS segments, rendition or immutable
file revision. [AppAPI authentication](https://docs.nextcloud.com/server/stable/developer_manual/exapp_development/tech_details/Authentication.html)
authenticates an external app's calls to Nextcloud. The app still needs to
authorize a particular viewer for a particular file.

The prototype delegates that viewer decision to the existing Memories file
resolver, including its Nextcloud share checks. Files Sharing can merge
multiple shares into one mounted view. Its synthetic aggregate lacks some
fields of the original share, including the individual recipient. For the
individual-share path, eligibility checks the underlying share records.

## Acceptance criteria for a Memories fast path

Nextcloud owns identity, file access, share passwords and expiry. A playback
grant would identify one client session and file revision. Go-VOD would accept
only the segment or initialization requests covered by that grant. Seeking,
switching rendition and extending playback cannot widen its scope. Renewal
requires a current access decision. After a restart or loss of revocation
state, fall back to the existing authenticated route.

An expiry-only grant cannot match the baseline below. To skip PHP safely, a
candidate must demonstrate complete invalidation for the access modes it enables.
Check logout, recipient removal, group changes, file moves, public-link deletion
or expiry, share-password changes, replacement of the source file, multiple
workers and concurrent renewal. Mounts or access providers without reliable
invalidation retain per-request Nextcloud authorization. Already delivered
bytes are outside the scope of these checks.

## Automated baseline

`scripts/check-playback-access` creates a disposable Nextcloud instance in
an isolated loopback network with SQLite, test accounts and synthetic media.
It follows the emitted HLS playlist, retrieves a real media fragment, times
five warm reads, and requests the same fragment after access changes. It
accepts an installed application code tree and optional candidate Go-VOD
binary. It cleans up its test containers and volumes on exit.

On the baseline, the owner and shared recipient received the expected fragment.
The unshared account, anonymous caller, logged-out browser, removed recipient
and revoked public link received HTTP 404. The owner's bytes still matched
after revocation. This fixture measures application behavior on loopback.
It does not measure GPU throughput, public-network latency, or all permission
providers. A fast-path candidate must also demonstrate that its measured warm
requests actually took the new route.

## Single-node prototype qualification

The opt-in candidate runs only in the isolated test environment. Five warm
loopback reads through Nextcloud's normal segment route had a median first
byte of 164.8 ms in the paired transport trial. Direct Go-VOD reads of
identical media measured 2.0 ms. In a separate end-to-end run, the real
Memories issuer and same-origin nginx media route measured 6.2 ms. These
are synthetic-media tests on Xavier, not timings for a production client.

The issuer samples an opaque generation before Nextcloud's file check.
Go-VOD verifies the generation and the current manager, file ID and ETag at
issue, and hashes the random grant for storage. The browser receives a
Secure, HttpOnly cookie scoped to the stream directory. Only HLS media and
init requests can use the fast path. On a miss, the lab proxy sends the
original request through Nextcloud. Control endpoints remain private.

The committed database revision is the authority for every playback grant.
The request-start snapshot and the issuing Go-VOD's current revision must
match before PHP can delegate access. Album-only access stays on the Nextcloud
route because the policy schema does not track album collaborators. The
fixture also exercises explicit invalidation while a segment remains cached.

## Team Folder qualification

The clip that motivated this work is mounted by Team Folders. Its current
fallback to Nextcloud is intentional while the storage provider's authorization
changes are qualified. The ability to validate an existing grant across ACL
changes matters more than reusing the local home-storage results.

Team Folders edits folder permissions and file ACLs through its own manager.
Changes from the administrative CLI and the web controller both reach that
manager. Its audit events describe updates after the database write. The
ordinary file-write and share-removal hooks do not bracket all of these
updates. A cache that uses those hooks alone can continue serving a grant
under an earlier ACL.

The test fixture accepts `--teamfolders-app` to set up the installed Team
Folders app on synthetic data. It verifies that denying a recipient's file
read through the supported CLI also denies their next request for the
already-generated segment. A Team Folders fast-path trial must first prove
that the recipient used Go-VOD immediately before revocation. Serving the
same clip through the fallback by itself is only baseline evidence.

The opt-in lab uses a generation updated by database triggers in the same
transaction as Team Folder ACL, folder mapping and local group membership
changes. A read-only process serves just the generation over a private Unix
socket. PHP samples it before Nextcloud starts the request. Go-VOD reads the
generation at issuance, at segment authorization, and before the first
successful response byte. Losing the reader denies fast-path access.

The lab verifies commit and rollback behavior separately on SQLite and
PostgreSQL 15. Bulk authentication-token removal, account disablement,
share changes and file revision changes also advance the generation.
Ordinary token activity and unrelated preference updates are excluded.
A grant uses the earlier of its normal expiry and any explicit expiry
reported by the authenticated browser or app token. Go tests cover stale issuance, invalidation of an existing
grant and failure of the policy reader. The first end-to-end SQLite candidate
served a real Team Folder segment through Go-VOD and denied the first request
after an ACL change. The full `make playback-team-session-check` run tests
both folder-wide and file-level access changes using a fresh PostgreSQL database.

The original playback problem involved a locally backed Team Folder assigned
to a database group, with advanced ACLs disabled. In the SQLite qualification,
an equivalent group-only folder served a cached segment through Go-VOD and
denied the first request after its group assignment was removed. Folder mappings to external
groups or Circles remain on the normal access path. A production rollout also
needs qualification of core token retirement and source revision changes
across the installed database, file and session providers.

### PostgreSQL qualification result

The full fixture passed on the Xavier with Nextcloud 35, PostgreSQL 15,
and the actual Team Folders app. For the same browser session and cached
Team Folder fragment, five warm reads through the grant-enabled PHP fallback had a median time to
first byte of 417.9 ms. Five warm reads on the Go-VOD route had a median
of 36.6 ms and returned identical bytes. This is a loopback measurement
of the request path, excluding network latency and encoding.

The first request after a file-level ACL change or removal of the
folder's group assignment returned an access error and no media.
An album-only collaborator played the clip through Nextcloud and lost
access on the first request after removal from the album.
The same run exercised logout, share removal, changing a public link's
password, expiry and renewal, source replacement and source deletion.
Links with scheduled expiry retained Nextcloud's per-request check.
The direct control test confirmed explicit grant revocation while the
same fragment was still cached.

### Single-node configuration

The automated reference is `make playback-team-session-check`. It builds
Go-VOD on the Xavier, creates an isolated Nextcloud and PostgreSQL database,
applies the policy schema, runs the gateway and tears down the test stack.
Set `PLAYBACK_APP` to installed Memories assets and `PLAYBACK_TEAM_APP`
to the Team Folders app directory. Set `PLAYBACK_NC_IMAGE` to a Nextcloud
image with PDO PostgreSQL, `PLAYBACK_WEB_IMAGE` to an nginx image and
`PLAYBACK_VOD_IMAGE` to a Go-VOD image with FFmpeg. The test creates
its own users and video. Choose a disk-backed `PLAYBACK_SCRATCH` when the
checkout is on RAM-backed storage. The full fixture uses ordinary source
reads. With the same settings, `make playback-bridge-check` checks that
a bridge worker opened the source, the cached fragment returns identical
bytes, and that explicit revocation or loss of the policy reader denies
access. It also checks the first segment read after source replacement and
deletion with a previously warmed grant.
The bridge can temporarily hold a Nextcloud file read lock. The full
fixture can also be run using the bridge by passing `--bridge` to the test
script, which then waits for that read lock when replacing or deleting
its synthetic source.

| Component | Configuration |
|---|---|
| PostgreSQL policy schema | Render with `scripts/playback-policy-schema postgresql --prefix oc_` using the instance's table prefix. Apply as the Nextcloud schema owner after app installation. |
| PostgreSQL reader | Grant the dedicated role CONNECT to the database, USAGE on the schema and SELECT on `oc_memories_playback_policy_active`. Nextcloud setup can remove the default CONNECT grant. Verify the role can read the view and cannot read the source ACL or token tables. |
| Revision reader | Run `playback-policy-socket.php` with a private Unix socket and a private JSON file containing the PDO DSN, reader credentials and table prefix. |
| PHP | Configure `playback-request-start.php` as `auto_prepend_file` and set `MEMORIES_PLAYBACK_POLICY_SOCKET` for the worker. Set `memories.vod.playback_key_file` and opt in to `memories.vod.playback_team_folders`. |
| Go-VOD | Set `GO_VOD_PLAYBACK_CONTROL_KEY_FILE` to the corresponding shared key and `GO_VOD_PLAYBACK_POLICY_SOCKET` to the same socket. Mount the control key and policy socket from a private directory. |
| Same-origin proxy | Use the route shape in `scripts/playback-lab-nginx.conf`. Forward only the playback cookie on matching segment requests. Return to the original Nextcloud URL when Go-VOD rejects the grant. Serve the browser over HTTPS so it accepts the Secure cookie. |

Keep the control key and the private `/vod` and `/playback-control/` routes
behind the application boundary. Stop accepting fast-path requests at the
proxy before removing the schema or permission reader during maintenance.
