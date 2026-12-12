package GachaLog

import (
	"context"
	"errors"
	"fmt"

	"auto-bgi/autoLog"
)

type gachaErrorKind string

const (
	errorAuthkeyExpired gachaErrorKind = "authkey_expired"
	errorUpstreamHTTP   gachaErrorKind = "upstream_http"
	errorUpstreamNet    gachaErrorKind = "upstream_network"
	errorResponse       gachaErrorKind = "response_invalid"
	errorRemoteAPI      gachaErrorKind = "remote_api"
	errorUIDMismatch    gachaErrorKind = "uid_mismatch"
	errorDatabase       gachaErrorKind = "database"
)

type gachaError struct {
	Kind       gachaErrorKind
	Stage      string
	Pool       int
	HTTPStatus int
	RetCode    int
	Cause      error
}

func (e *gachaError) Error() string {
	switch e.Kind {
	case errorAuthkeyExpired:
		return "authkey 已失效，请重新打开游戏内祈愿历史后重试"
	case errorUpstreamHTTP:
		if e.HTTPStatus > 0 {
			return fmt.Sprintf("米哈游抽卡接口暂时不可用（HTTP %d），已自动重试，请稍后再试", e.HTTPStatus)
		}
		return "米哈游抽卡接口暂时不可用，请稍后再试"
	case errorUpstreamNet:
		return "请求米哈游抽卡接口失败，请检查网络后重试"
	case errorResponse:
		return "米哈游抽卡接口响应格式异常，请重新打开祈愿历史后重试"
	case errorRemoteAPI:
		if e.RetCode != 0 {
			return fmt.Sprintf("米哈游抽卡接口返回业务错误（retcode %d）", e.RetCode)
		}
		return "米哈游抽卡接口返回业务错误"
	case errorUIDMismatch:
		return "抽卡接口返回的 UID 不一致，已停止同步"
	case errorDatabase:
		return "抽卡记录写入或读取数据库失败"
	default:
		if e.Cause != nil {
			return e.Cause.Error()
		}
		return "抽卡同步失败"
	}
}

func (e *gachaError) Unwrap() error { return e.Cause }

func withStage(err error, stage string, pool int) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var current *gachaError
	if errors.As(err, &current) {
		copy := *current
		if copy.Stage == "" {
			copy.Stage = stage
		}
		if copy.Pool == 0 {
			copy.Pool = pool
		}
		return &copy
	}
	return &gachaError{Kind: errorResponse, Stage: stage, Pool: pool, Cause: err}
}

func safeGachaMessage(err error) string {
	if err == nil {
		return ""
	}
	var typed *gachaError
	if errors.As(err, &typed) {
		return typed.Error()
	}
	return "抽卡同步失败，请稍后重试"
}

func gachaErrorCode(err error) string {
	var typed *gachaError
	if !errors.As(err, &typed) {
		return "GACHA_SYNC_FAILED"
	}
	switch typed.Kind {
	case errorAuthkeyExpired:
		return "GACHA_AUTHKEY_EXPIRED"
	case errorUpstreamHTTP:
		return "GACHA_UPSTREAM_HTTP"
	case errorUpstreamNet:
		return "GACHA_NETWORK_ERROR"
	case errorResponse:
		return "GACHA_RESPONSE_INVALID"
	case errorRemoteAPI:
		return "GACHA_REMOTE_API"
	case errorUIDMismatch:
		return "GACHA_UID_MISMATCH"
	case errorDatabase:
		return "DATABASE_ERROR"
	default:
		return "GACHA_SYNC_FAILED"
	}
}

func logGachaError(defaultStage string, defaultPool int, err error) {
	if autoLog.Sugar == nil || err == nil {
		return
	}
	stage := defaultStage
	pool := defaultPool
	kind := "unknown"
	httpStatus := 0
	retCode := 0
	var typed *gachaError
	if errors.As(err, &typed) {
		if typed.Stage != "" {
			stage = typed.Stage
		}
		if typed.Pool != 0 {
			pool = typed.Pool
		}
		kind = string(typed.Kind)
		httpStatus = typed.HTTPStatus
		retCode = typed.RetCode
	}
	autoLog.Sugar.Warnf("gacha sync error stage=%s pool=%d kind=%s http_status=%d retcode=%d", stage, pool, kind, httpStatus, retCode)
}

func decimalIDCompare(left, right string) int {
	left = trimDecimalID(left)
	right = trimDecimalID(right)
	if len(left) < len(right) {
		return -1
	}
	if len(left) > len(right) {
		return 1
	}
	if left < right {
		return -1
	}
	if left > right {
		return 1
	}
	return 0
}

func trimDecimalID(value string) string {
	if value == "" {
		return ""
	}
	start := 0
	for start < len(value)-1 && value[start] == '0' {
		start++
	}
	return value[start:]
}
