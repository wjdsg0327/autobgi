package AbgiBot

import (
	"auto-bgi/MysSignIn"
	"auto-bgi/Notice"
	"auto-bgi/OneLong"
	"auto-bgi/OneRemote"
	"auto-bgi/ScriptManagement" // 复用脚本管理的昵称启动能力。
	"auto-bgi/abgiAi"
	"auto-bgi/abgiObs"
	"auto-bgi/abgiSSE"
	"auto-bgi/autoLog"
	"auto-bgi/bgiStatus"
	"auto-bgi/config"
	"auto-bgi/control"
	"auto-bgi/genshin/maintenance"
	"auto-bgi/genshin/moongazer"
	"auto-bgi/models"
	"auto-bgi/task"
	"auto-bgi/warehouse"
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"time"
	"unicode"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

var bot *tgbotapi.BotAPI

func init() {
	Notice.RegisterOneBotHandler(func(event *Notice.OneBotEvent) {
		command := normalizeBotCommand(event.RawMessage)
		if command == "" || !isBotCommandText(command) {
			return
		}
		command = strings.TrimSpace(command)
		response := BotCommand(command)
		if todayMoraleReportResponseOK(command, response) {
			return
		}
		if err := Notice.OneBotReplyText(event, response); err != nil {
			autoLog.Sugar.Errorf("OneBot 指令回复失败: %v", err)
		}
	})
}

// normalizeBotCommand 清理机器人消息中的可选前缀，兼容旧命令格式。
// 新格式直接发送“情况”“获取OpenID”等命令即可。
func normalizeBotCommand(content string) string {
	content = strings.TrimSpace(content)
	// OneBot 群消息可能把 @机器人 编码为 CQ at 消息段，先移除前置消息段。
	for strings.HasPrefix(content, "[CQ:at,") {
		end := strings.IndexByte(content, ']')
		if end < 0 {
			break
		}
		content = strings.TrimSpace(content[end+1:])
	}
	for _, prefix := range []string{"abgi", "bgi"} {
		if len(content) >= len(prefix) && strings.EqualFold(content[:len(prefix)], prefix) {
			return strings.TrimSpace(content[len(prefix):])
		}
	}
	return content
}

// isBotCommandText 判断文本是否属于 ABGI 支持的命令，避免 OneBot 响应普通聊天消息。
func isBotCommandText(command string) bool { // 共用普通命令注册表，并让延时输入错误也能得到回复。
	command = strings.TrimSpace(command)                                     // 与各机器人入口统一首尾空白处理。
	if isQQBotOpenIDCommand(command) || isImmediateBotCommandText(command) { // QQ 上下文命令仍由原入口处理，普通命令由共用注册表识别。
		return true // 接受现有机器人支持的直接命令。
	} // 结束直接命令识别。
	_, matched, _ := parseDelayedBotCommand(command) // 同时识别有效延时命令和需要提示格式错误的输入。
	return matched                                   // 无关聊天不会进入统一命令处理。
} // 结束机器人命令白名单检查。

var oneLong OneLong.OneLong

// 初始化机器人（带代理）
// InitTG 函数用于初始化 Telegram Bot
// 参数:
//   - token: Telegram Bot 的 API token
//   - proxy: 代理服务器地址，可以为空
//
// 返回值:
//   - error: 初始化过程中出现的错误
func InitTG(token, proxy string) error {
	// 如果 token 为空，则跳过初始化
	if token == "" {
		return nil // 允许空 token，跳过初始化
	}
	var client *http.Client
	// 如果提供了代理地址，则创建带有代理的 HTTP 客户端
	if proxy != "" {
		pu, err := url.Parse(proxy)
		if err != nil {
			return err
		}
		client = &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(pu)}}
	} else {
		// 否则使用默认的 HTTP 客户端
		client = http.DefaultClient
	}
	var err error
	// 使用提供的 token 和 HTTP 客户端创建 Bot API 实例
	bot, err = tgbotapi.NewBotAPIWithClient(token, tgbotapi.APIEndpoint, client)
	if err != nil {
		fmt.Println("TG配置错误", err)
		return err
	}

	// 配置更新方式：偏移量为0，超时为60秒
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60
	// 开始接收更新
	updates := bot.GetUpdatesChan(u)
	go func() {
		for update := range updates {
			fmt.Println("=========", update.Message.Text)
			//先回复指令发送成功
			// 回复消息
			//msg2 := tgbotapi.NewMessage(update.Message.Chat.ID, Notice.FormatNoticeText("指令已接收"))
			//_, err := bot.Send(msg2)
			//if err != nil {
			//	return
			//}

			command := normalizeBotCommand(update.Message.Text) // 统一清理 Telegram 消息中的命令前缀。
			Message := BotCommand(command)                      // 执行命令并触发截图等实际动作。
			fmt.Println(Message)
			if command == "截图" || todayMoraleReportResponseOK(command, Message) { // 图片命令成功后不再回复重复文字。
				continue // 确保 Telegram 对截图指令只发送图片。
			}

			// 回复消息
			msg := tgbotapi.NewMessage(update.Message.Chat.ID, Notice.FormatNoticeText(Message))

			_, err = bot.Send(msg)
			if err != nil {
				return
			}

		}
	}()

	log.Printf("[TG] bot authorized: @%s", bot.Self.UserName)
	return nil
}

