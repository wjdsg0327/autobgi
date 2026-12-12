package Mihoyo

import (
	"auto-bgi/autoLog"
	"auto-bgi/genshin/mysaccount"
	"crypto/md5"
	crand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	passportQRAppID      = "bll8iq97cem8"
	passportQRAppVersion = "2.104.0"
	passportDSalt        = "JwYDpKvLj6MrMqqYU6jTKF17KNO2PXoS"
	passportDeviceName   = "Xiaomi MI 6"
	passportDeviceModel  = "Mi 6"
)

var (
	httpClient = &http.Client{
		Timeout: 20 * time.Second,
	}
	loginResultPath = "mihoyo_login_result.txt"
	// 通行证 SDK 的运行标识在程序启动时生成，同一进程的换票沿用此值。
	passportLifecycleID = randomDeviceID()
)

func logMysInfof(template string, args ...interface{}) {
	if autoLog.Sugar != nil {
		autoLog.Sugar.Infof(template, args...)
	}
}

// logMysErrorf 记录本地扫码失败原因，上游传输错误在请求层已脱敏。
func logMysErrorf(template string, args ...interface{}) {
	if autoLog.Sugar != nil {
		autoLog.Sugar.Errorf(template, args...)
	}
}

func randomStringFromAlphabet(n int, alphabet string) string {
	if n <= 0 || alphabet == "" {
		return ""
	}
	random := make([]byte, n)
	if _, err := crand.Read(random); err != nil {
		seed := time.Now().UnixNano()
		for i := range random {
			random[i] = byte(seed >> (uint(i%8) * 8))
		}
	}
	result := make([]byte, n)
	for i, value := range random {
		result[i] = alphabet[int(value)%len(alphabet)]
	}
	return string(result)
}

func randomDeviceID() string {
	data := make([]byte, 16)
	if _, err := crand.Read(data); err != nil {
		fallback := randomStringFromAlphabet(32, "0123456789abcdef")
		return strings.ToUpper(fmt.Sprintf(
			"%s-%s-%s-%s-%s",
			fallback[0:8],
			fallback[8:12],
			fallback[12:16],
			fallback[16:20],
			fallback[20:32],
		))
	}
	data[6] = (data[6] & 0x0f) | 0x40
	data[8] = (data[8] & 0x3f) | 0x80
	return strings.ToUpper(fmt.Sprintf(
		"%x-%x-%x-%x-%x",
		data[0:4],
		data[4:6],
		data[6:8],
		data[8:10],
		data[10:16],
	))
}

func md5Hex(value string) string {
	hash := md5.Sum([]byte(value))
	return hex.EncodeToString(hash[:])
}

