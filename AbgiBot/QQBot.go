package AbgiBot

import (
	"auto-bgi/Notice"
	"auto-bgi/autoLog"
	"auto-bgi/bgiStatus"
	"auto-bgi/config"
	"auto-bgi/genshin/moongazer"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

var registerQQBotHandlerOnce sync.Once

// InitQQBot 初始化腾讯官方 QQ 机器人，并注册 ABGI 命令处理器。
// 官方机器人使用 UserOpenID/GroupOpenID，和 OneBot 的 QQ 号、群号配置相互独立。
func InitQQBot() error {
	qqConfig := config.Cfg.Notice.QQBot
	// 先注册处理器，再建立 Gateway，避免连接成功后首条消息到达时处理器尚未就绪。
	registerQQBotHandlerOnce.Do(func() {
		Notice.RegisterQQBotHandler(handleQQBotCommand)
	})
	if err := Notice.InitQQBot(Notice.QQBotConfig{
		AppID:        qqConfig.AppID,
		AppSecret:    qqConfig.AppSecret,
		ClientSecret: qqConfig.ClientSecret,
		UserOpenID:   qqConfig.UserOpenID,
		GroupOpenID:  qqConfig.GroupOpenID,
		GatewayURL:   qqConfig.GatewayURL,
		APIBase:      qqConfig.APIBase,
		Intents:      qqConfig.Intents,
	}); err != nil {
		return err
	}
	if err := Notice.InitYunzaiBridge(config.Cfg.Yunzai, config.Cfg.CommandBot.QQBot, qqConfig.AppID); err != nil {
		return err
	}

	if qqConfig.AppID != "" && config.Cfg.CommandBot.QQBot {
		// 菜单同步走网络请求，放后台执行，失败不影响机器人启动。
		go func() {
			if err := Notice.UpdateQQMenu(qqBotMenuItems()); err != nil {
				autoLog.Sugar.Warnf("同步官方 QQ 自定义菜单失败: %v", err)
			} else {
				autoLog.Sugar.Infof("官方 QQ 自定义菜单同步成功")
			}
		}()
	}

	return nil
}

// SyncQQBotMenu 将当前配置中的官方 QQ 自定义菜单立即覆盖到 QQ 平台。
// 配置页面保存后调用此函数，避免必须重启 ABGI 才能看到菜单名称变化。
func SyncQQBotMenu() error {
	qqConfig := config.Cfg.Notice.QQBot
	if strings.TrimSpace(qqConfig.AppID) == "" || !config.Cfg.CommandBot.QQBot {
		return nil
	}
	if err := Notice.UpdateQQMenu(qqBotMenuItems()); err != nil {
		// 保存配置时可能恰好早于后台 QQBot 初始化，补一次初始化让菜单仍能完成同步。
		if !errors.Is(err, Notice.ErrQQBotNotInitialized) {
			return err
		}
		if err := InitQQBot(); err != nil {
			return err
		}
	}
	return nil
}

// qqBotMenuItems 返回私聊底部自定义菜单。
// send_message 只会把命令填入输入框，用户点发送即可执行。
// 官方限制：一级最多 10 项、名称 ≤10 字符（汉字算 2）；二级最多 5 项、名称 ≤14 字符。
func qqBotMenuItems() []Notice.QQBotMenuItem {
	cmd := func(name, text string) Notice.QQBotMenuItem {
		return Notice.QQBotMenuItem{Name: name, Type: "send_message", SendMessage: text}
	}
	folder := func(name string, subs ...Notice.QQBotMenuItem) Notice.QQBotMenuItem {
		return Notice.QQBotMenuItem{Name: name, Type: "menu", SubMenuItems: subs}
	}
	items := []Notice.QQBotMenuItem{
		// “我的”固定放在最前面，方便用户优先访问自己的快捷命令。
		folder("我的", customQQBotMenuItems(cmd)...),
		// 状态菜单保留运行情况、背包关注、截图、每日汇报和今日收益札记。
		folder("状态", cmd("情况", "情况"), cmd("背包关注", "背包关注"), cmd("截图", "截图"), cmd("每日汇报", "每日汇报"), cmd(todayMoraleReportCommand, todayMoraleReportCommand)),
		// 任务菜单提供默认账号的望月查询入口。
		folder("任务", cmd("一条龙列表", "一条龙列表"), cmd("米游社签到", "米游社签到"), cmd("批量更新脚本", "批量更新脚本"), cmd("望月", "望月")),
		folder("电脑", cmd("电脑性能", "电脑性能"), cmd("关闭原神", "关闭原神"), cmd("关闭bgi", "关闭bgi")),
		// 录屏和电源固定放在最后，电源操作独立分组以满足每个二级菜单五项的限制。
		folder("录屏", cmd("开始录屏", "开始录屏"), cmd("停止录屏", "停止录屏")),
		folder("电源", cmd("电脑关机", "电脑关机"), cmd("取消关机", "取消关机"), cmd("电脑重启", "电脑重启")),
	}
	return items
}

// customQQBotMenuItems 读取配置中的自定义命令，并限制在官方 QQ 二级菜单允许的数量以内。
func customQQBotMenuItems(cmd func(string, string) Notice.QQBotMenuItem) []Notice.QQBotMenuItem {
	customItems := make([]Notice.QQBotMenuItem, 0, config.QQBotCustomMenuLimit)
	for _, customMenu := range config.Cfg.Notice.QQBot.CustomMenus {
		if len(customItems) >= config.QQBotCustomMenuLimit {
			break
		}
		name := strings.TrimSpace(customMenu.Name)
		command := strings.TrimSpace(customMenu.Command)
		if name == "" || command == "" {
			continue
		}
		customItems = append(customItems, cmd(name, command))
	}
	if len(customItems) == 0 {
		// 没有配置自定义命令时仍保留“我的”，让用户能看到该入口的用途。
		customItems = append(customItems, cmd("暂无菜单", "暂无自定义菜单"))
	}
	return customItems
}

// handleQQBotCommand 将官方 QQ 消息转换为现有 BotCommand，并回复原消息来源。
func handleQQBotCommand(event *Notice.QQBotEvent) {
	if event == nil {
		return
	}
	content := trimQQBotMention(event.Content)
	if Notice.YunzaiShouldForward(content) {
		if err := Notice.ForwardQQBotEvent(event, content); err != nil {
			autoLog.Sugar.Errorf("转发官方 QQ 消息到云崽失败: %v", err)
		}
		return
	}
	command := normalizeBotCommand(content)
	if command == "" || !isBotCommandText(command) {
		return
	}
	targetType, targetID, ok := qqBotCommandTarget(event)
	if !ok {
		autoLog.Sugar.Errorf("官方 QQ 机器人指令缺少回复目标")
		return
	}

	// 首次配置时 UserOpenID 还是空的，允许用此命令直接回显事件中的 OpenID。
	// 该命令不依赖“命令机器人”开关，避免用户无法完成首次绑定。
	if isQQBotOpenIDCommand(command) {
		response := qqBotOpenIDResponse(event)
		if err := Notice.ReplyQQText(event, response); err != nil {
			autoLog.Sugar.Errorf("官方 QQ 机器人 OpenID 回复失败: %v", err)
		}
		return
	}
	if !config.Cfg.CommandBot.QQBot {
		if err := Notice.ReplyQQText(event, "官方 QQ 命令机器人尚未启用，请在 ABGI 配置中勾选“启用官方 QQ 机器人”并重启。首次绑定可发送 获取OpenID。"); err != nil {
			autoLog.Sugar.Errorf("官方 QQ 机器人未启用提示发送失败: %v", err)
		}
		return
	}
	//if err := Notice.ReplyQQText(event, "指令已接收"); err != nil {
	//	autoLog.Sugar.Errorf("官方 QQ 机器人指令回复失败: %v", err)
	//	return
	//}
	go func() {
		var sendErr error
		if command == "每日汇报" {
			// 手动汇报始终回复指令来源，不依赖默认通知渠道和配置中的接收目标。
			sendErr = sendQQBotDailyReport(targetType, targetID)
		} else if target, matched := moongazerTarget(command); matched {
			// 仅即时查询使用 Markdown，失败提示以纯文本回复原会话。
			md, err := queryMoongazer(target, moongazer.BuildBotReportMarkdown)
			if err != nil {
				sendErr = Notice.SendQQTextTo(targetType, targetID, md)
			} else {
				sendErr = Notice.SendQQMarkdownTextTo(targetType, targetID, md)
			}
		} else if command == "汇总" && config.Cfg.Notice.Type == "QQBot" {
			// QQBot 汇总命令使用专用 Markdown，直接发送到指令来源并绕过普通通知模板。
			sendErr = Notice.SendQQMarkdownTextTo(targetType, targetID, bgiStatus.BuildQQBotGroupSummary(time.Now()))
		} else {
			response := BotCommand(command)                                        // 执行命令并触发截图等实际动作。
			if command == "截图" || todayMoraleReportResponseOK(command, response) { // 图片命令成功后不再发送重复文字。
				return // 确保 QQ 机器人对截图指令只发送图片。
			}
			if command == "情况" {
				// “情况”使用结构化运行状态上下文，避免把状态字段拼进日志后再解析。
				templateContext := Notice.BuildNoticeTemplateContext("💗", time.Now())
				sendErr = Notice.SendQQTemplateTo(targetType, targetID, response, templateContext)
			} else {
				// 其他 QQ 指令继续使用原来的时间前缀文字回复。
				sendErr = Notice.SendQQTextTo(targetType, targetID, Notice.FormatNoticeText(response))
			}
		}
		if sendErr != nil {
			autoLog.Sugar.Errorf("官方 QQ 机器人指令结果发送失败: %v", sendErr)
		}
	}()
}

// sendQQBotDailyReport 复用定时任务的 Markdown 汇报，按顺序发送且不追加重复成功提示。
func sendQQBotDailyReport(targetType, targetID string) error {
	messages := bgiStatus.BuildQQBotDailyReportMessages(time.Now())
	for index, message := range messages {
		if err := Notice.SendQQMarkdownTextTo(targetType, targetID, message); err != nil {
			// 保留失败段号，方便从机器人日志定位未完成的汇报。
			return fmt.Errorf("每日汇报第%d段发送失败: %w", index+1, err)
		}
		if index < len(messages)-1 {
			// 与定时汇报保持相同发送间隔，避免连续分段请求过快。
			time.Sleep(time.Second)
		}
	}
	return nil
}

// isQQBotOpenIDCommand 判断是否为首次绑定所需的 OpenID 查询命令。
func isQQBotOpenIDCommand(command string) bool {
	normalized := strings.ToLower(strings.NewReplacer(" ", "", "\t", "", "_", "").Replace(strings.TrimSpace(command)))
	switch normalized {
	case "openid", "获取openid", "我的openid", "获取用户openid":
		return true
	default:
		return false
	}
}

// qqBotOpenIDResponse 返回当前私聊用户或群成员的官方 OpenID。
func qqBotOpenIDResponse(event *Notice.QQBotEvent) string {
	if event == nil {
		return "未收到有效的 QQ 消息事件。"
	}
	userOpenID := strings.TrimSpace(event.UserOpenID)
	groupOpenID := strings.TrimSpace(event.GroupOpenID)
	if userOpenID == "" && groupOpenID == "" {
		return "当前消息没有可用的 User OpenID 或 Group OpenID，请检查 QQ 开放平台的事件订阅权限。"
	}
	parts := make([]string, 0, 2)
	if userOpenID != "" {
		parts = append(parts, fmt.Sprintf("你的 User OpenID 是：%s", userOpenID))
	}
	if groupOpenID != "" {
		parts = append(parts, fmt.Sprintf("当前群 Group OpenID 是：%s", groupOpenID))
	}
	return strings.Join(parts, "\n")
}

// trimQQBotMention 去除群聊消息中位于命令前面的机器人 @ 标记。
func trimQQBotMention(content string) string {
	content = strings.TrimSpace(content)
	for strings.HasPrefix(content, "<@") {
		end := strings.IndexByte(content, '>')
		if end < 0 {
			break
		}
		content = strings.TrimSpace(content[end+1:])
	}
	return content
}

// qqBotCommandTarget 返回命令结果的主动发送目标。
func qqBotCommandTarget(event *Notice.QQBotEvent) (string, string, bool) {
	if groupID := strings.TrimSpace(event.GroupOpenID); groupID != "" {
		return Notice.QQBotTargetGroup, groupID, true
	}
	if userID := strings.TrimSpace(event.UserOpenID); userID != "" {
		return Notice.QQBotTargetUser, userID, true
	}
	return "", "", false
}
