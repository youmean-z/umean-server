package httpapi

import (
	"database/sql"
	"net/http"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"github.com/youmean-z/umean-server/internal/apikey"
	"github.com/youmean-z/umean-server/internal/asset"
	"github.com/youmean-z/umean-server/internal/auth"
	blogpkg "github.com/youmean-z/umean-server/internal/blog"
	"github.com/youmean-z/umean-server/internal/config"
	"github.com/youmean-z/umean-server/internal/device"
	postpkg "github.com/youmean-z/umean-server/internal/post"
	syncpkg "github.com/youmean-z/umean-server/internal/sync"
	"github.com/youmean-z/umean-server/internal/web"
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
	devices := NewDeviceHandler(device.NewStore(db))
	assets := NewAssetHandler(blobs)
	publicDir := cfg.PublicDir
	if publicDir == "" {
		base := cfg.DataDir
		if base == "" {
			base = "data"
		}
		publicDir = filepath.Join(base, "public")
	}
	postStore := postpkg.NewStore(db, blobs, publicDir)
	syncH := NewSyncHandler(syncpkg.NewService(db), blobs, postStore)
	posts := NewPostHandler(postStore)
	blogDir := "data/blog"
	if cfg.DataDir != "" {
		blogDir = filepath.Join(cfg.DataDir, "blog")
	}
	blogH := NewBlogHandler(blogpkg.NewStore(db, blogDir))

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

		blogAdmin := admin.Group("/blog", AdminSession(sessions))
		{
			blogAdmin.GET("/site", blogH.GetAdmin)
			blogAdmin.PUT("/site", blogH.PutAdmin)
			blogAdmin.POST("/logo", blogH.UploadLogo)
			blogAdmin.DELETE("/logo", blogH.DeleteLogo)
			blogAdmin.POST("/favicon", blogH.UploadFavicon)
			blogAdmin.DELETE("/favicon", blogH.DeleteFavicon)
			blogAdmin.GET("/categories", blogH.ListCategories)
			blogAdmin.POST("/categories", blogH.CreateCategory)
			blogAdmin.PUT("/categories/order", blogH.ReorderCategories)
			blogAdmin.PATCH("/categories/:id", blogH.RenameCategory)
			blogAdmin.DELETE("/categories/:id", blogH.DeleteCategory)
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
		syncAPI.GET("/blog/categories", blogH.ListCategories)
		syncAPI.GET("/posts", posts.ListBook)
		syncAPI.POST("/posts/publish", posts.Publish)
		syncAPI.POST("/posts/:noteId/unpublish", posts.Unpublish)
	}

	blog := r.Group("/api/blog")
	{
		blog.GET("/site", blogH.GetPublic)
		blog.GET("/logo", blogH.GetLogo)
		blog.GET("/favicon", blogH.GetFavicon)
		blog.GET("/posts", posts.ListPublic)
		blog.GET("/posts/:noteId", posts.GetPublic)
		blog.GET("/tags", posts.ListTags)
	}

	r.GET("/media/*key", posts.Media)

	r.NoRoute(gin.WrapH(web.Handler()))
	return r
}
