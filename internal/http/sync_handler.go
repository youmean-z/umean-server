package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type SyncHandler struct{}

func NewSyncHandler() *SyncHandler { return &SyncHandler{} }

func (h *SyncHandler) Push(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "todo: sync push"})
}

func (h *SyncHandler) Pull(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "todo: sync pull"})
}
