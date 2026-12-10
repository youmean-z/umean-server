package apikey

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"
)

// Key is a list/view row (never includes the plaintext secret).
type Key struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	KeyPrefix string  `json:"keyPrefix"`
	CreatedAt string  `json:"createdAt"`
	RevokedAt *string `json:"revokedAt"`
}

// Store persists sync API keys in SQLite.
type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

func hashKey(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}

func newPlaintext() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "um_" + hex.EncodeToString(buf), nil
}

// Create inserts a new key and returns the one-time plaintext.
func (s *Store) Create(name string, now time.Time) (plaintext string, row Key, err error) {
	plaintext, err = newPlaintext()
	if err != nil {
		return "", Key{}, err
	}
	idBuf := make([]byte, 16)
	if _, err = rand.Read(idBuf); err != nil {
		return "", Key{}, err
	}
	id := hex.EncodeToString(idBuf)
	prefix := plaintext
	if len(prefix) > 8 {
		prefix = prefix[:8]
	}
	created := now.UTC().Format(time.RFC3339)
	_, err = s.db.Exec(
		`INSERT INTO api_keys (id, name, key_prefix, key_hash, created_at, last_used_at, revoked_at)
		 VALUES (?, ?, ?, ?, ?, NULL, NULL)`,
		id, name, prefix, hashKey(plaintext), created,
	)
	if err != nil {
		return "", Key{}, fmt.Errorf("insert api key: %w", err)
	}
	return plaintext, Key{
		ID:        id,
		Name:      name,
		KeyPrefix: prefix,
		CreatedAt: created,
		RevokedAt: nil,
	}, nil
}

// List returns all keys (including revoked), newest first.
func (s *Store) List() ([]Key, error) {
	rows, err := s.db.Query(
		`SELECT id, name, key_prefix, created_at, revoked_at
		 FROM api_keys
		 ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Key
	for rows.Next() {
		var k Key
		var revoked sql.NullString
		if err := rows.Scan(&k.ID, &k.Name, &k.KeyPrefix, &k.CreatedAt, &revoked); err != nil {
			return nil, err
		}
		if revoked.Valid {
			v := revoked.String
			k.RevokedAt = &v
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// Revoke soft-deletes a key. Returns sql.ErrNoRows if missing or already revoked.
func (s *Store) Revoke(id string, now time.Time) error {
	res, err := s.db.Exec(
		`UPDATE api_keys SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`,
		now.UTC().Format(time.RFC3339), id,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// LookupByPlaintext validates an active key and bumps last_used_at.
func (s *Store) LookupByPlaintext(plaintext string, now time.Time) (id string, ok bool, err error) {
	if plaintext == "" {
		return "", false, nil
	}
	err = s.db.QueryRow(
		`SELECT id FROM api_keys WHERE key_hash = ? AND revoked_at IS NULL`,
		hashKey(plaintext),
	).Scan(&id)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	_, _ = s.db.Exec(
		`UPDATE api_keys SET last_used_at = ? WHERE id = ?`,
		now.UTC().Format(time.RFC3339), id,
	)
	return id, true, nil
}
