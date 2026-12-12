package automation

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// ActionExecutor 是宿主对接现有启动、通知和文件操作的最小接口。
type ActionExecutor interface {
	Execute(ctx context.Context, action Action) (ActionResult, error)
}

// normalizeWorkflowEdges 将编辑器保存的边转换成节点后继。
// 条件节点保留满足和不满足分支，行为节点的历史成功、失败边统一视为执行后的后继。
func normalizeWorkflowEdges(workflow Workflow) Workflow {
	if len(workflow.Edges) == 0 {
		return workflow
	}
	// 在副本上展开边，预览或校验同一份规则时不会改写调用方的节点后继。
	workflow.Nodes = append([]Node(nil), workflow.Nodes...)
	for index := range workflow.Nodes {
		workflow.Nodes[index].Next = nil
		workflow.Nodes[index].OnTrue = nil
		workflow.Nodes[index].OnFalse = nil
	}
	nodes := make(map[string]*Node, len(workflow.Nodes))
	for index := range workflow.Nodes {
		nodes[workflow.Nodes[index].ID] = &workflow.Nodes[index]
	}
	for _, edge := range workflow.Edges {
		node := nodes[edge.Source]
		if node == nil {
			continue
		}
		// 行为节点只表示一次执行，历史数据中的成功和失败句柄都继续走同一条后继路线。
		if node.Kind == NodeKindAction {
			node.Next = appendUniqueString(node.Next, edge.Target)
			continue
		}
		switch canonicalBranch(edge.Branch) {
		case "true":
			node.OnTrue = append(node.OnTrue, edge.Target)
		case "false":
			node.OnFalse = append(node.OnFalse, edge.Target)
		default:
			node.Next = append(node.Next, edge.Target)
		}
	}
	workflow.Edges = nil
	return workflow
}

// canonicalBranch 统一旧画布的句柄别名，让执行、校验和预览使用同一种分支标识。
func canonicalBranch(branch string) string {
	switch value := strings.ToLower(strings.TrimSpace(branch)); value {
	case "", "default":
		return "default"
	case "true", "success", "yes", "ontrue", "onsuccess", "pass":
		return "true"
	case "false", "failure", "error", "no", "onfalse", "onfailure", "onerror", "fail":
		return "false"
	default:
		return value
	}
}

