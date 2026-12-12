package gateway

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
)

// BatchActionRequest 描述一批白名单业务动作，所有参数先整体校验再开始执行。
type BatchActionRequest struct {
	ConnectionIDs []string
	Kind          string
	Name          string
	Names         []string
	Action        string
	Nickname      string
}

// BatchActionResponse 为 Native UI 保留原顺序和明确的节点执行状态。
type BatchActionResponse struct {
	Total         int
	SuccessCount  int
	FailureCount  int
	UnknownCount  int
	BusyCount     int
	SummaryStatus string
	Results       []ActionResult
}

// CompatibleAction 统计同名一条龙、配置组或工坊脚本的可用节点。
type CompatibleAction struct {
	Kind          string
	Name          string
	Count         int
	All           bool
	ConnectionIDs []string
}

// BatchCompatibility 保留目录读取失败节点，避免将读取失败误认为不兼容。
type BatchCompatibility struct {
	Total         int
	ReadableCount int
	Actions       []CompatibleAction
	Nodes         []ActionResult
}

// Compatibility 并发读取目录与工坊列表，计算每项动作可以发送到哪些节点。
func (s *ClientService) Compatibility(parent context.Context, requested []string) (BatchCompatibility, error) {
	ids, err := normalizeConnectionIDs(requested)
	if err != nil {
		return BatchCompatibility{}, err
	}
	ctx, finish, err := s.begin(parent)
	if err != nil {
		return BatchCompatibility{}, err
	}
	defer finish()
	result := BatchCompatibility{Total: len(ids), Nodes: make([]ActionResult, len(ids)), Actions: []CompatibleAction{}}
	candidates := make([][]CompatibleAction, len(ids))
	s.parallelNodes(ctx, ids, func(index int, id string) {
		node := s.initialResult(id)
		catalog, callErr := s.Catalog(ctx, id)
		if callErr != nil {
			result.Nodes[index] = failedAction(node, callErr)
			return
		}
		scripts, callErr := s.ManagedScripts(ctx, id)
		if callErr != nil {
			result.Nodes[index] = failedAction(node, callErr)
			return
		}
		seen := map[string]bool{}
		add := func(kind, name string) {
			identity := kind + "\x00" + name
			if seen[identity] {
				return
			}
			seen[identity] = true
			candidates[index] = append(candidates[index], CompatibleAction{Kind: kind, Name: name, ConnectionIDs: []string{id}})
		}
		for _, name := range catalog.OneLongs {
			add("one-long/start", name)
		}
		for _, name := range catalog.ScriptGroups {
			add("script-groups/start", name)
		}
		for _, script := range scripts {
			add("script", script.Nickname)
		}
		node.Status = ActionStatusSuccess
		node.Message = "节点目录已读取"
		result.Nodes[index] = node
	})
	merged := map[string]*CompatibleAction{}
	for index, items := range candidates {
		if result.Nodes[index].Status == ActionStatusSuccess {
			result.ReadableCount++
		}
		for _, item := range items {
			key := item.Kind + "\x00" + item.Name
			existing := merged[key]
			if existing == nil {
				existing = &CompatibleAction{Kind: item.Kind, Name: item.Name}
				merged[key] = existing
			}
			existing.ConnectionIDs = append(existing.ConnectionIDs, item.ConnectionIDs...)
		}
	}
	for _, item := range merged {
		item.Count = len(item.ConnectionIDs)
		item.All = item.Count == len(ids)
		result.Actions = append(result.Actions, *item)
	}
	sort.Slice(result.Actions, func(i, j int) bool {
		if result.Actions[i].Kind == result.Actions[j].Kind {
			return result.Actions[i].Name < result.Actions[j].Name
		}
		return result.Actions[i].Kind < result.Actions[j].Kind
	})
	return result, nil
}

// BatchAction 对节点分别互斥，执行期间不自动重试可能已经生效的操作。
func (s *ClientService) BatchAction(parent context.Context, request BatchActionRequest) (BatchActionResponse, error) {
	ids, err := normalizeConnectionIDs(request.ConnectionIDs)
	if err != nil {
		return BatchActionResponse{}, err
	}
	action, err := s.prepareAction(request)
	if err != nil {
		return BatchActionResponse{}, err
	}
	ctx, finish, err := s.begin(parent)
	if err != nil {
		return BatchActionResponse{}, err
	}
	defer finish()
	results := make([]ActionResult, len(ids))
	s.parallelNodes(ctx, ids, func(index int, id string) {
		result := s.initialResult(id)
		if !s.claimAction(id) {
			result.Status = ActionStatusBusy
			result.Code = "CONNECTION_BUSY"
			result.Message = "节点已有操作正在执行"
			results[index] = result
			return
		}
		defer s.releaseAction(id)
		remote, callErr := s.store.Remote(id)
		if callErr == nil {
			callErr = action(ctx, remoteConnection{Address: remote.Address, APIKey: remote.APIKey})
		}
		if callErr == nil {
			result.Status = ActionStatusSuccess
			result.Message = "节点已执行操作"
		} else {
			result = failedAction(result, callErr)
		}
		results[index] = result
	})
	return summarizeActions(results), nil
}

