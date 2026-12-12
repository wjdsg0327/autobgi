package MysSignIn

import (
	"time"

	"auto-bgi/Mihoyo"
	"auto-bgi/genshin/mysaccount"
)

const (
	StatusQueued      = "queued"
	StatusRunning     = "running"
	StatusSuccess     = "success"
	StatusPartial     = "partial"
	StatusCaptcha     = "captcha"
	StatusFailed      = "failed"
	StatusInterrupted = "interrupted"
)

type CommunitySettings struct {
	Enabled    bool  `json:"enabled"`
	Checkin    bool  `json:"checkin"`
	ForumIDs   []int `json:"forumIds"`
	Read       bool  `json:"read"`
	Like       bool  `json:"like"`
	CancelLike bool  `json:"cancelLike"`
	Share      bool  `json:"share"`
}

type GameSettings struct {
	CNEnabled       bool `json:"cnEnabled"`
	Genshin         bool `json:"genshin"`
	Honkai2         bool `json:"honkai2"`
	Honkai3rd       bool `json:"honkai3rd"`
	TearsOfThemis   bool `json:"tearsOfThemis"`
	HonkaiStarRail  bool `json:"honkaiStarRail"`
	ZenlessZoneZero bool `json:"zenlessZoneZero"`
}

type AccountSettings struct {
	Community CommunitySettings `json:"community"`
	Games     GameSettings      `json:"games"`
}

type RunSummary struct {
	ID         uint64     `json:"id"`
	BatchID    string     `json:"batchId"`
	Status     string     `json:"status"`
	Summary    string     `json:"summary"`
	CreatedAt  time.Time  `json:"createdAt"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
}

// Account 只返回账户公开信息和功能可用状态，不提供 CK、SK 或凭据掩码。
type Account struct {
	// 平台决定使用米游社或 HoYoLAB 的凭据和角色服务。
	Platform         string `json:"platform"`
	ID               string `json:"id"`
	Name             string `json:"name"`
	UIDMasked        string `json:"uidMasked"`
	CredentialStatus string `json:"credentialStatus"`
	Enabled          bool   `json:"enabled"`
	// 摩拉更新独立于参与签到，控制本账户下全部原神角色的采集。
	MoraleEnabled  bool              `json:"moraleEnabled"`
	Running        bool              `json:"running"`
	Settings       AccountSettings   `json:"settings"`
	LastRun        *RunSummary       `json:"lastRun,omitempty"`
	Roles          []mysaccount.Role `json:"roles,omitempty"`
	RolesUpdatedAt *time.Time        `json:"rolesUpdatedAt,omitempty"`
	// 单个缓存异常只影响本账户，管理页仍能提供刷新修复入口。
	RolesError string `json:"rolesError,omitempty"`
}

type CreateAccountRequest struct {
	// 旧客户端可省略平台，沿用国服账户的添加方式。
	Platform string `json:"platform"`
	// 扫码只提交服务端票据，手动输入保留 loginResult 兼容。
	LoginTicket string `json:"loginTicket"`
	Name        string `json:"name"`
	LoginResult string `json:"loginResult"`
	Enabled     *bool  `json:"enabled,omitempty"`
	// 旧客户端省略时默认开启，新客户端可以在创建时指定账户级状态。
	MoraleEnabled *bool            `json:"moraleEnabled,omitempty"`
	Settings      *AccountSettings `json:"settings,omitempty"`
}

type UpdateAccountRequest struct {
	Name    *string `json:"name,omitempty"`
	Enabled *bool   `json:"enabled,omitempty"`
	// 使用指针区分未修改与显式关闭，其他设置保存不会覆盖该开关。
	MoraleEnabled *bool              `json:"moraleEnabled,omitempty"`
	Community     *CommunitySettings `json:"community,omitempty"`
	Games         *GameSettings      `json:"games,omitempty"`
}

type UpdateCredentialsRequest struct {
	LoginTicket string `json:"loginTicket"` // 凭据替换同样使用一次性票据。
	LoginResult string `json:"loginResult"`
}

// LegacyImportPreview 描述一个固定来源的脱敏导入预览。
type LegacyImportPreview struct {
	Source           string `json:"source"`
	Label            string `json:"label"`
	Available        bool   `json:"available"`
	UIDMasked        string `json:"uidMasked,omitempty"`
	CredentialStatus string `json:"credentialStatus,omitempty"`
	AlreadyExists    bool   `json:"alreadyExists"`
	Message          string `json:"message,omitempty"`
}

// LegacyImportRequest 指定用户确认导入的来源。
type LegacyImportRequest struct {
	Sources []string `json:"sources"`
}

// AccountRoleResponse 是角色缓存查询和联网刷新共用的返回结构。
type AccountRoleResponse struct {
	AccountID string            `json:"accountId"`
	Roles     []mysaccount.Role `json:"roles"`
	UpdatedAt *time.Time        `json:"updatedAt,omitempty"`
}

// Credentials 是账户服务内部使用的凭据，不会直接序列化给浏览器。
type Credentials struct {
	// 平台随凭据快照一起返回，供内部调用方检查可用服务。
	Platform string
	Cookie   string
	SToken   string
	UID      string
	MID      string
}

// gameRoleToAccountRole 只保留统一账户选择器需要的角色字段。
func gameRoleToAccountRole(role Mihoyo.GameRole) mysaccount.Role {
	return mysaccount.Role{
		UID: role.GameUID, Region: role.Region, Nickname: role.Nickname,
		Level: role.Level, RegionName: role.RegionName, GameRoleID: role.GameRoleID,
		GameBiz: role.GameBiz, IsChosen: role.IsChosen,
	}
}

type StartRunRequest struct {
	AccountIDs []string `json:"accountIds"`
}

type BatchAccountStatus struct {
	AccountID   string     `json:"accountId"`
	AccountName string     `json:"accountName"`
	Status      string     `json:"status"`
	Summary     string     `json:"summary"`
	StartedAt   *time.Time `json:"startedAt,omitempty"`
	FinishedAt  *time.Time `json:"finishedAt,omitempty"`
}

type BatchStatus struct {
	ID           string               `json:"id"`
	Trigger      string               `json:"trigger"`
	Status       string               `json:"status"`
	AccountCount int                  `json:"accountCount"`
	SuccessCount int                  `json:"successCount"`
	FailedCount  int                  `json:"failedCount"`
	Summary      string               `json:"summary"`
	CreatedAt    time.Time            `json:"createdAt"`
	StartedAt    *time.Time           `json:"startedAt,omitempty"`
	FinishedAt   *time.Time           `json:"finishedAt,omitempty"`
	Accounts     []BatchAccountStatus `json:"accounts"`
}

type BusyError struct {
	BatchID string
}

func (e *BusyError) Error() string { return "米游社签到任务正在运行" }

type ConflictError struct {
	Message string
}

func (e *ConflictError) Error() string { return e.Message }
