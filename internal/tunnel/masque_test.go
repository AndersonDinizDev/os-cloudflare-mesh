package tunnel

import (
	"errors"
	"fmt"
	"net"
	"testing"
)

func TestEndpointAddrDefaults(t *testing.T) {
	ep := Endpoint{HostV4: "162.159.197.2"}
	addr, err := ep.Addr()
	if err != nil {
		t.Fatalf("Endpoint.Addr() error = %v, want nil", err)
	}
	if addr.String() != "162.159.197.2:443" {
		t.Errorf("Addr() = %s, want 162.159.197.2:443", addr)
	}
}

func TestEndpointAddrCustomPort(t *testing.T) {
	ep := Endpoint{HostV4: "162.159.197.2", Port: 8443}
	addr, err := ep.Addr()
	if err != nil {
		t.Fatalf("Endpoint.Addr() error = %v, want nil", err)
	}
	if addr.Port != 8443 {
		t.Errorf("port = %d, want 8443", addr.Port)
	}
}

func TestEndpointFallsBackToIPv6(t *testing.T) {
	ep := Endpoint{HostV6: "2606:4700:102::2"}
	addr, err := ep.Addr()
	if err != nil {
		t.Fatalf("Endpoint.Addr() error = %v, want nil", err)
	}
	if addr.IP.String() != "2606:4700:102::2" {
		t.Errorf("Addr() = %s, want the IPv6 endpoint", addr)
	}
}

func TestNetworkFor(t *testing.T) {
	cases := []struct {
		host string
		want string
	}{
		{"162.159.197.2", "udp4"},
		{"2606:4700:102::2", "udp6"},
	}

	for _, tc := range cases {
		ip := net.ParseIP(tc.host)
		if ip == nil {
			t.Fatalf("net.ParseIP(%q) = nil, want a valid address", tc.host)
		}
		if got := networkFor(ip); got != tc.want {
			t.Errorf("networkFor(%s) = %s, want %s", tc.host, got, tc.want)
		}
	}
}

func TestEndpointErrors(t *testing.T) {
	if _, err := (Endpoint{}).Addr(); !errors.Is(err, ErrNoEndpoint) {
		t.Errorf("empty endpoint: %v, want ErrNoEndpoint", err)
	}
	if _, err := (Endpoint{HostV4: "not-an-ip"}).Addr(); err == nil {
		t.Error("Endpoint.Addr() accepted an invalid address, want an error")
	}
}

func TestEndpointSNI(t *testing.T) {
	if got := (Endpoint{}).sni(); got != ZeroTrustSNI {
		t.Errorf("sni() = %q, want %q", got, ZeroTrustSNI)
	}
	if got := (Endpoint{SNI: "custom.example"}).sni(); got != "custom.example" {
		t.Errorf("sni() = %q, want the configured value", got)
	}
}

func TestNewMasqueDialerRequiresIdentity(t *testing.T) {
	ep := Endpoint{HostV4: "162.159.197.2"}
	if _, err := NewMasqueDialer(ep); !errors.Is(err, ErrNoPrivateKey) {
		t.Errorf("NewMasqueDialer() = %v, want ErrNoPrivateKey", err)
	}
}

func TestNewMasqueDialerRequiresEndpoint(t *testing.T) {
	if _, err := NewMasqueDialer(Endpoint{PrivateKeyDER: []byte("x"), CertificateDER: []byte("y")}); err == nil {
		t.Error("NewMasqueDialer(no endpoint) error = nil, want an error")
	}
}

func TestNewMasqueDialerKeepsLogger(t *testing.T) {
	kp := newTestKeyPair(t)

	var got string
	dialer, err := NewMasqueDialer(Endpoint{
		HostV4:         "162.159.197.2",
		PrivateKeyDER:  kp.keyDER,
		CertificateDER: kp.cert,
		Logf: func(format string, args ...any) {
			got = fmt.Sprintf(format, args...)
		},
	})
	if err != nil {
		t.Fatalf("NewMasqueDialer() error = %v, want nil", err)
	}

	dialer.(*masqueDialer).logf("route %d", 1)
	if got != "route 1" {
		t.Errorf("dialer logf output = %q, want %q", got, "route 1")
	}
}
