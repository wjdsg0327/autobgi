//go:build windows

package userpath

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
)

// resolveShortcut 使用 Windows 原生 PowerShell COM 读取 .lnk 目标，避免引入 OLE 依赖。
func resolveShortcut(path string) (string, error) {
	script := "$s=New-Object -ComObject WScript.Shell; $s.CreateShortcut($args[0]).TargetPath"
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script, path).Output()
	if err != nil {
		return "", err
	}
	target := strings.TrimSpace(string(out))
	if target == "" {
		return "", errors.New("快捷方式没有目标")
	}
	return filepath.Clean(target), nil
}
