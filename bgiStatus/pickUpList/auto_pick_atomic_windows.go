//go:build windows

package pickUpList

import (
	"golang.org/x/sys/windows"
)

// replaceAutoPickFile 使用 Windows 原子替换接口覆盖目标文件。
func replaceAutoPickFile(tempPath string, targetPath string) error {
	from, err := windows.UTF16PtrFromString(tempPath)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(targetPath)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
