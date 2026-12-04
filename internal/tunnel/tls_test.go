package tunnel

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"testing"
	"time"
)

type testKeyPair struct {
	key    *ecdsa.PrivateKey
	keyDER []byte
	cert   []byte
	pinPEM string
}

func newTestKeyPair(t *testing.T) testKeyPair {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("ecdsa.GenerateKey() error = %v, want nil", err)
	}

	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("x509.MarshalPKCS8PrivateKey() error = %v, want nil", err)
	}

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "cfmesh-test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}

	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("x509.CreateCertificate() error = %v, want nil", err)
	}

	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatalf("x509.MarshalPKIXPublicKey() error = %v, want nil", err)
	}
	pinPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}))

	return testKeyPair{key: key, keyDER: keyDER, cert: certDER, pinPEM: pinPEM}
}

func TestTLSConfigPinsPeerKey(t *testing.T) {
	kp := newTestKeyPair(t)

	cfg, err := TLSConfig(kp.keyDER, kp.cert, kp.pinPEM, "zt-masque.cloudflareclient.com")
	if err != nil {
		t.Fatalf("TLSConfig() error = %v, want nil", err)
	}

	if cfg.ServerName != "zt-masque.cloudflareclient.com" {
		t.Errorf("cfg.ServerName = %q, want %q", cfg.ServerName, "zt-masque.cloudflareclient.com")
	}
	if len(cfg.NextProtos) != 1 || cfg.NextProtos[0] != alpnH3 {
		t.Errorf("NextProtos = %v, want [%s]", cfg.NextProtos, alpnH3)
	}
	if len(cfg.Certificates) != 1 {
		t.Fatalf("Certificates = %d, want 1", len(cfg.Certificates))
	}
	if cfg.VerifyConnection == nil {
		t.Fatal("VerifyConnection is nil; pinning was not installed")
	}

	matching, err := x509.ParseCertificate(kp.cert)
	if err != nil {
		t.Fatalf("x509.ParseCertificate() error = %v, want nil", err)
	}
	if err := cfg.VerifyConnection(tls.ConnectionState{PeerCertificates: []*x509.Certificate{matching}}); err != nil {
		t.Errorf("VerifyConnection(matching cert) = %v, want nil", err)
	}

	other := newTestKeyPair(t)
	otherCert, err := x509.ParseCertificate(other.cert)
	if err != nil {
		t.Fatalf("x509.ParseCertificate() error = %v, want nil", err)
	}
	if err := cfg.VerifyConnection(tls.ConnectionState{PeerCertificates: []*x509.Certificate{otherCert}}); !errors.Is(err, ErrPeerKeyMismatch) {
		t.Errorf("VerifyConnection(other cert) = %v, want ErrPeerKeyMismatch", err)
	}
}

func TestTLSConfigAllowsPinningToBeOmitted(t *testing.T) {
	kp := newTestKeyPair(t)

	cfg, err := TLSConfig(kp.keyDER, kp.cert, "", "sni")
	if err != nil {
		t.Fatalf("TLSConfig() error = %v, want nil", err)
	}
	if cfg.VerifyConnection != nil {
		t.Error("cfg.VerifyConnection = non-nil, want nil without a pin")
	}
}

func TestTLSConfigErrors(t *testing.T) {
	kp := newTestKeyPair(t)

	if _, err := TLSConfig(nil, kp.cert, "", "sni"); !errors.Is(err, ErrNoPrivateKey) {
		t.Errorf("missing key: %v, want ErrNoPrivateKey", err)
	}
	if _, err := TLSConfig(kp.keyDER, nil, "", "sni"); !errors.Is(err, ErrNoCertificate) {
		t.Errorf("missing cert: %v, want ErrNoCertificate", err)
	}
	if _, err := TLSConfig(kp.keyDER, kp.cert, "not a pem", "sni"); !errors.Is(err, ErrBadPin) {
		t.Errorf("bad pin: %v, want ErrBadPin", err)
	}
	if _, err := TLSConfig([]byte("garbage"), kp.cert, "", "sni"); err == nil {
		t.Error("TLSConfig(garbage key) error = nil, want an error")
	}
}

func TestParseECPublicKeyPEMRejectsNonEC(t *testing.T) {
	if _, err := parseECPublicKeyPEM("-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----"); err == nil {
		t.Error("parseECPublicKeyPEM(non-PKIX) error = nil, want an error")
	}
}
