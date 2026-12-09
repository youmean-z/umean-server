package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type DeviceHandler struct{}

func NewDeviceHandler() *DeviceHandler { return &DeviceHandler{} }

func (h *DeviceHandler) Claim(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "todo: device claim"})
}

func (h *DeviceHandler) Retire(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "todo: device retire"})
}
