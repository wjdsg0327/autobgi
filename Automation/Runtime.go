package Automation

import (
	"auto-bgi/ArtifactsBulkSupply"
	"auto-bgi/bgiStatus"
	domain "auto-bgi/genshin/automation"
	"auto-bgi/genshin/mysaccount"
	"auto-bgi/models"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"auto-bgi/JsScript/BagScan"
	"auto-bgi/JsScript/TeyvatNotebook"
	"auto-bgi/MysSignIn"
	"auto-bgi/ScriptManagement"
	"auto-bgi/config"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Manager 负责规则持久化、条件快照读取和动作执行。
type Manager struct {
	db      *gorm.DB
	service *domain.Service
	// 长时间占用的执行锁与短时间占用的规则登记锁分离，重复点击立即得到运行中提示。
	executionMu sync.Mutex
	runningMu   sync.Mutex
	// running 记录当前正在执行的规则，防止用户连续点击启动按钮重复下发动作。
	running map[uint]struct{}
}

// RegisterManagerRoutes 保留只提供数据库的宿主入口。
func RegisterManagerRoutes(router *gin.RouterGroup, db *gorm.DB) {
	NewManager(db).RegisterRoutes(router)
}

// RegisterRoutes 绑定当前管理器，确保页面与值班表共享同一套执行锁。
func (manager *Manager) RegisterRoutes(router *gin.RouterGroup) {
	automation := router.Group("/automation")
	automation.GET("/rules", manager.listRules)
	automation.POST("/rules", manager.createRule)
	automation.PUT("/rules/:id", manager.updateRule)
	automation.DELETE("/rules/:id", manager.deleteRule)
	automation.POST("/rules/:id/validate", manager.validateRule)
	automation.POST("/rules/:id/preview", manager.previewRule)
	automation.POST("/rules/:id/run", manager.runRule)
	automation.GET("/runs", manager.listRuns)
	automation.GET("/runs/:id", manager.getRun)
	automation.POST("/runs/:id/retry", manager.retryRun)
}

// NewManager 创建使用实时数据适配器的自动化管理器。
func NewManager(db *gorm.DB) *Manager {
	provider := liveSnapshotProvider{}
	runner := AutomationActionRunner{}
	return &Manager{db: db, service: domain.NewService(provider, runner), running: make(map[uint]struct{})}
}

// beginRun 在动作执行前登记规则，重复启动同一规则时直接返回冲突。
func (manager *Manager) beginRun(ruleID uint) error {
	manager.runningMu.Lock()
	defer manager.runningMu.Unlock()
	if manager.running == nil {
		manager.running = make(map[uint]struct{})
	}
	if _, exists := manager.running[ruleID]; exists {
		return errors.New("该自动化规则正在执行，请等待本次流程完成")
	}
	manager.running[ruleID] = struct{}{}
	return nil
}

// endRun 清理运行标记，确保动作失败或请求取消后仍可再次启动规则。
func (manager *Manager) endRun(ruleID uint) {
	manager.runningMu.Lock()
	delete(manager.running, ruleID)
	manager.runningMu.Unlock()
}

// frontendRule 是前端编辑器使用的兼容模型，保存时原样保留以便页面刷新继续编辑。
type frontendRule struct {
	ID         uint               `json:"id"`
	Name       string             `json:"name"`
	Enabled    bool               `json:"enabled"`
	Trigger    frontendTrigger    `json:"trigger"`
	Conditions frontendConditions `json:"conditions"`
	Actions    frontendActions    `json:"actions"`
	// Graph 是新流程编辑器保存的动态节点和连线，存在时优先于旧平面字段。
	Graph *frontendGraph `json:"graph,omitempty"`
}

// frontendGraph 保存 Vue Flow 的节点、连线和入口标识。
type frontendGraph struct {
	Version      int                 `json:"version"`
	Entry        string              `json:"entry"`
	EntryNodeIDs []string            `json:"entryNodeIds,omitempty"`
	Nodes        []frontendGraphNode `json:"nodes"`
	Edges        []frontendGraphEdge `json:"edges"`
}

// frontendGraphNode 是前端节点的兼容解析模型，位置字段由后端原样持久化但不参与执行。
type frontendGraphNode struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// Type 和 Data 兼容直接保存 Vue Flow 节点的 type/data 包装格式。
	Type  string          `json:"type,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
	Label string          `json:"label"`
	Mode  string          `json:"mode"`
	// Position 由画布维护，后端不参与计算，但需要在保存规则时原样保留节点坐标。
	Position       json.RawMessage `json:"position,omitempty"`
	Condition      json.RawMessage `json:"condition"`
	ConditionGroup json.RawMessage `json:"conditionGroup"`
	Action         json.RawMessage `json:"action"`
}

// frontendGraphEdge 保留画布边的分支句柄，branch 兼容 sourceHandle 的旧命名。
type frontendGraphEdge struct {
	ID           string `json:"id"`
	Source       string `json:"source"`
	Target       string `json:"target"`
	Branch       string `json:"branch"`
	SourceHandle string `json:"sourceHandle"`
	Mode         string `json:"mode"`
}

type frontendTrigger struct {
	Weekdays []int `json:"weekdays"`
}

type frontendConditions struct {
	Logic string              `json:"logic"`
	Items []frontendCondition `json:"items"`
}

type frontendCondition struct {
	ID              string `json:"id"`
	Type            string `json:"type"`
	Source          string `json:"source"`
	Material        string `json:"material"`
	Operator        string `json:"operator"`
	Comparator      string `json:"comparator"`
	Value           int64  `json:"value"`
	MaxValue        int64  `json:"maxValue"`
	Weekdays        []int  `json:"weekdays"`
	Account         string `json:"account"`
	UID             string `json:"uid"`
	Region          string `json:"region"`
	Config          string `json:"config"`
	ConfigName      string `json:"configName"`
	Group           string `json:"group"`
	RecordID        string `json:"recordId"`
	Expected        bool   `json:"expected"`
	ExpectedEnabled bool   `json:"expectedEnabled"`
}

type frontendActions struct {
	Mode  string           `json:"mode"`
	Items []frontendAction `json:"items"`
}

// 更新脚本的动作标识在目录、保存转换和执行入口共用。
const updateScriptsAction = "update_scripts"

// 脚本列表保留原始 JSON，校验时才能区分未选择和损坏的参数。
type scriptUpdateParams struct {
	ScriptNames json.RawMessage `json:"scriptNames,omitempty"`
}

type frontendAction struct {
	scriptUpdateParams
	ID   string `json:"id"`
	Type string `json:"type"`
	// Next、OnTrue、OnFalse 允许动作节点保存显式的 DAG 后继连接。
	Next    []string `json:"next"`
	OnTrue  []string `json:"onTrue"`
	OnFalse []string `json:"onFalse"`
	Target  string   `json:"target"`
	Config  string   `json:"config"`
	Group   string   `json:"group"`
	Groups  []string `json:"groups"`
	Enabled bool     `json:"enabled"`
	Folder  string   `json:"folder"`
	Channel string   `json:"channel"`
	Message string   `json:"message"`
	// WorkshopTargetType 和 WorkshopTargetID 保存凯瑟琳工坊脚本或队列的稳定选择。
	WorkshopTargetType string `json:"workshopTargetType"`
	WorkshopTargetID   string `json:"workshopTargetId"`
}

// listRules 返回前端可以直接编辑的规则对象，而不是暴露内部 Definition 字段。
func (manager *Manager) listRules(context *gin.Context) {
	var rows []models.AutomationRule
	if err := manager.db.Find(&rows).Error; err != nil {
		writeAutomationError(context, http.StatusInternalServerError, err)
		return
	}
	result := make([]gin.H, 0, len(rows))
	for _, row := range rows {
		result = append(result, manager.ruleResponse(row))
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

// createRule 校验前端规则后保存原始 JSON，确保后续编辑不丢失画布字段。
func (manager *Manager) createRule(context *gin.Context) {
	manager.saveRule(context, 0)
}

// updateRule 更新指定规则并保留数据库创建时间。
func (manager *Manager) updateRule(context *gin.Context) {
	id, err := strconv.ParseUint(context.Param("id"), 10, 64)
	if err != nil || id == 0 {
		writeAutomationError(context, http.StatusBadRequest, errors.New("规则 ID 无效"))
		return
	}
	manager.saveRule(context, uint(id))
}

// saveRule 统一处理新增和更新，校验失败时不写入数据库。
func (manager *Manager) saveRule(context *gin.Context, id uint) {
	payload, raw, err := decodeFrontendRule(context)
	if err != nil {
		writeAutomationError(context, http.StatusBadRequest, err)
		return
	}
	if _, err := manager.workflowFromPayload(payload); err != nil {
		writeAutomationError(context, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(payload.Name) == "" {
		writeAutomationError(context, http.StatusBadRequest, errors.New("规则名称不能为空"))
		return
	}
	if manager.db == nil {
		writeAutomationError(context, http.StatusServiceUnavailable, errors.New("数据库未初始化"))
		return
	}
	var row models.AutomationRule
	if id > 0 {
		if err := manager.db.First(&row, id).Error; err != nil {
			writeAutomationError(context, http.StatusNotFound, err)
			return
		}
	}
	row.Name = strings.TrimSpace(payload.Name)
	row.Enabled = payload.Enabled
	// 规则本身按次启动，值班表的时间设置保存在其对应任务中。
	row.TriggerMode = "manual"
	row.Definition = string(raw)
	if err := manager.db.Save(&row).Error; err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeAutomationError(context, http.StatusConflict, errors.New("规则名称已存在，请更换名称后重试"))
			return
		}
		writeAutomationError(context, http.StatusInternalServerError, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "data": manager.ruleResponse(row), "rule": manager.ruleResponse(row)})
}

// deleteRule 删除规则及其运行记录，保持页面删除操作的一致性。
func (manager *Manager) deleteRule(context *gin.Context) {
	id, err := parsePathID(context)
	if err != nil {
		writeAutomationError(context, http.StatusBadRequest, err)
		return
	}
	if err := manager.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("rule_id = ?", id).Delete(&models.AutomationRun{}).Error; err != nil {
			return err
		}
		return tx.Delete(&models.AutomationRule{}, id).Error
	}); err != nil {
		writeAutomationError(context, http.StatusInternalServerError, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"success": true})
}

// validateRule 只校验图定义，不读取外部库存，也不会执行动作。
func (manager *Manager) validateRule(context *gin.Context) {
	payload, _, err := manager.readRulePayload(context)
	if err != nil {
		writeAutomationError(context, http.StatusBadRequest, err)
		return
	}
	workflow, err := manager.workflowFromPayload(payload)
	if err != nil {
		context.JSON(http.StatusOK, gin.H{"success": true, "valid": false, "errors": []string{err.Error()}})
		return
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "valid": true, "workflow": workflow})
}

// previewRule 读取一次数据快照并返回条件三态结果，绝不执行动作。
func (manager *Manager) previewRule(context *gin.Context) {
	payload, _, err := manager.readRulePayload(context)
	if err != nil {
		writeAutomationError(context, http.StatusBadRequest, err)
		return
	}
	workflow, err := manager.workflowFromPayload(payload)
	if err != nil {
		context.JSON(http.StatusOK, gin.H{"success": true, "valid": false, "errors": []string{err.Error()}})
		return
	}
	evaluation, snapshot, err := manager.service.Evaluate(context.Request.Context(), workflow)
	if err != nil {
		writeAutomationError(context, http.StatusBadRequest, err)
		return
	}
	// 路线与条件详情共用刚读取的快照，预览不会启动一条龙或发送通知。
	route, err := domain.PreviewRoute(workflow, snapshot)
	if err != nil {
		writeAutomationError(context, http.StatusBadRequest, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "valid": true, "evaluation": evaluation, "conditions": previewConditionDetails(payload, snapshot), "nodes": previewGraphNodeDetails(workflow, snapshot), "route": route, "snapshot": snapshot, "workflow": workflow})
}

// previewGraphNodeDetails 返回动态画布中每个条件节点的实时三态结果。
func previewGraphNodeDetails(workflow domain.Workflow, snapshot domain.Snapshot) []gin.H {
	items := make([]gin.H, 0)
	for _, node := range workflow.Nodes {
		if node.Condition == nil && node.ConditionGroup == nil {
			continue
		}
		var item gin.H
		if node.Condition != nil {
			item = previewLeaf(*node.Condition, snapshot)
		} else {
			item = previewGroup(*node.ConditionGroup, snapshot)
		}
		item["nodeId"], item["label"] = node.ID, node.Label
		items = append(items, item)
	}
	return items
}

// previewGroup 递归保留组内逻辑和每项判定，即使某一项未知也可查看其他材料的实际值。
func previewGroup(group domain.ConditionGroup, snapshot domain.Snapshot) gin.H {
	evaluation := domain.EvaluateConditionGroup(group, snapshot)
	items := make([]gin.H, 0, len(group.Conditions)+len(group.Groups))
	for _, leaf := range group.Conditions {
		items = append(items, previewLeaf(leaf, snapshot))
	}
	for _, child := range group.Groups {
		items = append(items, previewGroup(child, snapshot))
	}
	return gin.H{"operator": group.Operator, "state": evaluation.State.String(), "reason": evaluation.Reason, "items": items}
}

// previewLeaf 同时返回当前值和目标值；数量为零、开关为关也必须原样返回。
func previewLeaf(condition domain.Condition, snapshot domain.Snapshot) gin.H {
	evaluation := domain.EvaluateCondition(condition, snapshot)
	item := gin.H{"type": condition.Type, "state": evaluation.State.String(), "reason": evaluation.Reason, "actual": domainConditionActualValue(condition, snapshot)}
	switch condition.Type {
	case domain.ConditionInventory:
		item["comparator"], item["expected"] = condition.Comparator, condition.Value
		if condition.Comparator == domain.ComparatorBetween {
			item["maxValue"] = condition.MaxValue
		}
	case domain.ConditionWeekday:
		item["expected"] = condition.Weekdays[0]
	case domain.ConditionOneDragonGroup:
		item["expected"] = condition.Expected
	case domain.ConditionDogFoodBLineToday:
		// 该条件固定要求 B 线，页面只展示实时线路和固定目标。
		item["expected"] = "B"
	}
	return item
}

// domainConditionActualValue 提取 Graph 条件节点的实时值，数据源不可用时明确返回 known=false。
func domainConditionActualValue(condition domain.Condition, snapshot domain.Snapshot) interface{} {
	switch condition.Type {
	case domain.ConditionInventory:
		var inventory domain.InventorySnapshot
		var ok bool
		if strings.TrimSpace(condition.AccountUID) != "" || strings.TrimSpace(condition.AccountRegion) != "" {
			key := automationIdentityKey(condition.Account, condition.AccountUID, condition.AccountRegion)
			inventory, ok = snapshot.InventoryByIdentity[condition.Source][key]
		} else if strings.TrimSpace(condition.Account) != "" {
			inventory, ok = snapshot.InventoryByAccount[condition.Source][condition.Account]
		} else {
			inventory, ok = snapshot.Inventories[condition.Source]
		}
		if !ok || !inventory.Known {
			return gin.H{"known": false, "material": condition.Material}
		}
		// 缺少材料时省略数量；显式记录的零仍带有 count 字段。
		count, exists := inventory.Values[condition.Material]
		if !exists {
			return gin.H{"known": false, "material": condition.Material}
		}
		return gin.H{"known": true, "material": condition.Material, "count": count}
	case domain.ConditionWeekday:
		weekday := int(snapshot.Now.In(time.Local).Weekday())
		if weekday == 0 {
			weekday = 7
		}
		return gin.H{"known": true, "weekday": weekday}
	case domain.ConditionOneDragonGroup:
		groups, ok := snapshot.OneDragonGroups[condition.ConfigName]
		state, exists := groups[condition.GroupName]
		if !ok || !exists || !state.Known {
			return gin.H{"known": false, "config": condition.ConfigName, "group": condition.GroupName}
		}
		return gin.H{"known": true, "config": condition.ConfigName, "group": condition.GroupName, "enabled": state.Enabled}
	case domain.ConditionDogFoodBLineToday:
		return gin.H{"known": snapshot.DogFoodLine.Known, "line": snapshot.DogFoodLine.Line}
	default:
		return gin.H{"known": true}
	}
}

// previewConditionDetails 返回每个页面条件的实际值、三态结果和命中路径，供预览面板展示。
func previewConditionDetails(payload frontendRule, snapshot domain.Snapshot) []gin.H {
	result := make([]gin.H, 0, len(payload.Conditions.Items))
	for index, item := range payload.Conditions.Items {
		converted, err := convertCondition(item)
		if err != nil {
			result = append(result, gin.H{"id": item.ID, "index": index, "state": domain.Unknown.String(), "reason": err.Error(), "path": fmt.Sprintf("conditions[%d]", index)})
			continue
		}
		group := domain.ConditionGroup{Operator: domain.OperatorAnd, Conditions: converted}
		evaluation := domain.EvaluateConditionGroup(group, snapshot)
		result = append(result, gin.H{"id": item.ID, "index": index, "type": item.Type, "state": evaluation.State.String(), "reason": evaluation.Reason, "actual": domainConditionActualValue(converted[0], snapshot), "path": fmt.Sprintf("conditions[%d]", index)})
	}
	return result
}

// ruleRunError 保留拒绝或失败原因，页面和值班表据此返回一致的状态码。
type ruleRunError struct {
	status int
	error
}

// HTTPStatus 供两个启动入口区分无效参数、资源冲突和服务错误。
func (e *ruleRunError) HTTPStatus() int { return e.status }

// preparedRule 表示已取得执行资格的一次启动，流程定义固定为受理时保存的版本。
type preparedRule struct {
	manager  *Manager
	id       uint
	name     string
	workflow domain.Workflow
	started  atomic.Bool
}

// prepareRule 同步校验当前数据库状态并占用规则，从而能在后台动作开始之前拒绝重复请求。
func (manager *Manager) prepareRule(id uint) (*preparedRule, *ruleRunError) {
	if manager == nil || manager.db == nil || manager.service == nil {
		return nil, &ruleRunError{http.StatusServiceUnavailable, errors.New("自动化服务未初始化")}
	}
	if id == 0 {
		return nil, &ruleRunError{http.StatusBadRequest, errors.New("自动化流程 ID 必须是正整数")}
	}
	var row models.AutomationRule
	if err := manager.db.First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, &ruleRunError{http.StatusNotFound, fmt.Errorf("自动化流程 #%d 不存在", id)}
		}
		return nil, &ruleRunError{http.StatusInternalServerError, err}
	}
	if !row.Enabled {
		return nil, &ruleRunError{http.StatusConflict, fmt.Errorf("自动化流程「%s」已停用", row.Name)}
	}
	// 使用与预览、手动启动相同的图转换及 DAG 校验。
	payload, err := decodeStoredRule(row)
	if err != nil {
		return nil, &ruleRunError{http.StatusBadRequest, err}
	}
	workflow, err := manager.workflowFromPayload(payload)
	if err != nil {
		return nil, &ruleRunError{http.StatusBadRequest, err}
	}
	if err := manager.beginRun(row.ID); err != nil {
		return nil, &ruleRunError{http.StatusConflict, err}
	}
	return &preparedRule{manager: manager, id: row.ID, name: row.Name, workflow: workflow}, nil
}

// run 单次消费已受理的启动资格，读取实时快照并持久化这一轮完整的节点结果。
func (run *preparedRule) run(ctx context.Context) (domain.WorkflowResult, *ruleRunError) {
	if !run.started.CompareAndSwap(false, true) {
		return domain.WorkflowResult{}, &ruleRunError{http.StatusConflict, errors.New("本次自动化启动请求已执行")}
	}
	defer run.manager.endRun(run.id)
	// 所有来源复用维护锁；动作退出后释放，写记录完成前继续保留该规则的运行标记。
	result, runErr := func() (domain.WorkflowResult, error) {
		run.manager.executionMu.Lock()
		defer run.manager.executionMu.Unlock()
		return run.manager.service.Run(ctx, run.workflow)
	}()
	if err := run.manager.persistRun(run.id, result, runErr); err != nil {
		return result, &ruleRunError{http.StatusInternalServerError, errors.Join(runErr, err)}
	}
	if runErr != nil {
		return result, &ruleRunError{http.StatusBadRequest, runErr}
	}
	return result, nil
}

// PrepareScheduledRule 为值班表预留一次启动。受理方须调用返回的函数一次，并等待执行结果或交给后台执行。
func (manager *Manager) PrepareScheduledRule(id uint) (func(context.Context) (string, error), error) {
	run, err := manager.prepareRule(id)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context) (string, error) {
		result, runErr := run.run(ctx)
		// 区分真正完成、条件跳过和节点失败，避免将 HTTP 受理当作动作成功。
		status := map[string]string{
			"success": "已完成", "partial": "部分完成", "failed": "执行失败",
			"skipped_false": "条件未满足，本次已跳过", "skipped_unknown": "条件数据未知，本次已跳过",
		}[result.Status]
		if status == "" {
			status = "未能执行"
		}
		message := fmt.Sprintf("自动化流程「%s」(#%d)：%s", run.name, id, status)
		if runErr != nil {
			return message, runErr
		}
		return message, nil
	}, nil
}

// runRule 画布立即运行保留同步结果及错误格式，与值班表使用同一个执行入口。
func (manager *Manager) runRule(context *gin.Context) {
	id, err := parsePathID(context)
	if err != nil {
		writeAutomationError(context, http.StatusBadRequest, err)
		return
	}
	run, rejected := manager.prepareRule(id)
	if rejected != nil {
		writeAutomationError(context, rejected.HTTPStatus(), rejected)
		return
	}
	result, runErr := run.run(context.Request.Context())
	if runErr != nil {
		writeAutomationError(context, runErr.HTTPStatus(), runErr)
		return
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

// listRuns 按规则读取最近十条运行记录，跨规则总览最多返回一百条。
func (manager *Manager) listRuns(context *gin.Context) {
	if manager.db == nil {
		writeAutomationError(context, http.StatusServiceUnavailable, errors.New("数据库未初始化"))
		return
	}
	query := manager.db.Order("id DESC").Limit(100)
	if rawRuleID := strings.TrimSpace(context.Query("ruleId")); rawRuleID != "" {
		id, err := strconv.ParseUint(rawRuleID, 10, 64)
		if err != nil || id == 0 {
			writeAutomationError(context, http.StatusBadRequest, errors.New("ruleId 无效"))
			return
		}
		query = query.Where("rule_id = ?", uint(id)).Limit(models.AutomationRunHistoryLimit)
	}
	var rows []models.AutomationRun
	if err := query.Find(&rows).Error; err != nil {
		writeAutomationError(context, http.StatusInternalServerError, err)
		return
	}
	result := make([]gin.H, 0, len(rows))
	for _, row := range rows {
		item := gin.H{"id": row.ID, "ruleId": row.RuleID, "status": row.Status, "triggerState": row.TriggerState, "message": row.Message, "conditionSnapshot": row.ConditionSnapshot, "result": row.Result, "startedAt": row.StartedAt, "finishedAt": row.FinishedAt, "createdAt": row.CreatedAt}
		var rule models.AutomationRule
		if manager.db.First(&rule, row.RuleID).Error == nil {
			item["ruleName"] = rule.Name
		}
		result = append(result, item)
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

// getRun 返回单条运行记录，便于页面查看条件快照和动作明细。
func (manager *Manager) getRun(context *gin.Context) {
	id, err := parsePathID(context)
	if err != nil {
		writeAutomationError(context, http.StatusBadRequest, err)
		return
	}
	if manager.db == nil {
		writeAutomationError(context, http.StatusServiceUnavailable, errors.New("数据库未初始化"))
		return
	}
	var row models.AutomationRun
	if err := manager.db.First(&row, id).Error; err != nil {
		writeAutomationError(context, http.StatusNotFound, err)
		return
	}
	item := gin.H{"id": row.ID, "ruleId": row.RuleID, "status": row.Status, "triggerState": row.TriggerState, "message": row.Message, "conditionSnapshot": row.ConditionSnapshot, "result": row.Result, "startedAt": row.StartedAt, "finishedAt": row.FinishedAt, "createdAt": row.CreatedAt}
	var rule models.AutomationRule
	if manager.db.First(&rule, row.RuleID).Error == nil {
		item["ruleName"] = rule.Name
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "data": item})
}

// retryRun 只重试上次记录中失败的动作，不重新读取条件，避免条件变化造成动作被静默跳过。
func (manager *Manager) retryRun(context *gin.Context) {
	id, err := parsePathID(context)
	if err != nil {
		writeAutomationError(context, http.StatusBadRequest, err)
		return
	}
	if manager.db == nil {
		writeAutomationError(context, http.StatusServiceUnavailable, errors.New("数据库未初始化"))
		return
	}
	var previous models.AutomationRun
	if err := manager.db.First(&previous, id).Error; err != nil {
		writeAutomationError(context, http.StatusNotFound, err)
		return
	}
	var previousResult domain.WorkflowResult
	if err := json.Unmarshal([]byte(previous.Result), &previousResult); err != nil {
		writeAutomationError(context, http.StatusBadRequest, fmt.Errorf("运行记录结果无效: %w", err))
		return
	}
	var rule models.AutomationRule
	if err := manager.db.First(&rule, previous.RuleID).Error; err != nil {
		writeAutomationError(context, http.StatusNotFound, err)
		return
	}
	if !rule.Enabled {
		writeAutomationError(context, http.StatusConflict, errors.New("禁用规则不能执行真实动作"))
		return
	}
	// 执行前核对全部目标，旧记录中有任一动作无法还原时不执行其中的其他动作。
	failed, err := manager.retryNodes(rule, previous.StartedAt, previousResult.Nodes)
	if err != nil {
		writeAutomationError(context, http.StatusConflict, err)
		return
	}
	if manager.service == nil || manager.service.Runner == nil {
		writeAutomationError(context, http.StatusServiceUnavailable, errors.New("自动化动作执行器不能为空"))
		return
	}
	if err := manager.beginRun(previous.RuleID); err != nil {
		writeAutomationError(context, http.StatusConflict, err)
		return
	}
	defer manager.endRun(previous.RuleID)
	started := time.Now()
	retryResult := domain.WorkflowResult{Status: "success", TriggerState: domain.True, TriggerReason: "重试上次失败动作", Snapshot: previousResult.Snapshot, StartedAt: started}
	failedCount := 0
	successCount := 0
	// 重试动作和首次执行共用维护锁，且通过闭包确保异常退出时不会永久阻塞后续规则。
	manager.executionMu.Lock()
	func() {
		defer manager.executionMu.Unlock()
		for _, node := range failed {
			nodeStarted := time.Now()
			actionResult, actionErr := manager.service.Runner.Execute(context.Request.Context(), *node.Action)
			nodeResult := domain.NodeResult{NodeID: node.ID, Label: node.Label, Status: "success", Message: actionResult.Message, StartedAt: nodeStarted, FinishedAt: time.Now()}
			if actionErr != nil {
				nodeResult.Status = "failed"
				nodeResult.Message = actionErr.Error()
				nodeResult.FailedAction = node.Action
				failedCount++
			} else {
				successCount++
			}
			retryResult.Nodes = append(retryResult.Nodes, nodeResult)
		}
	}()
	if failedCount > 0 {
		if successCount > 0 {
			retryResult.Status = "partial"
		} else {
			retryResult.Status = "failed"
		}
	}
	retryResult.FinishedAt = time.Now()
	// 重试也必须保留真实的运行明细，记录无法落库时把原因返回给发起方。
	if err := manager.persistRun(previous.RuleID, retryResult, nil); err != nil {
		writeAutomationError(context, http.StatusInternalServerError, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "data": retryResult})
}

// retryNodes 按上次实际运行的顺序还原失败动作，优先使用运行记录中固定的原参数。
func (manager *Manager) retryNodes(rule models.AutomationRule, started time.Time, results []domain.NodeResult) ([]domain.Node, error) {
	var failed []domain.Node
	var legacy map[string]domain.Node
	for _, result := range results {
		if result.Status != "failed" {
			continue
		}
		if result.FailedAction != nil {
			failed = append(failed, domain.Node{ID: result.NodeID, Label: result.Label, Action: result.FailedAction})
			continue
		}
		// 历史记录没有动作参数，只在规则仍是执行时的版本时从定义还原。
		if legacy == nil {
			if started.IsZero() || rule.UpdatedAt.After(started) {
				return nil, errors.New("规则已变更，旧记录没有保存原动作参数，请从当前流程重新启动")
			}
			payload, err := decodeStoredRule(rule)
			if err != nil {
				return nil, err
			}
			workflow, err := manager.workflowFromPayload(payload)
			if err != nil {
				return nil, err
			}
			legacy = make(map[string]domain.Node, len(workflow.Nodes))
			for _, node := range workflow.Nodes {
				legacy[node.ID] = node
			}
		}
		node := legacy[result.NodeID]
		if node.Action == nil {
			return nil, fmt.Errorf("旧记录中的失败动作 %s 无法还原，请从当前流程重新启动", result.NodeID)
		}
		failed = append(failed, node)
	}
	if len(failed) == 0 {
		return nil, errors.New("运行记录中没有失败动作")
	}
	return failed, nil
}

// workflowFromPayload 把前端编辑器模型转换成领域包使用的条件树和动作 DAG。
func (manager *Manager) workflowFromPayload(payload frontendRule) (domain.Workflow, error) {
	if payload.Graph != nil && len(payload.Graph.Nodes) > 0 {
		return manager.workflowFromGraph(*payload.Graph)
	}
	if len(payload.Conditions.Items) == 0 {
		return domain.Workflow{}, errors.New("至少需要一个条件")
	}
	if len(payload.Actions.Items) == 0 {
		return domain.Workflow{}, errors.New("至少需要一个动作")
	}
	if payload.Conditions.Logic != "" && payload.Conditions.Logic != "all" && payload.Conditions.Logic != "any" {
		return domain.Workflow{}, fmt.Errorf("不支持的条件组合方式: %s", payload.Conditions.Logic)
	}
	if payload.Actions.Mode != "" && payload.Actions.Mode != "serial" && payload.Actions.Mode != "parallel" {
		return domain.Workflow{}, fmt.Errorf("不支持的动作执行模式: %s", payload.Actions.Mode)
	}
	operator := domain.OperatorAnd
	if payload.Conditions.Logic == "any" {
		operator = domain.OperatorOr
	}
	workflow := domain.Workflow{Entry: "automation-entry", Conditions: domain.ConditionGroup{Operator: operator}}
	for index, item := range payload.Conditions.Items {
		conditions, err := convertCondition(item)
		if err != nil {
			return domain.Workflow{}, fmt.Errorf("第 %d 个条件无效: %w", index+1, err)
		}
		if len(conditions) == 1 {
			workflow.Conditions.Conditions = append(workflow.Conditions.Conditions, conditions[0])
		} else {
			workflow.Conditions.Groups = append(workflow.Conditions.Groups, domain.ConditionGroup{Operator: domain.OperatorAnd, Conditions: conditions})
		}
	}

	entry := domain.Node{ID: workflow.Entry}
	// 旧版动作列表只有 mode 字段，这里仅在迁移阶段把它展开成显式出边。
	// 领域执行器后续只读取这些出边，不再读取节点模式字段。
	legacyParallel := payload.Actions.Mode == "parallel"
	actionNodes := make([]domain.Node, 0, len(payload.Actions.Items))
	explicitConnections := false
	incoming := make(map[string]bool)
	for index, action := range payload.Actions.Items {
		id := strings.TrimSpace(action.ID)
		if id == "" {
			id = fmt.Sprintf("action-%d", index+1)
		}
		data, actionType, err := convertAction(action)
		if err != nil {
			return domain.Workflow{}, fmt.Errorf("第 %d 个动作无效: %w", index+1, err)
		}
		node := domain.Node{ID: id, Action: &domain.Action{Type: actionType, Data: data}, Next: mergeActionTargets(action.Next, action.OnTrue, action.OnFalse)}
		// 行为节点不区分成功或失败路线，旧 payload 中的分支字段保存为普通后继。
		node.OnTrue = nil
		node.OnFalse = nil
		if len(node.Next) > 0 || len(node.OnTrue) > 0 || len(node.OnFalse) > 0 {
			explicitConnections = true
		}
		for _, target := range append(append(append([]string{}, node.Next...), node.OnTrue...), node.OnFalse...) {
			incoming[target] = true
		}
		actionNodes = append(actionNodes, node)
	}
	if explicitConnections {
		// 显式连接模式从没有入边的动作开始，入口后继按规则选择的串并行模式执行。
		for _, node := range actionNodes {
			if !incoming[node.ID] {
				entry.Next = append(entry.Next, node.ID)
			}
		}
		if len(entry.Next) == 0 {
			return domain.Workflow{}, errors.New("显式动作连接没有入口节点")
		}
	} else if legacyParallel {
		for _, node := range actionNodes {
			entry.Next = append(entry.Next, node.ID)
		}
	} else {
		// 未配置显式连接时保持原有的动作列表串行语义。
		for index := range actionNodes {
			if index == 0 {
				entry.Next = append(entry.Next, actionNodes[index].ID)
			} else {
				actionNodes[index-1].Next = append(actionNodes[index-1].Next, actionNodes[index].ID)
			}
		}
	}
	workflow.Nodes = append([]domain.Node{entry}, actionNodes...)
	if err := domain.ValidateWorkflow(workflow); err != nil {
		return domain.Workflow{}, err
	}
	return workflow, nil
}

// workflowFromGraph 将动态画布节点转换成领域 DAG，条件节点保留分支，行为节点统一沿执行后继继续。
func (manager *Manager) workflowFromGraph(graph frontendGraph) (domain.Workflow, error) {
	if len(graph.Nodes) == 0 {
		return domain.Workflow{}, errors.New("流程图至少需要一个节点")
	}
	// 兼容单入口 entry 和 Maa.vue 风格的多入口 entryNodeIds。
	// 多个入口通过内部并行开始节点汇合到同一个 Workflow.Entry，保证所有入口路线都会执行。
	entry := strings.TrimSpace(graph.Entry)
	entryCandidates := make([]string, 0, len(graph.EntryNodeIDs))
	if entry != "" {
		entryCandidates = append(entryCandidates, entry)
	} else {
		for _, candidate := range graph.EntryNodeIDs {
			candidate = strings.TrimSpace(candidate)
			if candidate != "" && !containsString(entryCandidates, candidate) {
				entryCandidates = append(entryCandidates, candidate)
			}
		}
	}
	if len(entryCandidates) == 0 {
		for _, node := range graph.Nodes {
			kind := graphNodeKind(node)
			if strings.EqualFold(kind, string(domain.NodeKindStart)) || strings.EqualFold(kind, "trigger") {
				candidate := strings.TrimSpace(node.ID)
				if candidate != "" && !containsString(entryCandidates, candidate) {
					entryCandidates = append(entryCandidates, candidate)
				}
			}
		}
	}
	if len(entryCandidates) == 0 {
		return domain.Workflow{}, errors.New("流程图入口节点不能为空")
	}
	if len(entryCandidates) == 1 {
		entry = entryCandidates[0]
	} else {
		// 保证合成节点 ID 不会覆盖用户画布上的同名节点。
		entry = "__automation_graph_entry__"
		used := make(map[string]struct{}, len(graph.Nodes))
		for _, node := range graph.Nodes {
			used[strings.TrimSpace(node.ID)] = struct{}{}
		}
		for {
			if _, exists := used[entry]; !exists {
				break
			}
			entry += "_"
		}
	}
	workflow := domain.Workflow{Entry: entry}
	for index, graphNode := range graph.Nodes {
		id := strings.TrimSpace(graphNode.ID)
		if id == "" {
			return domain.Workflow{}, fmt.Errorf("第 %d 个图节点 ID 不能为空", index+1)
		}
		// Vue Flow 默认把业务字段放在 data 中，优先读取显式字段并用 data 补齐旧画布缺失项。
		nodeData := decodeGraphNodeData(graphNode.Data)
		kindValue := strings.TrimSpace(graphNode.Kind)
		if kindValue == "" {
			kindValue = strings.TrimSpace(nodeData.Kind)
		}
		if kindValue == "" && strings.TrimSpace(graphNode.Type) != "" && strings.TrimSpace(graphNode.Type) != "automationGraph" {
			kindValue = strings.TrimSpace(graphNode.Type)
		}
		kind := strings.ToLower(kindValue)
		// 兼容旧画布使用 trigger 和 condition-group 的节点命名。
		if kind == "trigger" {
			kind = string(domain.NodeKindStart)
		} else if kind == "condition-group" {
			kind = string(domain.NodeKindCondition)
		}
		label := strings.TrimSpace(graphNode.Label)
		if label == "" {
			label = strings.TrimSpace(nodeData.Label)
		}
		node := domain.Node{ID: id, Kind: domain.NodeKind(kind), Label: label}
		// 图节点的 mode 仅为旧数据保留。当前串行或并行完全由出边拓扑表达，
		// 因此这里不把 mode 写入领域节点，也不因历史值阻止新图保存。
		actionRaw := graphNode.Action
		if len(actionRaw) == 0 || string(actionRaw) == "null" {
			actionRaw = nodeData.Action
		}
		if len(actionRaw) > 0 && string(actionRaw) != "null" {
			action, err := decodeGraphAction(actionRaw)
			if err != nil {
				return domain.Workflow{}, fmt.Errorf("图节点 %s 动作参数无效: %w", id, err)
			}
			data, actionType, err := convertAction(action)
			if err != nil {
				return domain.Workflow{}, fmt.Errorf("图节点 %s 动作无效: %w", id, err)
			}
			node.Action = &domain.Action{Type: actionType, Data: data}
		}
		conditionRaw := graphNode.Condition
		if len(conditionRaw) == 0 || string(conditionRaw) == "null" {
			conditionRaw = nodeData.Condition
		}
		if len(conditionRaw) > 0 && string(conditionRaw) != "null" {
			var condition frontendCondition
			if err := json.Unmarshal(conditionRaw, &condition); err != nil {
				return domain.Workflow{}, fmt.Errorf("图节点 %s 条件参数无效: %w", id, err)
			}
			converted, err := convertCondition(condition)
			if err != nil {
				return domain.Workflow{}, fmt.Errorf("图节点 %s 条件无效: %w", id, err)
			}
			if len(converted) == 1 {
				node.Condition = &converted[0]
			} else {
				node.ConditionGroup = &domain.ConditionGroup{Operator: domain.OperatorAnd, Conditions: converted}
			}
		}
		conditionGroupRaw := graphNode.ConditionGroup
		if len(conditionGroupRaw) == 0 || string(conditionGroupRaw) == "null" {
			conditionGroupRaw = nodeData.ConditionGroup
		}
		if len(conditionGroupRaw) > 0 && string(conditionGroupRaw) != "null" {
			group, err := decodeGraphConditionGroup(conditionGroupRaw)
			if err != nil {
				return domain.Workflow{}, fmt.Errorf("图节点 %s 条件组无效: %w", id, err)
			}
			node.ConditionGroup = &group
		}
		workflow.Nodes = append(workflow.Nodes, node)
	}
	if len(entryCandidates) > 1 {
		// 多入口使用合成开始节点，并把入口关系也保存为显式边，避免后续边归一化时丢失。
		workflow.Nodes = append([]domain.Node{{ID: entry, Kind: domain.NodeKindStart}}, workflow.Nodes...)
		for _, candidate := range entryCandidates {
			workflow.Edges = append(workflow.Edges, domain.Edge{Source: entry, Target: candidate, Branch: "default"})
		}
	}
	actionNodeIDs := make(map[string]struct{})
	for _, node := range workflow.Nodes {
		if node.Kind == domain.NodeKindAction {
			actionNodeIDs[node.ID] = struct{}{}
		}
	}
	for _, graphEdge := range graph.Edges {
		branch := strings.TrimSpace(graphEdge.Branch)
		if branch == "" {
			branch = strings.TrimSpace(graphEdge.SourceHandle)
		}
		// 兼容历史画布的成功、失败行为边，行为节点统一使用执行后默认出口。
		if _, ok := actionNodeIDs[strings.TrimSpace(graphEdge.Source)]; ok {
			branch = "default"
		}
		// 图边 mode 仅是旧版字段，当前流程拓扑不依赖它，转换时直接丢弃。
		workflow.Edges = append(workflow.Edges, domain.Edge{ID: graphEdge.ID, Source: strings.TrimSpace(graphEdge.Source), Target: strings.TrimSpace(graphEdge.Target), Branch: branch})
	}
	if err := domain.ValidateWorkflow(workflow); err != nil {
		return domain.Workflow{}, err
	}
	return workflow, nil
}

// mergeActionTargets 合并行为节点的新旧后继字段并去重，统一成执行后的单一路线。
func mergeActionTargets(groups ...[]string) []string {
	merged := make([]string, 0)
	for _, group := range groups {
		for _, target := range cleanNames(group) {
			if !containsString(merged, target) {
				merged = append(merged, target)
			}
		}
	}
	return merged
}

// containsString 判断入口列表中是否已经存在相同节点，避免重复执行一条入口路线。
func containsString(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}

// graphNodeData 保存 Vue Flow data 包装中的可执行字段，未知字段继续由前端原样持久化。
type graphNodeData struct {
	Kind           string          `json:"kind"`
	Label          string          `json:"label"`
	Mode           string          `json:"mode"`
	Condition      json.RawMessage `json:"condition"`
	ConditionGroup json.RawMessage `json:"conditionGroup"`
	Action         json.RawMessage `json:"action"`
}

// decodeGraphNodeData 读取 Vue Flow 节点 data，空值或格式异常时返回零值供显式字段继续解析。
func decodeGraphNodeData(raw json.RawMessage) graphNodeData {
	var data graphNodeData
	if len(raw) == 0 || string(raw) == "null" {
		return data
	}
	_ = json.Unmarshal(raw, &data)
	return data
}

// graphNodeKind 提取平铺节点或 Vue Flow 包装节点的类型，供入口发现和节点转换共用。
func graphNodeKind(node frontendGraphNode) string {
	kind := strings.TrimSpace(node.Kind)
	if kind == "" {
		kind = strings.TrimSpace(decodeGraphNodeData(node.Data).Kind)
	}
	if kind == "" && strings.TrimSpace(node.Type) != "" && strings.TrimSpace(node.Type) != "automationGraph" {
		kind = strings.TrimSpace(node.Type)
	}
	return strings.ToLower(kind)
}

// decodeGraphAction 兼容节点直接携带动作字段和使用 config/data 包裹参数的两种画布格式。
func decodeGraphAction(raw json.RawMessage) (frontendAction, error) {
	var action frontendAction
	if err := json.Unmarshal(raw, &action); err == nil && strings.TrimSpace(action.Type) != "" {
		var envelope map[string]json.RawMessage
		if json.Unmarshal(raw, &envelope) == nil {
			for _, key := range []string{"config", "data", "params"} {
				if candidate, ok := envelope[key]; ok && len(candidate) > 0 && string(candidate) != "null" {
					var nested map[string]json.RawMessage
					if json.Unmarshal(candidate, &nested) == nil {
						nested["type"], _ = json.Marshal(action.Type)
						encoded, _ := json.Marshal(nested)
						if json.Unmarshal(encoded, &action) == nil {
							return action, nil
						}
					}
				}
			}
		}
		return action, nil
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return frontendAction{}, err
	}
	var actionType string
	if err := json.Unmarshal(envelope["type"], &actionType); err != nil || strings.TrimSpace(actionType) == "" {
		return frontendAction{}, errors.New("动作类型不能为空")
	}
	params := envelope
	for _, key := range []string{"config", "data", "params"} {
		if candidate, ok := envelope[key]; ok && len(candidate) > 0 && string(candidate) != "null" {
			var nested map[string]json.RawMessage
			if json.Unmarshal(candidate, &nested) == nil {
				params = nested
				break
			}
		}
	}
	params["type"], _ = json.Marshal(actionType)
	encoded, err := json.Marshal(params)
	if err != nil {
		return frontendAction{}, err
	}
	if err := json.Unmarshal(encoded, &action); err != nil {
		return frontendAction{}, err
	}
	return action, nil
}

// decodeGraphConditionGroup 兼容前端条件组使用 logic/items 和领域 operator/conditions 两种格式。
func decodeGraphConditionGroup(raw json.RawMessage) (domain.ConditionGroup, error) {
	var page frontendConditions
	if err := json.Unmarshal(raw, &page); err == nil && len(page.Items) > 0 {
		if page.Logic != "" && page.Logic != "all" && page.Logic != "any" {
			return domain.ConditionGroup{}, fmt.Errorf("不支持的条件组合方式: %s", page.Logic)
		}
		operator := domain.OperatorAnd
		if page.Logic == "any" {
			operator = domain.OperatorOr
		}
		group := domain.ConditionGroup{Operator: operator}
		for _, item := range page.Items {
			converted, err := convertCondition(item)
			if err != nil {
				return domain.ConditionGroup{}, err
			}
			if len(converted) == 1 {
				group.Conditions = append(group.Conditions, converted[0])
			} else {
				group.Groups = append(group.Groups, domain.ConditionGroup{Operator: domain.OperatorAnd, Conditions: converted})
			}
		}
		return group, nil
	}
	// 兼容使用 operator + conditions 但条件叶子仍是页面类型名称的图节点格式。
	var pageGroup struct {
		Operator   string              `json:"operator"`
		Conditions []frontendCondition `json:"conditions"`
	}
	if err := json.Unmarshal(raw, &pageGroup); err == nil && len(pageGroup.Conditions) > 0 {
		operator := domain.OperatorAnd
		if strings.EqualFold(strings.TrimSpace(pageGroup.Operator), string(domain.OperatorOr)) || strings.EqualFold(strings.TrimSpace(pageGroup.Operator), "any") {
			operator = domain.OperatorOr
		}
		group := domain.ConditionGroup{Operator: operator}
		for _, item := range pageGroup.Conditions {
			converted, convertErr := convertCondition(item)
			if convertErr != nil {
				return domain.ConditionGroup{}, convertErr
			}
			if len(converted) == 1 {
				group.Conditions = append(group.Conditions, converted[0])
			} else {
				group.Groups = append(group.Groups, domain.ConditionGroup{Operator: domain.OperatorAnd, Conditions: converted})
			}
		}
		return group, nil
	}
	var group domain.ConditionGroup
	if err := json.Unmarshal(raw, &group); err != nil {
		return domain.ConditionGroup{}, err
	}
	return group, nil
}

// convertCondition 把一个页面条件转换成一个或多个领域条件。
func convertCondition(item frontendCondition) ([]domain.Condition, error) {
	// GraphDefinition 也允许直接使用领域条件类型，先转换为页面字段再复用统一校验逻辑。
	switch item.Type {
	case string(domain.ConditionAlways):
		return []domain.Condition{{Type: domain.ConditionAlways}}, nil
	case string(domain.ConditionWeekday):
		if len(item.Weekdays) == 0 {
			return nil, errors.New("星期条件必须选择一个星期")
		}
		// 页面和领域旧格式都统一成单一目标星期，运行时只做等值判断。
		return []domain.Condition{{Type: domain.ConditionWeekday, Weekdays: normalizeWeekdays(item.Weekdays[:1])}}, nil
	case string(domain.ConditionInventory):
		if strings.TrimSpace(item.Source) == "" {
			return nil, errors.New("库存条件必须填写数据来源")
		}
		comparator := item.Comparator
		if comparator == "" {
			comparator = item.Operator
		}
		return []domain.Condition{{Type: domain.ConditionInventory, Source: domain.InventorySource(item.Source), Account: item.Account, AccountUID: item.UID, AccountRegion: item.Region, Material: item.Material, Comparator: normalizeComparator(comparator), Value: item.Value, MaxValue: item.MaxValue}}, nil
	case string(domain.ConditionOneDragonGroup):
		item.Type = "group_enabled"
	}
	switch item.Type {
	case "weekday":
		if len(item.Weekdays) == 0 {
			return nil, errors.New("星期条件必须选择一个星期")
		}
		// 新版页面只产生一个星期值，旧规则的多值数组取首个值完成迁移。
		weekdays := normalizeWeekdays(item.Weekdays[:1])
		return []domain.Condition{{Type: domain.ConditionWeekday, Weekdays: weekdays}}, nil
	case "bag_scan_quantity":
		if strings.TrimSpace(item.Account) == "" {
			return nil, errors.New("背包扫描条件必须选择账号")
		}
		return []domain.Condition{{Type: domain.ConditionInventory, Source: domain.InventoryBagScan, Account: item.Account, Material: item.Material, Comparator: normalizeComparator(item.Operator), Value: item.Value, MaxValue: item.MaxValue}}, nil
	case "teyvat_notebook_quantity":
		sourceID := strings.TrimSpace(item.RecordID)
		if sourceID == "" {
			sourceID = strings.TrimSpace(item.Account)
		}
		if sourceID == "" {
			return nil, errors.New("提瓦特记事本条件必须选择记录来源")
		}
		return []domain.Condition{{Type: domain.ConditionInventory, Source: domain.InventoryTeyvatNotebook, Account: sourceID, Material: item.Material, Comparator: normalizeComparator(item.Operator), Value: item.Value, MaxValue: item.MaxValue}}, nil
	case "genshin_bag_quantity":
		if strings.TrimSpace(item.Account) == "" {
			return nil, errors.New("原神背包条件必须选择账号")
		}
		if strings.TrimSpace(item.UID) == "" || strings.TrimSpace(item.Region) == "" {
			return nil, errors.New("原神背包条件必须选择 UID 和区服")
		}
		return []domain.Condition{{Type: domain.ConditionInventory, Source: domain.InventoryGameBag, Account: item.Account, AccountUID: item.UID, AccountRegion: item.Region, Material: item.Material, Comparator: normalizeComparator(item.Operator), Value: item.Value, MaxValue: item.MaxValue}}, nil
	case "group_enabled":
		configName := strings.TrimSpace(item.ConfigName)
		if configName == "" {
			configName = item.Config
		}
		configName, groupName := splitGroupTarget(configName, item.Group)
		// 新字段允许明确选择“关闭”，不能用旧字段的 true 值覆盖该选择。
		expected := item.ExpectedEnabled
		if !expected && item.Expected {
			// 兼容只保存 expected 的历史规则。
			expected = true
		}
		return []domain.Condition{{Type: domain.ConditionOneDragonGroup, ConfigName: configName, GroupName: groupName, Expected: expected}}, nil
	case "dog_food_b_line_today":
		// 狗粮批发条件不需要额外参数，实际线路由运行快照提供。
		return []domain.Condition{{Type: domain.ConditionDogFoodBLineToday}}, nil
	default:
		return nil, fmt.Errorf("不支持的条件类型: %s", item.Type)
	}
}

// normalizeWeekdays 统一前端星期日 0 和领域星期日 7 的表示。
func normalizeWeekdays(values []int) []int {
	result := make([]int, 0, len(values))
	for _, value := range values {
		if value == 0 {
			value = 7
		}
		result = append(result, value)
	}
	return result
}

// convertAction 将页面动作转换成宿主动作执行器能识别的 JSON 参数。
func convertAction(item frontendAction) (string, string, error) {
	switch item.Type {
	case "start_one_long":
		if strings.TrimSpace(item.Target) == "" {
			return "", "", errors.New("一条龙名称不能为空")
		}
		data, _ := json.Marshal(map[string]string{"target": strings.TrimSpace(item.Target)})
		return string(data), "start_one_long", nil
	case "start_groups":
		groups := cleanNames(append(item.Groups, item.Group))
		if len(groups) == 0 {
			return "", "", errors.New("配置组不能为空")
		}
		data, _ := json.Marshal(map[string][]string{"groups": groups})
		return string(data), "start_groups", nil
	case "set_group_enabled":
		configName, groupName := splitGroupTarget(item.Config, item.Group)
		if configName == "" || groupName == "" {
			return "", "", errors.New("配置组动作需要填写一条龙名称和配置组名称")
		}
		data, _ := json.Marshal(map[string]interface{}{"config": configName, "groups": []string{groupName}, "enabled": item.Enabled})
		return string(data), "set_one_dragon_group_status", nil
	case "set_all_groups_enabled":
		configName := strings.TrimSpace(item.Config)
		if configName == "" {
			return "", "", errors.New("全部配置组动作需要填写一条龙名称")
		}
		data, _ := json.Marshal(map[string]interface{}{"config": configName, "groups": []string{}, "enabled": item.Enabled})
		return string(data), "set_one_dragon_group_status", nil
	case "set_collection_folder_enabled":
		if strings.TrimSpace(item.Folder) == "" {
			return "", "", errors.New("采集文件夹不能为空")
		}
		data, _ := json.Marshal(map[string]interface{}{"folderId": strings.TrimSpace(item.Folder), "disabled": !item.Enabled})
		return string(data), "toggle_route_folder", nil
	case updateScriptsAction:
		// 固定此次选择的目录名到动作快照，失败重试时也按同一范围执行。
		names, err := item.selectedScriptNames()
		if err != nil {
			return "", "", err
		}
		data, _ := json.Marshal(map[string][]string{"scriptNames": names})
		return string(data), updateScriptsAction, nil
	case "run_workshop":
		// 工坊目标只允许使用服务端目录中的脚本或队列编号，拒绝路径和自由文本。
		targetType := strings.ToLower(strings.TrimSpace(item.WorkshopTargetType))
		if targetType != "script" && targetType != "queue" {
			return "", "", errors.New("凯瑟琳工坊动作必须选择脚本或队列")
		}
		targetID, err := strconv.ParseUint(strings.TrimSpace(item.WorkshopTargetID), 10, 64)
		if err != nil || targetID == 0 || uint64(uint(targetID)) != targetID {
			return "", "", errors.New("凯瑟琳工坊动作必须选择有效目标")
		}
		data, _ := json.Marshal(map[string]interface{}{"targetType": targetType, "targetId": targetID})
		return string(data), "run_workshop", nil
	case "send_notice":
		data, _ := json.Marshal(map[string]string{"message": item.Message, "channel": item.Channel})
		return string(data), "send_notice", nil
	default:
		return "", "", fmt.Errorf("不支持的动作类型: %s", item.Type)
	}
}

// selectedScriptNames 仅接受单层目录名；缺省和空数组表示全部，错误选择不能退化为全量更新。
func (params scriptUpdateParams) selectedScriptNames() ([]string, error) {
	if len(params.ScriptNames) == 0 {
		return []string{}, nil
	}
	var names []string
	if err := json.Unmarshal(params.ScriptNames, &names); err != nil || names == nil {
		return nil, errors.New("更新脚本的 scriptNames 必须是脚本目录名数组")
	}
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\:`) {
			return nil, fmt.Errorf("无效的脚本目录名 %q，请从本地脚本列表选择", name)
		}
	}
	return cleanNames(names), nil
}