// appendUniqueString 合并旧版分支边时去除重复目标，避免同一行为被执行两次。
func appendUniqueString(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

// actionChildren 返回行为执行完成后需要继续的全部节点，兼容历史成功、失败后继字段。
func actionChildren(node Node) []string {
	children := make([]string, 0, len(node.Next)+len(node.OnTrue)+len(node.OnFalse))
	children = appendUniqueStrings(children, node.Next)
	children = appendUniqueStrings(children, node.OnTrue)
	children = appendUniqueStrings(children, node.OnFalse)
	return children
}

// appendUniqueStrings 合并一组后继节点并保持画布中的原有顺序。
func appendUniqueStrings(values []string, additions []string) []string {
	for _, addition := range additions {
		values = appendUniqueString(values, addition)
	}
	return values
}

// validateWorkflowEdges 检查画布边的端点和分支句柄，避免错误边被静默忽略。
func validateWorkflowEdges(workflow Workflow) error {
	if len(workflow.Edges) == 0 {
		return nil
	}
	nodes := make(map[string]struct{}, len(workflow.Nodes))
	for _, node := range workflow.Nodes {
		nodes[node.ID] = struct{}{}
	}
	for _, edge := range workflow.Edges {
		if strings.TrimSpace(edge.Source) == "" || strings.TrimSpace(edge.Target) == "" {
			return fmt.Errorf("流程边的起点和终点不能为空")
		}
		if _, ok := nodes[edge.Source]; !ok {
			return fmt.Errorf("流程边引用了不存在的起点节点: %s", edge.Source)
		}
		if _, ok := nodes[edge.Target]; !ok {
			return fmt.Errorf("流程边引用了不存在的终点节点: %s", edge.Target)
		}
		if branch := canonicalBranch(edge.Branch); branch != "default" && branch != "true" && branch != "false" {
			return fmt.Errorf("流程边分支类型无效: %s", edge.Branch)
		}
		// 旧版边的 mode 字段不参与执行，也不应阻止新画布保存历史数据。
	}
	return nil
}

// ValidateWorkflow 检查入口、节点引用和循环，保证执行器只处理合法 DAG。
func ValidateWorkflow(workflow Workflow) error {
	if err := validateWorkflowEdges(workflow); err != nil {
		return err
	}
	workflow = normalizeWorkflowEdges(workflow)
	if strings.TrimSpace(workflow.Entry) == "" {
		return fmt.Errorf("流程入口不能为空")
	}
	if len(workflow.Conditions.Conditions) > 0 || len(workflow.Conditions.Groups) > 0 {
		if err := ValidateConditionGroup(workflow.Conditions); err != nil {
			return err
		}
	}
	if len(workflow.Nodes) == 0 {
		return fmt.Errorf("流程节点不能为空")
	}
	nodes := make(map[string]Node, len(workflow.Nodes))
	for _, node := range workflow.Nodes {
		id := strings.TrimSpace(node.ID)
		if id == "" {
			return fmt.Errorf("流程节点 ID 不能为空")
		}
		if _, exists := nodes[id]; exists {
			return fmt.Errorf("流程节点 ID 重复: %s", id)
		}
		// 节点 Mode 仅保留兼容，串行和并行由 workflowNodeChildren 的数量决定。
		nodes[id] = node
	}
	if _, ok := nodes[workflow.Entry]; !ok {
		return fmt.Errorf("流程入口节点不存在: %s", workflow.Entry)
	}
	indegree := make(map[string]int, len(nodes))
	for _, node := range nodes {
		if node.Kind != "" && node.Kind != NodeKindStart && node.Kind != NodeKindCondition && node.Kind != NodeKindAction && node.Kind != NodeKindGroup && node.Kind != NodeKindEnd {
			return fmt.Errorf("节点 %s 类型无效: %s", node.ID, node.Kind)
		}
		if node.Condition != nil && node.ConditionGroup != nil {
			return fmt.Errorf("节点 %s 不能同时配置单条件和条件组", node.ID)
		}
		if node.Condition != nil {
			if err := validateCondition(*node.Condition); err != nil {
				return fmt.Errorf("节点 %s 条件无效: %w", node.ID, err)
			}
		}
		if node.ConditionGroup != nil {
			if err := ValidateConditionGroup(*node.ConditionGroup); err != nil {
				return fmt.Errorf("节点 %s 条件组无效: %w", node.ID, err)
			}
		}
		if node.Kind == NodeKindCondition && node.Condition == nil && node.ConditionGroup == nil {
			return fmt.Errorf("条件节点 %s 缺少条件配置", node.ID)
		}
		if node.Kind == NodeKindAction && node.Action == nil {
			return fmt.Errorf("动作节点 %s 缺少动作配置", node.ID)
		}
		for _, next := range workflowNodeChildren(node) {
			next = strings.TrimSpace(next)
			if next == "" {
				return fmt.Errorf("节点 %s 包含空的后继节点", node.ID)
			}
			if _, ok := nodes[next]; !ok {
				return fmt.Errorf("节点 %s 引用了不存在的节点 %s", node.ID, next)
			}
			indegree[next]++
		}
	}
	if indegree[workflow.Entry] != 0 {
		return fmt.Errorf("入口节点不能被其他节点连接")
	}
	reachable := make(map[string]bool, len(nodes))
	if err := visitWorkflowNode(workflow.Entry, nodes, reachable, make(map[string]bool)); err != nil {
		return err
	}
	if len(reachable) != len(nodes) {
		for id := range nodes {
			if !reachable[id] {
				return fmt.Errorf("节点 %s 不可从入口到达", id)
			}
		}
	}
	return nil
}

// visitWorkflowNode 使用递归栈检测循环，同时记录从入口可达的节点。
func visitWorkflowNode(id string, nodes map[string]Node, reachable, visiting map[string]bool) error {
	if visiting[id] {
		return fmt.Errorf("流程图包含循环: %s", id)
	}
	if reachable[id] {
		return nil
	}
	visiting[id] = true
	reachable[id] = true
	node := nodes[id]
	next := workflowNodeChildren(node)
	for _, child := range next {
		if err := visitWorkflowNode(child, nodes, reachable, visiting); err != nil {
			return err
		}
	}
	delete(visiting, id)
	return nil
}

// workflowNodeChildren 复制三类后继切片，避免校验阶段 append 修改节点原始分支。
func workflowNodeChildren(node Node) []string {
	children := make([]string, 0, len(node.Next)+len(node.OnTrue)+len(node.OnFalse))
	children = append(children, node.Next...)
	children = append(children, node.OnTrue...)
	children = append(children, node.OnFalse...)
	return children
}

// EvaluateWorkflow 只读取条件快照，不执行任何动作，供预览和实际运行共用。
func EvaluateWorkflow(workflow Workflow, snapshot Snapshot) (ConditionEvaluation, error) {
	if err := ValidateWorkflow(workflow); err != nil {
		return ConditionEvaluation{State: Unknown, Reason: err.Error()}, err
	}
	if len(workflow.Conditions.Conditions) == 0 && len(workflow.Conditions.Groups) == 0 {
		return ConditionEvaluation{State: True, Reason: "流程未配置全局条件"}, nil
	}
	return EvaluateConditionGroup(workflow.Conditions, snapshot), nil
}

// ExecuteWorkflow 先求值条件，再按画布出边拓扑执行动作并收集完整结果。
func ExecuteWorkflow(ctx context.Context, workflow Workflow, snapshot Snapshot, executor ActionExecutor, now func() time.Time) (WorkflowResult, error) {
	if now == nil {
		now = time.Now
	}
	started := now()
	result := WorkflowResult{Status: "failed", Snapshot: snapshot, StartedAt: started}
	if executor == nil {
		result.TriggerState = Unknown
		result.TriggerReason = "动作执行器为空"
		result.FinishedAt = now()
		return result, fmt.Errorf("动作执行器不能为空")
	}
	if err := ValidateWorkflow(workflow); err != nil {
		result.TriggerState = Unknown
		result.TriggerReason = err.Error()
		result.FinishedAt = now()
		return result, err
	}
	evaluation := ConditionEvaluation{State: True, Reason: "流程未配置全局条件"}
	if len(workflow.Conditions.Conditions) > 0 || len(workflow.Conditions.Groups) > 0 {
		evaluation = EvaluateConditionGroup(workflow.Conditions, snapshot)
	}
	result.TriggerState = evaluation.State
	result.TriggerReason = evaluation.Reason
	if evaluation.State != True {
		// false 与 unknown 分开记录，调用方可以据此区分条件未满足和数据源异常。
		if evaluation.State == False {
			result.Status = "skipped_false"
		} else {
			result.Status = "skipped_unknown"
		}
		result.FinishedAt = now()
		return result, nil
	}

	// 每条命中入边只在前驱完成后到达一次，汇合节点由最后到达的前驱启动。
	steps := make(map[string]plannedNode, len(workflow.Nodes))
	pending := make(map[string]int, len(workflow.Nodes))
	for _, step := range planWorkflow(workflow, snapshot) {
		steps[step.node.ID] = step
		pending[step.node.ID] = step.parents
	}
	var resultMu sync.Mutex
	successActions := 0
	failedActions := 0
	unknownConditions := 0
	falseConditions := 0
	var runNode func(context.Context, string) error
	// runChildren 根据出边数量决定执行方式，单条出边自然串行，多条出边表示分叉并行。
	runChildren := func(runCtx context.Context, children []string, runNodeFunc func(context.Context, string) error) error {
		if len(children) == 0 {
			return nil
		}
		if len(children) > 1 {
			return runParallelChildren(runCtx, children, runNodeFunc)
		}
		for _, child := range children {
			if err := runNodeFunc(runCtx, child); err != nil {
				return err
			}
		}
		return nil
	}
	runNode = func(runCtx context.Context, id string) error {
		resultMu.Lock()
		if pending[id] > 1 {
			pending[id]--
			resultMu.Unlock()
			return nil
		}
		resultMu.Unlock()
		step := steps[id]
		node := step.node
		nodeStarted := now()
		nodeResult := NodeResult{NodeID: id, Label: node.Label, Status: "success", StartedAt: nodeStarted}
		var actionErr error
		conditionEvaluation := step.condition
		if conditionEvaluation != nil {
			nodeResult.Status = "condition_" + conditionEvaluation.State.String()
			nodeResult.Message = conditionEvaluation.Reason
			resultMu.Lock()
			if step.branch != "" {
				result.MatchedBranches = append(result.MatchedBranches, step.node.ID+":"+step.branch)
			}
			if conditionEvaluation.State == Unknown {
				unknownConditions++
			} else if conditionEvaluation.State == False {
				falseConditions++
			}
			resultMu.Unlock()
		} else if node.Action != nil {
			actionResult, err := executor.Execute(runCtx, *node.Action)
			nodeResult.Message = actionResult.Message
			if err != nil {
				nodeResult.Status = "failed"
				nodeResult.Message = err.Error()
				nodeResult.FailedAction = node.Action
				actionErr = err
				resultMu.Lock()
				failedActions++
				resultMu.Unlock()
			} else {
				resultMu.Lock()
				successActions++
				resultMu.Unlock()
			}
		}
		nodeResult.FinishedAt = now()
		resultMu.Lock()
		result.Nodes = append(result.Nodes, nodeResult)
		resultMu.Unlock()

		// 命中分支沿快照确定的出边继续，动作失败也会向已配置的后继报告完成。
		branchErr := runChildren(runCtx, step.children, runNode)
		if actionErr != nil {
			// 动作错误仍保留在节点运行记录中，同时确保后继已经执行。
			if branchErr != nil {
				return fmt.Errorf("动作失败: %v；后继执行失败: %w", actionErr, branchErr)
			}
			return actionErr
		}
		return branchErr
	}

	err := runNode(ctx, workflow.Entry)
	if err != nil {
		// 并行分支或串行前缀已完成时，明确标记部分成功，方便运行记录重试失败动作。
		if successActions > 0 && failedActions > 0 {
			result.Status = "partial"
		} else {
			result.Status = "failed"
		}
	} else {
		// 动态条件分支没有命中时也要在运行记录中区分 false 和 unknown，避免看起来像执行了动作。
		if failedActions > 0 && successActions > 0 {
			result.Status = "partial"
		} else if failedActions > 0 {
			result.Status = "failed"
		} else if successActions == 0 && failedActions == 0 && unknownConditions > 0 {
			result.Status = "skipped_unknown"
		} else if successActions == 0 && failedActions == 0 && falseConditions > 0 {
			result.Status = "skipped_false"
		} else {
			result.Status = "success"
		}
	}
	// 并行分支的完成顺序不稳定，返回前按开始时间整理运行记录。
	SortNodeResults(result.Nodes)
	result.FinishedAt = now()
	return result, err
}

// runParallelChildren 等待所有并行分支完成，并返回首个错误作为汇总错误。
func runParallelChildren(ctx context.Context, children []string, runNode func(context.Context, string) error) error {
	var wait sync.WaitGroup
	var errorMu sync.Mutex
	var firstErr error
	for _, child := range children {
		child := child
		wait.Add(1)
		go func() {
			defer wait.Done()
			if err := runNode(ctx, child); err != nil {
				errorMu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				errorMu.Unlock()
			}
		}()
	}
	wait.Wait()
	return firstErr
}

// SortNodeResults 按开始时间展示；同一时刻保留写入次序，避免快速后继排在前驱之前。
func SortNodeResults(results []NodeResult) {
	sort.SliceStable(results, func(i, j int) bool {
		return results[i].StartedAt.Before(results[j].StartedAt)
	})
}
