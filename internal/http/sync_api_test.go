package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func issueKey(t *testing.T, handler http.Handler) string {
	t.Helper()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/admin/login", bytes.NewBufferString(`{"username":"admin","password":"s3cret"}`))
	req.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("login: %d %s", w.Code, w.Body.String())
	}
	cookies := w.Result().Cookies()

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/admin/api-keys", bytes.NewBufferString(`{"name":"sync"}`))
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("create key: %d %s", w.Code, w.Body.String())
	}
	var created struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.Key == "" {
		t.Fatalf("key body: %v %s", err, w.Body.String())
	}
	return created.Key
}

func authed(method, path, key, body string) *http.Request {
	var reader *bytes.Reader
	if body == "" {
		reader = bytes.NewReader(nil)
	} else {
		reader = bytes.NewReader([]byte(body))
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Authorization", "Bearer "+key)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}

func TestSyncPreflightAllowsBrowserOrigin(t *testing.T) {
	handler := newTestRouter(t, "admin", "s3cret")
	req := httptest.NewRequest(http.MethodOptions, "/api/sync/devices/claim", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("preflight: %d %s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("allow origin: %q", got)
	}
	if !strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Fatalf("allow headers: %q", w.Header().Get("Access-Control-Allow-Headers"))
	}
}

func TestDeviceClaimIsIdempotent(t *testing.T) {
	handler := newTestRouter(t, "admin", "s3cret")
	key := issueKey(t, handler)
	body := `{"installId":"install-1","deviceIds":[4,9]}`

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, authed(http.MethodPost, "/api/sync/devices/claim", key, body))
	if w.Code != http.StatusOK {
		t.Fatalf("claim: %d %s", w.Code, w.Body.String())
	}
	var first struct {
		Mapping map[string]int `json:"mapping"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	if first.Mapping["4"] == first.Mapping["9"] || first.Mapping["4"] == 4 || first.Mapping["9"] == 9 {
		t.Fatalf("expected fresh distinct ids, got %#v", first.Mapping)
	}

	w = httptest.NewRecorder()
	handler.ServeHTTP(w, authed(http.MethodPost, "/api/sync/devices/claim", key, body))
	if w.Code != http.StatusOK {
		t.Fatalf("reclaim: %d %s", w.Code, w.Body.String())
	}
	var second struct {
		Mapping map[string]int `json:"mapping"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &second); err != nil {
		t.Fatal(err)
	}
	if second.Mapping["4"] != first.Mapping["4"] || second.Mapping["9"] != first.Mapping["9"] {
		t.Fatalf("mapping changed: %#v vs %#v", first.Mapping, second.Mapping)
	}
}

func TestPushPullAndConflict(t *testing.T) {
	handler := newTestRouter(t, "admin", "s3cret")
	key := issueKey(t, handler)

	note := `{
		"id": 1000,
		"baseVersion": null,
		"version": 1,
		"note": {
			"id": 1000,
			"kind": "note",
			"parentId": null,
			"title": "Hello",
			"content": {"type":"doc","content":[{"type":"paragraph"}]},
			"tags": [],
			"citedIn": [],
			"childOrder": [],
			"createdAt": "2020-01-01T00:00:00Z",
			"updatedAt": "2020-01-01T00:00:00Z",
			"version": 1,
			"deletedAt": null
		}
	}`
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, authed(http.MethodPost, "/api/sync/push", key, `{"notes":[`+note+`]}`))
	if w.Code != http.StatusOK {
		t.Fatalf("push: %d %s", w.Code, w.Body.String())
	}
	var pushed struct {
		Results []struct {
			Status string `json:"status"`
		} `json:"results"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &pushed); err != nil || len(pushed.Results) != 1 {
		t.Fatalf("push body: %v %s", err, w.Body.String())
	}
	if pushed.Results[0].Status != "accepted" {
		t.Fatalf("status: %s", pushed.Results[0].Status)
	}

	w = httptest.NewRecorder()
	handler.ServeHTTP(w, authed(http.MethodPost, "/api/sync/push", key, `{"notes":[`+note+`]}`))
	_ = json.Unmarshal(w.Body.Bytes(), &pushed)
	if pushed.Results[0].Status != "identical" {
		t.Fatalf("identical: %#v %s", pushed, w.Body.String())
	}

	conflict := `{
		"id": 1000,
		"baseVersion": 1,
		"version": 1,
		"note": {
			"id": 1000,
			"kind": "note",
			"parentId": null,
			"title": "Changed",
			"content": {"type":"doc","content":[{"type":"paragraph"}]},
			"tags": [],
			"citedIn": [],
			"childOrder": [],
			"createdAt": "2020-01-01T00:00:00Z",
			"updatedAt": "2020-01-02T00:00:00Z",
			"version": 1,
			"deletedAt": null
		}
	}`
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, authed(http.MethodPost, "/api/sync/push", key, `{"notes":[`+conflict+`]}`))
	_ = json.Unmarshal(w.Body.Bytes(), &pushed)
	if pushed.Results[0].Status != "conflict" {
		t.Fatalf("conflict: %#v %s", pushed, w.Body.String())
	}

	w = httptest.NewRecorder()
	handler.ServeHTTP(w, authed(http.MethodGet, "/api/sync/pull?after=0", key, ""))
	if w.Code != http.StatusOK {
		t.Fatalf("pull: %d %s", w.Code, w.Body.String())
	}
	var pulled struct {
		Notes []struct {
			Seq  int64 `json:"seq"`
			Note struct {
				Title string `json:"title"`
			} `json:"note"`
		} `json:"notes"`
		NoteCursor int64 `json:"noteCursor"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &pulled); err != nil {
		t.Fatal(err)
	}
	if len(pulled.Notes) != 1 || pulled.Notes[0].Note.Title != "Hello" || pulled.NoteCursor < 1 {
		t.Fatalf("pull body: %#v", pulled)
	}

	w = httptest.NewRecorder()
	handler.ServeHTTP(w, authed(http.MethodGet, "/api/sync/pull?after=100", key, ""))
	_ = json.Unmarshal(w.Body.Bytes(), &pulled)
	if len(pulled.Notes) != 0 {
		t.Fatalf("cursor should skip old rows: %#v", pulled)
	}
}