// splitGroupTarget 兼容页面把一条龙和配置组写在同一字段的历史草稿格式。
func splitGroupTarget(configName, groupName string) (string, string) {
	configName = strings.TrimSpace(configName)
	groupName = strings.TrimSpace(groupName)
	if groupName == "" {
		return configName, groupName
	}
	for _, separator := range []string{"/", "|", "\\"} {
		if parts := strings.SplitN(groupName, separator, 2); len(parts) == 2 && configName == "" {
			return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
		}
	}
	return configName, groupName
}

// normalizeComparator 兼容页面保存的英文比较符和用户直接提交的数学比较符。
func normalizeComparator(value string) domain.Comparator {
	switch strings.TrimSpace(strings.ToLower(value)) {
	case ">":
		return domain.ComparatorGreater
	case ">=":
		return domain.ComparatorGreaterOrEqual
	case "<":
		return domain.ComparatorLess
	case "<=":
		return domain.ComparatorLessOrEqual
	case "=", "==":
		return domain.ComparatorEqual
	case "!=", "<>":
		return domain.ComparatorNotEqual
	default:
		return domain.Comparator(value)
	}
}

// liveSnapshotProvider 读取当前本机数据源，单个来源失败时保留 Unknown 快照。
type liveSnapshotProvider struct{}

