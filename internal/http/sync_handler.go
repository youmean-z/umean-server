package httpapi

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/youmean-z/umean-server/internal/asset"
	"github.com/youmean-z/umean-server/internal/post"
	"github.com/youmean-z/umean-server/internal/sync"
)

type SyncHandler struct {
	notes  *sync.Service
	assets *asset.Store
	posts  *post.Store
}

func NewSyncHandler(notes *sync.Service, assets *asset.Store, posts *post.Store) *SyncHandler {
	return &SyncHandler{notes: notes, assets: assets, posts: posts}
}

func (h *SyncHandler) Push(c *gin.Context) {
	var body struct {
		Notes []sync.PushItem `json:"notes"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
		return
	}
	if len(body.Notes) > 50 {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "batch too large"})
		return
	}
	results, err := h.notes.Push(body.Notes, time.Now())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "push rejected"})
		return
	}
	if results == nil {
		results = []sync.PushResult{}
	}
	for _, result := range results {
		if result.Status != "accepted" || result.Note == nil {
			continue
		}
		if result.Note.Kind != "book" || result.Note.DeletedAt != nil {
			continue
		}
		if err := h.posts.SyncBookOrder(result.Note.ID); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "book order failed"})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"results": results})
}

func (h *SyncHandler) Pull(c *gin.Context) {
	after := queryInt(c, "after")
	assetAfter := queryInt(c, "assetAfter")
	limit := int(queryInt(c, "limit"))
	notes, noteCursor, err := h.notes.Pull(after, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "pull failed"})
		return
	}
	assets, assetCursor, err := h.assets.Pull(assetAfter, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "pull failed"})
		return
	}
	if notes == nil {
		notes = []sync.Change{}
	}
	if assets == nil {
		assets = []asset.Change{}
	}
	c.JSON(http.StatusOK, gin.H{
		"notes":       notes,
		"noteCursor":  noteCursor,
		"assets":      assets,
		"assetCursor": assetCursor,
	})
}

func queryInt(c *gin.Context, name string) int64 {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return 0
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 0 {
		return 0
	}
	return value
}

type AssetHandler struct {
	store *asset.Store
}

func NewAssetHandler(store *asset.Store) *AssetHandler {
	return &AssetHandler{store: store}
}

func (h *AssetHandler) Upload(c *gin.Context) {
	key := strings.TrimSpace(c.GetHeader("X-Storage-Key"))
	noteID, err := strconv.ParseInt(strings.TrimSpace(c.GetHeader("X-Note-Id")), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid note id"})
		return
	}
	version, err := strconv.ParseInt(strings.TrimSpace(c.GetHeader("X-Version")), 10, 64)
	if err != nil || version < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid version"})
		return
	}
	var base *int64
	if raw := strings.TrimSpace(c.GetHeader("X-Base-Version")); raw != "" {
		parsed, perr := strconv.ParseInt(raw, 10, 64)
		if perr != nil || parsed < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid base version"})
			return
		}
		base = &parsed
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 20<<20+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "read body"})
		return
	}
	if len(body) > 20<<20 {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "asset too large"})
		return
	}
	meta := asset.Meta{
		StorageKey: key,
		NoteID:     noteID,
		Mime:       c.GetHeader("X-Mime"),
		CreatedAt:  c.GetHeader("X-Created-At"),
		UpdatedAt:  c.GetHeader("X-Updated-At"),
		Version:    version,
	}
	if meta.CreatedAt == "" {
		meta.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if meta.UpdatedAt == "" {
		meta.UpdatedAt = meta.CreatedAt
	}
	if deleted := strings.TrimSpace(c.GetHeader("X-Deleted-At")); deleted != "" {
		meta.DeletedAt = &deleted
	}
	result, err := h.store.Put(meta, body, base, time.Now())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "asset rejected"})
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *AssetHandler) Download(c *gin.Context) {
	key := strings.TrimPrefix(c.Param("key"), "/")
	body, meta, err := h.store.Open(key)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	c.Header("X-Version", strconv.FormatInt(meta.Version, 10))
	c.Header("X-Note-Id", strconv.FormatInt(meta.NoteID, 10))
	c.Header("X-Sha256", meta.SHA256)
	c.Data(http.StatusOK, "image/jpeg", body)
}
