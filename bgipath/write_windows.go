//go:build windows

package bgipath

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// WriteFilePreserveHardlink 写入文件时保留 Windows 硬链接的 inode 关系。
func WriteFilePreserveHardlink(path string, data []byte, perm os.FileMode) error {
	lock := lockForWrite(path)
	lock.Lock()
	defer lock.Unlock()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		h, openErr := windows.CreateFile(windows.StringToUTF16Ptr(path), windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
		if openErr != nil {
			return openErr
		}
		var info windows.ByHandleFileInformation
		infoErr := windows.GetFileInformationByHandle(h, &info)
		closeErr := windows.CloseHandle(h)
		if infoErr != nil {
			return infoErr
		}
		if closeErr != nil {
			return closeErr
		}
		if info.NumberOfLinks > 1 {
			real, evalErr := filepath.EvalSymlinks(path)
			if evalErr != nil {
				return evalErr
			}
			f, err := os.OpenFile(real, os.O_WRONLY|os.O_TRUNC, perm)
			if err != nil {
				return err
			}
			if _, err = f.Write(data); err != nil {
				f.Close()
				return err
			}
			return f.Close()
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return atomicWrite(path, data, perm)
}
