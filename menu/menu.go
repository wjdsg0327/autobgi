package menu

import (
	"auto-bgi/Automation"
	"auto-bgi/LogKeyword"
	"auto-bgi/MCP"
	"auto-bgi/MysSignIn"
	"auto-bgi/Notice"
	"auto-bgi/Ocr"
	"auto-bgi/OneLong"
	"auto-bgi/OneRemote"
	"auto-bgi/ScriptManagement"
	"auto-bgi/SessionActions"
	"auto-bgi/TaskCron"
	zzz "auto-bgi/ZenlessZoneZero-OneDragon/integration"
	"auto-bgi/abgiFunction"
	"auto-bgi/abgiSSE"
	"auto-bgi/auth"
	"auto-bgi/autoLog"
	"auto-bgi/bgiStatus"
	"auto-bgi/config"
	"auto-bgi/control"
	"auto-bgi/genshin/moongazer"
	"auto-bgi/macro"
	"auto-bgi/models"
	"auto-bgi/task"
	"auto-bgi/tools"
	"auto-bgi/warehouse"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/getlantern/systray"
	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
	"github.com/go-toast/toast"
	"github.com/gorilla/websocket"
	"golang.org/x/sys/windows"
)

var commandArgs, explicitABGIWebPort, launchArgsErr = readABGILaunchArgs(os.Args)
var userIP = "http://localhost" + config.Cfg.Post

//go:embed favicon.ico
var favicon embed.FS

var iconData []byte

var sessionActionsService *SessionActions.Service

// 自动化管理器同时服务于值班表和页面，只有取得单实例运行资格后才创建。
var automationManager *Automation.Manager

// startupError 保存启动阶段的致命错误，阻止程序继续启动依赖模块。
var startupError error
var stopRDPWindowTray func()