// prepareAction 拒绝整批的无效参数，避免部分节点先执行才发现参数问题。
func (s *ClientService) prepareAction(request BatchActionRequest) (func(context.Context, remoteConnection) error, error) {
	switch request.Kind {
	case "one-long/start":
		name, err := normalizeActionName(request.Name, "一条龙名称")
		if err != nil {
			return nil, err
		}
		return func(ctx context.Context, remote remoteConnection) error {
			return s.remote.StartOneLong(ctx, remote, name)
		}, nil
	case "script-groups/start":
		names, err := normalizeActionNames(request.Names)
		if err != nil {
			return nil, err
		}
		return func(ctx context.Context, remote remoteConnection) error {
			return s.remote.StartScriptGroups(ctx, remote, names)
		}, nil
	case "quick":
		switch request.Action {
		case "online", "offline", "close-yuanshen", "close-bgi":
		case "script":
			nickname, err := normalizeActionName(request.Nickname, "脚本昵称")
			if err != nil {
				return nil, err
			}
			request.Nickname = nickname
		default:
			return nil, fmt.Errorf("%w: 不支持的快捷动作", ErrConnectionInvalid)
		}
		return func(ctx context.Context, remote remoteConnection) error {
			return s.remote.QuickAction(ctx, remote, request.Action, request.Nickname)
		}, nil
	default:
		return nil, fmt.Errorf("%w: 不支持的批量动作", ErrConnectionInvalid)
	}
}

// parallelNodes 限制同时发起的远端请求，并等待全部结果填充结束。
func (s *ClientService) parallelNodes(ctx context.Context, ids []string, operation func(int, string)) {
	var wait sync.WaitGroup
	semaphore := make(chan struct{}, s.options.MaxConcurrency)
	for index, id := range ids {
		wait.Add(1)
		go func() {
			defer wait.Done()
			select {
			case semaphore <- struct{}{}:
				defer func() { <-semaphore }()
			case <-ctx.Done():
			}
			operation(index, id)
		}()
	}
	wait.Wait()
}

// initialResult 补充脱敏节点名作为默认执行结果。
func (s *ClientService) initialResult(id string) ActionResult {
	result := ActionResult{ConnectionID: id, Status: ActionStatusFailed, Message: "节点操作失败"}
	if view, err := s.store.Get(id); err == nil {
		result.DisplayName = view.DisplayName
	}
	return result
}

// failedAction 将超时和取消保留为未知结果，避免重复执行已被远端接收的动作。
func failedAction(result ActionResult, err error) ActionResult {
	var remote *RemoteError
	if errors.As(err, &remote) {
		result.Code = remote.Code
		result.Message = remote.Message
		result.StatusCode = remote.UpstreamStatus
		if remote.Code == "REMOTE_TIMEOUT" || remote.Code == "REMOTE_REQUEST_CANCELLED" {
			result.Status = ActionStatusUnknown
			result.Message = "操作结果未确认，请先查看节点状态"
		}
		return result
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		result.Status = ActionStatusUnknown
		result.Code = "REMOTE_REQUEST_CANCELLED"
		result.Message = "操作结果未确认，请先查看节点状态"
		return result
	}
	result.Code = "CONNECTION_UNAVAILABLE"
	result.Message = "节点不存在、已停用或凭据不可用"
	return result
}

// summarizeActions 从独立节点结果计算汇总计数。
func summarizeActions(results []ActionResult) BatchActionResponse {
	response := BatchActionResponse{Total: len(results), Results: results, SummaryStatus: "partial"}
	for _, result := range results {
		switch result.Status {
		case ActionStatusSuccess:
			response.SuccessCount++
		case ActionStatusFailed:
			response.FailureCount++
		case ActionStatusUnknown:
			response.UnknownCount++
		case ActionStatusBusy:
			response.BusyCount++
		}
	}
	if response.SuccessCount == response.Total {
		response.SummaryStatus = "success"
	} else if response.FailureCount == response.Total {
		response.SummaryStatus = "failed"
	}
	return response
}

// singleAction 复用批量互斥入口并直接返回结构化的节点结果。
func (s *ClientService) singleAction(ctx context.Context, request BatchActionRequest) (ActionResult, error) {
	response, err := s.BatchAction(ctx, request)
	if err != nil {
		return ActionResult{}, err
	}
	return response.Results[0], nil
}

// claimAction 在服务级锁下登记节点占用，两个窗口不能重复启动相同节点。
func (s *ClientService) claimAction(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, busy := s.busy[id]; busy {
		return false
	}
	s.busy[id] = struct{}{}
	return true
}

// releaseAction 无论成功、失败或取消都释放节点占用。
func (s *ClientService) releaseAction(id string) { s.mu.Lock(); delete(s.busy, id); s.mu.Unlock() }
