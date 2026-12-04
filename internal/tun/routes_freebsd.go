//go:build freebsd

package tun

import "os/exec"

// NewRoutes returns the route manager for one interface.
func NewRoutes(ifName string) *Routes {
	return newRoutes(ifName,
		func(args ...string) (string, error) {
			out, err := exec.Command("/sbin/route", args...).CombinedOutput()
			return string(out), err
		},
		func(prefix string) (string, error) {
			out, err := exec.Command("/sbin/route", "-n", "get", prefix).CombinedOutput()
			return string(out), err
		},
	)
}
