package webdavbackup

import (
	"context"
	"errors"
	"net"
	"net/http"
)

// ErrorKind 标识 WebDAV 备份失败类型，HTTP 处理器可通过 StatusCode 映射状态码，
// 无需依赖具体实现细节。
type ErrorKind string

const (
	KindInvalidConfig ErrorKind = "invalid_config"
	KindLocal         ErrorKind = "local"
	KindArchive       ErrorKind = "archive"
	KindRemoteMissing ErrorKind = "remote_missing"
	KindBusy          ErrorKind = "busy"
	KindRunning       ErrorKind = "bettergi_running"
	KindRemote        ErrorKind = "remote"
)

var (
	ErrInvalidConfig   = errors.New("invalid WebDAV configuration")
	ErrLocal           = errors.New("local backup operation failed")
	ErrInvalidArchive  = errors.New("invalid User archive")
	ErrRemoteNotFound  = errors.New("remote User.zip not found")
	ErrBusy            = errors.New("another WebDAV backup operation is running")
	ErrBetterGIRunning = errors.New("BetterGI.exe is running")
	ErrRemote          = errors.New("WebDAV operation failed")
)

// OperationError 在保留稳定错误分类的同时保存原始原因，供诊断和超时判断使用。
type OperationError struct {
	Kind ErrorKind
	Op   string
	Err  error
}

func (e *OperationError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Err == nil {
		return e.Op
	}
	if e.Op == "" {
		return e.Err.Error()
	}
	return e.Op + ": " + e.Err.Error()
}

func (e *OperationError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func (e *OperationError) Is(target error) bool {
	if e == nil {
		return false
	}
	switch e.Kind {
	case KindInvalidConfig:
		return target == ErrInvalidConfig
	case KindLocal:
		return target == ErrLocal
	case KindArchive:
		return target == ErrInvalidArchive
	case KindRemoteMissing:
		return target == ErrRemoteNotFound
	case KindBusy:
		return target == ErrBusy
	case KindRunning:
		return target == ErrBetterGIRunning
	case KindRemote:
		return target == ErrRemote
	default:
		return false
	}
}

func newError(kind ErrorKind, op string, err error) error {
	return &OperationError{Kind: kind, Op: op, Err: err}
}

// KindOf 返回 err 的稳定分类；空字符串表示错误并非由本包产生。
func KindOf(err error) ErrorKind {
	var operationError *OperationError
	if errors.As(err, &operationError) {
		return operationError.Kind
	}
	return ""
}

// IsTimeout 判断 err 或其底层传输错误是否为超时。
func IsTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netError net.Error
	return errors.As(err, &netError) && netError.Timeout()
}

// StatusCode 将本包错误映射为 WebDAV 接口状态码，未知错误统一按服务器内部错误处理。
func StatusCode(err error) int {
	switch KindOf(err) {
	case KindInvalidConfig, KindLocal, KindArchive:
		return http.StatusBadRequest
	case KindRemoteMissing:
		return http.StatusNotFound
	case KindBusy, KindRunning:
		return http.StatusConflict
	case KindRemote:
		if IsTimeout(err) {
			return http.StatusGatewayTimeout
		}
		return http.StatusBadGateway
	default:
		return http.StatusInternalServerError
	}
}
