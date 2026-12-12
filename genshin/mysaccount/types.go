package mysaccount

import "errors"

// Role 保存米游社账户下可供原神业务使用的角色身份。
type Role struct {
	UID        string `json:"uid"`
	Region     string `json:"region"`
	Nickname   string `json:"nickname"`
	Level      int    `json:"level"`
	RegionName string `json:"regionName"`
	GameRoleID string `json:"gameRoleId"`
	GameBiz    string `json:"gameBiz"`
	IsChosen   bool   `json:"isChosen"`
}

// Selection 是前端跨页面传递的最小身份标识，不包含任何凭据。
type Selection struct {
	AccountID string `json:"accountId"`
	UID       string `json:"uid"`
	Region    string `json:"region"`
}

// ValidateSelection 检查账户选择是否足以定位一个角色。
func ValidateSelection(selection Selection) error {
	if selection.AccountID == "" {
		return errors.New("米游社账户不能为空")
	}
	if selection.UID == "" || selection.Region == "" {
		return errors.New("原神角色 UID 和区服必须同时提供")
	}
	return nil
}
