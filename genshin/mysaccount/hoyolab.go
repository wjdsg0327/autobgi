package mysaccount

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
)

// 账户平台与游戏区服分别保存，一个 HoYoLAB 账户可以绑定多个国际服角色。
const (
	PlatformCN = "cn"
	PlatformOS = "os"
)

// AccountPlatform 兼容尚未保存平台的旧国服账户，未知平台不能参与请求。
func AccountPlatform(value string) (string, error) {
	switch strings.TrimSpace(value) {
	case "", PlatformCN:
		return PlatformCN, nil
	case PlatformOS:
		return PlatformOS, nil
	default:
		return "", errors.New("账户平台必须是 cn 或 os")
	}
}

// IsOverseasRegion 只接受原神国际服的四个游戏区服。
func IsOverseasRegion(region string) bool {
	switch region {
	case "os_usa", "os_euro", "os_asia", "os_cht":
		return true
	default:
		return false
	}
}

// HoYoLABCredentials 保存社区账户身份和发送给官方接口的完整 Cookie 值。
type HoYoLABCredentials struct {
	Header string `json:"-"`
	UID    string
	MID    string
}

// ParseHoYoLABCredentials 接受网页 Cookie 值或整行请求头，保留所有字段及令牌原文。
func ParseHoYoLABCredentials(input string) (HoYoLABCredentials, error) {
	header := strings.TrimSpace(input)
	// 在保存前拒绝换行、NUL 等控制字符，使凭据可直接作为单行 HTTP 头发送。
	if strings.IndexFunc(header, unicode.IsControl) >= 0 {
		return HoYoLABCredentials{}, errors.New("请粘贴不含控制字符的单行 HoYoLAB Cookie")
	}
	if name, value, found := strings.Cut(header, ":"); found && strings.EqualFold(name, "Cookie") {
		header = strings.TrimSpace(value)
	}
	// 同一份 Cookie 可以同时含旧版账户号和新版令牌；只在读取身份时合并别名。
	fields := make(map[string]string)
	for _, part := range strings.Split(header, ";") {
		name, value, found := strings.Cut(strings.TrimSpace(part), "=")
		if !found || value == "" {
			continue
		}
		switch name {
		case "ltuid", "ltuid_v2", "account_id", "account_id_v2":
			name = "uid"
		case "ltmid_v2", "account_mid_v2":
			name = "mid"
		case "ltoken", "ltoken_v2", "cookie_token", "cookie_token_v2":
			// 各类令牌的值可以不同，只检查同名令牌是否冲突。
		default:
			continue
		}
		if previous, exists := fields[name]; exists && previous != value {
			return HoYoLABCredentials{}, errors.New("HoYoLAB Cookie 中的账户或登录字段互相冲突，请复制同一账户的请求头")
		}
		fields[name] = value
	}
	// 社区账户号用于去重和防止换号，MID 为可选信息，令牌有效期由官方接口判断。
	if fields["uid"] == "" {
		return HoYoLABCredentials{}, errors.New("HoYoLAB Cookie 缺少账户 ID（ltuid、ltuid_v2、account_id 或 account_id_v2）")
	}
	if fields["ltoken"] == "" && fields["ltoken_v2"] == "" && fields["cookie_token"] == "" && fields["cookie_token_v2"] == "" {
		return HoYoLABCredentials{}, errors.New("HoYoLAB Cookie 缺少登录令牌（ltoken 或 cookie_token，支持 v2 字段）")
	}
	return HoYoLABCredentials{Header: header, UID: fields["uid"], MID: fields["mid"]}, nil
}

// ParseHoYoLABCookie 兼容仅需账户 ID 和 MID 的读取入口。
func ParseHoYoLABCookie(cookie string) (uid, mid string, err error) {
	credentials, err := ParseHoYoLABCredentials(cookie)
	return credentials.UID, credentials.MID, err
}

// BindingRole 对应官方绑定接口返回的角色，字段名在国服和国际服相同。
type BindingRole struct {
	GameUID    string `json:"game_uid"`
	Region     string `json:"region"`
	GameRoleID string `json:"game_role_id"`
	GameBiz    string `json:"game_biz"`
	Nickname   string `json:"nickname"`
	Level      int    `json:"level"`
	IsChosen   bool   `json:"is_chosen"`
	RegionName string `json:"region_name"`
}

// FetchHoYoLABRoles 读取该账户实际绑定的原神角色，区服和游戏 UID 以 HoYoLAB 返回为准。
func FetchHoYoLABRoles(cookie string) ([]BindingRole, error) {
	const endpoint = "https://api-account-os.hoyolab.com/binding/api/getUserGameRolesByCookie?game_biz=hk4e_global"
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Referer", "https://act.hoyolab.com/")
	req.Header.Set("x-rpc-language", "zh-tw")

	// 角色刷新有独立超时，接口失败时由调用方保留上一次有效缓存。
	client := http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 HoYoLAB 角色失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("请求 HoYoLAB 角色失败（HTTP %d）", resp.StatusCode)
	}
	var result struct {
		RetCode *int   `json:"retcode"`
		Message string `json:"message"`
		Data    *struct {
			List []BindingRole `json:"list"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil || result.RetCode == nil {
		return nil, errors.New("HoYoLAB 角色接口返回格式异常")
	}
	if *result.RetCode != 0 {
		return nil, fmt.Errorf("获取 HoYoLAB 角色失败（%d）：%s", *result.RetCode, result.Message)
	}
	if result.Data == nil || result.Data.List == nil {
		return nil, errors.New("HoYoLAB 响应缺少绑定角色列表")
	}
	// 成功返回的空列表表示尚未绑定原神，有条目却缺少身份时不覆盖缓存。
	for _, role := range result.Data.List {
		if role.GameUID == "" || !IsOverseasRegion(role.Region) || (role.GameBiz != "" && role.GameBiz != "hk4e_global") {
			return nil, errors.New("HoYoLAB 返回的原神角色 UID、区服或游戏标识无效")
		}
	}
	return result.Data.List, nil
}
