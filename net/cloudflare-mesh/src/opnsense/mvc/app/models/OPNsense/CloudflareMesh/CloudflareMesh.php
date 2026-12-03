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
        $raw = trim((new Backend())->configdRun('cloudflaremesh status-json'));
        $decoded = json_decode($raw, true);
        $result = [];
        if (!is_array($decoded) || !isset($decoded['nodes']) || !is_array($decoded['nodes'])) {
            return $result;
        }
        foreach ($decoded['nodes'] as $entry) {
            if (isset($entry['uuid']) && is_string($entry['uuid'])) {
                $result[$entry['uuid']] = $entry;
            }
        }
        return $result;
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