var OneLongService OneLong.OneLong

var zzzOneDragonStarter func() (string, error) // 保存由 ZZZ 集成层在机器人启动前注册的受管启动入口。

func RegisterZZZOneDragonStarter(start func() (string, error)) { // 接收 ZZZ 集成层的启动能力，避免机器人反向依赖定时任务包。
	zzzOneDragonStarter = start // 初始化阶段完成注册后，所有机器人共用同一个启动入口。
} // 结束 ZZZ 启动入口注册。

var botDelayedScheduler = delayedBotScheduler{ // 所有机器人入口共用同一个内存调度器，串行处理新增延时任务的启停动作。
	now:       time.Now,                   // 按本机当前时间计算任务执行时刻。
	afterFunc: time.AfterFunc,             // 使用只触发一次的内存计时器。
	execute:   executeImmediateBotCommand, // 到点直接执行普通命令，不重新进入延时解析。
	report:    reportDelayedBotCommand,    // 通过现有日志和通知渠道报告结果。
} // 结束生产环境调度器装配。

func BotCommand(command string) string { // 统一处理即时命令和严格格式的一次性延时命令。
	command = strings.TrimSpace(command)                                   // 只去除整条消息的首尾空白。
	if response, handled := botDelayedScheduler.handle(command); handled { // 必须先拦截有效或错误的延时输入，防止误触发即时动作。
		return response // 立即回复任务创建结果或格式错误。
	} // 结束延时命令分发。
	result, _ := executeImmediateBotCommand(command) // 普通命令沿用字符串回复接口，错误信息包含在结果中。
	return result                                    // 将即时执行结果回复原消息来源。
} // 结束公开机器人命令入口。

