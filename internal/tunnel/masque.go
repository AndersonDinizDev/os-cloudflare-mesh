package tunnel

import (
	"context"
	"crypto/tls"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"time"

	connectip "github.com/Diniboy1123/connect-ip-go"
	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/yosida95/uritemplate/v3"

	"github.com/AndersonDinizDev/os-cloudflare-mesh/internal/version"
)

const (
	// ZeroTrustSNI is the server name used by Zero Trust registrations.
	ZeroTrustSNI = "zt-masque.cloudflareclient.com"

	// DefaultPort is the MASQUE edge port when the registration lists none.
	DefaultPort = 443

	// ConnectURI must not contain template variables: only full-tunnel mode is
	// supported by connect-ip-go.
	ConnectURI = "http://cloudflareaccess.com/"

	connectProtocol = "cf-connect-ip"
	// SETTINGS_H3_DATAGRAM_00, still sent by the client.
	h3DatagramSetting = 0x276
	keepAlivePeriod   = time.Second
	socketBuffer      = 1 << 20
)

// Endpoint is everything needed to reach the MASQUE edge for one node.
type Endpoint struct {
	HostV4         string
	HostV6         string
	Port           int
	SNI            string
	PinnedKeyPEM   string
	PrivateKeyDER  []byte
	CertificateDER []byte
	LocalV4        string
	LocalV6        string
	VirtualNetwork string
	IncludeRoutes  []string

	// Logf receives non-fatal dial warnings. A nil Logf reports through the
	// standard logger.
	Logf func(format string, args ...any)
}

// Addr resolves the edge address, preferring IPv4 and falling back to IPv6.
func (e Endpoint) Addr() (*net.UDPAddr, error) {
	host := e.HostV4
	if host == "" {
		host = e.HostV6
	}
	if host == "" {
		return nil, ErrNoEndpoint
	}

	ip := net.ParseIP(host)
	if ip == nil {
		return nil, fmt.Errorf("tunnel: invalid endpoint address %q", host)
	}

	port := e.Port
	if port == 0 {
		port = DefaultPort
	}
	return &net.UDPAddr{IP: ip, Port: port}, nil
}

func networkFor(ip net.IP) string {
	if ip.To4() != nil {
		return "udp4"
	}
	return "udp6"
}

func (e Endpoint) localRoutes() []connectip.IPRoute {
	var routes []connectip.IPRoute

	for _, value := range []string{e.LocalV4, e.LocalV6} {
		if value == "" {
			continue
		}
		address, err := netip.ParseAddr(value)
		if err != nil {
			prefix, prefixErr := netip.ParsePrefix(value)
			if prefixErr != nil {
				continue
			}
			address = prefix.Addr()
		}
		routes = append(routes, connectip.IPRoute{StartIP: address, EndIP: address})
	}

	for _, value := range e.IncludeRoutes {
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			continue
		}
		if route, ok := routeFromPrefix(prefix); ok {
			routes = append(routes, route)
		}
	}
	return routes
}

func routeFromPrefix(prefix netip.Prefix) (connectip.IPRoute, bool) {
	prefix = prefix.Masked()
	start := prefix.Addr()
	hostBits := start.BitLen() - prefix.Bits()
	if hostBits < 0 || !start.IsValid() {
		return connectip.IPRoute{}, false
	}

	raw := start.AsSlice()
	for i := len(raw) - 1; i >= 0 && hostBits > 0; i-- {
		bits := hostBits
		if bits > 8 {
			bits = 8
		}
		raw[i] |= byte(1<<bits) - 1
		hostBits -= bits
	}
	end, ok := netip.AddrFromSlice(raw)
	if !ok {
		return connectip.IPRoute{}, false
	}
	return connectip.IPRoute{StartIP: start, EndIP: end}, true
}

func (e Endpoint) sni() string {
	if e.SNI != "" {
		return e.SNI
	}
	return ZeroTrustSNI
}

type masqueDialer struct {
	endpoint Endpoint
	tlsConf  *tls.Config
	logf     func(format string, args ...any)
}

// NewMasqueDialer validates the endpoint and identity, then returns a dialer.
func NewMasqueDialer(endpoint Endpoint) (Dialer, error) {
	if _, err := endpoint.Addr(); err != nil {
		return nil, err
	}

	tlsConf, err := TLSConfig(endpoint.PrivateKeyDER, endpoint.CertificateDER, endpoint.PinnedKeyPEM, endpoint.sni())
	if err != nil {
		return nil, err
	}

	logf := endpoint.Logf
	if logf == nil {
		logf = log.Printf
	}

	return &masqueDialer{endpoint: endpoint, tlsConf: tlsConf, logf: logf}, nil
}

func (d *masqueDialer) Dial(ctx context.Context) (Conn, error) {
	addr, err := d.endpoint.Addr()
	if err != nil {
		return nil, err
	}

	udpConn, err := net.ListenUDP(networkFor(addr.IP), &net.UDPAddr{IP: nil, Port: 0})
	if err != nil {
		return nil, fmt.Errorf("listen udp: %w", err)
	}
	_ = udpConn.SetReadBuffer(socketBuffer)
	_ = udpConn.SetWriteBuffer(socketBuffer)

	quicConn, err := quic.Dial(ctx, udpConn, addr, d.tlsConf, &quic.Config{
		EnableDatagrams: true,
		KeepAlivePeriod: keepAlivePeriod,
	})
	if err != nil {
		_ = udpConn.Close()
		return nil, fmt.Errorf("quic dial %s: %w", addr, err)
	}

	transport := &http3.Transport{
		EnableDatagrams: true,
		AdditionalSettings: map[uint64]uint64{
			h3DatagramSetting: 1,
		},
		DisableCompression: true,
	}

	template := uritemplate.MustNew(ConnectURI)
	headers := http.Header{
		"User-Agent":        []string{""},
		"Pq-Enabled":        []string{"true"},
		"Cf-Client-Version": []string{"l-" + version.Agent},
	}
	if d.endpoint.VirtualNetwork != "" {
		headers.Set("Vnet", d.endpoint.VirtualNetwork)
	}

	ipConn, _, err := connectip.Dial(ctx, transport.NewClientConn(quicConn), template, connectProtocol, headers, true)
	if err != nil {
		_ = transport.Close()
		_ = quicConn.CloseWithError(0, "connect-ip dial failed")
		_ = udpConn.Close()
		return nil, fmt.Errorf("connect-ip dial: %w", err)
	}

	routes := d.endpoint.localRoutes()
	if len(routes) > 0 {
		if err := ipConn.AdvertiseRoute(ctx, routes); err != nil {
			d.logf("tunnel: advertise route: %v", err)
		}
	}

	return &session{conn: ipConn, transport: transport, udp: udpConn}, nil
}

type session struct {
	conn      *connectip.Conn
	transport *http3.Transport
	udp       *net.UDPConn
}

func (s *session) WritePacketBuffer(buf []byte, offset, n int) ([]byte, error) {
	return s.conn.WritePacketBuffer(buf, offset, n)
}

func (s *session) ReadPacketZeroCopy(allowAny bool) ([]byte, error) {
	return s.conn.ReadPacketZeroCopy(allowAny)
}

func (s *session) Close() error {
	_ = s.conn.Close()
	_ = s.transport.Close()
	if s.udp != nil {
		_ = s.udp.Close()
	}
	return nil
}
