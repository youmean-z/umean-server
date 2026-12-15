package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/youmean-z/umean-server/internal/blog"
)

type BlogHandler struct {
	store *blog.Store
}

func NewBlogHandler(store *blog.Store) *BlogHandler {
	return &BlogHandler{store: store}
}

func (h *BlogHandler) GetAdmin(c *gin.Context) {
	site, err := h.store.Public()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "read site failed"})
		return
	}
	c.JSON(http.StatusOK, site)
}

func (h *BlogHandler) PutAdmin(c *gin.Context) {
	var body struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		SiteURL     string `json:"siteUrl"`
		Lang        string `json:"lang"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
		return
	}
	if _, err := h.store.SaveText(body.Title, body.Description, body.SiteURL, body.Lang); err != nil {
		writeBlogErr(c, err)
		return
	}
	h.GetAdmin(c)
}

func (h *BlogHandler) UploadLogo(c *gin.Context) {
	h.uploadBrand(c, "logo")
}

func (h *BlogHandler) UploadFavicon(c *gin.Context) {
	h.uploadBrand(c, "favicon")
}

func (h *BlogHandler) DeleteLogo(c *gin.Context) {
	h.clearBrand(c, "logo")
}

func (h *BlogHandler) DeleteFavicon(c *gin.Context) {
	h.clearBrand(c, "favicon")
}

func (h *BlogHandler) uploadBrand(c *gin.Context, kind string) {
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing file"})
		return
	}
	opened, err := file.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "read file failed"})
		return
	}
	defer opened.Close()
	body, err := blog.ReadAllLimit(opened, 2<<20)
	if err != nil {
		writeBlogErr(c, err)
		return
	}
	if _, err := h.store.SaveBrand(kind, body); err != nil {
		writeBlogErr(c, err)
		return
	}
	h.GetAdmin(c)
}

func (h *BlogHandler) clearBrand(c *gin.Context, kind string) {
	if err := h.store.ClearBrand(kind); err != nil {
		writeBlogErr(c, err)
		return
	}
	h.GetAdmin(c)
}

func (h *BlogHandler) ListCategories(c *gin.Context) {
	list, err := h.store.List()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "list categories failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"categories": list})
}

func (h *BlogHandler) CreateCategory(c *gin.Context) {
	var body struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
		return
	}
	category, err := h.store.Create(body.Name, time.Now())
	if err != nil {
		writeBlogErr(c, err)
		return
	}
	c.JSON(http.StatusOK, category)
}

func (h *BlogHandler) RenameCategory(c *gin.Context) {
	id, ok := categoryID(c)
	if !ok {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
		return
	}
	category, err := h.store.Rename(id, body.Name, time.Now())
	if err != nil {
		writeBlogErr(c, err)
		return
	}
	c.JSON(http.StatusOK, category)
}

func (h *BlogHandler) DeleteCategory(c *gin.Context) {
	id, ok := categoryID(c)
	if !ok {
		return
	}
	if err := h.store.Delete(id); err != nil {
		writeBlogErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *BlogHandler) ReorderCategories(c *gin.Context) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
		return
	}
	list, err := h.store.Reorder(body.IDs, time.Now())
	if err != nil {
		writeBlogErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"categories": list})
}

func (h *BlogHandler) GetPublic(c *gin.Context) {
	site, err := h.store.Public()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "read site failed"})
		return
	}
	c.JSON(http.StatusOK, site)
}

func (h *BlogHandler) GetLogo(c *gin.Context) {
	h.serveBrand(c, "logo")
}

func (h *BlogHandler) GetFavicon(c *gin.Context) {
	h.serveBrand(c, "favicon")
}

func (h *BlogHandler) serveBrand(c *gin.Context, kind string) {
	body, mime, err := h.store.OpenBrand(kind)
	if err != nil {
		writeBlogErr(c, err)
		return
	}
	c.Header("Cache-Control", "public, max-age=60")
	c.Data(http.StatusOK, mime, body)
}

func categoryID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return 0, false
	}
	return id, true
}

func writeBlogErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, blog.ErrBadRequest):
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
	case errors.Is(err, blog.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	case errors.Is(err, blog.ErrInUse):
		c.JSON(http.StatusConflict, gin.H{"error": "category in use"})
	case errors.Is(err, io.EOF):
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "blog request failed"})
	}
}
