package MaaRuntime

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

const (
	pipelineTargetModePipeline = "pipeline"
	pipelineTargetModeExternal = "external"
	pipelineTargetModeNone     = "none"
)

// PipelineRunRequirements 描述从指定入口出发的目标依赖，供页面和调度器共用。
type PipelineRunRequirements struct {
	TargetMode        string   `json:"targetMode"`
	Entry             string   `json:"entry"`
	Reachable         []string `json:"reachable"`
	HasPipelineTarget bool     `json:"hasPipelineTarget"`
}

type pipelineRequirementState struct {
	NodeID              string
	PipelineTargetReady bool
}

type pipelineWindowAliasIssue struct {
	NodeID string
	Alias  string
}

type pipelineWindowContextIssue struct {
	NodeID  string
	Aliases []string
}

func pipelineAnalysisEntry(content map[string]interface{}, requestedEntry string) string {
	entry := strings.TrimSpace(requestedEntry)
	if entry != "" {
		if _, ok := content[entry]; ok {
			return entry
		}
	}
	return defaultPipelineEntry(content)
}

// analyzePipelineRunRequirements 保守遍历成功和失败分支；任一路径提前使用控制器都要求外部目标。
func analyzePipelineRunRequirements(content map[string]interface{}, requestedEntry string) PipelineRunRequirements {
	entry := pipelineAnalysisEntry(content, requestedEntry)
	result := PipelineRunRequirements{TargetMode: pipelineTargetModeNone, Entry: entry, Reachable: []string{}}
	if entry == "" {
		return result
	}

	queue := []pipelineRequirementState{{NodeID: entry}}
	visited := make(map[string]bool)
	reachable := make(map[string]bool)
	requiresExternal := false
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		stateKey := fmt.Sprintf("%s:%t", current.NodeID, current.PipelineTargetReady)
		if visited[stateKey] {
			continue
		}
		visited[stateKey] = true

		node, ok := content[current.NodeID].(map[string]interface{})
		if !ok {
			continue
		}
		reachable[current.NodeID] = true
		params := flattenMaaNode(node)
		recognition := maaNodeType(node["recognition"], "DirectHit")
		action := maaNodeType(node["action"], "DoNothing")
		customAction := strings.TrimSpace(fmt.Sprint(params["custom_action"]))
		acquiresTarget := strings.EqualFold(action, "Custom") && strings.EqualFold(customAction, acquireWindowActionName)
		switchesTarget := strings.EqualFold(action, "Custom") && strings.EqualFold(customAction, switchWindowActionName)
		// 获取窗口只有成功后才能提供控制器；失败分支必须沿用执行前的目标状态。
		successTargetReady := current.PipelineTargetReady || acquiresTarget
		if acquiresTarget || switchesTarget {
			result.HasPipelineTarget = true
		}
		if !successTargetReady && !pipelineNodeControllerFree(recognition, action, customAction) {
			requiresExternal = true
		}

		branches := []struct {
			value       interface{}
			targetReady bool
		}{
			{value: node["next"], targetReady: successTargetReady},
			{value: node["on_error"], targetReady: current.PipelineTargetReady},
		}
		for _, branch := range branches {
			if !branch.targetReady && pipelineHasDynamicAnchorReference(branch.value) {
				// 动态 Anchor 的真实目标只能在运行时确定，未获取窗口时按最严格情况处理。
				requiresExternal = true
			}
			for _, target := range pipelineStaticNextNodes(branch.value) {
				if _, exists := content[target]; exists {
					queue = append(queue, pipelineRequirementState{NodeID: target, PipelineTargetReady: branch.targetReady})
				}
			}
		}
	}

	for nodeID := range reachable {
		result.Reachable = append(result.Reachable, nodeID)
	}
	sort.Strings(result.Reachable)
	switch {
	case requiresExternal:
		result.TargetMode = pipelineTargetModeExternal
	case result.HasPipelineTarget:
		result.TargetMode = pipelineTargetModePipeline
	default:
		result.TargetMode = pipelineTargetModeNone
	}
	return result
}

func pipelineNodeControllerFree(recognition, action, customAction string) bool {
	if !strings.EqualFold(recognition, "DirectHit") {
		return false
	}
	if strings.EqualFold(action, "DoNothing") || strings.EqualFold(action, "StopTask") {
		return true
	}
	if !strings.EqualFold(action, "Custom") {
		return false
	}
	return strings.EqualFold(customAction, startProcessActionName) ||
		strings.EqualFold(customAction, acquireWindowActionName) ||
		strings.EqualFold(customAction, switchWindowActionName)
}

func pipelineHasDynamicAnchorReference(value interface{}) bool {
	var items []interface{}
	switch typed := value.(type) {
	case []interface{}:
		items = typed
	case []string:
		items = make([]interface{}, 0, len(typed))
		for _, item := range typed {
			items = append(items, item)
		}
	default:
		items = []interface{}{value}
	}
	for _, item := range items {
		if parseMaaNodeReference(item).Anchor {
			return true
		}
	}
	return false
}

