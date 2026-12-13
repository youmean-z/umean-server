package device

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const (
	remapPrefix = "remap:"
	allocPrefix = "alloc:"
)

// ErrPoolExhausted means every device id 0–255 is already leased or retired.
var ErrPoolExhausted = errors.New("device id pool exhausted")

// Store leases and retires snowflake device ids.
type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// ClaimResult is the idempotent lease for one install.
type ClaimResult struct {
	// Mapping is old local device id → newly leased id (first bind replace-all).
	Mapping map[int]int
	// Allocated is client allocate key → newly leased id (reserve refill).
	Allocated map[string]int
}

// Claim replaces each old device id and allocates extra keys.
// The same install + key always returns the same new id.
func (s *Store) Claim(installID string, oldIDs []int, allocateKeys []string, now time.Time) (ClaimResult, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return ClaimResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	used, err := loadUsedDevices(tx)
	if err != nil {
		return ClaimResult{}, err
	}
	grants, err := loadGrants(tx, installID)
	if err != nil {
		return ClaimResult{}, err
	}

	mapping := make(map[int]int, len(oldIDs))
	for _, oldID := range oldIDs {
		key := fmt.Sprintf("%s%d", remapPrefix, oldID)
		id, err := ensureGrant(tx, installID, key, grants, used, now)
		if err != nil {
			return ClaimResult{}, err
		}
		mapping[oldID] = id
	}

	allocated := make(map[string]int, len(allocateKeys))
	for _, allocKey := range allocateKeys {
		key := allocPrefix + allocKey
		id, err := ensureGrant(tx, installID, key, grants, used, now)
		if err != nil {
			return ClaimResult{}, err
		}
		allocated[allocKey] = id
	}

	if err := tx.Commit(); err != nil {
		return ClaimResult{}, err
	}
	return ClaimResult{Mapping: mapping, Allocated: allocated}, nil
}

// Retire marks device ids owned by installID as permanently retired.
// Ids already retired, or not leased, are returned as done so the client can drop them.
// An id that is active for a different install is left alone and omitted.
func (s *Store) Retire(installID string, ids []int, now time.Time) ([]int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	stamp := now.UTC().Format(time.RFC3339)
	done := make([]int, 0, len(ids))
	for _, id := range ids {
		var status, owner string
		err := tx.QueryRow(
			`SELECT status, COALESCE(client_info, '') FROM devices WHERE device_id = ?`,
			id,
		).Scan(&status, &owner)
		if err == sql.ErrNoRows {
			done = append(done, id)
			continue
		}
		if err != nil {
			return nil, err
		}
		if status == "retired" {
			done = append(done, id)
			continue
		}
		if owner != installID {
			continue
		}
		if _, err := tx.Exec(
			`UPDATE devices SET status = 'retired', retired_at = ? WHERE device_id = ?`,
			stamp, id,
		); err != nil {
			return nil, err
		}
		done = append(done, id)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return done, nil
}

func loadUsedDevices(tx *sql.Tx) (map[int]struct{}, error) {
	rows, err := tx.Query(`SELECT device_id FROM devices`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	used := make(map[int]struct{})
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		used[id] = struct{}{}
	}
	return used, rows.Err()
}

func loadGrants(tx *sql.Tx, installID string) (map[string]int, error) {
	rows, err := tx.Query(
		`SELECT grant_key, new_device_id FROM device_grants WHERE install_id = ?`,
		installID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	grants := make(map[string]int)
	for rows.Next() {
		var key string
		var id int
		if err := rows.Scan(&key, &id); err != nil {
			return nil, err
		}
		grants[key] = id
	}
	return grants, rows.Err()
}

func ensureGrant(tx *sql.Tx, installID, key string, grants map[string]int, used map[int]struct{}, now time.Time) (int, error) {
	if id, ok := grants[key]; ok {
		return id, nil
	}
	id, ok := nextFree(used)
	if !ok {
		return 0, ErrPoolExhausted
	}
	stamp := now.UTC().Format(time.RFC3339)
	if _, err := tx.Exec(
		`INSERT INTO devices (device_id, status, client_info, claimed_at, retired_at)
		 VALUES (?, 'active', ?, ?, NULL)`,
		id, installID, stamp,
	); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(
		`INSERT INTO device_grants (install_id, grant_key, new_device_id) VALUES (?, ?, ?)`,
		installID, key, id,
	); err != nil {
		return 0, err
	}
	used[id] = struct{}{}
	grants[key] = id
	return id, nil
}

func nextFree(used map[int]struct{}) (int, bool) {
	for id := 0; id <= 255; id++ {
		if _, taken := used[id]; !taken {
			return id, true
		}
	}
	return 0, false
}
