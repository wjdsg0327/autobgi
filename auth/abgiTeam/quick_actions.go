package abgiTeam

// 快捷操作仅代理已登记节点的固定接口，不接受浏览器提供远端地址或密钥。
import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"unicode"

	"github.com/gin-gonic/gin"
)

// ManagedScript 仅暴露节点脚本编号和昵称，不向浏览器泄露脚本路径。
type ManagedScript struct {
	ID       uint   `json:"id"`
	Nickname string `json:"nickname"`
}

// quickActionGateway 为既有网关补充可选能力，保持其他网关实现兼容。
type quickActionGateway interface {
	ManagedScripts(context.Context, remoteConnection) ([]ManagedScript, error)
	QuickAction(context.Context, remoteConnection, string, string) error
}

// RunManagedScript 启动指定登记节点中的凯瑟琳工坊脚本，不接受外部地址或密钥。
func (s *Service) RunManagedScript(ctx context.Context, connectionID, scriptName string) error {
	normalizedName, err := normalizeActionName(scriptName, "脚本昵称")
	if err != nil {
		return err
	}
	if strings.Contains(normalizedName, "{{") || strings.Contains(normalizedName, "}}") {
		return fmt.Errorf("%w: 脚本昵称不支持日志模板", ErrConnectionInvalid)
	}
	connectionID = strings.TrimSpace(connectionID)
	if connectionID == "" || strings.Contains(connectionID, "{{") || strings.Contains(connectionID, "}}") {
		return fmt.Errorf("%w: 团酱节点 ID 格式错误", ErrConnectionInvalid)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	_, remote, err := s.resolveRemote(ctx, connectionID)
	if err != nil {
		return err
	}
	gateway, ok := s.gateway.(quickActionGateway)
	if !ok {
		return errors.New("当前网关不支持节点快捷操作")
	}
	lockValue, _ := s.actionLocks.LoadOrStore(connectionID, &sync.Mutex{})
	lock := lockValue.(*sync.Mutex)
	if !lock.TryLock() {
		return errors.New("该节点已有启动操作正在执行")
	}
	defer lock.Unlock()
	return gateway.QuickAction(ctx, remote, "script", normalizedName)
}

// RunOneLong 异步编排入口使用已登记节点启动指定的一条龙。
func (s *Service) RunOneLong(ctx context.Context, connectionID, name string) error {
	normalizedName, err := normalizeActionName(name, "一条龙名称")
	if err != nil {
		return err
	}
	if strings.Contains(normalizedName, "{{") || strings.Contains(normalizedName, "}}") {
		return fmt.Errorf("%w: 一条龙名称不支持日志模板", ErrConnectionInvalid)
	}
	connectionID = strings.TrimSpace(connectionID)
	if connectionID == "" || strings.IndexFunc(connectionID, unicode.IsControl) >= 0 || strings.Contains(connectionID, "{{") || strings.Contains(connectionID, "}}") {
		return fmt.Errorf("%w: 团酱节点 ID 格式错误", ErrConnectionInvalid)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	_, remote, err := s.resolveRemote(ctx, connectionID)
	if err != nil {
		return err
	}
	lockValue, _ := s.actionLocks.LoadOrStore(connectionID, &sync.Mutex{})
	lock := lockValue.(*sync.Mutex)
	if !lock.TryLock() {
		return errors.New("该节点已有启动操作正在执行")
	}
	defer lock.Unlock()
	return s.gateway.StartOneLong(ctx, remote, normalizedName)
}

// RunScriptGroups 异步编排入口使用已登记节点启动指定的配置组。
func (s *Service) RunScriptGroups(ctx context.Context, connectionID string, names []string) error {
	connectionID = strings.TrimSpace(connectionID)
	if connectionID == "" || strings.IndexFunc(connectionID, unicode.IsControl) >= 0 || strings.Contains(connectionID, "{{") || strings.Contains(connectionID, "}}") {
		return fmt.Errorf("%w: 团酱节点 ID 格式错误", ErrConnectionInvalid)
	}
	seen := make(map[string]struct{}, len(names))
	normalizedNames := make([]string, 0, len(names))
	for _, value := range names {
		if strings.Contains(value, "{{") || strings.Contains(value, "}}") {
			return fmt.Errorf("%w: 配置组名称不支持日志模板", ErrConnectionInvalid)
		}
		name, err := normalizeActionName(value, "配置组名称")
		if err != nil {
			return err
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		normalizedNames = append(normalizedNames, name)
	}
	if len(normalizedNames) == 0 || len(normalizedNames) > 100 {
		return fmt.Errorf("%w: names 必须包含 1 到 100 个配置组", ErrConnectionInvalid)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	_, remote, err := s.resolveRemote(ctx, connectionID)
	if err != nil {
		return err
	}
	lockValue, _ := s.actionLocks.LoadOrStore(connectionID, &sync.Mutex{})
	lock := lockValue.(*sync.Mutex)
	if !lock.TryLock() {
		return errors.New("该节点已有启动操作正在执行")
	}
	defer lock.Unlock()
	return s.gateway.StartScriptGroups(ctx, remote, normalizedNames)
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
			return &RemoteError{Code: "REMOTE_SCRIPT_NOT_FOUND", Message: "目标节点不存在所选工坊脚本，请刷新列表", HTTPStatus: http.StatusFailedDependency}
		}
		endpoint, payload = "/api/scriptManagement/run", gin.H{"id": id}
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

// getManagedScripts 通过节点编号解析已加密保存的连接信息，停用节点拒绝查询。
func (s *Service) getManagedScripts(c *gin.Context) {
	_, remote, err := s.resolveRemote(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	gateway, ok := s.gateway.(quickActionGateway)
	if !ok {
		writeInternalError(c, "当前网关不支持节点快捷操作")
		return
	}
	scripts, err := gateway.ManagedScripts(c.Request.Context(), remote)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	writeSuccess(c, http.StatusOK, scripts)
}

// runQuickAction 沿用批量下发、节点互斥锁和逐节点执行结果，不执行任何本机业务方法。
func (s *Service) runQuickAction(c *gin.Context) {
	var request struct {
		ConnectionIDs []string `json:"connectionIds"`
		Action        string   `json:"action"`
		Nickname      string   `json:"nickname"`
	}
	if !bindJSON(c, &request) {
		return
	}
	ids, err := normalizeConnectionIDs(request.ConnectionIDs)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	// 在访问任何节点之前校验动作和脚本参数，禁止任意接口转发。
	switch request.Action {
	case "online", "offline", "close-yuanshen", "close-bgi":
	case "script":
		request.Nickname, err = normalizeActionName(request.Nickname, "脚本昵称")
		if err != nil {
			writeServiceError(c, err)
			return
		}
	default:
		writeAPIError(c, http.StatusBadRequest, "INVALID_ACTION", "不支持的快捷操作")
		return
	}
	gateway, ok := s.gateway.(quickActionGateway)
	if !ok {
		writeInternalError(c, "当前网关不支持节点快捷操作")
		return
	}
	results := s.runBatch(c.Request.Context(), ids, func(ctx context.Context, remote remoteConnection) error {
		return gateway.QuickAction(ctx, remote, request.Action, request.Nickname)
	})
	// 使用操作已执行的提示，不把关闭操作描述为启动成功。
	for i := range results {
		if results[i].Status == ActionStatusSuccess {
			results[i].Message = "节点已执行操作"
		}
	}
	writeBatchResults(c, results)
}
