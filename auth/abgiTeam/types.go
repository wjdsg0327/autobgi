package abgiTeam

import (
	"errors"
	"time"
)

const (
	maxConnectionNameLength = 128
	maxAddressLength        = 2048
	minAPIKeyLength         = 12
	maxAPIKeyLength         = 256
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
	ErrConnectionNotFound = errors.New("团酱连接不存在")
	ErrConnectionConflict = errors.New("该 ABGI 地址已存在")
	ErrConnectionDisabled = errors.New("该 ABGI 节点已停用")
	ErrConnectionInvalid  = errors.New("团酱连接信息无效")
	ErrStoreUnavailable   = errors.New("团酱连接存储未初始化")
)

type CredentialProtector interface {
	Protect(string) (string, error)
	Unprotect(string) (string, error)
}

type ConnectionInput struct { // 接收用户填写的节点名称、地址与密钥。
	DisplayName string `json:"displayName"` // 节点名称必须由用户填写并在连接检测后保留。
	Address     string `json:"address"`     // 保存节点的访问地址。
	APIKey      string `json:"apiKey"`      // 编辑时留空表示继续使用原密钥。
} // 结束连接输入定义。

type ConnectionEnabledInput struct {
	Enabled *bool `json:"enabled"`
}

type ConnectionView struct {
	ID               string     `json:"id"`
	DisplayName      string     `json:"displayName"`
	SystemName       string     `json:"systemName"`
	Address          string     `json:"address"`
	HasAPIKey        bool       `json:"hasApiKey"`
	Enabled          bool       `json:"enabled"`
	ConnectionStatus string     `json:"connectionStatus"`
	LastCheckedAt    *time.Time `json:"lastCheckedAt"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
}

type NodeTestResult struct {
	Online     bool           `json:"online"`
	SystemName string         `json:"systemName,omitempty"`
	Status     map[string]any `json:"nodeStatus,omitempty"`
}

// RuntimeStatus is the browser-facing allowlist for a remote ABGI /api/index
// response. Keep this type explicit so newly added upstream fields are not
// exposed by the cluster proxy by default.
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
	Connection   ConnectionView `json:"connection"`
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

type LogSocketMessage struct {
	Type     string `json:"type"`
	FileName string `json:"fileName,omitempty"`
	Text     string `json:"text,omitempty"`
	Code     string `json:"code,omitempty"`
	Message  string `json:"message,omitempty"`
}

type PressHotKeyRequest struct {
	Key string `json:"key"`
}

type OneLongActionRequest struct {
	ConnectionIDs []string `json:"connectionIds"`
	Name          string   `json:"name"`
}

type ScriptGroupsActionRequest struct {
	ConnectionIDs []string `json:"connectionIds"`
	Names         []string `json:"names"`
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
	HTTPStatus     int
	UpstreamStatus int
	Cause          error
}

func (e *RemoteError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

func (e *RemoteError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}
