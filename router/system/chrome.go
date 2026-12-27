package system

import (
	"sun-panel/api/api_v1"
	"sun-panel/api/api_v1/middleware"

	"github.com/gin-gonic/gin"
)

func InitChrome(router *gin.RouterGroup) {
	chromeApi := api_v1.ApiGroupApp.ApiSystem.ChromeApi

	r := router.Group("/system/chrome",
		middleware.NoStoreMiddleware,
		middleware.LoginInterceptor,
		middleware.AdminInterceptor,
	)
	{
		r.GET("/instances", chromeApi.List)
		r.POST("/instances", chromeApi.Create)
		r.PUT("/instances/:id", chromeApi.Update)
		r.DELETE("/instances/:id", chromeApi.Delete)
		r.POST("/instances/sort", chromeApi.Sort)
		r.POST("/test-draft", chromeApi.TestDraft)
		r.POST("/instances/:id/test", chromeApi.Test)
		r.POST("/instances/:id/reveal", chromeApi.Reveal)
	}
}
