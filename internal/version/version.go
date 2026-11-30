// Package version exposes build metadata injected at link time.
package version

// Values overridden with -ldflags at build time.
var (
	Version   = "dev"
	Commit    = "unknown"
	BuildTime = "unknown"
)

// String returns a human readable version line.
func String() string {
	return Version + " (" + Commit + ", " + BuildTime + ")"
}
