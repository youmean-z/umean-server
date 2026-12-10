package auth

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestSessionRoundTrip(t *testing.T) {
	s := NewSession("test-secret", false)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	token := s.Sign(now)
	if !s.Valid(token, now) {
		t.Fatal("fresh token should be valid")
	}
	if s.Valid(token, now.Add(8*24*time.Hour)) {
		t.Fatal("expired token should be invalid")
	}
	if s.Valid(token+"x", now) {
		t.Fatal("tampered token should be invalid")
	}
}

func TestCookieHelpers(t *testing.T) {
	s := NewSession("test-secret", false)
	now := time.Now()
	rec := httptest.NewRecorder()
	s.SetCookie(rec, now)
	res := rec.Result()
	defer res.Body.Close()
	cookies := res.Cookies()
	if len(cookies) != 1 || cookies[0].Name != CookieName || cookies[0].Value == "" {
		t.Fatalf("expected session cookie, got %#v", cookies)
	}
	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(cookies[0])
	if !s.FromRequest(req, now) {
		t.Fatal("cookie from request should validate")
	}
}
