package panel

import (
	"sun-panel/api/api_v1"
	"sun-panel/api/api_v1/middleware"

	"github.com/gin-gonic/gin"
)

func InitSelfApp(router *gin.RouterGroup) {
	selfApp := api_v1.ApiGroupApp.ApiPanel.SelfApp

	r := router.Group("", middleware.LoginInterceptor)
	{
		r.POST("/panel/selfApp/edit", selfApp.Edit)
		r.POST("/panel/selfApp/deletes", selfApp.Deletes)
		r.POST("/panel/selfApp/saveSort", selfApp.SaveSort)
	}

	rPublic := router.Group("", middleware.PublicModeInterceptor)
	{
		rPublic.POST("/panel/selfApp/getList", selfApp.GetList)
		rPublic.POST("/panel/selfApp/probe", selfApp.Probe)
	}
}
