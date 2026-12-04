package config

import (
	"net/netip"
	"reflect"
	"testing"
)

func TestRemoteRoutes(t *testing.T) {
	entries := []string{
		"100.96.0.0/12",
		"2606:4700:cf1:1000::/64",
		"100.64.0.0/12",
		"2606:4700:cf1:5000::/64",
		"172.64.128.0/20",
		"2606:4700:0cf1::/48",
		"10.99.99.0/24",
		"192.168.1.0/24",
		"not-a-prefix",
	}

	routes, ignored := RemoteRoutes(entries)

	wantRoutes := []netip.Prefix{
		netip.MustParsePrefix("10.99.99.0/24"),
		netip.MustParsePrefix("192.168.1.0/24"),
	}
	if !reflect.DeepEqual(routes, wantRoutes) {
		t.Fatalf("routes = %v, want %v", routes, wantRoutes)
	}

	wantIgnored := []string{
		"100.96.0.0/12",
		"2606:4700:cf1:1000::/64",
		"100.64.0.0/12",
		"2606:4700:cf1:5000::/64",
		"172.64.128.0/20",
		"2606:4700:0cf1::/48",
		"not-a-prefix",
	}
	if !reflect.DeepEqual(ignored, wantIgnored) {
		t.Fatalf("ignored = %v, want %v", ignored, wantIgnored)
	}
}

func TestRemoteRoutesMasksHostBits(t *testing.T) {
	routes, ignored := RemoteRoutes([]string{"10.20.30.40/24"})
	if len(ignored) != 0 {
		t.Fatalf("ignored = %v, want none", ignored)
	}
	if len(routes) != 1 || routes[0].String() != "10.20.30.0/24" {
		t.Fatalf("routes = %v, want [10.20.30.0/24]", routes)
	}
}