func OnReady() {
	// 数据库初始化失败时禁止继续启动依赖数据库的后台服务。
	if startupError != nil {
		autoLog.Sugar.Errorf("ABGI 启动中止: %v", startupError)
		notification := toast.Notification{
			AppID:   "AutoBGI",
			Title:   "启动失败",
			Message: startupError.Error(),
		}
		_ = notification.Push()
		systray.Quit()
		return
	}

	// 先绑定流程执行器，再恢复值班表，确保开机即到期的流程和页面共用同一实例。
	automationManager = Automation.NewManager(models.DB)
	TaskCron.SetAutomationRuleRunner(automationManager.PrepareScheduledRule)
	// 仅由通过原有安装目录检查的实例恢复值班表，避免退出中的重复实例改写任务编号。
	if err := TaskCron.TmStart(); err != nil {
		autoLog.Sugar.Errorf("定时任务初始化失败，ABGI 启动中止: %v", err)
		notification := toast.Notification{AppID: "AutoBGI", Title: "启动失败", Message: err.Error()}
		_ = notification.Push()
		systray.Quit()
		return
	}

	var sessionActionsErr error
	sessionActionsService, sessionActionsErr = SessionActions.NewDefaultService(models.DB, bgiStatus.PendingOneDragonGroupsAt)
	if sessionActionsErr != nil {
		autoLog.Sugar.Errorf("初始化会话程序调度器失败: %v", sessionActionsErr)
	} else if sessionActionsErr = sessionActionsService.Initialize(context.Background()); sessionActionsErr != nil {
		autoLog.Sugar.Errorf("初始化会话程序服务失败: %v", sessionActionsErr)
		sessionActionsService.Close()
		sessionActionsService = nil
	} else {
		// Publish the initialized service for TaskCron/LogKeyword triggers.  It
		// remains unavailable until migrations and scheduler recovery succeed.
		SessionActions.SetRuntimeService(sessionActionsService)
		OneRemote.SetSessionActionEnqueuer(SessionActions.EnqueueBoundAction)
		OneRemote.SetNativeActionCatalogProvider(func(ids []string) []OneRemote.NativeActionDescriptor {
			if sessionActionsService == nil || sessionActionsService.Store == nil {
				return nil
			}
			templates, err := sessionActionsService.Store.ListTemplates(true)
			if err != nil {
				autoLog.Sugar.Warnf("读取 RDP 小窗预定程序目录失败: %v", err)
				return nil
			}
			byID := make(map[string]SessionActions.TemplateView, len(templates))
			for _, template := range templates {
				byID[template.ID] = template
			}
			result := make([]OneRemote.NativeActionDescriptor, 0, len(ids))
			for _, id := range ids {
				template, ok := byID[id]
				if !ok {
					continue
				}
				result = append(result, OneRemote.NativeActionDescriptor{
					ID: template.ID, Name: template.Name, Description: template.Description,
				})
			}
			return result
		})
	}

	// 设置托盘图标
	var err error
	iconData, err = favicon.ReadFile("favicon.ico") // 这里使用 embed.FS 的 ReadFile 方法
	if err != nil {
		log.Fatal(err)
	}
	systray.SetIcon(iconData)

	// 使用 abgiUser.yaml 中的自定义标题标识当前运行状态。
	trayName := strings.TrimSpace(auth.User.SysConfig.SystemName)
	if trayName == "" {
		trayName = "ABGI"
	}
	runningTitle := trayName + "-运行中"
	systray.SetTitle(runningTitle)
	systray.SetTooltip(runningTitle)
	var tooltipSummary string

	// 在托盘菜单顶部展示自定义名称，并禁用该项避免误触发操作。
	trayNameItem := systray.AddMenuItem(trayName, "当前程序名称")
	trayNameItem.Disable()
	systray.AddSeparator()

	// 菜单操作
	mHello := systray.AddMenuItem("打开网页", "打开网页")
	stopRDPWindowTray = OneRemote.StartWindowTray(func(err error) {
		autoLog.Sugar.Warnf("打开 RDP 小窗失败: %v", err)
		notification := toast.Notification{AppID: "AutoBGI", Title: "RDP 小窗", Message: err.Error()}
		_ = notification.Push()
	}, func(summary string) {
		// 只有摘要真正变化时才刷新系统托盘悬停提示。
		if summary == tooltipSummary {
			return
		}
		tooltipSummary = summary
		tooltip := runningTitle
		if summary != "" {
			tooltip += " | " + summary
		}
		systray.SetTooltip(tooltip)
	})
	webview := systray.AddMenuItem("领航", "领航")
	// 维护操作紧挨退出入口，点击后直接在后台执行。
	mUpdateABGI := systray.AddMenuItem("更新 ABGI", "检查 ABGI 更新，安装后自动重启")
	// 托盘更新与网页共用服务端保存的仓库选择。
	mUpdateBGI := systray.AddMenuItem("更新 BGI", "按所选仓库更新 BetterGI，安装后自动重启 ABGI")
	mRestartABGI := systray.AddMenuItem("重启 ABGI", "重新启动当前 ABGI")
	mQuit := systray.AddMenuItem("退出", "退出程序")

	go func() {
		for {
			select {
			case <-mHello.ClickedCh:
				autoLog.Sugar.Infof("正在打开浏览器")
				if err := tools.OpenBrowser(userIP); err != nil {
					autoLog.Sugar.Errorf("打开浏览器失败: %v", err)
				}
			case <-webview.ClickedCh:
				go control.PilotStart()
			case <-mUpdateABGI.ClickedCh:
				// 下载和重启助手握手可能耗时，三个维护入口均在后台执行。
				go updateABGIFromTray()
			case <-mUpdateBGI.ClickedCh:
				go updateBGIFromTray()
			case <-mRestartABGI.ClickedCh:
				go restartABGIFromTray()
			case <-mQuit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()

	go StarGin()
	go OneRemote.StartAutoProfiles()
}

func OnExit() {
	// 先终止直连远控并补发键鼠抬起，避免宿主退出后仍有采集或控制协程。
	closeTeamRemoteService()
	// 先取消日志触发的 AI 巡检，避免退出过程中启动补救或后续节点。
	LogKeyword.StopMonitorRules()
	// 先停止自建 cron，避免旧进程在重启清理阶段继续发送图片或更新账户。
	task.StopScheduledTasks()
	if stopRDPWindowTray != nil {
		stopRDPWindowTray()
	}
	// 先停止定时触发并等待任务函数返回，再关闭它们可能使用的业务服务。
	if TaskCron.Tm != nil {
		TaskCron.Tm.Stop()
	}
	// Unpublish first so integrations racing any shutdown hook fail cleanly
	// instead of enqueueing work on a service whose scheduler is closing.
	SessionActions.SetRuntimeService(nil)
	OneRemote.SetSessionActionEnqueuer(nil)
	OneRemote.SetNativeActionCatalogProvider(nil)
	zzz.Close() // 保存绝区零运行监控状态并释放模块资源。
	// 清理逻辑
	// 关闭官方 QQ 机器人 Gateway，避免退出后残留连接和后台重连协程。
	Notice.CloseQQBot()
	Notice.CloseYunzaiBridge()
	control.PilotStopAndWait()
	// 先取消 RDP 会话，再由预定程序服务收尾仍在运行的绑定任务。
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err := OneRemote.ShutdownWithContext(shutdownCtx); err != nil {
		autoLog.Sugar.Warnf("[OneRemote] 退出清理未完全完成: %v", err)
	}
	shutdownCancel()
	if sessionActionsService != nil {
		sessionActionsService.Close()
	}
	Ocr.ClosePaddleOcrEngine()
	log.Println("程序退出")
}

//go:embed web/dist
var embeddedFiles embed.FS

func init() {
	// 初始化日志
	autoLog.Init()
	// 即使数据库初始化失败，也要把启动错误完整写入日志。
	defer autoLog.Sync()
	if launchArgsErr != nil {
		startupError = launchArgsErr
		return
	}
	if explicitABGIWebPort > 0 {
		// Apply the child process's override before starting routes, tray or automation.
		config.Cfg.Post = fmt.Sprintf(":%d", explicitABGIWebPort)
		userIP = "http://localhost" + config.Cfg.Post
	}
	// 在数据库打开和后台任务注册前完成实例锁定，避免重复进程先启动自己的 cron。
	if err := acquireProcessInstanceGuard(); err != nil {
		startupError = fmt.Errorf("ABGI 重复启动被拦截: %w", err)
		autoLog.Sugar.Error(startupError)
		return
	}

	// 数据库是任务调度、签到和多个配置接口的共同依赖，失败后不能继续启动其他模块。
	if err := models.InitDB(); err != nil {
		startupError = fmt.Errorf("数据库初始化失败，ABGI 未启动: %w", err)
		autoLog.Sugar.Error(startupError)
		return
	}
	// 数据库就绪后加载用户自定义的错误关键字（若未设置则保持默认列表）。
	bgiStatus.InitErrorKeywordsFromDB()
	if err := MysSignIn.Initialize(); err != nil {
		autoLog.Sugar.Errorf("初始化米游社签到管理失败: %v", err)
	}
	initializeGenshinRuntime()  // 配置已加载，在后台服务和定时任务启动前注册更新服务及恢复保护。
	zzz.Initialize()            // 在命令机器人与定时任务启动前注册绝区零启动入口。
	abgiFunction.InitFunction() // 模块就绪后再启动命令机器人和定时任务。

	// 定时更新使用与网页和托盘相同的更新及重启准备流程。
	TaskCron.Task["更新aBgi"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：更新aBgi-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		_, exit, err := prepareABGIUpdate()
		switch err {
		case nil:
			// 定时入口无需等待网页响应，助手就绪即可触发退出。
			exit()
		case tools.ErrProgramMaintenanceBusy:
			autoLog.Sugar.Warn("已有更新或重启任务，跳过本次定时更新")
		case errABGIUpToDate:
			// 版本检查已在更新服务中记录，无需再次安排重启。
		default:
			autoLog.Sugar.Errorf("更新aBgi失败: %v", err)
		}
	}

}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // 如果跨域就写逻辑
	},
}

var imageList []string
var imageListOnce sync.Once

type aiChatRequest struct {
	Message string `json:"message"`
	Mode    string `json:"mode"`
}

func writeStreamText(w io.Writer, text string) error {
	chunks := splitTextChunks(text, 96)
	if len(chunks) == 0 {
		chunks = []string{text}
	}

	flusher, _ := w.(http.Flusher)
	for _, chunk := range chunks {
		if _, err := io.WriteString(w, chunk); err != nil {
			return err
		}
		if flusher != nil {
			flusher.Flush()
		}
		time.Sleep(18 * time.Millisecond)
	}

	return nil
}

func splitTextChunks(text string, maxRunes int) []string {
	if maxRunes <= 0 {
		maxRunes = 96
	}

	runes := []rune(text)
	if len(runes) == 0 {
		return nil
	}

	chunks := make([]string, 0, (len(runes)/maxRunes)+1)
	for start := 0; start < len(runes); start += maxRunes {
		end := start + maxRunes
		if end > len(runes) {
			end = len(runes)
		}
		chunks = append(chunks, string(runes[start:end]))
	}

	return chunks
}

func clearSensitiveConfig(cfg *config.Config) {
	cfg.AbgiAiConfig.ApiKey = ""
	// The repository endpoint is a server-side bridge setting.  Returning it
	// from /api/config would disclose the standalone repository address to the
	// browser, so keep it blank in the client-facing copy.
	cfg.ABGIRepositoryURL = ""
	cfg.Tunnel.Password = ""
	cfg.Tunnel.TunnelSecretKey = ""
	cfg.WebDAV.Password = ""
	cfg.WebDAV.URL = redactURLUserInfo(cfg.WebDAV.URL)
	cfg.Backup.Nutstore.Password = ""
	cfg.Backup.Nutstore.URL = redactURLUserInfo(cfg.Backup.Nutstore.URL)
	cfg.ScreenRecord.EndScreen = ""
	cfg.Notice.Wechat = ""
	cfg.Notice.TGNotice.TGToken = ""
	cfg.Notice.FeiShu.FeiShuWebhookURL = ""
	cfg.Notice.FeiShu.AppSecret = ""
	cfg.Notice.OneBot.Token = ""
	cfg.Notice.OneBot.QQNum = ""
	cfg.Notice.OneBot.Secret = ""
	cfg.Notice.QQBot.AppSecret = ""
	cfg.Notice.QQBot.ClientSecret = ""
	cfg.Notice.DingTalk.WebhookURL = ""
	cfg.Notice.DingTalk.Secret = ""
}

func preserveSensitiveConfig(newConfig *config.Config, currentConfig config.Config, rawConfig map[string]json.RawMessage) error {
	// Older clients do not know about ABGIRepositoryURL.  Preserve the value
	// when the field is omitted or blank, while still allowing an operator to
	// change it by editing main.json or submitting an explicit value.
	if strings.TrimSpace(newConfig.ABGIRepositoryURL) == "" {
		newConfig.ABGIRepositoryURL = currentConfig.ABGIRepositoryURL
	}
	if strings.TrimSpace(newConfig.AbgiAiConfig.ApiKey) == "" {
		newConfig.AbgiAiConfig.ApiKey = currentConfig.AbgiAiConfig.ApiKey
	}
	tunnelSecretKey := strings.TrimSpace(newConfig.Tunnel.TunnelSecretKey)
	if tunnelSecretKey != "" {
		decryptedTunnel, err := parseTunnelSecretKey(tunnelSecretKey)
		if err != nil {
			return fmt.Errorf("解析穿透密钥失败: %w", err)
		}
		newConfig.Tunnel = decryptedTunnel
		newConfig.Tunnel.TunnelSecretKey = tunnelSecretKey
	} else if tunnelConfigUnchanged(newConfig.Tunnel, currentConfig.Tunnel) {
		newConfig.Tunnel.TunnelSecretKey = currentConfig.Tunnel.TunnelSecretKey
	}
	if strings.TrimSpace(newConfig.Tunnel.Password) == "" && strings.TrimSpace(newConfig.Tunnel.TunnelSecretKey) == "" {
		newConfig.Tunnel.Password = currentConfig.Tunnel.Password
	}
	// 兼容未提交 WebDAV 字段的旧版前端；新版留空密码时仅更新非敏感字段。
	hasWebDAVConfig := false
	for field, rawValue := range rawConfig {
		if strings.EqualFold(field, "WebDAV") && strings.TrimSpace(string(rawValue)) != "null" {
			hasWebDAVConfig = true
			break
		}
	}
	if !hasWebDAVConfig {
		newConfig.WebDAV = currentConfig.WebDAV
	} else if strings.TrimSpace(newConfig.WebDAV.Password) == "" {
		newConfig.WebDAV.Password = currentConfig.WebDAV.Password
	}
	// 旧版配置页面没有 Backup 字段，提交其他配置时必须保留备份管理设置。
	hasBackupConfig := false
	for field, rawValue := range rawConfig {
		if strings.EqualFold(field, "Backup") && strings.TrimSpace(string(rawValue)) != "null" {
			hasBackupConfig = true
			break
		}
	}
	if !hasBackupConfig {
		newConfig.Backup = currentConfig.Backup
	} else {
		if strings.TrimSpace(newConfig.Backup.LocalPath) == "" {
			newConfig.Backup.LocalPath = currentConfig.Backup.LocalPath
		}
		if newConfig.Backup.MaxBGICount <= 0 {
			newConfig.Backup.MaxBGICount = currentConfig.Backup.MaxBGICount
		}
		if newConfig.Backup.MaxABGICount <= 0 {
			newConfig.Backup.MaxABGICount = currentConfig.Backup.MaxABGICount
		}
		// 旧版配置页面没有备份目标字段时，保留备份管理页面已经保存的目标。
		if newConfig.Backup.Destinations == nil {
			newConfig.Backup.Destinations = currentConfig.Backup.Destinations
		}
		// 旧版配置页面没有备份通知字段时，保留备份管理页面已经保存的通知方式。
		if strings.TrimSpace(newConfig.Backup.NotificationType) == "" {
			newConfig.Backup.NotificationType = currentConfig.Backup.NotificationType
		}
		if strings.TrimSpace(newConfig.Backup.Nutstore.Password) == "" {
			newConfig.Backup.Nutstore.Password = currentConfig.Backup.Nutstore.Password
		}
	}
	if strings.TrimSpace(newConfig.ScreenRecord.EndScreen) == "" {
		newConfig.ScreenRecord.EndScreen = currentConfig.ScreenRecord.EndScreen
	}
	if strings.TrimSpace(newConfig.Notice.Wechat) == "" {
		newConfig.Notice.Wechat = currentConfig.Notice.Wechat
	}
	if strings.TrimSpace(newConfig.Notice.TGNotice.TGToken) == "" {
		newConfig.Notice.TGNotice.TGToken = currentConfig.Notice.TGNotice.TGToken
	}
	if strings.TrimSpace(newConfig.Notice.FeiShu.FeiShuWebhookURL) == "" {
		newConfig.Notice.FeiShu.FeiShuWebhookURL = currentConfig.Notice.FeiShu.FeiShuWebhookURL
	}
	if strings.TrimSpace(newConfig.Notice.FeiShu.AppSecret) == "" {
		newConfig.Notice.FeiShu.AppSecret = currentConfig.Notice.FeiShu.AppSecret
	}
	if strings.TrimSpace(newConfig.Notice.OneBot.Token) == "" {
		newConfig.Notice.OneBot.Token = currentConfig.Notice.OneBot.Token
	}
	if strings.TrimSpace(newConfig.Notice.OneBot.QQNum) == "" {
		newConfig.Notice.OneBot.QQNum = currentConfig.Notice.OneBot.QQNum
	}
	if strings.TrimSpace(newConfig.Notice.OneBot.Secret) == "" {
		newConfig.Notice.OneBot.Secret = currentConfig.Notice.OneBot.Secret
	}
	// 云崽连接地址、Authorization 和 self_id 由桥接实现固定管理，
	// 不接受配置页面或旧配置覆盖。
	newConfig.Yunzai.URL = ""
	newConfig.Yunzai.Authorization = ""
	newConfig.Yunzai.SelfID = ""
	if _, ok := rawConfig["CommandBot"]; !ok {
		newConfig.CommandBot.QQBot = currentConfig.CommandBot.QQBot
	}
	if !newConfig.CommandBot.QQBot {
		newConfig.Yunzai.Enabled = false
	}
	// 兼容旧版前端：提交内容没有 QQBot 节点时，沿用已有的整组配置。
	noticeHasQQBot := false
	noticeHasQQBotCustomMenus := false
	if rawNotice, ok := rawConfig["Notice"]; ok {
		var noticeFields map[string]json.RawMessage
		if err := json.Unmarshal(rawNotice, &noticeFields); err == nil {
			rawQQBot, hasQQBot := noticeFields["QQBot"]
			noticeHasQQBot = hasQQBot
			if hasQQBot {
				// 旧版配置页面不知道 CustomMenus，缺失该字段时必须保留已有自定义菜单。
				var qqBotFields map[string]json.RawMessage
				if err := json.Unmarshal(rawQQBot, &qqBotFields); err == nil {
					_, noticeHasQQBotCustomMenus = qqBotFields["CustomMenus"]
				}
			}
		}
	}
	if !noticeHasQQBot {
		newConfig.Notice.QQBot = currentConfig.Notice.QQBot
	} else if strings.TrimSpace(newConfig.Notice.QQBot.AppSecret) == "" && strings.TrimSpace(newConfig.Notice.QQBot.ClientSecret) == "" {
		// 官方 QQ 机器人密钥不会在查询接口回显，提交留空时沿用已保存的密钥。
		newConfig.Notice.QQBot.AppSecret = currentConfig.Notice.QQBot.AppSecret
		newConfig.Notice.QQBot.ClientSecret = currentConfig.Notice.QQBot.ClientSecret
	} else if strings.TrimSpace(newConfig.Notice.QQBot.AppSecret) != "" {
		// AppSecret 是页面上的主字段，填写新值时清除旧别名，避免 transport 优先使用旧密钥。
		newConfig.Notice.QQBot.ClientSecret = ""
	}
	if noticeHasQQBot && !noticeHasQQBotCustomMenus {
		// 旧版前端提交整组 QQBot 配置时不带 CustomMenus，避免覆盖当前自定义菜单。
		newConfig.Notice.QQBot.CustomMenus = currentConfig.Notice.QQBot.CustomMenus
	}
	if strings.TrimSpace(newConfig.Notice.DingTalk.WebhookURL) == "" {
		newConfig.Notice.DingTalk.WebhookURL = currentConfig.Notice.DingTalk.WebhookURL
	}
	if strings.TrimSpace(newConfig.Notice.DingTalk.Secret) == "" {
		newConfig.Notice.DingTalk.Secret = currentConfig.Notice.DingTalk.Secret
	}
	// 旧客户端省略实例地址时保留新配置；旧版固定状态图链接不会转为桌面截图入口。
	var noticeImageFields struct {
		DingTalk struct{ ScreenshotBaseURL *string }
	}
	if rawNotice, ok := rawConfig["Notice"]; ok {
		if err := json.Unmarshal(rawNotice, &noticeImageFields); err != nil {
			return fmt.Errorf("读取钉钉图片配置失败")
		}
	}
	if noticeImageFields.DingTalk.ScreenshotBaseURL == nil {
		newConfig.Notice.DingTalk.ScreenshotBaseURL = currentConfig.Notice.DingTalk.ScreenshotBaseURL
	} else {
		baseURL, err := newConfig.Notice.DingTalk.DesktopScreenshotBaseURL()
		if err != nil {
			return err
		}
		newConfig.Notice.DingTalk.ScreenshotBaseURL = baseURL
	}
	// 兼容旧版前端：提交内容没有统一通知模板节点时，保留已经保存的模板。
	noticeHasTemplate := false
	if rawNotice, ok := rawConfig["Notice"]; ok {
		var noticeFields map[string]json.RawMessage
		if err := json.Unmarshal(rawNotice, &noticeFields); err == nil {
			_, noticeHasTemplate = noticeFields["Template"]
		}
	}
	if !noticeHasTemplate {
		newConfig.Notice.Template = currentConfig.Notice.Template
	} else if err := Notice.ValidateNoticeTemplate(newConfig.Notice.Template); err != nil {
		return fmt.Errorf("通知模板配置无效: %w", err)
	}
	_, hasMaaConfig := rawConfig["Maa"]
	if !hasMaaConfig {
		newConfig.Maa = currentConfig.Maa
	} else {
		if strings.TrimSpace(newConfig.Maa.LibDir) == "" {
			newConfig.Maa.LibDir = currentConfig.Maa.LibDir
		}
		if strings.TrimSpace(newConfig.Maa.ResourceDir) == "" {
			newConfig.Maa.ResourceDir = currentConfig.Maa.ResourceDir
		}
		if strings.TrimSpace(newConfig.Maa.UserDir) == "" {
			newConfig.Maa.UserDir = currentConfig.Maa.UserDir
		}
		if strings.TrimSpace(newConfig.Maa.Controller) == "" {
			newConfig.Maa.Controller = currentConfig.Maa.Controller
		}
		if strings.TrimSpace(newConfig.Maa.WindowName) == "" {
			newConfig.Maa.WindowName = currentConfig.Maa.WindowName
		}
		if strings.TrimSpace(newConfig.Maa.WindowClassName) == "" {
			newConfig.Maa.WindowClassName = currentConfig.Maa.WindowClassName
		}
		if strings.TrimSpace(newConfig.Maa.ProcessName) == "" {
			newConfig.Maa.ProcessName = currentConfig.Maa.ProcessName
		}
		if strings.TrimSpace(newConfig.Maa.AdbPath) == "" {
			newConfig.Maa.AdbPath = currentConfig.Maa.AdbPath
		}
		if strings.TrimSpace(newConfig.Maa.AdbAddress) == "" {
			newConfig.Maa.AdbAddress = currentConfig.Maa.AdbAddress
		}
		if strings.TrimSpace(newConfig.Maa.AgentPath) == "" {
			newConfig.Maa.AgentPath = currentConfig.Maa.AgentPath
		}
	}
	return nil
}

func parseTunnelSecretKey(secretKey string) (config.TunnelConfig, error) {
	var tunnel config.TunnelConfig
	decrypted, err := tools.Decrypt(secretKey)
	if err != nil {
		return tunnel, err
	}
	if err := json.Unmarshal([]byte(decrypted), &tunnel); err != nil {
		return tunnel, err
	}
	return tunnel, nil
}

func tunnelConfigUnchanged(newTunnel config.TunnelConfig, currentTunnel config.TunnelConfig) bool {
	return strings.TrimSpace(newTunnel.ServerAddr) == strings.TrimSpace(currentTunnel.ServerAddr) &&
		strings.TrimSpace(newTunnel.Username) == strings.TrimSpace(currentTunnel.Username) &&
		strings.TrimSpace(newTunnel.Password) == "" &&
		strings.TrimSpace(newTunnel.RemotePort) == strings.TrimSpace(currentTunnel.RemotePort)
}

func maaFeatureMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !config.Cfg.Maa.Enable {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"status":  "disabled",
				"message": "Maa 功能未启用，请先在 ABGI 设置中开启",
			})
			return
		}
		c.Next()
	}
}