func TestAssetConflictKeepsOriginalBytes(t *testing.T) {
	handler := newTestRouter(t, "admin", "s3cret")
	key := issueKey(t, handler)
	storageKey := "2020/01/02/0123456789abcdef.jpg"

	upload := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/sync/assets", bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("X-Storage-Key", storageKey)
		req.Header.Set("X-Note-Id", "1000")
		req.Header.Set("X-Version", "1")
		req.Header.Set("Content-Type", "application/octet-stream")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}

	w := upload("one")
	if w.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", w.Code, w.Body.String())
	}
	w = upload("one")
	var same struct {
		Status string `json:"status"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &same)
	if same.Status != "identical" {
		t.Fatalf("identical upload: %s", w.Body.String())
	}
	w = upload("two")
	var clash struct {
		Status string `json:"status"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &clash)
	if clash.Status != "conflict" {
		t.Fatalf("conflict upload: %s", w.Body.String())
	}

	req := httptest.NewRequest(http.MethodGet, "/api/sync/assets/"+storageKey, nil)
	req.Header.Set("Authorization", "Bearer "+key)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK || w.Body.String() != "one" {
		t.Fatalf("download: %d %s", w.Code, w.Body.String())
	}
}

func TestRetireIsStable(t *testing.T) {
	handler := newTestRouter(t, "admin", "s3cret")
	key := issueKey(t, handler)
	claim := `{"installId":"install-retire","deviceIds":[3]}`
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, authed(http.MethodPost, "/api/sync/devices/claim", key, claim))
	if w.Code != http.StatusOK {
		t.Fatalf("claim: %d %s", w.Code, w.Body.String())
	}
	var claimed struct {
		Mapping map[string]int `json:"mapping"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &claimed); err != nil {
		t.Fatal(err)
	}
	newID, ok := claimed.Mapping["3"]
	if !ok {
		t.Fatalf("missing mapping: %s", w.Body.String())
	}
	body := `{"installId":"install-retire","deviceIds":[` + strconv.Itoa(newID) + `]}`
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, authed(http.MethodPost, "/api/sync/devices/retire", key, body))
	if w.Code != http.StatusOK {
		t.Fatalf("retire: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, authed(http.MethodPost, "/api/sync/devices/retire", key, body))
	var retired struct {
		Retired []int `json:"retired"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &retired); err != nil || len(retired.Retired) != 1 || retired.Retired[0] != newID {
		t.Fatalf("second retire: %s", w.Body.String())
	}
}
