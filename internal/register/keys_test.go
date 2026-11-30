package register

import (
	"crypto/ecdsa"
	"crypto/x509"
	"testing"
)

func TestGenerateKeyPair(t *testing.T) {
	pair, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair() error = %v", err)
	}

	parsed, err := x509.ParsePKCS8PrivateKey(pair.PrivateKeyPKCS8)
	if err != nil {
		t.Fatalf("parse private key: %v", err)
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		t.Fatalf("private key is %T, want *ecdsa.PrivateKey", parsed)
	}
	if key.Curve.Params().BitSize != 256 {
		t.Errorf("curve size = %d, want 256", key.Curve.Params().BitSize)
	}

	pub, err := x509.ParsePKIXPublicKey(pair.PublicKeySPKI)
	if err != nil {
		t.Fatalf("parse public key: %v", err)
	}
	if !key.PublicKey.Equal(pub) {
		t.Error("public key does not match the private key")
	}

	cert, err := x509.ParseCertificate(pair.CertificateDER)
	if err != nil {
		t.Fatalf("parse certificate: %v", err)
	}
	if cert.Subject.CommonName != certificateCN {
		t.Errorf("CN = %q, want %q", cert.Subject.CommonName, certificateCN)
	}
	if !key.PublicKey.Equal(cert.PublicKey) {
		t.Error("certificate does not carry the generated public key")
	}
	if err := cert.CheckSignature(cert.SignatureAlgorithm, cert.RawTBSCertificate, cert.Signature); err != nil {
		t.Errorf("certificate signature is not valid: %v", err)
	}
	if cert.NotAfter.Before(cert.NotBefore) {
		t.Error("certificate validity is inverted")
	}
}

func TestGenerateKeyPairUnique(t *testing.T) {
	first, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	second, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	if string(first.PrivateKeyPKCS8) == string(second.PrivateKeyPKCS8) {
		t.Fatal("two calls produced the same private key")
	}
}
