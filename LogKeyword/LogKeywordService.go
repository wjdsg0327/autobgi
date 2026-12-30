package LogKeyword

import (
	"auto-bgi/Notice"
	"auto-bgi/OneRemote"
	"auto-bgi/ScriptManagement" // 复用脚本管理服务按昵称启动已登记脚本。
	"auto-bgi/SessionActions"
	"auto-bgi/abgiObs"
	"auto-bgi/abgiSSE"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/control"
	"auto-bgi/genshin/moongazer"
	"auto-bgi/macro"
	"auto-bgi/models"
	"auto-bgi/redblood"
	"auto-bgi/task"
	"auto-bgi/tools"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type BehaviorOption struct {
	Value           string                              `json:"value"`
	Label           string                              `json:"label"`
	Description     string                              `json:"description"`
	DataPlaceholder string                              `json:"dataPlaceholder"`
	KeyOptions      []KeyboardKey                       `json:"keyOptions,omitempty"` // 键盘行为向前端提供可选按键目录。
	Function        func(ActionContext) (string, error) `json:"-"`
}

type ActionContext struct {
	// Context 随当前日志规则一起取消，AI 复查与后续输入使用同一生命周期。
	Context context.Context
	Keyword string
	Line    string
	Group   string
	Route   string
	Time    time.Time
	Payload string
}

const (
	// 关键词包含匹配模式沿用历史规则的字符串包含语义。
	keywordMatchModeContains = "contains"
	// 关键词正则匹配模式使用 Go RE2 语法。
	keywordMatchModeRegex = "regex"
	// 望月启停节点不接收参数，配置保存和执行使用相同的行为标识。
	startMoongazerBehavior         = "start_moongazer"
	stopMoongazerBehavior          = "stop_moongazer"
	runRemoteManagedScriptBehavior = "run_remote_managed_script"
	runRemoteBGITaskBehavior       = "run_remote_bgi_task"
	// 远端一条龙和配置组启动需等待 BetterGI 检查，与 abgiTeam 网关的五分钟超时保持一致。
	remoteBGITaskTimeout = 5 * time.Minute
)

type ruleActionRequest struct {
	// ID 仅用于在本规则内识别待编辑的节点，API Key 只从专用写入字段读取。
	ID        uint                `json:"id"`
	Behavior  string              `json:"behavior"`
	Data      string              `json:"data"`
	AIMonitor *monitorActionInput `json:"aiMonitor"`
}

// ruleKeywordRequest 同时兼容旧版字符串关键词和新版关键词对象。
type ruleKeywordRequest struct {
	Keyword   string `json:"keyword"`
	MatchMode string `json:"matchMode"`
}

// UnmarshalJSON 将旧版字符串关键词转换为默认的包含匹配对象。
func (item *ruleKeywordRequest) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		item.Keyword = text
		item.MatchMode = keywordMatchModeContains
		return nil
	}
	type keywordAlias ruleKeywordRequest
	var value keywordAlias
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*item = ruleKeywordRequest(value)
	return nil
}

type ruleUpsertRequest struct {
	ID       uint                 `json:"id"`
	Keywords []ruleKeywordRequest `json:"keywords"`
	Enabled  bool                 `json:"enabled"`
	Actions  []ruleActionRequest  `json:"actions"`
}

// AIConversationFunc 由外部注入，避免 LogKeyword -> abgiAi 的循环依赖
var AIConversationFunc func(ask string) (string, error)

// RunSummaryNoticeFunc 由外部注入，避免 LogKeyword -> bgiStatus 的循环依赖
var RunSummaryNoticeFunc func()

// ControlTaskCronFunc 由外部注入，避免 LogKeyword -> TaskCron 的直接依赖
var ControlTaskCronFunc func(data string) (string, error)

// CreateOnceTaskCronFunc 由外部注入，避免 LogKeyword -> TaskCron 的直接依赖
var CreateOnceTaskCronFunc func(data string) (string, error)

// RunMaaPipelineFunc 由外部注入，复用 TaskCron 的 Maa 参数解析和后台执行逻辑。
var RunMaaPipelineFunc func(data string) (string, error)

// RunRemoteManagedScriptFunc 由外部注入，避免 LogKeyword 直接依赖团酱服务。
var RunRemoteManagedScriptFunc func(ctx context.Context, connectionID, scriptName string) error

// RunRemoteOneLongFunc 由外部注入，避免 LogKeyword 直接依赖团酱服务。
var RunRemoteOneLongFunc func(ctx context.Context, connectionID, name string) error

// RunRemoteScriptGroupsFunc 由外部注入，避免 LogKeyword 直接依赖团酱服务。
var RunRemoteScriptGroupsFunc func(ctx context.Context, connectionID string, names []string) error

var startRDPProfileFunc = OneRemote.StartRDPProfile
var logoffRDPProfileFunc = OneRemote.LogoffRDPProfile
var startOneRemoteUserFunc = OneRemote.StartOneRemoteUser
var logoffOneRemoteUserFunc = OneRemote.LogoffOneRemoteUser
var restartOneRemoteUserFunc = OneRemote.RestartOneRemoteUser
var runMacroFunc = macro.Run
var enableQDetectionFunc = redblood.EnableQDetection
var disableQDetectionFunc = redblood.DisableQDetection

