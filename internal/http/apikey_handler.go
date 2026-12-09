package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type APIKeyHandler struct{}

func NewAPIKeyHandler() *APIKeyHandler { return &APIKeyHandler{} }

func (h *APIKeyHandler) List(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "todo: list api keys"})
}

func (h *APIKeyHandler) Create(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "todo: create api key"})
}

func (h *APIKeyHandler) Revoke(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "todo: revoke api key"})
}
