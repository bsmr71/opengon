package ssl

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"opengon/internal/cmdutil"
)

// CertInfo describes the generated local SSL certificates.
type CertInfo struct {
	CAPath   string `json:"caPath"`
	CertPath string `json:"certPath"`
	KeyPath  string `json:"keyPath"`
	Exists   bool   `json:"exists"`
	Domains  []string `json:"domains"`
}

// GetStatus checks whether OpenGon SSL certificates exist.
func GetStatus(sslDir string) CertInfo {
	caPath := filepath.Join(sslDir, "opengon-ca.crt")
	certPath := filepath.Join(sslDir, "opengon.crt")
	keyPath := filepath.Join(sslDir, "opengon.key")

	_, errCA := os.Stat(caPath)
	_, errCert := os.Stat(certPath)
	_, errKey := os.Stat(keyPath)

	return CertInfo{
		CAPath:   caPath,
		CertPath: certPath,
		KeyPath:  keyPath,
		Exists:   errCA == nil && errCert == nil && errKey == nil,
	}
}

// GenerateLocalCerts creates a pure-Go local Root CA and a SAN certificate for localhost + *.test + custom domains.
func GenerateLocalCerts(sslDir string, extraDomains []string) (CertInfo, error) {
	if err := os.MkdirAll(sslDir, 0o755); err != nil {
		return CertInfo{}, err
	}

	// 1. Generate Root CA key & cert
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return CertInfo{}, fmt.Errorf("generate CA key: %w", err)
	}

	caSerial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	caTmpl := &x509.Certificate{
		SerialNumber: caSerial,
		Subject: pkix.Name{
			Organization: []string{"OpenGon Local Dev CA"},
			CommonName:   "OpenGon Local Root CA",
		},
		NotBefore:             time.Now().Add(-1 * time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}

	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		return CertInfo{}, fmt.Errorf("create CA cert: %w", err)
	}

	// 2. Generate Server key & SAN cert signed by Root CA
	srvKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return CertInfo{}, fmt.Errorf("generate server key: %w", err)
	}

	dnsNames := []string{"localhost", "*.test", "*.local", "*.opengon"}
	seen := map[string]bool{"localhost": true, "*.test": true, "*.local": true, "*.opengon": true}
	for _, d := range extraDomains {
		if d != "" && !seen[d] {
			seen[d] = true
			dnsNames = append(dnsNames, d)
		}
	}

	srvSerial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	srvTmpl := &x509.Certificate{
		SerialNumber: srvSerial,
		Subject: pkix.Name{
			Organization: []string{"OpenGon Local Dev"},
			CommonName:   "localhost",
		},
		NotBefore:   time.Now().Add(-1 * time.Hour),
		NotAfter:    time.Now().AddDate(2, 0, 0),
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:    dnsNames,
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}

	srvDER, err := x509.CreateCertificate(rand.Reader, srvTmpl, caTmpl, &srvKey.PublicKey, caKey)
	if err != nil {
		return CertInfo{}, fmt.Errorf("create server cert: %w", err)
	}

	caPath := filepath.Join(sslDir, "opengon-ca.crt")
	certPath := filepath.Join(sslDir, "opengon.crt")
	keyPath := filepath.Join(sslDir, "opengon.key")

	if err := writePEM(caPath, "CERTIFICATE", caDER, 0o644); err != nil {
		return CertInfo{}, err
	}
	if err := writePEM(certPath, "CERTIFICATE", srvDER, 0o644); err != nil {
		return CertInfo{}, err
	}

	keyBytes, err := x509.MarshalECPrivateKey(srvKey)
	if err != nil {
		return CertInfo{}, err
	}
	if err := writePEM(keyPath, "EC PRIVATE KEY", keyBytes, 0o600); err != nil {
		return CertInfo{}, err
	}

	return CertInfo{
		CAPath:   caPath,
		CertPath: certPath,
		KeyPath:  keyPath,
		Exists:   true,
		Domains:  dnsNames,
	}, nil
}

func writePEM(path, blockType string, der []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	defer f.Close()
	return pem.Encode(f, &pem.Block{Type: blockType, Bytes: der})
}

// TrustRootCA installs opengon-ca.crt into the OS Trusted Root store so browsers show a green padlock for https://*.test.
func TrustRootCA(sslDir string) (string, error) {
	caPath := filepath.Join(sslDir, "opengon-ca.crt")
	if _, err := os.Stat(caPath); os.IsNotExist(err) {
		return "", fmt.Errorf("Root CA not found — generate SSL certificates first")
	}

	switch runtime.GOOS {
	case "windows":
		// Install into Current User Trusted Root store (no UAC required on Windows!)
		cmd := exec.Command("certutil", "-user", "-addstore", "Root", caPath)
		cmdutil.HideWindow(cmd)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("certutil failed: %s (%w)", string(out), err)
		}
		return "OpenGon Local Root CA trusted in Windows User Certificate Store (restart browser to apply)", nil

	case "darwin":
		cmd := exec.Command("security", "add-trusted-cert", "-r", "trustRoot", "-k", filepath.Join(os.Getenv("HOME"), "Library/Keychains/login.keychain-db"), caPath)
		if out, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("keychain trust failed: %s (%w)", string(out), err)
		}
		return "OpenGon Local Root CA trusted in macOS Login Keychain", nil

	default:
		dest := "/usr/local/share/ca-certificates/opengon-ca.crt"
		raw, err := os.ReadFile(caPath)
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(dest, raw, 0o644); err != nil {
			return "", fmt.Errorf("run with sudo: sudo cp %s %s && sudo update-ca-certificates", caPath, dest)
		}
		_ = exec.Command("update-ca-certificates").Run()
		return "OpenGon Local Root CA trusted in Linux CA store", nil
	}
}
