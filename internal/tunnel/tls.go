package tunnel

import (
	"crypto/ecdsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
)

// TLS configuration errors returned by TLSConfig.
var (
	ErrNoCertificate   = errors.New("tunnel: client certificate is required")
	ErrNoPrivateKey    = errors.New("tunnel: client private key is required")
	ErrBadPin          = errors.New("tunnel: pinned endpoint key is invalid")
	ErrPeerKeyMismatch = errors.New("tunnel: peer public key does not match the pinned key")
)

const alpnH3 = "h3"

// TLSConfig builds the mutual-TLS configuration used against the MASQUE edge.
//
// InsecureSkipVerify is intentional: the edge uses an internal PKI, so trust
// comes from the fixed endpoint plus the key pinned below.
func TLSConfig(privateKeyDER, certificateDER []byte, pinnedKeyPEM, sni string) (*tls.Config, error) {
	if len(privateKeyDER) == 0 {
		return nil, ErrNoPrivateKey
	}
	if len(certificateDER) == 0 {
		return nil, ErrNoCertificate
	}

	key, err := parseECPrivateKey(privateKeyDER)
	if err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}

	cfg := &tls.Config{
		Certificates: []tls.Certificate{{
			Certificate: [][]byte{certificateDER},
			PrivateKey:  key,
		}},
		ServerName:         sni,
		InsecureSkipVerify: true,
		MinVersion:         tls.VersionTLS13,
		NextProtos:         []string{alpnH3},
	}

	if pinnedKeyPEM != "" {
		pinned, err := parseECPublicKeyPEM(pinnedKeyPEM)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrBadPin, err)
		}
		cfg.VerifyPeerCertificate = func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return errors.New("tunnel: peer sent no certificate")
			}
			cert, err := x509.ParseCertificate(rawCerts[0])
			if err != nil {
				return err
			}
			peerKey, ok := cert.PublicKey.(*ecdsa.PublicKey)
			if !ok {
				return errors.New("tunnel: peer certificate is not ECDSA")
			}
			if !peerKey.Equal(pinned) {
				return ErrPeerKeyMismatch
			}
			return nil
		}
	}

	return cfg, nil
}

// parseECPrivateKey accepts PKCS#8 (what openssl genpkey emits) and SEC 1.
func parseECPrivateKey(der []byte) (*ecdsa.PrivateKey, error) {
	if key, err := x509.ParsePKCS8PrivateKey(der); err == nil {
		ec, ok := key.(*ecdsa.PrivateKey)
		if !ok {
			return nil, errors.New("not an ECDSA key")
		}
		return ec, nil
	}

	return x509.ParseECPrivateKey(der)
}

func parseECPublicKeyPEM(block string) (*ecdsa.PublicKey, error) {
	decoded, _ := pem.Decode([]byte(block))
	if decoded == nil {
		return nil, errors.New("failed to decode PEM block")
	}

	pub, err := x509.ParsePKIXPublicKey(decoded.Bytes)
	if err != nil {
		return nil, err
	}

	ec, ok := pub.(*ecdsa.PublicKey)
	if !ok {
		return nil, errors.New("not an ECDSA public key")
	}
	return ec, nil
}
