package auth

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

const (
	MetaUsername     = "admin_username"
	MetaPasswordHash = "admin_password_hash"

	DefaultUsername = "admin"
	DefaultPassword = "change-me"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrBadRequest         = errors.New("bad request")
)

// Account manages admin username/password stored in meta.
type Account struct {
	db *sql.DB
}

func NewAccount(db *sql.DB) *Account {
	return &Account{db: db}
}

func (a *Account) get(key string) (string, bool, error) {
	var value string
	err := a.db.QueryRow(`SELECT value FROM meta WHERE key = ?`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

func (a *Account) put(key, value string) error {
	_, err := a.db.Exec(
		`INSERT INTO meta (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value,
	)
	return err
}

// EnsureDefaults seeds username/password into meta when missing.
// seedUser/seedPass override defaults when non-empty (first-run env).
func (a *Account) EnsureDefaults(seedUser, seedPass string) error {
	_, hasUser, err := a.get(MetaUsername)
	if err != nil {
		return err
	}
	_, hasHash, err := a.get(MetaPasswordHash)
	if err != nil {
		return err
	}
	if hasUser && hasHash {
		return nil
	}

	user := DefaultUsername
	pass := DefaultPassword
	if strings.TrimSpace(seedUser) != "" {
		user = strings.TrimSpace(seedUser)
	}
	if seedPass != "" {
		pass = seedPass
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	if err := a.put(MetaUsername, user); err != nil {
		return err
	}
	if err := a.put(MetaPasswordHash, string(hash)); err != nil {
		return err
	}
	return nil
}

func (a *Account) Username() (string, error) {
	user, ok, err := a.get(MetaUsername)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("admin username not configured")
	}
	return user, nil
}

// Authenticate checks username + password against meta.
func (a *Account) Authenticate(username, password string) error {
	storedUser, ok, err := a.get(MetaUsername)
	if err != nil {
		return err
	}
	hash, okHash, err := a.get(MetaPasswordHash)
	if err != nil {
		return err
	}
	if !ok || !okHash {
		return ErrInvalidCredentials
	}
	if subtleUsernameEqual(storedUser, username) != 1 {
		// Still run bcrypt to reduce timing oracle on username.
		_ = bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
		return ErrInvalidCredentials
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return ErrInvalidCredentials
	}
	return nil
}

func subtleUsernameEqual(a, b string) int {
	if len(a) != len(b) {
		return 0
	}
	var v byte
	for i := 0; i < len(a); i++ {
		v |= a[i] ^ b[i]
	}
	if v == 0 {
		return 1
	}
	return 0
}

// UpdateAccountInput updates username and/or password after verifying currentPassword.
type UpdateAccountInput struct {
	Username        string
	CurrentPassword string
	NewPassword     string
	ConfirmPassword string
}

func (a *Account) Update(in UpdateAccountInput) error {
	if strings.TrimSpace(in.CurrentPassword) == "" {
		return fmt.Errorf("%w: currentPassword required", ErrBadRequest)
	}
	currentUser, err := a.Username()
	if err != nil {
		return err
	}
	if err := a.Authenticate(currentUser, in.CurrentPassword); err != nil {
		return err
	}

	newUser := strings.TrimSpace(in.Username)
	changingUser := newUser != "" && newUser != currentUser
	changingPass := in.NewPassword != "" || in.ConfirmPassword != ""

	if !changingUser && !changingPass {
		return fmt.Errorf("%w: nothing to update", ErrBadRequest)
	}
	if changingPass {
		if in.NewPassword == "" {
			return fmt.Errorf("%w: newPassword required", ErrBadRequest)
		}
		if in.NewPassword != in.ConfirmPassword {
			return fmt.Errorf("%w: passwords do not match", ErrBadRequest)
		}
	}

	if changingUser {
		if err := a.put(MetaUsername, newUser); err != nil {
			return err
		}
	}
	if changingPass {
		hash, err := bcrypt.GenerateFromPassword([]byte(in.NewPassword), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		if err := a.put(MetaPasswordHash, string(hash)); err != nil {
			return err
		}
	}
	return nil
}