func fixedBotCommandHandlers() map[string]func() string { // 构造普通固定命令注册表，仅在调用处理函数时才执行动作。
	return map[string]func() string{ // 命令识别和执行共用同一份无参数命令注册表。
		"更新原神":   func() string { return startGenshinUpdateTask(false) },
		"预下载原神":  func() string { return startGenshinUpdateTask(true) },
		"原神下载进度": queryGenshinUpdateStatus,
		"原神更新进度": queryGenshinUpdateStatus,
		"联机上线": func() string {
			abgiSSE.OnStart()
			return "上线成功"
		},
		"联机下线": func() string {
			abgiSSE.Close()
			return "下线成功"
		},
		"情况": func() string {
			info := bgiStatus.GetStatusInfoSnapshot()
			return fmt.Sprintf("⚠通知：💗\n配置组：%s\n路线：%s💗\n%s", info.Group, info.MapTrackingLine, info.Timestamp)
		},
		"背包关注": func() string {
			// 读取当前登录用户在背包统计页面保存的关注材料。
			return bgiStatus.BuildBagFocusedMaterials(time.Now())
		},
		"截图": func() string {
			Notice.SendScreenshot()
			return "发送成功"
		},
		todayMoraleReportCommand: func() string {
			response, _ := runTodayMoraleReport()
			return response
		},
		"开始录屏": func() string {
			err := abgiObs.StartRecording()
			if err != nil {
				return fmt.Sprintf("启动失败：%v", err.Error())
			}
			return "录屏成功"
		},
		"停止录屏": func() string {
			info := bgiStatus.GetStatusInfoSnapshot()
			_, err := abgiObs.StopRecording(info.Group)
			if err != nil {
				return fmt.Sprintf("停止失败：%v", err.Error())
			}
			return "停止成功"
		},
		"批量更新脚本": func() string {
			// 保留机器人命令文本，底层改用新脚本屋并返回结构化摘要。
			summary, err := warehouse.BatchUpdateNewScriptHouseScripts()
			if err != nil {
				autoLog.Sugar.Errorf("批量更新脚本失败: %v", err)
				return "批量更新脚本失败：" + err.Error()
			}
			autoLog.Sugar.Infof("批量更新脚本完成: %s", summary.SummaryText())
			return summary.SummaryText()
		},
		"关闭原神": func() string {
			control.CloseYuanShen()
			return "关闭成功"
		},
		"关闭bgi": func() string { // 共用现有关闭操作，准确表述无错误返回值的调用结果。
			control.CloseSoftware() // 关闭实现自行记录错误，当前接口无法验证关闭是否成功。
			return "已执行关闭 BGI 操作"   // 立即执行和延时执行使用相同的准确回复。
		}, // 结束关闭命令处理。
		"电脑关机": func() string {
			release, permitErr := maintenance.AcquirePowerAction()
			if permitErr != nil {
				return permitErr.Error()
			}
			defer release()

			// Windows 关机命令：立即关机
			cmd := exec.Command("shutdown", "/s", "/t", "60")

			err := maintenance.SchedulePowerAction(cmd.Run)
			if err != nil {
				return "💗关机失败💗"
			} else {
				return "💗60秒之后，电脑将会关机💗"
			}
		},
		"取消关机": func() string {
			// Windows 取消关机命令
			cmd := exec.Command("shutdown", "/a")
			err := maintenance.CancelPowerAction(cmd.Run)
			if err != nil {
				return "💗取消关机失败💗"
			}
			return "💗取消关机成功💗"
		},
		"电脑重启": func() string {
			release, permitErr := maintenance.AcquirePowerAction()
			if permitErr != nil {
				return permitErr.Error()
			}
			defer release()

			// Windows 重启命令，/t 0 表示立即执行
			cmd := exec.Command("shutdown", "/r", "/t", "10")
			err := maintenance.SchedulePowerAction(cmd.Run)
			if err != nil {
				return "💗重启失败💗"
			}
			return "💗重启成功💗"
		},
		"一条龙列表": func() string {
			oneLongInfo := OneLongService.OneLongAllName()
			res := "一条龙列表："
			res += "\n"
			for _, s := range oneLongInfo {
				res += s
				res += "\n"
			}
			return res
		},
		"米游社签到": func() string {
			batchID, err := MysSignIn.StartAll("bot")
			if err != nil {
				return "签到任务启动失败：" + err.Error()
			}
			return "签到任务已启动：" + batchID
		},
		"电脑性能": func() string {
			performance, _ := OneRemote.GetSystemPerformance()

			return performance.MemoryUsage + "\n" + performance.CPUUsage + "\n" + performance.GPUUsage
		},
		"检查更新": func() string {
			// 机器人与网页、托盘读取同一仓库，避免切换后仍提示旧渠道的版本。
			versionInfo, err := bgiStatus.GetBgiUpdateInfo()
			if err != nil || strings.TrimSpace(versionInfo.Version) == "" {
				if err != nil {
					autoLog.Sugar.Error(err.Error())
				}
				return "获取版本失败"
			}
			// 保留原有相同版本不安装的规则，跨仓库也使用同一版本比较方法。
			if !bgiStatus.HasNewerBGIVersion(config.BgiCfg.RunForVersion, versionInfo.Version) {
				return "已经是最新版"
			}
			return "bgi有更新：" + versionInfo.Version
		},
		"停止bgi": func() string {
			return pressBgiHotkey("停止bgi", config.BgiCfg.HotKeyConfig.BgiEnabledHotkey)
		},
		"暂停bgi": func() string {
			return pressBgiHotkey("暂停bgi", config.BgiCfg.HotKeyConfig.SuspendHotkey)
		},
		"汇总": func() string {
			BuildDailyReportGroups := bgiStatus.BuildDailyReportGroups(time.Now())
			return BuildDailyReportGroups
		},
		"每日汇报": func() string {
			// 通用命令和延时命令复用定时汇报，官方 QQ 即时指令由原消息来源专门发送。
			bgiStatus.SendDailyReport()
			return "每日汇报已发送"
		},
		"帮助": func() string {
			cmd := "联机上线"
			cmd += "\n更新原神\n预下载原神\n原神下载进度\n原神更新进度"
			cmd += "\n"
			cmd += "联机下线"
			cmd += "\n"
			cmd += "情况"
			cmd += "\n"
			cmd += "背包关注"
			cmd += "\n望月\n望月 UID/昵称" // 默认查询或指定账号。
			cmd += "\n"
			cmd += "截图"
			cmd += "\n"
			cmd += todayMoraleReportCommand
			cmd += "\n"
			cmd += "开始录屏"
			cmd += "\n"
			cmd += "停止录屏"
			cmd += "\n"
			cmd += "批量更新脚本"
			cmd += "\n"
			cmd += "关闭原神"
			cmd += "\n"
			cmd += "关闭bgi"
			cmd += "\n"
			cmd += "电脑关机"
			cmd += "\n"
			cmd += "取消关机"
			cmd += "\n"
			cmd += "电脑重启"
			cmd += "\n"
			cmd += "启动一条龙xxx"
			cmd += "\n启动zzz一条龙" // 告知用户可用已保存的 ZZZ 默认选项启动官方一条龙。
			cmd += "\n"
			cmd += "启动配置组xxx xxx"
			cmd += "\n"
			cmd += "一条龙列表"
			cmd += "\n"
			cmd += "米游社签到"
			cmd += "\n"
			cmd += "电脑性能"
			cmd += "\n"
			cmd += "检查更新"
			cmd += "\n"
			cmd += "执行自定义脚本xxxx"
			cmd += "\n"
			cmd += "脚本+昵称"
			cmd += "\n"
			cmd += "停止bgi"
			cmd += "\n"
			cmd += "暂停bgi"
			cmd += "\n"
			cmd += "启动rdp用户xxx"
			cmd += "\n"
			cmd += "注销rdp用户xxx"
			cmd += "\n"
			cmd += "汇总"
			cmd += "\n每日汇报"                            // 展示与定时任务同名的完整日报指令。
			cmd += "\n延时命令：正整数-Bot命令（例子：10-启动一条龙默认配置）" // 展示统一的严格延时格式。
			return cmd
		},
	}
} // 结束固定命令注册表。

