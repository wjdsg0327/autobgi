package backupmanager

import "errors"

// 备份服务使用稳定错误值，路由层可以据此映射 HTTP 状态码。
var (
	ErrBusy                = errors.New("backup operation is busy")
	ErrNoDestination       = errors.New("no backup destination selected")
	ErrNoKind              = errors.New("no backup kind selected")
	ErrAllFailed           = errors.New("all backup items failed")
	ErrInvalidKeepCount    = errors.New("invalid backup keep count")
	ErrInvalidRecord       = errors.New("invalid backup record")
	ErrInvalidDestination  = errors.New("invalid backup destination")
	ErrABGIRestoreDisabled = errors.New("ABGI restore is disabled")
	ErrBetterGIPath        = errors.New("BetterGI path is required")
	ErrBetterGIRunning     = errors.New("BetterGI.exe is running")
)
