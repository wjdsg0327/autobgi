package automation

import (
	"context"
	"fmt"
	"time"
)

// SnapshotProvider 由宿主读取背包、记事本和一条龙配置组状态。
type SnapshotProvider interface {
	ReadSnapshot(context.Context) (Snapshot, error)
}

// SnapshotProviderFunc 让宿主可以用闭包快速适配已有数据读取函数。
type SnapshotProviderFunc func(context.Context) (Snapshot, error)

// ReadSnapshot 实现 SnapshotProvider 接口。
func (provider SnapshotProviderFunc) ReadSnapshot(ctx context.Context) (Snapshot, error) {
	return provider(ctx)
}

// ActionExecutorFunc 让宿主可以用闭包快速适配现有任务注册表。
type ActionExecutorFunc func(context.Context, Action) (ActionResult, error)

// Execute 实现 ActionExecutor 接口。
func (executor ActionExecutorFunc) Execute(ctx context.Context, action Action) (ActionResult, error) {
	return executor(ctx, action)
}

// Service 组合数据快照读取和动作执行，提供给路由、调度器和测试使用。
type Service struct {
	Provider SnapshotProvider
	Runner   ActionExecutor
	Clock    func() time.Time
}

// NewService 创建自动化服务，Clock 为空时使用本机当前时间。
func NewService(provider SnapshotProvider, runner ActionExecutor) *Service {
	return &Service{Provider: provider, Runner: runner, Clock: time.Now}
}

// Validate 只校验流程定义，不读取外部数据，也不会产生动作副作用。
func (service *Service) Validate(workflow Workflow) error {
	return ValidateWorkflow(workflow)
}

// Evaluate 读取一次统一快照并返回条件结果，便于页面预览当前是否会触发。
func (service *Service) Evaluate(ctx context.Context, workflow Workflow) (ConditionEvaluation, Snapshot, error) {
	if err := ValidateWorkflow(workflow); err != nil {
		return ConditionEvaluation{}, Snapshot{}, err
	}
	if service == nil || service.Provider == nil {
		return ConditionEvaluation{}, Snapshot{}, fmt.Errorf("自动化快照提供器不能为空")
	}
	snapshot, err := service.Provider.ReadSnapshot(ctx)
	if err != nil {
		return ConditionEvaluation{}, snapshot, err
	}
	if snapshot.Now.IsZero() {
		if service.Clock != nil {
			snapshot.Now = service.Clock()
		} else {
			snapshot.Now = time.Now()
		}
	}
	evaluation, evalErr := EvaluateWorkflow(workflow, snapshot)
	if evalErr != nil {
		return ConditionEvaluation{}, snapshot, evalErr
	}
	return evaluation, snapshot, nil
}

// Run 读取一次快照，在条件成立时执行流程图，并返回可持久化的运行摘要。
func (service *Service) Run(ctx context.Context, workflow Workflow) (WorkflowResult, error) {
	// 运行结果的时间统一使用服务时钟，测试和宿主都能得到一致的开始、结束时间。
	clock := time.Now
	if service != nil && service.Clock != nil {
		clock = service.Clock
	}
	if service == nil {
		started := clock()
		return WorkflowResult{Status: "failed", StartedAt: started, FinishedAt: clock()}, fmt.Errorf("自动化服务不能为空")
	}
	evaluation, snapshot, err := service.Evaluate(ctx, workflow)
	if err != nil {
		started := clock()
		return WorkflowResult{Status: "failed", TriggerState: Unknown, TriggerReason: err.Error(), StartedAt: started, FinishedAt: clock()}, err
	}
	if evaluation.State != True {
		startedAt := snapshot.Now
		result := WorkflowResult{Status: "skipped_unknown", TriggerState: evaluation.State, TriggerReason: evaluation.Reason, Snapshot: snapshot, StartedAt: startedAt, FinishedAt: clock()}
		if evaluation.State == False {
			result.Status = "skipped_false"
		}
		return result, nil
	}
	if service.Runner == nil {
		return WorkflowResult{Status: "failed", TriggerState: evaluation.State, TriggerReason: evaluation.Reason, StartedAt: snapshot.Now, FinishedAt: clock()}, fmt.Errorf("自动化动作执行器不能为空")
	}
	return ExecuteWorkflow(ctx, workflow, snapshot, service.Runner, service.Clock)
}
