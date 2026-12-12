//go:build !windows

package monitor

import (
	"context"
	"errors"
)

// Run 在未支持的平台直接报告桌面与凭据依赖。
func Run(context.Context, Config, string) error {
	return errors.New("原神 AI 监控需要 Windows 游戏会话")
}

// RunManual 与定时方式使用相同的平台支持范围。
func RunManual(ctx context.Context, cfg Config, keyCipher string) error {
	return Run(ctx, cfg, keyCipher)
}

// RunForLog 在不支持桌面巡检的平台终止本次日志行为链。
func RunForLog(ctx context.Context, cfg Config, keyCipher string) (Outcome, error) {
	return OutcomeUnconfirmed, Run(ctx, cfg, keyCipher)
}