func (liveSnapshotProvider) ReadSnapshot(ctx context.Context) (domain.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return domain.Snapshot{}, err
	}
	now := time.Now()
	snapshot := domain.Snapshot{Now: now, Inventories: map[domain.InventorySource]domain.InventorySnapshot{}, InventoryByAccount: map[domain.InventorySource]map[string]domain.InventorySnapshot{}, InventoryByIdentity: map[domain.InventorySource]map[string]domain.InventorySnapshot{}, OneDragonGroups: map[string]map[string]domain.GroupState{}}
	readBagScanSnapshots(&snapshot)
	readNotebookSnapshot(&snapshot)
	readGameBagSnapshot(&snapshot)
	readOneDragonSnapshots(&snapshot)
	readDogFoodSnapshot(&snapshot, now)
	return snapshot, nil
}

// readDogFoodSnapshot 读取当前账户当天狗粮批发线路，读取失败时保留未知状态。
func readDogFoodSnapshot(snapshot *domain.Snapshot, now time.Time) {
	line, err := (&ArtifactsBulkSupply.DogFood{}).ReadTodayLine(now)
	if err != nil || (line != "A" && line != "B") {
		snapshot.DogFoodLine = domain.DogFoodLineSnapshot{}
		return
	}
	snapshot.DogFoodLine = domain.DogFoodLineSnapshot{Known: true, Line: line}
}

