package menu

import (
	"auto-bgi/ArtifactsBulkSupply"
	"auto-bgi/Automation"
	"auto-bgi/CDAwareAutoGather"
	ActivitySwitchNotice "auto-bgi/JsScript/ActivitySwitchNotice"
	"auto-bgi/JsScript/AutoMonday"
	"auto-bgi/LogKeyword"
	"auto-bgi/Notice"
	"auto-bgi/OneLong"
	"auto-bgi/ScriptGroup"
	"auto-bgi/ScriptManagement"
	"auto-bgi/SessionActions"
	zzz "auto-bgi/ZenlessZoneZero-OneDragon/integration"
	"auto-bgi/abgiRepos"
	"auto-bgi/auth"
	"auto-bgi/auth/abgiTeam"
	"auto-bgi/autoLog"
	"auto-bgi/bgiStatus"
	"auto-bgi/config"
	"auto-bgi/genshin/moongazer"
	"auto-bgi/models"
	"auto-bgi/warehouse"
	"io/fs"
	"sync"

	"github.com/gin-gonic/gin"
)

// teamRemoteRuntime 将发布和退出门禁放在同一锁内，防止退出后才发布的服务漏关。
var teamRemoteRuntime struct {
	sync.Mutex
	service *abgiTeam.Service
	exiting bool
}

// installTeamRemoteService 在退出并发启动时立即回收新服务，关闭操作不占用发布锁。
func installTeamRemoteService(service *abgiTeam.Service) {
	teamRemoteRuntime.Lock()
	previous := teamRemoteRuntime.service
	if teamRemoteRuntime.exiting {
		teamRemoteRuntime.Unlock()
		if err := service.Close(); err != nil {
			autoLog.Sugar.Warnf("[teamAgent] 退出期间关闭新服务失败: %v", err)
		}
		return
	}
	teamRemoteRuntime.service = service
	teamRemoteRuntime.Unlock()
	if err := previous.Close(); err != nil {
		autoLog.Sugar.Warnf("[teamAgent] 关闭旧服务失败: %v", err)
	}
}

// closeTeamRemoteService 先禁止发布，再等待原生资源清理，未配置和重复关闭均安全。
func closeTeamRemoteService() {
	teamRemoteRuntime.Lock()
	teamRemoteRuntime.exiting = true
	service := teamRemoteRuntime.service
	teamRemoteRuntime.service = nil
	teamRemoteRuntime.Unlock()
	if err := service.Close(); err != nil {
		autoLog.Sugar.Warnf("[teamAgent] 退出清理未完全完成: %v", err)
	}
}

// registerGinRoutes 组装各业务域路由，保持原有注册顺序和依赖关系。
func registerGinRoutes(ginServer *gin.Engine, distFS fs.FS, oneLongService *OneLong.OneLong) {
	dogFood := ArtifactsBulkSupply.DogFood{}
	scriptGroupConfig := ScriptGroup.ScriptGroupConfig{}
	cdService := CDAwareAutoGather.UidInfo{}
	pickBlackLists := bgiStatus.PickBlackLists{}
	needAuth := ginServer.Group("/api", auth.AuthMiddleware())

	registerAuthAndModuleRoutes(ginServer, needAuth)
	registerRuntimeRoutes(ginServer, needAuth)
	registerStatisticsRoutes(needAuth)
	registerConfigRoutes(needAuth)
	// 脚本与地图追踪源文件通过已登录的编排页面管理。
	registerFlowResourceRoutes(needAuth)
	registerTaskRoutes(needAuth, oneLongService, &scriptGroupConfig)
	registerIntegrationRoutes(ginServer, needAuth, &dogFood, &cdService, &pickBlackLists)
	// 自动化管理同时注册资源目录和规则执行接口，所有接口沿用当前登录鉴权。
	Automation.RegisterRoutes(needAuth)
	automationManager.RegisterRoutes(needAuth)
	registerPublicRoutes(ginServer, needAuth, distFS)
}

// registerAuthAndModuleRoutes 注册认证、仓库、集群和其他独立模块路由。
func registerAuthAndModuleRoutes(ginServer *gin.Engine, needAuth *gin.RouterGroup) {
	authAPI := ginServer.Group("/api/auth")
	authAPI.POST("/login", auth.LoginService)
	authAPI.GET("/getSystemConfig", auth.GetSystemConfig)

	zzz.RegisterRoutes(needAuth)
	// 复用 ABGI 已初始化的数据库连接，望月模块把项目目录保存在本机共享配置中。
	configDB, err := models.DB.DB()
	if err != nil {
		autoLog.Sugar.Errorf("望月配置数据库不可用：%v", err)
	}
	moongazer.RegisterRoutesWithConfig(needAuth, configDB)
	registerTeamRecommendationRoutes(needAuth, configDB)
	moongazer.RegisterPathingRepoRoutes(needAuth, func() string { return config.Cfg.BetterGIAddress }, moongazer.PathingRepoFallback{
		ListFiles:   warehouse.ListAllHTTPPathingFiles,
		InstallFile: warehouse.InstallHTTPPathingFile,
	})
	abgiRepos.RegisterRoutes(needAuth)
	teamService := abgiTeam.NewService(abgiTeam.Options{})
	installTeamRemoteService(teamService)
	abgiTeam.RegisterRoutes(needAuth, teamService)
	if teamService != nil {
		LogKeyword.RunRemoteManagedScriptFunc = teamService.RunManagedScript
		LogKeyword.RunRemoteOneLongFunc = teamService.RunOneLong
		LogKeyword.RunRemoteScriptGroupsFunc = teamService.RunScriptGroups
	}
	if sessionActionsService != nil {
		SessionActions.RegisterRoutes(ginServer, sessionActionsService)
	}
	registerWebDAVRoutes(needAuth)
	registerBackupRoutes(needAuth)
	genshinRuntime.RegisterRoutes(needAuth)
	Notice.RegisterNoticeTemplateRoutes(needAuth)
	AutoMonday.RegisterRoutes(needAuth)
	ActivitySwitchNotice.RegisterRoutes(needAuth)
	ScriptManagement.RegisterRoutes(needAuth)
}