var behaviorOptions = []BehaviorOption{
	// 监控需要本节点保存的密文，由 ExecuteAction 直接分派。
	{
		Value:       aiMonitorBehavior,
		Label:       "AI监控",
		Description: "检查原神画面并尝试补救；确认正常或修复后继续后续节点",
	},
	{
		Value:           "send_notice",
		Label:           "发送默认通知",
		Description:     "按当前通知配置类型发送消息",
		DataPlaceholder: "为空则默认发送日志原文",
		Function: func(ctx ActionContext) (string, error) {
			msg := formatNoticeMessage(ctx)
			Notice.SentText(msg, config.Cfg.Notice.Type)
			return "ok", nil
		},
	},
	{
		Value:           "send_wx_notice",
		Label:           "发送企业微信通知",
		Description:     "给企业微信推送一条通知消息",
		DataPlaceholder: "为空则默认发送日志原文",
		Function: func(ctx ActionContext) (string, error) {
			msg := formatNoticeMessage(ctx)
			Notice.SentText(msg, "Wechat")
			return "ok", nil
		},
	},
	{
		Value:           "send_tg_notice",
		Label:           "发送tg通知",
		Description:     "给tg推送一条通知消息",
		DataPlaceholder: "为空则默认发送日志原文",
		Function: func(ctx ActionContext) (string, error) {
			if err := Notice.InitTG(config.Cfg.Notice.TGNotice.TGToken, config.Cfg.Notice.TGNotice.Proxy); err != nil {
				sprintf := fmt.Sprintf("Telegram bot初始化失败: %v", err)
				fmt.Println(sprintf)
			} else {
				fmt.Println("Telegram bot配置成功")
			}
			Notice.SentText(formatNoticeMessage(ctx), "TG")
			return "ok", nil
		},
	},
	{
		Value:           "send_qqbot_notice",
		Label:           "发送官方QQ机器人通知",
		Description:     "通过腾讯官方 QQ Bot 推送一条通知消息，优先发送到 Group OpenID",
		DataPlaceholder: "为空则默认发送日志原文",
		Function: func(ctx ActionContext) (string, error) {
			Notice.SentText(formatNoticeMessage(ctx), "QQBot")
			return "ok", nil
		},
	},
	{
		Value:           "send_qq_notice",
		Label:           "发送QQ通知",
		Description:     "给QQ推送一条通知消息",
		DataPlaceholder: "为空则默认发送日志原文",
		Function: func(ctx ActionContext) (string, error) {
			msg := formatNoticeMessage(ctx)
			if err := Notice.OneBotSendPrivateText(msg); err != nil {
				return "send_qq_notice", err
			}
			return "ok", nil
		},
	},
	{
		Value:           "send_qq_group_notice",
		Label:           "发送QQ群通知",
		Description:     "给QQ群推送一条通知消息",
		DataPlaceholder: "为空则默认发送日志原文",
		Function: func(ctx ActionContext) (string, error) {
			msg := formatNoticeMessage(ctx)
			if err := Notice.OneBotSendGroupText(msg); err != nil {
				return "send_qq_group_notice", err
			}
			return "ok", nil
		},
	},
	{
		Value:           "send_qq_group_at_notice",
		Label:           "发送QQ群@通知",
		Description:     "给QQ群推送一条@指定QQ的通知消息",
		DataPlaceholder: "QQ号|消息模板，例如：123456|{{line}}；只填QQ号则发送默认日志消息",
		Function: func(ctx ActionContext) (string, error) {
			userID, message, err := parseOneBotAtNoticePayload(ctx.Payload)
			if err != nil {
				return "send_qq_group_at_notice", err
			}
			noticeCtx := ctx
			noticeCtx.Payload = message
			msg := formatNoticeMessage(noticeCtx)
			if err := Notice.OneBotSendGroupAtText(userID, msg); err != nil {
				return "send_qq_group_at_notice", err
			}
			return "ok", nil
		},
	},
	{
		// 启动时读取望月页面保存的目录，直接使用 ABGI 当前权限。
		Value:       startMoongazerBehavior,
		Label:       "启动望月",
		Description: "启动望月设置中已配置的桌面客户端。已运行时直接继续。",
		Function:    moongazerAction(true),
	},
	{
		// 等待望月保存快照并退出后，再执行下一节点。
		Value:       stopMoongazerBehavior,
		Label:       "关闭望月",
		Description: "等待望月正常退出。已关闭时直接继续。",
		Function:    moongazerAction(false),
	},
	{
		Value:           moongazerTodayArtifactsBehavior,
		Label:           "望月今日胚子检测",
		Description:     "检测望月今日新增五星圣遗物胚子（含隐藏词条）并发送通知；无论结果或异常均继续后续节点",
		DataPlaceholder: "请选择账号、副词条条件与可选备注",
		Function:        executeMoongazerTodayArtifactsAction,
	},
	{
		Value:           "close_bgi_and_game",
		Label:           "关闭 BGI 和原神",
		Description:     "命中日志后关闭 BetterGI 与原神相关进程",
		DataPlaceholder: "留空即可",
		Function: func(_ ActionContext) (string, error) {
			control.CloseSoftware()
			control.CloseYuanShen()
			return "ok", nil
		},
	},
	{
		Value:           "restart_bgi",
		Label:           "重启 ABGI",
		Description:     "命中日志后重启当前 aBgi 程序",
		DataPlaceholder: "留空即可",
		Function: func(_ ActionContext) (string, error) {
			go func() {
				time.Sleep(2 * time.Second)
				if err := tools.RestartProgram(); err != nil {
					autoLog.Sugar.Errorf("日志自动化重启失败: %v", err)
				}
			}()
			return "restart_scheduled", nil
		},
	},
	{
		Value:           "start_rdp_profile",
		Label:           "启动RDP档案",
		Description:     "启动内置 RDP 档案并运行绑定的会话程序。已连接时再次启动或自动重连均不重复运行。",
		DataPlaceholder: "选择 RDP 档案，或填写档案 ID、显示名称、Windows 用户名",
		Function: func(ctx ActionContext) (string, error) {
			reference := strings.TrimSpace(ctx.Payload)
			if reference == "" {
				return "", errors.New("RDP 档案不能为空")
			}
			if err := startRDPProfileFunc(reference); err != nil {
				return "", err
			}
			return "start_rdp_profile", nil
		},
	},
	{
		Value:           "logoff_rdp_profile",
		Label:           "注销RDP档案",
		Description:     "停止档案自动重连并注销对应的 Windows 会话",
		DataPlaceholder: "选择 RDP 档案，或填写档案 ID、显示名称、Windows 用户名",
		Function: func(ctx ActionContext) (string, error) {
			reference := strings.TrimSpace(ctx.Payload)
			if reference == "" {
				return "", errors.New("RDP 档案不能为空")
			}
			if err := logoffRDPProfileFunc(reference); err != nil {
				return "", err
			}
			return "logoff_rdp_profile", nil
		},
	},
	{
		Value:           "start_multi_user",
		Label:           "启动1Remote多用户",
		Description:     "按会话名称启动 1Remote 多用户连接",
		DataPlaceholder: "填写会话名称，多个会话名称用 - 分隔，例如：user1-user2",
		Function: func(ctx ActionContext) (string, error) {
			usernames := strings.Split(ctx.Payload, "-")
			started := 0
			for _, username := range usernames {
				username = strings.TrimSpace(username)
				if username == "" {
					continue
				}
				if err := startOneRemoteUserFunc(username); err != nil {
					return "", err
				}
				started++
			}
			if started == 0 {
				return "", errors.New("会话名称不能为空")
			}
			return "start_multi_user", nil
		},
	},
	{
		Value:           "logoff_multi_user",
		Label:           "注销1Remote多用户",
		Description:     "按用户名注销 1Remote 多用户对应的 Windows 会话",
		DataPlaceholder: "填写用户名，多个用户名用 - 分隔，例如：user1-user2",
		Function: func(ctx ActionContext) (string, error) {
			usernames := strings.Split(ctx.Payload, "-")
			loggedOff := 0
			for _, username := range usernames {
				username = strings.TrimSpace(username)
				if username == "" {
					continue
				}
				if err := logoffOneRemoteUserFunc(username); err != nil {
					return "", err
				}
				loggedOff++
			}
			if loggedOff == 0 {
				return "", errors.New("用户名不能为空")
			}
			return "logoff_multi_user", nil
		},
	},
	{
		Value:           "restart_multi_user",
		Label:           "重启多用户",
		Description:     "按用户名注销并重新启动 1Remote 多用户",
		DataPlaceholder: "填写用户名，多个用户名用 - 分隔，例如：user1-user2",
		Function: func(ctx ActionContext) (string, error) {
			usernames := strings.Split(ctx.Payload, "-")
			restarted := 0
			for _, username := range usernames {
				username = strings.TrimSpace(username)
				if username == "" {
					continue
				}
				if err := restartOneRemoteUserFunc(username); err != nil {
					return "", err
				}
				restarted++
			}
			if restarted == 0 {
				return "", errors.New("用户名不能为空")
			}
			return "restart_multi_user", nil
		},
	},
	{
		Value:           "start_replay_buffer",
		Label:           "启动obs回放缓存",
		Description:     "触发将会启动obs回放缓存",
		DataPlaceholder: "留空即可",
		Function: func(ctx ActionContext) (string, error) {
			go func() {
				abgiObs.StartReplayBuffer()
			}()
			return "start_replay_buffer", nil
		},
	},
	{
		Value:           "close_replay_buffer",
		Label:           "关闭obs回放缓存",
		Description:     "触发将会关闭obs回放缓存",
		DataPlaceholder: "留空即可",
		Function: func(ctx ActionContext) (string, error) {
			go func() {
				abgiObs.StopReplayBuffer()
			}()
			return "close_replay_buffer", nil
		},
	},
	{
		Value:           "Save_replay_buffer",
		Label:           "obs保存回放缓存",
		Description:     "触发将会保存obs的回放缓存",
		DataPlaceholder: "留空即可",
		Function: func(ctx ActionContext) (string, error) {
			autoLog.Sugar.Infof(fmt.Sprintf("触发回放缓存：%s-%s-%s", ctx.Group, ctx.Route, ctx.Payload))
			go func() {
				abgiObs.SaveReplayBuffer(fmt.Sprintf("%s-%s-%s", ctx.Group, ctx.Route, ctx.Payload))

			}()
			return "Save_replay_buffer", nil
		},
	},
	{
		Value:           "obs_start_recording",
		Label:           "OBS开始录制",
		Description:     "OBS开始录制",
		DataPlaceholder: "留空即可",
		Function: func(ctx ActionContext) (string, error) {

			err := abgiObs.StartRecording()
			if err != nil {
				return "obs_start_recording", err
			}

			return "obs_start_recording", nil
		},
	},
	{
		Value:           "stop_start_recording",
		Label:           "OBS停止录制",
		Description:     "OBS停止录制",
		DataPlaceholder: "留空即可",
		Function: func(ctx ActionContext) (string, error) {

			_, err := abgiObs.StopRecording(ctx.Group + "-" + ctx.Line + "-" + ctx.Keyword)
			if err != nil {
				return "stop_start_recording", err
			}

			return "stop_start_recording", nil
		},
	},
	{
		Value:           "obs_pause_recording",
		Label:           "OBS暂停录制",
		Description:     "暂停当前 OBS 录制",
		DataPlaceholder: "留空即可",
		Function:        executeOBSNoArgAction("obs_pause_recording", obsPauseRecordingFunc),
	},
	{
		Value:           "obs_resume_recording",
		Label:           "OBS恢复录制",
		Description:     "恢复已暂停的 OBS 录制",
		DataPlaceholder: "留空即可",
		Function:        executeOBSNoArgAction("obs_resume_recording", obsResumeRecordingFunc),
	},
	{
		Value:           "obs_split_recording",
		Label:           "OBS分段录制",
		Description:     "不中断录制并开始新的输出文件",
		DataPlaceholder: "留空即可",
		Function:        executeOBSNoArgAction("obs_split_recording", obsSplitRecordingFunc),
	},
	{
		Value:           "obs_create_chapter",
		Label:           "OBS添加章节",
		Description:     "为当前 Hybrid MP4 录制添加章节标记",
		DataPlaceholder: "填写章节名称，可使用关键词模板",
		Function:        executeOBSChapterAction,
	},
	{
		Value:           "obs_start_stream",
		Label:           "OBS开始推流",
		Description:     "使用 OBS 中已经配置的推流服务开始推流",
		DataPlaceholder: "留空即可",
		Function:        executeOBSNoArgAction("obs_start_stream", obsStartStreamFunc),
	},
	{
		Value:           "obs_stop_stream",
		Label:           "OBS停止推流",
		Description:     "停止当前 OBS 推流",
		DataPlaceholder: "留空即可",
		Function:        executeOBSNoArgAction("obs_stop_stream", obsStopStreamFunc),
	},
	{
		Value:           "obs_set_program_scene",
		Label:           "OBS切换场景",
		Description:     "切换 OBS 当前节目场景",
		DataPlaceholder: "填写或选择场景名称",
		Function:        executeOBSSceneAction,
	},
	{
		Value:           "obs_set_scene_item_enabled",
		Label:           "OBS设置来源显隐",
		Description:     "显示或隐藏指定场景中的来源",
		DataPlaceholder: `{"sceneName":"游戏","sceneItemId":1,"enabled":true}`,
		Function:        executeOBSSceneItemAction,
	},
	{
		Value:           "obs_set_input_mute",
		Label:           "OBS设置输入静音",
		Description:     "静音或取消静音指定音频输入",
		DataPlaceholder: `{"inputName":"桌面音频","muted":true}`,
		Function:        executeOBSInputMuteAction,
	},
	{
		Value:           "obs_set_input_volume",
		Label:           "OBS设置输入音量",
		Description:     "将指定音频输入设置为 0-100 音量",
		DataPlaceholder: `{"inputName":"桌面音频","volumePercent":80}`,
		Function:        executeOBSInputVolumeAction,
	},
	{
		Value:           "obs_save_source_screenshot",
		Label:           "OBS保存来源截图",
		Description:     "将指定来源截图保存到录制目录的 screenshots 文件夹",
		DataPlaceholder: "填写来源名称",
		Function:        executeOBSScreenshotAction,
	},
	{
		Value:           "start_group",
		Label:           "启动配置组",
		Description:     "启动配置组",
		DataPlaceholder: "填写配置组的名字(多个空格隔开)",
		Function: func(ctx ActionContext) (string, error) {

			split := strings.Split(ctx.Payload, " ")
			err := task.StartGroups(split)
			if err != nil {
				return "start_group", err
			}
			return "start_group", nil
		},
	},
	{
		Value:           "start_oneLong",
		Label:           "启动一条龙",
		Description:     "启动一条龙",
		DataPlaceholder: "填写一条龙的名字",
		Function: func(ctx ActionContext) (string, error) {

			task.StartOneDragon(ctx.Payload)
			return "start_oneLong", nil
		},
	},
	{
		Value:           "start_red_blood_detection",
		Label:           "开启红血检测",
		Description:     "开启红血检测",
		DataPlaceholder: "留空",
		Function: func(ctx ActionContext) (string, error) {

			redblood.Start()
			return "start_red_blood_detection", nil
		},
	},
	{
		Value:           "stop_red_blood_detection",
		Label:           "关闭红血检测",
		Description:     "关闭红血检测",
		DataPlaceholder: "留空",
		Function: func(ctx ActionContext) (string, error) {

			redblood.Stop()
			return "stop_red_blood_detection", nil
		},
	},
	{
		Value:           "start_revive_detection",
		Label:           "开启复活检测",
		Description:     "开启复活图标检测",
		DataPlaceholder: "留空",
		Function: func(ctx ActionContext) (string, error) {

			redblood.StartRevive()
			return "start_revive_detection", nil
		},
	},
	{
		Value:           "stop_revive_detection",
		Label:           "关闭复活检测",
		Description:     "关闭复活图标检测",
		DataPlaceholder: "留空",
		Function: func(ctx ActionContext) (string, error) {

			redblood.StopRevive()
			return "stop_revive_detection", nil
		},
	},
	{
		Value:           "start_q_detection",
		Label:           "开启Q检测",
		Description:     "启用Q检测，等待下一条战斗日志启动",
		DataPlaceholder: "留空",
		Function: func(ctx ActionContext) (string, error) {
			if err := enableQDetectionFunc(); err != nil {
				return "start_q_detection", err
			}
			return "start_q_detection", nil
		},
	},
	{
		Value:           "stop_q_detection",
		Label:           "关闭Q检测",
		Description:     "停止并禁用Q检测",
		DataPlaceholder: "留空",
		Function: func(ctx ActionContext) (string, error) {
			if err := disableQDetectionFunc(); err != nil {
				return "stop_q_detection", err
			}
			return "stop_q_detection", nil
		},
	},
	{
		Value:           "mouse_operation",
		Label:           "鼠标操作",
		Description:     "鼠标操作",
		DataPlaceholder: "在屏幕坐标，x=300,y=300的地方，鼠标左键，单击。例子：300-300-左-单击",
		Function: func(ctx ActionContext) (string, error) {

			split := strings.Split(ctx.Payload, "-")
			if len(split) != 4 {
				return "", errors.New("参数错误")
			}
			x, err := strconv.Atoi(split[0])
			if err != nil {
				return "", errors.New("x参数错误")
			}
			y, err := strconv.Atoi(split[1])
			if err != nil {
				return "", errors.New("y参数错误")
			}
			key := "left"
			if split[2] == "右" {
				key = "right"
			}
			DoubleClick := false
			if split[3] == "单击" {
				DoubleClick = true
			}
			control.MouseClick(x, y, key, DoubleClick)
			return "mouse_operation", nil
		},
	},
	{
		Value:           "keyboard_operation",
		Label:           "键盘操作",
		Description:     "连续执行单键或组合键，每一步释放后可设置等待时间",
		DataPlaceholder: "历史单键可直接填写 F；结构化配置示例：{\"version\":1,\"steps\":[{\"keys\":[\"ctrl\",\"c\"],\"delayMs\":100}]}",
		KeyOptions:      keyboardMetadata(),
		Function:        executeKeyboardOperation,
	},
	{
		Value:           "play_macro",
		Label:           "运行桌面宏",
		Description:     "回放宏录制页面中保存的鼠标和键盘宏",
		DataPlaceholder: "选择宏，或填写宏 ID/名称；高级 JSON: {\"id\":\"...\",\"speed\":1}",
		Function: func(ctx ActionContext) (string, error) {
			status, err := runMacroFunc(ctx.Payload)
			if err != nil {
				return "play_macro", err
			}
			return fmt.Sprintf("play_macro:%s", status.MacroName), nil
		},
	},
	{
		Value:           "run_bat",
		Label:           "执行bat脚本",
		Description:     "执行指定的bat脚本文件",
		DataPlaceholder: "填写bat脚本的完整路径，例如：D:/scripts/my_task.bat",
		Function: func(ctx ActionContext) (string, error) {
			batPath := strings.TrimSpace(ctx.Payload)
			if batPath == "" {
				return "", errors.New("bat脚本路径不能为空")
			}
			cmd := exec.Command("cmd", "/C", batPath)
			output, err := cmd.CombinedOutput()
			if err != nil {
				return "", fmt.Errorf("执行bat脚本失败: %w, output: %s", err, string(output))
			}
			return string(output), nil
		},
	},
	{
		Value:           "run_vbs",
		Label:           "执行vbs脚本",
		Description:     "执行指定的vbs脚本文件",
		DataPlaceholder: "填写vbs脚本的完整路径，例如：D:/scripts/my_task.vbs",
		Function: func(ctx ActionContext) (string, error) {
			vbsPath := strings.TrimSpace(ctx.Payload)
			if vbsPath == "" {
				return "", errors.New("vbs脚本路径不能为空")
			}
			cmd := exec.Command("wscript", vbsPath)
			output, err := cmd.CombinedOutput()
			if err != nil {
				return "", fmt.Errorf("执行vbs脚本失败: %w, output: %s", err, string(output))
			}
			return string(output), nil
		},
	},
	{ // 注册脚本管理行为，保留原有按路径执行脚本的行为。
		Value:           "run_managed_script",  // 定义按脚本管理昵称启动脚本的日志行为。
		Label:           "启动凯瑟琳工坊脚本",           // 更新来源页面名称，保留通用脚本术语。
		Description:     "按凯瑟琳工坊中的昵称异步启动已登记脚本", // 说明该行为不会等待脚本执行结束。
		DataPlaceholder: "填写凯瑟琳工坊中的昵称，例如：每日签到", // 提示规则配置者填写脚本昵称。
		Function: func(ctx ActionContext) (string, error) { // 实现日志命中后的脚本启动逻辑。
			nickname := strings.TrimSpace(ctx.Payload) // 清理行为参数首尾空白字符。
			if nickname == "" {                        // 空昵称无法确定需要启动的脚本。
				return "", errors.New("凯瑟琳工坊脚本昵称不能为空") // 返回明确的参数错误信息。
			} // 结束空昵称校验。
			item, err := ScriptManagement.StartByNickname(nickname) // 通过统一脚本服务异步启动目标脚本。
			if err != nil {                                         // 脚本不存在或启动失败时返回具体错误。
				return "", fmt.Errorf("启动凯瑟琳工坊脚本[%s]失败: %w", nickname, err) // 保留脚本昵称和底层错误信息。
			} // 结束启动错误处理。
			return fmt.Sprintf("脚本[%s]已启动", item.Nickname), nil // 返回进程已受理的结果，不等待脚本结束。
		}, // 结束脚本管理行为实现。
	}, // 结束脚本管理行为注册。
	{ // 注册按持久化队列名称运行多个脚本的日志行为。
		Value:           "run_managed_queue",         // 保留日志行为标识，仅更新工坊队列显示文案。
		Label:           "运行工坊队列",                    // 展示工坊队列行为名称。
		Description:     "按凯瑟琳工坊中的队列名称依次运行全部脚本并等待完成", // 说明队列会串行执行全部脚本。
		DataPlaceholder: "请选择凯瑟琳工坊中的队列",              // 提示规则配置者选择已保存队列。
		Function: func(ctx ActionContext) (string, error) { // 实现日志命中后的脚本队列启动逻辑。
			name := strings.TrimSpace(ctx.Payload) // 清理队列名称首尾空白字符。
			if name == "" {                        // 空名称无法确定需要启动的队列。
				return "", errors.New("工坊队列名称不能为空") // 返回明确的参数错误信息。
			} // 结束空名称校验。
			status, err := ScriptManagement.StartQueueByName(name) // 通过统一服务启动持久化脚本队列。
			if err != nil {                                        // 队列不存在或启动失败时返回具体错误。
				return "", fmt.Errorf("运行工坊队列[%s]失败: %w", name, err) // 保留队列名称和底层错误信息。
			} // 结束启动错误处理。
			return fmt.Sprintf("工坊队列[%s]已启动（%s）", status.Name, status.ID), nil // 返回后台运行任务编号。
		}, // 结束脚本队列行为实现。
	}, // 结束脚本队列行为注册。
	{
		Value:           "set_volume",
		Label:           "设置音量",
		Description:     "设置系统音量",
		DataPlaceholder: "填写音量值(0-100)，例如：50",
		Function: func(ctx ActionContext) (string, error) {
			volStr := strings.TrimSpace(ctx.Payload)
			if volStr == "" {
				return "", errors.New("音量值不能为空")
			}
			vol, err := strconv.Atoi(volStr)
			if err != nil {
				return "", fmt.Errorf("音量值必须是数字: %w", err)
			}
			if vol < 0 || vol > 100 {
				return "", errors.New("音量值必须在 0-100 之间")
			}
			audio := &control.Audio{}
			audio.SetVolume(vol)
			return fmt.Sprintf("音量已设置为 %d", vol), nil
		},
	},
	{
		Value:           "delay",
		Label:           "延迟等待",
		Description:     "暂停指定秒数后再执行后续行为节点",
		DataPlaceholder: "填写等待秒数，例如：5",
		Function: func(ctx ActionContext) (string, error) {
			secStr := strings.TrimSpace(ctx.Payload)
			if secStr == "" {
				return "", errors.New("延迟秒数不能为空")
			}
			sec, err := strconv.Atoi(secStr)
			if err != nil {
				return "", fmt.Errorf("延迟秒数必须是数字: %w", err)
			}
			if sec <= 0 {
				return "", errors.New("延迟秒数必须大于 0")
			}
			// 监控规则在等待时也能随编辑、停用或退出及时释放执行资格。
			waitCtx := ctx.Context
			if waitCtx == nil {
				waitCtx = context.Background()
			}
			timer := time.NewTimer(time.Duration(sec) * time.Second)
			defer timer.Stop()
			select {
			case <-waitCtx.Done():
				return "", waitCtx.Err()
			case <-timer.C:
			}
			return fmt.Sprintf("已延迟 %d 秒", sec), nil
		},
	},
	{
		Value:           "发送截图",
		Label:           "发送截图",
		Description:     "暂时只能发送默认截图",
		DataPlaceholder: "暂时只能发送默认截图",
		Function: func(ctx ActionContext) (string, error) {
			err := control.ScreenShot("jt.jpg")
			if err != nil {
				autoLog.Sugar.Error("图片发送失败:", err)
				return fmt.Sprintf("发送失败"), err
			}

			err = Notice.SentImage("jt.jpg")
			if err != nil {
				return fmt.Sprintf("发送失败"), err
			}

			return "发送成功", nil
		},
	},
	{
		Value:           "发送app消息",
		Label:           "发送app消息",
		Description:     "发送app消息",
		DataPlaceholder: "发送app消息",
		Function: func(ctx ActionContext) (string, error) {

			err := abgiSSE.SendAppWebSocketMessage(ctx.Payload)
			if err != nil {
				return "app接收失败", err
			}
			return "发送成功", nil
		},
	},
	{
		Value:           "运行汇总通知",
		Label:           "运行汇总通知",
		Description:     "运行汇总通知",
		DataPlaceholder: "运行汇总通知",
		Function: func(ctx ActionContext) (string, error) {
			if RunSummaryNoticeFunc == nil {
				return "", errors.New("运行汇总通知功能未初始化")
			}
			RunSummaryNoticeFunc()
			return "运行汇总通知", nil
		},
	},
	{
		Value:           "run_maa_pipeline",
		Label:           "运行 Maa Pipeline",
		Description:     "日志命中后立即在后台运行 Maa 自动化脚本，流程可自行获取和切换窗口",
		DataPlaceholder: "请选择 Pipeline 和入口；仅外部目标模式需要选择窗口或设备",
		Function: func(ctx ActionContext) (string, error) {
			if RunMaaPipelineFunc == nil {
				return "", errors.New("Maa Pipeline 功能未初始化")
			}
			if strings.TrimSpace(ctx.Payload) == "" {
				return "", errors.New("Maa Pipeline 参数不能为空")
			}
			return RunMaaPipelineFunc(ctx.Payload)
		},
	},
	{
		Value:           runRemoteManagedScriptBehavior,
		Label:           "团酱-凯瑟琳工坊",
		Description:     "选择团酱 ABGI 节点并异步触发其凯瑟琳工坊中的脚本，立即继续后续节点",
		DataPlaceholder: `{"connectionId":"团酱节点ID","scriptName":"脚本昵称"}`,
		Function: func(ctx ActionContext) (string, error) {
			if RunRemoteManagedScriptFunc == nil {
				return "", errors.New("团酱节点远程执行服务尚未初始化")
			}
			cfg, err := parseRemoteManagedScriptConfig(ctx.Payload)
			if err != nil {
				return "", err
			}
			go func() {
				requestCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				if err := RunRemoteManagedScriptFunc(requestCtx, cfg.ConnectionID, cfg.ScriptName); err != nil {
					autoLog.Sugar.Errorf("远端凯瑟琳工坊脚本执行失败：节点=%s 脚本=%s 原因=%v", cfg.ConnectionID, cfg.ScriptName, err)
				}
			}()
			return "remote_script_scheduled", nil
		},
	},
	{
		Value:           runRemoteBGITaskBehavior,
		Label:           "团酱-一条龙/配置组",
		Description:     "选择团酱 ABGI 节点并异步触发其一条龙或配置组，立即继续后续节点",
		DataPlaceholder: `{"connectionId":"团酱节点ID","taskType":"one_long","name":"一条龙名称"}`,
		Function: func(ctx ActionContext) (string, error) {
			cfg, err := parseRemoteBGITaskConfig(ctx.Payload)
			if err != nil {
				return "", err
			}
			switch cfg.TaskType {
			case "one_long":
				if RunRemoteOneLongFunc == nil {
					return "", errors.New("团酱节点远程执行服务尚未初始化")
				}
				go func() {
					requestCtx, cancel := context.WithTimeout(context.Background(), remoteBGITaskTimeout)
					defer cancel()
					if err := RunRemoteOneLongFunc(requestCtx, cfg.ConnectionID, cfg.Name); err != nil {
						autoLog.Sugar.Errorf("远端一条龙执行失败：节点=%s 一条龙=%s 原因=%v", cfg.ConnectionID, cfg.Name, err)
					}
				}()
			case "script_groups":
				if RunRemoteScriptGroupsFunc == nil {
					return "", errors.New("团酱节点远程执行服务尚未初始化")
				}
				go func() {
					requestCtx, cancel := context.WithTimeout(context.Background(), remoteBGITaskTimeout)
					defer cancel()
					if err := RunRemoteScriptGroupsFunc(requestCtx, cfg.ConnectionID, cfg.Names); err != nil {
						autoLog.Sugar.Errorf("远端配置组执行失败：节点=%s 配置组=%s 原因=%v", cfg.ConnectionID, strings.Join(cfg.Names, ","), err)
					}
				}()
			}
			return "remote_bgi_task_scheduled", nil
		},
	},
	{
		Value:           "run_session_action",
		Label:           "启动会话程序",
		Description:     "在选定的 RDP 档案会话中异步启动会话程序动作模板",
		DataPlaceholder: `JSON 参数，例如：{"profileId":"档案ID","actionId":"动作ID"}`,
		Function: func(ctx ActionContext) (string, error) {
			data := strings.TrimSpace(ctx.Payload)
			if err := validateSessionActionData(data); err != nil {
				return "", err
			}
			run, err := SessionActions.EnqueueFromData(context.Background(), data, "log-keyword:"+strings.TrimSpace(ctx.Keyword))
			if errors.Is(err, SessionActions.ErrAlreadyRunning) {
				if run.ID != "" {
					return fmt.Sprintf("会话程序已在运行，沿用运行记录 %s", run.ID), nil
				}
				return "会话程序已在运行", nil
			}
			if err != nil {
				return "", fmt.Errorf("启动会话程序失败: %w", err)
			}
			if run.ID == "" {
				return "会话程序启动请求已受理", nil
			}
			return fmt.Sprintf("会话程序启动请求已受理（运行记录 %s）", run.ID), nil
		},
	},
	{
		Value:           "control_task_cron",
		Label:           "启动/关闭定时任务",
		Description:     "按任务 ID 启动或关闭一条 ABGI 定时任务",
		DataPlaceholder: "任务ID|启动，例如：12|关闭",
		Function: func(ctx ActionContext) (string, error) {
			if ControlTaskCronFunc == nil {
				return "", errors.New("定时任务控制功能未初始化")
			}
			return ControlTaskCronFunc(ctx.Payload)
		},
	},
	{
		Value:           "create_once_task_cron",
		Label:           "创建一次性凯瑟琳值班表任务",
		Description:     "创建一个延迟执行的一次性凯瑟琳值班表任务",
		DataPlaceholder: `JSON 参数，例如：{"name":"一条龙","data":"每日一条龙","delay_seconds":60,"mark":"日志编排创建"}`,
		Function: func(ctx ActionContext) (string, error) {
			if CreateOnceTaskCronFunc == nil {
				return "", errors.New("创建一次性值班任务功能未初始化")
			}
			return CreateOnceTaskCronFunc(ctx.Payload)
		},
	},
	{
		Value:           "OnlineGroup",
		Label:           "联机团购合并批发",
		Description:     "将此日志的数字合并到改了批发统计",
		DataPlaceholder: "",
		Function: func(ctx ActionContext) (string, error) {

			fmt.Println(ctx.Line)
			if strings.HasPrefix(ctx.Line, ctx.Keyword) {
				re := regexp.MustCompile(`\d+`)
				num := re.FindString(ctx.Line)
				fmt.Println(num)
				abgiSSE.WriteDogFoodNum(num)
				return "狗粮团购合并成功", nil

			} else {
				return "<UNK>", nil
			}
		},
	},
	{
		Value:           "AI-ask",
		Label:           "向AI提问",
		Description:     "填写通知方式：微信、飞书、TG、钉钉、QQ",
		DataPlaceholder: "提示词-接收方式（微信、飞书、TG、钉钉、QQ）",
		Function: func(ctx ActionContext) (string, error) {
			split := strings.Split(ctx.Payload, "-")
			if len(split) != 2 {
				return "数据格式错误", errors.New("<UNK>")
			}
			if AIConversationFunc == nil {
				return "", errors.New("AI对话功能未初始化")
			}
			conversation, err := AIConversationFunc(split[0])

			switch split[1] {
			case "微信":
				if err != nil {
					autoLog.Sugar.Errorf("ai错误: %v", err)
					Notice.SentText(fmt.Sprintf("ai错误: %v", err), "Wechat")
					break
				}
				Notice.SentText(conversation, "Wechat")
			case "TG":
				if err != nil {
					autoLog.Sugar.Errorf("ai错误: %v", err)
					Notice.SentText(fmt.Sprintf("ai错误: %v", err), "TG")
					break
				}
				Notice.SentText(conversation, "TG")
			case "飞书":
				if err != nil {
					autoLog.Sugar.Errorf("ai错误: %v", err)
					Notice.SentText(fmt.Sprintf("ai错误: %v", err), "FeiShu")
					break
				}
				Notice.SentText(conversation, "FeiShu")
			case "钉钉":
				if err != nil {
					autoLog.Sugar.Errorf("ai错误: %v", err)
					Notice.SentText(fmt.Sprintf("ai错误: %v", err), "DingTalk")
					break
				}
				Notice.SentText(conversation, "DingTalk")
			case "QQ":
				if err != nil {
					autoLog.Sugar.Errorf("ai错误: %v", err)
					Notice.SentText(fmt.Sprintf("ai错误: %v", err), "OneBot")
					break
				}
				Notice.SentText(conversation, "OneBot")

			default:
				if err != nil {
					autoLog.Sugar.Errorf("ai<UNK>: %v", err)
				}
			}
			return "执行成功", err
		},
	},
}

