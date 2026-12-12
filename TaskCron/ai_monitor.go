package TaskCron

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"auto-bgi/abgiAi/monitor"
	"auto-bgi/autoLog"
	"auto-bgi/models"
	"gorm.io/gorm"
)

// aiMonitorTaskName 是数据库、定时调度和立即运行共同使用的任务标识。
const aiMonitorTaskName = "AI监控"

// 排班的公开字段共用于新增、编辑和列表，读写模型分别限制密钥的方向。
type monitorFields struct {
	BaseURL      string `json:"baseUrl"`
	Model        string `json:"model"`
	ThinkingMode string `json:"thinkingMode"`
}

// 新密钥只在一次写请求中存在，不放入任务参数或可回传的对象。
type monitorSettingsInput struct {
	monitorFields
	APIKey string `json:"apiKey"`
}

// 列表只显示是否已保存密钥，使编辑器可以提示留空沿用。
type monitorSettingsView struct {
	monitorFields
	HasAPIKey bool `json:"hasApiKey"`
}

// 现有任务继续使用原有接口结构，只有监控任务带专用字段。
type taskWriteRequest struct {
	models.TaskCron
	AIMonitor *monitorSettingsInput `json:"aiMonitor"`
}

// 列表直接序列化专用摘要，数据库模型本身的监控列全部排除在 JSON 之外。
type taskListItem struct {
	models.TaskCron
	AIMonitor *monitorSettingsView `json:"aiMonitor,omitempty"`
}

// publicTask 将界面需要的信息从运行时任务复制出来，同时去除普通参数和密文。
func publicTask(task models.TaskCron) taskListItem {
	result := taskListItem{TaskCron: task}
	if task.Name == aiMonitorTaskName {
		result.AIMonitor = &monitorSettingsView{
			monitorFields: monitorFields{
				BaseURL: task.MonitorBaseURL, Model: task.MonitorModel, ThinkingMode: task.MonitorThinking,
			},
			HasAPIKey: task.MonitorKeyCipher != "",
		}
		result.Data = ""
		result.MonitorKeyCipher = ""
	}
	return result
}

// applyMonitorSettings 只接受本条排班的专用参数，先校验所有字段再将配置交给同一次数据库写入。
func applyMonitorSettings(task *models.TaskCron, input *monitorSettingsInput, previous models.TaskCron) error {
	if task.Name != aiMonitorTaskName {
		if input != nil {
			return automationTaskError{http.StatusBadRequest, errors.New("只有 AI监控 排班可以提交模型设置")}
		}
		return nil
	}
	if task.Data != "" || input == nil {
		return automationTaskError{http.StatusBadRequest, errors.New("请使用 AI监控 专用配置，普通任务参数必须为空")}
	}
	// 同时校验任务备注；规范化端点后才比较地址，更换服务端必须提供新密钥。
	cfg, err := (monitor.Config{
		BaseURL:      input.BaseURL,
		Model:        input.Model,
		ThinkingMode: input.ThinkingMode,
		Note:         task.Mark,
	}).Normalize()
	if err != nil {
		return automationTaskError{http.StatusBadRequest, err}
	}
	key := strings.TrimSpace(input.APIKey)
	keyCipher := previous.MonitorKeyCipher
	if key == "" && (keyCipher == "" || cfg.BaseURL != previous.MonitorBaseURL) {
		return automationTaskError{http.StatusBadRequest, errors.New("首次配置或更换 API 地址时需要填写新的 API Key")}
	}
	// 拒绝不能作为 HTTP 请求头发送的密钥，错误消息不包含凭据。
	if key != "" {
		if len(key) > 8192 || strings.IndexFunc(key, func(r rune) bool { return r < 0x21 || r == 0x7f }) >= 0 {
			return automationTaskError{http.StatusBadRequest, errors.New("API Key 过长或含无效字符")}
		}
		keyCipher, err = monitor.ProtectKey(key)
		if err != nil {
			return errors.New("保护 AI监控 密钥失败，请检查当前 Windows 用户权限")
		}
	}
	task.MonitorBaseURL = cfg.BaseURL
	task.MonitorModel = cfg.Model
	task.MonitorThinking = cfg.ThinkingMode
	task.MonitorKeyCipher = keyCipher
	return nil
}

