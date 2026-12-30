<?php

declare(strict_types=1);

/**
 * @license AGPL-3.0-or-later
 *
 * Load as PHP's auto_prepend_file to sample policy before Nextcloud loads
 * the session and resolves playback permissions.
 */

$vodPolicySocket = getenv('MEMORIES_PLAYBACK_POLICY_SOCKET');
if ($vodPolicySocket && preg_match('#/apps/memories/api/video/transcode/[a-fA-F0-9]+/[0-9]+/[^/?]+\.(?:m3u8|m4s)(?:\?|$)#D', $_SERVER['REQUEST_URI'] ?? '')) {
    $vodPolicyPeer = @stream_socket_client('unix://'.$vodPolicySocket, timeout: .15);
    if (false !== $vodPolicyPeer) {
        stream_set_timeout($vodPolicyPeer, 0, 150000);
        $vodPolicyRevision = fgets($vodPolicyPeer, 64);
        fclose($vodPolicyPeer);
        // Without a valid revision the controller serves ordinary playback.
        if (false !== $vodPolicyRevision && preg_match('/^[a-f0-9]{32}:[0-9]{1,20}\n$/D', $vodPolicyRevision)) {
            define('MEMORIES_PLAYBACK_REQUEST_POLICY', trim($vodPolicyRevision));
        }
        unset($vodPolicyRevision);
    }
    unset($vodPolicyPeer);
}
unset($vodPolicySocket);
