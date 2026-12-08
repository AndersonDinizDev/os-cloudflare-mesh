# Changelog

All notable changes to this project are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
and the project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Fixed

- The QUIC socket buffer now tries 3 MiB, then 2 MiB and 1 MiB. A 4 MiB request
  is rejected by the kernel on a default OPNsense (`kern.ipc.maxsockbuf`
  4262144) and the socket silently kept the 41 KiB default, which is worse than
  no tuning at all.

## [0.2.4] - 2026-12-08

### Changed

- The default interface MTU is now 1236 (was 1300), so OPNsense advertises
  MSS 1196 and full-size TCP segments stay inside the tunnel. A production path
  dropped packets above about 1236 bytes, which stalled large transfers.
- The QUIC socket buffer is now 4 MiB (was 1 MiB). The old value capped the
  tunnel around 22 Mbps at 300 ms of RTT; 4 MiB fits under the default
  `kern.ipc.maxsockbuf` and keeps the window open on high-latency paths.

## [0.2.3] - 2026-12-04

### Added

- The daemon installs the routes advertised by the device profile (Split
  Tunnels) that are not Cloudflare-internal, so a node reaches remote sites
  without a manual `route add`. Routes the daemon did not create are never
  touched, and every route it installs is removed when the node stops.

### Fixed

- The plugin starts the node before OPNsense configures the assigned
  interface, so the boot log no longer reports the Cloudflare Mesh interface
  as nonexistent.

## [0.2.0] - 2026-12-03

### Added

- The daemon publishes its live tunnel state to
  `/var/run/cfmesh-<uuid>.state.json` every 5 seconds (connection, handshake,
  latency, counters, interface and last error), so the GUI can tell a live
  tunnel from a running process.
- `cfmesh status --json` returns one report per node, merging the node
  configuration, the PID file and the state file; stale state is flagged and
  never reported as connected.
- `cfmesh service start|stop|restart --uuid <uuid>` operates on a single node,
  while the command without `--uuid` keeps the all-nodes behaviour.
- `cfmesh unregister --uuid <uuid>` deletes the replica through
  `DELETE /v0/reg/{id}` with the stored device token and removes the local
  node file only after the API accepts the removal.
- Tunnel statistics expose the last dial or pump error until the next
  successful connection.
- The node page is a single form (enabled, name, description, token, MTU and
  reconnect delay) for one node per firewall; the token is volatile and never
  stored. Save/Apply enrolls and starts the node; the live state is on the
  Status page and the API/CLI can unregister the replica.
- The token field shows masked dots when a node is already registered; the
  token itself is never displayed or stored.
- New registrations use the stable `cfm0` interface; an existing node keeps
  its UUID and local registration after the model migration.
- Model migrated from 0.2.0 to 0.3.0: the first node of the old list becomes
  the single node, preserving UUID, name, MTU and reconnect delay.
- Saving a node with a token enrolls it immediately: the token goes to a
  `0600` temporary file, `cfmesh register` runs through configd and the file
  is deleted in a `finally`. A failed enrollment keeps the node saved and
  shows the error, so the user can edit the node and paste the token again.
- The service reconciles from the model: only enabled and registered nodes are
  started, disabled or orphaned replicas are stopped, on apply, boot, WAN
  change and VPN events.
- `cfmesh register --json` and `cfmesh unregister --json` return a machine
  readable result; the GUI uses it to show the real Cloudflare error instead of
  an empty message when enrollment fails.
- The daemon adds the Mesh route `100.96.0.0/12` to the TUN on start and
  removes it on stop, like the NetBird agent and the official Cloudflare
  client; firewall rules remain an OPNsense decision.
- Daemons now log to syslog (tag `cfmesh`) in addition to the per-node file, so
  the plugin log page shows the tunnel output.
- The status page shows interface, Mesh address, connection state, handshake
  age, counters and the last error per node, refreshed every 5 seconds.
- Deleting a node stops its daemon and removes the Cloudflare replica before
  dropping the configuration.
- Package removal stops the daemons and deletes the node keys from
  `/usr/local/etc/cloudflaremesh` and the runtime state files.
  `pkg-descr`, `plugins.inc.d` hooks, configd actions and template targets.
- Menu entry under VPN, three ACL pages (view, administration, log).
- Syslog facility `cloudflaremesh` filtering the `cfmesh` program.
- `cfmesh` command line with `version`, `register`, `daemon` and `service`
  subcommands, written to be testable without touching the system.
- Node token parsing (base64 JSON with account tag, tunnel id and secret),
  accepting padded and URL-safe encodings.
