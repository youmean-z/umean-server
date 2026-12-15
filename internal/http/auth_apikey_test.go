package httpapi

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/youmean-z/umean-server/internal/auth"
	"github.com/youmean-z/umean-server/internal/config"
	"github.com/youmean-z/umean-server/internal/store"
)

func newTestRouter(t *testing.T, user, pass string) http.Handler {
	t.Helper()
	handler, _ := newTestRouterDB(t, user, pass)
	return handler
}

func newTestRouterDB(t *testing.T, user, pass string) (http.Handler, *sql.DB) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	if err := auth.NewAccount(db).EnsureDefaults(user, pass); err != nil {
		t.Fatal(err)
	}
	handler := NewRouter(db, config.Config{
		SessionHMAC: "session-secret",
		DataDir:     dir,
		AssetsDir:   filepath.Join(dir, "assets"),
	})
	return handler, db
}

func TestLoginAndAPIKeys(t *testing.T) {
	r := newTestRouter(t, "admin", "s3cret")

	// wrong password
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/admin/login", bytes.NewBufferString(`{"username":"admin","password":"nope"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("login wrong: %d %s", w.Code, w.Body.String())
	}

	// login ok
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/admin/login", bytes.NewBufferString(`{"username":"admin","password":"s3cret"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("login: %d %s", w.Code, w.Body.String())
	}
	cookies := w.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie")
	}

	// me
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/admin/me", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("me: %d %s", w.Code, w.Body.String())
	}
	var me struct {
		Username string `json:"username"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &me)
	if me.Username != "admin" {
		t.Fatalf("me username: %#v", me)
	}

	// list without cookie
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/admin/api-keys", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("list unauth: %d", w.Code)
	}

	// create key
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/admin/api-keys", bytes.NewBufferString(`{"name":"desktop"}`))
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	var created struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.Key == "" {
		t.Fatalf("create body: %v %s", err, w.Body.String())
	}

	// sync route with bearer
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/sync/pull", nil)
	req.Header.Set("Authorization", "Bearer "+created.Key)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("sync pull with key: %d %s", w.Code, w.Body.String())
	}

	// revoke
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/admin/api-keys", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	r.ServeHTTP(w, req)
	var listed struct {
		Keys []struct {
			ID string `json:"id"`
		} `json:"keys"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &listed)
	if len(listed.Keys) != 1 {
		t.Fatalf("list keys: %#v", listed)
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/admin/api-keys/"+listed.Keys[0].ID, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("revoke: %d %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/sync/pull", nil)
	req.Header.Set("Authorization", "Bearer "+created.Key)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("revoked key should 401, got %d", w.Code)
	}
}

func TestUpdateAccount(t *testing.T) {
	r := newTestRouter(t, "admin", "s3cret")

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/admin/login", bytes.NewBufferString(`{"username":"admin","password":"s3cret"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	cookies := w.Result().Cookies()

	// mismatch confirm
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/admin/account", bytes.NewBufferString(
		`{"currentPassword":"s3cret","newPassword":"a","confirmPassword":"b"}`,
	))
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("mismatch: %d %s", w.Code, w.Body.String())
	}

	// change username+password
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/admin/account", bytes.NewBufferString(
		`{"username":"boss","currentPassword":"s3cret","newPassword":"newpass","confirmPassword":"newpass"}`,
	))
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("update: %d %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/admin/login", bytes.NewBufferString(`{"username":"admin","password":"s3cret"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("old creds should fail: %d", w.Code)
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/admin/login", bytes.NewBufferString(`{"username":"boss","password":"newpass"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("new creds: %d %s", w.Code, w.Body.String())
	}
}
