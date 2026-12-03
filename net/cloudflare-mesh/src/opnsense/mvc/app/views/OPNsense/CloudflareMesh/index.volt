<script>
    $(document).ready(function() {
        $("#{{ formGridNode['table_id'] }}").UIBootgrid(
            {
                search: '/api/cloudflaremesh/settings/search_node/',
                get: '/api/cloudflaremesh/settings/get_node/',
                set: '/api/cloudflaremesh/settings/set_node/',
                add: '/api/cloudflaremesh/settings/add_node/',
                del: '/api/cloudflaremesh/settings/del_node/',
                toggle: '/api/cloudflaremesh/settings/toggle_node/'
            }
        );
    });
</script>

<div class="content-box">
    {{ partial('layout_partials/base_bootgrid_table', formGridNode) }}
</div>

{{ partial("layout_partials/base_dialog", ['fields': formDialogNode, 'id': formGridNode['edit_dialog_id'], 'label': lang._('Edit Cloudflare Mesh node')]) }}
