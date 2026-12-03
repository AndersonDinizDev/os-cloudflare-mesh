<script>
    function refreshTokenPlaceholder() {
        ajaxGet('/api/cloudflaremesh/status/status', {}, function(data) {
            var registered = data && data.nodes && data.nodes.length > 0;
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