// readBagScanSnapshots 读取所有已登记扫描账户，规则指定账号时不会回退到其他账户。
func readBagScanSnapshots(snapshot *domain.Snapshot) {
	accounts, err := BagScan.Accounts(config.Cfg.BetterGIAddress)
	if err != nil {
		return
	}
	byAccount := make(map[string]domain.InventorySnapshot)
	for _, account := range accounts {
		// 与材料选择器共用同一次扫描的统计口径，并为历史根目录保留显式账号键。
		values, _, err := bagScanCounts(config.Cfg.BetterGIAddress, account.Account)
		byAccount[bagScanAccountID(account.Account)] = domain.InventorySnapshot{Known: err == nil, Values: values}
	}
	snapshot.InventoryByAccount[domain.InventoryBagScan] = byAccount
	if defaultAccount := BagScan.DefaultAccount(accounts); defaultAccount != nil {
		snapshot.Inventories[domain.InventoryBagScan] = byAccount[bagScanAccountID(*defaultAccount)]
	}
}

// readNotebookSnapshot 选择每种材料最新的一条记事本记录。
func readNotebookSnapshot(snapshot *domain.Snapshot) {
	if !TeyvatNotebook.IsInstalled(config.Cfg.BetterGIAddress) {
		return
	}
	sources, err := TeyvatNotebook.Sources(config.Cfg.BetterGIAddress)
	if err != nil {
		return
	}
	values := make(map[string]int64)
	latestTimes := make(map[string]time.Time)
	bySource := make(map[string]domain.InventorySnapshot, len(sources))
	allKnown := true
	for _, source := range sources {
		// 每个文件独立读取；一个来源损坏时，其他显式来源仍可正常判断。
		counts, times, err := notebookCounts(config.Cfg.BetterGIAddress, source)
		bySource[source] = domain.InventorySnapshot{Known: err == nil && len(counts) > 0, Values: counts}
		if err != nil {
			allKnown = false
			continue
		}
		// 历史未指定文件的条件沿用跨文件最新值。
		for name, observed := range times {
			if observed.Before(latestTimes[name]) {
				continue
			}
			latestTimes[name] = observed
			if count, ok := counts[name]; ok {
				values[name] = count
			} else {
				delete(values, name)
			}
		}
	}
	snapshot.Inventories[domain.InventoryTeyvatNotebook] = domain.InventorySnapshot{Known: allKnown && len(values) > 0, Values: values}
	snapshot.InventoryByAccount[domain.InventoryTeyvatNotebook] = bySource
}

