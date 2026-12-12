package LogKeyword

import (
	"context"
	"sync"
	"time"

	"auto-bgi/autoLog"
)

// aiMonitorBehavior 是日志编排中使用独立视觉配置的监控节点。
const aiMonitorBehavior = "run_ai_monitor"

// monitorRuleState 属于某一版规则。取消后，即使日志线程已取得旧快照也不能再运行。
type monitorRuleState struct {
	ctx       context.Context
	cancel    context.CancelFunc
	lastStart time.Time
}

var (
	// 重载串行发布，不同规则继续使用各自的上下文。
	ruleReloadMu                         sync.Mutex
	monitorRules                         = make(map[uint]*monitorRuleState)
	monitorRulesContext, stopMonitorRuns = context.WithCancel(context.Background())
	// 运行资格按规则 ID 互斥，编辑后仍须等旧任务退出再接受下一次命中。
	monitorWorkerMu sync.Mutex
	activeRules     = make(map[uint]bool)
)

// StopMonitorRules 随应用退出取消所有日志巡检，也阻止日志扫描再启动监控规则。
func StopMonitorRules() {
	stopMonitorRuns()
}

// DispatchRule 在日志线程同步执行普通规则，将包含 AI 监控的整条规则交给后台顺序执行。
func DispatchRule(rule TriggerRule, ctx ActionContext) {
	state := rule.monitor
	if state == nil {
		executeRuleActions(rule, ctx)
		return
	}

	// 同一规则的多个关键词也共享二十秒去重窗口。重复命中不入队。
	monitorWorkerMu.Lock()
	var skipReason string
	switch {
	case state.ctx.Err() != nil:
		skipReason = "规则已取消"
	case activeRules[rule.RuleID]:
		skipReason = "规则正在执行"
	case time.Since(state.lastStart) <= triggerTTL:
		skipReason = "规则近期已触发"
	default:
		activeRules[rule.RuleID] = true
		state.lastStart = time.Now()
	}
	monitorWorkerMu.Unlock()
	if skipReason != "" {
		autoLog.Sugar.Infof("日志自动化跳过 AI 监控规则：%s，rule=%d keyword=%s", skipReason, rule.RuleID, rule.Keyword)
		return
	}

	// 上下文由当前规则版本持有，日志文件轮换不影响已受理的任务。
	ctx.Context = state.ctx
	go func() {
		defer func() {
			monitorWorkerMu.Lock()
			delete(activeRules, rule.RuleID)
			monitorWorkerMu.Unlock()
		}()
		executeRuleActions(rule, ctx)
	}()
}

// executeRuleActions 保留节点顺序和普通行为的错误处理，监控未确认正常时中止本次规则。
func executeRuleActions(rule TriggerRule, ctx ActionContext) {
	for _, action := range rule.Actions {
		if ctx.Context != nil && ctx.Context.Err() != nil {
			return
		}
		result, err := ExecuteAction(action, ctx)
		if err != nil {
			if action.Behavior == aiMonitorBehavior {
				autoLog.Sugar.Warnf("日志自动化 AI 监控结束，停止后续节点：rule=%d keyword=%s err=%v", rule.RuleID, rule.Keyword, err)
				return
			}
			autoLog.Sugar.Errorf("日志自动化执行失败: keyword=%s behavior=%s err=%v", rule.Keyword, action.Behavior, err)
			continue
		}
		autoLog.Sugar.Infof("日志自动化执行成功: keyword=%s behavior=%s result=%s", rule.Keyword, action.Behavior, result)
	}
}
