<?php

/*
 * Copyright (C) 2026 Anderson Diniz
 * All rights reserved.
 *
 * Redistribution and use in source and binary forms, with or without
 * modification, are permitted provided that the following conditions are met:
 *
 * 1. Redistributions of source code must retain the above copyright notice,
 *    this list of conditions and the following disclaimer.
 *
 * 2. Redistributions in binary form must reproduce the above copyright
 *    notice, this list of conditions and the following disclaimer in the
 *    documentation and/or other materials provided with the distribution.
 *
 * THIS SOFTWARE IS PROVIDED ``AS IS'' AND ANY EXPRESS OR IMPLIED WARRANTIES,
 * INCLUDING, BUT NOT LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY
 * AND FITNESS FOR A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE
 * AUTHOR BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY,
 * OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF
 * SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS
 * INTERRUPTION) HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN
 * CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE)
 * ARISING IN ANY WAY OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE
 * POSSIBILITY OF SUCH DAMAGE.
 */

function cloudflaremesh_enabled()
{
    return (new \OPNsense\CloudflareMesh\CloudflareMesh())->isEnabled();
}

function cloudflaremesh_services()
{
    $services = [];
    $model = new \OPNsense\CloudflareMesh\CloudflareMesh();

    if (!$model->isEnabled()) {
        return $services;
    }

    $uuid = $model->nodeUuid();
    $services[] = [
        'description' => sprintf('%s %s', gettext('Cloudflare Mesh'), htmlspecialchars((string)$model->name)),
        'configd' => [
            'start' => ['cloudflaremesh start-node ' . $uuid],
            'restart' => ['cloudflaremesh restart-node ' . $uuid],
            'stop' => ['cloudflaremesh stop-node ' . $uuid],
        ],
        'name' => 'cloudflaremesh',
        'id' => $uuid,
        'pidfile' => '/var/run/cfmesh-' . $uuid . '.pid',
    ];

    return $services;
}

function cloudflaremesh_device_name()
{
    $model = new \OPNsense\CloudflareMesh\CloudflareMesh();
    if (!$model->isEnabled()) {
        return '';
    }
    $path = sprintf('/usr/local/etc/cloudflaremesh/nodes/%s.json', $model->nodeUuid());
    if (!is_file($path)) {
        return '';
    }
    $node = json_decode((string)@file_get_contents($path), true);
    return is_array($node) && !empty($node['interface_name']) ? (string)$node['interface_name'] : '';
}

function cloudflaremesh_device_configure($device)
{
    $model = new \OPNsense\CloudflareMesh\CloudflareMesh();
    if (!$model->isEnabled()) {
        return;
    }

    $command = sprintf('/usr/local/sbin/cfmesh service start --uuid %s 2>&1', escapeshellarg($model->nodeUuid()));
    exec($command, $output, $code);
    if ($code !== 0) {
        log_msg(sprintf('Cloudflare Mesh: unable to start %s: %s', $device, trim(implode(' ', $output))), LOG_ERR);
    }

    $deadline = microtime(true) + 5;
    while (microtime(true) < $deadline) {
        if (does_interface_exist($device)) {
            return;
        }
        usleep(200000);
    }
}

function cloudflaremesh_devices()
{
    $model = new \OPNsense\CloudflareMesh\CloudflareMesh();
    $names = [];
    $interface = cloudflaremesh_device_name();

    if ($interface !== '') {
        $name = (string)$model->name;
        $names[$interface] = [
            'descr' => sprintf('%s (Cloudflare Mesh - %s)', $interface, $name),
            'ifdescr' => $name,
            'name' => $interface,
        ];
    }

    return [[
        'configurable' => false,
        'pattern' => '^cfm',
        'spoofmac' => false,
        'type' => 'cloudflaremesh',
        'volatile' => true,
        'function' => 'cloudflaremesh_device_configure',
        'names' => $names,
    ]];
}

function cloudflaremesh_syslog()
{
    return [
        'cloudflaremesh' => ['facility' => ['cfmesh']],
    ];
}

function cloudflaremesh_xmlrpc_sync()
{
    return [[
        'description' => gettext('Cloudflare Mesh'),
        'section' => 'OPNsense.CloudflareMesh',
        'id' => 'cloudflaremesh',
        'services' => ['cloudflaremesh'],
    ]];
}

function cloudflaremesh_configure()
{
    return [
        'bootup' => ['cloudflaremesh_configure_do'],
        'newwanip' => ['cloudflaremesh_configure_do'],
        'vpn' => ['cloudflaremesh_configure_do'],
    ];
}

function cloudflaremesh_configure_do($verbose = false)
{
    service_log('Configuring Cloudflare Mesh...', $verbose);
    configd_run('cloudflaremesh configure');
    service_log("done.\n", $verbose);
}