// readGameBagSnapshot 读取默认角色和账户中心的背包缓存，查询失败统一保留未知状态。
func readGameBagSnapshot(snapshot *domain.Snapshot) {
	byAccount := make(map[string]domain.InventorySnapshot)
	// 初始化按 UID 和区服索引的内层 map，避免账户中心存在角色时写入 nil map 导致流程启动崩溃。
	if snapshot.InventoryByIdentity == nil {
		snapshot.InventoryByIdentity = make(map[domain.InventorySource]map[string]domain.InventorySnapshot)
	}
	snapshot.InventoryByIdentity[domain.InventoryGameBag] = make(map[string]domain.InventorySnapshot)
	// 默认角色与旧 UID 规则共用接口明确报告的数量，避免将仅有图鉴名称的材料当成零库存。
	if identity, err := mysaccount.DefaultIdentity(true); err == nil {
		if _, values, err := config.GetReportedBagInfoForIdentity(identity, false); err == nil {
			current := domain.InventorySnapshot{Known: true, Values: values}
			snapshot.Inventories[domain.InventoryGameBag] = current
			byAccount[identity.UID] = current
		}
	}
	// 规则固定账号时，优先读取账户中心对应角色，避免默认账号切换改变规则结果。
	if manager, managerErr := MysSignIn.DefaultManager(); managerErr == nil {
		if accounts, accountErr := manager.ListAccounts(); accountErr == nil {
			for _, account := range accounts {
				identity, identityErr := manager.ResolveAccountIdentityByID(account.ID, true)
				// 单独处理旧规则的账号默认角色，读取失败时仍尝试用户明确绑定的其他角色。
				if identityErr == nil {
					_, accountValues, fetchErr := config.GetReportedBagInfoForIdentity(identity, false)
					byAccount[account.ID] = domain.InventorySnapshot{Known: fetchErr == nil && accountValues != nil, Values: accountValues}
				}
				for _, role := range account.Roles {
					_, roleValues, roleErr := roleBagCounts(account.ID, role.UID, role.Region, false)
					identityKey := automationIdentityKey(account.ID, role.UID, role.Region)
					snapshot.InventoryByIdentity[domain.InventoryGameBag][identityKey] = domain.InventorySnapshot{Known: roleErr == nil, Values: roleValues}
				}
			}
		}
	}
	snapshot.InventoryByAccount[domain.InventoryGameBag] = byAccount
}

