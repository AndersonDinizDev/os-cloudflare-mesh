//go:build !freebsd

package tun

// NewRoutes returns a no-op route manager outside FreeBSD.
func NewRoutes(string) *Routes {
	return newRoutes("", nil, nil)
}