// 望月只接受独立命令或空白分隔的参数，保留昵称内部的空格和连字符。
func moongazerTarget(command string) (string, bool) {
	rest, ok := strings.CutPrefix(command, "望月")
	if !ok || (rest != "" && strings.IndexFunc(rest, unicode.IsSpace) != 0) {
		return "", false
	}
	return strings.TrimSpace(rest), true
}

// 复用网页端配置库，查询失败时同时提供聊天回复和延时任务所需的错误。
func queryMoongazer(target string, build func(context.Context, *sql.DB, string) (string, error)) (string, error) {
	if models.DB == nil {
		err := fmt.Errorf("配置数据库尚未初始化")
		return "望月查询失败：" + err.Error(), err
	}
	db, err := models.DB.DB()
	if err != nil {
		return "望月查询失败：无法连接配置数据库", err
	}
	// 由望月模块选择账号并生成指定渠道的报告。
	report, err := build(context.Background(), db, target)
	if err != nil {
		return "望月查询失败：" + err.Error(), err
	}
	return report, nil
}

func parameterizedBotCommandHandlers() map[string]func(string) (string, error) { // 共用带参数命令的识别和执行规则，参数只去掉首个命令前缀。
	return map[string]func(string) (string, error){ // 注册现有带参数的普通命令。
		"望月": func(parameter string) (string, error) { // 普通渠道和延时任务使用纯文本报告。
			return queryMoongazer(parameter, moongazer.BuildBotReportText)
		},
		"启动zzz一条龙": func(parameter string) (string, error) { // 使用可返回错误的处理器，供即时和延时命令共用。
			if strings.TrimSpace(parameter) != "" { // 该命令只读取模块已保存的默认运行选项。
				err := fmt.Errorf("该命令不接受参数，请在绝区零一条龙页面保存默认运行选项") // 明确说明账号与关闭游戏选项的配置位置。
				return "启动ZZZ一条龙失败：" + err.Error(), err          // 将参数错误同步返回给聊天回复和延时通知。
			} // 结束附加参数检查。
			if zzzOneDragonStarter == nil { // 在模块尚未注册时拒绝启动请求。
				err := fmt.Errorf("ZZZ 一条龙模块尚未初始化")     // 给出可诊断的模块状态。
				return "启动ZZZ一条龙失败：" + err.Error(), err // 避免空回调导致机器人协程异常。
			} // 结束启动入口检查。
			runID, err := zzzOneDragonStarter() // 通过统一服务执行安装、权限、冲突和运行记录检查。
			if err != nil {                     // 启动器或状态持久化失败时保留原始原因。
				return fmt.Sprintf("启动ZZZ一条龙失败：%v", err), err // 将真实错误传给即时回复和延时任务结果。
			} // 结束启动错误处理。
			return fmt.Sprintf("ZZZ一条龙已启动，等待流程结果\n运行编号：%s", runID), nil // 仅确认受管进程启动，不误报任务完成。
		}, // 结束 ZZZ 一条龙命令注册。
		"老王": func(parameter string) (string, error) { // 保留原有 AI 对话命令及完整文本。
			conversation, err := abgiAi.Conversation("老王" + parameter) // 还原普通命令文本，不拆分参数中的连字符。
			if err != nil {                                            // 保留原有失败回复并传递错误级别。
				return "老王不想回答你", err // 让即时回复与延时通知使用同一结果。
			} // 结束对话错误处理。
			return conversation, nil // 原样返回对话结果。
		}, // 结束对话命令注册。
		"启动rdp用户": func(parameter string) (string, error) { // 复用原有 RDP 用户启动规则。
			reference := strings.TrimSpace(parameter) // 按原规则去除用户名首尾空白。
			if reference == "" {                      // 在调用启动服务之前拒绝空引用。
				err := fmt.Errorf("用户名或档案不能为空")        // 保留原参数错误说明。
				return "启动RDP用户失败：" + err.Error(), err // 同时返回用户回复和错误信息。
			} // 结束用户名校验。
			if err := OneRemote.StartRDPProfile(reference); err != nil { // 调用现有档案启动服务。
				return fmt.Sprintf("启动RDP用户失败：%v", err), err // 原样反馈底层启动原因。
			} // 结束启动结果检查。
			return fmt.Sprintf("RDP用户%s启动成功", reference), nil // 返回原有成功回复。
		}, // 结束 RDP 启动命令注册。
		"注销rdp用户": func(parameter string) (string, error) { // 复用原有 RDP 用户注销规则。
			reference := strings.TrimSpace(parameter) // 按原规则去除用户名首尾空白。
			if reference == "" {                      // 空引用不能触发注销操作。
				err := fmt.Errorf("用户名或档案不能为空")        // 保留原参数错误说明。
				return "注销RDP用户失败：" + err.Error(), err // 返回可用于即时回复和通知的失败信息。
			} // 结束用户名校验。
			if err := OneRemote.LogoffRDPProfile(reference); err != nil { // 调用现有档案注销服务。
				return fmt.Sprintf("注销RDP用户失败：%v", err), err // 保留底层注销错误。
			} // 结束注销结果检查。
			return fmt.Sprintf("RDP用户%s注销成功", reference), nil // 返回原有成功回复。
		}, // 结束 RDP 注销命令注册。
		"启动一条龙": func(parameter string) (string, error) { // 即时与延时统一使用完整的一条龙名称。
			if strings.TrimSpace(parameter) == "" { // 启动前拒绝缺失的一条龙名称。
				err := fmt.Errorf("一条龙名称不能为空")       // 构造明确的参数错误。
				return "启动一条龙失败：" + err.Error(), err // 不允许空名称触发启停操作。
			} // 结束名称检查。
			if err := oneLong.StartOneLong(parameter); err != nil { // 保留底层启动检查及其错误，不误报成功。
				return fmt.Sprintf("启动一条龙失败：%v", err), err // 将实际启动原因交给回复和通知。
			} // 结束启动结果检查。
			return "启动一条龙成功", nil // 仅表示启动完成，不表示整套流程已结束。
		}, // 结束一条龙命令注册。
		"启动配置组": func(parameter string) (string, error) { // 沿用普通配置组命令的空格分隔规则。
			if strings.TrimSpace(parameter) == "" { // 启动前拒绝完全缺失的配置组参数。
				err := fmt.Errorf("配置组名称不能为空")    // 构造参数错误，避免无目标启停。
				return "启动失败：" + err.Error(), err // 即时执行与延时执行返回相同失败内容。
			} // 结束配置组参数检查。
			groups := strings.Split(parameter, " ")          // 仅按原来的空格拆分，连字符是组名的一部分。
			if err := task.StartGroups(groups); err != nil { // 将配置组顺序完整交给现有启动实现。
				return fmt.Sprintf("启动失败：%v", err), err // 保留原有错误回复和底层原因。
			} // 结束配置组启动检查。
			return "启动配置组成功", nil // 返回原有成功回复。
		}, // 结束配置组命令注册。
		"订阅脚本": func(parameter string) (string, error) { // 沿用新脚本屋的订阅安装流程。
			script, err := warehouse.InstallNewScriptHouseScript(strings.TrimSpace(parameter)) // 按原规则清理首尾空白并保留脚本名称。
			if err != nil {                                                                    // 订阅失败时保留底层错误。
				return fmt.Sprintf("订阅失败：%v", err), err // 同时返回原有失败文字和错误级别。
			} // 结束订阅结果检查。
			return script, nil // 原样返回安装结果。
		}, // 结束订阅脚本命令注册。
		"执行自定义脚本": func(parameter string) (string, error) { // 保留脚本路径中的空格和全部连字符。
			task.CallBat(parameter)                   // 继续使用原有脚本执行服务。
			return "执行自定义脚本" + parameter + "：成功", nil // 保留现有无错误返回接口的回复行为。
		}, // 结束自定义脚本命令注册。
		"脚本": func(parameter string) (string, error) { // 按昵称启动脚本管理中的后台脚本。
			nickname := strings.TrimSpace(parameter)                        // 清理命令前缀后的昵称空白。
			nickname = strings.TrimSpace(strings.TrimPrefix(nickname, "+")) // 兼容脚本+昵称写法并去除可选加号。
			if nickname == "" {                                             // 空昵称不能触发任何脚本。
				err := fmt.Errorf("脚本昵称不能为空")       // 构造明确的命令参数错误。
				return "启动脚本失败：" + err.Error(), err // 返回即时和延时都能使用的错误。
			} // 结束空昵称检查。
			item, err := ScriptManagement.StartByNickname(nickname) // 通过统一脚本服务异步启动目标脚本。
			if err != nil {                                         // 数据库、路径或进程创建失败时返回错误。
				return fmt.Sprintf("启动脚本失败：%v", err), err // 将真实启动原因反馈给机器人。
			} // 结束脚本启动错误处理。
			return fmt.Sprintf("脚本[%s]已启动", item.Nickname), nil // 只确认进程已受理，不等待脚本结束。
		}, // 结束脚本昵称命令注册。
	} // 结束带参数命令注册表。
} // 结束带参数命令处理器构造。

