//go:build !windows

package artifactscore

import "os"

// replaceSnapshotFile 在其他平台使用同目录重命名提交已写完整的快照。
func replaceSnapshotFile(from, to string) error {
	return os.Rename(from, to)
}
