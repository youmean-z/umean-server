package tlsutil

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

const (
	certValidity   = 825 * 24 * time.Hour
	renewBefore    = 30 * 24 * time.Hour
)

// EnsureCert returns cert/key paths ready for ListenAndServeTLS.
// When manage is true, missing or expiring certs under those paths are (re)generated.
func EnsureCert(certFile, keyFile string, manage bool) error {
	if !manage {
		if _, err := os.Stat(certFile); err != nil {
			return fmt.Errorf("tls cert: %w", err)
		}
		if _, err := os.Stat(keyFile); err != nil {
			return fmt.Errorf("tls key: %w", err)
		}
		return nil
	}

	need := false
	if _, err := os.Stat(certFile); err != nil {
		need = true
	} else if expiring, err := certExpiringSoon(certFile); err != nil {
		need = true
	} else if expiring {
		need = true
	}
	if _, err := os.Stat(keyFile); err != nil {
		need = true
	}
	if !need {
		return nil
	}
	return generateSelfSigned(certFile, keyFile)
}

func certExpiringSoon(certFile string) (bool, error) {
	pemBytes, err := os.ReadFile(certFile)
	if err != nil {
		return false, err
	}
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return true, nil
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return true, nil
	}
	if time.Now().After(cert.NotAfter) {
		return true, nil
	}
	if time.Until(cert.NotAfter) <= renewBefore {
		return true, nil
	}
	return false, nil
}

func generateSelfSigned(certFile, keyFile string) error {
	if err := os.MkdirAll(filepath.Dir(certFile), 0o755); err != nil {
		return err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "umean-server", Organization: []string{"umean"}},
		NotBefore:    now.Add(-1 * time.Hour),
		NotAfter:     now.Add(certValidity),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	certOut, err := os.OpenFile(certFile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if err := pem.Encode(certOut, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
		_ = certOut.Close()
		return err
	}
	_ = certOut.Close()

	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	keyOut, err := os.OpenFile(keyFile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if err := pem.Encode(keyOut, &pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}); err != nil {
		_ = keyOut.Close()
		return err
	}
	return keyOut.Close()
}
