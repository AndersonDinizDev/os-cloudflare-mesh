// Package version exposes build metadata injected at link time.
package version

import "strings"

// Values overridden with -ldflags at build time.
var (
	Version   = "dev"
	Commit    = "unknown"
	BuildTime = "unknown"
)

// Agent is the Cloudflare One Client version this daemon is wire-compatible with.
const Agent = "2026.9.3927.0"

// String returns a human readable version line.
func String() string {
	parts := make([]string, 0, 2)
	for _, value := range []string{Commit, BuildTime} {
		if value != "" && value != "unknown" {
			parts = append(parts, value)
		}
	}
	if len(parts) == 0 {
		return Version
	}
	return Version + " (" + strings.Join(parts, ", ") + ")"
}
