//go:build windows

package userpath

import (
	"os"

	"golang.org/x/sys/windows"
)

// isHardlinked 通过 Windows 文件信息读取硬链接数量。
func isHardlinked(path string) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	defer file.Close()
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(file.Fd()), &info); err != nil {
		return false, err
	}
	return info.NumberOfLinks > 1, nil
}
