package abgiSSE

import (
	"auto-bgi/tools"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// QueryOnlineRooms 查询房间总人数，明确区分空房和查询失败，并支持取消等待。
func QueryOnlineRooms(ctx context.Context) ([]OnlineUser, error) {
	secretKey, uid := onlineRoomCredentials()
	remoteAddress, err := tools.Decrypt(secretKey)
	if err != nil || strings.TrimSpace(remoteAddress) == "" {
		return nil, fmt.Errorf("联机密钥无效，无法查询房间人数")
	}
	// 单独编码 UID，避免用户信息中的特殊字符改变查询参数。
	requestURL := url.URL{
		Scheme:   "http",
		Host:     strings.TrimSpace(remoteAddress),
		Path:     "/api/GroupsStatusHandler",
		RawQuery: url.Values{"uid": []string{uid}}.Encode(),
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("创建房间人数查询请求失败")
	}
	// 请求总耗时最多十秒；连接下线或配置变更时也可由调用方主动取消。
	client := &http.Client{Timeout: 10 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("查询房间人数失败或请求超时")
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("查询房间人数失败，HTTP 状态码 %d", response.StatusCode)
	}
	responseBody, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, fmt.Errorf("读取房间人数响应失败")
	}
	return decodeOnlineRooms(responseBody)
}

// decodeOnlineRooms 只接受带明确房间编号和人数的数组，禁止把缺失人数误判为空房。
func decodeOnlineRooms(body []byte) ([]OnlineUser, error) {
	var entries []json.RawMessage
	if err := json.Unmarshal(body, &entries); err != nil || entries == nil {
		return nil, fmt.Errorf("房间人数响应必须是有效数组")
	}
	rooms := make([]OnlineUser, 0, len(entries))
	seenIDs := make(map[uint]struct{}, len(entries))
	for index, entry := range entries {
		// 指针保留字段缺失或 null 的信息；总人数以服务器 count 为准，包含全部成员类型。
		var required struct {
			GroupID *uint  `json:"group_id"`
			Count   *int64 `json:"count"`
		}
		if err := json.Unmarshal(entry, &required); err != nil || required.GroupID == nil || *required.GroupID == 0 || required.Count == nil || *required.Count < 0 {
			return nil, fmt.Errorf("第 %d 个房间的编号或人数无效", index+1)
		}
		if _, exists := seenIDs[*required.GroupID]; exists {
			return nil, fmt.Errorf("房间人数响应包含重复房间编号")
		}
		var room OnlineUser
		if err := json.Unmarshal(entry, &room); err != nil {
			return nil, fmt.Errorf("第 %d 个房间的响应格式无效", index+1)
		}
		seenIDs[room.GroupID] = struct{}{}
		rooms = append(rooms, room)
	}
	return rooms, nil
}
