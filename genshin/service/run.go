package genshinservice

import "context"

// Run 保存单次运行的身份和终态，生命周期独立于服务的最新任务状态。
type Run struct {
	ID     string
	done   chan struct{}
	result Task
}

// Wait 只等待本次运行；上下文取消仅停止等待，不提前释放更新的维护保护。
func (r *Run) Wait(ctx context.Context) (Task, error) {
	select {
	case <-r.done:
		// 返回独立时间副本，避免调用方修改句柄内的终态。
		result := r.result
		if result.FinishedAt != nil {
			finished := *result.FinishedAt
			result.FinishedAt = &finished
		}
		return result, nil
	case <-ctx.Done():
		return Task{}, ctx.Err()
	}
}
