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
    $model = new \OPNsense\CloudflareMesh\CloudflareMesh();
    return (string)$model->general->enabled === '1';
}

function cloudflaremesh_services()
{
    $services = [];

    if (!cloudflaremesh_enabled()) {
        return $services;
    }

    $services[] = [
        'description' => gettext('Cloudflare Mesh'),
        'configd' => [
            'restart' => ['cloudflaremesh restart'],
            'start' => ['cloudflaremesh start'],
            'stop' => ['cloudflaremesh stop'],
        ],
        'name' => 'cloudflaremesh',
        /*
         * One daemon runs per node, so a single PID does not describe the
         * service. The supervisor written by `cfmesh service start` owns this
         * file (phase 2); until then the widget reports the service as stopped.
         */
        'pidfile' => '/var/run/cfmesh.pid',
    ];

    return $services;
}

/**
 * Register the cfm* TUN devices so they can be assigned as interfaces,
 * following the WireGuard integration model.
 */
function cloudflaremesh_devices()
{
    return [[
        'configurable' => false,
        'pattern' => '^cfm',
        'spoofmac' => false,
        'type' => 'cloudflaremesh',
        'volatile' => true,
    ]];
}

function cloudflaremesh_syslog()
{
    return [
        'cloudflaremesh' => ['facility' => ['cfmesh']],
    ];
}

function cloudflaremesh_configure()
{
    return [
        'bootup' => ['cloudflaremesh_configure_do'],
        'newwanip' => ['cloudflaremesh_configure_do'],
    ];
}

function cloudflaremesh_configure_do($verbose = false)
{
    if (!cloudflaremesh_enabled()) {
        return;
    }

    service_log('Starting Cloudflare Mesh...', $verbose);
    (new \OPNsense\Core\Backend())->configdRun('cloudflaremesh start');
}
