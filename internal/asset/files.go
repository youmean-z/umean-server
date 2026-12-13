package asset

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var keyPattern = regexp.MustCompile(`^\d{4}/\d{2}/\d{2}/[a-f0-9]{16}\.jpg$`)

// Meta is the asset row exchanged with clients. Bytes live on disk.
type Meta struct {
	StorageKey string  `json:"storageKey"`
	NoteID     int64   `json:"noteId"`
	Mime       string  `json:"mime"`
	Size       int64   `json:"size"`
	SHA256     string  `json:"sha256"`
	CreatedAt  string  `json:"createdAt"`
	UpdatedAt  string  `json:"updatedAt"`
	Version    int64   `json:"version"`
	DeletedAt  *string `json:"deletedAt"`
}

// PutResult is the outcome of one upload.
type PutResult struct {
	Status     string `json:"status"`
	StorageKey string `json:"storageKey"`
	Version    int64  `json:"version"`
	Meta       *Meta  `json:"meta,omitempty"`
}

// Change is one asset_changes row.
type Change struct {
	Seq       int64  `json:"seq"`
	Version   int64  `json:"version"`
	ChangedAt string `json:"changedAt"`
	Meta      Meta   `json:"meta"`
}

// Store saves image bytes under AssetsDir and rows in SQLite.
type Store struct {
	db  *sql.DB
	dir string
}

func NewStore(db *sql.DB, dir string) *Store {
	return &Store{db: db, dir: dir}
}

func ValidKey(key string) bool {
	return keyPattern.MatchString(key)
}