// automationIdentityKey 生成规则固定 UID 和区服使用的稳定快照键。
func automationIdentityKey(accountID, uid, region string) string {
	return strings.TrimSpace(accountID) + "|" + strings.TrimSpace(uid) + "|" + strings.TrimSpace(region)
}

// readOneDragonSnapshots 读取配置文件中的任务启用状态供条件节点使用。
func readOneDragonSnapshots(snapshot *domain.Snapshot) {
	configs, err := bgiStatus.ListOneDragonConfigCatalog()
	if err != nil {
		return
	}
	for _, configItem := range configs {
		groups, groupErr := bgiStatus.ListOneDragonGroupCatalog(configItem.Name)
		if groupErr != nil {
			continue
		}
		states := make(map[string]domain.GroupState)
		for _, group := range groups {
			states[group.Name] = domain.GroupState{Known: true, Enabled: group.Enabled}
		}
		snapshot.OneDragonGroups[configItem.Name] = states
	}
}

// liveActionRunner 将领域动作映射到根项目现有动作适配器。
type liveActionRunner struct{}

// AutomationActionRunner 是自动化流程统一动作执行器的公开宿主适配类型。
// 通过别名保留内部实现名称，便于其他模块注入相同的动作目录。
type AutomationActionRunner = liveActionRunner

