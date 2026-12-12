package mysaccount

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ErrHoYoLABVerification 交由账户任务标记为验证码状态，引导用户完成官方验证。
var ErrHoYoLABVerification = errors.New("请前往 HoYoLAB 原神签到页完成人工验证")

// SignHoYoLABGenshin 按 HoYoLAB 账户参加原神每日签到，无需指定角色 UID。
func SignHoYoLABGenshin(ctx context.Context, cookie string) (string, error) {
	const endpoint = "https://sg-act-public-api.hoyolab.com/event/sol/sign?lang=zh-tw"
	const payload = `{"act_id":"e202102251931481"}`
	// 签到也按账户中心相同的规则读取混合版本字段和请求头前缀。
	credentials, err := ParseHoYoLABCredentials(cookie)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(payload))
	if err != nil {
		return "", err
	}
	// 活动 ID 和游戏标识对应 HoYoLAB 原神签到页，凭据只提交给固定活动域名。
	req.Header.Set("Cookie", credentials.Header)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Referer", "https://act.hoyolab.com/")
	req.Header.Set("x-rpc-signgame", "hk4e")
	req.Header.Set("x-rpc-language", "zh-tw")
	client := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("HoYoLAB 原神签到请求失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HoYoLAB 原神签到请求失败（HTTP %d）", resp.StatusCode)
	}

	// 官方验证挑战也可能返回 retcode=0，必须先检查挑战状态再登记成功。
	type challenge struct {
		IsRisk  bool   `json:"is_risk"`
		GT      string `json:"gt"`
		Success int    `json:"success"`
	}
	var result struct {
		RetCode *int   `json:"retcode"`
		Message string `json:"message"`
		Data    *struct {
			challenge
			GTResult *challenge `json:"gt_result"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil || result.RetCode == nil {
		return "", errors.New("HoYoLAB 原神签到响应格式异常")
	}
	switch *result.RetCode {
	case -5003:
		return "国际服原神今日已签到", nil
	case -100:
		return "", errors.New("HoYoLAB 登录已失效，请替换国际服 Cookie")
	case 0:
		if result.Data == nil {
			return "", errors.New("HoYoLAB 未返回原神签到结果")
		}
		// 同时兼容直接返回挑战字段和将其放入 gt_result 的响应。
		check := result.Data
		if (check.GTResult != nil && check.GTResult.IsRisk) || check.IsRisk || check.GT != "" || check.Success == 1 {
			return "", ErrHoYoLABVerification
		}
		return "国际服原神每日签到成功", nil
	default:
		return "", fmt.Errorf("HoYoLAB 原神签到失败（%d）：%s", *result.RetCode, result.Message)
	}
}
