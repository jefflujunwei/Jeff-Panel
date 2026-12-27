package panel

import (
	"sun-panel/api/api_v1"
	"sun-panel/api/api_v1/middleware"

	"github.com/gin-gonic/gin"
)

// InitChrome mounts logged-in-only runtime cloud browser routes.
// Strictly excludes PublicModeInterceptor so unauthenticated / public visitors cannot see or invoke cloud browsers.
func InitChrome(router *gin.RouterGroup) {
	chromeApi := api_v1.ApiGroupApp.ApiPanel.ChromeApi

	r := router.Group("/chrome",
		middleware.NoStoreMiddleware,
		middleware.LoginInterceptor,
	)
	{
		r.GET("/instances", chromeApi.Instances)
		r.GET("/instances/:id/status", chromeApi.Status)
		r.POST("/instances/:id/launch", chromeApi.Launch)
		r.POST("/instances/:id/sleep", chromeApi.Sleep)
		r.POST("/instances/:id/keepalive", chromeApi.KeepAlive)
	}
}