func resolveImmediateBotCommand(command string) (func() (string, error), bool) { // 只解析普通命令并生成处理函数，识别阶段不会执行任何动作。
	if handler, exists := fixedBotCommandHandlers()[command]; exists { // 从实际执行注册表匹配固定命令，包括电脑重启。
		return func() (string, error) { return handler(), nil }, true // 保留固定命令已有的结果文字。
	} // 结束固定命令匹配。
	for prefix, handler := range parameterizedBotCommandHandlers() { // 从同一注册表匹配全部带参数命令。
		if len(command) >= len(prefix) && strings.EqualFold(command[:len(prefix)], prefix) { // 仅接受开头匹配，阻止错误延时格式中的命令片段被执行。
			parameter := command[len(prefix):] // 只去掉首个前缀，保留其余参数文本。
			if prefix == "望月" {                // 与官方 QQ 共用命令边界，避免误响应“望月楼”等聊天内容。
				var ok bool
				parameter, ok = moongazerTarget(command)
				if !ok {
					continue
				}
			}
			return func() (string, error) { return handler(parameter) }, true // 将执行推迟到即时分发或计时到期。
		} // 结束当前前缀匹配。
	} // 结束带参数命令查找。
	return nil, false // 未知命令和嵌套延时都没有普通执行处理器。
} // 结束普通命令解析。