func (liveActionRunner) Execute(ctx context.Context, action domain.Action) (domain.ActionResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ActionResult{}, err
	}
	// 重试可能直接读取已存储的动作快照，执行前仍须校验，避免错误参数触发全量更新。
	if action.Type == updateScriptsAction {
		var params *scriptUpdateParams
		if err := json.Unmarshal([]byte(action.Data), &params); err != nil || params == nil {
			return domain.ActionResult{}, errors.New("更新脚本动作参数必须是 JSON 对象")
		}
		names, err := params.selectedScriptNames()
		if err != nil {
			return domain.ActionResult{}, err
		}
		message, err := updateScripts(names)
		return domain.ActionResult{Message: message}, err
	}
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(action.Data), &payload); err != nil {
		return domain.ActionResult{}, fmt.Errorf("动作参数不是有效 JSON: %w", err)
	}
	switch action.Type {
	case "start_one_long":
		return domain.ActionResult{Message: "已提交一条龙启动"}, StartOneDragon(asString(payload["target"]))
	case "start_groups":
		return domain.ActionResult{Message: "已提交配置组启动"}, StartGroups(asStringSlice(payload["groups"]))
	case "set_one_dragon_group_status":
		return domain.ActionResult{Message: "已更新一条龙配置组状态"}, SetOneDragonGroupStatus(asString(payload["config"]), asStringSlice(payload["groups"]), asBool(payload["enabled"]))
	case "toggle_route_folder":
		result, err := ToggleRouteFolder(asString(payload["folderId"]), asBool(payload["disabled"]))
		if err != nil {
			return domain.ActionResult{}, err
		}
		if result.FailedCount > 0 {
			// 批量路线允许部分完成，但必须把逐项失败原因带入运行记录，便于用户定位具体文件。
			failureDetails := make([]string, 0, len(result.Failures))
			for index, failure := range result.Failures {
				if index >= 20 {
					break
				}
				failureDetails = append(failureDetails, fmt.Sprintf("%s: %s", failure.Path, failure.Message))
			}
			message := fmt.Sprintf("采集路线批量操作部分失败: %d 条", result.FailedCount)
			if len(failureDetails) > 0 {
				message += "；" + strings.Join(failureDetails, "；")
				if len(result.Failures) > len(failureDetails) {
					message += fmt.Sprintf("；其余 %d 条失败详情请查看采集管理日志", len(result.Failures)-len(failureDetails))
				}
			}
			return domain.ActionResult{Message: message}, errors.New(message)
		}
		return domain.ActionResult{Message: result.Message}, nil
	case "send_notice":
		SendNotice(asString(payload["message"]), asString(payload["channel"]))
		return domain.ActionResult{Message: "通知已发送"}, nil
	case "run_workshop":
		// 工坊服务本身负责校验脚本路径、进程锁和队列状态，自动化只传递稳定编号。
		targetType := strings.ToLower(strings.TrimSpace(asString(payload["targetType"])))
		targetID := asUint(payload["targetId"])
		if targetID == 0 {
			return domain.ActionResult{}, errors.New("凯瑟琳工坊动作目标编号无效")
		}
		switch targetType {
		case "script":
			script, err := ScriptManagement.StartByID(targetID)
			if err != nil {
				return domain.ActionResult{}, err
			}
			return domain.ActionResult{Message: fmt.Sprintf("已提交凯瑟琳工坊脚本：%s", script.Nickname)}, nil
		case "queue":
			status, err := ScriptManagement.StartQueueByID(targetID)
			if err != nil {
				return domain.ActionResult{}, err
			}
			return domain.ActionResult{Message: fmt.Sprintf("已提交凯瑟琳工坊队列：%s", status.Name)}, nil
		default:
			return domain.ActionResult{}, errors.New("凯瑟琳工坊动作目标类型无效")
		}
	default:
		return domain.ActionResult{}, fmt.Errorf("未知自动化动作: %s", action.Type)
	}
}

