// Package version exposes build metadata injected at link time.
package version

// Values overridden with -ldflags at build time.
var (
	Version   = "dev"
	Commit    = "unknown"
	BuildTime = "unknown"
)

// Agent is the Cloudflare One Client version this daemon is wire-compatible
// with. Bump it when a newer client is validated.
const Agent = "2026.9.3927.0"

// String returns a human readable version line.
func String() string {
	return Version + " (" + Commit + ", " + BuildTime + ")"
}
