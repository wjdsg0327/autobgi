// Package automation 提供原神自动化流程的条件、流程图和执行结果模型。
package automation

import "time"

// TriState 表示条件求值结果；数据条件缺少读数时返回 False，条件本身无法求值时返回 Unknown。
type TriState uint8

const (
	// Unknown 表示当前无法确认条件真假。
	Unknown TriState = iota
	// False 表示条件未满足，包括未取得所需数据。
	False
	// True 表示条件已确认成立。
	True
)

// String 返回稳定的接口展示值。
func (state TriState) String() string {
	switch state {
	case True:
		return "true"
	case False:
		return "false"
	default:
		return "unknown"
	}
}

// LogicalOperator 表示条件组的组合方式。
type LogicalOperator string

const (
	// OperatorAnd 要求所有子条件成立。
	OperatorAnd LogicalOperator = "and"
	// OperatorOr 要求至少一个子条件成立。
	OperatorOr LogicalOperator = "or"
)

// ConditionType 表示一个条件叶子的来源。
type ConditionType string

const (
	// ConditionAlways 用于构造只依赖动作的流程。
	ConditionAlways ConditionType = "always"
	// ConditionWeekday 按本地星期判断。
	ConditionWeekday ConditionType = "weekday"
	// ConditionInventory 按材料来源和数量判断。
	ConditionInventory ConditionType = "inventory"
	// ConditionOneDragonGroup 按一条龙配置组当前开关判断。
	ConditionOneDragonGroup ConditionType = "one_dragon_group_enabled"
	// ConditionDogFoodBLineToday 判断狗粮批发记录中今天是否安排 B 线。
	ConditionDogFoodBLineToday ConditionType = "dog_food_b_line_today"
)

// InventorySource 标识不同的原神库存来源。
type InventorySource string

const (
	// InventoryBagScan 表示背包扫描脚本记录。
	InventoryBagScan InventorySource = "bag_scan"
	// InventoryTeyvatNotebook 表示提瓦特记事本记录。
	InventoryTeyvatNotebook InventorySource = "teyvat_notebook"
	// InventoryGameBag 表示米游社原神背包接口数据。
	InventoryGameBag InventorySource = "game_bag"
)

// Comparator 表示数值条件的比较方式。
type Comparator string

const (
	// ComparatorEqual 判断数量等于阈值。
	ComparatorEqual Comparator = "eq"
	// ComparatorGreater 判断数量大于阈值。
	ComparatorGreater Comparator = "gt"
	// ComparatorGreaterOrEqual 判断数量大于等于阈值。
	ComparatorGreaterOrEqual Comparator = "gte"
	// ComparatorLess 判断数量小于阈值。
	ComparatorLess Comparator = "lt"
	// ComparatorLessOrEqual 判断数量小于等于阈值。
	ComparatorLessOrEqual Comparator = "lte"
	// ComparatorNotEqual 判断数量不等于阈值。
	ComparatorNotEqual Comparator = "neq"
	// ComparatorBetween 判断数量位于闭区间内。
	ComparatorBetween Comparator = "between"
)

// Condition 是可保存的条件叶子，Value 和 MaxValue 供数量比较使用。
type Condition struct {
	Type          ConditionType   `json:"type"`
	Source        InventorySource `json:"source,omitempty"`
	Material      string          `json:"material,omitempty"`
	Account       string          `json:"account,omitempty"`
	AccountUID    string          `json:"accountUid,omitempty"`
	AccountRegion string          `json:"accountRegion,omitempty"`
	Comparator    Comparator      `json:"comparator,omitempty"`
	Value         int64           `json:"value,omitempty"`
	MaxValue      int64           `json:"maxValue,omitempty"`
	Weekdays      []int           `json:"weekdays,omitempty"`
	ConfigName    string          `json:"configName,omitempty"`
	GroupName     string          `json:"groupName,omitempty"`
	Expected      bool            `json:"expected,omitempty"`
}

// ConditionGroup 递归保存 AND/OR 条件树，空组会在保存或执行前被拒绝。
type ConditionGroup struct {
	Operator   LogicalOperator  `json:"operator"`
	Conditions []Condition      `json:"conditions,omitempty"`
	Groups     []ConditionGroup `json:"groups,omitempty"`
}

// InventorySnapshot 保存某一来源的一次库存快照。
type InventorySnapshot struct {
	Known  bool             `json:"known"`
	Values map[string]int64 `json:"values,omitempty"`
}

// GroupState 表示一个一条龙配置组的已知开关状态。
type GroupState struct {
	Known   bool `json:"known"`
	Enabled bool `json:"enabled"`
}

// DogFoodLineSnapshot 保存狗粮批发当天线路的读取结果。
// Known 为 false 时表示文件缺失、当天没有记录或线路格式无法识别。
type DogFoodLineSnapshot struct {
	Known bool   `json:"known"`
	Line  string `json:"line,omitempty"`
}

