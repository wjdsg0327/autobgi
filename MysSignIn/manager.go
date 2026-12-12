package MysSignIn

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"auto-bgi/Notice"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/genshin/mysaccount"
	"auto-bgi/models"

	"gorm.io/gorm"
)

type Manager struct {
	db                *gorm.DB
	accountsDir       string
	runner            AccountRunner
	mu                sync.RWMutex
	activeBatch       string
	activeAccounts    map[string]bool
	interAccountDelay func(context.Context)
	batchNotifier     func(string)
	diaryJobs         *mysaccount.DiaryJobs // 任务状态与账户库同生命周期，凭据不进入状态存储。

	deletedDefaultAccount string // 仅记录本进程已删除的默认账户，供引用清理失败后安全重试。
}

var (
	defaultManager   *Manager
	defaultManagerMu sync.RWMutex
)

func NewManager(db *gorm.DB, accountsDir string, runner AccountRunner) (*Manager, error) {
	if db == nil {
		return nil, errors.New("数据库未初始化")
	}
	// runner 允许为空，让账户管理和角色缓存不依赖签到工具；执行签到时再返回环境不可用。
	if err := os.MkdirAll(accountsDir, 0700); err != nil {
		return nil, fmt.Errorf("创建多账号配置目录失败: %w", err)
	}
	manager := &Manager{
		db:             db,
		accountsDir:    accountsDir,
		runner:         runner,
		activeAccounts: make(map[string]bool),
		batchNotifier: func(message string) {
			Notice.SentText(message, config.Cfg.Notice.Type)
		},
	}
	manager.diaryJobs = mysaccount.NewDiaryJobs(filepath.Join(accountsDir, "diary"), func(err error) {
		if autoLog.Sugar != nil {
			autoLog.Sugar.Warnf("保存或恢复摩拉任务状态失败: %v", err)
		}
	})
	manager.interAccountDelay = func(ctx context.Context) {
		delay := time.Duration(3+rand.Intn(8)) * time.Second
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
	}
	// 启动只检查已有本地缓存，自动设置失败不阻断账户管理或触发米游社联网。
	manager.mu.Lock()
	manager.prepareDefaultAccountLocked()
	manager.mu.Unlock()
	return manager, nil
}

func Initialize() error {
	toolDir, err := resolveToolDirectory()
	if err != nil {
		return err
	}
	runner, err := newPythonRunner(toolDir)
	if err != nil {
		return err
	}
	manager, err := NewManager(models.DB, filepath.Join(toolDir, "config", "accounts"), runner)
	if err != nil {
		return err
	}
	if err := manager.recoverInterruptedRuns(); err != nil {
		return err
	}
	defaultManagerMu.Lock()
	defaultManager = manager
	defaultManagerMu.Unlock()
	// 在后台任务启动前注入默认身份，启动不访问米游社。
	mysaccount.RegisterDefaultProvider(manager.ResolveDefaultIdentity)
	return nil
}

func DefaultManager() (*Manager, error) {
	defaultManagerMu.RLock()
	manager := defaultManager
	defaultManagerMu.RUnlock()
	if manager == nil {
		return nil, errors.New("米游社签到管理模块未初始化，请下载MihoyoBBSTools解压到根目录")
	}
	return manager, nil
}

func (m *Manager) recoverInterruptedRuns() error {
	now := time.Now()
	if err := m.db.Model(&models.MysSignRunLog{}).
		Where("status IN ?", []string{StatusQueued, StatusRunning}).
		Updates(map[string]interface{}{"status": StatusInterrupted, "summary": "ABGI 重启，签到任务已中断", "finished_at": now}).Error; err != nil {
		return err
	}
	return m.db.Model(&models.MysSignRunBatch{}).
		Where("status IN ?", []string{StatusQueued, StatusRunning}).
		Updates(map[string]interface{}{"status": StatusInterrupted, "summary": "ABGI 重启，签到批次已中断", "finished_at": now}).Error
}

func normalizeTrigger(trigger string) string {
	switch trigger {
	case "manual", "cron", "mcp", "bot", "js", "legacy-http":
		return trigger
	default:
		return "manual"
	}
}