- Node configuration model with atomic, `0600` writes and defaults applied on
  load.
- FreeBSD TUN backend: creates the interface, enables the address-family
  header, assigns IPv4/IPv6 and renames it to a deterministic `cfmN` name.
- MASQUE dialer over QUIC/HTTP3 with Connect-IP, TLS 1.3, client certificate
  from the enrollment and public-key pinning of the edge.
- Packet pump with reconnection, exponential backoff capped at 60 seconds and
  silent drop of packets a router cannot forward (TTL/Hop Limit <= 1).
- `daemon` subcommand now runs the tunnel: creates the device, writes the PID
  file, handles SIGTERM/SIGINT and returns cleanly.
- `register` subcommand enrolls the node against the Cloudflare API, generates
  the ECDSA identity, writes the node configuration with mode 0600 and never
  persists the node token.
- `service start|stop|restart` spawns one daemon per node through `daemon(8)`,
  with start/stop timeouts and SIGKILL fallback.
- Configd action `register` receives the token by file, never as an argument.
- Unit tests covering token parsing, configuration, service helpers, TUN name
  derivation, TLS pinning, endpoint selection, packet filtering and the
  reconnect loop.
- CI: gofmt, `go vet`, `go test -race`, golangci-lint, `php -l` and a plugin
  layout check.
- The Node page has a Node actions section with an Unregister action that
  stops the daemon, removes the Cloudflare replica and drops the local node
  keys while keeping the local settings.

### Packaging

- Added the FreeBSD port `net/cloudflare-mesh` and the plugin build scaffold
  (`Scripts/`, `Templates/`), so the daemon and the plugin are built as two
  packages instead of a manual file copy.
- The plugin package is versioned 0.2; the daemon dependency is enabled once
  the port package is published.
- The FreeBSD port builds the daemon with CGO disabled and injects the release
  version into the binary.

### Changed

- MASQUE connection now negotiates the `h3` ALPN (required by the edge),
  binds the UDP socket to the endpoint address family and requests a larger
  socket buffer.
- Keepalive follows the Cloudflare One Client (1s instead of 25s) and the
  default interface MTU is 1300, both measured against the official client.
- Derived TUN names are de-duplicated when the name is already taken, and
  interfaces left down by a previous run are reclaimed on start.
- Enrollment sends name, model, OS release, manufacturer and machine UUID so
  the Cloudflare panel can show the node instead of blank fields.
- The daemon reports device state every 30s (`devicestate`), so the panel shows
  the client version and tunnel counters. The device token needed for that is
  stored in the node file (`0600`), never logged.
- The reported `client_version` is the Cloudflare One Client version this
  daemon is wire-compatible with (`version.Agent`), the same approach used by
  other OPNsense VPN plugins. Remote diagnostics stay unimplemented.
- The tunnel exposes counters (bytes, packets, sessions, handshake latency)
  through `tunnel.Stats`, also used by the state report.
- The Connect-IP request mirrors the Cloudflare One Client: `http` scheme, `/`
  path, `pq-enabled`, `cf-client-version` and the node `vnet` header, and the
  session advertises the node addresses plus the profile include list.
- Enrollment parses and stores the virtual network and the include list.

### Fixed

- The status page reads the daemon state files directly, so a running tunnel
  is reported Online even when the web PHP cannot signal the PID; the
  read-only status API no longer depends on configd.
- The Node page's Unregister action uses the OPNsense `ajaxCall` helper, so
  the confirmation actually calls the API.
- Clean installs now complete the 0.3.0 model migration: the node name has a
  default and the migration ignores the absent legacy node list.
- **Cloudflare now records the node connection.** The edge only does it after
  the session carries its first packet, so the daemon sends an ICMP probe to
  the connectivity endpoint right after connecting. Without it the node stayed
  `down` and never received traffic.
- The probe repeats every 15s, because the edge drops a node connection that
  carries no packet for about half a minute; without it the node went down
  again shortly after connecting.
- The interface MTU is validated instead of silently defaulting to 1280, so a
  misconfigured node fails fast.

### Removed

- Unused `Endpoint.UseIPv6`, `service.ErrNotImplemented` and two unused service
  status values.
- HTTP/2 fallback was dropped from scope: the official client does not fall
  back either (measured with UDP 443 blocked, 02/12/2026).

### Notes

- `PLUGIN_DEPENDS` stays commented until the `net/cloudflare-mesh` port exists.
- Node keys live in the node configuration file (`0600`, root). A separate
  encrypted vault was dropped: the master key would sit beside the data with
  the same permissions, so it would not raise the bar.
