package httpapi

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// APIKeyAuth validates Authorization: Bearer <api-key> for sync/device/asset routes.
// Implementation filled later; currently a stub that rejects empty tokens.
func APIKeyAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := c.GetHeader("Authorization")
		if !strings.HasPrefix(raw, "Bearer ") || strings.TrimSpace(raw[7:]) == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing api key"})
			return
		}
		// TODO: look up key_hash in api_keys
		c.Next()
	}
}

// AdminSession protects console JSON APIs after password login.
func AdminSession() gin.HandlerFunc {
	return func(c *gin.Context) {
		// TODO: verify signed session cookie
		c.Next()
	}
}
