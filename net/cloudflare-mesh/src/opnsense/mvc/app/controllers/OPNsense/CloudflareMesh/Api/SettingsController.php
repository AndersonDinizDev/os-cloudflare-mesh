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

namespace OPNsense\CloudflareMesh\Api;

use OPNsense\Base\ApiMutableModelControllerBase;
use OPNsense\CloudflareMesh\CloudflareMesh;
use OPNsense\Core\Backend;

class SettingsController extends ApiMutableModelControllerBase
{
    protected static $internalModelName = 'settings';
    protected static $internalModelClass = '\OPNsense\CloudflareMesh\CloudflareMesh';

    public function searchNodeAction()
    {
        $result = $this->searchBase('nodes.node', null, 'name');
        if (!isset($result['rows']) || !is_array($result['rows'])) {
            return $result;
        }

        $model = new CloudflareMesh();
        $status = $model->status();
        foreach ($result['rows'] as &$row) {
            $uuid = $row['uuid'] ?? '';
            $entry = $status[$uuid] ?? null;
            $row['registered'] = $model->isRegistered($uuid);
            $row['connected'] = $entry !== null && !empty($entry['connected']);
            $row['interface'] = $entry['interface'] ?? '';
            $row['last_error'] = $entry['last_error'] ?? '';
            unset($row['token']);
        }
        unset($row);

        return $result;
    }

    public function getNodeAction($uuid = null)
    {
        return $this->getBase('node', 'nodes.node', $uuid);
    }

    public function addNodeAction()
    {
        $result = $this->addBase('node', 'nodes.node');
        return $this->finishNodeSave($result, $this->request->getPost('node'), $result['uuid'] ?? '');
    }

    public function setNodeAction($uuid = null)
    {
        $result = $this->setBase('node', 'nodes.node', $uuid);
        return $this->finishNodeSave($result, $this->request->getPost('node'), $uuid);
    }

    public function delNodeAction($uuid)
    {
        $model = $this->getModel();
        $backend = new Backend();

        foreach (array_filter(array_map('trim', explode(',', (string)$uuid))) as $item) {
            if (!$model->isRegistered($item)) {
                continue;
            }
            $backend->configdpRun('cloudflaremesh stop-node', [$item]);
            $result = $model->unregisterNode($item);
            if ($result['status'] !== 'ok') {
                return ['result' => 'failed', 'message' => $result['message']];
            }
        }

        return $this->delBase('nodes.node', $uuid);
    }

    public function toggleNodeAction($uuid, $enabled = null)
    {
        return $this->toggleBase('nodes.node', $uuid, $enabled);
    }

    private function finishNodeSave(array $result, $payload, $uuid)
    {
        if (($result['result'] ?? '') !== 'saved') {
            return $result;
        }

        $token = is_array($payload) ? trim((string)($payload['token'] ?? '')) : '';
        if ($token === '') {
            return $result;
        }

        $result['registration'] = (new CloudflareMesh())->registerNode($uuid, $token);
        return $result;
    }
}