func isImmediateBotCommandText(command string) bool { // 使用实际执行注册表识别普通命令，避免白名单与执行能力分离。
	_, exists := resolveImmediateBotCommand(command) // 只查找处理器，不执行其副作用。
	return exists                                    // 返回即时执行器是否支持该命令。
} // 结束普通命令识别。

func executeImmediateBotCommand(command string) (string, error) { // 共用的普通命令执行入口不解析或创建延时任务。
	if strings.TrimSpace(command) == todayMoraleReportCommand {
		// 收益海报需要向上层保留真实错误，便于机器人失败时发送错误通知。
		return runTodayMoraleReport()
	}
	handler, exists := resolveImmediateBotCommand(command) // 在执行前再次从普通命令注册表查找处理器。
	if !exists {                                           // 不允许未知输入借助包含匹配触发任何动作。
		return "老王不想回答你的无礼问题...", fmt.Errorf("未知Bot命令：%s", command) // 保留公开入口的原有未知命令回复。
	} // 结束未知命令检查。
	return handler() // 到点执行和立即执行调用完全相同的处理逻辑。
} // 结束普通命令执行。

func reportDelayedBotCommand(message string, err error) { // 将一次性任务结果写入运行日志并发送到用户已配置的通知渠道。
	if err != nil { // 失败结果使用错误级别，便于排查启动问题。
		autoLog.Sugar.Error(message) // 记录带任务参数和底层错误的失败通知。
	} else { // 成功结果使用普通信息级别。
		autoLog.Sugar.Info(message) // 记录已经执行的动作结果。
	} // 结束日志级别选择。
	Notice.SentText(message, config.Cfg.Notice.Type) // 沿用现有通知配置，无需改变各机器人公开接口。
} // 结束执行结果通知适配。

// pressBgiHotkey 发送 BetterGI 快捷键，并把配置或按键注入错误反馈给机器人。
func pressBgiHotkey(command, hotkey string) string {
	hotkey = strings.TrimSpace(hotkey)
	if hotkey == "" {
		return command + "失败：未读取到 BetterGI 快捷键，请检查 BetterGI 的快捷键配置"
	}
	if err := control.PressKeyWithError(hotkey); err != nil {
		autoLog.Sugar.Errorf("%s BOT按键失败: %v, 快捷键: %s", command, err, hotkey)
		return fmt.Sprintf("%s失败：%v", command, err)
	}
	autoLog.Sugar.Infof("%s BOT按键成功: %s", command, hotkey)
	return command + "成功"
}
