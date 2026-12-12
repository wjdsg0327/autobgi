package mysaccount

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// 角色列表和详情沿用同一个游戏 UID 与区服，只有详情请求需要角色 ID 数组。
type hoYoLABCharacterQuery struct {
	RoleID       string `json:"role_id"`
	Server       string `json:"server"`
	CharacterIDs []int  `json:"character_ids,omitempty"`
}

// 列表在顶层返回角色 ID，详情在 base 中返回角色 ID。完整详情交给已有面板解析器。
type hoYoLABCharacterEntry struct {
	ID   int `json:"id"`
	Base struct {
		ID    int    `json:"id"`
		Name  string `json:"name"`
		Level int    `json:"level"`
	} `json:"base"`
}

// FetchHoYoLABCharacterPanel 核实所选角色属于当前账户，返回角色身份和可写入缓存的完整详情。
func FetchHoYoLABCharacterPanel(cookie, uid, region string) (BindingRole, json.RawMessage, error) {
	if uid == "" || !IsOverseasRegion(region) {
		return BindingRole{}, nil, errors.New("请选择国际服原神角色 UID 和区服")
	}
	credentials, err := ParseHoYoLABCredentials(cookie)
	if err != nil {
		return BindingRole{}, nil, err
	}
	roles, err := FetchHoYoLABRoles(credentials.Header)
	if err != nil {
		return BindingRole{}, nil, err
	}
	// 账户可同时绑定多个区服，仅允许读取与选择完全一致的绑定角色。
	for _, role := range roles {
		if role.GameUID == uid && role.Region == region {
			raw, err := fetchHoYoLABCharacterDetails(credentials.Header, role)
			return role, raw, err
		}
	}
	return BindingRole{}, nil, errors.New("当前 HoYoLAB 账户未绑定所选 UID 和区服，请刷新账户角色列表")
}

// fetchHoYoLABCharacterDetails 先列出该旅行者持有的角色，再按同一组 ID 获取装备、天赋和属性。
func fetchHoYoLABCharacterDetails(cookie string, role BindingRole) (json.RawMessage, error) {
	query := hoYoLABCharacterQuery{RoleID: role.GameUID, Server: role.Region}
	list, _, err := postHoYoLABCharacters("list", cookie, query)
	if err != nil {
		return nil, fmt.Errorf("读取 HoYoLAB 面板角色列表失败：%w", err)
	}
	// 空列表、无效或重复 ID 均无法用于一次完整的面板更新。
	pending := make(map[int]bool, len(list))
	query.CharacterIDs = make([]int, 0, len(list))
	for _, entry := range list {
		if entry.ID <= 0 || pending[entry.ID] {
			return nil, errors.New("HoYoLAB 面板角色列表含无效或重复的角色 ID")
		}
		pending[entry.ID] = true
		query.CharacterIDs = append(query.CharacterIDs, entry.ID)
	}
	details, raw, err := postHoYoLABCharacters("detail", cookie, query)
	if err != nil {
		return nil, fmt.Errorf("读取 HoYoLAB 角色详情失败：%w", err)
	}
	// 两次响应的顺序可以不同；拒绝缺项、额外项或重复项，保留上次完整面板。
	for _, entry := range details {
		if !pending[entry.Base.ID] {
			return nil, errors.New("HoYoLAB 角色详情与请求的角色列表不符")
		}
		// 仅有 ID 的残缺条目会让历史面板丢失角色名和等级，应拒绝整批写入。
		if strings.TrimSpace(entry.Base.Name) == "" || entry.Base.Level < 1 {
			return nil, errors.New("HoYoLAB 返回的角色详情缺少名称或等级")
		}
		delete(pending, entry.Base.ID)
	}
	if len(pending) != 0 {
		return nil, errors.New("HoYoLAB 返回的角色详情不完整")
	}
	return raw, nil
}

// postHoYoLABCharacters 使用官方战绩网页的国际服端点，保留详情原文供缓存回读。
func postHoYoLABCharacters(action, cookie string, query hoYoLABCharacterQuery) ([]hoYoLABCharacterEntry, json.RawMessage, error) {
	const baseURL = "https://sg-act-public-api.hoyolab.com/event/game_record/genshin/api/character/"
	payload, err := json.Marshal(query)
	if err != nil {
		return nil, nil, err
	}
	req, err := http.NewRequest(http.MethodPost, baseURL+action, bytes.NewReader(payload))
	if err != nil {
		return nil, nil, err
	}
	// 使用简体中文，便于面板沿用已有角色名、圣遗物词条及评分规则。
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Origin", "https://act.hoyolab.com")
	req.Header.Set("Referer", "https://act.hoyolab.com/")
	req.Header.Set("x-rpc-app_version", "1.5.0")
	req.Header.Set("x-rpc-client_type", "5")
	req.Header.Set("x-rpc-language", "zh-cn")
	req.Header.Set("x-rpc-lang", "zh-cn")
	// 登录凭据只发给指定的战绩主机，跳转或错误状态交由界面提示。
	client := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("HoYoLAB 返回 HTTP %d", resp.StatusCode)
	}
	// 完整详情含全队装备和属性，对响应设置大小上限并拒绝截断结果。
	const maxSize = 32 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil {
		return nil, nil, err
	}
	if len(raw) > maxSize {
		return nil, nil, errors.New("HoYoLAB 面板响应过大")
	}
	var result struct {
		RetCode *int   `json:"retcode"`
		Message string `json:"message"`
		Data    struct {
			List []hoYoLABCharacterEntry `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &result); err != nil || result.RetCode == nil {
		return nil, nil, errors.New("HoYoLAB 面板响应格式异常")
	}
	// 登录过期时提示替换凭据，其他业务错误保留官方返回码和消息。
	switch *result.RetCode {
	case -100, 10001:
		return nil, nil, fmt.Errorf("HoYoLAB 登录已失效，请更新账户 Cookie（%d）", *result.RetCode)
	case 0:
		if len(result.Data.List) == 0 {
			return nil, nil, errors.New("HoYoLAB 未返回角色数据")
		}
	default:
		return nil, nil, fmt.Errorf("HoYoLAB 返回 %d（%s）", *result.RetCode, strings.TrimSpace(result.Message))
	}
	return result.Data.List, raw, nil
}