// validateStoredMonitorTask 校验数据库中恢复或恢复暂停任务时的监控配置，避免旧行绕过 HTTP 校验。
func validateStoredMonitorTask(task models.TaskCron) error {
	if task.Name != aiMonitorTaskName {
		return nil
	}
	if strings.TrimSpace(task.Data) != "" {
		return errors.New("AI监控 数据必须为空")
	}
	_, err := (monitor.Config{
		BaseURL:      task.MonitorBaseURL,
		Model:        task.MonitorModel,
		ThinkingMode: task.MonitorThinking,
		Note:         task.Mark,
	}).Normalize()
	if err != nil {
		return err
	}
	if strings.TrimSpace(task.MonitorKeyCipher) == "" {
		return errors.New("AI监控 Key 未配置，请编辑任务后重新保存")
	}
	return nil
}

// reserveMonitorLocked 在持有 tm.mu 时获取本地桌面的监控资格。
func (tm *TaskManager) reserveMonitorLocked(id int, cancel context.CancelFunc) bool {
	if tm.monitorCancel != nil {
		return false
	}
	tm.monitorTaskID, tm.monitorCancel = id, cancel
	return true
}

// releaseMonitorLocked 在工作结束时释放桌面，不允许已取消但尚未退出的工作与下一轮重叠。
func (tm *TaskManager) releaseMonitorLocked() {
	tm.monitorTaskID, tm.monitorCancel = 0, nil
}

// cancelMonitorByID 同时覆盖定时轮次和手动启动的暂停排班。
func (tm *TaskManager) cancelMonitorByID(id int) {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if tm.monitorTaskID == id && tm.monitorCancel != nil {
		tm.monitorCancel()
	}
}

// startManualMonitor 只从数据库主键加载已保存的监控排班，受理后不占用 HTTP 请求。
func (tm *TaskManager) startManualMonitor(id int) error {
	tm.opMu.Lock()
	defer tm.opMu.Unlock()
	if err := tm.ensureActive(); err != nil {
		return automationTaskError{http.StatusServiceUnavailable, err}
	}
	// 限制类型，避免传入其他任务 ID 读取或使用其字段。
	var task models.TaskCron
	err := tm.db.Where("id = ? AND name = ?", id, aiMonitorTaskName).First(&task).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return automationTaskError{http.StatusNotFound, errors.New("未找到此 AI监控 排班")}
	}
	if err != nil {
		return errors.New("读取 AI监控 排班失败")
	}
	// 立即运行同样复用启动恢复校验，坏行直接返回而不是受理后才通知配置错误。
	if err := validateStoredMonitorTask(task); err != nil {
		return automationTaskError{http.StatusBadRequest, err}
	}
	// 管理器的父上下文允许程序退出时取消手动运行；工作完成前 Stop 会持续等待。
	tm.mu.Lock()
	ctx, cancel := context.WithCancel(tm.ctx)
	if !tm.reserveMonitorLocked(id, cancel) {
		tm.mu.Unlock()
		cancel()
		return automationTaskError{http.StatusConflict, errors.New("已有 AI监控 正在运行")}
	}
	tm.runWg.Add(1)
	tm.mu.Unlock()
	go func() {
		defer tm.runWg.Done()
		defer cancel()
		// 操作完成、取消或异常均释放同一把资格锁。
		defer func() {
			tm.mu.Lock()
			tm.releaseMonitorLocked()
			tm.mu.Unlock()
		}()
		runSavedMonitor(ctx, task, monitor.RunManual)
	}()
	return nil
}

// runSavedMonitor 只向选定的手动或定时入口传递本排班的模型配置、备注及密文。
func runSavedMonitor(ctx context.Context, task models.TaskCron, run func(context.Context, monitor.Config, string) error) {
	defer func() {
		if recover() != nil {
			autoLog.Sugar.Errorf("AI监控[%d] 发生内部异常", task.ID)
		}
	}()
	if ctx.Err() != nil {
		return
	}
	cfg := monitor.Config{
		BaseURL:      task.MonitorBaseURL,
		Model:        task.MonitorModel,
		ThinkingMode: task.MonitorThinking,
		Note:         task.Mark,
	}
	if err := run(ctx, cfg, task.MonitorKeyCipher); err != nil && ctx.Err() == nil {
		// 日志只记录排班标识，模型原始响应和凭据均不进入通用调度日志。
		autoLog.Sugar.Errorf("AI监控[%d] 运行失败，详情见本轮监控日志", task.ID)
	}
}
