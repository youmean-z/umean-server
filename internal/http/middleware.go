package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/youmean-z/umean-server/internal/apikey"
	"github.com/youmean-z/umean-server/internal/auth"
)

const corsAllowHeaders = "Authorization, Content-Type, X-Storage-Key, X-Note-Id, X-Version, X-Base-Version, X-Mime, X-Created-At, X-Updated-At, X-Deleted-At"

// CORS lets the desktop dev page (localhost) call the sync API over HTTP.
// Preflight returns before API key checks. Bearer tokens are not cookies, so any origin is allowed.
func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		h.Set("Access-Control-Allow-Headers", corsAllowHeaders)
		h.Set("Access-Control-Max-Age", "86400")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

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
