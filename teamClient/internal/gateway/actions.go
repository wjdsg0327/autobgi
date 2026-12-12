package gateway

// 快捷操作仅调用已登记节点的固定接口，不接受任意远端地址或密钥。
import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode"
)

// ManagedScript 仅暴露节点脚本编号和昵称，不向界面泄露脚本路径。
type ManagedScript struct {
	ID       uint   `json:"id"`
	Nickname string `json:"nickname"`
}

// ManagedScripts 复用目标节点凯瑟琳工坊的列表接口。
func (g *RestyGateway) ManagedScripts(ctx context.Context, remote remoteConnection) ([]ManagedScript, error) {
	body, err := g.request(ctx, g.queryClient, remote, http.MethodGet, "/api/scriptManagement/list", nil, maxJSONResponseBytes)
	if err != nil {
		return nil, err
	}
	// 工坊使用 code=1 表示成功，与一条龙接口的 status 字段不同。
	var response struct {
		Code int             `json:"code"`
		Data []ManagedScript `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, badRemoteResponse("远端工坊列表响应无效", err)
	}
	if response.Code != 1 {
		return nil, remoteBusinessError(body, remote.APIKey)
	}
	items := make([]ManagedScript, 0, len(response.Data))
	for _, item := range response.Data {
		// 只提供具有稳定昵称和有效编号的脚本，跨节点不能共用数据库编号。
		item.Nickname = strings.TrimSpace(item.Nickname)
		if item.ID != 0 && item.Nickname != "" {
			items = append(items, item)
		}
	}
	return items, nil
}

// QuickAction 使用既有远端接口执行白名单动作，沿用密钥注入、超时和禁止重试策略。
func (g *RestyGateway) QuickAction(ctx context.Context, remote remoteConnection, action, nickname string) error {
	endpoint := ""
	var payload any
	var query url.Values
	switch action {
	case "online":
		// 正常上线参数与联机页面保持一致，具体配置由目标节点读取。
		endpoint = "/api/abgiSSE/connect/noDebug"
		query = url.Values{"runDebug": {"false"}}
	case "offline":
		endpoint = "/api/abgiSSE/disconnect"
	case "close-yuanshen":
		endpoint = "/api/closeYuanShen"
	case "close-bgi":
		// 沿用既有关闭接口的语义：同时关闭 BetterGI 和原神，界面确认框明确提示。
		endpoint = "/api/closeBgi"
	case "script":
		// 在每个目标节点重新按昵称查找编号，避免把本机或其他节点的编号传给它。
		scripts, err := g.ManagedScripts(ctx, remote)
		if err != nil {
			return err
		}
		var id uint
		for _, script := range scripts {
			if script.Nickname == nickname {
				if id != 0 {
					return badRemoteResponse("远端脚本昵称重复，无法确定执行目标", nil)
				}
				id = script.ID
			}
		}
		if id == 0 {
			return &RemoteError{Code: "REMOTE_SCRIPT_NOT_FOUND", Message: "目标节点不存在所选工坊脚本，请刷新列表"}
		}
		endpoint, payload = "/api/scriptManagement/run", map[string]any{"id": id}
	default:
		return fmt.Errorf("%w: 不支持的快捷操作", ErrConnectionInvalid)
	}
	body, err := g.requestWithQuery(ctx, g.actionClient, remote, http.MethodPost, endpoint, query, payload, maxJSONResponseBytes)
	if err != nil {
		return err
	}
	// 分别核对既有接口的成功响应，避免把 HTTP 200 的业务失败或 HTML 当成功。
	switch action {
	case "online":
		if strings.TrimSpace(string(body)) != "连接成功" {
			return badRemoteResponse("远端联机上线响应无效", nil)
		}
	case "offline":
		if strings.TrimSpace(string(body)) != "" {
			return badRemoteResponse("远端联机下线响应无效", nil)
		}
	case "script":
		var result struct {
			Code int `json:"code"`
		}
		if json.Unmarshal(body, &result) != nil {
			return badRemoteResponse("远端脚本启动响应无效", nil)
		}
		if result.Code != 1 {
			return remoteBusinessError(body, remote.APIKey)
		}
	default:
		var result struct {
			Status string `json:"status"`
		}
		if json.Unmarshal(body, &result) != nil {
			return badRemoteResponse("远端关闭操作响应无效", nil)
		}
		if result.Status != "received" {
			return remoteBusinessError(body, remote.APIKey)
		}
	}
	return nil
}

// normalizeConnectionIDs 限制单批节点数量并去重，避免同一个节点重复启动任务。
func normalizeConnectionIDs(values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, fmt.Errorf("%w: connectionIds 不能为空", ErrConnectionInvalid)
	}
	if len(values) > maxBatchConnections {
		return nil, fmt.Errorf("%w: 单次最多操作 %d 个节点", ErrConnectionInvalid, maxBatchConnections)
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			return nil, fmt.Errorf("%w: connectionIds 包含空值", ErrConnectionInvalid)
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result, nil
}

// normalizeActionNames 在发送前完整检查配置组，避免一半参数有效时执行部分动作。
func normalizeActionNames(values []string) ([]string, error) {
	if len(values) == 0 || len(values) > 100 {
		return nil, fmt.Errorf("%w: names 必须包含 1 到 100 个配置组", ErrConnectionInvalid)
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		name, err := normalizeActionName(value, "配置组名称")
		if err != nil {
			return nil, err
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		result = append(result, name)
	}
	return result, nil
}

// normalizeActionName 限制用户可选名称，不让控制字符进入日志或远端动作参数。
func normalizeActionName(value, field string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || len([]rune(value)) > 512 || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return "", fmt.Errorf("%w: %s格式错误", ErrConnectionInvalid, field)
	}
	return value, nil
}

// normalizeHotKey 保留节点自己的组合键表达，只校验长度与不可见字符。
func normalizeHotKey(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("按键不能为空")
	}
	if len([]rune(value)) > 64 {
		return "", errors.New("按键长度不能超过 64 个字符")
	}
	if strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return "", errors.New("按键不能包含控制字符")
	}
	return value, nil
}