// TriggerRule 保存一条已经准备好运行时匹配的关键词规则。
type TriggerRule struct {
	// 同一规则的多个关键词共用执行资格和取消信号。
	RuleID    uint
	monitor   *monitorRuleState
	Keyword   string
	MatchMode string
	Regex     *regexp.Regexp
	Actions   []models.LogAutomationAction
}

var (
	// InitLogKeyMap 保留历史关键词到动作的公开快照，兼容旧调用方。
	InitLogKeyMap = make(map[string][]models.LogAutomationAction)
	// initLogKeyRules 保存包含匹配模式和预编译正则的运行时快照。
	initLogKeyRules = make([]TriggerRule, 0)
	logKeyMu        sync.RWMutex
	triggerMu       sync.Mutex
	triggerMap      = make(map[string]time.Time)
	triggerTTL      = 20 * time.Second
)

func InitLogKey() {
	reloadAfterRuleChange(0)
}

// reloadAfterRuleChange 先撤销被修改规则的旧快照，再依次读取并发布已提交的规则。
func reloadAfterRuleChange(changedID uint) {
	ruleReloadMu.Lock()
	defer ruleReloadMu.Unlock()
	if old := monitorRules[changedID]; old != nil {
		old.cancel()
		delete(monitorRules, changedID)
	}
	var rules []models.LogAutomationRule
	if err := preloadRuleActions(models.DB).
		Preload("Keywords").
		Where("enabled = ?", true).
		Order("updated_at desc").
		Order("id desc").
		Find(&rules).Error; err != nil {
		autoLog.Sugar.Errorf("初始化日志关键字规则失败: %v", err)
		return
	}

	nextMap := make(map[string][]models.LogAutomationAction)
	nextRules := make([]TriggerRule, 0)
	nextMonitorRules := make(map[uint]*monitorRuleState)
	seenKeywords := make(map[string]struct{})
	for _, rule := range rules {
		// 普通规则继续同步执行；只有监控规则才需要跨命中的取消和去重状态。
		var state *monitorRuleState
		for _, action := range rule.Actions {
			if action.Behavior == aiMonitorBehavior {
				state = monitorRules[rule.ID]
				if state == nil {
					ctx, cancel := context.WithCancel(monitorRulesContext)
					state = &monitorRuleState{ctx: ctx, cancel: cancel}
				}
				nextMonitorRules[rule.ID] = state
				break
			}
		}
		for _, kw := range rule.Keywords {
			kwStr := strings.TrimSpace(kw.Keyword)
			if kwStr == "" {
				continue
			}
			if _, exists := seenKeywords[kwStr]; exists {
				continue
			}
			matchMode := strings.TrimSpace(kw.MatchMode)
			if matchMode == "" {
				matchMode = keywordMatchModeContains
			}
			trigger := TriggerRule{
				RuleID:    rule.ID,
				monitor:   state,
				Keyword:   kwStr,
				MatchMode: matchMode,
				Actions:   rule.Actions,
			}
			if matchMode == keywordMatchModeRegex {
				compiled, err := regexp.Compile(kwStr)
				if err != nil {
					autoLog.Sugar.Errorf("日志自动化正则关键词无效，已跳过: keyword=%s err=%v", kwStr, err)
					continue
				}
				trigger.Regex = compiled
			}
			seenKeywords[kwStr] = struct{}{}
			nextRules = append(nextRules, trigger)
			nextMap[kwStr] = rule.Actions
		}
	}
	// 停用、删除的规则立即取消；重载其他规则时保留在途检查和冷却时间。
	for id, old := range monitorRules {
		if nextMonitorRules[id] == nil {
			old.cancel()
		}
	}
	monitorRules = nextMonitorRules
	logKeyMu.Lock()
	InitLogKeyMap = nextMap
	initLogKeyRules = nextRules
	logKeyMu.Unlock()
	autoLog.Sugar.Infof("日志自动化规则已加载: %d 条关键词", len(nextRules))
}

