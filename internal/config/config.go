package config

import (
	"os"
	"strconv"
)

// Config holds process-wide settings. Single-user deployment.
type Config struct {
	Addr        string
	DataDir     string
	DBPath      string
	AssetsDir   string
	AdminPass   string // bootstrap password; empty means read from meta / first-run setup later
	SessionHMAC string // signing secret for admin session cookie
}

func Load() Config {
	dataDir := env("UMEAN_DATA_DIR", "data")
	return Config{
		Addr:        env("UMEAN_ADDR", ":8080"),
		DataDir:     dataDir,
		DBPath:      env("UMEAN_DB_PATH", dataDir+"/umean.db"),
		AssetsDir:   env("UMEAN_ASSETS_DIR", dataDir+"/assets"),
		AdminPass:   os.Getenv("UMEAN_ADMIN_PASSWORD"),
		SessionHMAC: env("UMEAN_SESSION_SECRET", "dev-change-me"),
	}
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
