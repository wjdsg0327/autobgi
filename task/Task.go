package task

import (
	"auto-bgi/Notice"
	"auto-bgi/abgiSSE"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/control"
	"auto-bgi/genshin/maintenance"
	"auto-bgi/genshin/workflow"
	"auto-bgi/models"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/robfig/cron/v3"
)

var (
	// scheduledTaskShutdown 在主进程退出时广播停止信号，避免自建 cron 继续触发业务。
	scheduledTaskShutdown = make(chan struct{})
	// scheduledTaskShutdownOnce 保证重复退出通知不会触发 panic。
	scheduledTaskShutdownOnce sync.Once
)

// StopScheduledTasks 停止本包创建的常驻定时器，并等待后续调度不再进入。
func StopScheduledTasks() {
	scheduledTaskShutdownOnce.Do(func() {
		close(scheduledTaskShutdown)
	})
}

// waitScheduledTaskShutdown 等待退出广播后停止指定 cron，并等待正在执行的任务收尾。
func waitScheduledTaskShutdown(cronTab *cron.Cron) {
	<-scheduledTaskShutdown
	shutdownDone := cronTab.Stop()
	<-shutdownDone.Done()
}

const (
	betterGIReadyLogKeyword = "遮罩窗口已启动"
	betterGIReadyCheckDelay = 1 * time.Minute
	betterGIReadyTimeout    = 20 * time.Second
)

type betterGILogSnapshot struct {
	Path string
	Size int64
}

func ListGroups() ([]string, error) {
	// 与一条龙编排节点库使用同一份文件标识，供配置组管理和定时任务选择。
	return workflow.GroupNames(config.Cfg.BetterGIAddress)
}

func latestBetterGILogPath() (string, error) {
	logDir := filepath.Join(config.Cfg.BetterGIAddress, "log")
	return latestBetterGILogPathForDate(logDir, time.Now())
}

func latestBetterGILogPathForDate(logDir string, now time.Time) (string, error) {
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return "", fmt.Errorf("创建 BetterGI 日志目录失败: %w", err)
	}

	datePart := now.Format("20060102")
	pattern := filepath.Join(logDir, fmt.Sprintf("better-genshin-impact%s*.log", datePart))
	files, err := filepath.Glob(pattern)
	if err != nil {
		return "", fmt.Errorf("获取 BetterGI 日志列表失败: %w", err)
	}

	bestIndex := -1
	bestPath := ""
	for _, file := range files {
		index, ok := parseBetterGILogIndex(filepath.Base(file), datePart)
		if !ok {
			continue
		}
		if index > bestIndex {
			bestIndex = index
			bestPath = file
		}
	}

	if bestPath != "" {
		return bestPath, nil
	}

	defaultPath := filepath.Join(logDir, fmt.Sprintf("better-genshin-impact%s.log", datePart))
	file, err := os.OpenFile(defaultPath, os.O_CREATE, 0o644)
	if err != nil {
		return "", fmt.Errorf("创建 BetterGI 今日日志失败: %w", err)
	}
	if err := file.Close(); err != nil {
		return "", fmt.Errorf("关闭 BetterGI 今日日志失败: %w", err)
	}

	return defaultPath, nil
}

func parseBetterGILogIndex(name, datePart string) (int, bool) {
	basePrefix := "better-genshin-impact" + datePart
	if name == basePrefix+".log" {
		return 0, true
	}

	suffix := strings.TrimPrefix(name, basePrefix+"_")
	if suffix == name || !strings.HasSuffix(suffix, ".log") {
		return 0, false
	}

	indexText := strings.TrimSuffix(suffix, ".log")
	if indexText == "" {
		return 0, false
	}

	index, err := strconv.Atoi(indexText)
	if err != nil {
		return 0, false
	}

	return index, true
}

func captureBetterGILogSnapshot() (betterGILogSnapshot, error) {
	logPath, err := latestBetterGILogPath()
	if err != nil {
		return betterGILogSnapshot{}, err
	}

	info, err := os.Stat(logPath)
	if err != nil {
		return betterGILogSnapshot{}, fmt.Errorf("读取 BetterGI 日志信息失败: %w", err)
	}

	return betterGILogSnapshot{
		Path: logPath,
		Size: info.Size(),
	}, nil
}

