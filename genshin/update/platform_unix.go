//go:build linux || darwin

package genshinupdate

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func replaceFile(from, to string) error { return os.Rename(from, to) }
func lockInstallation(cache string) (func(), error) {
	f, e := os.OpenFile(filepath.Join(cache, ".abgi-update.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); e != nil {
		f.Close()
		return nil, fmt.Errorf("游戏更新已被其他进程占用: %w", e)
	}
	return func() { _ = unix.Flock(int(f.Fd()), unix.LOCK_UN); _ = f.Close() }, nil
}
func ensureFreeSpace(root string, required int64) error {
	var st unix.Statfs_t
	if e := unix.Statfs(root, &st); e != nil {
		return e
	}
	available := uint64(st.Bavail) * uint64(st.Bsize)
	if required < 0 || uint64(required) > available {
		return fmt.Errorf("游戏磁盘空间不足: 需要最多 %d 字节，可用 %d 字节", required, available)
	}
	return nil
}
