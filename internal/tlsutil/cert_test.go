package tlsutil

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEnsureCertGenerateAndReuse(t *testing.T) {
	dir := t.TempDir()
	cert := filepath.Join(dir, "cert.pem")
	key := filepath.Join(dir, "key.pem")

	if err := EnsureCert(cert, key, true); err != nil {
		t.Fatal(err)
	}
	raw1, _ := os.ReadFile(cert)
	if err := EnsureCert(cert, key, true); err != nil {
		t.Fatal(err)
	}
	raw2, _ := os.ReadFile(cert)
	if string(raw1) != string(raw2) {
		t.Fatal("should reuse non-expiring cert")
	}

	block, _ := pem.Decode(raw1)
	c, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if time.Until(c.NotAfter) < 800*24*time.Hour {
		t.Fatalf("unexpected expiry %v", c.NotAfter)
	}
}
