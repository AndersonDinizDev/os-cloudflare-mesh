# Changelog

All notable changes to this project are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
and the project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Plugin skeleton following the `opnsense/plugins` layout: `Mk/`, `Makefile`,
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

### Notes

- `PLUGIN_DEPENDS` stays commented until the `net/cloudflare-mesh` port exists.
- Node keys live in the node configuration file (`0600`, root). A separate
  encrypted vault was dropped: the master key would sit beside the data with
  the same permissions, so it would not raise the bar.
