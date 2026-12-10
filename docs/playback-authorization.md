# HLS playback authorization

Nextcloud authorizes access to the source file. For eligible HLS streams,
it can delegate that decision briefly to Go-VOD so segment requests skip
PHP startup and file resolution. The existing Memories controller serves
playlists and remains the fallback for segment requests.

## Request flow

1. **Authorize.** PHP reads the committed policy revision before Nextcloud
   loads the session. The controller checks that the revision is still
   current, samples Go-VOD's issuance epoch, and resolves the file with
   its usual access checks.
2. **Issue.** Over the private connection, Memories sends the epoch and
   authorized file revision to Go-VOD. Go-VOD verifies the epoch, binds an
   opaque grant to the existing stream and file revision, and stores its
   hash. Memories returns the grant in a Secure, HttpOnly, path-scoped cookie.
3. **Serve.** For eligible fragment requests, the gateway sends only the
   grant cookie to Go-VOD. Go-VOD verifies the grant and current policy
   before releasing bytes. The source file still comes from the existing
   Go-VOD bridge or source-file endpoint.
4. **Fall back.** If the cookie is absent, Go-VOD rejects the grant, or the
   delegated endpoint is unavailable, the gateway sends the original
   request and credentials to the Memories controller for authorization.

## Policy and revocation

Permission, authentication, and file changes covered by the policy
triggers advance a shared generation in the same transaction as the change.
Go-VOD discards grants when it sees a new generation. It also checks the
policy again after waiting for a fragment to become ready. A request that
started under an older generation cannot mint a grant under the new one.

Delegation requires an access path covered by the policy triggers. Eligible
paths include local files, local shares, and opted-in Team Folders backed
by local database groups. Grants expire within one minute.

## Deployment

Route each stream's private requests and fragment requests to the same
Go-VOD instance. The stream manager and its grants live in that process.

| Component | Configuration |
|---|---|
| Database | Generate the policy SQL with `scripts/playback-policy-schema postgresql --prefix oc_`, substituting the instance's table prefix. Apply it as the Nextcloud table owner. |
| Policy reader | Run `scripts/playback-policy-socket.php SOCKET DATABASE_CONFIG_FILE`. The JSON configuration contains `dsn`, `user`, `password`, and optionally `prefix`. The database role needs CONNECT, schema USAGE, and SELECT on the active policy view. |
| PHP | Set `scripts/playback-request-start.php` as `auto_prepend_file`. Set `MEMORIES_PLAYBACK_POLICY_SOCKET` and `memories.vod.playback_key_file` to the private socket and shared key paths, respectively. |
| Go-VOD | Set `GO_VOD_PLAYBACK_POLICY_SOCKET` and `GO_VOD_PLAYBACK_CONTROL_KEY_FILE` to the same reader socket and shared key. Keep `/vod` and `/playback-control/` private. |
| HTTPS gateway | Use [the test gateway configuration](../scripts/playback-lab-nginx.conf) as a reference for the media route and fallback. |

After configuring the components, turn on **Enable HLS playback grants**
under **Memories → Transcoder** in Nextcloud’s administration settings.
The switch is off by default. Turning it off makes the policy reader reject
existing grants and returns segment requests to Nextcloud.

To include eligible Team Folders, install the Team Folders app, generate the
schema with `--team-folders`, and set `memories.vod.playback_team_folders`
to `true`. Without those policy triggers, Team Folder requests use the
Nextcloud controller.