// analyzePipelineWindowAliases 按成功和失败出口分别传播已登记别名，防止切换到尚未获取的窗口。
func analyzePipelineWindowAliases(content map[string]interface{}, requestedEntry string) []pipelineWindowAliasIssue {
	entry := pipelineAnalysisEntry(content, requestedEntry)
	if entry == "" {
		return nil
	}

	// 同一节点的集合表示从所有可达路径进入时都已经获取的别名；路径汇合时取交集。
	acquiredByNode := map[string]map[string]bool{entry: {}}
	queue := []string{entry}
	issues := make(map[string]pipelineWindowAliasIssue)
	for len(queue) > 0 {
		nodeID := queue[0]
		queue = queue[1:]
		acquired := acquiredByNode[nodeID]
		node, ok := content[nodeID].(map[string]interface{})
		if !ok {
			continue
		}
		params := flattenMaaNode(node)
		action := maaNodeType(node["action"], "DoNothing")
		customAction := strings.TrimSpace(fmt.Sprint(params["custom_action"]))
		alias := pipelineWindowActionAlias(params["custom_action_param"])
		isAcquire := strings.EqualFold(action, "Custom") && strings.EqualFold(customAction, acquireWindowActionName)
		isSwitch := strings.EqualFold(action, "Custom") && strings.EqualFold(customAction, switchWindowActionName)
		if isSwitch && alias == "" {
			alias = pipelineSwitchWindowAlias(params["custom_action_param"])
		}
		// 直接选择器切换会在当前节点创建目标，不要求前面已有同名获取窗口节点。
		directSwitch := isSwitch && pipelineSwitchWindowHasSelector(params["custom_action_param"])
		if isSwitch && !directSwitch && alias != "" && !acquired[alias] {
			issues[nodeID+"\x00"+alias] = pipelineWindowAliasIssue{NodeID: nodeID, Alias: alias}
		}
		afterSuccess := clonePipelineWindowAliases(acquired)
		if (isAcquire || directSwitch) && alias != "" {
			afterSuccess[alias] = true
		}
		for _, target := range pipelineStaticNextNodes(node["next"]) {
			if _, exists := content[target]; exists && mergePipelineWindowAliases(acquiredByNode, target, afterSuccess) {
				queue = append(queue, target)
			}
		}
		for _, target := range pipelineStaticNextNodes(node["on_error"]) {
			if _, exists := content[target]; exists && mergePipelineWindowAliases(acquiredByNode, target, acquired) {
				queue = append(queue, target)
			}
		}
	}
	result := make([]pipelineWindowAliasIssue, 0, len(issues))
	for _, issue := range issues {
		result = append(result, issue)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].NodeID == result[j].NodeID {
			return result[i].Alias < result[j].Alias
		}
		return result[i].NodeID < result[j].NodeID
	})
	return result
}

