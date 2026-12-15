package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/youmean-z/umean-server/internal/post"
)

type PostHandler struct {
	store *post.Store
}

func NewPostHandler(store *post.Store) *PostHandler {
	return &PostHandler{store: store}
}

func (h *PostHandler) Publish(c *gin.Context) {
	var body struct {
		NoteID     int64  `json:"noteId"`
		BookID     int64  `json:"bookId"`
		CategoryID *int64 `json:"categoryId"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
		return
	}
	result, err := h.store.Publish(body.NoteID, body.BookID, body.CategoryID, time.Now())
	if err != nil {
		writePostErr(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *PostHandler) Unpublish(c *gin.Context) {
	noteID, err := strconv.ParseInt(c.Param("noteId"), 10, 64)
	if err != nil || noteID < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	if err := h.store.Unpublish(noteID); err != nil {
		writePostErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *PostHandler) ListBook(c *gin.Context) {
	raw := strings.TrimSpace(c.Query("bookId"))
	bookID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || bookID < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
		return
	}
	list, err := h.store.ListBook(bookID)
	if err != nil {
		writePostErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"posts": list})
}

func (h *PostHandler) ListPublic(c *gin.Context) {
	var categoryID int64
	if raw := strings.TrimSpace(c.Query("categoryId")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 1 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
			return
		}
		categoryID = id
	}
	page, ok := queryBounded(c, "page", 1, 0)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
		return
	}
	pageSize, ok := queryBounded(c, "pageSize", post.DefaultPageSize, post.MaxPageSize)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
		return
	}
	list, err := h.store.List(categoryID, page, pageSize, strings.TrimSpace(c.Query("q")), strings.TrimSpace(c.Query("tag")))
	if err != nil {
		writePostErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"posts":    list.Posts,
		"page":     list.Page,
		"pageSize": list.PageSize,
		"total":    list.Total,
	})
}

// queryBounded reads a positive integer query. An empty value uses fallback.
// max 0 means no upper bound. A missing or invalid value returns ok false.
func queryBounded(c *gin.Context, name string, fallback, max int) (int, bool) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return fallback, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || (max > 0 && n > max) {
		return 0, false
	}
	return n, true
}

func (h *PostHandler) ListTags(c *gin.Context) {
	var categoryID int64
	if raw := strings.TrimSpace(c.Query("categoryId")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 1 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
			return
		}
		categoryID = id
	}
	tags, err := h.store.HotTags(categoryID, 12)
	if err != nil {
		writePostErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"tags": tags})
}

func (h *PostHandler) GetPublic(c *gin.Context) {
	noteID, err := strconv.ParseInt(c.Param("noteId"), 10, 64)
	if err != nil || noteID < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	detail, err := h.store.Get(noteID)
	if err != nil {
		writePostErr(c, err)
		return
	}
	c.JSON(http.StatusOK, detail)
}

func (h *PostHandler) Media(c *gin.Context) {
	key := strings.TrimPrefix(c.Param("key"), "/")
	path, err := h.store.MediaPath(key)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.File(path)
}

func writePostErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, post.ErrCategoryRequired):
		c.JSON(http.StatusBadRequest, gin.H{"error": "category_required"})
	case errors.Is(err, post.ErrCategoryMismatch):
		c.JSON(http.StatusConflict, gin.H{"error": "category_mismatch"})
	case errors.Is(err, post.ErrAssetMissing):
		c.JSON(http.StatusBadRequest, gin.H{"error": "asset_missing"})
	case errors.Is(err, post.ErrBadRequest):
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
	case errors.Is(err, post.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "post request failed"})
	}
}