func (m *Manager) selectAccounts(accountIDs []string) ([]accountRecord, error) {
	records, err := m.listRecords()
	if err != nil {
		return nil, err
	}
	byID := make(map[string]accountRecord, len(records))
	for _, record := range records {
		byID[record.ID] = record
	}
	selected := make([]accountRecord, 0)
	if len(accountIDs) == 0 {
		for _, record := range records {
			// 国服需 CK 和 SK，国际服只需有效格式的 CK，两者均需开启批量签到。
			if record.Enabled && record.CredentialStatus == "ready" {
				selected = append(selected, record)
			}
		}
	} else {
		seen := make(map[string]bool, len(accountIDs))
		for _, id := range accountIDs {
			if !accountIDPattern.MatchString(id) {
				return nil, errors.New("账号 ID 无效")
			}
			if seen[id] {
				continue
			}
			record, exists := byID[id]
			if !exists {
				return nil, gorm.ErrRecordNotFound
			}
			// 显式点名单独签到不受“参与签到”开关限制。
			if record.CredentialStatus != "ready" {
				// 国际服没有补充 SK 的步骤，失效凭据应替换为 HoYoLAB 的 CK。
				if record.Platform == mysaccount.PlatformOS {
					return nil, &ConflictError{Message: "请先为该账户配置有效的 HoYoLAB Cookie"}
				}
				return nil, &ConflictError{Message: "账号“" + record.Name + "”仅配置 CK 或凭据异常，请补齐 CK + SK 后再签到"}
			}
			seen[id] = true
			selected = append(selected, record)
		}
	}
	for _, record := range selected {
		if record.CredentialStatus != "ready" {
			return nil, &ConflictError{Message: "账号“" + record.Name + "”仅配置 CK 或凭据异常，请补齐 CK + SK 后再签到"}
		}
	}
	if len(selected) == 0 {
		return nil, errors.New("没有可执行的已启用账号")
	}
	sort.Slice(selected, func(i, j int) bool {
		return strings.ToLower(selected[i].Name) < strings.ToLower(selected[j].Name)
	})
	return selected, nil
}

func (m *Manager) StartAccounts(accountIDs []string, trigger string) (string, error) {
	m.mu.Lock()
	if m.activeBatch != "" {
		batchID := m.activeBatch
		m.mu.Unlock()
		return "", &BusyError{BatchID: batchID}
	}
	accounts, err := m.selectAccounts(accountIDs)
	if err != nil {
		m.mu.Unlock()
		return "", err
	}
	batchID, err := randomID()
	if err != nil {
		m.mu.Unlock()
		return "", err
	}
	trigger = normalizeTrigger(trigger)
	batch := models.MysSignRunBatch{ID: batchID, Trigger: trigger, Status: StatusQueued, AccountCount: len(accounts)}
	err = m.db.Transaction(func(tx *gorm.DB) error {
		if createErr := tx.Create(&batch).Error; createErr != nil {
			return createErr
		}
		for _, account := range accounts {
			logRecord := models.MysSignRunLog{
				BatchID: batchID, AccountID: account.ID, AccountName: account.Name,
				Trigger: trigger, Status: StatusQueued,
			}
			if createErr := tx.Create(&logRecord).Error; createErr != nil {
				return createErr
			}
		}
		return nil
	})
	if err != nil {
		m.mu.Unlock()
		return "", err
	}
	m.activeBatch = batchID
	for _, account := range accounts {
		m.activeAccounts[account.ID] = true
	}
	m.mu.Unlock()
	go m.executeBatch(batchID, trigger, accounts)
	return batchID, nil
}

func (m *Manager) StartAll(trigger string) (string, error) {
	return m.StartAccounts(nil, trigger)
}

func StartAll(trigger string) (string, error) {
	manager, err := DefaultManager()
	if err != nil {
		return "", err
	}
	return manager.StartAll(trigger)
}

func StartAccounts(accountIDs []string, trigger string) (string, error) {
	manager, err := DefaultManager()
	if err != nil {
		return "", err
	}
	return manager.StartAccounts(accountIDs, trigger)
}

