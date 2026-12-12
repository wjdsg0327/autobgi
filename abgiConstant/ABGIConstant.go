package abgiConstant

import (
	"auto-bgi/config"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
)

// 以下敏感与发布配置通过编译期 -ldflags -X 注入，未注入时在 init() 中回退读取环境变量。
var (
	ABgiKey          = ""
	GetLastVersion   = ""
	ABgiUpdateUrl    = ""
	BgiRunForVersion = ""
)

func init() {
	fallbackEnv := func(dst *string, envName string) {
		*dst = strings.TrimSpace(*dst)
		if *dst == "" {
			*dst = strings.TrimSpace(os.Getenv(envName))
		}
	}
	fallbackEnv(&ABgiKey, "ABGI_KEY")
	fallbackEnv(&GetLastVersion, "ABGI_GET_LAST_VERSION")
	fallbackEnv(&ABgiUpdateUrl, "ABGI_UPDATE_URL")
	fallbackEnv(&BgiRunForVersion, "ABGI_BGI_RUN_FOR_VERSION")
}

var jsPathBase = filepath.Join(config.Cfg.BetterGIAddress, "User", "JsScript")

// JsPath 拼接JavaScript文件路径
func JsPath(path ...string) string {
	var JsPathAll = jsPathBase
	for _, v := range path {

		JsPathAll = filepath.Join(JsPathAll, v)
	}
	// 返回最终拼接完成的路径
	return JsPathAll
}

var httpClient = &http.Client{
	Timeout: 30 * time.Second,
}

func PostJSON(url string, data interface{}, headers map[string]string) ([]byte, int, error) {

	// 1. 序列化 JSON 数据
	jsonBytes, err := json.Marshal(data)
	if err != nil {
		return nil, 0, fmt.Errorf("json 序列化失败: %w", err)
	}

	// 2. 构建请求
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonBytes))
	if err != nil {
		return nil, 0, fmt.Errorf("构建请求失败: %w", err)
	}

	// 3. 设置请求头
	req.Header.Set("Content-Type", "application/json")
	// 合并自定义请求头
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	// 4. 发送请求
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("发送请求失败: %w", err)
	}
	defer resp.Body.Close() // 确保响应体关闭

	// 5. 读取响应体
	buf := new(bytes.Buffer)
	_, err = buf.ReadFrom(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("读取响应失败: %w", err)
	}

	return buf.Bytes(), resp.StatusCode, nil
}

//
//func GetHttp[T any](url string) (T, int, error) {
//	//url = ABgiInfoUrl + url
//	client := resty.New()
//	var t T
//	// Result 会自动将响应体 Unmarshal 到 user 变量中
//	resp, err := client.R().
//		SetHeaders(map[string]string{
//			"Content-Type": "application/json",
//		}).
//		SetResult(&t).
//		Get(url)
//
//	if err == nil {
//		fmt.Printf("状态码: %d\n", resp.StatusCode())
//	}
//	return t, resp.StatusCode(), err
//}

var defaultClient = resty.New().
	SetTimeout(15*time.Second).
	SetHeader("Accept", "application/json")

func GetHttp[T any](url string) (T, int, error) {
	var result T

	resp, err := defaultClient.R().
		SetContext(context.Background()).
		SetResult(&result).
		Get(url)

	if err != nil {
		return result, 0, fmt.Errorf("GET %s: %w", url, err)
	}

	if resp.IsError() {
		return result, resp.StatusCode(), fmt.Errorf(
			"GET %s: HTTP %d: %.500s",
			url,
			resp.StatusCode(),
			resp.String(),
		)
	}

	return result, resp.StatusCode(), nil
}
