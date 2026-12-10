# HLS playback grants

Playback grants let Go-VOD serve HLS initialization fragments and media
segments after Memories checks the viewer's access to the file. When the
grant expires, the gateway sends the next request through Nextcloud to
reauthorize playback.

A Secure, HttpOnly cookie carries the opaque grant. Go-VOD binds it to one
stream and file revision, stores its hash, and checks the committed policy
revision before sending media. ACL, membership, share, authentication, and
file changes advance the revision in the same database transaction. A
request that starts under an earlier revision cannot issue a grant.

Eligible requests include local users, original local shares, and opted-in
Team Folders backed by local database groups. Album access and mounts with
other permission providers use the existing Nextcloud controller.

## Configure a single-host deployment

| Component | Configuration |
|---|---|
| Policy schema | Generate SQL with `scripts/playback-policy-schema postgresql --prefix oc_`, substituting the instance's table prefix. Apply it as the Nextcloud table owner. |
| Policy reader | Run `scripts/playback-policy-socket.php SOCKET DATABASE_CONFIG_FILE`. The JSON configuration supplies `dsn`, `user`, `password`, and optionally `prefix`. Grant the role database CONNECT, schema USAGE, and SELECT on the `memories_playback_policy_active` view with the instance's prefix. |
| PHP | Set `scripts/playback-request-start.php` as the `auto_prepend_file` and set `MEMORIES_PLAYBACK_POLICY_SOCKET` to the private Unix socket. |
| Go-VOD | Set `GO_VOD_PLAYBACK_CONTROL_KEY_FILE` to a shared secret file readable by PHP and Go-VOD. Set `GO_VOD_PLAYBACK_POLICY_SOCKET` to the same policy socket. |
| HTTPS gateway | Use the route in `scripts/playback-lab-nginx.conf` as a reference. Forward only the playback cookie on matching segment requests. On rejection or backend outage, pass the original request and credentials to Nextcloud. Keep `/vod` and `/playback-control/` private. |

After verifying that the policy reader and gateway are reachable, set
`memories.vod.playback_key_file` to the PHP-side path of the shared key.
Set `memories.vod.playback_team_folders` to `true` to enable grants on
eligible Team Folders.

Stopping the policy reader makes Go-VOD reject grants and sends requests
back through Nextcloud. Remove the two app settings before removing the
proxy route or database policy objects.
