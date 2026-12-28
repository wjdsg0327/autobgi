//go:build windows

package moongazer

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const (
	desktopLaunchInitialWait  = 350 * time.Millisecond
	desktopLaunchPollInterval = 150 * time.Millisecond
	desktopLaunchTimeout      = 3 * time.Second
)

// launchDesktop 避免望月的单实例插件将启动请求转发给另一目录的客户端。
func launchDesktop(ctx context.Context, exe string) (bool, error) {
	name, _ := windows.UTF16PtrFromString(appID + "-sim")
	mutex, err := windows.OpenMutex(windows.SYNCHRONIZE, false, name)
	if err == nil {
		windows.CloseHandle(mutex)
		// 用户可能恰好手动启动了已配置的程序，此时应返回实际运行状态。
		processes, err := desktopInstances(ctx, exe)
		defer processes.close()
		if err != nil || len(processes) > 0 {
			return len(processes) > 0, err
		}
		return false, errors.New("已有其他望月实例占用单实例锁，请确认其程序目录或先退出该实例")
	}
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return false, errors.New("已有提权运行的望月实例占用单实例锁，请以管理员身份运行 ABGI 后再操作")
	}
	if !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return false, fmt.Errorf("检查望月单实例锁失败：%w", err)
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := startDesktopClient(exe); err != nil {
		return false, fmt.Errorf("启动望月失败：%w", err)
	}
	// 请求取消不会终止已经打开的桌面程序。短轮询兼容原程序经计划任务拉起提权副本的交接耗时。
	deadline := time.Now().Add(desktopLaunchTimeout)
	timer := time.NewTimer(desktopLaunchInitialWait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-timer.C:
	}
	for {
		processes, err := desktopInstances(ctx, exe)
		if err != nil {
			processes.close()
			return false, err
		}
		if len(processes) > 0 {
			processes.close()
			return true, nil
		}
		processes.close()
		if !time.Now().Before(deadline) {
			return false, errors.New("望月启动后已退出，请检查客户端能否正常打开")
		}
		wait := desktopLaunchPollInterval
		if remaining := time.Until(deadline); remaining < wait {
			wait = remaining
		}
		timer.Reset(wait)
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-timer.C:
		}
	}
}

// startDesktopClient 与 BetterGI 相同，以 ABGI 当前的权限直接启动程序，并以程序目录作为工作目录。
func startDesktopClient(exe string) error {
	cmd := exec.Command(exe)
	cmd.Dir = filepath.Dir(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW, NoInheritHandles: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	// 在后台回收进程句柄，让已打开的望月独立于当前网页请求继续运行。
	go cmd.Wait()
	return nil
}
