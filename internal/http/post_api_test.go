package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	syncpkg "github.com/youmean/umean-server/internal/sync"
)

func TestPublishArticleSnapshot(t *testing.T) {
	handler := newTestRouter(t, "admin", "s3cret")
	key := issueKey(t, handler)
	cookies := loginAdmin(t, handler)
	categoryID := createCategory(t, handler, cookies, "随笔")
	otherID := createCategory(t, handler, cookies, "项目")

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/sync/posts/publish", bytes.NewBufferString(`{"noteId":1,"bookId":1}`)))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("unauth publish: %d", w.Code)
	}

	const (
		bookID  = int64(10)
		firstID = int64(20)
		laterID = int64(30)
		snipID  = int64(40)
		missID  = int64(50)
		image   = "2020/01/02/0123456789abcdef.jpg"
		hidden  = "2020/01/02/ffffffffffffffff.jpg"
		missing = "2020/01/02/0000000000000000.jpg"
	)
	paragraph := strings.Repeat("文", 200)
	bookParent := bookID
	uploadAsset(t, handler, key, image, firstID, "pixels")
	uploadAsset(t, handler, key, hidden, firstID, "secret")

	pushNotes(t, handler, key,
		noteItem(bookID, "book", nil, "书", docParagraph("目录"), []int64{laterID, firstID}, 1, nil),
		noteItem(firstID, "note", &bookParent, "先发", docWithImage(paragraph, "asset:"+image), nil, 1, nil),
		noteItem(laterID, "note", &bookParent, "后写先排", docParagraph("后一篇"), nil, 1, nil),
		noteItem(snipID, "snippet", nil, "随记", docParagraph("不发布"), nil, 1, nil),
		noteItem(missID, "note", &bookParent, "缺图", docWithImage("缺", "asset:"+missing), nil, 1, nil),
	)

	status, errCode := publishStatus(t, handler, key, map[string]any{"noteId": firstID, "bookId": bookID})
	if status != http.StatusBadRequest || errCode != "category_required" {
		t.Fatalf("first publish: %d %s", status, errCode)
	}

	status, body := publish(t, handler, key, map[string]any{
		"noteId": firstID, "bookId": bookID, "categoryId": categoryID,
	})
	if status != http.StatusOK {
		t.Fatalf("publish: %d %s", status, body)
	}
	var published struct {
		CategoryID  int64  `json:"categoryId"`
		Title       string `json:"title"`
		PublishedAt string `json:"publishedAt"`
	}
	if err := json.Unmarshal([]byte(body), &published); err != nil {
		t.Fatal(err)
	}
	if published.CategoryID != categoryID || published.Title != "先发" || published.PublishedAt == "" {
		t.Fatalf("published: %#v", published)
	}

	if got := mediaBody(t, handler, image); got != "pixels" {
		t.Fatalf("media: %q", got)
	}
	if code := mediaStatus(t, handler, hidden); code != http.StatusNotFound {
		t.Fatalf("unpublished asset via /media: %d", code)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/sync/assets/"+hidden, nil)
	req.Header.Set("Authorization", "Bearer "+key)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK || w.Body.String() != "secret" {
		t.Fatalf("sync asset still private: %d %s", w.Code, w.Body.String())
	}

	status, body = publish(t, handler, key, map[string]any{"noteId": laterID, "bookId": bookID})
	if status != http.StatusOK {
		t.Fatalf("second publish: %d %s", status, body)
	}
	status, errCode = publishStatus(t, handler, key, map[string]any{
		"noteId": laterID, "bookId": bookID, "categoryId": otherID,
	})
	if status != http.StatusConflict || errCode != "category_mismatch" {
		t.Fatalf("mismatch: %d %s", status, errCode)
	}
	status, errCode = publishStatus(t, handler, key, map[string]any{"noteId": snipID, "bookId": bookID})
	if status != http.StatusBadRequest || errCode != "bad request" {
		t.Fatalf("snippet: %d %s", status, errCode)
	}
	status, errCode = publishStatus(t, handler, key, map[string]any{"noteId": missID, "bookId": bookID})
	if status != http.StatusBadRequest || errCode != "asset_missing" {
		t.Fatalf("missing asset: %d %s", status, errCode)
	}
	if code := publicStatus(t, handler, "/api/blog/posts/"+strconv.FormatInt(missID, 10)); code != http.StatusNotFound {
		t.Fatalf("missing article was stored: %d", code)
	}

	detail := publicDetail(t, handler, firstID)
	if detail.BookTitle != "书" || detail.Excerpt != strings.Repeat("文", 140) {
		t.Fatalf("detail meta: %#v", detail)
	}
	if len(detail.Siblings) != 2 || detail.Siblings[0].NoteID != laterID || detail.Siblings[1].NoteID != firstID {
		t.Fatalf("siblings: %#v", detail.Siblings)
	}
	content := string(detail.Content)
	if !strings.Contains(content, "/media/"+image) || !strings.Contains(content, "https://example.com/a.png") || strings.Contains(content, "asset:") {
		t.Fatalf("content: %s", content)
	}

	list := publicList(t, handler, "")
	if len(list) != 2 || list[0].NoteID != laterID || list[1].NoteID != firstID {
		t.Fatalf("list order: %#v", list)
	}
	if list[0].CategoryName != "随笔" {
		t.Fatalf("category name: %#v", list[0])
	}
	filtered := publicList(t, handler, "?categoryId="+strconv.FormatInt(categoryID, 10))
	if len(filtered) != 2 {
		t.Fatalf("filter: %#v", filtered)
	}
	if got := publicList(t, handler, "?categoryId="+strconv.FormatInt(otherID, 10)); len(got) != 0 {
		t.Fatalf("other category: %#v", got)
	}
	if code := publicStatus(t, handler, "/api/blog/posts?categoryId=nope"); code != http.StatusBadRequest {
		t.Fatalf("bad filter: %d", code)
	}

	del := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/admin/blog/categories/"+strconv.FormatInt(categoryID, 10), nil)
	withCookies(req, cookies)
	handler.ServeHTTP(del, req)
	if del.Code != http.StatusConflict {
		t.Fatalf("delete in-use category: %d %s", del.Code, del.Body.String())
	}

	base := int64(1)
	pushNotes(t, handler, key, noteItem(firstID, "note", &bookParent, "改过", docWithImage("新段", "asset:"+image), nil, 2, &base))
	status, body = publish(t, handler, key, map[string]any{"noteId": firstID, "bookId": bookID})
	if status != http.StatusOK {
		t.Fatalf("republish: %d %s", status, body)
	}
	var again struct {
		Title       string `json:"title"`
		PublishedAt string `json:"publishedAt"`
	}
	if err := json.Unmarshal([]byte(body), &again); err != nil {
		t.Fatal(err)
	}
	if again.Title != "改过" || again.PublishedAt != published.PublishedAt {
		t.Fatalf("republish kept publish time: %#v vs %s", again, published.PublishedAt)
	}
	detail = publicDetail(t, handler, firstID)
	if detail.Title != "改过" || detail.Excerpt != "新段" || detail.Siblings[1].Title != "改过" {
		t.Fatalf("republished detail: %#v", detail)
	}

	unpublish(t, handler, key, laterID)
	if got := publicList(t, handler, ""); len(got) != 1 || got[0].NoteID != firstID {
		t.Fatalf("after one unpublish: %#v", got)
	}
	if got := mediaBody(t, handler, image); got != "pixels" {
		t.Fatalf("image still published: %q", got)
	}
	unpublish(t, handler, key, firstID)
	if code := mediaStatus(t, handler, image); code != http.StatusNotFound {
		t.Fatalf("media after unpublish: %d", code)
	}
	if code := publicStatus(t, handler, "/api/blog/posts/"+strconv.FormatInt(firstID, 10)); code != http.StatusNotFound {
		t.Fatalf("gone post: %d", code)
	}
	status, errCode = publishStatus(t, handler, key, map[string]any{"noteId": firstID, "bookId": bookID})
	if status != http.StatusBadRequest || errCode != "category_required" {
		t.Fatalf("category cleared: %d %s", status, errCode)
	}

	del = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/admin/blog/categories/"+strconv.FormatInt(categoryID, 10), nil)
	withCookies(req, cookies)
	handler.ServeHTTP(del, req)
	if del.Code != http.StatusNoContent {
		t.Fatalf("delete free category: %d %s", del.Code, del.Body.String())
	}
}

