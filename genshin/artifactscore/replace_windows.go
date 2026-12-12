//go:build windows

package artifactscore

import "golang.org/x/sys/windows"

// replaceSnapshotFile 让 Windows 在目标已存在时仍可原子替换完整快照。
func replaceSnapshotFile(from, to string) error {
	source, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(source, target, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