var behaviorOptionMap = func() map[string]BehaviorOption {
	options := make(map[string]BehaviorOption, len(behaviorOptions))
	for _, item := range behaviorOptions {
		options[item.Value] = item
	}
	return options
}()

func normalizeRuleRequest(req *ruleUpsertRequest) {
	normalized := make([]ruleKeywordRequest, 0, len(req.Keywords))
	for _, kw := range req.Keywords {
		kw.Keyword = strings.TrimSpace(kw.Keyword)
		kw.MatchMode = strings.ToLower(strings.TrimSpace(kw.MatchMode))
		if kw.MatchMode == "" {
			kw.MatchMode = keywordMatchModeContains
		}
		if kw.Keyword != "" {
			normalized = append(normalized, kw)
		}
	}
	req.Keywords = normalized
	for i := range req.Actions {
		req.Actions[i].Behavior = strings.TrimSpace(req.Actions[i].Behavior)
		req.Actions[i].Data = strings.TrimSpace(req.Actions[i].Data)
		// 从旧草稿或外部文件导入时，清除望月节点中无效的参数。
		if isMoongazerBehavior(req.Actions[i].Behavior) {
			req.Actions[i].Data = ""
		}
	}
}

// isMoongazerBehavior 标出使用本机共享目录的望月启停节点。
func isMoongazerBehavior(behavior string) bool {
	return behavior == startMoongazerBehavior || behavior == stopMoongazerBehavior
}

