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
- Unit tests for version, token parsing, configuration and service helpers.
- CI: gofmt, `go vet`, `go test -race`, golangci-lint, `php -l` and a plugin
  layout check.

### Notes

- `register` and `daemon` validate input and exit with code 3 (not ready);
  the Cloudflare API call and the MASQUE tunnel are phase 1 and 2.
- `PLUGIN_DEPENDS` stays commented until the `net/cloudflare-mesh` port exists.
