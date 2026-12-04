package config

import "net/netip"

var cloudflareInternal = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("172.64.128.0/20"),
	netip.MustParsePrefix("2606:4700:cf1::/48"),
	netip.MustParsePrefix("2606:4700:0cf1::/48"),
}

// RemoteRoutes returns the profile routes a gateway must install, dropping the
// Cloudflare-internal ranges and entries that are not valid prefixes.
func RemoteRoutes(entries []string) (routes []netip.Prefix, ignored []string) {
	for _, entry := range entries {
		prefix, err := netip.ParsePrefix(entry)
		if err != nil {
			ignored = append(ignored, entry)
			continue
		}
		prefix = prefix.Masked()
		if internalPrefix(prefix) {
			ignored = append(ignored, entry)
			continue
		}
		routes = append(routes, prefix)
	}
	return routes, ignored
}

func internalPrefix(prefix netip.Prefix) bool {
	for _, reserved := range cloudflareInternal {
		if reserved.Contains(prefix.Addr()) && prefix.Bits() >= reserved.Bits() {
			return true
		}
	}
	return false
}
