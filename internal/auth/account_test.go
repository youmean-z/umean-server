package auth

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/youmean-z/umean-server/internal/store"
)

func TestAccountDefaultsAndUpdate(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}

	acc := NewAccount(db)
	if err := acc.EnsureDefaults("", ""); err != nil {
		t.Fatal(err)
	}
	if err := acc.Authenticate(DefaultUsername, DefaultPassword); err != nil {
		t.Fatal(err)
	}
	if err := acc.Authenticate(DefaultUsername, "wrong"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("want invalid, got %v", err)
	}

	// second ensure is no-op even with different seed
	if err := acc.EnsureDefaults("other", "otherpass"); err != nil {
		t.Fatal(err)
	}
	if err := acc.Authenticate("other", "otherpass"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatal("seed must not overwrite existing account")
	}

	if err := acc.Update(UpdateAccountInput{
		Username:        "boss",
		CurrentPassword: DefaultPassword,
		NewPassword:     "new-secret",
		ConfirmPassword: "new-secret",
	}); err != nil {
		t.Fatal(err)
	}
	if err := acc.Authenticate("boss", "new-secret"); err != nil {
		t.Fatal(err)
	}
	if err := acc.Update(UpdateAccountInput{
		CurrentPassword: "new-secret",
		NewPassword:     "a",
		ConfirmPassword: "b",
	}); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("want bad request on mismatch, got %v", err)
	}
}

func TestEnsureDefaultsFromSeed(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	acc := NewAccount(db)
	if err := acc.EnsureDefaults("seeduser", "seedpass"); err != nil {
		t.Fatal(err)
	}
	if err := acc.Authenticate("seeduser", "seedpass"); err != nil {
		t.Fatal(err)
	}
}