func loadImages() {
	imageDir := "./img"

	entries, err := os.ReadDir(imageDir)
	if err != nil {
		autoLog.Sugar.Errorf("读取目录失败: %v", err)
		return
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		ext := filepath.Ext(entry.Name())
		switch ext {
		case ".jpg", ".jpeg", ".png", ".gif", ".webp":
			imageList = append(imageList, "/img/"+entry.Name())
		}
	}

	autoLog.Sugar.Infof("加载图片: %d", len(imageList))
}

func isSandbox() bool {
	if runtime.NumCPU() <= 1 {
		return true
	}

	return false
}

func isDebugged() bool {
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")

	// IsDebuggerPresent
	isDebuggerPresent := kernel32.NewProc("IsDebuggerPresent")
	ret, _, _ := isDebuggerPresent.Call()
	if ret != 0 {
		return true
	}

	// CheckRemoteDebuggerPresent
	checkRemoteDebuggerPresent := kernel32.NewProc("CheckRemoteDebuggerPresent")

	hProcess := windows.CurrentProcess()
	var debug uint32

	r1, _, _ := checkRemoteDebuggerPresent.Call(
		uintptr(hProcess),
		uintptr(unsafe.Pointer(&debug)),
	)

	if r1 != 0 && debug != 0 {
		return true
	}

	return false
}