func readBetterGILogDelta(snapshot betterGILogSnapshot) (string, string, error) {
	logPath, err := latestBetterGILogPath()
	if err != nil {
		return "", "", err
	}

	file, err := os.Open(logPath)
	if err != nil {
		return "", logPath, fmt.Errorf("打开 BetterGI 日志失败: %w", err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return "", logPath, fmt.Errorf("读取 BetterGI 日志信息失败: %w", err)
	}

	startOffset := int64(0)
	if snapshot.Path == logPath && snapshot.Size >= 0 && snapshot.Size <= info.Size() {
		startOffset = snapshot.Size
	}

	if _, err = file.Seek(startOffset, io.SeekStart); err != nil {
		return "", logPath, fmt.Errorf("定位 BetterGI 日志尾部失败: %w", err)
	}

	data, err := io.ReadAll(file)
	if err != nil {
		return "", logPath, fmt.Errorf("读取 BetterGI 日志新增内容失败: %w", err)
	}

	return string(data), logPath, nil
}

func hasBetterGIReadyLog(snapshot betterGILogSnapshot) (bool, string, error) {
	content, logPath, err := readBetterGILogDelta(snapshot)
	if err != nil {
		return false, logPath, err
	}

	return strings.Contains(content, betterGIReadyLogKeyword), logPath, nil
}

func waitForBetterGIReady(snapshot betterGILogSnapshot, initialDelay, timeout time.Duration) (bool, string, error) {
	if initialDelay > 0 {
		time.Sleep(initialDelay)
	}

	deadline := time.Now().Add(timeout)
	var lastErr error
	var logPath string

	for time.Now().Before(deadline) {
		ready, currentLogPath, err := hasBetterGIReadyLog(snapshot)
		logPath = currentLogPath
		if err != nil {
			lastErr = err
		}
		if ready {
			return true, logPath, nil
		}

		// 日志文件已切换（如跨天创建新日志），用新文件重新检测
		if currentLogPath != "" && snapshot.Path != currentLogPath {
			autoLog.Sugar.Infof("检测到日志文件已切换: %s → %s，重新检查", snapshot.Path, currentLogPath)
			newSnapshot := betterGILogSnapshot{Path: currentLogPath, Size: 0}
			ready, logPath, err = hasBetterGIReadyLog(newSnapshot)
			if err != nil {
				lastErr = err
			}
			if ready {
				return true, logPath, nil
			}
		}

		time.Sleep(2 * time.Second)
	}

	ready, currentLogPath, err := hasBetterGIReadyLog(snapshot)
	logPath = currentLogPath
	if err != nil {
		lastErr = err
	}

	return ready, logPath, lastErr
}

func stopBetterGIForRetry() {
	if !control.CheckProcessRunning("BetterGI.exe") {
		return
	}

	autoLog.Sugar.Warnf("未检测到 BetterGI 启动成功日志，关闭 BetterGI 后准备重试")
	control.CloseSoftware()
	time.Sleep(2 * time.Second)
}

func startBetterGIWithRetry(args []string, action string, initialDelay, timeout time.Duration) error {
	betterGIPath := filepath.Join(config.Cfg.BetterGIAddress, "BetterGI.exe")
	if _, err := os.Stat(betterGIPath); err != nil {
		autoLog.Sugar.Errorf("BetterGI.exe 不存在: %v", err)
		return err
	}

	maxRetries := 3
	var err error

	for i := 0; i < maxRetries; i++ {
		control.CloseSoftware()

		snapshot, snapshotErr := captureBetterGILogSnapshot()
		if snapshotErr != nil {
			autoLog.Sugar.Warnf("获取 BetterGI 日志快照失败，将从最新日志开头检查: %v", snapshotErr)
		} else {
			autoLog.Sugar.Infof("已记录 BetterGI 日志尾部位置: %s (%d)", snapshot.Path, snapshot.Size)
		}

		cmd := exec.Command(betterGIPath, args...)
		cmd.Dir = config.Cfg.BetterGIAddress
		cmd.Stdout = nil
		cmd.Stderr = nil

		err = cmd.Start()
		if err != nil {
			autoLog.Sugar.Errorf("%s命令执行失败 (第 %d 次尝试): %v", action, i+1, err)
			continue
		}

		autoLog.Sugar.Infof("%s命令已下发，先等待 %v，再用 %v 检查 BetterGI 最新日志尾部 (第 %d 次尝试)...", action, initialDelay, timeout, i+1)

		ready, logPath, waitErr := waitForBetterGIReady(snapshot, initialDelay, timeout)
		if ready {
			autoLog.Sugar.Infof("检测到 BetterGI 启动成功日志“%s”，%s成功，日志文件: %s", betterGIReadyLogKeyword, action, logPath)
			return nil
		}

		if waitErr != nil {
			err = waitErr
			autoLog.Sugar.Warnf("检查 BetterGI 启动日志失败 (第 %d 次尝试): %v", i+1, waitErr)
		} else {
			err = fmt.Errorf("未检测到 BetterGI 启动成功日志“%s”", betterGIReadyLogKeyword)
		}

		autoLog.Sugar.Warnf("未在 BetterGI 最新日志尾部检测到“%s” (第 %d 次尝试)，准备重试", betterGIReadyLogKeyword, i+1)
		stopBetterGIForRetry()
	}

	return fmt.Errorf("%s失败，已重试 %d 次: %w", action, maxRetries, err)
}

// StartGroups 启动配置组
func StartGroups(names []string) error {
	release, permitErr := maintenance.Acquire()
	if permitErr != nil {
		return permitErr
	}
	defer release()

	control.CloseSoftware()

	//暂停500毫秒
	time.Sleep(500 * time.Millisecond)

	args := append([]string{"--startGroups"}, names...) // 每个组名单独参数
	err := startBetterGIWithRetry(args, fmt.Sprintf("启动配置组 %v", names), betterGIReadyCheckDelay, betterGIReadyTimeout)
	if err != nil {
		return err
	}
	if err := models.RecordScriptGroupRuntime(names, time.Now()); err != nil {
		autoLog.Sugar.Errorf("记录配置组最近启动时间失败: %v", err)
	}
	return nil
}

func StartOneDragon(name string) error {
	release, permitErr := maintenance.Acquire()
	if permitErr != nil {
		return permitErr
	}
	defer release()

	autoLog.Sugar.Infof("准备启动一条龙：%s", name)

	// 延迟确保关闭完成
	delay := 2 * time.Second
	autoLog.Sugar.Infof("等待 %v 后启动...", delay)
	time.Sleep(delay)

	err := startBetterGIWithRetry([]string{"--startOneDragon", name}, fmt.Sprintf("启动一条龙 %s", name), betterGIReadyCheckDelay, betterGIReadyTimeout)
	if err != nil {
		autoLog.Sugar.Errorf("启动一条龙失败: %v", err)
		Notice.SentText(fmt.Sprintf("启动一条龙失败: %v", err), config.Cfg.Notice.Type)
		return err
	}
	return nil
}

// 通用 BAT 按原流程执行，不因原神维护状态跳过。
func CallBat(batPath string) {
	cmd := exec.Command("cmd.exe", "/C", "call", batPath)

	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}

	out, err := cmd.CombinedOutput()
	if err != nil {
		autoLog.Sugar.Errorf("执行bat脚本失败：%v，输出：%s", err, string(out))
		return
	}

	autoLog.Sugar.Infof("执行bat脚本成功：%s", string(out))
}

