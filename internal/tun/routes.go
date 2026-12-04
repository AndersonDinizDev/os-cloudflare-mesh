package tun

import (
	"fmt"
	"net/netip"
	"strings"
)

// Routes installs and removes the routes that point at one interface.
type Routes struct {
	ifName  string
	run     func(args ...string) (string, error)
	lookup  func(prefix string) (string, error)
	applied map[netip.Prefix]bool
}

func newRoutes(ifName string, run func(args ...string) (string, error), lookup func(prefix string) (string, error)) *Routes {
	return &Routes{
		ifName:  ifName,
		run:     run,
		lookup:  lookup,
		applied: map[netip.Prefix]bool{},
	}
}

// Apply installs the prefixes that are not present yet.
func (r *Routes) Apply(prefixes []netip.Prefix) error {
	if r.run == nil {
		return nil
	}
	for _, prefix := range prefixes {
		if _, ok := r.applied[prefix]; ok {
			continue
		}
		if r.existsOnInterface(prefix) {
			r.applied[prefix] = false
			continue
		}
		out, err := r.run(routeAddArgs(prefix, r.ifName)...)
		if err != nil {
			if strings.Contains(out, "File exists") {
				r.applied[prefix] = false
				continue
			}
			return fmt.Errorf("route add %s: %w (%s)", prefix, err, strings.TrimSpace(out))
		}
		r.applied[prefix] = true
	}
	return nil
}

// Remove deletes the routes that Apply installed.
func (r *Routes) Remove() error {
	if r.run == nil {
		return nil
	}
	var firstErr error
	for prefix, owned := range r.applied {
		if !owned {
			continue
		}
		if out, err := r.run(routeDeleteArgs(prefix)...); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("route delete %s: %w (%s)", prefix, err, strings.TrimSpace(out))
		}
	}
	r.applied = map[netip.Prefix]bool{}
	return firstErr
}

func (r *Routes) existsOnInterface(prefix netip.Prefix) bool {
	if r.lookup == nil {
		return false
	}
	out, err := r.lookup(prefix.String())
	if err != nil {
		return false
	}
	return strings.Contains(out, "interface: "+r.ifName)
}

func routeAddArgs(prefix netip.Prefix, ifName string) []string {
	if prefix.Addr().Is6() {
		return []string{"add", "-inet6", prefix.String(), "-interface", ifName}
	}
	return []string{"add", "-net", prefix.String(), "-interface", ifName}
}

func routeDeleteArgs(prefix netip.Prefix) []string {
	if prefix.Addr().Is6() {
		return []string{"delete", "-inet6", prefix.String()}
	}
	return []string{"delete", "-net", prefix.String()}
}