func StarGin() {

	//if isDebugged() {
	//	os.Exit(0)
	//}

	gin.SetMode(gin.ReleaseMode)

	//创建一个服务
	ginServer := gin.New()

	// 创建嵌入的文件系统
	distFS, err := fs.Sub(embeddedFiles, "web/dist")
	if err != nil {
		autoLog.Sugar.Fatalf("无法创建嵌入文件系统: %v", err)
	}

	// 配置CORS中间件 - 支持前后端分离
	ginServer.Use(func(c *gin.Context) {
		origin := c.Request.Header.Get("Origin")
		if origin == "" {
			origin = "*"
		}
		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")
		c.Header("Access-Control-Allow-Credentials", "true")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	})

	ginServer.SetTrustedProxies(nil)
	// 屏幕共享已经是 JPEG multipart 数据，排除 gzip 才能保持逐块刷新并避免重复压缩占用 CPU。
	ginServer.Use(gzip.Gzip(gzip.DefaultCompression, gzip.WithExcludedPaths([]string{"/api/abgiScreen/stream", "/api/abgiTeam/connections/", "/api/abgiTeam/webrtc/ws", "/api/maa/events"})))
	macro.SetSourceAppVersion(strings.TrimSpace(CurrentVersion))

	// 启动 MCP 服务
	if config.Cfg.Control.IsMcp {
		MCP.StartMCPServer(ginServer)
	}

	var OneLongService OneLong.OneLong
	registerGinRoutes(ginServer, distFS, &OneLongService)

	//命令行
	if len(commandArgs) > 1 {
		if commandArgs[1] == "OneLong" { // 3. 关闭软件（同步，后续任务依赖此步骤）
			if len(commandArgs) < 3 {
				autoLog.Sugar.Errorf("命令行参数错误: OneLong 缺少一条龙名称")
				return
			}
			OneLongService.StartOneLong(commandArgs[2])
			//control.CloseSoftware()
			//autoLog.Sugar.Info("软件已关闭")
			//OneLongService.OneLongTask(commandArgs[2])
			autoLog.Sugar.Infof("一条龙启动:%s", commandArgs[2])
		} else if commandArgs[1] == "ContinueOneLong" {
			if len(commandArgs) < 3 || strings.TrimSpace(commandArgs[2]) == "" {
				autoLog.Sugar.Errorf("命令行参数错误: ContinueOneLong 缺少一条龙名称")
			} else {
				// 命令行和关闭恢复共用未完成配置组规则，避免启动已确认结束的任务。
				pendingGroups, startErr := bgiStatus.ContinueOneDragonGroups(commandArgs[2])
				if startErr != nil {
					autoLog.Sugar.Errorf("一条龙[%s]继续跑失败: %v", commandArgs[2], startErr)
				} else {
					autoLog.Sugar.Infof("一条龙[%s]继续跑已启动配置组: %v", commandArgs[2], pendingGroups)
				}
			}
		} else if commandArgs[1] == "StartGroups" {
			// 对命令行配置组去空、去重，同时保持用户配置的启动顺序。
			groupNames := make([]string, 0, len(commandArgs)-2)
			seenGroupNames := make(map[string]struct{}, len(commandArgs)-2)
			for _, rawName := range commandArgs[2:] {
				name := strings.TrimSpace(rawName)
				key := strings.ToLower(name)
				if name == "" {
					continue
				}
				if _, exists := seenGroupNames[key]; exists {
					continue
				}
				seenGroupNames[key] = struct{}{}
				groupNames = append(groupNames, name)
			}

			if len(groupNames) == 0 {
				autoLog.Sugar.Errorf("命令行参数错误: StartGroups 缺少配置组名称")
			} else if startErr := task.StartGroups(groupNames); startErr != nil {
				autoLog.Sugar.Errorf("开机启动多个配置组失败: %v", startErr)
			} else {
				autoLog.Sugar.Infof("开机启动配置组成功: %v", groupNames)
			}
		} else if commandArgs[1] == "StartRDPUser" {
			// 合并后续参数，兼容带空格的档案名称和未加引号的用户名。
			reference := strings.TrimSpace(strings.Join(commandArgs[2:], " "))
			if reference == "" {
				autoLog.Sugar.Errorf("命令行参数错误: StartRDPUser 缺少 RDP 档案 ID、名称或用户名")
			} else if startErr := OneRemote.StartRDPProfile(reference); startErr != nil {
				autoLog.Sugar.Errorf("命令行启动 RDP 用户[%s]失败: %v", reference, startErr)
			} else {
				autoLog.Sugar.Infof("命令行启动 RDP 用户[%s]成功", reference)
			}
		} else if commandArgs[1] == "ScriptManagement" {
			// 通过脚本或队列编号启动凯瑟琳工坊，避免开机启动项依赖易变的文件路径。
			if len(commandArgs) < 4 {
				autoLog.Sugar.Errorf("命令行参数错误: ScriptManagement 缺少目标类型或编号")
			} else {
				targetType := strings.ToLower(strings.TrimSpace(commandArgs[2]))
				targetID, parseErr := strconv.ParseUint(strings.TrimSpace(commandArgs[3]), 10, 64)
				if parseErr != nil || targetID == 0 || uint64(uint(targetID)) != targetID {
					autoLog.Sugar.Errorf("命令行参数错误: ScriptManagement 目标编号无效: %s", commandArgs[3])
				} else {
					switch targetType {
					case "script":
						// 单脚本启动由脚本管理服务异步执行，主程序继续保持运行。
						item, startErr := ScriptManagement.StartByID(uint(targetID))
						if startErr != nil {
							autoLog.Sugar.Errorf("开机启动凯瑟琳工坊脚本失败: %v", startErr)
						} else {
							autoLog.Sugar.Infof("开机启动凯瑟琳工坊脚本成功: %s", item.Nickname)
						}
					case "queue":
						// 队列启动复用持久化队列服务，确保脚本按保存顺序串行执行。
						status, startErr := ScriptManagement.StartQueueByID(uint(targetID))
						if startErr != nil {
							autoLog.Sugar.Errorf("开机启动凯瑟琳工坊队列失败: %v", startErr)
						} else {
							autoLog.Sugar.Infof("开机启动凯瑟琳工坊队列成功: %s（运行编号：%s）", status.Name, status.ID)
						}
					default:
						autoLog.Sugar.Errorf("命令行参数错误: ScriptManagement 目标类型必须是 script 或 queue")
					}
				}
			}
		} else if commandArgs[1] == "updateJs" {
			// 保留 updateJs 启动参数名称，只将实际更新实现迁移到新脚本屋。
			summary, err := warehouse.BatchUpdateNewScriptHouseScripts()
			if err != nil {
				autoLog.Sugar.Errorf("批量更新脚本失败: %v", err)
			} else {
				autoLog.Sugar.Infof("批量更新脚本完成: %s", summary.SummaryText())
			}

		} else if commandArgs[1] == "online" {
			//上线

			if config.Cfg.Account.Uid == "" {
				fmt.Println("账号配置错误")
				return
			}
			if config.Cfg.Account.Name == "" {
				fmt.Println("账号名称配置错误")
				return
			}
			if config.Cfg.Account.SecretKey == "" {
				fmt.Println("密钥配置错误")
				return
			}
			//解密
			decryptedKey, err3 := tools.Decrypt(config.Cfg.Account.SecretKey)
			if err3 != nil {
				fmt.Println("密钥错误")
				return
			}

			err := abgiSSE.Connect(fmt.Sprintf("ws://%s/api/abgiWs/%s/%s/%s", decryptedKey, "debug", config.Cfg.Account.Uid, config.Cfg.Account.Name), true, nil)
			if err != nil {
				fmt.Printf("连接失败: %v\n", err)
				return

			}
		}
	}

	//服务器端口
	post := config.Cfg.Post
	if explicitABGIWebPort > 0 {
		post = fmt.Sprintf(":%d", explicitABGIWebPort)
	} else {
		if post == "" || post == ":" {
			post = ":8082"
		}
		post = getAvailablePort(post)
	}

	//ABGIHouiPort(post)

	// 启动后自动将本机 ABGI 地址、密钥与可选列表同步到望月规划脚本及配置组。
	go func(listenPost string) {
		syncCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		sqlDB, dbErr := models.DB.DB()
		if dbErr != nil {
			sqlDB = nil
		}
		localBaseURL := "http://127.0.0.1" + listenPost
		sourceDir := filepath.Join("JsScript", "MoongazerDailyPlanner")
		// 在根模块读取完整秘境名称，保持原神模块与根模块之间的依赖方向。
		domainOptions := bgiStatus.ReadOneDragonDomainNames()
		if syncErr := moongazer.SyncBgiPlannerScript(syncCtx, sqlDB, config.Cfg.BetterGIAddress, sourceDir, localBaseURL, auth.User.Auth.APIKey, domainOptions, autoLog.Sugar.Infof); syncErr != nil {
			autoLog.Sugar.Warnf("自动同步望月规划脚本配置失败: %v", syncErr)
		}
	}(post)

	err = ginServer.Run(post)

	if err != nil {
		autoLog.Sugar.Errorf("服务器启动失败:%v", err)
		//退出程序
		os.Exit(1)
		return
	}

	//err = ginServer.RunTLS(post, "certFile/cert.pem", "certFile/key.pem")
	//if err != nil {
	//	autoLog.Sugar.Errorf("启动失败:%v", err)
	//}
}

