package gateway

import (
	"errors"
	"time"

	"auto-bgi/teamClient/internal/store"
)

const (
	maxAddressLength        = 2048
	maxBatchConnections     = 32
	maxJSONResponseBytes    = 2 << 20
	maxScreenshotBytes      = 20 << 20
	maxRemoteLogNameLength  = 255
	maxRemoteLogMessageSize = 1 << 20
)

const (
	ConnectionStatusUnknown    = "unknown"
	ConnectionStatusOnline     = "online"
	ConnectionStatusOffline    = "offline"
	ConnectionStatusAuthFailed = "auth_failed"

	ActionStatusSuccess = "success"
	ActionStatusFailed  = "failed"
	ActionStatusUnknown = "unknown"
	ActionStatusBusy    = "busy"
)

var (
	ErrConnectionInvalid = errors.New("团酱连接信息无效")
	ErrStoreUnavailable  = errors.New("团酱连接存储未初始化")
)

type NodeTestResult struct {
	Online     bool           `json:"online"`
	SystemName string         `json:"systemName,omitempty"`
	Status     map[string]any `json:"nodeStatus,omitempty"`
}

// RuntimeStatus 只列出工作台使用的远端状态，避免暴露无关系统字段。
type RuntimeStatus struct {
	Group         string    `json:"group"`
	ExpectedToEnd string    `json:"expectedToEnd"`
	Line          string    `json:"line"`
	ScriptName    string    `json:"scriptName"`
	Progress      string    `json:"progress"`
	Running       bool      `json:"running"`
	JSProgress    string    `json:"jsProgress"`
	Title         string    `json:"title"`
	IsAdmin       *bool     `json:"isAdmin"`
	SampledAt     time.Time `json:"sampledAt"`
}

type Catalog struct {
	Connection   store.View     `json:"connection"`
	NodeStatus   map[string]any `json:"nodeStatus"`
	OneLongs     []string       `json:"oneLongs"`
	ScriptGroups []string       `json:"scriptGroups"`
}

type HotKeyItem struct {
	Name string `json:"name"`
	Key  string `json:"key"`
}

type UserHotKeyItem struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
	Key  string `json:"key"`
}

type HotKeyCatalog struct {
	System []HotKeyItem     `json:"system"`
	Custom []UserHotKeyItem `json:"custom"`
}

type ActionResult struct {
	ConnectionID string `json:"connectionId"`
	DisplayName  string `json:"displayName,omitempty"`
	Status       string `json:"status"`
	Code         string `json:"code,omitempty"`
	Message      string `json:"message"`
	StatusCode   int    `json:"statusCode,omitempty"`
}

type RemoteError struct {
	Code           string
	Message        string
	UpstreamStatus int
	Cause          error
}

// Error 只输出受控提示，底层错误通过 Unwrap 留给内部诊断。
func (e *RemoteError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// Unwrap 保留取消或超时的判定能力，不把底层细节交给界面。
func (e *RemoteError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}
