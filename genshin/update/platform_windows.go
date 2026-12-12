//go:build windows

package genshinupdate

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func replaceFile(from, to string) error {
	src, e := windows.UTF16PtrFromString(from)
	if e != nil {
		return e
	}
	dst, e := windows.UTF16PtrFromString(to)
	if e != nil {
		return e
	}
	return windows.MoveFileEx(src, dst, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
func lockInstallation(cache string) (func(), error) {
	path := filepath.Join(cache, ".abgi-update.lock")
	f, e := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	overlapped := &windows.Overlapped{}
	e = windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, overlapped)
	if e != nil {
		f.Close()
		return nil, fmt.Errorf("游戏更新已被其他进程占用: %w", e)
	}
	return func() { _ = windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, overlapped); _ = f.Close() }, nil
}
func ensureFreeSpace(root string, required int64) error {
	path, e := windows.UTF16PtrFromString(root)
	if e != nil {
		return e
	}
	var available, total, free uint64
	if e = windows.GetDiskFreeSpaceEx(path, &available, &total, &free); e != nil {
		return fmt.Errorf("读取游戏磁盘空间: %w", e)
	}
	if required < 0 || uint64(required) > available {
		return fmt.Errorf("游戏磁盘空间不足: 需要最多 %d 字节，可用 %d 字节", required, available)
	}
	return nil
}
