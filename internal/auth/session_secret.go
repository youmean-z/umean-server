package auth

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
)

const MetaSessionSecret = "session_secret"

// EnsureSessionSecret returns the HMAC key for admin cookies.
// If envSecret is non-empty it wins for this process.
// Otherwise loads from meta, or generates a random secret and persists it.
func EnsureSessionSecret(db *sql.DB, envSecret string) (string, error) {
	if envSecret != "" {
		return envSecret, nil
	}

	var existing string
	err := db.QueryRow(`SELECT value FROM meta WHERE key = ?`, MetaSessionSecret).Scan(&existing)
	if err == nil && existing != "" {
		return existing, nil
	}
	if err != nil && err != sql.ErrNoRows {
		return "", err
	}

	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate session secret: %w", err)
	}
	secret := hex.EncodeToString(buf)
	_, err = db.Exec(
		`INSERT INTO meta (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		MetaSessionSecret, secret,
	)
	if err != nil {
		return "", fmt.Errorf("persist session secret: %w", err)
	}
	return secret, nil
}
