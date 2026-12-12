//go:build !windows

package progresswindow

import "errors"

// Start 明确返回平台限制，更新助手会记录原因并继续执行资源更新。
func Start() (*Window, error) {
	return nil, errors.New("原生原神更新进度窗口仅支持 Windows")
}
