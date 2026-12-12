package mysaccount

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// ParseSelection 区分旧接口和显式账户请求，空账户和重复身份参数不能回退到默认账户。
func ParseSelection(query url.Values) (Selection, bool, error) {
	if _, explicit := query["accountId"]; !explicit {
		return Selection{}, false, nil
	}
	for _, field := range []string{"accountId", "uid", "region"} {
		if len(query[field]) != 1 {
			return Selection{}, true, errors.New("账户 ID、角色 UID 和区服必须各提供一次")
		}
	}
	selection := Selection{
		AccountID: strings.TrimSpace(query.Get("accountId")),
		UID:       strings.TrimSpace(query.Get("uid")),
		Region:    strings.TrimSpace(query.Get("region")),
	}
	return selection, true, ValidateSelection(selection)
}

// ResolveIdentity 由宿主一次性提供凭据与角色快照，公共服务负责校验身份归属。
func ResolveIdentity(selection Selection, snapshot func(string) (string, []Role, error)) (string, error) {
	if err := ValidateSelection(selection); err != nil {
		return "", err
	}
	cookie, roles, err := snapshot(selection.AccountID)
	if err != nil {
		return "", err
	}
	if cookie == "" {
		return "", errors.New("所选账户 CK 不可用")
	}
	if !MatchRole(roles, selection.UID, selection.Region) {
		return "", SelectionError(selection.UID, selection.Region)
	}
	return cookie, nil
}

// MatchRole 判断角色是否属于指定账户，供宿主适配器统一执行身份关系校验。
func MatchRole(roles []Role, uid string, region string) bool {
	for _, role := range roles {
		if role.UID == uid && role.Region == region {
			return true
		}
	}
	return false
}

// SelectionError 返回带账户身份上下文的角色关系错误。
func SelectionError(uid string, region string) error {
	return fmt.Errorf("所选 UID/区服不属于当前米游社账户: %s/%s", uid, region)
}
