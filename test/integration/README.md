# Integration tests

Unit tests live next to the code (`internal/**`). This directory is reserved for
tests that need more than the Go runtime.

## What will live here

| Test | Needs | Phase |
|---|---|---|
| `register` against the live API | a real node token | 2 |
| MASQUE handshake + TUN | FreeBSD with `/dev/tun` | 1 |
| End-to-end LAN reachability | an OPNsense host and a Mesh client | 4 |

## Rules

- Never commit tokens. Read them from a file passed by path or from stdin.
- Tests that reach the internet are skipped unless `CFMESH_INTEGRATION=1`.
- Every integration test must print what it did, so failures are diagnosable
  from CI logs.

## Manual smoke test (Phase 1+)

```sh
export CFMESH_INTEGRATION=1
go test ./test/integration/... -v -run TestRegister
```
