package mysaccount

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// passportToken 同时保留字段名与实际签发值，避免丢失响应头声明的凭据版本。
type passportToken struct {
	name, value string
}

// passportIdentity 核对响应体和 Set-Cookie 中同一身份的全部别名，防止拼接不同账户的凭据。
func passportIdentity(fields, userInfo map[string]string, aliases ...string) (string, error) {
	var identity string
	for _, key := range aliases {
		for _, candidate := range []string{userInfo[key], fields[key]} {
			if candidate == "" {
				continue
			}
			if identity != "" && identity != candidate {
				return "", fmt.Errorf("扫码响应中的账号字段 %s 不一致", key)
			}
			identity = candidate
		}
	}
	return identity, nil
}

// passportCredential 只接受可直接写入 Cookie 的单个有效值，避免把对象或组合字符串当成票据。
func passportCredential(raw any) string {
	value, ok := raw.(string)
	if !ok || value == "" || strings.ContainsRune(value, ' ') {
		return ""
	}
	if (&http.Cookie{Name: "value", Value: value}).Valid() != nil {
		return ""
	}
	return value
}

// readPassportFields 合并已知字段，优先保留有效的已有结果，兼容服务端将账号 ID 返回为整数。
func readPassportFields(values map[string]string, fields map[string]any, keys ...string) {
	for _, key := range keys {
		value := fields[key]
		if num, ok := value.(json.Number); ok && (key == "aid" || key == "uid" || key == "account_id") {
			value = num.String()
		}
		if parsed := passportCredential(value); parsed != "" && values[key] == "" {
			values[key] = parsed
		}
	}
}

// tokenFields 区分按名返回的票据和仅按 token_type 标识的列表项。
func tokenFields(response PassportResponse) map[string]string {
	fields := make(map[string]string)
	// HTTP 头明确给出写入 Cookie 时应使用的字段名。
	for _, cookie := range response.Cookies {
		if value := passportCredential(cookie.Value); value != "" && fields[cookie.Name] == "" {
			fields[cookie.Name] = value
		}
	}
	data, _ := response.Body["data"].(map[string]any)
	nested, _ := data["data"].(map[string]any)
	names := []string{"stoken", "stoken_v2", "ltoken", "ltoken_v2", "cookie_token", "cookie_token_v2"}
	for _, object := range []map[string]any{data, nested, response.Body} {
		readPassportFields(fields, object, names...)
	}
	// 通行证用 1、2、4 标识 SToken、LToken 和 Cookie Token，具名的其他票据不可混用。
	items, _ := data["tokens"].([]any)
	for _, item := range items {
		token, _ := item.(map[string]any)
		name, _ := token["name"].(string)
		name = strings.ToLower(name)
		if name == "" {
			switch passportNumber(token["token_type"]) {
			case "1":
				name = "stoken"
			case "2":
				name = "ltoken"
			case "4":
				name = "cookie_token"
			}
		}
		switch name {
		case "stoken", "stoken_v2", "ltoken", "ltoken_v2", "cookie_token", "cookie_token_v2":
			if value := passportCredential(token["token"]); value != "" && fields[name] == "" {
				fields[name] = value
			}
		}
	}
	return fields
}

// namedPassportToken 优先采用明确的 V2 字段，兼容通用字段携带 v2_ 前缀的旧协议。
func namedPassportToken(fields map[string]string, name string) passportToken {
	if value := fields[name+"_v2"]; value != "" {
		return passportToken{name + "_v2", value}
	}
	value := fields[name]
	if strings.HasPrefix(value, "v2_") {
		name += "_v2"
	}
	return passportToken{name, value}
}

// PassportExchange 沿用本次扫码的设备信息与签名函数，同一进程的换票请求共用 SDK 生命周期 ID。
type PassportExchange struct {
	Client      *http.Client
	DeviceID    string
	DeviceFP    string
	DeviceName  string
	DeviceModel string
	AppID       string
	LifecycleID string
	Sign        func(string) string
	Logf        func(string, ...any)
}

