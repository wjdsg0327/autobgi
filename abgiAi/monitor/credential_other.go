//go:build !windows

package monitor

import "errors"

// ProtectKey 在没有 Windows DPAPI 的系统上返回明确错误，避免降级存储明文。
func ProtectKey(string) (string, error) {
	return "", errors.New("AI 监控 Key 保护需要 Windows")
}
