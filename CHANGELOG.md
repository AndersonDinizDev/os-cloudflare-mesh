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
- Unit tests covering token parsing, configuration, service helpers, TUN name
  derivation, TLS pinning, endpoint selection, packet filtering and the
  reconnect loop.
- CI: gofmt, `go vet`, `go test -race`, golangci-lint, `php -l` and a plugin
  layout check.

### Notes

- `register` validates the token and exits with code 3; the Cloudflare API
  call and `service start/stop` are phase 2.
- `PLUGIN_DEPENDS` stays commented until the `net/cloudflare-mesh` port exists.
