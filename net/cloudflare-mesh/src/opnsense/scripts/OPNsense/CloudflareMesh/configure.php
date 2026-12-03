#!/usr/local/bin/php
<?php

require_once('script/load_phalcon.php');
require_once('util.inc');
require_once('config.inc');

function cfmesh(array $args)
{
    $command = escapeshellarg('/usr/local/sbin/cfmesh');
    foreach ($args as $arg) {
        $command .= ' ' . escapeshellarg((string)$arg);
    }
    exec($command . ' 2>&1', $output, $code);
    return [$code, trim(implode("\n", $output))];
}

function registered_nodes()
{
    $nodes = [];
    foreach (glob('/usr/local/etc/cloudflaremesh/nodes/*.json') ?: [] as $path) {
        $nodes[] = basename($path, '.json');
    }
    return $nodes;
}

$model = new \OPNsense\CloudflareMesh\CloudflareMesh();
$action = $argv[1] ?? 'apply';

if (!in_array($action, ['start', 'apply', 'reload', 'restart', 'stop', 'status'], true)) {
    fwrite(STDERR, "unknown action: " . $action . "\n");
    exit(1);
}

if ($action === 'status') {
    [$code, $output] = cfmesh(['status', '--json']);
    $decoded = json_decode($output, true);
    $running = false;
    if (is_array($decoded) && isset($decoded['nodes']) && is_array($decoded['nodes'])) {
        foreach ($decoded['nodes'] as $entry) {
            if (!empty($entry['connected']) || ($entry['status'] ?? '') === 'running') {
                $running = true;
                break;
            }
        }
    }
    echo $running ? "Cloudflare Mesh is running\n" : "Cloudflare Mesh is not running\n";
    exit(0);
}

$failed = false;

if ($action === 'stop' || $action === 'restart') {
    [$code, $output] = cfmesh(['service', 'stop']);
    if ($code !== 0) {
        $failed = true;
        fwrite(STDERR, $output . "\n");
    }
}

if ($action === 'stop') {
    exit($failed ? 1 : 0);
}

$uuid = $model->nodeUuid();
$registered = registered_nodes();
$desired = $model->isEnabled() && in_array($uuid, $registered, true);

foreach ($registered as $other) {
    if ($other === $uuid) {
        continue;
    }
    [$code, $output] = cfmesh(['service', 'stop', '--uuid', $other]);
    if ($code !== 0) {
        $failed = true;
        fwrite(STDERR, $output . "\n");
    }
}

if (in_array($uuid, $registered, true)) {
    if ($desired) {
        [$code, $output] = cfmesh(['service', 'start', '--uuid', $uuid]);
    } else {
        [$code, $output] = cfmesh(['service', 'stop', '--uuid', $uuid]);
    }
    if ($code !== 0) {
        $failed = true;
        fwrite(STDERR, $output . "\n");
    }
}

exit($failed ? 1 : 0);
