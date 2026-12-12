//go:build windows

package bgiStatus

import (
	"os"

	"golang.org/x/sys/windows"
)

// writeTaskSettingsFileAtomic 使用 Windows 原子替换接口覆盖 BetterGI 配置。
func writeTaskSettingsFileAtomic(path string, data []byte) error {
	temp, err := os.CreateTemp(filepathDir(path), ".bgi-task-settings-*.tmp")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	from, err := windows.UTF16PtrFromString(tempPath)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}

// filepathDir 单独封装目录计算，保持平台文件仅关注替换策略。
func filepathDir(path string) string {
	for index := len(path) - 1; index >= 0; index-- {
		if path[index] == '/' || path[index] == '\\' {
			return path[:index]
		}
	}
	return "."
}
