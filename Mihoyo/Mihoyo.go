package Mihoyo

import "auto-bgi/genshin/mysaccount"

// CK 兼容后端调用方，凭据仅来自账户中心默认身份。
func CK() string {
	identity, err := mysaccount.DefaultIdentity(true)
	if err != nil {
		return ""
	}
	return identity.Cookie
}
