package moongazer

import (
	"context"
	"database/sql"
	"errors"
)

// 不同页面和日志规则控制的是同一个客户端，切换目录也要等待正在执行的启停操作。
var desktopSlot = make(chan struct{}, 1)

// lockDesktop 在取得桌面操作权后返回释放函数，允许排队的网页请求或日志规则及时取消。
func lockDesktop(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case desktopSlot <- struct{}{}:
		return func() { <-desktopSlot }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// desktopDirectoryError 表示用户可以通过重新选择项目目录解决的配置错误。
type desktopDirectoryError struct{ error }

// Unwrap 保留目录或程序校验错误的原始原因。
func (e desktopDirectoryError) Unwrap() error { return e.error }

// 网页提交旧目录时提示刷新，日志规则始终使用当前保存的目录。
var errDesktopDirectoryChanged = errors.New("望月项目目录已变更，请刷新页面后再操作")

// SetDesktopRunning 将已配置的望月客户端置于指定运行状态，已经达到目标时也视为成功。
func SetDesktopRunning(ctx context.Context, db *sql.DB, running bool) error {
	// 普通日志规则没有取消上下文，仍然按顺序等到此次操作完成。
	if ctx == nil {
		ctx = context.Background()
	}
	action := "stop"
	if running {
		action = "start"
	}
	cfg := projectConfig{db: db}
	_, _, err := cfg.controlDesktop(ctx, action, "")
	return err
}

// controlDesktop 在同一次加锁期间读取配置、核对页面看到的目录、解析程序并取得实际运行状态。
func (cfg *projectConfig) controlDesktop(ctx context.Context, action, expectedDir string) (string, bool, error) {
	unlock, err := lockDesktop(ctx)
	if err != nil {
		return "", false, err
	}
	defer unlock()
	dir, err := cfg.configuredDir(ctx)
	if err != nil {
		return "", false, err
	}
	if expectedDir != "" && expectedDir != dir {
		return "", false, errDesktopDirectoryChanged
	}
	// 只有已保存的项目决定程序路径，沿用桌面客户端的身份、用户和会话检查。
	exe, err := desktopExecutable(dir)
	if err != nil {
		return "", false, desktopDirectoryError{err}
	}
	running, err := desktopProcess(ctx, exe, action)
	return dir, running, err
}
