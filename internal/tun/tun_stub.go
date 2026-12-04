//go:build !freebsd

package tun

import "fmt"

func newPlatform(_, _, ifName string, mtu int) (Device, error) {
	return nil, fmt.Errorf("%w: cannot create %s (mtu %d) on this platform", ErrUnsupported, ifName, mtu)
}
