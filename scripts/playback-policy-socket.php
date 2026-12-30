<?php

declare(strict_types=1);

/**
 * @license AGPL-3.0-or-later
 *
 * Serve only the committed playback policy generation on a private Unix socket
 * using an account with SELECT access to the active policy view.
 */

if (PHP_SAPI !== 'cli' || 3 !== $argc) {
    exit("Usage: php playback-policy-socket.php SOCKET DATABASE_CONFIG_FILE\n");
}

[, $socket, $databaseConfig] = $argv;
$config = json_decode(file_get_contents($databaseConfig), true, flags: JSON_THROW_ON_ERROR);
$prefix = $config['prefix'] ?? 'oc_';
if (!preg_match('/^[a-z_][a-z0-9_]{0,21}$/D', $prefix)) {
    exit("Invalid database table prefix\n");
}

umask(0077);
$listener = stream_socket_server('unix://'.$socket);
if (false === $listener) {
    exit(1);
}
register_shutdown_function(static function () use ($socket): void {
    unlink($socket);
});

// Restarting the reader invalidates old grants even with the same generation.
$instance = bin2hex(random_bytes(16));
$pdo = null;
while (true) {
    $peer = @stream_socket_accept($listener, 1);
    if (false === $peer) {
        continue;
    }
    try {
        if (null === $pdo) {
            $pdo = new PDO($config['dsn'], $config['user'] ?? null, $config['password'] ?? null);
            if ('pgsql' === $pdo->getAttribute(PDO::ATTR_DRIVER_NAME)) {
                $pdo->exec('SET statement_timeout TO 150');
            } elseif ('sqlite' === $pdo->getAttribute(PDO::ATTR_DRIVER_NAME)) {
                $pdo->exec('PRAGMA query_only = ON');
                $pdo->exec('PRAGMA busy_timeout = 150');
            }
        }
        // An empty view means grants are disabled or a policy trigger is missing.
        $statement = $pdo->query("SELECT generation FROM {$prefix}memories_playback_policy_active");
        $generation = $statement->fetchColumn();
        $statement->closeCursor();
        if (false !== $generation && ctype_digit((string) $generation)) {
            fwrite($peer, $instance.':'.$generation."\n");
        }
    } catch (PDOException) {
        // Close without a revision so callers fall back. Reconnect on demand.
        $pdo = null;
    } finally {
        fclose($peer);
    }
}
