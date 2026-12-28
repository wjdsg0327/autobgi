package TaskCron

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/control"
	"auto-bgi/genshin/childsession"
)

// errBgiDesktopAvatarDLLMissing 用于区分需要用户手动下载的 DLL 缺失情况。
var errBgiDesktopAvatarDLLMissing = errors.New("BgiDesktopAvatar.dll 不存在")

// 保留可替换入口，便于验证活跃分身短路和互斥逻辑而不触发真实 UIA。
var (
	hasActiveBgiDesktopAvatarFunc = childsession.HasActiveSession
	startBgiDesktopAvatarDLLFunc  = control.StartBGIAndConnect
	logoffBgiDesktopAvatarFunc    = logoffBgiDesktopAvatar
)

// runBgiDesktopAvatar 作为定时任务入口与一条龙、注销共享互斥闸门。
func runBgiDesktopAvatar() error {
	select {
	case bgiDesktopAvatarOneDragonGate <- struct{}{}:
		defer func() { <-bgiDesktopAvatarOneDragonGate }()
	default:
		return errors.New("桌面分身启动、一条龙或注销正在执行，请勿重复触发")
	}
	return startBgiDesktopAvatar()
}

// startBgiDesktopAvatar 定位程序目录中的 DLL，并使用当前 BetterGI 安装路径启动桌面分身。
// 调用方如需互斥应在外层持有 bgiDesktopAvatarOneDragonGate，避免与一条龙入口互锁。
func startBgiDesktopAvatar() error {
	// BetterGIAddress 是设置中保存的安装目录，桌面分身入口直接调用其中的 BetterGI.exe。
	betterGIRoot := strings.TrimSpace(config.Cfg.BetterGIAddress)
	if betterGIRoot == "" {
		return errors.New("BetterGI 安装目录未配置")
	}
	betterGIPath := filepath.Join(betterGIRoot, "BetterGI.exe")
	if executableInfo, statErr := os.Stat(betterGIPath); statErr != nil {
		return fmt.Errorf("检查 BetterGI.exe 失败 [%s]: %w", betterGIPath, statErr)
	} else if executableInfo.IsDir() {
		return fmt.Errorf("BetterGI.exe 路径指向文件夹: %s", betterGIPath)
	}

	// 调用 DLL 前先通过 WTS 快速核验当前用户是否已有活动分身，避免重复聚焦与 UIA 卡顿。
	checkCtx, checkCancel := context.WithTimeout(context.Background(), 5*time.Second)
	sessionID, active, checkErr := hasActiveBgiDesktopAvatarFunc(checkCtx)
	checkCancel()
	if checkErr != nil {
		return fmt.Errorf("检测桌面分身活动状态失败: %w", checkErr)
	}
	if active {
		autoLog.Sugar.Infof("检测到BGI桌面分身子会话已处于活动状态，跳过 DLL 启动点击: SessionID=%d", sessionID)
		return nil
	}

	// 始终以当前 ABGI 可执行文件目录为准，避免服务工作目录影响 bin 文件定位。
	executablePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取 ABGI 程序路径失败: %w", err)
	}
	programRoot := filepath.Dir(executablePath)

	// 桌面分身 DLL 按约定安装在 ABGI 程序目录下的 bin 文件夹。
	dllPath := filepath.Join(programRoot, "bin", "BgiDesktopAvatar.dll")
	dllInfo, err := os.Stat(dllPath)
	if errors.Is(err, os.ErrNotExist) || err == nil && dllInfo.IsDir() {
		return fmt.Errorf("%w，请去群里下载该文件并放到 bin 目录：%s", errBgiDesktopAvatarDLLMissing, dllPath)
	}
	if err != nil {
		return fmt.Errorf("检查 BgiDesktopAvatar.dll 失败 [%s]: %w", dllPath, err)
	}

	// 复用 control 层封装执行 DLL 导出函数，避免在任务层直接处理 Windows ABI。
	if err := startBgiDesktopAvatarDLLFunc(dllPath, betterGIPath); err != nil {
		return fmt.Errorf("调用桌面分身启动入口失败: %w", err)
	}
	return nil
}

// logoffBgiDesktopAvatar 使用与分身一条龙相同的闸门，避免启动连接期间注销目标会话。
func logoffBgiDesktopAvatar() (childsession.LogoffResult, error) {
	select {
	case bgiDesktopAvatarOneDragonGate <- struct{}{}:
		defer func() { <-bgiDesktopAvatarOneDragonGate }()
	default:
		return childsession.LogoffResult{}, errors.New("桌面分身一条龙启动或注销正在执行，请勿重复触发")
	}

	// Windows 注销及会话消失确认统一限制在 45 秒内完成。
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	return childsession.Logoff(ctx)
}
