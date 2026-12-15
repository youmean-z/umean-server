package apikey

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/youmean-z/umean-server/internal/store"
)

func TestCreateListRevokeLookup(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}

	s := NewStore(db)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	plain, row, err := s.Create("desktop", now)
	if err != nil {
		t.Fatal(err)
	}
	if plain == "" || row.ID == "" || row.KeyPrefix == "" {
		t.Fatalf("unexpected create result: %#v %q", row, plain)
	}

	keys, err := s.List()
	if err != nil || len(keys) != 1 {
		t.Fatalf("list: %v %#v", err, keys)
	}

	id, ok, err := s.LookupByPlaintext(plain, now)
	if err != nil || !ok || id != row.ID {
		t.Fatalf("lookup: id=%q ok=%v err=%v", id, ok, err)
	}
	_, ok, err = s.LookupByPlaintext("um_deadbeef", now)
	if err != nil || ok {
		t.Fatal("bad key should not match")
	}

	if err := s.Revoke(row.ID, now); err != nil {
		t.Fatal(err)
	}
	if err := s.Revoke(row.ID, now); err != sql.ErrNoRows {
		t.Fatalf("second revoke want ErrNoRows, got %v", err)
	}
	_, ok, err = s.LookupByPlaintext(plain, now)
	if err != nil || ok {
		t.Fatal("revoked key must not authenticate")
	}
}
