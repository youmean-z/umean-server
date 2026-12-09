package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/youmean/umean-server/internal/web"
)

func NewRouter() *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery(), gin.Logger())

	r.GET("/api/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	auth := NewAuthHandler()
	keys := NewAPIKeyHandler()
	sync := NewSyncHandler()
	devices := NewDeviceHandler()
	assets := NewAssetHandler()
	posts := NewPostHandler()

	admin := r.Group("/api/admin")
	{
		admin.POST("/login", auth.Login)
		admin.POST("/logout", auth.Logout)
		admin.GET("/me", AdminSession(), auth.Me)

		keyGroup := admin.Group("/api-keys", AdminSession())
		{
			keyGroup.GET("", keys.List)
			keyGroup.POST("", keys.Create)
			keyGroup.DELETE("/:id", keys.Revoke)
		}

		admin.POST("/posts/publish", AdminSession(), posts.Publish)
		admin.POST("/posts/:noteId/unpublish", AdminSession(), posts.Unpublish)
	}

	v1 := r.Group("/api/v1", APIKeyAuth())
	{
		v1.POST("/sync/push", sync.Push)
		v1.GET("/sync/pull", sync.Pull)
		v1.POST("/devices/claim", devices.Claim)
		v1.POST("/devices/retire", devices.Retire)
		v1.POST("/assets", assets.Upload)
		v1.GET("/assets/*key", assets.Download)
	}

	blog := r.Group("/api/blog")
	{
		blog.GET("/posts", posts.ListPublic)
		blog.GET("/posts/:noteId", posts.GetPublic)
	}

	r.NoRoute(gin.WrapH(web.Handler()))
	return r
}
