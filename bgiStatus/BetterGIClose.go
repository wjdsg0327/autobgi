package bgiStatus

import (
	"auto-bgi/Notice"
	"auto-bgi/ScriptGroup"
	"auto-bgi/ScriptManagement"
	"auto-bgi/abgiObs"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/control"
	"auto-bgi/genshin/maintenance"
	"auto-bgi/task"
	"fmt"
	"strings"
	"sync"
	"time"
)

// 进程检测共享一份互斥状态，防止重叠轮询重复执行关闭行为。
var betterGIProcessState struct {
	sync.Mutex
	initialized      bool
	running          bool
	maintenanceEpoch uint64
}

// pollBetterGIStatus 首次只采样状态；运行转关闭时延迟复查，兼容 BetterGI 提权交接。
func pollBetterGIStatus() {
	if !betterGIProcessState.TryLock() {
		return
	}
	defer betterGIProcessState.Unlock()
	running := IsWechatRunning("BetterGI.exe")
	if betterGIProcessState.initialized && betterGIProcessState.running && !running {
		time.Sleep(3 * time.Second)
		running = IsWechatRunning("BetterGI.exe")
	}
	updateStatusState(func(info *bgiLogStatus, _ *BGIGroupRunDetail, _ *[]ScriptGroup.Project) {
		info.Running = running
	})
	active, epoch := maintenance.Snapshot()
	// Also discard shutdown transitions when an entire update happened between polls.
	if active || epoch != betterGIProcessState.maintenanceEpoch {
		betterGIProcessState.maintenanceEpoch = epoch
		betterGIProcessState.initialized = true
		betterGIProcessState.running = running
		return
	}
	if !betterGIProcessState.initialized {
		betterGIProcessState.initialized = true
		betterGIProcessState.running = running
		return
	}
	if running == betterGIProcessState.running {
		return
	}
	betterGIProcessState.running = running
	if running {
		autoLog.Sugar.Infof("BetterGI 正在运行: %s", time.Now().Format("2006-01-02 15:04:05"))
		return
	}
	// OBS 回放和状态日志始终保留，自动行为由关闭原神总开关控制。
	go abgiObs.SaveReplayBuffer(fmt.Sprintf("BetterGI 已经关闭-%s", time.Now().Format("2006-01-02-15-04-05")))
	autoLog.Sugar.Infof("BetterGI 已关闭: %s", time.Now().Format("2006-01-02 15:04:05"))
	if err := handleBetterGIClosed(config.Cfg.Control, defaultBetterGICloseDependencies()); err != nil {
		autoLog.Sugar.Errorf("BetterGI 关闭后处理失败: %v", err)
	}
}

// betterGICloseDependencies 集中提供读取与执行入口，使状态判断可独立验证且不实际启动程序。
type betterGICloseDependencies struct {
	closeGame    func()
	selectedName func() (string, error)
	progress     func(string) (OneDragonGroupProgress, error)
	logLines     func(int) (LatestLogLines, error)
	notify       func(string)
	startScript  func(string, uint) error
	startGroups  func([]string) error
}

// defaultBetterGICloseDependencies 直接调用现有服务，复用工坊的目标存在和队列繁忙校验。
func defaultBetterGICloseDependencies() betterGICloseDependencies {
	return betterGICloseDependencies{
		closeGame:    control.CloseYuanShen,
		selectedName: SelectedOneDragonConfigName,
		progress:     GetOneDragonGroupProgress,
		logLines:     GetLatestLogLines,
		notify:       func(message string) { Notice.SentText(message, config.Cfg.Notice.Type) },
		startGroups:  task.StartGroups,
		startScript: func(kind string, id uint) error {
			if kind == "queue" {
				_, err := ScriptManagement.StartQueueByID(id)
				return err
			}
			_, err := ScriptManagement.StartByID(id)
			return err
		},
	}
}

// IsOneDragonProgressCompleted 仅接受明确结束，或已找到运行记录且非空配置组全部完成的证据。
func IsOneDragonProgressCompleted(progress OneDragonGroupProgress) bool {
	if progress.RunCompleted {
		return true
	}
	if !progress.RunFound || len(progress.Groups) == 0 {
		return false
	}
	for _, group := range progress.Groups {
		if !group.Completed {
			return false
		}
	}
	return true
}

// betterGICloseEndMarker 只检查日志末尾二十行，历史结束记录不能掩盖本次异常关闭。
func betterGICloseEndMarker(lines []string) string {
	if len(lines) > 20 {
		lines = lines[len(lines)-20:]
	}
	markers := []string{"一条龙和配置组任务结束", "游戏已退出", "BetterGI 自动停止截图器", `→ "任务结束"`, "主窗体退出"}
	for _, line := range lines {
		for _, marker := range markers {
			if strings.Contains(line, marker) {
				return marker
			}
		}
	}
	return ""
}

// handleBetterGIClosed 先按总开关关闭原神；读取任一证据失败时立即停止，避免误启动或误通知。
func handleBetterGIClosed(settings config.Control, deps betterGICloseDependencies) error {
	if active, _ := maintenance.Snapshot(); active {
		return nil
	}
	if !settings.IsCloseYuanShen {
		return nil
	}
	deps.closeGame()
	config.NormalizeBgiCloseControl(&settings)
	name, err := deps.selectedName()
	if err != nil {
		return fmt.Errorf("读取当前一条龙失败，跳过未完成任务行为: %w", err)
	}
	progress, err := deps.progress(name)
	if err != nil {
		return fmt.Errorf("读取一条龙[%s]进度失败，跳过未完成任务行为: %w", name, err)
	}
	logs, err := deps.logLines(20)
	if err != nil {
		return fmt.Errorf("读取最新日志最后20行失败，跳过未完成任务行为: %w", err)
	}
	marker := betterGICloseEndMarker(logs.Lines)
	completed := IsOneDragonProgressCompleted(progress)
	autoLog.Sugar.Infof("BetterGI 关闭检查: 一条龙[%s]，进度完成=%t，日志[%s]结束标记=%q，行为=%s", name, completed, logs.FileName, marker, settings.BgiCloseAction)
	if completed || marker != "" {
		return nil
	}
	pending := PendingOneDragonGroups(progress)
	// 两项证据都未确认结束时执行唯一行为，执行失败只返回错误，不切换其他行为。
	switch settings.BgiCloseAction {
	case "notify":
		groups := strings.Join(pending, "、")
		if groups == "" {
			groups = "无可继续的配置组"
		}
		deps.notify(fmt.Sprintf("BetterGI 已经关闭，一条龙[%s]未完成。未完成配置组：%s。检测原因：一条龙进度未确认全部完成，最新日志最后20行没有结束标记。%s", name, groups, config.Cfg.Content))
	case "script_management":
		if err := config.ValidateBgiCloseControl(settings); err != nil {
			return err
		}
		return deps.startScript(settings.BgiCloseScriptManagementType, settings.BgiCloseScriptManagementID)
	case "continue":
		if len(pending) == 0 {
			return fmt.Errorf("一条龙[%s]没有需要继续运行的配置组", name)
		}
		return deps.startGroups(pending)
	case "none":
		// 不做任何操作时只保留上方检查日志。
	}
	return nil
}