// moongazerAction 只向望月模块传入目标状态，执行时从共享配置库读取项目目录。
func moongazerAction(running bool) func(ActionContext) (string, error) {
	return func(ctx ActionContext) (string, error) {
		if models.DB == nil {
			return "", errors.New("ABGI 配置数据库未就绪")
		}
		db, err := models.DB.DB()
		if err != nil {
			return "", fmt.Errorf("获取望月配置数据库失败：%w", err)
		}
		// 监控规则的取消信号同时传递给等待望月退出的操作。
		if err := moongazer.SetDesktopRunning(ctx.Context, db, running); err != nil {
			return "", err
		}
		if running {
			return "望月已运行", nil
		}
		return "望月已关闭", nil
	}
}

func validateRuleRequest(req *ruleUpsertRequest) error {
	if len(req.Keywords) == 0 {
		return errors.New("请至少填写一个关键词")
	}
	seenKeywords := make(map[string]struct{}, len(req.Keywords))
	for index, item := range req.Keywords {
		if item.Keyword == "" {
			return fmt.Errorf("第 %d 个关键词不能为空", index+1)
		}
		if len([]rune(item.Keyword)) > 255 {
			return fmt.Errorf("第 %d 个关键词不能超过 255 个字符", index+1)
		}
		if item.MatchMode != keywordMatchModeContains && item.MatchMode != keywordMatchModeRegex {
			return fmt.Errorf("第 %d 个关键词的匹配模式无效", index+1)
		}
		if _, exists := seenKeywords[item.Keyword]; exists {
			return fmt.Errorf("关键词不能重复：%s", item.Keyword)
		}
		seenKeywords[item.Keyword] = struct{}{}
		if item.MatchMode == keywordMatchModeRegex {
			if _, err := regexp.Compile(item.Keyword); err != nil {
				return fmt.Errorf("第 %d 个关键词的正则表达式无效：%v", index+1, err)
			}
		}
	}
	if len(req.Actions) == 0 {
		return errors.New("请至少配置一个行为节点")
	}
	for i, item := range req.Actions {
		if item.Behavior == "" {
			return errors.New("行为不能为空")
		}
		if _, ok := behaviorOptionMap[item.Behavior]; !ok {
			return errors.New("存在不支持的行为，第 " + strconv.Itoa(i+1) + " 个节点无效")
		}
		if item.Behavior == "run_managed_script" && strings.TrimSpace(item.Data) == "" { // 脚本管理行为必须显式配置昵称或昵称模板。
			return errors.New("凯瑟琳工坊脚本昵称不能为空") // 拒绝保存缺少脚本昵称的行为节点。
		} // 结束脚本管理行为参数校验。
		if item.Behavior == runRemoteManagedScriptBehavior {
			if _, err := parseRemoteManagedScriptConfig(item.Data); err != nil {
				return fmt.Errorf("第 %d 个远程凯瑟琳工坊脚本行为参数无效：%w", i+1, err)
			}
		}
		if item.Behavior == runRemoteBGITaskBehavior {
			if _, err := parseRemoteBGITaskConfig(item.Data); err != nil {
				return fmt.Errorf("第 %d 个团酱一条龙/配置组行为参数无效：%w", i+1, err)
			}
		}
		if item.Behavior == moongazerTodayArtifactsBehavior {
			if _, _, err := parseMoongazerTodayArtifactActionData(item.Data); err != nil {
				return fmt.Errorf("第 %d 个望月今日胚子检测行为参数无效：%w", i+1, err)
			}
		}
		if item.Behavior == "run_managed_queue" && strings.TrimSpace(item.Data) == "" { // 持久化队列行为必须显式配置队列名称或名称模板。
			return errors.New("工坊队列名称不能为空") // 拒绝保存缺少脚本队列名称的行为节点。
		} // 结束脚本队列行为参数校验。
		if (item.Behavior == "start_rdp_profile" || item.Behavior == "logoff_rdp_profile") && strings.TrimSpace(item.Data) == "" {
			return errors.New("RDP档案行为需要选择或填写档案")
		}
		if item.Behavior == "start_multi_user" && strings.TrimSpace(item.Data) == "" {
			return errors.New("启动1Remote多用户需要填写会话名称")
		}
		if item.Behavior == "logoff_multi_user" && strings.TrimSpace(item.Data) == "" {
			return errors.New("注销1Remote多用户需要填写用户名")
		}
		if item.Behavior == "run_maa_pipeline" && strings.TrimSpace(item.Data) == "" {
			return errors.New("运行 Maa Pipeline 需要选择 Pipeline")
		}
		if item.Behavior == "run_session_action" {
			if err := validateSessionActionData(item.Data); err != nil {
				return fmt.Errorf("第 %d 个启动会话程序行为参数无效: %w", i+1, err)
			}
		}
		if item.Behavior == "create_once_task_cron" {
			if err := validateCreateOnceTaskCronData(item.Data); err != nil {
				return fmt.Errorf("第 %d 个一次性值班任务行为参数无效: %w", i+1, err)
			}
		}
		if item.Behavior == "keyboard_operation" {
			if err := validateKeyboardData(item.Data); err != nil {
				return fmt.Errorf("第 %d 个键盘操作行为参数无效: %w", i+1, err)
			}
		}
		if err := validateOBSActionPayload(item.Behavior, item.Data); err != nil {
			return fmt.Errorf("第 %d 个 OBS 行为参数无效: %w", i+1, err)
		}
	}
	return nil
}

