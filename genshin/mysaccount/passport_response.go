package mysaccount

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// PassportResponse 将米哈游 JSON 与响应头分开保存，只有服务端可以读取 Cookie 值。
type PassportResponse struct {
	Body    map[string]any
	Cookies []*http.Cookie
}

// 只记录协议字段名与已知业务消息，未知自由文本可能回显请求中的敏感数据。
var passportFieldName = regexp.MustCompile("^[a-zA-Z_][a-zA-Z0-9_]{0,48}$")

// passportStatusName 只允许二维码协议中的状态写入诊断日志，未知状态统一显示为 unknown。
var passportStatusName = map[string]bool{
	"created": true, "init": true, "pending": true, "scanned": true,
	"scannedwaitingconfirmation": true, "confirmed": true, "expired": true,
	"cancelled": true, "canceled": true,
}

// ErrPassportUnavailable 表示传输中断，确认授权前可以继续查询原二维码。
var ErrPassportUnavailable = errors.New("暂时无法连接米哈游")

// passportNumber 读取整数字段，支持服务端返回的 JSON 数字和数字字符串。
func passportNumber(v any) string {
	var raw string
	switch n := v.(type) {
	case json.Number:
		raw = n.String()
	case string:
		raw = n
	}
	if _, err := strconv.ParseInt(raw, 10, 64); err != nil {
		return ""
	}
	return raw
}

// passportMessage 限定可在页面和日志内展示的上游消息，未知原因由 HTTP 状态、retcode 和字段信息标识。
func passportMessage(raw any) string {
	message, _ := raw.(string)
	switch strings.TrimSpace(message) {
	case "", "OK", "ok", "系统请求失败，请返回重试", "系统异常", "二维码已过期", "二维码已失效", "用户取消扫码", "登录状态失效，请重新登录", "登录失效，请重新登录":
		return strings.TrimSpace(message)
	default:
		return "米哈游返回了未识别的消息"
	}
}

// passportFieldList 只列出字段名，不记录用户资料、票据、二维码链接或其他响应值。
func passportFieldList(fields map[string]any) []string {
	names := make([]string, 0, len(fields))
	for name := range fields {
		if passportFieldName.MatchString(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// RequestPassport 统一读取扫码和换票响应，诊断只保留路径末段、状态、已脱敏的协议字段。
func RequestPassport(client *http.Client, req *http.Request, logf func(string, ...any)) (result PassportResponse, err error) {
	operation := path.Base(req.URL.Path)
	// 连接超时、非 JSON 网关响应等错误也能由同一个关键词定位。
	defer func() {
		if err != nil && logf != nil {
			logf("米游社扫码诊断 接口=%s 错误=%v", operation, err)
		}
	}()
	// 上游重定向不应携带用户 Cookie、查询参数或 Referer 离开当前接口。
	if client == nil {
		client = http.DefaultClient
	}
	local := *client
	local.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := local.Do(req)
	if err != nil {
		return result, fmt.Errorf("%s 网络请求失败：%w", operation, ErrPassportUnavailable)
	}
	defer res.Body.Close()
	// 限制异常网关响应的读取长度。所有错误信息都只引用固定接口名和状态。
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(raw) > limit {
		return result, fmt.Errorf("%s 读取响应失败（HTTP %d）", operation, res.StatusCode)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&result.Body); err != nil || result.Body == nil || !json.Valid(raw) {
		return result, fmt.Errorf("%s 响应不是有效 JSON 对象（HTTP %d，%d 字节）", operation, res.StatusCode, len(raw))
	}
	// 先提取返回头，再用白名单文案和数字替代不受信任的上游错误信息。
	result.Cookies = res.Cookies()
	result.Body["message"] = passportMessage(result.Body["message"])
	code := passportNumber(result.Body["retcode"])
	result.Body["retcode"] = code
	data, _ := result.Body["data"].(map[string]any)
	status, _ := data["status"].(string)
	// 只显示已知状态，协议新增或异常文本统一记为 unknown。
	if !passportStatusName[strings.ToLower(status)] {
		status = "unknown"
	}
	// token_type 可区分扫码返回的不同票据。Set-Cookie 只列名称，具体内容始终留在内存中。
	var cookieNames, tokenTypes []string
	for _, cookie := range result.Cookies {
		if passportFieldName.MatchString(cookie.Name) {
			cookieNames = append(cookieNames, cookie.Name)
		}
	}
	items, _ := data["tokens"].([]any)
	for _, item := range items {
		entry, _ := item.(map[string]any)
		if kind := passportNumber(entry["token_type"]); kind != "" {
			tokenTypes = append(tokenTypes, kind)
		}
	}
	token, _ := data["token"].(map[string]any)
	userInfo, _ := data["user_info"].(map[string]any)
	if logf != nil {
		logf("米游社扫码诊断 接口=%s HTTP=%d bytes=%d retcode=%s status=%s message=%s fields=%v data_fields=%v user_info_fields=%v token_fields=%v token_types=%v set_cookie_names=%v", operation, res.StatusCode, len(raw), code, status, result.Body["message"], passportFieldList(result.Body), passportFieldList(data), passportFieldList(userInfo), passportFieldList(token), tokenTypes, cookieNames)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return result, fmt.Errorf("%s HTTP %d，retcode=%s", operation, res.StatusCode, code)
	}
	if code == "" {
		return result, errors.New(operation + " 响应缺少有效 retcode")
	}
	return result, nil
}
