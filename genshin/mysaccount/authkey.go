package mysaccount

import (
	"context"
	"crypto/md5"
	cryptorand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// genAuthKeyEndpoint 是米游社国服原神祈愿授权密钥签发接口。
	genAuthKeyEndpoint = "https://api-takumi.mihoyo.com/binding/api/genAuthKey"
	// genAuthKeyLK2Salt 是米游社 Android/iOS LK2 客户端 DS2 的标准盐值。
	genAuthKeyLK2Salt = "6s25p5g3j6w9q3e9"
	// genAuthKeyAppVersion 与移动端米游社接口请求头保持兼容。
	genAuthKeyAppVersion = "2.71.1"
)

// GenAuthKeyRequest 保存签发祈愿授权密钥所需的账户与角色信息。
type GenAuthKeyRequest struct {
	SToken   string
	MID      string
	UID      string
	DeviceID string
	DeviceFP string
	GameUID  string
	Region   string
}

// genAuthKeyResponse 表示米游社签发授权密钥接口的响应结构。
type genAuthKeyResponse struct {
	RetCode json.Number `json:"retcode"`
	Message string      `json:"message"`
	Data    struct {
		AuthKey    string          `json:"authkey"`
		AuthKeyVer json.RawMessage `json:"authkey_ver"`
		SignType   json.RawMessage `json:"sign_type"`
	} `json:"data"`
}

