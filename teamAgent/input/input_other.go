//go:build !windows

package input

import (
	"errors"

	"auto-bgi/teamProto"
)

// unsupportedBackend 保留跨平台编译能力，防止在非 Windows 上意外执行本地输入。
type unsupportedBackend struct{}

// NewBackend 仍返回可注入接口，测试可以完全替换系统实现。
func NewBackend() Backend { return unsupportedBackend{} }

// Inject 在不支持的平台明确拒绝，避免把空操作误报为控制成功。
func (unsupportedBackend) Inject(teamProto.InputEvent) error {
	return errors.New("远控输入仅支持 Windows")
}

// unsupportedClipboard 与系统剪贴板隔离，允许其他平台运行桥接单元测试。
type unsupportedClipboard struct{}

// NewClipboard 在非 Windows 上保留同一构造接口。
func NewClipboard() Clipboard { return unsupportedClipboard{} }

// ReadText 明确报告平台不支持。
func (unsupportedClipboard) ReadText() (string, error) {
	return "", errors.New("剪贴板仅支持 Windows")
}

// WriteText 明确报告平台不支持。
func (unsupportedClipboard) WriteText(string) error {
	return errors.New("剪贴板仅支持 Windows")
}