// 每隔1个小时发送截图
func SendWeChatImageTask() {

	cronTab := cron.New(cron.WithSeconds())

	// 定时任务,cron表达式
	//每1个小时执行一次
	spec := fmt.Sprintf("0 0 * * * *")

	// 定义定时器调用的任务函数
	task := func() {

		autoLog.Sugar.Infof("图片发送 %v", time.Now().Format("2006-01-02 15:04:05"))

		err := control.ScreenShot("jt.jpg")
		if err != nil {
			autoLog.Sugar.Error("图片发送失败:", err)
			return
		}

		Notice.SentImage("jt.jpg")

	}

	// 添加定时任务
	cronTab.AddFunc(spec, task)
	// 启动定时器
	cronTab.Start()
	// 等待主进程退出通知，先停止 cron 再释放当前任务 goroutine。
	waitScheduledTaskShutdown(cronTab)

}

// SendMoraleRankTask 每三小时串行更新账户中心全部已配置 CK 的账户及其原神角色。
func SendMoraleRankTask() {
	cronTab := cron.New(cron.WithSeconds())

	// 定时任务：每 3 小时整点执行一次（00:00、03:00、06:00……21:00）。
	spec := "0 0 */3 * * *"
	// 每次触发都重新读取账户库，逐个角色同步并记录失败后继续执行。
	task := func() {
		now := time.Now().Format("2006-01-02 15:04:05")
		autoLog.Sugar.Infof("定时任务启动-多账户摩拉更新 %v", now)
		updateMoraleAccounts()
	}

	// 添加定时任务
	cronTab.AddFunc(spec, task)
	// 启动定时器
	cronTab.Start()
	// 等待主进程退出通知，避免旧进程在更新期间继续访问账户库。
	waitScheduledTaskShutdown(cronTab)

}

// 清空联机次数
func ClearRunCount() {

	cronTab := cron.New(cron.WithSeconds())

	// 定时任务,cron表达式
	//每1个小时执行一次
	spec := fmt.Sprintf("0 30 23 * * *")

	// 定义定时器调用的任务函数
	task := func() {
		autoLog.Sugar.Infof("清空联机次数 %v", time.Now().Format("2006-01-02 15:04:05"))
		// 定时清零使用并发安全方法，避免和联机统计同时写入。
		abgiSSE.ResetRunCount()

	}

	// 添加定时任务
	cronTab.AddFunc(spec, task)
	// 启动定时器
	cronTab.Start()
	// 等待主进程退出通知，确保退出阶段不再触发联机次数清理。
	waitScheduledTaskShutdown(cronTab)

}

func StartOneDragonPlan(PlanName string) {
	autoLog.Sugar.Infof("准备启动计划表：%s", PlanName)

	// 延迟确保关闭完成
	delay := 2 * time.Second
	autoLog.Sugar.Infof("等待 %v 后启动...", delay)
	time.Sleep(delay)

	err := startBetterGIWithRetry([]string{"--startContinuousOneDragon", PlanName}, fmt.Sprintf("启动计划表 %s", PlanName), betterGIReadyCheckDelay, betterGIReadyTimeout)
	if err != nil {
		autoLog.Sugar.Errorf("启动计划表失败: %v", err)
	}
}