// GenAuthKey 使用米游社移动端 DS2 签名签发标准原神祈愿查询 URL。
func GenAuthKey(ctx context.Context, req GenAuthKeyRequest) (string, error) {
	if ctx == nil {
		return "", errors.New("签发祈愿授权密钥缺少请求上下文")
	}
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("签发祈愿授权密钥已取消：%w", err)
	}
	req.SToken = strings.TrimSpace(req.SToken)
	req.MID = strings.TrimSpace(req.MID)
	req.UID = strings.TrimSpace(req.UID)
	req.DeviceID = strings.TrimSpace(req.DeviceID)
	req.DeviceFP = strings.TrimSpace(req.DeviceFP)
	req.GameUID = strings.TrimSpace(req.GameUID)
	req.Region = strings.TrimSpace(req.Region)
	if req.SToken == "" {
		return "", errors.New("米游社账户缺少 SToken，无法签发祈愿授权密钥")
	}
	if req.GameUID == "" || req.Region == "" {
		return "", errors.New("原神角色 UID 和区服不能为空")
	}
	if err := validAuthKeyCookie("stoken", req.SToken); err != nil {
		return "", err
	}
	if req.MID != "" {
		if err := validAuthKeyCookie("mid", req.MID); err != nil {
			return "", err
		}
	}
	if req.UID != "" {
		if err := validAuthKeyCookie("stuid", req.UID); err != nil {
			return "", err
		}
	}

	// 使用固定字段顺序序列化请求体，确保签名内容与实际发送的 JSON 完全一致。
	payload := struct {
		AuthAppID string `json:"auth_appid"`
		GameBiz   string `json:"game_biz"`
		GameUID   string `json:"game_uid"`
		Region    string `json:"region"`
	}{AuthAppID: "webview_gacha", GameBiz: "hk4e_cn", GameUID: req.GameUID, Region: req.Region}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("序列化祈愿授权请求失败：%w", err)
	}
	bodyText := string(body)
	ds, err := genAuthKeyDS2(bodyText, "")
	if err != nil {
		return "", fmt.Errorf("生成米游社 DS2 签名失败：%w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, genAuthKeyEndpoint, strings.NewReader(bodyText))
	if err != nil {
		return "", fmt.Errorf("创建祈愿授权请求失败：%w", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	request.Header.Set("DS", ds)
	request.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 12) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36 miHoYoBBS/2.71.1")
	request.Header.Set("x-rpc-app_version", genAuthKeyAppVersion)
	request.Header.Set("x-rpc-client_type", "2")
	request.Header.Set("x-rpc-device_id", req.DeviceID)
	request.Header.Set("x-rpc-device_fp", req.DeviceFP)
	request.Header.Set("x-rpc-game_biz", "hk4e_cn")
	request.Header.Set("x-rpc-language", "zh-cn")
	request.Header.Set("x-rpc-platform", "android")
	cookie := []string{"stoken=" + req.SToken}
	if req.MID != "" {
		cookie = append(cookie, "mid="+req.MID)
	}
	if req.UID != "" {
		cookie = append(cookie, "stuid="+req.UID)
	}
	request.Header.Set("Cookie", strings.Join(cookie, "; "))

	// 调用使用独立超时的纯 Go HTTP 客户端，且不会记录凭据或授权密钥。
	client := &http.Client{Timeout: 20 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("请求米游社签发祈愿授权密钥失败：%w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("米游社签发祈愿授权密钥失败（HTTP %d）", response.StatusCode)
	}
	var result genAuthKeyResponse
	decoder := json.NewDecoder(io.LimitReader(response.Body, 1<<20))
	decoder.UseNumber()
	if err := decoder.Decode(&result); err != nil {
		return "", errors.New("米游社签发祈愿授权密钥接口返回格式异常")
	}
	retCode, err := result.RetCode.Int64()
	if err != nil {
		return "", errors.New("米游社签发祈愿授权密钥接口缺少有效 retcode")
	}
	if retCode != 0 {
		switch retCode {
		case -100, 10001:
			return "", fmt.Errorf("米游社 SToken 已失效或登录状态异常（retcode=%d），请重新登录后重试", retCode)
		default:
			return "", fmt.Errorf("米游社拒绝签发祈愿授权密钥（retcode=%d），请检查账户状态或稍后重试", retCode)
		}
	}
	authKeyVer, okVer := authKeyResponseValue(result.Data.AuthKeyVer)
	signType, okSignType := authKeyResponseValue(result.Data.SignType)
	if result.Data.AuthKey == "" || !okVer || !okSignType {
		return "", errors.New("米游社签发成功，但响应缺少有效的 authkey、authkey_ver 或 sign_type")
	}
	return buildGachaWishURL(authKeyVer, signType, req.Region, result.Data.AuthKey)
}

// validAuthKeyCookie 拒绝控制字符等无效 Cookie 值，避免凭据注入其他请求头。
func validAuthKeyCookie(name, value string) error {
	if (&http.Cookie{Name: name, Value: value}).Valid() != nil {
		return fmt.Errorf("米游社账户的 %s 字段不是有效 Cookie 值", name)
	}
	return nil
}

// genAuthKeyDS2 按移动端 DS2 规则对原始请求体和排序后的查询串共同签名。
func genAuthKeyDS2(body, query string) (string, error) {
	if query != "" {
		parts := strings.Split(query, "&")
		sort.Strings(parts)
		query = strings.Join(parts, "&")
	}
	randomValue, err := cryptorand.Int(cryptorand.Reader, big.NewInt(100000))
	if err != nil {
		return "", fmt.Errorf("生成 DS2 随机数失败：%w", err)
	}
	timestamp := time.Now().Unix()
	random := randomValue.Int64() + 100000
	material := fmt.Sprintf("salt=%s&t=%d&r=%d&b=%s&q=%s", genAuthKeyLK2Salt, timestamp, random, body, query)
	sum := md5.Sum([]byte(material))
	return fmt.Sprintf("%d,%d,%s", timestamp, random, hex.EncodeToString(sum[:])), nil
}

// authKeyResponseValue 将响应里的字符串或整数版本字段统一转换成 URL 参数值。
func authKeyResponseValue(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", false
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text, text != ""
	}
	var number json.Number
	if err := json.Unmarshal(raw, &number); err == nil {
		if _, err := strconv.ParseFloat(number.String(), 64); err == nil {
			return number.String(), true
		}
	}
	return "", false
}

// buildGachaWishURL 按祈愿记录接口约定顺序编码授权参数与签发密钥。
func buildGachaWishURL(authKeyVer, signType, region, authKey string) (string, error) {
	query := "authkey_ver=" + url.QueryEscape(authKeyVer) +
		"&sign_type=" + url.QueryEscape(signType) +
		"&auth_appid=webview_gacha&init_type=301&gacha_id=&lang=zh-cn&device_type=pc&game_biz=hk4e_cn&region=" + url.QueryEscape(region) +
		"&authkey=" + url.QueryEscape(authKey)
	return "https://public-operation-hk4e.mihoyo.com/gacha_info/api/getGachaLog?" + query, nil
}
