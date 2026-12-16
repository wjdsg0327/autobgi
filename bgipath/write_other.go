//go:build !windows

package bgipath

import (
	"os"
	"path/filepath"
)

// WriteFilePreserveHardlink 在非 Windows 平台执行安全的原子文件写入。
func WriteFilePreserveHardlink(path string, data []byte, perm os.FileMode) error {
	lock := lockForWrite(path)
	lock.Lock()
	defer lock.Unlock()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return atomicWrite(path, data, perm)
}
