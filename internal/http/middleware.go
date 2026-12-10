package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/youmean/umean-server/internal/apikey"
	"github.com/youmean/umean-server/internal/auth"
)

// APIKeyAuth validates Authorization: Bearer <api-key> for sync/device/asset routes.
func APIKeyAuth(keys *apikey.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := c.GetHeader("Authorization")
		if !strings.HasPrefix(raw, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing api key"})
			return
		}
		token := strings.TrimSpace(raw[len("Bearer "):])
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing api key"})
			return
		}
		id, ok, err := keys.LookupByPlaintext(token, time.Now())
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "auth lookup failed"})
			return
		}
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid api key"})
			return
		}
		c.Set("apiKeyID", id)
		c.Next()
	}
}

// AdminSession protects console JSON APIs after password login.
func AdminSession(sessions *auth.Session) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !sessions.FromRequest(c.Request, time.Now()) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		c.Next()
	}
}
