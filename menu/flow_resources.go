package menu

import (
	"auto-bgi/ScriptGroup"
	"auto-bgi/config"
	"auto-bgi/genshin/flowresource"

	"github.com/gin-gonic/gin"
)

// registerFlowResourceRoutes 为原生一条龙编排页提供本地资源和脚本参数接口。
func registerFlowResourceRoutes(needAuth *gin.RouterGroup) {
	flowresource.Register(needAuth, func() string { return config.Cfg.BetterGIAddress }, ScriptGroup.InvalidatePathingSummary)
}
