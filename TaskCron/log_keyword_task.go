package TaskCron

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"auto-bgi/models"
)

const (
	defaultLogKeywordOnceTaskDelaySeconds = 1
	maxLogKeywordOnceTaskDelaySeconds     = 365 * 24 * 60 * 60
)

type logKeywordOnceTaskRequest struct {
	Name         string `json:"name"`
	Data         string `json:"data"`
	DelaySeconds int    `json:"delay_seconds"`
	Mark         string `json:"mark"`
}

func parseLogKeywordOnceTaskRequest(payload string) (logKeywordOnceTaskRequest, error) {
	var request logKeywordOnceTaskRequest
	if err := json.Unmarshal([]byte(strings.TrimSpace(payload)), &request); err != nil {
		return request, fmt.Errorf("一次性值班任务参数必须是有效 JSON: %w", err)
	}

	request.Name = strings.TrimSpace(request.Name)
	request.Data = strings.TrimSpace(request.Data)
	request.Mark = strings.TrimSpace(request.Mark)
	if request.Name == "" {
		return request, errors.New("一次性值班任务的任务类型不能为空")
	}
	if request.DelaySeconds == 0 {
		request.DelaySeconds = defaultLogKeywordOnceTaskDelaySeconds
	}
	if request.DelaySeconds < 1 || request.DelaySeconds > maxLogKeywordOnceTaskDelaySeconds {
		return request, fmt.Errorf("一次性值班任务的延迟秒数必须在 1 到 %d 之间", maxLogKeywordOnceTaskDelaySeconds)
	}
	return request, nil
}

// CreateOnceTaskFromLogKeyword creates a one-time duty task after a log rule is triggered.
func CreateOnceTaskFromLogKeyword(payload string) (string, error) {
	request, err := parseLogKeywordOnceTaskRequest(payload)
	if err != nil {
		return "", err
	}
	if Tm == nil {
		return "", errors.New("定时任务管理器未初始化")
	}
	if models.DB == nil {
		return "", errors.New("数据库未初始化")
	}

	fn, ok := Task[request.Name]
	// 日志编排只能提交普通参数，监控排班的写入和凭据管理统一由专用表单完成。
	if request.Name == aiMonitorTaskName {
		return "", errors.New("请在凯瑟琳值班表中配置并保存 AI监控 排班")
	}
	if !ok || fn == nil {
		return "", fmt.Errorf("未找到定时任务类型: %s", request.Name)
	}
	if err := validateTaskCronDataForSave(request.Name, request.Data); err != nil {
		return "", fmt.Errorf("任务参数错误: %w", err)
	}

	executeAt := time.Now().Add(time.Duration(request.DelaySeconds) * time.Second)
	executeAt = executeAt.Truncate(time.Second).Add(time.Second)
	scheduleConfig, err := json.Marshal(onceScheduleConfig{
		At: executeAt.Format("2006-01-02 15:04:05"),
	})
	if err != nil {
		return "", fmt.Errorf("编码一次性任务配置失败: %w", err)
	}

	task := models.TaskCron{
		Name:           request.Name,
		Spec:           executeAt.Format("2006-01-02 15:04:05"),
		ScheduleType:   ScheduleTypeOnce,
		ScheduleConfig: string(scheduleConfig),
		Data:           request.Data,
		Mark:           request.Mark,
	}
	if task.Mark == "" {
		task.Mark = "日志编排创建"
	}

	entryID, err := Tm.Add(task, fn)
	if err != nil {
		return "", fmt.Errorf("创建一次性值班任务失败: %w", err)
	}
	return fmt.Sprintf("一次性值班任务已创建：%s（EntryID: %s）", request.Name, entryID), nil
}
