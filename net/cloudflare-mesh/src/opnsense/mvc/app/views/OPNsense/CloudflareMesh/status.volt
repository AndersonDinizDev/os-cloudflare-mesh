<script>
    function formatAge(value) {
        if (!value) {
            return '-';
        }
        var diff = Math.floor((Date.now() - new Date(value).getTime()) / 1000);
        if (isNaN(diff) || diff < 0) {
            return '-';
        }
        if (diff < 60) {
            return diff + 's';
        }
        if (diff < 3600) {
            return Math.floor(diff / 60) + 'm';
        }
        if (diff < 86400) {
            return Math.floor(diff / 3600) + 'h';
        }
        return Math.floor(diff / 86400) + 'd';
    }

    function refreshNodeStatus() {
        ajaxGet('/api/cloudflaremesh/status/status', {}, function(data) {
            var tbody = $('#node-status tbody').empty();
            var nodes = (data && data.nodes) ? data.nodes : [];

            if (nodes.length === 0) {
                tbody.append($('<tr/>').append(
                    $('<td colspan="8" class="text-muted"/>').text("{{ lang._('No registered nodes.') }}")
                ));
            }

            nodes.forEach(function(node) {
                var icon = 'fa-times-circle text-danger';
                var label = "{{ lang._('Stopped') }}";
                if (node.connected) {
                    icon = 'fa-check-circle text-success';
                    label = "{{ lang._('Online') }}";
                } else if (node.status === 'running') {
                    icon = 'fa-exclamation-circle text-warning';
                    label = "{{ lang._('Not connected') }}";
                }

                var row = $('<tr/>');
                row.append($('<td/>').text(node.name || node.uuid));
                row.append($('<td/>').text(node.interface || '-'));
                row.append($('<td/>').text(node.mesh_ipv4 || '-'));
                row.append($('<td/>').html('<span class="fa ' + icon + '"></span> ' + label));
                row.append($('<td/>').text(formatAge(node.last_handshake)));
                row.append($('<td/>').text(byteFormat(node.bytes_out || 0, 2)));
                row.append($('<td/>').text(byteFormat(node.bytes_in || 0, 2)));
                row.append($('<td/>').text(node.last_error || '-'));
                tbody.append(row);
            });

            updateServiceControlUI('cloudflaremesh');
        });
    }

    $(document).ready(function() {
        refreshNodeStatus();
        setInterval(refreshNodeStatus, 5000);
    });
</script>

<div class="content-box">
    <table id="node-status" class="table table-condensed table-hover table-striped table-responsive">
        <thead>
            <tr>
                <th>{{ lang._('Node') }}</th>
                <th>{{ lang._('Interface') }}</th>
                <th>{{ lang._('Mesh IPv4') }}</th>
                <th>{{ lang._('Status') }}</th>
                <th>{{ lang._('Handshake') }}</th>
                <th>{{ lang._('Sent') }}</th>
                <th>{{ lang._('Received') }}</th>
                <th>{{ lang._('Last error') }}</th>
            </tr>
        </thead>
        <tbody>
        </tbody>
    </table>
</div>
