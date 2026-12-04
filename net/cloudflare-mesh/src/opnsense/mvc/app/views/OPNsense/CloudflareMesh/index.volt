<script>
    function setUnregisterVisible(registered) {
        $('#node-actions').toggle(registered === true);
    }

    function refreshTokenPlaceholder() {
        ajaxGet('/api/cloudflaremesh/status/status', {}, function(data) {
            var registered = data && data.nodes && data.nodes.length > 0;
            setUnregisterVisible(registered);
            $('#cloudflaremesh\\.token').attr(
                'placeholder',
                registered ? '••••••••••••••••' : "{{ lang._('Paste the node token') }}"
            );
        });
    }

    $(document).ready(function() {
        mapDataToFormUI({'frmNode': '/api/cloudflaremesh/settings/get'}).done(function() {
            updateServiceControlUI('cloudflaremesh');
            refreshTokenPlaceholder();
        });

        $('#unregisterAct').on('click', function() {
            BootstrapDialog.confirm({
                type: BootstrapDialog.TYPE_WARNING,
                title: "{{ lang._('Unregister node') }}",
                message: "{{ lang._('This removes the Cloudflare replica and stops the tunnel. The local node settings are kept. Continue?') }}",
                callback: function(result) {
                    if (!result) {
                        return;
                    }
                    ajaxCall('/api/cloudflaremesh/settings/unregister', {}, function(data) {
                        var ok = data && data.result === 'unregistered';
                        BootstrapDialog.show({
                            type: ok ? BootstrapDialog.TYPE_INFO : BootstrapDialog.TYPE_WARNING,
                            title: "{{ lang._('Unregister node') }}",
                            message: $('<div/>').text(
                                (data && data.message) ||
                                (ok ? "{{ lang._('Node unregistered.') }}" : "{{ lang._('Unable to unregister the node.') }}")
                            )
                        });
                        if (ok) {
                            $('#cloudflaremesh\\.token').val('');
                            refreshTokenPlaceholder();
                            updateServiceControlUI('cloudflaremesh');
                        }
                    });
                }
            });
        });

        $("#reconfigureAct").SimpleActionButton({
            onPreAction: function() {
                var dfObj = new $.Deferred();
                saveFormToEndpoint("/api/cloudflaremesh/settings/set", 'frmNode', function(data) {
                    if (data.registration && data.registration.status !== 'ok') {
                        BootstrapDialog.show({
                            type: BootstrapDialog.TYPE_WARNING,
                            title: "{{ lang._('Registration failed') }}",
                            message: $('<div/>').text(data.registration.message || "{{ lang._('Unknown error') }}")
                        });
                        dfObj.reject();
                    } else {
                        $('#cloudflaremesh\\.token').val('');
                        refreshTokenPlaceholder();
                        dfObj.resolve();
                    }
                }, true, function() {
                    dfObj.reject();
                });
                return dfObj;
            },
            onAction: function() {
                updateServiceControlUI('cloudflaremesh');
                refreshTokenPlaceholder();
            }
        });
    });
</script>

<div class="content-box">
    <div class="col-md-12 __mt">
        <p class="text-muted">
            {{ lang._('Configure this firewall as a Cloudflare Mesh node. Paste the node token from the Cloudflare panel and click Apply. The token is used once and never stored.') }}
        </p>
    </div>
</div>

<div class="content-box">
    {{ partial("layout_partials/base_form", ['fields': formNode, 'id': 'frmNode']) }}
</div>

{{ partial('layout_partials/base_apply_button', {'data_endpoint': '/api/cloudflaremesh/service/reconfigure', 'data_service_widget': 'cloudflaremesh'}) }}

<div id="node-actions" class="content-box" style="display: none; margin-top: 15px;">
    <div style="padding: 15px 20px;">
        <h3 style="margin-top: 0;">{{ lang._('Node actions') }}</h3>
        <p class="text-muted">{{ lang._('Remove this node from Cloudflare and stop the tunnel. The local settings are kept.') }}</p>
        <div class="text-right" style="margin-top: 10px;">
            <button id="unregisterAct" type="button" class="btn btn-danger">
                <span class="fa fa-unlink"></span> {{ lang._('Unregister') }}
            </button>
        </div>
    </div>
</div>