// Put writes bytes or a tombstone. Different bytes for an existing key conflict
// and leave the file in place.
func (s *Store) Put(meta Meta, body []byte, baseVersion *int64, now time.Time) (PutResult, error) {
	if !ValidKey(meta.StorageKey) {
		return PutResult{}, fmt.Errorf("invalid storage key")
	}
	if meta.Version < 1 {
		return PutResult{}, fmt.Errorf("version must be >= 1")
	}
	if meta.Mime == "" {
		meta.Mime = "image/jpeg"
	}
	sum := sha256.Sum256(body)
	meta.SHA256 = hex.EncodeToString(sum[:])
	meta.Size = int64(len(body))
	if meta.DeletedAt != nil {
		meta.Size = 0
		meta.SHA256 = ""
	}

	tx, err := s.db.Begin()
	if err != nil {
		return PutResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	current, err := loadMeta(tx, meta.StorageKey)
	if err != nil {
		return PutResult{}, err
	}
	if current != nil && current.DeletedAt == nil {
		if existing, readErr := os.ReadFile(s.path(meta.StorageKey)); readErr == nil {
			sum := sha256.Sum256(existing)
			current.SHA256 = hex.EncodeToString(sum[:])
			current.Size = int64(len(existing))
		}
	}

	if current == nil {
		if meta.DeletedAt == nil {
			if err := s.writeFile(meta.StorageKey, body); err != nil {
				return PutResult{}, err
			}
		}
		if err := insertMeta(tx, meta, now); err != nil {
			return PutResult{}, err
		}
		if err := tx.Commit(); err != nil {
			return PutResult{}, err
		}
		return PutResult{Status: "accepted", StorageKey: meta.StorageKey, Version: meta.Version, Meta: &meta}, nil
	}

	if sameMeta(*current, meta) {
		if err := tx.Commit(); err != nil {
			return PutResult{}, err
		}
		return PutResult{Status: "identical", StorageKey: meta.StorageKey, Version: current.Version, Meta: current}, nil
	}

	if meta.DeletedAt != nil && current.DeletedAt == nil && baseVersion != nil && *baseVersion == current.Version {
		if err := updateMeta(tx, meta, now); err != nil {
			return PutResult{}, err
		}
		if err := tx.Commit(); err != nil {
			return PutResult{}, err
		}
		return PutResult{Status: "accepted", StorageKey: meta.StorageKey, Version: meta.Version, Meta: &meta}, nil
	}

	// Different bytes never replace the stored file.
	if err := tx.Commit(); err != nil {
		return PutResult{}, err
	}
	return PutResult{Status: "conflict", StorageKey: meta.StorageKey, Version: current.Version, Meta: current}, nil
}

// Open returns the file bytes for a live asset.
func (s *Store) Open(key string) ([]byte, Meta, error) {
	if !ValidKey(key) {
		return nil, Meta{}, fmt.Errorf("invalid storage key")
	}
	meta, err := loadMetaDB(s.db, key)
	if err != nil {
		return nil, Meta{}, err
	}
	if meta == nil || meta.DeletedAt != nil {
		return nil, Meta{}, os.ErrNotExist
	}
	body, err := os.ReadFile(s.path(key))
	if err != nil {
		return nil, Meta{}, err
	}
	return body, *meta, nil
}

// Pull returns asset changes with seq > after.
func (s *Store) Pull(after int64, limit int) ([]Change, int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	rows, err := s.db.Query(
		`SELECT seq, version, payload, changed_at
		 FROM asset_changes
		 WHERE seq > ?
		 ORDER BY seq ASC
		 LIMIT ?`,
		after, limit,
	)
	if err != nil {
		return nil, after, err
	}
	defer rows.Close()
	changes := make([]Change, 0)
	cursor := after
	for rows.Next() {
		var change Change
		var payload string
		if err := rows.Scan(&change.Seq, &change.Version, &payload, &change.ChangedAt); err != nil {
			return nil, after, err
		}
		if err := json.Unmarshal([]byte(payload), &change.Meta); err != nil {
			return nil, after, err
		}
		changes = append(changes, change)
		cursor = change.Seq
	}
	return changes, cursor, rows.Err()
}

func (s *Store) path(key string) string {
	return filepath.Join(s.dir, filepath.FromSlash(key))
}

func (s *Store) writeFile(key string, body []byte) error {
	full := s.path(key)
	root, err := filepath.Abs(s.dir)
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(full)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("asset path escape")
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	return os.WriteFile(abs, body, 0o644)
}

func sameMeta(a, b Meta) bool {
	if a.DeletedAt != nil || b.DeletedAt != nil {
		return a.DeletedAt != nil && b.DeletedAt != nil
	}
	return a.SHA256 != "" && a.SHA256 == b.SHA256 && a.Size == b.Size
}

func insertMeta(tx *sql.Tx, meta Meta, now time.Time) error {
	if _, err := tx.Exec(
		`INSERT INTO assets (
			storage_key, note_id, mime, size, created_at, updated_at, version, deleted_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		meta.StorageKey, meta.NoteID, meta.Mime, meta.Size,
		meta.CreatedAt, meta.UpdatedAt, meta.Version, meta.DeletedAt,
	); err != nil {
		return err
	}
	return appendAssetChange(tx, meta, now)
}

func updateMeta(tx *sql.Tx, meta Meta, now time.Time) error {
	if _, err := tx.Exec(
		`UPDATE assets SET
			note_id = ?, mime = ?, size = ?, updated_at = ?, version = ?, deleted_at = ?
		 WHERE storage_key = ?`,
		meta.NoteID, meta.Mime, meta.Size, meta.UpdatedAt, meta.Version, meta.DeletedAt, meta.StorageKey,
	); err != nil {
		return err
	}
	return appendAssetChange(tx, meta, now)
}

func appendAssetChange(tx *sql.Tx, meta Meta, now time.Time) error {
	payload, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	_, err = tx.Exec(
		`INSERT INTO asset_changes (storage_key, version, payload, changed_at)
		 VALUES (?, ?, ?, ?)`,
		meta.StorageKey, meta.Version, string(payload), now.UTC().Format(time.RFC3339),
	)
	return err
}

func loadMeta(tx *sql.Tx, key string) (*Meta, error) {
	return scanMeta(tx.QueryRow(
		`SELECT storage_key, note_id, mime, size, created_at, updated_at, version, deleted_at
		 FROM assets WHERE storage_key = ?`,
		key,
	))
}

func loadMetaDB(db *sql.DB, key string) (*Meta, error) {
	return scanMeta(db.QueryRow(
		`SELECT storage_key, note_id, mime, size, created_at, updated_at, version, deleted_at
		 FROM assets WHERE storage_key = ?`,
		key,
	))
}

type scanner interface {
	Scan(dest ...any) error
}

func scanMeta(row scanner) (*Meta, error) {
	var meta Meta
	var deleted sql.NullString
	err := row.Scan(
		&meta.StorageKey, &meta.NoteID, &meta.Mime, &meta.Size,
		&meta.CreatedAt, &meta.UpdatedAt, &meta.Version, &deleted,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if deleted.Valid {
		meta.DeletedAt = &deleted.String
	}
	return &meta, nil
}