func passportDS(body string) string {
	timestamp := time.Now().Unix()
	random := randomStringFromAlphabet(6, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ")
	hash := md5Hex(fmt.Sprintf("salt=%s&t=%d&r=%s&b=%s&q=", passportDSalt, timestamp, random, body))
	return fmt.Sprintf("%d,%s,%s", timestamp, random, hash)
}

func passportDeviceFP(deviceID string) string {
	fingerprint := md5Hex(strings.ToLower(strings.TrimSpace(deviceID)))
	return fingerprint[:13]
}

func valueToString(v interface{}) string {
	switch value := v.(type) {
	case string:
		return value
	case float64:
		return strconv.FormatInt(int64(value), 10)
	case json.Number:
		return value.String()
	case nil:
		return ""
	default:
		return ""
	}
}

func firstNotEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func passportAppQRRequest(endpoint string, deviceID string, payload interface{}) (mysaccount.PassportResponse, error) {
	body := []byte("{}")
	if payload != nil {
		var err error
		body, err = json.Marshal(payload)
		if err != nil {
			return mysaccount.PassportResponse{}, err
		}
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(string(body)))
	if err != nil {
		return mysaccount.PassportResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("DS", passportDS(string(body)))
	req.Header.Set("x-rpc-aigis", "")
	req.Header.Set("x-rpc-app_id", passportQRAppID)
	req.Header.Set("x-rpc-app_version", passportQRAppVersion)
	req.Header.Set("x-rpc-channel", "appstore")
	req.Header.Set("x-rpc-client_type", "2")
	req.Header.Set("x-rpc-device_fp", passportDeviceFP(deviceID))
	req.Header.Set("x-rpc-device_id", deviceID)
	req.Header.Set("x-rpc-device_model", passportDeviceModel)
	req.Header.Set("x-rpc-device_name", passportDeviceName)
	req.Header.Set("x-rpc-game_biz", "bbs_cn")
	req.Header.Set("x-rpc-sdk_version", "1.3.1.2")
	req.Header.Set("x-rpc-sys_version", "12")
	req.Header.Set("User-Agent", "okhttp/4.8.0")

	return mysaccount.RequestPassport(httpClient, req, logMysInfof)
}

func FetchQRCode(appID int) (ticket string, qrURL string, device string, err error) {
	_ = appID
	device = randomDeviceID()
	response, err := passportAppQRRequest(
		"https://passport-api.mihoyo.com/account/ma-cn-passport/app/createQRLogin",
		device,
		nil,
	)
	if err != nil {
		return "", "", "", err
	}
	if valueToString(response.Body["retcode"]) != "0" {
		return "", "", "", fmt.Errorf(
			"获取二维码失败: retcode=%s message=%s",
			valueToString(response.Body["retcode"]),
			valueToString(response.Body["message"]),
		)
	}

	data, _ := response.Body["data"].(map[string]interface{})
	qrURL = valueToString(data["url"])
	ticket = valueToString(data["ticket"])
	if qrURL == "" {
		return "", "", "", errors.New("获取二维码URL失败")
	}
	if ticket == "" {
		parsedURL, parseErr := url.Parse(qrURL)
		if parseErr != nil {
			return "", "", "", errors.New("无效的二维码Ticket")
		}
		ticket = parsedURL.Query().Get("ticket")
	}
	if ticket == "" {
		return "", "", "", errors.New("无效的二维码Ticket")
	}
	return ticket, qrURL, device, nil
}

func PollQRStatus(appID int, ticket string, device string) (string, error) {
	status, result, err := QueryQRStatus(appID, ticket, device)
	if err != nil {
		return "", err
	}
	if status != qrStatusSuccess {
		return "", fmt.Errorf("二维码尚未确认: %s", status)
	}
	return result, nil
}

const (
	qrStatusPending = "pending"
	qrStatusScanned = "scanned"
	qrStatusSuccess = "success"
	qrStatusExpired = "expired"
	// 已取消和凭据兑换失败都是终态，继续查询一次性二维码会丢失首次错误。
	qrStatusCancelled = "cancelled"
	qrStatusFailed    = "failed"
)

func QueryQRStatus(appID int, ticket string, device string) (status string, result string, err error) {
	return queryQRStatus(appID, ticket, device, true)
}

// QueryQRStatusTemporary 查询新增账户二维码，但不覆盖旧版根目录登录结果文件。
func QueryQRStatusTemporary(appID int, ticket string, device string) (status string, result string, err error) {
	return queryQRStatus(appID, ticket, device, false)
}

// queryQRStatus 统一处理二维码状态，并由 persist 控制是否写入旧版登录结果文件。
func queryQRStatus(appID int, ticket string, device string, persist bool) (status string, result string, err error) {
	_ = appID
	response, err := passportAppQRRequest(
		"https://passport-api.mihoyo.com/account/ma-cn-passport/app/queryQRLoginStatus",
		device,
		map[string]interface{}{"ticket": ticket},
	)
	if err != nil {
		// 查询前的断网可以重试；协议错误需要保留现场，交给用户重新扫码。
		if errors.Is(err, mysaccount.ErrPassportUnavailable) {
			return "", "", err
		}
		return qrStatusFailed, "", err
	}

	retcode := valueToString(response.Body["retcode"])
	// 仅将明确的过期码视为过期；参数错误、服务端错误应显示自己的原因。
	switch retcode {
	case "-106", "-3501":
		return qrStatusExpired, "", nil
	case "-3505":
		return qrStatusCancelled, "", nil
	case "0":
		// 成功响应中的 status 区分等待、已扫码和确认授权。
	default:
		return qrStatusFailed, "", fmt.Errorf("查询扫码状态失败（retcode=%s，%s）", retcode, valueToString(response.Body["message"]))
	}
	data, ok := response.Body["data"].(map[string]interface{})
	if !ok {
		return qrStatusFailed, "", errors.New("二维码状态返回缺少 data")
	}
	switch strings.ToLower(valueToString(data["status"])) {
	case "confirmed":
		// 确认后的账号解析与换票交给账户模块，复用本次扫码的设备和签名配置。
		exchange := mysaccount.PassportExchange{
			Client: httpClient, DeviceID: device, DeviceFP: passportDeviceFP(device),
			DeviceName: passportDeviceName, DeviceModel: passportDeviceModel, AppID: passportQRAppID,
			LifecycleID: passportLifecycleID, Sign: passportDS, Logf: logMysInfof,
		}
		loginResult, loginErr := exchange.CompletePassportLogin(response)
		if loginErr != nil {
			return qrStatusFailed, "", fmt.Errorf("手机已确认，%w", loginErr)
		}
		if persist {
			if err := os.WriteFile(loginResultPath, []byte(loginResult), 0644); err != nil {
				return "", "", err
			}
		}
		return qrStatusSuccess, loginResult, nil
	case "scanned", "scannedwaitingconfirmation":
		return qrStatusScanned, "", nil
	case "expired":
		return qrStatusExpired, "", nil
	case "cancelled", "canceled":
		return qrStatusCancelled, "", nil
	case "created", "init", "pending":
		return qrStatusPending, "", nil
	default:
		// 协议新增状态时给出诊断，避免一直显示等待扫码。
		return qrStatusFailed, "", errors.New("米游社返回了未知的二维码状态")
	}
}