// Snapshot 是条件求值器的统一输入，数据读取和条件逻辑由调用方解耦。
type Snapshot struct {
	Now         time.Time                             `json:"now"`
	Inventories map[InventorySource]InventorySnapshot `json:"inventories,omitempty"`
	// InventoryByAccount 保存同一来源的多账号快照，规则按显式账号读取时优先使用这里的数据。
	InventoryByAccount map[InventorySource]map[string]InventorySnapshot `json:"inventoryByAccount,omitempty"`
	// InventoryByIdentity 按米游社账户、UID 和区服固定原神背包来源。
	InventoryByIdentity map[InventorySource]map[string]InventorySnapshot `json:"inventoryByIdentity,omitempty"`
	OneDragonGroups     map[string]map[string]GroupState                 `json:"oneDragonGroups,omitempty"`
	DogFoodLine         DogFoodLineSnapshot                              `json:"dogFoodLine"`
}

// ConditionEvaluation 保存条件树的三态结果与可读原因。
type ConditionEvaluation struct {
	State  TriState `json:"state"`
	Reason string   `json:"reason,omitempty"`
}

// Action 描述一个可由宿主适配到现有任务注册表的动作。
type Action struct {
	Type string `json:"type"`
	Data string `json:"data,omitempty"`
}

// NodeKind 标识画布节点的用途，条件节点可以在运行时选择 true/false 分支。
type NodeKind string

const (
	// NodeKindStart 是流程入口节点。
	NodeKindStart NodeKind = "start"
	// NodeKindCondition 是单条件或条件组节点。
	NodeKindCondition NodeKind = "condition"
	// NodeKindAction 是执行宿主动作的节点。
	NodeKindAction NodeKind = "action"
	// NodeKindGroup 是只负责串行或并行调度后继节点的容器节点。
	NodeKindGroup NodeKind = "group"
	// NodeKindEnd 是流程结束节点。
	NodeKindEnd NodeKind = "end"
)

// Edge 是画布保存的有向连接，Branch 可取 default、true、false 或 error。
// Mode 仅为历史定义保留，当前执行器始终根据同一节点的出边数量决定串行或并行。
type Edge struct {
	ID     string   `json:"id,omitempty"`
	Source string   `json:"source"`
	Target string   `json:"target"`
	Branch string   `json:"branch,omitempty"`
	Mode   NodeMode `json:"mode,omitempty"`
}

// NodeMode 是历史流程定义中的兼容字段，当前执行器不再使用它选择串行或并行。
// 串行流程通过单条出边连接下一个节点，并行流程通过同一输出句柄连接多条出边。
type NodeMode string

const (
	// NodeModeSerial 兼容历史 JSON 中的串行标记。
	NodeModeSerial NodeMode = "serial"
	// NodeModeParallel 兼容历史 JSON 中的并行标记。
	NodeModeParallel NodeMode = "parallel"
)

// Node 是自动化流程图中的节点，Action 为空时可作为纯连接节点。
type Node struct {
	ID     string   `json:"id"`
	Kind   NodeKind `json:"kind,omitempty"`
	Label  string   `json:"label,omitempty"`
	Action *Action  `json:"action,omitempty"`
	// Condition 或 ConditionGroup 非空时，节点会根据三态结果选择分支。
	Condition      *Condition      `json:"condition,omitempty"`
	ConditionGroup *ConditionGroup `json:"conditionGroup,omitempty"`
	Mode           NodeMode        `json:"mode,omitempty"`
	Next           []string        `json:"next,omitempty"`
	// OnTrue 和 OnFalse 仅为旧版流程数据保留，行为节点执行后会与 Next 合并继续。
	OnTrue  []string `json:"onTrue,omitempty"`
	OnFalse []string `json:"onFalse,omitempty"`
}

// Workflow 是一个包含条件树和动作 DAG 的完整自动化定义。
type Workflow struct {
	Entry      string         `json:"entry"`
	Conditions ConditionGroup `json:"conditions"`
	Nodes      []Node         `json:"nodes"`
	// Edges 保存 Vue Flow 等编辑器的原始连线，执行前会转换成节点分支列表。
	Edges []Edge `json:"edges,omitempty"`
}

// ActionResult 是宿主动作适配器返回的简短结果。
type ActionResult struct {
	Message string `json:"message,omitempty"`
}

// NodeResult 保存单个流程节点的执行状态。
type NodeResult struct {
	NodeID string `json:"nodeId"`
	// 运行当时的节点名称随记录保存，方便规则重命名或删除节点后回看。
	Label string `json:"label,omitempty"`
	// 只为失败节点记录当时实际调用的动作参数，重试不再读取已经改名或换目标的节点。
	FailedAction *Action   `json:"failedAction,omitempty"`
	Status       string    `json:"status"`
	Message      string    `json:"message,omitempty"`
	StartedAt    time.Time `json:"startedAt"`
	FinishedAt   time.Time `json:"finishedAt"`
}

// WorkflowResult 保存一次条件判断和动作图执行的完整摘要。
type WorkflowResult struct {
	Status        string   `json:"status"`
	TriggerState  TriState `json:"triggerState"`
	TriggerReason string   `json:"triggerReason,omitempty"`
	// Snapshot 保存本次判断使用的完整条件快照，便于运行记录复盘数据来源。
	Snapshot Snapshot `json:"snapshot,omitempty"`
	// MatchedBranches 记录条件命中的节点路径，便于运行记录复盘流程走向。
	MatchedBranches []string     `json:"matchedBranches,omitempty"`
	Nodes           []NodeResult `json:"nodes,omitempty"`
	StartedAt       time.Time    `json:"startedAt"`
	FinishedAt      time.Time    `json:"finishedAt"`
}
