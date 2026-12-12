package TaskCron

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"auto-bgi/autoLog"
	"auto-bgi/models"
	"gorm.io/gorm"
)

const automationRuleTaskName = "启动自动化流程"

// 宿主先为规则取得执行资格，再返回同步执行函数；值班表和流程页面共用同一把规则锁。
type automationRuleRun = func(context.Context) (string, error)

var automationRuleRunner struct {
	sync.RWMutex
	prepare func(uint) (automationRuleRun, error)
}

// SetAutomationRuleRunner 在值班表恢复前接入宿主的自动化管理器。
func SetAutomationRuleRunner(prepare func(uint) (automationRuleRun, error)) {
	automationRuleRunner.Lock()
	defer automationRuleRunner.Unlock()
	automationRuleRunner.prepare = prepare
}

// 保存和立即运行按原因返回 HTTP 状态，普通值班表回调仍可直接使用错误文本。
type automationTaskError struct {
	status int
	error
}

func (e automationTaskError) HTTPStatus() int { return e.status }

// taskErrorStatus 同时识别自动化管理器的拒绝原因和本地参数校验结果。
func taskErrorStatus(err error, fallback int) int {
	var problem interface{ HTTPStatus() int }
	if errors.As(err, &problem) {
		return problem.HTTPStatus()
	}
	return fallback
}

// 参数只存 SQLite 主键的正十进制文本；规则改名后仍会命中原记录。
func parseAutomationRuleID(data string) (uint, error) {
	id, err := strconv.ParseUint(strings.TrimSpace(data), 10, min(strconv.IntSize, 63))
	if err != nil || id == 0 {
		return 0, automationTaskError{http.StatusBadRequest, errors.New("请选择有效的自动化流程，参数必须为正整数规则 ID")}
	}
	return uint(id), nil
}

// 新增和修改共用参数入口。流程主键按十进制规范入库，其他任务沿用各自的参数协议。
func normalizeTaskDataForSave(db *gorm.DB, task *models.TaskCron) error {
	if task.Name != automationRuleTaskName {
		return validateTaskCronDataForSave(task.Name, task.Data)
	}
	id, err := parseAutomationRuleID(task.Data)
	if err != nil {
		return err
	}
	if db == nil {
		return automationTaskError{http.StatusServiceUnavailable, errors.New("自动化数据库未初始化")}
	}
	// 此处只读取目标元数据；启动时在共享执行服务中重新判断启用状态并读取流程。
	var rule models.AutomationRule
	err = db.Select("id", "name", "enabled").First(&rule, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return automationTaskError{http.StatusBadRequest, fmt.Errorf("自动化流程 ID %d 不存在，请重新选择", id)}
	}
	if err != nil {
		return automationTaskError{http.StatusInternalServerError, fmt.Errorf("查询自动化流程 ID %d 失败: %w", id, err)}
	}
	if !rule.Enabled {
		return automationTaskError{http.StatusBadRequest, fmt.Errorf("自动化流程「%s」已停用，请先启用或重新选择", rule.Name)}
	}
	task.Data = strconv.FormatUint(uint64(id), 10)
	return nil
}

// 先同步受理本次启动；失败不会进入后台，同一流程已有任务运行时也不会排队重复执行。
func prepareAutomationTask(data, trigger string) (func(), error) {
	id, err := parseAutomationRuleID(data)
	if err != nil {
		return nil, err
	}
	automationRuleRunner.RLock()
	prepare := automationRuleRunner.prepare
	automationRuleRunner.RUnlock()
	if prepare == nil {
		return nil, automationTaskError{http.StatusServiceUnavailable, errors.New("自动化流程服务未初始化")}
	}
	run, err := prepare(id)
	if err != nil {
		return nil, fmt.Errorf("自动化流程 ID %d 未启动: %w", id, err)
	}
	// 两种入口都等真实流程结束再记录结果，后台任务不依赖提交请求的生命周期。
	return func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				autoLog.Sugar.Errorf("值班表自动化流程异常: trigger=%s, ruleId=%d, error=%v", trigger, id, recovered)
			}
		}()
		summary, err := run(context.Background())
		if err != nil {
			autoLog.Sugar.Errorf("值班表自动化流程: trigger=%s, ruleId=%d, %s, error=%v", trigger, id, summary, err)
			return
		}
		autoLog.Sugar.Infof("值班表自动化流程: trigger=%s, ruleId=%d, %s", trigger, id, summary)
	}, nil
}
