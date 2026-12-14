//go:build windows

package monitor

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"auto-bgi/Notice"
	"auto-bgi/autoLog"
	"auto-bgi/config"
)

// 一次排班最多发送三次输入；重连加载允许重新取样，超时或退出后取消后续输入。
const (
	maxActions      = 3
	maxLoadingPolls = 2
	runTimeout      = 4 * time.Minute
	manualFocusWait = 10 * time.Second
	// 入场过渡通常比弹窗关闭慢，给客户端留出加载时间再请求模型复查。
	entryGateWait = 8 * time.Second

	// 图片标题标明对应的画面，便于在同一通知会话中辨认处理顺序。
	normalImageTitle = "原神 AI 监控：正常巡检截图"
	beforeImageTitle = "原神 AI 监控：异常现场截图"
	afterImageTitle  = "原神 AI 监控：解决后截图"
	manualImageTitle = "原神 AI 监控：待人工确认截图"
)

// 手动、定时和日志触发共用当前桌面，一次只允许一个巡检操作该窗口。
var running sync.Mutex

// 首帧正在加载时无需干预，但日志编排须等下一次命中再检查。
var errInitialLoading = errors.New("原神仍在加载，暂未确认进入正常游戏画面")

// Run 使用本任务已保存的密钥检查一轮，按处理阶段发送截图，并汇总补救结果。
func Run(ctx context.Context, cfg Config, keyCipher string) error {
	return runScheduled(ctx, cfg, keyCipher, 0)
}

// RunManual 留出从值班表切回游戏的时间，再复用定时监控的密钥、识别和通知逻辑。
func RunManual(ctx context.Context, cfg Config, keyCipher string) error {
	return runScheduled(ctx, cfg, keyCipher, manualFocusWait)
}

// RunForLog 为日志编排同步执行一轮监控，并返回是否可以继续执行后续行为。
func RunForLog(ctx context.Context, cfg Config, keyCipher string) (Outcome, error) {
	return run(ctx, cfg, keyCipher, 0)
}

// runScheduled 沿用值班表语义：已发送离线截图、后台或首次加载都算正常结束。
func runScheduled(ctx context.Context, cfg Config, keyCipher string, focusWait time.Duration) error {
	_, err := run(ctx, cfg, keyCipher, focusWait)
	if errors.Is(err, errGameNotRunning) || errors.Is(err, errGameNotForeground) || errors.Is(err, errInitialLoading) {
		return nil
	}
	return err
}

// run 为所有触发方式共用执行锁、总时限和结果通知。
func run(ctx context.Context, cfg Config, keyCipher string, focusWait time.Duration) (Outcome, error) {
	if !running.TryLock() {
		return OutcomeSkipped, errors.New("已有 AI 监控正在检查原神，本次跳过")
	}
	defer running.Unlock()
	runCtx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()

	// 所有故障走同一通知出口，外部 API 的原始响应和凭据不会进入日志。
	outcome, summary, err := inspectTask(runCtx, cfg, keyCipher, focusWait)
	if ctx.Err() != nil {
		return OutcomeUnconfirmed, ctx.Err()
	}
	// 后台和普通加载保留静默行为；将具体原因交给日志编排记录。
	if errors.Is(err, errGameNotForeground) || errors.Is(err, errInitialLoading) {
		return outcome, err
	}
	// 原神进程已退出时，直接发送当前主屏截图。失败只记录日志，防止重复通知。
	if errors.Is(err, errGameNotRunning) {
		if err := sendGameNotRunningImage(runCtx); err != nil {
			if autoLog.Sugar != nil && runCtx.Err() == nil {
				autoLog.Sugar.Errorf("AI监控：原神不在运行中，桌面截图发送失败：%v", err)
			}
			return OutcomeSkipped, err
		}
		if autoLog.Sugar != nil {
			autoLog.Sugar.Info("AI监控：原神不在运行中，已发送桌面截图")
		}
		return OutcomeSkipped, errGameNotRunning
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			err = errors.New("本轮检查超过时限，请手动检查原神和网络连接")
		}
		if summary != "" {
			summary += "\n"
		}
		summary += "待人工处理：" + err.Error()
	}
	// 正常巡检成功时仅发送截图；发生异常、执行过补救或图片发送失败时才发送文字通知。
	if summary != "" {
		message := "【原神 AI 监控】\n" + summary
		if autoLog.Sugar != nil {
			autoLog.Sugar.Info(message)
		}
		if channel := strings.TrimSpace(config.Cfg.Notice.Type); channel != "" {
			Notice.SentText(message, channel)
		}
	}
	return outcome, err
}