func validateCreateOnceTaskCronData(data string) error {
	var request struct {
		Name         string `json:"name"`
		Data         string `json:"data"`
		DelaySeconds int    `json:"delay_seconds"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(data)), &request); err != nil {
		return fmt.Errorf("参数必须是有效 JSON: %w", err)
	}
	if strings.TrimSpace(request.Name) == "" {
		return errors.New("任务类型不能为空")
	}
	if request.DelaySeconds < 1 || request.DelaySeconds > 365*24*60*60 {
		return errors.New("延迟秒数必须在 1 到 31536000 之间")
	}
	if strings.TrimSpace(request.Name) == "望月今日胚子检测" {
		if _, err := parseMoongazerTodayArtifactTaskData(request.Data); err != nil {
			return err
		}
	}
	return nil
}

// validateSessionActionData validates the stable JSON payload used by log rules.
// The SessionActions package owns the canonical schema so rules and runtime
// triggers share exactly the same validation and unknown-field policy.
func validateSessionActionData(data string) error {
	data = strings.TrimSpace(data)
	if data == "" {
		return errors.New("会话程序参数不能为空")
	}
	if strings.Contains(data, "{{") || strings.Contains(data, "}}") {
		return errors.New("会话程序参数不支持日志模板")
	}
	if _, err := SessionActions.ParseTriggerConfig(data); err != nil {
		return fmt.Errorf("会话程序参数必须是包含 profileId 和 actionId 的有效 JSON: %w", err)
	}
	return nil
}

// SnapshotRules 返回历史关键词动作映射的只读快照，兼容旧调用方。
func SnapshotRules() map[string][]models.LogAutomationAction {
	logKeyMu.RLock()
	defer logKeyMu.RUnlock()

	result := make(map[string][]models.LogAutomationAction, len(InitLogKeyMap))
	for keyword, actions := range InitLogKeyMap {
		copiedActions := make([]models.LogAutomationAction, len(actions))
		copy(copiedActions, actions)
		result[keyword] = copiedActions
	}
	return result
}

// SnapshotTriggers 返回包含匹配模式的只读快照，供日志运行时执行匹配。
func SnapshotTriggers() []TriggerRule {
	logKeyMu.RLock()
	defer logKeyMu.RUnlock()

	result := make([]TriggerRule, len(initLogKeyRules))
	for index, trigger := range initLogKeyRules {
		copiedActions := make([]models.LogAutomationAction, len(trigger.Actions))
		copy(copiedActions, trigger.Actions)
		result[index] = trigger
		result[index].Actions = copiedActions
	}
	return result
}

func formatNoticeMessage(ctx ActionContext) string {
	message := strings.TrimSpace(ctx.Payload)
	if message == "" {
		message = strings.TrimSpace(ctx.Line)
	}
	return fmt.Sprintf(
		"⚠️通知：💗%s💗\n时间:[%s]\n配置组：%s\n路线：%s",
		message,
		ctx.Time.Format("2006-01-02 15:04:05"),
		strings.TrimSpace(ctx.Group),
		strings.TrimSpace(ctx.Route),
	)
}

func parseOneBotAtNoticePayload(payload string) (int64, string, error) {
	payload = strings.TrimSpace(payload)
	if payload == "" {
		return 0, "", errors.New("QQ号不能为空")
	}

	qqPart, message, hasMessage := strings.Cut(payload, "|")
	qqPart = strings.TrimSpace(qqPart)
	if qqPart == "" {
		return 0, "", errors.New("QQ号不能为空")
	}

	userID, err := strconv.ParseInt(qqPart, 10, 64)
	if err != nil || userID <= 0 {
		return 0, "", errors.New("QQ号必须是大于0的数字")
	}
	if !hasMessage {
		return userID, "", nil
	}
	return userID, strings.TrimSpace(message), nil
}

func renderActionData(template string, ctx ActionContext) string {
	line := strings.TrimSpace(ctx.Line)
	if strings.TrimSpace(template) == "" {
		return line
	}

	rendered := template
	rendered = strings.ReplaceAll(rendered, "{{line}}", line)
	rendered = strings.ReplaceAll(rendered, "{{keyword}}", ctx.Keyword)
	rendered = strings.ReplaceAll(rendered, "{{time}}", ctx.Time.Format("2006-01-02 15:04:05"))
	rendered = strings.ReplaceAll(rendered, "{{group}}", strings.TrimSpace(ctx.Group))
	rendered = strings.ReplaceAll(rendered, "{{route}}", strings.TrimSpace(ctx.Route))
	return strings.TrimSpace(rendered)
}

func shouldTrigger(cacheKey string) bool {
	triggerMu.Lock()
	defer triggerMu.Unlock()

	now := time.Now()
	for key, triggerTime := range triggerMap {
		if now.Sub(triggerTime) > triggerTTL {
			delete(triggerMap, key)
		}
	}
	if lastTime, ok := triggerMap[cacheKey]; ok && now.Sub(lastTime) <= triggerTTL {
		return false
	}
	triggerMap[cacheKey] = now
	return true
}

func ExecuteAction(action models.LogAutomationAction, ctx ActionContext) (string, error) {
	// 整条监控规则在触发入口去重；模型配置直接读取数据库快照，绝不渲染日志模板。
	if action.Behavior == aiMonitorBehavior {
		return executeMonitorAction(ctx.Context, action)
	}
	option, ok := behaviorOptionMap[action.Behavior]
	if !ok {
		return "", errors.New("未找到对应行为: " + action.Behavior)
	}
	if action.Behavior == "run_managed_script" && strings.TrimSpace(action.Data) == "" { // 防止空昵称被通用模板逻辑替换成日志原文。
		return "", errors.New("凯瑟琳工坊脚本昵称不能为空") // 为历史规则或直接调用返回明确错误。
	} // 结束脚本管理行为空昵称保护。
	if action.Behavior == "run_managed_queue" && strings.TrimSpace(action.Data) == "" { // 防止空队列名称被通用模板逻辑替换成日志原文。
		return "", errors.New("工坊队列名称不能为空") // 为历史规则或直接调用返回明确错误。
	} // 结束脚本队列为空名称保护。
	if action.Behavior == "run_session_action" {
		if err := validateSessionActionData(action.Data); err != nil {
			return "", err
		}
	}
	if action.Behavior == "create_once_task_cron" {
		if err := validateCreateOnceTaskCronData(action.Data); err != nil {
			return "", err
		}
	}
	if action.Behavior == "keyboard_operation" {
		if err := validateKeyboardData(action.Data); err != nil {
			return "", err
		}
	}

	if action.Behavior == moongazerTodayArtifactsBehavior {
		// 今日胚子参数是 JSON，必须保持原文，避免日志模板渲染破坏结构。
		ctx.Payload = action.Data
	} else if action.Behavior == runRemoteManagedScriptBehavior || action.Behavior == runRemoteBGITaskBehavior {
		// 远程行为禁止模板渲染，保持保存时选定的固定节点及任务目标。
		ctx.Payload = action.Data
	} else {
		ctx.Payload = renderActionData(action.Data, ctx)
	}
	triggerScope := action.Behavior
	if isMoongazerBehavior(action.Behavior) || action.Behavior == moongazerTodayArtifactsBehavior {
		// 同一日志可能按编排先启动、关闭再启动，只对同一节点的重复命中去重。
		triggerScope = fmt.Sprintf("%s:%d", action.Behavior, action.ID)
	}
	cacheKey := triggerScope + "|" + ctx.Keyword + "|" + ctx.Payload
	if !shouldTrigger(cacheKey) {
		return "skipped_recently_triggered", nil
	}

	return option.Function(ctx)
}

// ensureKeywordsUnique 保持历史“关键词文本不能跨规则重复”的约束。
func ensureKeywordsUnique(keywords []ruleKeywordRequest, excludeRuleID uint) error {
	if len(keywords) == 0 {
		return nil
	}

	keywordTexts := make([]string, 0, len(keywords))
	for _, item := range keywords {
		keywordTexts = append(keywordTexts, item.Keyword)
	}
	var conflicting []models.LogAutomationKeyword
	query := models.DB.Where("keyword IN ?", keywordTexts)
	if excludeRuleID > 0 {
		query = query.Where("rule_id <> ?", excludeRuleID)
	}
	if err := query.Find(&conflicting).Error; err != nil {
		return err
	}
	if len(conflicting) == 0 {
		return nil
	}

	ruleIDs := make(map[uint]struct{})
	for _, kw := range conflicting {
		ruleIDs[kw.RuleID] = struct{}{}
	}

	var existingRules []models.LogAutomationRule
	if err := models.DB.Where("id IN ?", keysOf(ruleIDs)).Find(&existingRules).Error; err != nil {
		return err
	}
	existingRuleSet := make(map[uint]struct{}, len(existingRules))
	for _, r := range existingRules {
		existingRuleSet[r.ID] = struct{}{}
	}

	for _, kw := range conflicting {
		if _, ok := existingRuleSet[kw.RuleID]; !ok {
			models.DB.Delete(&kw)
		}
	}

	for _, kw := range conflicting {
		if _, ok := existingRuleSet[kw.RuleID]; ok {
			return errors.New("关键词不能重复（与其他规则冲突）")
		}
	}
	return nil
}

func keysOf(m map[uint]struct{}) []uint {
	keys := make([]uint, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func preloadRuleActions(tx *gorm.DB) *gorm.DB {
	return tx.Preload("Actions", func(db *gorm.DB) *gorm.DB {
		return db.Order("sort asc").Order("id asc")
	})
}

func GetBehaviorOptions(c *gin.Context) {
	c.JSON(http.StatusOK, behaviorOptions)
}

func ListRules(c *gin.Context) {
	var rules []models.LogAutomationRule
	if err := preloadRuleActions(models.DB).
		Preload("Keywords").
		Order("updated_at desc").
		Order("id desc").
		Find(&rules).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":  500,
			"error": "查询日志编排规则失败",
		})
		return
	}
	c.JSON(http.StatusOK, rules)
}

func CreateRule(c *gin.Context) {
	var req ruleUpsertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":  400,
			"error": "请求参数无效",
		})
		return
	}
	normalizeRuleRequest(&req)
	if err := validateRuleRequest(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":  400,
			"error": err.Error(),
		})
		return
	}
	if err := ensureKeywordsUnique(req.Keywords, 0); err != nil {
		statusCode := http.StatusInternalServerError
		if strings.Contains(err.Error(), "关键词不能重复") {
			statusCode = http.StatusBadRequest
		}
		c.JSON(statusCode, gin.H{
			"code":  statusCode,
			"error": err.Error(),
		})
		return
	}

	rule := models.LogAutomationRule{
		Enabled: req.Enabled,
	}

	for _, kw := range req.Keywords {
		rule.Keywords = append(rule.Keywords, models.LogAutomationKeyword{
			Keyword:   kw.Keyword,
			MatchMode: kw.MatchMode,
		})
	}

	// 新节点只接受本次提交的凭据，公开参数与密文随规则一并写入。
	actions, err := prepareRuleActions(0, req, nil)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "error": err.Error()})
		return
	}
	rule.Actions = actions
	if err := models.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&rule).Error; err != nil {
			return err
		}
		// GORM 创建记录会把 false 替换成列默认值 true，提交前恢复用户指定的停用状态。
		if !req.Enabled {
			return tx.Model(&rule).UpdateColumn("enabled", false).Error
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":  500,
			"error": "创建日志编排规则失败",
		})
		return
	}
	InitLogKey()

	var savedRule models.LogAutomationRule
	if err := preloadRuleActions(models.DB).Preload("Keywords").First(&savedRule, rule.ID).Error; err != nil {
		c.JSON(http.StatusCreated, gin.H{
			"msg": "创建成功",
			"id":  rule.ID,
		})
		return
	}

	c.JSON(http.StatusCreated, savedRule)
}

func UpdateRule(c *gin.Context) {
	var req ruleUpsertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":  400,
			"error": "请求参数无效",
		})
		return
	}
	normalizeRuleRequest(&req)
	if req.ID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":  400,
			"error": "缺少规则 ID",
		})
		return
	}
	if err := validateRuleRequest(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":  400,
			"error": err.Error(),
		})
		return
	}

	var existing models.LogAutomationRule
	if err := models.DB.Where("id = ?", req.ID).First(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"code":  404,
				"error": "规则不存在",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":  500,
			"error": "查询规则失败",
		})
		return
	}
	if err := ensureKeywordsUnique(req.Keywords, existing.ID); err != nil {
		statusCode := http.StatusInternalServerError
		if strings.Contains(err.Error(), "关键词不能重复") {
			statusCode = http.StatusBadRequest
		}
		c.JSON(statusCode, gin.H{
			"code":  statusCode,
			"error": err.Error(),
		})
		return
	}

	var actionErr error
	if err := models.DB.Transaction(func(tx *gorm.DB) error {
		// 先锁定当前 SQLite 写事务；并发删除若先完成，停止写入全部子节点。
		updated := tx.Model(&existing).Updates(map[string]interface{}{
			"enabled": req.Enabled,
		})
		if updated.Error != nil {
			return updated.Error
		}
		if updated.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}

		if err := tx.Where("rule_id = ?", existing.ID).Delete(&models.LogAutomationKeyword{}).Error; err != nil {
			return err
		}
		keywords := make([]models.LogAutomationKeyword, 0, len(req.Keywords))
		for _, kw := range req.Keywords {
			keywords = append(keywords, models.LogAutomationKeyword{
				RuleID:    existing.ID,
				Keyword:   kw.Keyword,
				MatchMode: kw.MatchMode,
			})
		}
		if len(keywords) > 0 {
			if err := tx.Create(&keywords).Error; err != nil {
				return err
			}
		}

		// 只在当前规则的事务内读取旧节点，顺序变化或其他规则的节点不能串用 Key。
		var previous []models.LogAutomationAction
		if err := tx.Where("rule_id = ?", existing.ID).Find(&previous).Error; err != nil {
			return err
		}
		actions, err := prepareRuleActions(existing.ID, req, previous)
		if err != nil {
			actionErr = err
			return err
		}
		if err := tx.Where("rule_id = ?", existing.ID).Delete(&models.LogAutomationAction{}).Error; err != nil {
			return err
		}
		if len(actions) > 0 {
			if err := tx.Create(&actions).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"code": 404, "error": "规则不存在"})
			return
		}
		// 参数或节点凭据校验失败时整条事务回滚，保留原有规则和密钥。
		if actionErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "error": actionErr.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":  500,
			"error": "更新日志编排规则失败",
		})
		return
	}
	reloadAfterRuleChange(existing.ID)

	var savedRule models.LogAutomationRule
	if err := preloadRuleActions(models.DB).Preload("Keywords").First(&savedRule, existing.ID).Error; err != nil {
		c.JSON(http.StatusOK, gin.H{
			"msg": "更新成功",
			"id":  existing.ID,
		})
		return
	}

	c.JSON(http.StatusOK, savedRule)
}

func DeleteRule(c *gin.Context) {
	id, err := strconv.Atoi(strings.TrimSpace(c.Query("id")))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":  400,
			"error": "无效的规则 ID",
		})
		return
	}

	var rule models.LogAutomationRule
	if err := models.DB.Where("id = ?", id).First(&rule).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"code":  404,
				"error": "规则不存在",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":  500,
			"error": "查询规则失败",
		})
		return
	}

	if err := models.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("rule_id = ?", rule.ID).Delete(&models.LogAutomationKeyword{}).Error; err != nil {
			return err
		}
		if err := tx.Where("rule_id = ?", rule.ID).Delete(&models.LogAutomationAction{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&rule).Error; err != nil {
			return err
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":  500,
			"error": "删除日志编排规则失败",
		})
		return
	}
	reloadAfterRuleChange(rule.ID)

	c.JSON(http.StatusOK, gin.H{
		"msg": "删除成功",
	})
}
