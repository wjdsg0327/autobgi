package TaskCron

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"auto-bgi/SessionActions"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/genshin/childsession"
	"auto-bgi/genshin/maintenance"
	"auto-bgi/genshin/sessiontask"
	"github.com/google/uuid"
	"golang.org/x/sys/windows"
)

// 分身连接与定向重启作为一个整体互斥，防止不同排班相互替换刚启动的实例。
var bgiDesktopAvatarOneDragonGate = make(chan struct{}, 1)

// startBgiDesktopAvatarOneDragon 只适配宿主配置、原生连接和计划任务，不复用主实例一条龙入口。
func startBgiDesktopAvatarOneDragon(data string) error {
	// 参数和权限必须在调用 DLL 前检查，拒绝无效名称或无法管理高权限分身的请求。
	options, err := parseBgiDesktopAvatarOneDragonTaskOptions(data)
	if err != nil {
		return err
	}
	name := options.Name
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("请以管理员身份运行 ABGI，再启动桌面分身一条龙")
	}
	betterGIRoot := strings.TrimSpace(config.Cfg.BetterGIAddress)
	if betterGIRoot == "" {
		return errors.New("BetterGI 安装目录未配置")
	}
	betterGIPath, err := filepath.Abs(filepath.Join(betterGIRoot, "BetterGI.exe"))
	if err != nil {
		return fmt.Errorf("解析 BetterGI 程序路径失败: %w", err)
	}

	// 同时触发时立即报忙，不排队重启正在执行一条龙的新分身。
	select {
	case bgiDesktopAvatarOneDragonGate <- struct{}{}:
		defer func() { <-bgiDesktopAvatarOneDragonGate }()
	default:
		return errors.New("桌面分身一条龙正在启动，请勿重复触发")
	}
	// 连接分身也可能启动 BGI，因此维护保护覆盖 DLL 调用及后续进程替换全过程。
	release, err := maintenance.Acquire()
	if err != nil {
		return err
	}
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	if err := startBgiDesktopAvatar(ctx, options.CloseGenshin); err != nil {
		return err
	}

	// 先初始化分身专用调度器，避免 COM 不可用时先结束仍正常运行的旧分身。
	identity, err := SessionActions.ResolveChildSession(ctx)
	if err != nil {
		return fmt.Errorf("核验已连接的桌面分身失败: %w", err)
	}
	scheduler, err := SessionActions.NewChildSessionTaskScheduler(identity.ID, identity.SID)
	if err != nil {
		return fmt.Errorf("初始化分身启动调度器失败: %w", err)
	}
	monitorOwnsScheduler := false
	defer func() {
		if !monitorOwnsScheduler {
			_ = scheduler.Close()
		}
	}()
	// 上次宿主退出可能留下注册项；只回收独立目录中已空闲且超过一天的任务。
	cleanupCtx, cleanupCancel := context.WithTimeout(ctx, 5*time.Second)
	if _, cleanupErr := scheduler.CleanupStale(cleanupCtx, time.Now().Add(-24*time.Hour)); cleanupErr != nil {
		autoLog.Sugar.Warnf("清理历史分身计划任务失败: %v", cleanupErr)
	}
	cleanupCancel()

	// 先用禁用任务预检分身目录、账号和提权注册能力，避免结束旧进程后才发现无法启动。
	preflightArguments, preflightErr := sessiontask.Arguments(sessiontask.OneDragon, filepath.Dir(betterGIPath), name, nil, nil)
	if preflightErr != nil {
		return fmt.Errorf("构造分身一条龙启动参数失败: %w", preflightErr)
	}
	// 预检与实际启动统一使用 BetterGI 原生的分身实例标记。
	preflightSpec := SessionActions.LaunchSpec{
		TaskPath:  SessionActions.ChildSessionTaskFolder + `\Preflight-` + uuid.NewString(),
		SessionID: identity.ID, UserID: identity.SID, ExecutablePath: betterGIPath,
		Arguments:        append([]string{"--instance", "childSession"}, preflightArguments...),
		WorkingDirectory: filepath.Dir(betterGIPath),
	}
	if err := scheduler.Preflight(ctx, preflightSpec); err != nil {
		return fmt.Errorf("预检分身计划任务失败: %w", err)
	}

	// 业务服务再次核对会话、路径和进程；宿主仅把已验证请求投递到指定会话。
	return childsession.StartOneDragon(ctx, betterGIPath, name, func(launchCtx context.Context, request childsession.LaunchRequest) error {
		if request.SessionID != identity.ID || request.UserSID != identity.SID {
			return errors.New("分身会话在调度器初始化后发生变化，已拒绝启动")
		}
		launch, launchErr := scheduler.Launch(launchCtx, SessionActions.LaunchSpec{
			TaskPath:  SessionActions.ChildSessionTaskFolder + `\OneDragon-` + uuid.NewString(),
			SessionID: request.SessionID, UserID: request.UserSID, ExecutablePath: request.ExecutablePath,
			Arguments: request.Arguments, WorkingDirectory: request.WorkingDirectory, BeforeRun: request.BeforeRun,
		})
		if launchErr != nil {
			return launchErr
		}
		// 成功任务由独立回收协程持有调度器，启动请求结束不会误停止 BGI 或其游戏进程。
		monitorOwnsScheduler = true
		go cleanupBgiDesktopAvatarTask(scheduler, launch)
		return nil
	})
}

// cleanupBgiDesktopAvatarTask 仅删除已经空闲的注册项，绝不调用计划任务 Stop。
func cleanupBgiDesktopAvatarTask(scheduler *SessionActions.TaskScheduler, launch SessionActions.ScheduledLaunch) {
	defer scheduler.Close()
	// 有界监控避免长期保留 COM 线程；宿主重启后由下次启动的历史清理兜底。
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	deadline := time.NewTimer(24 * time.Hour)
	defer deadline.Stop()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		deleted, err := scheduler.DeleteTaskIfIdle(ctx, launch.TaskPath)
		cancel()
		if err != nil {
			autoLog.Sugar.Warnf("清理分身计划任务失败 [%s]: %v", launch.TaskPath, err)
			return
		}
		if deleted {
			return
		}
		// 存活中的实例保持原样，超时只关闭调度器连接，不影响其运行。
		select {
		case <-deadline.C:
			return
		case <-ticker.C:
		}
	}
}
