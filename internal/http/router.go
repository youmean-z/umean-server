package httpapi

import (
	"database/sql"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/youmean/umean-server/internal/apikey"
	"github.com/youmean/umean-server/internal/asset"
	"github.com/youmean/umean-server/internal/auth"
	"github.com/youmean/umean-server/internal/config"
	"github.com/youmean/umean-server/internal/device"
	syncpkg "github.com/youmean/umean-server/internal/sync"
	"github.com/youmean/umean-server/internal/web"
)

func NewRouter(db *sql.DB, cfg config.Config) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), gin.Logger(), CORS())

	r.GET("/api/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	sessions := auth.NewSession(cfg.SessionHMAC, cfg.HTTPS)
	account := auth.NewAccount(db)
	keys := apikey.NewStore(db)

	authH := NewAuthHandler(sessions, account)
	keysH := NewAPIKeyHandler(keys)
	blobs := asset.NewStore(db, cfg.AssetsDir)
	syncH := NewSyncHandler(syncpkg.NewService(db), blobs)
	devices := NewDeviceHandler(device.NewStore(db))
	assets := NewAssetHandler(blobs)
	posts := NewPostHandler()

	admin := r.Group("/api/admin")
	{
		admin.POST("/login", authH.Login)
		admin.POST("/logout", authH.Logout)
		admin.GET("/me", AdminSession(sessions), authH.Me)
		admin.PUT("/account", AdminSession(sessions), authH.UpdateAccount)

		keyGroup := admin.Group("/api-keys", AdminSession(sessions))
		{
			keyGroup.GET("", keysH.List)
			keyGroup.POST("", keysH.Create)
			keyGroup.DELETE("/:id", keysH.Revoke)
		}
	}

	syncAPI := r.Group("/api/sync", APIKeyAuth(keys))
	{
		syncAPI.POST("/push", syncH.Push)
		syncAPI.GET("/pull", syncH.Pull)
		syncAPI.POST("/devices/claim", devices.Claim)
		syncAPI.POST("/devices/retire", devices.Retire)
		syncAPI.POST("/assets", assets.Upload)
		syncAPI.GET("/assets/*key", assets.Download)
		syncAPI.POST("/posts/publish", posts.Publish)
		syncAPI.POST("/posts/:noteId/unpublish", posts.Unpublish)
	}

	blog := r.Group("/api/blog")
	{
		blog.GET("/posts", posts.ListPublic)
		blog.GET("/posts/:noteId", posts.GetPublic)
	}

	r.NoRoute(gin.WrapH(web.Handler()))
	return r
}
