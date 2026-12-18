package GachaLog

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// heyboxExportPayload 表示小黑盒导出的 UIGF JSON 外层结构。
type heyboxExportPayload struct {
	// Info 保存导出元数据，目前用于补全缺失的 UID。
	Info struct {
		UID string `json:"uid"`
	} `json:"info"`
	// List 保存全部祈愿记录，字段格式兼容米游社接口。
	List []apiRecord `json:"list"`
}

// heyboxClient 将一次性导出的 JSON 记录适配为现有的分页客户端。
type heyboxClient struct {
	// records 保存经过基本校验后的导出记录。
	records []apiRecord
	// uid 保存导出文件中的账号 UID。
	uid string
	// region 保存本地导入记录使用的区域标识。
	region string
}

// heyboxExportHost 是小黑盒祈愿导出服务的固定域名，避免将同步接口变成任意 URL 代理。
const heyboxExportHost = "imgheybox.max-c.com"

// isHeyboxExportURL 判断输入是否为受支持的小黑盒祈愿导出链接。
func isHeyboxExportURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme != "https" || !strings.EqualFold(parsed.Hostname(), heyboxExportHost) {
		return false
	}
	// 仅接受默认 HTTPS 端口，避免借助固定域名访问其他端口的服务。
	if parsed.Port() != "" && parsed.Port() != "443" {
		return false
	}
	// 小黑盒当前使用 /genshin_user_lottery/ 目录，后缀检查兼容未来目录下的 JSON 文件。
	return strings.HasSuffix(strings.ToLower(parsed.Path), ".json") && strings.Contains(parsed.Path, "/genshin_user_lottery/")
}

// NewHeyboxClient 下载并解析小黑盒导出的 UIGF JSON。
func NewHeyboxClient(ctx context.Context, rawURL string) (gachaClient, error) {
	if !isHeyboxExportURL(rawURL) {
		return nil, ErrInvalidWishURL
	}
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, ErrInvalidWishURL
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, &gachaError{Kind: errorResponse, Stage: "create_export_request", Cause: err}
	}
	// 仅允许继续访问同一小黑盒域名，避免导出链接重定向为任意地址。
	httpClient := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(redirectRequest *http.Request, _ []*http.Request) error {
			if !isHeyboxExportURL(redirectRequest.URL.String()) {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	response, err := httpClient.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &gachaError{Kind: errorUpstreamNet, Stage: "download_export", Cause: err}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, &gachaError{Kind: errorUpstreamHTTP, Stage: "download_export", HTTPStatus: response.StatusCode}
	}

	var payload heyboxExportPayload
	// 限制单个导出文件大小，防止异常响应占用过多内存。
	decoder := json.NewDecoder(io.LimitReader(response.Body, 64<<20))
	if err := decoder.Decode(&payload); err != nil {
		return nil, &gachaError{Kind: errorResponse, Stage: "decode_export", Cause: err}
	}
	if len(payload.List) == 0 {
		return nil, ErrNoWishData
	}
	uid := strings.TrimSpace(payload.Info.UID)
	normalized := make([]apiRecord, 0, len(payload.List))
	// 统一补齐记录字段，并在入库前固定账号边界。
	for _, item := range payload.List {
		// 导出记录通常自带 UID；缺失时使用 info.uid 补全，兼容部分旧版本导出文件。
		if strings.TrimSpace(item.UID) == "" {
			item.UID = uid
		}
		// UIGF 标准字段在少数导出器中仅保留 uigf_gacha_type，这里回退到它以保持卡池可识别。
		if strings.TrimSpace(item.GachaType) == "" {
			item.GachaType = strings.TrimSpace(item.UIGFGachaType)
		}
		if uid == "" {
			uid = strings.TrimSpace(item.UID)
		}
		if strings.TrimSpace(item.UID) == "" {
			continue
		}
		normalized = append(normalized, item)
	}
	if len(normalized) == 0 || uid == "" {
		return nil, &gachaError{Kind: errorResponse, Stage: "validate_export", Cause: errors.New("missing uid")}
	}
	// 仅保留当前账号记录，避免错误导出文件混入其他账号数据。
	for _, item := range normalized {
		if strings.TrimSpace(item.UID) != uid {
			return nil, &gachaError{Kind: errorUIDMismatch, Stage: "validate_export"}
		}
	}
	return &heyboxClient{records: normalized, uid: uid, region: "cn_gf01"}, nil
}

// Region 返回小黑盒导入记录的默认国服区域。
func (c *heyboxClient) Region() string { return c.region }

// IsFullSync 表示小黑盒文件是静态全量数据，不应使用在线接口的增量早停规则。
func (c *heyboxClient) IsFullSync() bool { return true }

// Fetch 按卡池和页码切分静态导出记录，复用现有增量同步流程。
func (c *heyboxClient) Fetch(_ context.Context, request fetchQuery) ([]apiRecord, string, error) {
	// 静态导出文件没有远端分页参数，仍按现有客户端约定修正分页边界。
	if request.Page < 1 {
		request.Page = 1
	}
	if request.Size < 1 {
		request.Size = 20
	}
	// 先按卡池筛选，角色活动祈愿同时兼容官方使用的 301 和 400 类型。
	filtered := make([]apiRecord, 0)
	for _, item := range c.records {
		gachaType, err := strconv.Atoi(strings.TrimSpace(item.GachaType))
		if err != nil {
			continue
		}
		if request.Pool == PoolCharacter && (gachaType == PoolCharacter || gachaType == 400) {
			filtered = append(filtered, item)
			continue
		}
		if request.Pool != PoolCharacter && gachaType == request.Pool {
			filtered = append(filtered, item)
		}
	}
	// 将筛选后的静态列表切成与米游社接口一致的分页结果。
	start := (request.Page - 1) * request.Size
	if start >= len(filtered) {
		return []apiRecord{}, c.region, nil
	}
	end := start + request.Size
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[start:end], c.region, nil
}
