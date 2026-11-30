package tunnel

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"time"

	connectip "github.com/Diniboy1123/connect-ip-go"
	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/yosida95/uritemplate/v3"
)

const (
	// ZeroTrustSNI is the server name used by Zero Trust registrations.
	ZeroTrustSNI = "zt-masque.cloudflareclient.com"
	DefaultPort  = 443

	// ConnectURI must not contain template variables: only full-tunnel mode is
	// supported by connect-ip-go.
	ConnectURI = "https://cloudflareaccess.com"

	connectProtocol = "cf-connect-ip"
	// SETTINGS_H3_DATAGRAM_00, still sent by the client.
	h3DatagramSetting = 0x276
	keepAlivePeriod   = 25 * time.Second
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
	UseIPv6        bool
}

func (e Endpoint) Addr() (*net.UDPAddr, error) {
	host := e.HostV4
	if e.UseIPv6 && e.HostV6 != "" {
		host = e.HostV6
	}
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

func (e Endpoint) sni() string {
	if e.SNI != "" {
		return e.SNI
	}
	return ZeroTrustSNI
}

type masqueDialer struct {
	endpoint Endpoint
	tlsConf  *tls.Config
}

func NewMasqueDialer(endpoint Endpoint) (Dialer, error) {
	if _, err := endpoint.Addr(); err != nil {
		return nil, err
	}

	tlsConf, err := TLSConfig(endpoint.PrivateKeyDER, endpoint.CertificateDER, endpoint.PinnedKeyPEM, endpoint.sni())
	if err != nil {
		return nil, err
	}

	return &masqueDialer{endpoint: endpoint, tlsConf: tlsConf}, nil
}

func (d *masqueDialer) Dial(ctx context.Context) (Conn, error) {
	addr, err := d.endpoint.Addr()
	if err != nil {
		return nil, err
	}

	udpConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: nil, Port: 0})
	if err != nil {
		return nil, fmt.Errorf("listen udp: %w", err)
	}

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
	headers := http.Header{"User-Agent": []string{""}}

	ipConn, _, err := connectip.Dial(ctx, transport.NewClientConn(quicConn), template, connectProtocol, headers, true)
	if err != nil {
		_ = transport.Close()
		_ = quicConn.CloseWithError(0, "connect-ip dial failed")
		_ = udpConn.Close()
		return nil, fmt.Errorf("connect-ip dial: %w", err)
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
