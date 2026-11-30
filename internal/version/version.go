// Package version carries build metadata injected at link time.
package version

// These values are overridden via -ldflags at build time:
//
//	go build -ldflags "-X .../internal/version.Version=1.2.3"
var (
	// Version is the semantic version of the binary.
	Version = "dev"
	// Commit is the git revision the binary was built from.
	Commit = "unknown"
	// BuildTime is the RFC 3339 timestamp of the build.
	BuildTime = "unknown"
)

// String returns a human readable version line.
func String() string {
	return Version + " (" + Commit + ", " + BuildTime + ")"
}
