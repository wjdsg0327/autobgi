package automation

// WorkflowRoute 返回本次快照命中的节点、分支和动作；拓扑顺序中的并行节点没有先后约束。
type WorkflowRoute struct {
	NodeIDs         []string `json:"nodeIds"`
	EdgeIDs         []string `json:"edgeIds"`
	MatchedBranches []string `json:"matchedBranches"`
	ActionIDs       []string `json:"actionIds"`
}

// plannedNode 保存节点的实际前驱数量，未命中的条件分支不参与汇合。
type plannedNode struct {
	node      Node
	parents   int
	children  []string
	condition *ConditionEvaluation
	branch    string
}

// planNode 在固定快照上只选中一组出边，历史条件没有专门的真假出口时沿原默认线继续。
func planNode(node Node, snapshot Snapshot, parents int) plannedNode {
	step := plannedNode{node: node, parents: parents}
	var evaluation ConditionEvaluation
	switch {
	case node.Condition != nil:
		evaluation = EvaluateCondition(*node.Condition, snapshot)
	case node.ConditionGroup != nil:
		evaluation = EvaluateConditionGroup(*node.ConditionGroup, snapshot)
	default:
		step.children = actionChildren(node)
		return step
	}
	step.condition = &evaluation
	switch {
	case evaluation.State == Unknown:
		// 仅在条件本身无法求值时结束此分支；缺少读数已在条件求值时归为 False。
		return step
	case evaluation.State == True && len(node.OnTrue) > 0:
		step.children, step.branch = node.OnTrue, "true"
	case evaluation.State == False && len(node.OnFalse) > 0:
		step.children, step.branch = node.OnFalse, "false"
	default:
		step.children = node.Next
	}
	return step
}

// planWorkflow 按完整连线的拓扑顺序处理节点，只有已经激活的前驱才能给子节点增加运行依赖。
// 调用方已校验入口、可达性和循环，执行和预览复用相同的分支判断。
func planWorkflow(workflow Workflow, snapshot Snapshot) []plannedNode {
	workflow = normalizeWorkflowEdges(workflow)
	nodes := make(map[string]Node, len(workflow.Nodes))
	remaining := make(map[string]int, len(workflow.Nodes))
	for _, node := range workflow.Nodes {
		nodes[node.ID] = node
		for _, child := range workflowNodeChildren(node) {
			remaining[child]++
		}
	}
	activeParents := make(map[string]int, len(nodes))
	queue := []string{workflow.Entry}
	plan := make([]plannedNode, 0, len(nodes))
	for len(queue) > 0 {
		node := nodes[queue[0]]
		queue = queue[1:]
		if node.ID == workflow.Entry || activeParents[node.ID] > 0 {
			step := planNode(node, snapshot, activeParents[node.ID])
			plan = append(plan, step)
			for _, child := range step.children {
				activeParents[child]++
			}
		}
		// 即使当前分支未命中，也要释放拓扑顺序，让另一条已命中的路线可以汇合。
		for _, child := range workflowNodeChildren(node) {
			remaining[child]--
			if remaining[child] == 0 {
				queue = append(queue, child)
			}
		}
	}
	return plan
}

// PreviewRoute 只给出会进入的节点，不调用宿主动作；空路线同样返回数组。
func PreviewRoute(workflow Workflow, snapshot Snapshot) (WorkflowRoute, error) {
	route := WorkflowRoute{NodeIDs: []string{}, EdgeIDs: []string{}, MatchedBranches: []string{}, ActionIDs: []string{}}
	global, err := EvaluateWorkflow(workflow, snapshot)
	if err != nil || global.State != True {
		return route, err
	}
	// 保留原画布边的 ID。领域执行计划只需后继节点，同一目标可以由不同的条件出口连入。
	outgoing := make(map[string][]Edge)
	for _, edge := range workflow.Edges {
		if edge.ID != "" {
			outgoing[edge.Source] = append(outgoing[edge.Source], edge)
		}
	}
	for _, step := range planWorkflow(workflow, snapshot) {
		route.NodeIDs = append(route.NodeIDs, step.node.ID)
		if step.branch != "" {
			route.MatchedBranches = append(route.MatchedBranches, step.node.ID+":"+step.branch)
		}
		if step.condition == nil && step.node.Action != nil {
			route.ActionIDs = append(route.ActionIDs, step.node.ID)
		}
		// 未知条件和终点没有后续路线；其余节点沿执行计划已选定的出口收集全部并行边。
		if len(step.children) == 0 {
			continue
		}
		selectedHandle := canonicalBranch(step.branch)
		for _, edge := range outgoing[step.node.ID] {
			if step.condition == nil || canonicalBranch(edge.Branch) == selectedHandle {
				route.EdgeIDs = append(route.EdgeIDs, edge.ID)
			}
		}
	}
	return route, nil
}