func (m *Manager) runAccount(ctx context.Context, account accountRecord) (result ExecutionResult) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = ExecutionResult{
				Status:  StatusFailed,
				Summary: fmt.Sprintf("签到执行器异常: %v", recovered),
				Output:  fmt.Sprintf("签到执行器异常: %v", recovered),
			}
		}
	}()
	// 国际服沿用同一批次、超时与日志，只执行 HoYoLAB 的原神每日签到。
	if account.Platform == mysaccount.PlatformOS {
		message, err := mysaccount.SignHoYoLABGenshin(ctx, account.Cookie)
		if err == nil {
			return ExecutionResult{Status: StatusSuccess, Summary: message}
		}
		status := StatusFailed
		if errors.Is(err, mysaccount.ErrHoYoLABVerification) {
			status = StatusCaptcha
		} else if ctx.Err() != nil {
			status = StatusInterrupted
		}
		return ExecutionResult{Status: status, Summary: err.Error()}
	}
	if m.runner == nil {
		return ExecutionResult{Status: StatusFailed, Summary: "签到执行环境不可用，请安装 MihoyoBBSTools 及其 Python 环境", Output: "签到执行环境不可用"}
	}
	// 独立快照只为本次签到开启 enable，Python 回写不会覆盖运行期间修改的摩拉开关。
	execution, finish, err := m.prepareSignSnapshot(account.ID)
	if err != nil {
		return ExecutionResult{Status: StatusFailed, Summary: "准备签到配置失败: " + err.Error()}
	}
	defer func() {
		if err := finish(); err != nil {
			result.Status = StatusFailed
			result.Summary += "；保存签到凭据更新失败: " + err.Error()
		}
	}()
	result = m.runner.Run(ctx, execution)
	switch result.Status {
	case StatusSuccess, StatusPartial, StatusCaptcha, StatusFailed, StatusInterrupted:
	default:
		result.Status = StatusFailed
		if result.Summary == "" {
			result.Summary = "签到执行器返回了未知状态"
		}
	}
	return result
}

func (m *Manager) executeBatch(batchID, trigger string, accounts []accountRecord) {
	ctx := context.Background()
	started := time.Now()
	if err := m.db.Model(&models.MysSignRunBatch{}).Where("id = ?", batchID).
		Updates(map[string]interface{}{"status": StatusRunning, "started_at": started}).Error; err != nil {
		if autoLog.Sugar != nil {
			autoLog.Sugar.Errorf("启动米游社签到批次失败: %v", err)
		}
	}

	statusCounts := make(map[string]int)
	// 按执行顺序收集各账号的签到明细，批次结束后统一发送。
	noticeSections := make([]string, 0, len(accounts))
	for index, account := range accounts {
		accountStarted := time.Now()
		m.db.Model(&models.MysSignRunLog{}).
			Where("batch_id = ? AND account_id = ?", batchID, account.ID).
			Updates(map[string]interface{}{"status": StatusRunning, "started_at": accountStarted})

		runCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		result := m.runAccount(runCtx, account)
		cancel()
		finished := time.Now()
		result.Summary = strings.TrimSpace(redactSecrets(result.Summary))
		result.Output = redactSecrets(result.Output)
		if result.Summary == "" {
			result.Summary = map[string]string{
				StatusSuccess: "签到完成", StatusPartial: "部分任务失败", StatusCaptcha: "触发验证码",
				StatusFailed: "签到失败", StatusInterrupted: "签到中断",
			}[result.Status]
		}
		// 单账号直接展示奖励；多账号用账号名分段，保留每个角色的原始换行。
		section := result.Summary
		if len(accounts) > 1 {
			section = fmt.Sprintf("【%s】\n%s", redactSecrets(account.Name), section)
		}
		noticeSections = append(noticeSections, section)
		m.db.Model(&models.MysSignRunLog{}).
			Where("batch_id = ? AND account_id = ?", batchID, account.ID).
			Updates(map[string]interface{}{
				"status": result.Status, "summary": result.Summary, "output": result.Output, "finished_at": finished,
			})
		statusCounts[result.Status]++
		m.trimAccountLogs(account.ID)
		if index < len(accounts)-1 {
			m.interAccountDelay(ctx)
		}
	}

	batchStatus := StatusSuccess
	hardFailed := statusCounts[StatusFailed] + statusCounts[StatusInterrupted]
	abnormal := hardFailed + statusCounts[StatusPartial]
	switch {
	case statusCounts[StatusInterrupted] == len(accounts):
		batchStatus = StatusInterrupted
	case hardFailed == len(accounts):
		batchStatus = StatusFailed
	case abnormal > 0:
		batchStatus = StatusPartial
	case statusCounts[StatusCaptcha] > 0:
		batchStatus = StatusCaptcha
	}
	finished := time.Now()
	summary := fmt.Sprintf("共执行 %d 个账号，成功 %d 个，异常 %d 个，验证码 %d 个",
		len(accounts), statusCounts[StatusSuccess], abnormal, statusCounts[StatusCaptcha])
	m.mu.Lock()
	updateErr := m.db.Model(&models.MysSignRunBatch{}).Where("id = ?", batchID).
		Updates(map[string]interface{}{
			"status": batchStatus, "success_count": statusCounts[StatusSuccess], "failed_count": abnormal,
			"summary": summary, "finished_at": finished,
		}).Error
	if m.activeBatch == batchID {
		m.activeBatch = ""
	}
	for _, account := range accounts {
		delete(m.activeAccounts, account.ID)
	}
	m.mu.Unlock()
	if updateErr != nil && autoLog.Sugar != nil {
		autoLog.Sugar.Errorf("保存米游社签到批次结果失败: batch=%s error=%v", batchID, updateErr)
	}
	// 运行日志保留批次编号和计数，通知使用已脱敏的签到明细。
	if autoLog.Sugar != nil {
		autoLog.Sugar.Infof("米游社签到批次完成: batch=%s %s", batchID, summary)
	}
	if m.batchNotifier != nil {
		m.batchNotifier(strings.Join(noticeSections, "\n\n"))
	}
}

