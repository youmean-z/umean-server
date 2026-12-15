package auth

import (
	"path/filepath"
	"testing"

	"github.com/youmean-z/umean-server/internal/store"
)

func TestEnsureSessionSecretPersists(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}

	a, err := EnsureSessionSecret(db, "")
	if err != nil || a == "" {
		t.Fatalf("first: %q %v", a, err)
	}
	b, err := EnsureSessionSecret(db, "")
	if err != nil || b != a {
		t.Fatalf("second should reuse, got %q want %q err=%v", b, a, err)
	}
	c, err := EnsureSessionSecret(db, "from-env")
	if err != nil || c != "from-env" {
		t.Fatalf("env override: %q %v", c, err)
	}
}
