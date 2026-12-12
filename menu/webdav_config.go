package menu

import (
	"net/url"
	"strings"
)

func redactURLUserInfo(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	parsed, err := url.Parse(rawURL)
	if err != nil {
		// 畸形 HTTP(S) 地址的 authority 或查询参数中仍可能含有密码，
		// 因此配置接口和操作错误都不能回显其中任何部分。
		lowerURL := strings.ToLower(rawURL)
		if strings.HasPrefix(lowerURL, "http://") || strings.HasPrefix(lowerURL, "https://") || strings.Contains(rawURL, "@") {
			return "[WebDAV URL 已隐藏]"
		}
		return rawURL
	}
	// 不透明形式、无 authority 形式或仍含未解析 @ 的值都不是有效端点，
	// 也可能利用 net/url 无法通过 URL.User 暴露的结构隐藏用户信息。
	if parsed.Opaque != "" || (parsed.User == nil && strings.Contains(rawURL, "@")) {
		return "[WebDAV URL 已隐藏]"
	}
	if parsed.User == nil && parsed.RawQuery == "" && parsed.Fragment == "" {
		return rawURL
	}
	parsed.User = nil
	parsed.RawQuery = ""
	parsed.Fragment = ""
	parsed.ForceQuery = false
	return parsed.String()
}