// inspectTask 先确认当前桌面有可监控的游戏，再为这一轮初始化独立的视觉客户端。
func inspectTask(ctx context.Context, cfg Config, keyCipher string, focusWait time.Duration) (Outcome, string, error) {
	frame, err := firstGameFrame(ctx, focusWait, captureGameFrame)
	if errors.Is(err, errGameNotForeground) {
		return OutcomeSkipped, "", err
	}
	if err != nil {
		return OutcomeUnconfirmed, "", err
	}
	cfg, err = cfg.Normalize()
	if err != nil {
		return OutcomeUnconfirmed, "", err
	}
	key, err := unprotectKey(keyCipher)
	if err != nil {
		return OutcomeUnconfirmed, "", err
	}
	analyze, err := newVisionAnalyzer(ctx, cfg, key)
	if err != nil {
		return OutcomeUnconfirmed, "", err
	}
	check := inspection{analyze: analyze, capture: captureGameFrame, apply: applyGameInput, wait: waitForScreen, sendImage: sendGameFrameImage}
	return check.run(ctx, frame)
}

// firstGameFrame 在前台为其他应用时只检查游戏窗口。定时任务立即跳过，手动任务短时等待用户切换。
func firstGameFrame(ctx context.Context, focusWait time.Duration, capture func() (gameFrame, error)) (gameFrame, error) {
	deadline := time.Now().Add(focusWait)
	for {
		if err := ctx.Err(); err != nil {
			return gameFrame{}, err
		}
		frame, err := capture()
		if err == nil {
			return frame, nil
		}
		// 没有进程时无需等待用户切回，直接进入单图通知分支。
		if errors.Is(err, errGameNotRunning) {
			return gameFrame{}, err
		}
		if !errors.Is(err, errGameNotForeground) {
			return gameFrame{}, errors.New("无法截图，请检查当前 Windows 会话、原神窗口与显示器")
		}
		if focusWait == 0 {
			return gameFrame{}, errGameNotForeground
		}
		// 最后一次检查安排在等待到期时，且取消排班会立即打断轮询。
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return gameFrame{}, errors.New("等待 10 秒后原神仍未进入前台。请打开原神，重新点击“立即运行”后在 10 秒内切回游戏")
		}
		if err := waitForScreen(ctx, min(500*time.Millisecond, remaining)); err != nil {
			return gameFrame{}, err
		}
	}
}

// 将桌面采集、模型调用、输入和等待隔离，便于使用真实截图验证且不操作测试机桌面。
type inspection struct {
	analyze func(context.Context, gameFrame) (observation, error)
	capture func() (gameFrame, error)
	// 输入前根据已核验的状态复查目标，区分各类使用“确认”的弹窗。
	apply func(context.Context, gameFrame, string, visualAction) error
	wait  func(context.Context, time.Duration) error
	// 直接投递模型分析过的游戏画面，避免通知时重新截到另一帧。
	sendImage func(context.Context, gameFrame, string) error
}

