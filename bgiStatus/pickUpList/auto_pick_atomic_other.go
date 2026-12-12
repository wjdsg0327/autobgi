//go:build !windows

package pickUpList

import "os"

// replaceAutoPickFile 在类 Unix 系统上使用同文件系统内的原子重命名。
func replaceAutoPickFile(tempPath string, targetPath string) error {
	return os.Rename(tempPath, targetPath)
}
