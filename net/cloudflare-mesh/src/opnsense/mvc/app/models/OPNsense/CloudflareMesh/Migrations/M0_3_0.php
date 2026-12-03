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

namespace OPNsense\CloudflareMesh\Migrations;

use OPNsense\Base\BaseModelMigration;
use OPNsense\Core\Config;

class M0_3_0 extends BaseModelMigration
{
    public function run($model)
    {
        parent::run($model);

        $config = Config::getInstance()->object();
        if (!isset($config->OPNsense->CloudflareMesh->nodes->node)) {
            return;
        }

        $old = $config->OPNsense->CloudflareMesh->nodes->node[0];
        $model->uuid = (string)$old->attributes()['uuid'];
        $model->enabled = (string)$old->enabled;
        $model->name = (string)$old->name;
        $model->description = (string)$old->description;
        $model->mtu = (string)$old->mtu;
        $model->reconnect = (string)$old->reconnect;

        if ((string)$model->reconnect === '') {
            $model->reconnect = '5';
        }
    }
}