// run 交替分析和复查，每个决定只对应一张实际采集到的游戏窗口截图。
func (i inspection) run(ctx context.Context, first gameFrame) (Outcome, string, error) {
	frame := first
	var history []string
	var count, loadingPolls int
	// 图片渠道故障单独记入最终通知，仍可继续补救或报告游戏已经恢复。
	sendImage := func(title string) {
		if i.sendImage != nil && i.sendImage(ctx, frame, title) != nil {
			history = append(history, title+"发送失败，请检查图片通知渠道和网络。")
		}
	}
	// 本轮仅点击一次入场提示；后续只复查是否已进门或出现其他明确故障。
	gateClicked := false
	// 适龄提示只确认一次；弹窗仍在时停止，避免重复提交确认。
	ageNoticeClicked := false
	for {
		if err := ctx.Err(); err != nil {
			return OutcomeUnconfirmed, strings.Join(history, "\n"), err
		}
		view, err := i.analyze(ctx, frame)
		// 仅在本轮仍有效时投递异常或待确认画面；正常截图在对应分支发送，初次加载不发图。
		if ctx.Err() == nil {
			switch {
			case count == 0 && (err != nil || view.State == "uncertain"):
				sendImage(manualImageTitle)
			case count == 0 && view.State != "normal" && view.State != "loading":
				sendImage(beforeImageTitle)
			}
		}
		summary := strings.Join(history, "\n")
		// 模型和图片投递都可能耗时；重新检查取消，避免用户暂停后仍触发输入。
		if canceled := ctx.Err(); canceled != nil {
			return OutcomeUnconfirmed, summary, canceled
		}
		if err != nil {
			return OutcomeUnconfirmed, summary, err
		}
		delay := 2 * time.Second
		switch view.State {
		case "normal":
			if count == 0 {
				// 首帧正常时只发送本帧截图；成功保持空摘要，失败保留图片渠道提示。
				sendImage(normalImageTitle)
				return OutcomeNormal, strings.Join(history, "\n"), nil
			}
			// 恢复结论由复查帧决定，图片发送失败或超时仍保留该结论和对应提示。
			sendImage(afterImageTitle)
			history = append(history, "复查：已回到正常游戏画面。"+view.Reason)
			return OutcomeRecovered, strings.Join(history, "\n"), nil
		case "loading":
			// 单次正常加载不干预。补救后看见加载则再等候复查，不能将过渡画面认定为恢复。
			if count == 0 {
				return OutcomeUnconfirmed, "", errInitialLoading
			}
			if loadingPolls >= maxLoadingPolls {
				return OutcomeUnconfirmed, summary, errors.New("复查仍在加载，暂未确认恢复。请稍后查看游戏画面和网络状态")
			}
			loadingPolls++
			delay = 4 * time.Second
			if gateClicked {
				delay = entryGateWait
			}
		case "disconnected", "party_wipe", "recoverable_error", "entry_gate", "age_notice", "custom_action":
			if view.State == "entry_gate" && gateClicked {
				return OutcomeUnconfirmed, summary, errors.New("点击进入后仍停留在启动门，本轮已停止操作。请手动检查入场提示和网络连接")
			}
			if view.State == "age_notice" && ageNoticeClicked {
				return OutcomeUnconfirmed, summary, errors.New("适龄提示确认后仍然显示，本轮已停止重复操作。请手动查看原神提示")
			}
			// 到达动作上限后仍分析最后一张截图，准确区分已恢复与再次出现故障。
			if view.Action == nil || count >= maxActions {
				return OutcomeUnconfirmed, summary, fmt.Errorf("%s。%s", view.Reason, remedy(view.State))
			}
			if err := ctx.Err(); err != nil {
				return OutcomeUnconfirmed, summary, err
			}
			action := view.Action
			target := action.target()
			if err := i.apply(ctx, frame, view.State, *action); err != nil {
				// 模型返回后进程可能已退出，放弃原动作并走单图通知。
				if errors.Is(err, errGameNotRunning) {
					return OutcomeUnconfirmed, summary, err
				}
				// 将本机输入复核给出的具体原因写入通知，便于区分遮挡、窗口变化和输入失败。
				return OutcomeUnconfirmed, summary, fmt.Errorf("%s。%s。%s", view.Reason, err.Error(), remedy(view.State))
			}
			// 记录本机实际发送的操作和截图相对坐标，不把模型建议误写成已执行。
			count++
			loadingPolls = 0
			if view.State == "entry_gate" {
				gateClicked = true
				delay = entryGateWait
			}
			if view.State == "age_notice" {
				ageNoticeClicked = true
			}
			detail := fmt.Sprintf("点击「%s」(%d, %d)", action.Label, target.Min.X+target.Dx()/2, target.Min.Y+target.Dy()/2)
			if action.Key != "" {
				detail = fmt.Sprintf("按 %s 触发「%s」", action.Key, action.Label)
			}
			history = append(history, fmt.Sprintf("第 %d 步：%s；%s", count, view.Reason, detail))
		default:
			// 其他错误只有人工建议，不将模型描述传给任何动作执行器。
			if view.ManualStep != "" {
				return OutcomeUnconfirmed, summary, fmt.Errorf("%s。建议手动处理：%s", view.Reason, view.ManualStep)
			}
			return OutcomeUnconfirmed, summary, fmt.Errorf("%s。请打开原神核对提示，按游戏说明处理后再次运行监控", view.Reason)
		}
		// 只对同一窗口实例复查；视图切换或桌面查询失败后不再向桌面发送输入。
		if err := i.wait(ctx, delay); err != nil {
			return OutcomeUnconfirmed, strings.Join(history, "\n"), err
		}
		frame, err = i.capture()
		// 补救后的复查同样区分窗口切换和进程真正退出。
		if errors.Is(err, errGameNotRunning) {
			return OutcomeUnconfirmed, strings.Join(history, "\n"), err
		}
		if err != nil || frame.Window != first.Window || frame.PID != first.PID {
			return OutcomeUnconfirmed, strings.Join(history, "\n"), errors.New("复查时无法确认原游戏窗口，请切回原神手动确认结果")
		}
	}
}

// remedy 为已识别的运行异常提供可由玩家执行的补救步骤。
func remedy(state string) string {
	if state == "custom_action" {
		return "请对照监控备注手动检查并完成已授权的界面操作，再确认是否回到正常游戏画面"
	}
	if state == "entry_gate" {
		return "请在原神启动门画面手动点击底部的“点击进入”，等待加载并确认已进入游戏"
	}
	if state == "age_notice" {
		return "请手动确认《原神》适龄提示，确认后再检查是否进入游戏"
	}
	if state == "party_wipe" {
		return "请手动确认全队倒下提示，使用游戏提供的免费复苏入口，再确认已回到游戏"
	}
	if state == "recoverable_error" {
		return "请检查游戏错误提示，确认网络与运行环境后手动重试，再检查是否回到游戏"
	}
	return "请检查网络，手动确认断线提示或点击重新连接，再确认是否回到游戏"
}

// waitForScreen 支持退出时立即取消，避免延迟结束后仍向游戏输入。
func waitForScreen(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
