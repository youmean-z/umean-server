package httpapi

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func loginAdmin(t *testing.T, handler http.Handler) []*http.Cookie {
	t.Helper()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/admin/login", bytes.NewBufferString(`{"username":"admin","password":"s3cret"}`))
	req.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("login: %d %s", w.Code, w.Body.String())
	}
	return w.Result().Cookies()
}

func withCookies(req *http.Request, cookies []*http.Cookie) {
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
}

func TestBlogSiteAndCategories(t *testing.T) {
	handler := newTestRouter(t, "admin", "s3cret")

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/admin/blog/site", bytes.NewBufferString(`{"title":"有名"}`))
	req.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("unauth put: %d", w.Code)
	}

	cookies := loginAdmin(t, handler)

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/admin/blog/site", bytes.NewBufferString(
		`{"title":"有名","description":"个人笔记","siteUrl":"https://youmean.cn/","lang":"zh-CN"}`,
	))
	req.Header.Set("Content-Type", "application/json")
	withCookies(req, cookies)
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("put site: %d %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/admin/blog/site", bytes.NewBufferString(`{"siteUrl":"javascript:alert(1)"}`))
	req.Header.Set("Content-Type", "application/json")
	withCookies(req, cookies)
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad url: %d %s", w.Code, w.Body.String())
	}

	var first, second struct {
		ID int64 `json:"id"`
	}
	for _, name := range []string{"随笔", "项目"} {
		w = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPost, "/api/admin/blog/categories", bytes.NewBufferString(`{"name":"`+name+`"}`))
		req.Header.Set("Content-Type", "application/json")
		withCookies(req, cookies)
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("create %s: %d %s", name, w.Code, w.Body.String())
		}
		if name == "随笔" {
			_ = json.Unmarshal(w.Body.Bytes(), &first)
		} else {
			_ = json.Unmarshal(w.Body.Bytes(), &second)
		}
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/admin/blog/categories/order", bytes.NewBufferString(
		`{"ids":[`+strconv.FormatInt(second.ID, 10)+`,`+strconv.FormatInt(first.ID, 10)+`]}`,
	))
	req.Header.Set("Content-Type", "application/json")
	withCookies(req, cookies)
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("reorder: %d %s", w.Code, w.Body.String())
	}

	body := png1x1()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", "logo.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(body); err != nil {
		t.Fatal(err)
	}
	_ = writer.Close()
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/admin/blog/logo", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	withCookies(req, cookies)
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("upload logo: %d %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/blog/site", nil)
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("public site: %d %s", w.Code, w.Body.String())
	}
	var site struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		SiteURL     string `json:"siteUrl"`
		Lang        string `json:"lang"`
		LogoURL     string `json:"logoUrl"`
		FaviconURL  string `json:"faviconUrl"`
		Categories  []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"categories"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &site); err != nil {
		t.Fatal(err)
	}
	if site.Title != "有名" || site.Description != "个人笔记" || site.SiteURL != "https://youmean.cn" || site.Lang != "zh-CN" {
		t.Fatalf("site text: %+v", site)
	}
	if site.LogoURL != "/api/blog/logo" || site.FaviconURL != "" {
		t.Fatalf("brand urls: %+v", site)
	}
	if len(site.Categories) != 2 || site.Categories[0].ID != second.ID || site.Categories[1].Name != "随笔" {
		t.Fatalf("menu order: %+v", site.Categories)
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/blog/logo", nil)
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("logo file: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	if !bytes.Equal(w.Body.Bytes(), body) {
		t.Fatal("logo bytes mismatch")
	}
}

func png1x1() []byte {
	return []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53,
		0xde, 0x00, 0x00, 0x00, 0x0c, 0x49, 0x44, 0x41,
		0x54, 0x08, 0xd7, 0x63, 0xf8, 0xcf, 0xc0, 0x00,
		0x00, 0x00, 0x03, 0x00, 0x01, 0x00, 0x05, 0xfe,
		0xd4, 0xef, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45,
		0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
	}
}
