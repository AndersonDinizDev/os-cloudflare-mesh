# os-cloudflare-mesh

An [OPNsense](https://opnsense.org) plugin that connects the firewall to a private **Cloudflare Mesh** network as a node, using MASQUE/QUIC (Connect-IP). It registers the node with the token from the Cloudflare dashboard, creates the TUN interface `cfm0`, keeps the tunnel up and installs the routes. Routing, NAT and firewall stay with OPNsense.

[Português](README.pt-BR.md)

> **Status:** running in production on OPNsense 26.7, with signed packages `cloudflare-mesh-0.2.3` and `os-cloudflare-mesh-0.2_2`. Upstreaming to FreeBSD and OPNsense is pending. History in [CHANGELOG.md](CHANGELOG.md).

## Requirements

- OPNsense 26.7 (FreeBSD 15.1, amd64)
- Cloudflare account with Zero Trust enabled (the Free plan is enough)
- Device profile using MASQUE

## Installation

Packages come from a signed (RSA) repository. The firewall checks the catalogue with the public key, and a modified catalogue is rejected with `signature verification failure`.

```sh
mkdir -p /usr/local/etc/pkg/keys
cp repo.pub /usr/local/etc/pkg/keys/cloudflare-mesh.pub
```

```yaml
# /usr/local/etc/pkg/repos/cloudflare-mesh.conf
cloudflare-mesh: {
  url: "file:///root/repo",
  signature_type: "pubkey",
  pubkey: "/usr/local/etc/pkg/keys/cloudflare-mesh.pub",
  enabled: yes
}
```

```sh
pkg update
pkg install os-cloudflare-mesh
```

`pkg` installs the plugin and the daemon as a dependency. To distribute over the network, serve the repository folder over HTTPS. The signing private key stays off the firewall.

## Node

One node per firewall, configured in a single form: Enabled, Name, Description, Token, MTU and reconnect. The token is used for registration and is never stored in `config.xml`. High availability means the same token on another OPNsense, not two nodes on the same machine.

The **Stop** button is temporary: boot, WAN changes and VPN events reconcile and restart enabled nodes. To keep the node stopped, clear **Enabled** and click **Apply**.

**Node actions > Unregister** stops the daemon, removes the Cloudflare replica and deletes the local keys, keeping name, MTU, interface and rules. To reconnect, paste a new token and apply.

## Routes and firewall

- **Cloudflare dashboard:** CIDR routes that Cloudflare should deliver to the node, for example `192.168.1.0/24`. They live only in the dashboard.
- **Split Tunnels:** subnets the node should send into the tunnel. Registration returns the list in `include_routes`, and the daemon installs it via `cfmN`, removing it on stop. Cloudflare-internal ranges (`100.64.0.0/10`, `172.64.128.0/20`, `2606:4700:cf1::/48`, `2606:4700:0cf1::/48`) are skipped on purpose. After changing Split Tunnels, re-apply the node to refresh the list.
- **Mesh route:** the daemon installs `100.96.0.0/12` via `cfmN` on start and removes it on stop. No gateway or static route is needed.
- **Firewall:** in Interfaces > Assignments, assign `cfmN` with **Enable** and **Lock**. Without Enable the interface does not enter the ruleset and the rule is not applied. OPNsense blocks new interfaces by default.

## MTU

The node creates `cfmN` with MTU 1236, so OPNsense advertises MSS 1196 (1236 minus 40 for the IPv4 and TCP headers) to Mesh peers.

The value is deliberately conservative. The tunnel adds encapsulation, and on a measured production path packets above about 1236 bytes were dropped while smaller ones passed. With a larger MTU a full TCP segment never leaves the tunnel and the connection stalls on the first large transfer.

If a node still runs the old default (1300) or you raise the MTU, set **MSS 1236** on the `CLOUDFLARE` interface (Interfaces > CLOUDFLARE > MSS). That field takes the packet size, not the MSS: OPNsense subtracts 40 for IPv4.

If a connection opens and then stalls on a large transfer, this is the fix, not the firewall.

## Troubleshooting

- **Status "not running":** check `configctl cloudflaremesh status`, `pgrep -af cfmesh` and `/var/log/cloudflaremesh/`. `configctl cloudflaremesh configure` reconciles an enabled node.
- **Rule not in `pf`:** check **Enable** and **Lock** on the interface in Interfaces > Assignments.
- **Remote LAN unreachable:** check the CIDR in Split Tunnels, the route in Networking > Mesh > Routes and the rule on the `CLOUDFLARE` interface. The destination host must send its return traffic through OPNsense.
- **Split Tunnels changed and the route did not appear:** re-apply the node, because the list is read at registration.
- **403 from the API as a read-only user:** expected ACL behaviour.

## Layout

```
net/cloudflare-mesh/        plugin (Makefile, pkg-descr, src/)
ports/net/cloudflare-mesh/  FreeBSD port for the daemon
cmd/cfmesh/                 binary
internal/                   MASQUE daemon, TUN, registration, service, state
Mk/                         packaging rules
```

## Language

The GUI is in English, following OPNsense conventions (gettext in PHP, lang._ in Volt, labels in the XML forms). Translation comes after the plugin is accepted upstream.

## License

BSD 2-Clause. See [LICENSE](LICENSE).
