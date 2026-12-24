package ssl

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"testing"
)

func TestGenerateLocalCerts(t *testing.T) {
	dir := t.TempDir()

	info, err := GenerateLocalCerts(dir, []string{"absensi.test", "shop.test"})
	if err != nil {
		t.Fatalf("GenerateLocalCerts failed: %v", err)
	}
	if !info.Exists {
		t.Fatalf("expected cert info Exists=true")
	}

	// Verify CA certificate parses cleanly
	caPEM, err := os.ReadFile(info.CAPath)
	if err != nil {
		t.Fatal(err)
	}
	caBlock, _ := pem.Decode(caPEM)
	caCert, err := x509.ParseCertificate(caBlock.Bytes)
	if err != nil || !caCert.IsCA {
		t.Fatalf("invalid CA certificate: %v", err)
	}

	// Verify server certificate parses and verifies against Root CA
	srvPEM, err := os.ReadFile(info.CertPath)
	if err != nil {
		t.Fatal(err)
	}
	srvBlock, _ := pem.Decode(srvPEM)
	srvCert, err := x509.ParseCertificate(srvBlock.Bytes)
	if err != nil {
		t.Fatalf("invalid server certificate: %v", err)
	}

	roots := x509.NewCertPool()
	roots.AddCert(caCert)
	if _, err := srvCert.Verify(x509.VerifyOptions{
		DNSName: "absensi.test",
		Roots:   roots,
	}); err != nil {
		t.Fatalf("server cert failed CA verification for absensi.test: %v", err)
	}
}