func pipelineWindowActionAlias(value interface{}) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	if text, ok := value.(string); ok {
		raw = []byte(strings.TrimSpace(text))
	}
	var param struct {
		Alias string `json:"alias"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &param) != nil {
		return ""
	}
	return strings.TrimSpace(param.Alias)
}

// pipelineSwitchWindowHasSelector 判断 Pipeline 节点是否携带直接窗口选择器。
func pipelineSwitchWindowHasSelector(value interface{}) bool {
	decoded, err := decodeSwitchWindowParamValue(value)
	return err == nil && switchWindowParamHasSelector(decoded)
}

// pipelineSwitchWindowAlias 为直接选择器切换生成与运行时一致的别名。
func pipelineSwitchWindowAlias(value interface{}) string {
	decoded, err := decodeSwitchWindowParamValue(value)
	if err != nil || !switchWindowParamHasSelector(decoded) {
		return ""
	}
	return decoded.Alias
}

func clonePipelineWindowAliases(source map[string]bool) map[string]bool {
	result := make(map[string]bool, len(source))
	for alias, ready := range source {
		if ready {
			result[alias] = true
		}
	}
	return result
}

// mergePipelineWindowAliases 将新路径状态合并为所有已知路径的交集，返回目标状态是否发生变化。
func mergePipelineWindowAliases(states map[string]map[string]bool, nodeID string, incoming map[string]bool) bool {
	current, exists := states[nodeID]
	if !exists {
		states[nodeID] = clonePipelineWindowAliases(incoming)
		return true
	}
	changed := false
	for alias := range current {
		if !incoming[alias] {
			delete(current, alias)
			changed = true
		}
	}
	return changed
}

// analyzePipelineWindowContexts 汇总每个普通步骤执行前可能存在的当前窗口别名。
func analyzePipelineWindowContexts(content map[string]interface{}, requestedEntry string) []pipelineWindowContextIssue {
	entry := strings.TrimSpace(requestedEntry)
	if _, ok := content[entry]; entry == "" || !ok {
		entry = defaultPipelineEntry(content)
	}
	if entry == "" {
		return nil
	}
	states := map[string]map[string]bool{entry: {"": true}}
	queue := []string{entry}
	queued := map[string]bool{entry: true}
	for len(queue) > 0 {
		nodeID := queue[0]
		queue = queue[1:]
		queued[nodeID] = false
		node, ok := content[nodeID].(map[string]interface{})
		if !ok {
			continue
		}
		before := states[nodeID]
		params := flattenMaaNode(node)
		action := maaNodeType(node["action"], "DoNothing")
		customAction := strings.TrimSpace(fmt.Sprint(params["custom_action"]))
		alias := pipelineWindowActionAlias(params["custom_action_param"])
		if strings.EqualFold(action, "Custom") && strings.EqualFold(customAction, switchWindowActionName) && alias == "" {
			alias = pipelineSwitchWindowAlias(params["custom_action_param"])
		}
		changesWindow := strings.EqualFold(action, "Custom") &&
			(strings.EqualFold(customAction, acquireWindowActionName) || strings.EqualFold(customAction, switchWindowActionName)) && alias != ""
		afterSuccess := clonePipelineWindowAliases(before)
		if changesWindow {
			afterSuccess = map[string]bool{alias: true}
		}
		branches := []struct {
			targets []string
			aliases map[string]bool
		}{
			{targets: pipelineStaticNextNodes(node["next"]), aliases: afterSuccess},
			{targets: pipelineStaticNextNodes(node["on_error"]), aliases: before},
		}
		for _, branch := range branches {
			for _, target := range branch.targets {
				if _, exists := content[target]; !exists || !mergePipelineWindowContexts(states, target, branch.aliases) || queued[target] {
					continue
				}
				queue = append(queue, target)
				queued[target] = true
			}
		}
	}

	issues := make([]pipelineWindowContextIssue, 0)
	for nodeID, aliases := range states {
		if len(aliases) <= 1 {
			continue
		}
		node, ok := content[nodeID].(map[string]interface{})
		if !ok {
			continue
		}
		params := flattenMaaNode(node)
		action := maaNodeType(node["action"], "DoNothing")
		customAction := strings.TrimSpace(fmt.Sprint(params["custom_action"]))
		if strings.EqualFold(action, "Custom") && (strings.EqualFold(customAction, startProcessActionName) || strings.EqualFold(customAction, acquireWindowActionName) || strings.EqualFold(customAction, switchWindowActionName)) {
			continue
		}
		names := make([]string, 0, len(aliases))
		for alias := range aliases {
			if alias == "" {
				names = append(names, "未绑定/外部目标")
			} else {
				names = append(names, alias)
			}
		}
		sort.Strings(names)
		issues = append(issues, pipelineWindowContextIssue{NodeID: nodeID, Aliases: names})
	}
	sort.Slice(issues, func(i, j int) bool { return issues[i].NodeID < issues[j].NodeID })
	return issues
}

func mergePipelineWindowContexts(states map[string]map[string]bool, nodeID string, incoming map[string]bool) bool {
	current, exists := states[nodeID]
	if !exists {
		states[nodeID] = clonePipelineWindowAliases(incoming)
		return true
	}
	changed := false
	for alias := range incoming {
		if !current[alias] {
			current[alias] = true
			changed = true
		}
	}
	return changed
}

func pipelineStaticNextNodes(value interface{}) []string {
	items, ok := value.([]interface{})
	if !ok {
		items = []interface{}{value}
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		result = append(result, pipelineNextNodes(item)...)
	}
	return result
}

func validatePipelineWindowAliasOrder(content map[string]interface{}, entry string) error {
	entry = strings.TrimSpace(entry)
	if entry == "" {
		entry = defaultPipelineEntry(content)
	} else if _, exists := content[entry]; !exists {
		return fmt.Errorf("Pipeline 不包含入口节点: %s", entry)
	}
	if entry == "" {
		return nil
	}
	issues := analyzePipelineWindowAliases(content, entry)
	if len(issues) == 0 {
		contextIssues := analyzePipelineWindowContexts(content, entry)
		if len(contextIssues) == 0 {
			return nil
		}
		issue := contextIssues[0]
		return fmt.Errorf("步骤 %s 存在多个窗口来源（%s），请显式加入切换窗口步骤", issue.NodeID, strings.Join(issue.Aliases, "、"))
	}
	issue := issues[0]
	return fmt.Errorf("步骤 %s 切换的窗口别名尚未在所有路径上获取: %s", issue.NodeID, issue.Alias)
}

// validatePipelineOverrideWindowAliasOrder 校验页面内联 Pipeline；未提供 override 时保留旧运行方式。
func validatePipelineOverrideWindowAliasOrder(override interface{}, entry string) error {
	content := pipelineOverrideContent(override)
	if len(content) == 0 {
		return nil
	}
	return validatePipelineWindowAliasOrder(content, entry)
}
