// Package childsession 提供不修改 BetterGI 的桌面分身一条龙启动流程。
package childsession

import "context"

// LaunchRequest 只描述已经核验的分身目标，原生调度器由宿主注入。
type LaunchRequest struct {
	SessionID        uint32
	UserSID          string
	ExecutablePath   string
	WorkingDirectory string
	Arguments        []string
	BeforeRun        func() error
}

// Launcher 必须在指定会话以交互方式启动程序，并在实际启动前调用 BeforeRun。
type Launcher func(context.Context, LaunchRequest) error

// LogoffResult 描述桌面分身子会话的注销结果。
type LogoffResult struct {
	SessionID     uint32
	LoggedOff     bool
	AlreadyAbsent bool
}
