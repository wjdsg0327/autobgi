package menu

import (
	"crypto/md5"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// processInstanceGuard 持有所有互斥句柄，直到进程结束才释放，避免退出清理期间被新实例插入。
type processInstanceGuard struct {
	handles []windows.Handle
}

// activeProcessInstanceGuard 保存启动阶段获取的锁，不能在 OnExit 的早期阶段主动释放。
var activeProcessInstanceGuard *processInstanceGuard

// acquireProcessInstanceGuard 在数据库初始化前锁定程序目录和共享数据库。
func acquireProcessInstanceGuard() error {
	executablePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取程序路径失败: %w", err)
	}

	legacyDirectory := filepath.Dir(executablePath)
	resolvedDirectory, err := resolveInstanceGuardPath(legacyDirectory)
	if err != nil {
		return fmt.Errorf("解析程序目录失败: %w", err)
	}
	databasePath, err := resolveInstanceGuardPath("archive.db")
	if err != nil {
		return fmt.Errorf("解析数据库路径失败: %w", err)
	}

	// 保留旧版目录锁，同时增加规范目录锁和数据库锁，兼容同目录旧实例及跨目录共享数据库实例。
	lockNames := []string{
		fmt.Sprintf("Global\\AutoBgiMutex_%x", md5.Sum([]byte(legacyDirectory))),
		fmt.Sprintf("Global\\AutoBgiDirectory_%x", md5.Sum([]byte(strings.ToLower(resolvedDirectory)))),
		fmt.Sprintf("Global\\AutoBgiDatabase_%x", md5.Sum([]byte(strings.ToLower(databasePath)))),
	}
	guard := &processInstanceGuard{}
	for _, lockName := range lockNames {
		handle, lockErr := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(lockName))
		if handle != 0 {
			guard.handles = append(guard.handles, handle)
		}
		if lockErr != nil {
			guard.Close()
			if errors.Is(lockErr, windows.ERROR_ALREADY_EXISTS) {
				return errors.New("程序目录或 archive.db 已有 ABGI 实例运行")
			}
			return fmt.Errorf("创建 ABGI 实例锁失败: %w", lockErr)
		}
		if handle == 0 {
			guard.Close()
			return errors.New("创建 ABGI 实例锁失败: 未返回有效句柄")
		}
	}

	activeProcessInstanceGuard = guard
	return nil
}

// resolveInstanceGuardPath 统一绝对路径并尽量解析目录链接，保证不同路径写法使用同一锁。
func resolveInstanceGuardPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if resolved, resolveErr := filepath.EvalSymlinks(abs); resolveErr == nil {
		return filepath.Clean(resolved), nil
	}
	return filepath.Clean(abs), nil
}

// Close 只用于启动失败回收已创建句柄，正常运行期间不主动调用。
func (guard *processInstanceGuard) Close() {
	if guard == nil {
		return
	}
	for _, handle := range guard.handles {
		_ = windows.CloseHandle(handle)
	}
	guard.handles = nil
}
