//go:build windows

package bgipath

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// volumeNameDOS 指定 GetFinalPathNameByHandle 返回 DOS 卷名。
const volumeNameDOS = 0

// EvalPath 使用文件句柄解析 Junction 与符号链接的最终物理路径。
func EvalPath(path string) (string, error) {
	if path == "" {
		return "", errors.New("路径不能为空")
	}
	clean := filepath.Clean(path)
	resolved, err := evalWindowsExisting(clean)
	if err == nil {
		return filepath.Clean(resolved), nil
	}
	if !isPathNotExist(err) {
		return "", err
	}
	return evalWindowsMissing(clean, err)
}

// evalWindowsExisting 通过支持重解析点的目录句柄获取最终路径。
func evalWindowsExisting(path string) (string, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	h, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	buffer := make([]uint16, 32768)
	n, err := windows.GetFinalPathNameByHandle(h, &buffer[0], uint32(len(buffer)), volumeNameDOS)
	if err != nil {
		return "", err
	}
	if n == 0 || int(n) >= len(buffer) {
		return "", errors.New("获取路径句柄的最终路径失败")
	}
	return stripWindowsPathPrefix(windows.UTF16ToString(buffer[:n])), nil
}

// stripWindowsPathPrefix 转换 Win32 设备路径为常规 DOS 或 UNC 路径。
func stripWindowsPathPrefix(path string) string {
	if strings.HasPrefix(strings.ToUpper(path), `\\?\UNC\`) {
		return `\\` + path[8:]
	}
	if strings.HasPrefix(path, `\\?\`) {
		return path[4:]
	}
	return path
}

// evalWindowsMissing 回溯已存在祖先并拼回尚不存在的路径片段。
func evalWindowsMissing(path string, originalErr error) (string, error) {
	current := path
	var suffix []string
	for {
		parent := filepath.Dir(current)
		if parent == current {
			return "", originalErr
		}
		suffix = append([]string{filepath.Base(current)}, suffix...)
		current = parent
		resolved, err := evalWindowsExisting(current)
		if err == nil {
			return filepath.Clean(filepath.Join(append([]string{resolved}, suffix...)...)), nil
		}
		if !isPathNotExist(err) {
			return "", err
		}
	}
}

// isPathNotExist 统一识别 Windows 与 Go 文件系统的路径不存在错误。
func isPathNotExist(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND)
}

// isPathLink 判断路径是否为符号链接或其他目录重解析点。
func isPathLink(path string, info os.FileInfo) bool {
	if info.Mode()&os.ModeSymlink != 0 {
		return true
	}
	attributes, err := windows.GetFileAttributes(windows.StringToUTF16Ptr(path))
	return err == nil && attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
