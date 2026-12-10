package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHardenSchema(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close(); _ = os.Remove(path) })

	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`INSERT INTO notes (id, kind, parent_id, title, content, created_at, updated_at, version)
		VALUES (1, 'library', NULL, 'Library', '{}', 't', 't', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO note_changes (note_id, version, device_id, payload, changed_at)
		VALUES (1, 1, 7, '{}', 't')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO note_changes (note_id, version, device_id, payload, changed_at)
		VALUES (1, 1, 8, '{}', 't')`); err == nil {
		t.Fatal("expected UNIQUE(note_id, version) to reject duplicate")
	}

	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name IN (
		'idx_notes_kind','idx_notes_deleted_at','idx_note_changes_device_id'
	)`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("expected 3 harden indexes, got %d", n)
	}
}
