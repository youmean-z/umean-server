package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type AssetHandler struct{}

func NewAssetHandler() *AssetHandler { return &AssetHandler{} }

func (h *AssetHandler) Upload(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "todo: asset upload"})
}

func (h *AssetHandler) Download(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "todo: asset download"})
}