func (m *Manager) trimAccountLogs(accountID string) {
	var oldIDs []uint64
	m.db.Model(&models.MysSignRunLog{}).
		Where("account_id = ?", accountID).Order("id DESC").Offset(10).Pluck("id", &oldIDs)
	if len(oldIDs) > 0 {
		m.db.Where("id IN ?", oldIDs).Delete(&models.MysSignRunLog{})
	}
}

func (m *Manager) GetBatch(id string) (BatchStatus, error) {
	if !accountIDPattern.MatchString(id) {
		return BatchStatus{}, errors.New("批次 ID 无效")
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	var batch models.MysSignRunBatch
	if err := m.db.First(&batch, "id = ?", id).Error; err != nil {
		return BatchStatus{}, err
	}
	var logs []models.MysSignRunLog
	if err := m.db.Where("batch_id = ?", id).Order("id ASC").Find(&logs).Error; err != nil {
		return BatchStatus{}, err
	}
	result := BatchStatus{
		ID: batch.ID, Trigger: batch.Trigger, Status: batch.Status, AccountCount: batch.AccountCount,
		SuccessCount: batch.SuccessCount, FailedCount: batch.FailedCount, Summary: batch.Summary,
		CreatedAt: batch.CreatedAt, StartedAt: batch.StartedAt, FinishedAt: batch.FinishedAt,
		Accounts: make([]BatchAccountStatus, 0, len(logs)),
	}
	for _, logRecord := range logs {
		result.Accounts = append(result.Accounts, BatchAccountStatus{
			AccountID: logRecord.AccountID, AccountName: logRecord.AccountName, Status: logRecord.Status,
			Summary: logRecord.Summary, StartedAt: logRecord.StartedAt, FinishedAt: logRecord.FinishedAt,
		})
	}
	return result, nil
}

func (m *Manager) AccountLogs(accountID string) ([]models.MysSignRunLog, error) {
	if _, _, _, err := m.readAccount(accountID); err != nil {
		return nil, err
	}
	var logs []models.MysSignRunLog
	if err := m.db.Where("account_id = ?", accountID).Order("id DESC").Limit(10).Find(&logs).Error; err != nil {
		return nil, err
	}
	for index := range logs {
		logs[index].Output = redactSecrets(logs[index].Output)
		logs[index].Summary = redactSecrets(logs[index].Summary)
	}
	return logs, nil
}