func TestListBookPostsAndCategories(t *testing.T) {
	handler := newTestRouter(t, "admin", "s3cret")
	key := issueKey(t, handler)
	cookies := loginAdmin(t, handler)
	categoryID := createCategory(t, handler, cookies, "随笔")

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/sync/blog/categories", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("unauth categories: %d", w.Code)
	}
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, authed(http.MethodGet, "/api/sync/posts?bookId=10", key, ""))
	if w.Code != http.StatusOK {
		t.Fatalf("empty book: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, authed(http.MethodGet, "/api/sync/posts?bookId=nope", key, ""))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad book: %d", w.Code)
	}
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/sync/posts?bookId=10", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("unauth book posts: %d", w.Code)
	}

	const bookID = int64(10)
	const noteID = int64(20)
	parent := bookID
	pushNotes(t, handler, key,
		noteItem(bookID, "book", nil, "书", docParagraph("目录"), []int64{noteID}, 1, nil),
		noteItem(noteID, "note", &parent, "一篇", docParagraph("正文"), nil, 1, nil),
	)
	status, body := publish(t, handler, key, map[string]any{
		"noteId": noteID, "bookId": bookID, "categoryId": categoryID,
	})
	if status != http.StatusOK {
		t.Fatalf("publish: %d %s", status, body)
	}

	w = httptest.NewRecorder()
	handler.ServeHTTP(w, authed(http.MethodGet, "/api/sync/blog/categories", key, ""))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "随笔") {
		t.Fatalf("categories: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, authed(http.MethodGet, "/api/sync/posts?bookId=10", key, ""))
	if w.Code != http.StatusOK {
		t.Fatalf("book posts: %d %s", w.Code, w.Body.String())
	}
	var listed struct {
		Posts []struct {
			NoteID    int64  `json:"noteId"`
			UpdatedAt string `json:"updatedAt"`
			Title     string `json:"title"`
		} `json:"posts"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Posts) != 1 || listed.Posts[0].NoteID != noteID || listed.Posts[0].UpdatedAt == "" || listed.Posts[0].Title != "" {
		t.Fatalf("book posts body: %s", w.Body.String())
	}
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, authed(http.MethodGet, "/api/sync/posts?bookId=11", key, ""))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"posts":[]`) {
		t.Fatalf("other book: %d %s", w.Code, w.Body.String())
	}
}

func TestPublishCopiesTags(t *testing.T) {
	handler := newTestRouter(t, "admin", "s3cret")
	key := issueKey(t, handler)
	cookies := loginAdmin(t, handler)
	categoryID := createCategory(t, handler, cookies, "随笔")

	const (
		bookID = int64(12)
		noteID = int64(21)
	)
	parent := bookID
	item := noteItem(noteID, "note", &parent, "带标签", docParagraph("正文"), nil, 1, nil)
	item.Note.Tags = []string{" Go ", "Go", "", "go"}
	pushNotes(t, handler, key,
		noteItem(bookID, "book", nil, "书", docParagraph("目录"), []int64{noteID}, 1, nil),
		item,
	)
	status, body := publish(t, handler, key, map[string]any{
		"noteId": noteID, "bookId": bookID, "categoryId": categoryID,
	})
	if status != http.StatusOK {
		t.Fatalf("publish: %d %s", status, body)
	}
	detail := publicDetail(t, handler, noteID)
	if len(detail.Tags) != 2 || detail.Tags[0] != "Go" || detail.Tags[1] != "go" {
		t.Fatalf("tags: %#v", detail.Tags)
	}
	listed := publicList(t, handler, "")
	if len(listed) != 1 || len(listed[0].Tags) != 2 || listed[0].Tags[0] != "Go" {
		t.Fatalf("list tags: %#v", listed)
	}

	base := int64(1)
	again := noteItem(noteID, "note", &parent, "带标签", docParagraph("正文"), nil, 2, &base)
	again.Note.Tags = []string{"随笔"}
	pushNotes(t, handler, key, again)
	status, body = publish(t, handler, key, map[string]any{"noteId": noteID, "bookId": bookID})
	if status != http.StatusOK {
		t.Fatalf("republish: %d %s", status, body)
	}
	detail = publicDetail(t, handler, noteID)
	if len(detail.Tags) != 1 || detail.Tags[0] != "随笔" {
		t.Fatalf("replaced tags: %#v", detail.Tags)
	}
	unpublish(t, handler, key, noteID)
	if code := publicStatus(t, handler, "/api/blog/posts/"+strconv.FormatInt(noteID, 10)); code != http.StatusNotFound {
		t.Fatalf("unpublished: %d", code)
	}
}

func TestPublishSharedAssetKeepsFileUntilLastArticle(t *testing.T) {
	handler := newTestRouter(t, "admin", "s3cret")
	key := issueKey(t, handler)
	cookies := loginAdmin(t, handler)
	categoryID := createCategory(t, handler, cookies, "随笔")

	const (
		bookID = int64(11)
		left   = int64(21)
		right  = int64(22)
		image  = "2020/03/04/abcdef0123456789.jpg"
	)
	parent := bookID
	uploadAsset(t, handler, key, image, left, "shared")
	pushNotes(t, handler, key,
		noteItem(bookID, "book", nil, "合集", docParagraph("目录"), []int64{left, right}, 1, nil),
		noteItem(left, "note", &parent, "左", docWithImage("左", "asset:"+image), nil, 1, nil),
		noteItem(right, "note", &parent, "右", docWithImage("右", "asset:"+image), nil, 1, nil),
	)
	status, body := publish(t, handler, key, map[string]any{"noteId": left, "bookId": bookID, "categoryId": categoryID})
	if status != http.StatusOK {
		t.Fatalf("left: %d %s", status, body)
	}
	status, body = publish(t, handler, key, map[string]any{"noteId": right, "bookId": bookID})
	if status != http.StatusOK {
		t.Fatalf("right: %d %s", status, body)
	}
	unpublish(t, handler, key, left)
	if got := mediaBody(t, handler, image); got != "shared" {
		t.Fatalf("shared file removed early: %q", got)
	}
	unpublish(t, handler, key, right)
	if code := mediaStatus(t, handler, image); code != http.StatusNotFound {
		t.Fatalf("shared file left behind: %d", code)
	}
}

func createCategory(t *testing.T, handler http.Handler, cookies []*http.Cookie, name string) int64 {
	t.Helper()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/admin/blog/categories", bytes.NewBufferString(`{"name":"`+name+`"}`))
	req.Header.Set("Content-Type", "application/json")
	withCookies(req, cookies)
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("category %s: %d %s", name, w.Code, w.Body.String())
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.ID < 1 {
		t.Fatalf("category body: %v %s", err, w.Body.String())
	}
	return created.ID
}

func noteItem(id int64, kind string, parent *int64, title, content string, order []int64, version int64, base *int64) syncpkg.PushItem {
	if order == nil {
		order = []int64{}
	}
	return syncpkg.PushItem{
		ID:          id,
		BaseVersion: base,
		Version:     version,
		Note: syncpkg.Note{
			ID:         id,
			Kind:       kind,
			ParentID:   parent,
			Title:      title,
			Content:    json.RawMessage(content),
			Tags:       []string{},
			CitedIn:    []int64{},
			ChildOrder: order,
			CreatedAt:  "2020-01-01T00:00:00Z",
			UpdatedAt:  "2020-01-01T00:00:00Z",
			Version:    version,
		},
	}
}

func docParagraph(text string) string {
	body, _ := json.Marshal(map[string]any{
		"type": "doc",
		"content": []any{
			map[string]any{
				"type": "paragraph",
				"content": []any{
					map[string]any{"type": "text", "text": text},
				},
			},
		},
	})
	return string(body)
}

func docWithImage(text, src string) string {
	body, _ := json.Marshal(map[string]any{
		"type": "doc",
		"content": []any{
			map[string]any{
				"type": "paragraph",
				"content": []any{
					map[string]any{"type": "text", "text": text},
				},
			},
			map[string]any{"type": "image", "attrs": map[string]any{"src": src}},
			map[string]any{"type": "image", "attrs": map[string]any{"src": "https://example.com/a.png"}},
		},
	})
	return string(body)
}

func pushNotes(t *testing.T, handler http.Handler, key string, items ...syncpkg.PushItem) {
	t.Helper()
	body, err := json.Marshal(struct {
		Notes []syncpkg.PushItem `json:"notes"`
	}{Notes: items})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, authed(http.MethodPost, "/api/sync/push", key, string(body)))
	if w.Code != http.StatusOK {
		t.Fatalf("push: %d %s", w.Code, w.Body.String())
	}
	var pushed struct {
		Results []struct {
			Status string `json:"status"`
		} `json:"results"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &pushed); err != nil {
		t.Fatal(err)
	}
	if len(pushed.Results) != len(items) {
		t.Fatalf("push results: %s", w.Body.String())
	}
	for _, result := range pushed.Results {
		if result.Status != "accepted" {
			t.Fatalf("push status: %s", w.Body.String())
		}
	}
}

func uploadAsset(t *testing.T, handler http.Handler, key, storageKey string, noteID int64, body string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/sync/assets", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("X-Storage-Key", storageKey)
	req.Header.Set("X-Note-Id", strconv.FormatInt(noteID, 10))
	req.Header.Set("X-Version", "1")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("upload %s: %d %s", storageKey, w.Code, w.Body.String())
	}
}

func publish(t *testing.T, handler http.Handler, key string, payload map[string]any) (int, string) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, authed(http.MethodPost, "/api/sync/posts/publish", key, string(body)))
	return w.Code, w.Body.String()
}

func publishStatus(t *testing.T, handler http.Handler, key string, payload map[string]any) (int, string) {
	t.Helper()
	code, body := publish(t, handler, key, payload)
	var got struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal([]byte(body), &got)
	return code, got.Error
}

func unpublish(t *testing.T, handler http.Handler, key string, noteID int64) {
	t.Helper()
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, authed(http.MethodPost, "/api/sync/posts/"+strconv.FormatInt(noteID, 10)+"/unpublish", key, ""))
	if w.Code != http.StatusNoContent {
		t.Fatalf("unpublish %d: %d %s", noteID, w.Code, w.Body.String())
	}
}

func mediaStatus(t *testing.T, handler http.Handler, storageKey string) int {
	t.Helper()
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/media/"+storageKey, nil))
	return w.Code
}

func mediaBody(t *testing.T, handler http.Handler, storageKey string) string {
	t.Helper()
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/media/"+storageKey, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("media %s: %d %s", storageKey, w.Code, w.Body.String())
	}
	return w.Body.String()
}

func publicStatus(t *testing.T, handler http.Handler, path string) int {
	t.Helper()
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w.Code
}

type publicPost struct {
	NoteID       int64    `json:"noteId"`
	CategoryName string   `json:"categoryName"`
	Title        string   `json:"title"`
	Excerpt      string   `json:"excerpt"`
	Tags         []string `json:"tags"`
}

type publicDetailBody struct {
	publicPost
	Content   json.RawMessage `json:"content"`
	BookTitle string          `json:"bookTitle"`
	Siblings  []struct {
		NoteID int64  `json:"noteId"`
		Title  string `json:"title"`
	} `json:"siblings"`
}

func publicList(t *testing.T, handler http.Handler, query string) []publicPost {
	t.Helper()
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/blog/posts"+query, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("list: %d %s", w.Code, w.Body.String())
	}
	var body struct {
		Posts []publicPost `json:"posts"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Posts
}

func publicDetail(t *testing.T, handler http.Handler, noteID int64) publicDetailBody {
	t.Helper()
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/blog/posts/"+strconv.FormatInt(noteID, 10), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("detail: %d %s", w.Code, w.Body.String())
	}
	var detail publicDetailBody
	if err := json.Unmarshal(w.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	return detail
}
