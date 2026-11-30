//go:build !freebsd

package tun

import "fmt"

// newPlatform exists so the package builds and its portable tests run on Linux.
func newPlatform(_, _, ifName string, mtu int) (Device, error) {
	return nil, fmt.Errorf("%w: cannot create %s (mtu %d) on this platform", ErrUnsupported, ifName, mtu)
}