// getAvailablePort 函数用于获取一个可用的端口号
// 参数 start 是起始端口号的字符串形式
// 返回值是一个字符串形式的可用端口号
func getAvailablePort(start string) string {

	// 移除字符串中的冒号，只保留数字部分
	start = strings.ReplaceAll(start, ":", "")

	//转成数字
	port, _ := strconv.Atoi(start)

	for {
		ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
		if err == nil {
			_ = ln.Close() // 关闭临时占用
			autoLog.Sugar.Infof("端口：【%d】可以使用", port)
			config.Cfg.Post = fmt.Sprintf(":%d", port)
			userIP = "http://localhost" + config.Cfg.Post

			ips, err := tools.GetLocalIPs()
			if err != nil {
				autoLog.Sugar.Infof("获取本机IP失败: %v", err)
			} else {
				autoLog.Sugar.Infof("浏览器使用本机局域网IP")
				for _, ip := range ips {
					if strings.Contains(ip, "192.168") {
						autoLog.Sugar.Infof("本机局域网IP: %s%s", ip, config.Cfg.Post)
						userIP = fmt.Sprintf("http://%s%s", ip, config.Cfg.Post)
					} else {
						autoLog.Sugar.Infof("本机其他IP: %s%s", ip, config.Cfg.Post)
					}

				}
			}

			return fmt.Sprintf(":%d", port)
		}
		autoLog.Sugar.Infof("端口：【%d】被占用", port)
		port++
	}
}