// exchangeToken 将本次扫码获得的 SToken 换为指定的 V2 网页凭据。
func (p PassportExchange) exchangeToken(field, uid, mid, stoken string) (passportToken, error) {
	kind := 2
	if field == "cookie_token" {
		kind = 4
	}
	// 换票必须使用与请求体一致的 DS 签名，缺少签名函数时直接返回可诊断错误。
	if p.Sign == nil {
		return passportToken{}, errors.New("通行证换票缺少 DS 签名函数")
	}
	// 与 SDK 相同的 JSON 转义和字段顺序；签名和 HTTP 请求复用同一份序列化结果。
	payload := struct {
		Destination int            `json:"dst_token_type"`
		Source      map[string]any `json:"src_token"`
		MID         string         `json:"mid"`
	}{Destination: kind, Source: map[string]any{"token": stoken, "token_type": 1}, MID: mid}
	raw, err := json.Marshal(payload)
	if err != nil {
		return passportToken{}, err
	}
	body := strings.NewReplacer("=", "\\u003d", "'", "\\u0027").Replace(string(raw))
	req, err := http.NewRequest(http.MethodPost, "https://passport-api.mihoyo.com/account/ma-cn-session/app/exchange", strings.NewReader(body))
	if err != nil {
		return passportToken{}, err
	}
	// 通行证 2.44.0 的换票请求使用扫码设备和新的 SDK 版本声明。
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("DS", p.Sign(body))
	req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 12) Mobile miHoYoBBS/2.119.0")
	req.Header.Set("x-rpc-app_version", "2.119.0")
	req.Header.Set("x-rpc-client_type", "2")
	req.Header.Set("x-rpc-app_id", p.AppID)
	req.Header.Set("x-rpc-device_fp", url.PathEscape(p.DeviceFP))
	req.Header.Set("x-rpc-device_name", url.PathEscape(p.DeviceName))
	req.Header.Set("x-rpc-device_model", url.PathEscape(p.DeviceModel))
	req.Header.Set("x-rpc-device_id", p.DeviceID)
	req.Header.Set("x-rpc-game_biz", "bbs_cn")
	req.Header.Set("x-rpc-sys_version", "12")
	req.Header.Set("x-rpc-sdk_version", "2.44.0")
	req.Header.Set("x-rpc-account_version", "2.44.0")
	req.Header.Set("x-rpc-lifecycle_id", p.LifecycleID)
	result, err := RequestPassport(p.Client, req, p.Logf)
	if err != nil {
		return passportToken{}, err
	}
	if result.Body["retcode"] != "0" {
		return passportToken{}, fmt.Errorf("field=%s retcode=%s message=%s", field, result.Body["retcode"], result.Body["message"])
	}
	// 新接口的凭据位于 data.token.token。即使值没有版本前缀，也必须使用 V2 Cookie 名称。
	data, _ := result.Body["data"].(map[string]any)
	token, _ := data["token"].(map[string]any)
	value := passportCredential(token["token"])
	if value == "" || (token["token_type"] != nil && passportNumber(token["token_type"]) != fmt.Sprint(kind)) {
		return passportToken{}, fmt.Errorf("通行证未签发有效的 %s", field)
	}
	// 某些版本会在换票时再次返回账号身份，拒绝保存与扫码账号不相符的响应。
	info, _ := data["user_info"].(map[string]any)
	identity := map[string]string{}
	readPassportFields(identity, info, "aid", "mid")
	if (identity["aid"] != "" && identity["aid"] != uid) || (identity["mid"] != "" && identity["mid"] != mid) {
		return passportToken{}, fmt.Errorf("换取 %s 的账号与扫码确认不一致", field)
	}
	return passportToken{field + "_v2", value}, nil
}

// CompletePassportLogin 先收齐本次确认已下发的凭据，仅在缺项时向米哈游申请兑换。
func (p PassportExchange) CompletePassportLogin(response PassportResponse) (string, error) {
	fields := tokenFields(response)
	data, _ := response.Body["data"].(map[string]any)
	userInfo, _ := data["user_info"].(map[string]any)
	identity := map[string]string{}
	readPassportFields(identity, userInfo, "aid", "uid", "account_id", "mid")
	// 支持旧版和 V2 的账号字段，确认与响应头一致后再向服务器申请新票。
	uid, err := passportIdentity(fields, identity, "aid", "uid", "account_id", "account_id_v2", "ltuid_v2", "ltuid", "stuid", "login_uid")
	if err != nil {
		return "", err
	}
	mid, err := passportIdentity(fields, identity, "mid", "account_mid_v2", "ltmid_v2")
	if err != nil {
		return "", err
	}
	stoken := namedPassportToken(fields, "stoken").value
	if uid == "" || mid == "" || stoken == "" {
		return "", fmt.Errorf("扫码已确认，缺少社区凭据（uid=%t mid=%t stoken=%t）", uid != "", mid != "", stoken != "")
	}
	// 分别处理两种令牌；全部齐备之后才交给保存账户的入口。
	var tokens []passportToken
	for _, name := range []string{"ltoken", "cookie_token"} {
		got := namedPassportToken(fields, name)
		if got.value == "" {
			var err error
			got, err = p.exchangeToken(name, uid, mid, stoken)
			if err != nil {
				return "", fmt.Errorf("获取 %s 失败：%w", name, err)
			}
		}
		tokens = append(tokens, got)
	}
	lt, ct := tokens[0], tokens[1]
	// 账号 ID、MID 和令牌使用对应版本的名称，保留历史签到工具需要的通用 mid。
	cookie := []string{lt.name + "=" + lt.value, ct.name + "=" + ct.value, "mid=" + mid}
	if lt.name == "ltoken_v2" {
		cookie = append(cookie, "ltuid_v2="+uid, "ltmid_v2="+mid)
	} else {
		cookie = append(cookie, "ltuid="+uid)
	}
	if ct.name == "cookie_token_v2" {
		cookie = append(cookie, "account_id_v2="+uid, "account_mid_v2="+mid)
	} else {
		cookie = append(cookie, "account_id="+uid)
	}
	sk := []string{"stuid=" + uid, "stoken=" + stoken, lt.name + "=" + lt.value, "mid=" + mid, "device_id=" + p.DeviceID, "device_fp=" + p.DeviceFP}
	return strings.Join(cookie, ";") + "\n" + strings.Join(sk, ";"), nil
}
