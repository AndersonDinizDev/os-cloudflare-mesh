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
use OPNsense\Core\Backend;

class SettingsController extends ApiMutableModelControllerBase
{
    protected static $internalModelName = 'cloudflaremesh';
    protected static $internalModelClass = '\OPNsense\CloudflareMesh\CloudflareMesh';

    public function setAction()
    {
        $result = parent::setAction();
        if (($result['result'] ?? '') !== 'saved') {
            return $result;
        }

        $payload = $this->request->getPost('cloudflaremesh');
        $token = is_array($payload) ? trim((string)($payload['token'] ?? '')) : '';
        if ($token === '') {
            return $result;
        }

        $model = $this->getModel();
        $result['registration'] = $model->registerNode($model->nodeUuid(), $token);
        return $result;
    }

    public function unregisterAction()
    {
        if (!$this->request->isPost()) {
            return ['result' => 'failed'];
        }

        $model = $this->getModel();
        $uuid = $model->nodeUuid();
        if (!$model->isRegistered($uuid)) {
            return ['result' => 'not_registered'];
        }

        (new Backend())->configdpRun('cloudflaremesh stop-node', [$uuid]);
        $result = $model->unregisterNode($uuid);

        return [
            'result' => $result['status'] === 'ok' ? 'unregistered' : 'failed',
            'message' => $result['message'] ?? '',
        ];
    }
}
