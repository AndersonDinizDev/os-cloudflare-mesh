<script>
    $(document).ready(function() {
        updateServiceControlUI('cloudflaremesh');

        $("#node-grid").UIBootgrid(
            {
                search: '/api/cloudflaremesh/settings/search_node/',
                get: '/api/cloudflaremesh/settings/get_node/',
                set: '/api/cloudflaremesh/settings/set_node/',
                add: '/api/cloudflaremesh/settings/add_node/',
                del: '/api/cloudflaremesh/settings/del_node/',
                toggle: '/api/cloudflaremesh/settings/toggle_node/',
                options: {
                    formatters: {
                        nodeStatus: function(column, row, onRendered) {
                            var icon = 'fa-exclamation-circle text-warning';
                            var label = "{{ lang._('Offline') }}";
                            if (!row.registered) {
                                icon = 'fa-minus-circle text-muted';
                                label = "{{ lang._('Not registered') }}";
                            } else if (row.connected) {
                                icon = 'fa-check-circle text-success';
                                label = "{{ lang._('Online') }}";
                            }
                            var title = String(label).replace(/"/g, '&quot;');
                            if (onRendered) {
                                onRendered(function(cell) {
                                    $(cell.getElement()).find('[data-toggle="tooltip"]').tooltip({container: 'body'});
                                });
                            }
                            return '<div style="text-align:center"><span class="fa ' + icon + '" data-toggle="tooltip" title="' + title + '"></span></div>';
                        }
                    }
                }
            }
        );

        $("#node-grid").on('loaded.rs.jquery.bootgrid', function() {
            $('[data-toggle="tooltip"]').tooltip();
        });

        $("#reconfigureAct").SimpleActionButton({
            onAction: function() {
                updateServiceControlUI('cloudflaremesh');
                $("#node-grid").bootgrid('reload');
            }
        });

        $(document).ajaxComplete(function(event, xhr, settings) {
            if (!settings.url || settings.url.indexOf('/api/cloudflaremesh/settings/') === -1) {
                return;
            }
            if (settings.url.indexOf('add_node') === -1 && settings.url.indexOf('set_node') === -1) {
                return;
            }
            var data = xhr.responseJSON;
            if (!data || !data.registration || data.registration.status === 'ok') {
                return;
            }
            BootstrapDialog.show({
                type: BootstrapDialog.TYPE_WARNING,
                title: "{{ lang._('Registration failed') }}",
                message: $('<div/>').text(data.registration.message || "{{ lang._('Unknown error') }}")
            });
        });
    });
</script>

<div class="content-box">
    <table id="node-grid" class="table table-condensed table-hover table-striped table-responsive" data-editDialog="dialogNode">
        <thead>
            <tr>
                <th data-column-id="enabled" data-width="6em" data-formatter="rowtoggle">{{ lang._('Enabled') }}</th>
                <th data-column-id="name" data-type="string">{{ lang._('Name') }}</th>
                <th data-column-id="description" data-type="string" data-visible="false">{{ lang._('Description') }}</th>
                <th data-column-id="mtu" data-type="numeric" data-width="6em">{{ lang._('MTU') }}</th>
                <th data-column-id="registered" data-formatter="nodeStatus" data-width="6em" data-sortable="false">{{ lang._('Status') }}</th>
                <th data-column-id="interface" data-type="string" data-width="7em">{{ lang._('Interface') }}</th>
                <th data-column-id="commands" data-formatter="commands" data-width="8em" data-sortable="false">{{ lang._('Commands') }}</th>
                <th data-column-id="uuid" data-identifier="true" data-visible="false">{{ lang._('ID') }}</th>
            </tr>
        </thead>
        <tbody>
        </tbody>
        <tfoot>
            <tr>
                <td></td>
                <td colspan="6">
                    <button data-action="add" type="button" class="btn btn-xs btn-default"><span class="fa fa-plus"></span></button>
                    <button data-action="deleteSelected" type="button" class="btn btn-xs btn-default"><span class="fa fa-trash-o"></span></button>
                </td>
            </tr>
        </tfoot>
    </table>
</div>

{{ partial('layout_partials/base_apply_button', {'data_endpoint': '/api/cloudflaremesh/service/reconfigure', 'data_service_widget': 'cloudflaremesh'}) }}
{{ partial("layout_partials/base_dialog", ['fields': formDialogNode, 'id': 'dialogNode', 'label': lang._('Edit Cloudflare Mesh node')]) }}
