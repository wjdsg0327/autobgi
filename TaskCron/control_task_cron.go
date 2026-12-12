package TaskCron

import (
	"auto-bgi/models"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"gorm.io/gorm"
)

type taskCronControlAction string

const (
	taskCronControlStart taskCronControlAction = "start"
	taskCronControlStop  taskCronControlAction = "stop"
)

type taskCronControlPayload struct {
	ID     int
	Name   string
	Mark   string
	Action taskCronControlAction
	Legacy bool
}

func parseTaskCronControlPayload(payload string) (taskCronControlPayload, error) {
	parts := strings.Split(payload, "|")
	if len(parts) != 2 && len(parts) != 3 {
		return taskCronControlPayload{}, errors.New("参数格式错误，请填写：任务ID|启动/关闭")
	}

	actionText := strings.TrimSpace(parts[len(parts)-1])
	action, err := parseTaskCronControlAction(actionText)
	if err != nil {
		return taskCronControlPayload{}, err
	}

	if len(parts) == 2 {
		id, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil || id <= 0 {
			return taskCronControlPayload{}, errors.New("任务ID必须是正整数")
		}
		return taskCronControlPayload{ID: id, Action: action}, nil
	}

	name := strings.TrimSpace(parts[0])
	if name == "" {
		return taskCronControlPayload{}, errors.New("任务名称不能为空")
	}
	return taskCronControlPayload{
		Name:   name,
		Mark:   strings.TrimSpace(parts[1]),
		Action: action,
		Legacy: true,
	}, nil
}

func parseTaskCronControlAction(actionText string) (taskCronControlAction, error) {
	switch strings.TrimSpace(actionText) {
	case "启动", "开启", "恢复":
		return taskCronControlStart, nil
	case "关闭", "暂停", "停止":
		return taskCronControlStop, nil
	default:
		return "", errors.New("动作参数错误，请填写：启动/关闭")
	}
}

// ControlTaskCron 按“任务ID|启动/关闭”控制单条定时任务。
func ControlTaskCron(payload string) (string, error) {
	parsed, err := parseTaskCronControlPayload(payload)
	if err != nil {
		return "", err
	}
	if Tm == nil {
		return "", errors.New("定时任务管理器未初始化")
	}
	if models.DB == nil {
		return "", errors.New("数据库未初始化")
	}

	task, err := findTaskCronForControl(parsed)
	if err != nil {
		return "", err
	}

	label := fmt.Sprintf("%s|%s|ID:%d", task.Name, task.Mark, task.ID)
	switch parsed.Action {
	case taskCronControlStart:
		if task.Status == 1 {
			return fmt.Sprintf("定时任务已是启动状态: %s", label), nil
		}
		entryID, err := Tm.ResumeByDBID(task.ID)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("定时任务已启动: %s entry_id=%s", label, entryID), nil
	case taskCronControlStop:
		if task.Status == 0 {
			return fmt.Sprintf("定时任务已是关闭状态: %s", label), nil
		}
		if err := Tm.PauseByID(task.ID); err != nil {
			return "", err
		}
		return fmt.Sprintf("定时任务已关闭: %s", label), nil
	default:
		return "", errors.New("动作参数错误，请填写：启动/关闭")
	}
}

// ControlTaskCronByNameAndMark 兼容旧注入名，优先支持“任务ID|启动/关闭”，也兼容旧的“任务名称|备注|启动/关闭”。
func ControlTaskCronByNameAndMark(payload string) (string, error) {
	return ControlTaskCron(payload)
}

func findTaskCronForControl(parsed taskCronControlPayload) (models.TaskCron, error) {
	if !parsed.Legacy {
		var task models.TaskCron
		if err := models.DB.Where("id = ?", parsed.ID).First(&task).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return models.TaskCron{}, fmt.Errorf("未找到定时任务: id=%d", parsed.ID)
			}
			return models.TaskCron{}, fmt.Errorf("查询定时任务失败: %w", err)
		}
		return task, nil
	}

	tasks, err := findTaskCronsByNameAndMark(parsed.Name, parsed.Mark)
	if err != nil {
		return models.TaskCron{}, fmt.Errorf("查询定时任务失败: %w", err)
	}
	if len(tasks) == 0 {
		return models.TaskCron{}, fmt.Errorf("未找到定时任务: name=%s mark=%s", parsed.Name, parsed.Mark)
	}
	if len(tasks) > 1 {
		return models.TaskCron{}, fmt.Errorf("匹配到多条定时任务，请保证名称+备注唯一: name=%s mark=%s", parsed.Name, parsed.Mark)
	}
	return tasks[0], nil
}

func findTaskCronsByNameAndMark(name, mark string) ([]models.TaskCron, error) {
	var tasks []models.TaskCron
	query := models.DB.Where("name = ?", name)
	if mark == "" {
		query = query.Where("(mark = ? OR mark IS NULL)", "")
	} else {
		query = query.Where("mark = ?", mark)
	}
	if err := query.Find(&tasks).Error; err != nil {
		return nil, err
	}
	return tasks, nil
}
