package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	DefaultHTTPPort  = 8080
	DefaultHTTPSPort = 8443
)

// Config holds process-wide settings. Single-user deployment.
type Config struct {
	Port          int
	HTTPS         bool
	DataDir       string
	DBPath        string
	AssetsDir     string
	PublicDir     string
	CertsDir      string
	TLSCertFile   string // optional override; empty → data/certs/cert.pem
	TLSKeyFile    string
	AdminUsername string // first-run seed only
	AdminPass     string // first-run seed only
	SessionHMAC   string // optional override; empty → auto random in meta
}

func Load() Config {
	dataDir := env("UMEAN_DATA_DIR", "data")
	certsDir := dataDir + "/certs"
	cfg := Config{
		Port:          0,
		HTTPS:         envTruthy("UMEAN_HTTPS"),
		DataDir:       dataDir,
		DBPath:        env("UMEAN_DB_PATH", dataDir+"/umean.db"),
		AssetsDir:     env("UMEAN_ASSETS_DIR", dataDir+"/assets"),
		PublicDir:     env("UMEAN_PUBLIC_DIR", dataDir+"/public"),
		CertsDir:      certsDir,
		TLSCertFile:   os.Getenv("UMEAN_TLS_CERT"),
		TLSKeyFile:    os.Getenv("UMEAN_TLS_KEY"),
		AdminUsername: os.Getenv("UMEAN_ADMIN_USERNAME"),
		AdminPass:     os.Getenv("UMEAN_ADMIN_PASSWORD"),
		SessionHMAC:   os.Getenv("UMEAN_SESSION_SECRET"),
	}
	if p := envInt("UMEAN_PORT", 0); p > 0 {
		cfg.Port = p
	} else if p := parseAddrPort(os.Getenv("UMEAN_ADDR")); p > 0 {
		cfg.Port = p
	}
	return cfg
}

// ApplyDefaults fills Port when still zero (after CLI flags).
func (c *Config) ApplyDefaults() {
	if c.Port > 0 {
		return
	}
	if c.HTTPS {
		c.Port = DefaultHTTPSPort
	} else {
		c.Port = DefaultHTTPPort
	}
}

func (c Config) ListenAddr() string {
	return fmt.Sprintf(":%d", c.Port)
}

func (c Config) CertFile() string {
	if c.TLSCertFile != "" {
		return c.TLSCertFile
	}
	return c.CertsDir + "/cert.pem"
}

func (c Config) KeyFile() string {
	if c.TLSKeyFile != "" {
		return c.TLSKeyFile
	}
	return c.CertsDir + "/key.pem"
}

// ManagesOwnCerts is true when certs live under CertsDir (auto renew allowed).
func (c Config) ManagesOwnCerts() bool {
	return c.TLSCertFile == "" && c.TLSKeyFile == ""
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func envTruthy(key string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func parseAddrPort(addr string) int {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return 0
	}
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		n, err := strconv.Atoi(addr[i+1:])
		if err == nil {
			return n
		}
	}
	n, err := strconv.Atoi(addr)
	if err == nil {
		return n
	}
	return 0
}