// persistRun 将执行摘要和错误写入数据库，便于页面查看部分成功结果。
func (manager *Manager) persistRun(ruleID uint, result domain.WorkflowResult, runErr error) error {
	// 完整动作结果和条件快照共同组成这条运行记录。
	encoded, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("序列化自动化运行记录失败: %w", err)
	}
	snapshotEncoded, err := json.Marshal(result.Snapshot)
	if err != nil {
		return fmt.Errorf("序列化自动化条件快照失败: %w", err)
	}
	message := result.TriggerReason
	if runErr != nil {
		message = runErr.Error()
	}
	run := models.AutomationRun{RuleID: ruleID, Status: result.Status, TriggerState: result.TriggerState.String(), Message: message, ConditionSnapshot: string(snapshotEncoded), Result: string(encoded), StartedAt: result.StartedAt}
	if !result.FinishedAt.IsZero() {
		finished := result.FinishedAt
		run.FinishedAt = &finished
	}
	// 手动、定时和重试均通过此处写入，共用每条流程的保留上限。
	if err := models.CreateAutomationRun(manager.db, &run); err != nil {
		return fmt.Errorf("保存自动化运行记录失败: %w", err)
	}
	return nil
}

// readRulePayload 从请求体读取规则，空请求体时回退数据库中的规则。
func (manager *Manager) readRulePayload(context *gin.Context) (frontendRule, []byte, error) {
	if context.Request.ContentLength != 0 {
		payload, raw, err := decodeFrontendRule(context)
		return payload, raw, err
	}
	id, err := parsePathID(context)
	if err != nil {
		return frontendRule{}, nil, err
	}
	var row models.AutomationRule
	if err := manager.db.First(&row, id).Error; err != nil {
		return frontendRule{}, nil, err
	}
	payload, err := decodeStoredRule(row)
	if err != nil {
		return frontendRule{}, nil, err
	}
	raw, _ := json.Marshal(payload)
	return payload, raw, nil
}

// decodeFrontendRule 读取并校验前端规则 JSON。
func decodeFrontendRule(context *gin.Context) (frontendRule, []byte, error) {
	var payload frontendRule
	if err := context.ShouldBindJSON(&payload); err != nil {
		return frontendRule{}, nil, err
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return frontendRule{}, nil, err
	}
	return payload, raw, nil
}

// decodeStoredRule 解析数据库中保存的前端规则定义。
func decodeStoredRule(row models.AutomationRule) (frontendRule, error) {
	var payload frontendRule
	if err := json.Unmarshal([]byte(row.Definition), &payload); err != nil {
		return frontendRule{}, err
	}
	payload.ID, payload.Name, payload.Enabled = row.ID, row.Name, row.Enabled
	return payload, nil
}

// ruleResponse 合并数据库元数据和原始编辑器定义。
func (manager *Manager) ruleResponse(row models.AutomationRule) gin.H {
	payload, err := decodeStoredRule(row)
	if err != nil {
		return gin.H{"id": row.ID, "name": row.Name, "enabled": row.Enabled, "definition": row.Definition}
	}
	return gin.H{"id": row.ID, "name": row.Name, "enabled": row.Enabled, "triggerMode": "manual", "trigger": payload.Trigger, "conditions": payload.Conditions, "actions": payload.Actions, "graph": payload.Graph, "createdAt": row.CreatedAt, "updatedAt": row.UpdatedAt}
}

// parsePathID 解析规则或运行记录接口中的正整数 ID。
func parsePathID(context *gin.Context) (uint, error) {
	id, err := strconv.ParseUint(strings.TrimSpace(context.Param("id")), 10, 64)
	if err != nil || id == 0 {
		return 0, errors.New("ID 必须是正整数")
	}
	return uint(id), nil
}

// writeAutomationError 统一输出前端可读取的错误字段。
func writeAutomationError(context *gin.Context, status int, err error) {
	context.JSON(status, gin.H{"success": false, "message": err.Error(), "error": err.Error()})
}

// asString 将 JSON 参数稳定转换为字符串。
func asString(value interface{}) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

// asStringSlice 将 JSON 数组转换成去重后的名称列表。
func asStringSlice(value interface{}) []string {
	values, ok := value.([]interface{})
	if !ok {
		if strings.TrimSpace(asString(value)) == "" {
			return nil
		}
		return []string{asString(value)}
	}
	result := make([]string, 0, len(values))
	for _, item := range values {
		if name := asString(item); name != "" {
			result = append(result, name)
		}
	}
	return cleanNames(result)
}

// asBool 兼容 JSON 布尔值和历史字符串参数。
func asBool(value interface{}) bool {
	if value, ok := value.(bool); ok {
		return value
	}
	return strings.EqualFold(asString(value), "true") || asString(value) == "1"
}

// asUint 将动作参数中的 JSON 数值安全转换成正整数编号。
func asUint(value interface{}) uint {
	switch typed := value.(type) {
	case uint:
		return typed
	case uint64:
		if typed > 0 && uint64(uint(typed)) == typed {
			return uint(typed)
		}
	case int:
		if typed > 0 {
			return uint(typed)
		}
	case int64:
		if typed > 0 {
			return uint(typed)
		}
	case float64:
		if typed > 0 && typed == float64(uint64(typed)) && uint64(uint(typed)) == uint64(typed) {
			return uint(typed)
		}
	case json.Number:
		if parsed, err := strconv.ParseUint(string(typed), 10, 64); err == nil {
			if parsed > 0 && uint64(uint(parsed)) == parsed {
				return uint(parsed)
			}
		}
	case string:
		if parsed, err := strconv.ParseUint(strings.TrimSpace(typed), 10, 64); err == nil {
			if parsed > 0 && uint64(uint(parsed)) == parsed {
				return uint(parsed)
			}
		}
	}
	return 0
}

// sortRunsStable 为后续分页保留稳定顺序，避免 SQLite 返回顺序变化造成页面跳动。
func sortRunsStable(rows []models.AutomationRun) {
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].ID > rows[j].ID })
}
