package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type PostHandler struct{}

func NewPostHandler() *PostHandler { return &PostHandler{} }

func (h *PostHandler) Publish(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "todo: publish post"})
}

func (h *PostHandler) Unpublish(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "todo: unpublish post"})
}

func (h *PostHandler) ListPublic(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "todo: list public posts"})
}

func (h *PostHandler) GetPublic(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "todo: get public post"})
}
