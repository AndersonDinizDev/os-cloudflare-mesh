<div class="page-head">
  <h2>{{ lang._('Cloudflare Mesh') }}</h2>
</div>

<div class="content-box" id="cloudflaremesh-overview">
  <div class="content-box-main">
    <p>{{ lang._('This plugin connects the firewall to a Cloudflare Mesh network as a node, using MASQUE/QUIC (Connect-IP). Each configured node creates an assignable TUN interface named') }}
      <code>cfm0</code>, <code>cfm1</code>, …</p>

    <p>{{ lang._('Node configuration, enrollment and status panels are added in phase 3 of the build plan. Until then this page only confirms that the plugin is installed and reachable through the menu.') }}</p>

    <table class="table table-condensed">
      <tbody>
        <tr>
          <th style="width: 220px;">{{ lang._('Status') }}</th>
          <td><span class="text-muted">{{ lang._('Not configured yet') }}</span></td>
        </tr>
        <tr>
          <th>{{ lang._('Daemon') }}</th>
          <td><code>/usr/local/sbin/cfmesh</code></td>
        </tr>
        <tr>
          <th>{{ lang._('Configuration') }}</th>
          <td><code>/usr/local/etc/cloudflaremesh/</code></td>
        </tr>
      </tbody>
    </table>
  </div>
</div>
