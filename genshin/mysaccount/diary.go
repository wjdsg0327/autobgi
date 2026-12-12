package mysaccount

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// 两个平台分别使用自己的札记服务，国际服凭据只随请求发送到 HoYoLAB。
const (
	cnDiaryDetailURL = "https://hk4e-api.mihoyo.com/event/ys_ledger/monthDetail"
	osDiaryURL       = "https://sg-hk4e-api.hoyolab.com/event/ysledgeros/"
)

// DiaryDetail 保留旅行札记原始身份，逐页核验后才允许宿主写入数据库。
type DiaryDetail struct {
	Uid       int         `json:"uid"`
	Region    string      `json:"region"`
	AccountId int         `json:"account_id"`
	Nickname  string      `json:"nickname"`
	Date      string      `json:"date"`
	List      []DiaryItem `json:"list"`
}

// DiaryItem 是原始收入记录，持久化和归档继续由宿主适配器处理。
type DiaryItem struct {
	ActionID int    `json:"action_id"`
	Action   string `json:"action"`
	Time     string `json:"time"`
	Num      int    `json:"num"`
}

// 仅归一化收益分类使用的关键词，流水展示、归档和去重保留官方原文。
var diaryCategoryWords = strings.NewReplacer(
	"寶箱", "宝箱", "任務", "任务", "委託", "委托", "邀約", "邀约",
	"傳說", "传说", "冒險", "冒险", "聲望", "声望",
)

// DiaryCategoryText 让 HoYoLAB 的繁体描述复用现有摩拉收益分类。
func DiaryCategoryText(action string) string {
	return diaryCategoryWords.Replace(action)
}

// 国际服月汇总和流水都返回所属月份与角色身份；流水页另外返回页码。
type diaryResponse struct {
	RetCode *int   `json:"retcode"`
	Message string `json:"message"`
	Data    struct {
		DiaryDetail
		DataMonth     int   `json:"data_month"`
		OptionalMonth []int `json:"optional_month"`
		CurrentPage   int   `json:"current_page"`
	} `json:"data"`
}

// FetchDiaryPage 取指定角色的原石或摩拉明细；endpoint 保留给国服自定义请求地址。
func FetchDiaryPage(client *http.Client, endpoint, cookie, uid, region string, month, typeID, page int) (DiaryDetail, error) {
	var query url.Values
	international := IsOverseasRegion(region)
	if international {
		// 国际服以整数月、真实游戏 UID 和角色所属区服查询，页码从 1 开始。
		if month < 0 || month > 12 || page < 1 || (typeID != 1 && typeID != 2) {
			return DiaryDetail{}, errors.New("国际服札记的月份、收入类型或页码无效")
		}
		endpoint = osDiaryURL + "month_detail"
		query = osDiaryQuery(uid, region, typeID)
		if month != 0 {
			query.Set("month", strconv.Itoa(month))
		}
		query.Set("current_page", strconv.Itoa(page))
	} else {
		// 国服沿用原有分页参数与请求头，兼容调用方显式传入的国服地址。
		if endpoint == "" {
			endpoint = cnDiaryDetailURL
		}
		query = url.Values{
			"page": {strconv.Itoa(page)}, "month": {strconv.Itoa(month)}, "limit": {"100"},
			"type": {strconv.Itoa(typeID)}, "bind_uid": {uid}, "bind_region": {region},
			"bbs_presentation_style": {"fullscreen"}, "bbs_auth_required": {"true"},
		}
	}
	payload, err := requestDiary(client, endpoint, query, cookie, uid, region)
	if err != nil {
		return DiaryDetail{}, err
	}
	// 只有实际请求的完整页面才能推进水位，避免错误月份或重复页面被视为已同步。
	if international && (payload.Data.List == nil || payload.Data.CurrentPage != page ||
		payload.Data.DataMonth < 1 || payload.Data.DataMonth > 12 || (month != 0 && payload.Data.DataMonth != month)) {
		return DiaryDetail{}, errors.New("国际服札记返回的明细、月份或页码与请求不符")
	}
	return payload.Data.DiaryDetail, nil
}

// osDiaryQuery 为国际服月汇总和明细设置相同的身份、语言及收入类型。
func osDiaryQuery(uid, region string, typeID int) url.Values {
	return url.Values{"uid": {uid}, "region": {region}, "lang": {"zh-tw"}, "type": {strconv.Itoa(typeID)}}
}

// requestDiary 按平台准备鉴权头并核验返回的游戏身份，国际服仅重试服务暂忙。
func requestDiary(client *http.Client, endpoint string, query url.Values, cookie, uid, region string) (diaryResponse, error) {
	if strings.TrimSpace(cookie) == "" || uid == "" || region == "" {
		return diaryResponse{}, errors.New("摩拉同步需要有效 CK、UID 和区服")
	}
	request, err := http.NewRequest(http.MethodGet, endpoint+"?"+query.Encode(), nil)
	if err != nil {
		return diaryResponse{}, err
	}
	request.Header.Set("Cookie", cookie)
	request.Header.Set("User-Agent", "Mozilla/5.0 Chrome/120.0.0.0 Safari/537.36")
	international := IsOverseasRegion(region)
	if international {
		// 月汇总与流水使用 HoYoLAB 的网页登录态；无需中国大陆客户端签名。
		request.Header.Set("Accept", "application/json")
		request.Header.Set("Referer", "https://act.hoyolab.com/")
	} else {
		request.Header.Set("Referer", "https://webstatic.mihoyo.com/")
		request.Header.Set("X-Requested-With", "com.mihoyo.hyperion")
	}
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	for attempt := 1; ; attempt++ {
		// 单次请求先释放响应体，国际服服务暂忙最多尝试三次。
		payload, err := readDiaryResponse(client, request)
		if err != nil {
			return diaryResponse{}, err
		}
		if payload.RetCode == nil {
			return diaryResponse{}, errors.New("旅行札记响应缺少状态码")
		}
		if international && *payload.RetCode == -502 && attempt < 3 {
			time.Sleep(500 * time.Millisecond)
			continue
		}
		if *payload.RetCode != 0 {
			return diaryResponse{}, fmt.Errorf("旅行札记接口返回错误 retcode=%d message=%s", *payload.RetCode, payload.Message)
		}
		if strconv.Itoa(payload.Data.Uid) != uid || payload.Data.Region != region {
			return diaryResponse{}, errors.New("旅行札记返回的 UID/区服与选择不一致，已拒绝写入")
		}
		return payload, nil
	}
}

// readDiaryResponse 限制响应体大小，关闭当前连接后再进入重试或后续页面。
func readDiaryResponse(client *http.Client, request *http.Request) (diaryResponse, error) {
	response, err := client.Do(request)
	if err != nil {
		return diaryResponse{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return diaryResponse{}, fmt.Errorf("旅行札记接口 HTTP %d", response.StatusCode)
	}
	var payload diaryResponse
	err = json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(&payload)
	return payload, err
}
