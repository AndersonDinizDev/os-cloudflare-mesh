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

namespace OPNsense\CloudflareMesh;

use OPNsense\Base\BaseModel;
use OPNsense\Core\Backend;

class CloudflareMesh extends BaseModel
{
    public function isEnabled()
    {
        return (string)$this->enabled === '1';
    }

    public function nodeUuid()
    {
        return (string)$this->uuid;
    }

    public function isRegistered($uuid)
    {
        return is_file('/usr/local/etc/cloudflaremesh/nodes/' . $uuid . '.json');
    }

    public function status()
    {
        $result = [];
        foreach (glob('/usr/local/etc/cloudflaremesh/nodes/*.json') ?: [] as $path) {
            $node = json_decode((string)@file_get_contents($path), true);
            if (!is_array($node) || empty($node['uuid'])) {
                continue;
            }
            $result[(string)$node['uuid']] = $this->nodeReport($node);
        }
        return $result;
    }

    private function nodeReport(array $node)
    {
        $uuid = (string)($node['uuid'] ?? '');
        $pidFile = (string)($node['pid_file'] ?? '');
        if ($pidFile === '') {
            $pidFile = '/var/run/cfmesh-' . $uuid . '.pid';
        }
        $pid = (int)trim((string)@file_get_contents($pidFile));
        $state = json_decode((string)@file_get_contents('/var/run/cfmesh-' . $uuid . '.state.json'), true);
        $updated = is_array($state) ? (strtotime((string)($state['updated_at'] ?? '')) ?: 0) : 0;
        $age = $updated > 0 ? max(0, time() - $updated) : 0;
        $stateConnected = is_array($state) && (bool)($state['connected'] ?? false);
        $stateFresh = $stateConnected && $updated > 0 && $age <= 30;
        $running = ($pid > 0 && $this->pidAlive($pid)) || $stateFresh;
        $registration = is_array($node['registration'] ?? null) ? $node['registration'] : [];
        $report = [
            'uuid' => $uuid,
            'name' => (string)($node['device_name'] ?? ''),
            'pid' => $pid,
            'status' => $running ? 'running' : 'stopped',
            'connected' => $stateConnected,
            'stale' => false,
            'interface' => '',
            'mesh_ipv4' => (string)($registration['client_ipv4'] ?? ''),
            'mesh_ipv6' => (string)($registration['client_ipv6'] ?? ''),
            'endpoint' => (string)($registration['endpoint_v4'] ?? ''),
            'mtu' => (int)($node['mtu'] ?? 0),
            'since' => null,
            'last_handshake' => null,
            'handshake_ms' => 0,
            'sessions' => 0,
            'bytes_in' => 0,
            'bytes_out' => 0,
            'packets_in' => 0,
            'packets_out' => 0,
            'last_error' => '',
            'state_age_seconds' => $age,
        ];
        if ($report['endpoint'] === '') {
            $report['endpoint'] = (string)($registration['endpoint_v6'] ?? '');
        }
        if (!is_array($state)) {
            $report['stale'] = true;
            $report['connected'] = false;
            return $report;
        }
        $report['interface'] = (string)($state['interface'] ?? '');
        $report['since'] = $state['since'] ?? null;
        $report['last_handshake'] = $state['last_handshake'] ?? null;
        $report['handshake_ms'] = (int)($state['handshake_ms'] ?? 0);
        $report['sessions'] = (int)($state['sessions'] ?? 0);
        $report['bytes_in'] = (int)($state['bytes_in'] ?? 0);
        $report['bytes_out'] = (int)($state['bytes_out'] ?? 0);
        $report['packets_in'] = (int)($state['packets_in'] ?? 0);
        $report['packets_out'] = (int)($state['packets_out'] ?? 0);
        $report['last_error'] = (string)($state['last_error'] ?? '');
        $report['stale'] = !$stateFresh || (
            (int)($state['pid'] ?? 0) > 0 && $pid > 0 && (int)($state['pid'] ?? 0) !== $pid
        );
        if ($report['stale']) {
            $report['connected'] = false;
        }
        return $report;
    }

    private function pidAlive($pid)
    {
        if ($pid <= 0) {
            return false;
        }
        if (function_exists('posix_kill')) {
            return @posix_kill($pid, 0);
        }
        if (function_exists('exec')) {
            $output = [];
            $code = 1;
            @exec('/bin/kill -0 ' . (int)$pid, $output, $code);
            return $code === 0;
        }
        return false;
    }

    public function registerNode($uuid, $token)
    {
        if ($uuid === '') {
            return ['status' => 'failed', 'message' => gettext('Node UUID is missing.')];
        }

        if ($this->isRegistered($uuid)) {
            (new Backend())->configdpRun('cloudflaremesh stop-node', [$uuid]);
            $removed = $this->unregisterNode($uuid);
            if ($removed['status'] !== 'ok') {
                return $removed;
            }
        }

        $tokenPath = tempnam(sys_get_temp_dir(), 'cfmesh-token-');
        if ($tokenPath === false) {
            return ['status' => 'failed', 'message' => gettext('Could not create the temporary token file.')];
        }
        @chmod($tokenPath, 0600);
        if (file_put_contents($tokenPath, trim($token)) === false) {
            @unlink($tokenPath);
            return ['status' => 'failed', 'message' => gettext('Could not write the temporary token file.')];
        }

        try {
            $output = trim((new Backend())->configdpRun('cloudflaremesh register', [
                $uuid,
                (string)$this->name,
                (string)$this->mtu,
                $tokenPath,
            ]));
        } finally {
            @unlink($tokenPath);
        }

        $decoded = json_decode($output, true);
        if (is_array($decoded) && isset($decoded['status'])) {
            return [
                'status' => $decoded['status'] === 'ok' ? 'ok' : 'failed',
                'message' => (string)($decoded['message'] ?? ''),
            ];
        }

        if (strpos($output, 'registered') === false) {
            return ['status' => 'failed', 'message' => $output];
        }
        return ['status' => 'ok', 'message' => $output];
    }

    public function unregisterNode($uuid)
    {
        $output = trim((new Backend())->configdpRun('cloudflaremesh unregister', [$uuid]));

        $decoded = json_decode($output, true);
        if (is_array($decoded) && isset($decoded['status'])) {
            return [
                'status' => $decoded['status'] === 'ok' ? 'ok' : 'failed',
                'message' => (string)($decoded['message'] ?? ''),
            ];
        }

        if (strpos($output, 'unregistered') === false) {
            return ['status' => 'failed', 'message' => $output];
        }
        return ['status' => 'ok', 'message' => $output];
    }
}
