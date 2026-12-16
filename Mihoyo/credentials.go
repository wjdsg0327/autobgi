package Mihoyo

import (
	"errors"
	"strings"
)

// ParseMysAccountCredentials 仅在确实没有 SK 输入时允许 CK 账户，拒绝忽略冲突或损坏的 SK。
func ParseMysAccountCredentials(loginResult string) (MysLoginCredentials, error) {
	lines := nonEmptyLoginResultLines(loginResult)
	if len(lines) > 1 || (len(lines) == 1 && strings.Contains(strings.ToLower(lines[0]), "stoken=")) {
		return ParseMysLoginCredentials(loginResult)
	}
	return ParseMysCookieCredentials(loginResult)
}

// MysLoginCredentials 保存米游社登录结果解析出的内部凭据，Cookie 和 SToken 不得返回 HTTP 响应。
type MysLoginCredentials struct {
	Cookie   string
	SToken   string
	UID      string
	MID      string
	DeviceID string
	DeviceFP string
}

// ParseMysLoginCredentials 复用现有 CK/SK 校验，避免多账户签到管理器重复实现安全检查。
func ParseMysLoginCredentials(loginResult string) (MysLoginCredentials, error) {
	cookie, stoken, err := parseMysLoginResult(loginResult)
	if err != nil {
		return MysLoginCredentials{}, err
	}
	deviceID, deviceFP := extractMysLoginDevice(loginResult)
	return MysLoginCredentials{
		Cookie:   cookie,
		SToken:   stoken,
		UID:      extractMysCookieUID(cookie),
		MID:      extractMysCookieMid(cookie),
		DeviceID: deviceID,
		DeviceFP: deviceFP,
	}, nil
}

// ParseMysCookieCredentials 只解析并校验 CK，允许账户先用于面板、摩拉和 BetterGI 同步。
func ParseMysCookieCredentials(loginResult string) (MysLoginCredentials, error) {
	cookie, err := parseMysLoginCookie(loginResult)
	if err != nil {
		return MysLoginCredentials{}, err
	}
	if err := validateMysAccountCookie(cookie); err != nil {
		return MysLoginCredentials{}, err
	}
	if cookie == "" {
		return MysLoginCredentials{}, errors.New("登录结果中缺少 cookie")
	}
	return MysLoginCredentials{
		Cookie: cookie,
		UID:    extractMysCookieUID(cookie),
		MID:    extractMysCookieMid(cookie),
	}, nil
}

// SyncBetterGICookie 将指定账户的 CK 写入 BetterGI，供账户管理页显式调用。
func SyncBetterGICookie(cookie string) error {
	path, err := betterGIUserConfigPath()
	if err != nil {
		return err
	}
	return updateBetterGIMysCookieConfig(path, cookie)
}
