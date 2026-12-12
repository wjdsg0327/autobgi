package TaskCron

import (
	"auto-bgi/models"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/go-co-op/gocron/v2"
)

// 调度类型常量用于统一前后端传输值，并保留历史空值按 Cron 处理的兼容行为。
const (
	ScheduleTypeCron     = "cron"
	ScheduleTypeInterval = "interval"
	ScheduleTypeDaily    = "daily"
	ScheduleTypeWeekly   = "weekly"
	ScheduleTypeMonthly  = "monthly"
	ScheduleTypeYearly   = "yearly"
	ScheduleTypeOnce     = "once"
)

// intervalScheduleConfig 保存固定间隔及可选的首次执行时间；空起点兼容旧任务。
type intervalScheduleConfig struct {
	Value   int    `json:"value"`
	Unit    string `json:"unit"`
	StartAt string `json:"start_at,omitempty"`
}

// dailyScheduleConfig 保存每日任务的时间、顺延分钟和服务端维护的下一次计划时间。
type dailyScheduleConfig struct {
	Time         string `json:"time"`
	DelayMinutes int64  `json:"delay_minutes,omitempty"`
	NextAt       string `json:"next_at,omitempty"`
}

// weeklyScheduleConfig 保存星期几和执行时间，weekday 使用 ISO 约定的 1 至 7。
type weeklyScheduleConfig struct {
	Weekday int    `json:"weekday"`
	Time    string `json:"time"`
}

// monthlyScheduleConfig 保存每月日期和执行时间。
type monthlyScheduleConfig struct {
	Day  int    `json:"day"`
	Time string `json:"time"`
}

// yearlyScheduleConfig 保存每年月份、日期和执行时间。
type yearlyScheduleConfig struct {
	Month int    `json:"month"`
	Day   int    `json:"day"`
	Time  string `json:"time"`
}

// onceScheduleConfig 保存一次性任务的本机时间字符串。
type onceScheduleConfig struct {
	At string `json:"at"`
}

// taskScheduleDefinition 是经过校验后可以直接注册到 gocron 的调度描述。
type taskScheduleDefinition struct {
	Definition gocron.JobDefinition
	Options    []gocron.JobOption // 保存指定首次执行时间等调度选项，供所有注册入口共用。
	Spec       string
	Type       string
	Config     string
	OneTime    bool
}

// normalizeTaskSchedule 校验任务调度配置，并生成规范化的 spec 和 JSON 配置。
func normalizeTaskSchedule(task *models.TaskCron) (taskScheduleDefinition, error) {
	if task == nil {
		return taskScheduleDefinition{}, errors.New("定时任务不能为空")
	}

	typeName := strings.ToLower(strings.TrimSpace(task.ScheduleType))
	if typeName == "" {
		typeName = ScheduleTypeCron
	}
	task.ScheduleType = typeName

	switch typeName {
	case ScheduleTypeCron:
		// 历史任务直接沿用用户保存的 Cron 表达式，不改写表达式内容。
		spec := strings.TrimSpace(task.Spec)
		if err := validateTaskCronSpec(spec); err != nil {
			return taskScheduleDefinition{}, err
		}
		task.Spec = spec
		return taskScheduleDefinition{Definition: gocron.CronJob(spec, true), Spec: spec, Type: typeName, Config: strings.TrimSpace(task.ScheduleConfig)}, nil
	case ScheduleTypeInterval:
		var config intervalScheduleConfig
		if err := decodeScheduleConfig(task.ScheduleConfig, &config); err != nil {
			return taskScheduleDefinition{}, fmt.Errorf("固定间隔配置错误: %w", err)
		}
		duration, suffix, unit, err := intervalDuration(config)
		if err != nil {
			return taskScheduleDefinition{}, err
		}
		config.Unit = unit
		// 始终保存原始周期起点，重启、恢复或编辑时只计算下一轮，不把起点改成当前时间。
		var options []gocron.JobOption
		config.StartAt = strings.TrimSpace(config.StartAt)
		if config.StartAt != "" {
			start, err := parseScheduleDateTime(config.StartAt)
			if err != nil {
				return taskScheduleDefinition{}, fmt.Errorf("固定间隔首次执行时间无效: %w", err)
			}
			start = start.In(time.Local).Truncate(time.Second)
			config.StartAt = start.Format("2006-01-02 15:04:05")
			next := nextIntervalStart(start, duration, time.Now())
			// 允许注册过程中刚刚跨过起点，交由调度器继续顺延，避免秒级间隔偶发注册失败。
			options = append(options, gocron.WithStartAt(gocron.WithStartDateTimePast(next)))
		}
		configJSON, err := json.Marshal(config)
		if err != nil {
			return taskScheduleDefinition{}, fmt.Errorf("固定间隔配置编码失败: %w", err)
		}
		spec := fmt.Sprintf("@every %d%s", config.Value, suffix)
		task.Spec, task.ScheduleConfig = spec, string(configJSON)
		return taskScheduleDefinition{Definition: gocron.DurationJob(duration), Options: options, Spec: spec, Type: typeName, Config: task.ScheduleConfig}, nil
	case ScheduleTypeDaily:
		var config dailyScheduleConfig
		if err := decodeScheduleConfig(task.ScheduleConfig, &config); err != nil {
			return taskScheduleDefinition{}, fmt.Errorf("每日任务配置错误: %w", err)
		}
		hour, minute, second, err := parseScheduleClock(config.Time)
		if err != nil {
			return taskScheduleDefinition{}, err
		}
		config.Time = formatScheduleClock(hour, minute, second)
		if config.DelayMinutes < 0 {
			return taskScheduleDefinition{}, errors.New("每日任务的 delay_minutes 不能小于 0")
		}
		// 顺延为 0 时沿用原有 Cron，历史每日任务无需改变调度行为。
		if config.DelayMinutes == 0 {
			config.NextAt = ""
			return normalizeCalendarSchedule(task, typeName, config, hour, minute, second, "*", "*", "*", false)
		}
		period, err := dailySchedulePeriod(config.DelayMinutes)
		if err != nil {
			return taskScheduleDefinition{}, err
		}
		nextAt, err := normalizeDailyNextAt(config.NextAt, hour, minute, second, period, time.Now())
		if err != nil {
			return taskScheduleDefinition{}, err
		}
		config.NextAt = nextAt.Format("2006-01-02 15:04:05")
		configJSON, err := json.Marshal(config)
		if err != nil {
			return taskScheduleDefinition{}, fmt.Errorf("每日任务配置编码失败: %w", err)
		}
		// 使用固定计划间隔保持“按计划时间累加”，任务执行耗时不会改变下一次时间。
		spec := fmt.Sprintf("@every %s", formatDailySchedulePeriod(period))
		task.Spec, task.ScheduleConfig = spec, string(configJSON)
		return taskScheduleDefinition{
			Definition: gocron.DurationJob(period),
			Options:    []gocron.JobOption{gocron.WithStartAt(gocron.WithStartDateTimePast(nextAt))},
			Spec:       task.Spec,
			Type:       typeName,
			Config:     task.ScheduleConfig,
		}, nil
	case ScheduleTypeWeekly:
		var config weeklyScheduleConfig
		if err := decodeScheduleConfig(task.ScheduleConfig, &config); err != nil {
			return taskScheduleDefinition{}, fmt.Errorf("每周任务配置错误: %w", err)
		}
		if config.Weekday < 1 || config.Weekday > 7 {
			return taskScheduleDefinition{}, errors.New("每周任务的 weekday 必须是 1 到 7")
		}
		hour, minute, second, err := parseScheduleClock(config.Time)
		if err != nil {
			return taskScheduleDefinition{}, err
		}
		config.Time = formatScheduleClock(hour, minute, second)
		return normalizeCalendarSchedule(task, typeName, config, hour, minute, second, "*", "*", weekdayCronName(config.Weekday), false)
	case ScheduleTypeMonthly:
		var config monthlyScheduleConfig
		if err := decodeScheduleConfig(task.ScheduleConfig, &config); err != nil {
			return taskScheduleDefinition{}, fmt.Errorf("每月任务配置错误: %w", err)
		}
		if config.Day < 1 || config.Day > 31 {
			return taskScheduleDefinition{}, errors.New("每月任务的 day 必须是 1 到 31")
		}
		hour, minute, second, err := parseScheduleClock(config.Time)
		if err != nil {
			return taskScheduleDefinition{}, err
		}
		config.Time = formatScheduleClock(hour, minute, second)
		return normalizeCalendarSchedule(task, typeName, config, hour, minute, second, "*", fmt.Sprintf("%d", config.Day), "*", false)
	case ScheduleTypeYearly:
		var config yearlyScheduleConfig
		if err := decodeScheduleConfig(task.ScheduleConfig, &config); err != nil {
			return taskScheduleDefinition{}, fmt.Errorf("每年任务配置错误: %w", err)
		}
		if config.Month < 1 || config.Month > 12 {
			return taskScheduleDefinition{}, errors.New("每年任务的 month 必须是 1 到 12")
		}
		if config.Day < 1 || config.Day > daysInMonth(2000, time.Month(config.Month)) {
			return taskScheduleDefinition{}, errors.New("每年任务的 day 超出所选月份范围")
		}
		hour, minute, second, err := parseScheduleClock(config.Time)
		if err != nil {
			return taskScheduleDefinition{}, err
		}
		config.Time = formatScheduleClock(hour, minute, second)
		return normalizeCalendarSchedule(task, typeName, config, hour, minute, second, fmt.Sprintf("%d", config.Month), fmt.Sprintf("%d", config.Day), "*", false)
	case ScheduleTypeOnce:
		var config onceScheduleConfig
		if err := decodeScheduleConfig(task.ScheduleConfig, &config); err != nil {
			return taskScheduleDefinition{}, fmt.Errorf("一次性任务配置错误: %w", err)
		}
		at, err := parseScheduleDateTime(config.At)
		if err != nil {
			return taskScheduleDefinition{}, err
		}
		if !at.After(time.Now()) {
			return taskScheduleDefinition{}, errors.New("一次性任务的执行时间必须晚于当前时间")
		}
		// 将带时区输入统一换算成本机调度时区，保证重启恢复时不会发生时间漂移。
		at = at.In(time.Local)
		config.At = at.Format("2006-01-02 15:04:05")
		configJSON, err := json.Marshal(config)
		if err != nil {
			return taskScheduleDefinition{}, fmt.Errorf("一次性任务配置编码失败: %w", err)
		}
		task.Spec, task.ScheduleConfig = config.At, string(configJSON)
		return taskScheduleDefinition{
			Definition: gocron.OneTimeJob(gocron.OneTimeJobStartDateTime(at)),
			Spec:       task.Spec,
			Type:       typeName,
			Config:     task.ScheduleConfig,
			OneTime:    true,
		}, nil
	default:
		return taskScheduleDefinition{}, fmt.Errorf("不支持的调度方式: %s", typeName)
	}
}

// dailySchedulePeriod 将每日顺延分钟转换为 24 小时加顺延的固定计划间隔。
func dailySchedulePeriod(delayMinutes int64) (time.Duration, error) {
	if delayMinutes < 0 {
		return 0, errors.New("每日任务的 delay_minutes 不能小于 0")
	}
	minute := int64(time.Minute)
	base := int64(24 * time.Hour)
	if delayMinutes > (math.MaxInt64-base)/minute {
		return 0, errors.New("每日任务顺延分钟过大，请缩小顺延时间")
	}
	return time.Duration(base + delayMinutes*minute), nil
}

// normalizeDailyNextAt 计算每日任务的首次计划点，并把过期计划推进到最近未来时间。
func normalizeDailyNextAt(value string, hour, minute, second int, period time.Duration, now time.Time) (time.Time, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		localNow := now.In(time.Local)
		next := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), hour, minute, second, 0, time.Local)
		if !next.After(localNow) {
			next = next.AddDate(0, 0, 1)
		}
		return next, nil
	}
	next, err := parseScheduleDateTime(trimmed)
	if err != nil {
		return time.Time{}, fmt.Errorf("每日任务 next_at 无效: %w", err)
	}
	next = next.In(time.Local).Truncate(time.Second)
	if period <= 0 {
		return time.Time{}, errors.New("每日任务计划间隔必须大于 0")
	}
	localNow := now.In(time.Local)
	if next.After(localNow) {
		return next, nil
	}
	// 直接计算需要跳过的轮数，避免长期停机后逐轮追赶。
	cycles := localNow.Sub(next)/period + 1
	if cycles <= 0 || int64(cycles) > math.MaxInt64/int64(period) {
		return time.Time{}, errors.New("每日任务 next_at 推进次数过大")
	}
	return next.Add(time.Duration(cycles) * period), nil
}

// formatDailySchedulePeriod 生成列表和数据库中可读的固定间隔表达式。
func formatDailySchedulePeriod(period time.Duration) string {
	hours := int64(period / time.Hour)
	minutes := int64((period % time.Hour) / time.Minute)
	seconds := int64((period % time.Minute) / time.Second)
	parts := make([]string, 0, 3)
	if hours > 0 {
		parts = append(parts, fmt.Sprintf("%dh", hours))
	}
	if minutes > 0 {
		parts = append(parts, fmt.Sprintf("%dm", minutes))
	}
	if seconds > 0 {
		parts = append(parts, fmt.Sprintf("%ds", seconds))
	}
	if len(parts) == 0 {
		return "0s"
	}
	return strings.Join(parts, "")
}

// mergeDailyScheduleState 在编辑每日任务时保留未改变调度配置的累计 next_at。
func mergeDailyScheduleState(req *models.TaskCron, persisted models.TaskCron) error {
	if req == nil || !strings.EqualFold(strings.TrimSpace(req.ScheduleType), ScheduleTypeDaily) {
		return nil
	}
	var incoming dailyScheduleConfig
	if err := decodeScheduleConfig(req.ScheduleConfig, &incoming); err != nil {
		return fmt.Errorf("每日任务配置错误: %w", err)
	}
	var previous dailyScheduleConfig
	previousValid := strings.EqualFold(strings.TrimSpace(persisted.ScheduleType), ScheduleTypeDaily) && decodeScheduleConfig(persisted.ScheduleConfig, &previous) == nil
	incomingHour, incomingMinute, incomingSecond, incomingErr := parseScheduleClock(incoming.Time)
	previousHour, previousMinute, previousSecond, previousErr := parseScheduleClock(previous.Time)
	unchanged := previousValid && incomingErr == nil && previousErr == nil &&
		incomingHour == previousHour && incomingMinute == previousMinute && incomingSecond == previousSecond &&
		incoming.DelayMinutes == previous.DelayMinutes
	if unchanged {
		incoming.NextAt = previous.NextAt
	} else {
		// 修改每日时间或顺延分钟后从新配置重新计算，不沿用旧的累计进度。
		incoming.NextAt = ""
	}
	configJSON, err := json.Marshal(incoming)
	if err != nil {
		return fmt.Errorf("每日任务配置编码失败: %w", err)
	}
	req.ScheduleConfig = string(configJSON)
	return nil
}

// normalizeCalendarSchedule 将日历配置转换为六段 Cron，并持久化规范化配置。
func normalizeCalendarSchedule(task *models.TaskCron, typeName string, config any, hour, minute, second int, month, day, weekday string, oneTime bool) (taskScheduleDefinition, error) {
	configJSON, err := json.Marshal(config)
	if err != nil {
		return taskScheduleDefinition{}, fmt.Errorf("日历任务配置编码失败: %w", err)
	}
	spec := fmt.Sprintf("%d %d %d %s %s %s", second, minute, hour, day, month, weekday)
	task.Spec, task.ScheduleConfig = spec, string(configJSON)
	return taskScheduleDefinition{Definition: gocron.CronJob(spec, true), Spec: spec, Type: typeName, Config: task.ScheduleConfig, OneTime: oneTime}, nil
}

// decodeScheduleConfig 将前端传入的 JSON 配置解析为指定结构，并拒绝空配置。
func decodeScheduleConfig(value string, target any) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return errors.New("配置不能为空")
	}
	if err := json.Unmarshal([]byte(trimmed), target); err != nil {
		return fmt.Errorf("JSON 格式无效: %w", err)
	}
	return nil
}

// intervalDuration 将固定间隔单位转换为 gocron 使用的 time.Duration。
func intervalDuration(config intervalScheduleConfig) (time.Duration, string, string, error) {
	if config.Value <= 0 {
		return 0, "", "", errors.New("固定间隔数值必须大于 0")
	}
	// 先确定单位，再校验乘法上限，防止超大间隔溢出成负数或错误的短周期。
	var multiplier time.Duration
	var suffix, unit string
	switch strings.ToLower(strings.TrimSpace(config.Unit)) {
	case "second", "seconds", "秒":
		multiplier, suffix, unit = time.Second, "s", "second"
	case "minute", "minutes", "分钟":
		multiplier, suffix, unit = time.Minute, "m", "minute"
	case "hour", "hours", "小时":
		multiplier, suffix, unit = time.Hour, "h", "hour"
	case "day", "days", "天":
		multiplier, suffix, unit = 24*time.Hour, "d", "day"
	default:
		return 0, "", "", errors.New("固定间隔单位必须是 second、minute、hour 或 day")
	}
	if int64(config.Value) > math.MaxInt64/int64(multiplier) {
		return 0, "", "", errors.New("固定间隔数值过大，请缩小间隔")
	}
	return time.Duration(config.Value) * multiplier, suffix, unit, nil
}

// nextIntervalStart 从已校验的整秒起点计算严格晚于当前时间的下一轮，错过的轮次不补跑。
func nextIntervalStart(start time.Time, duration time.Duration, now time.Time) time.Time {
	if start.After(now) {
		return start
	}
	// 使用秒数取余直接跳过历史轮次，避免秒级任务逐轮追赶或 time.Duration 跨世纪溢出。
	seconds := int64(duration / time.Second)
	remaining := seconds - (now.Unix()-start.Unix())%seconds
	return time.Unix(now.Unix()+remaining, 0).In(start.Location())
}

// parseScheduleClock 支持前端的 HH:mm 和完整 HH:mm:ss 格式，并限制时分秒范围。
func parseScheduleClock(value string) (int, int, int, error) {
	trimmed := strings.TrimSpace(value)
	for _, layout := range []string{"15:04", "15:04:05"} {
		if parsed, err := time.Parse(layout, trimmed); err == nil {
			return parsed.Hour(), parsed.Minute(), parsed.Second(), nil
		}
	}
	return 0, 0, 0, errors.New("执行时间必须是 HH:mm 或 HH:mm:ss")
}

// formatScheduleClock 将时间统一写成便于编辑和比较的 HH:mm:ss 字符串。
func formatScheduleClock(hour, minute, second int) string {
	return fmt.Sprintf("%02d:%02d:%02d", hour, minute, second)
}

// parseScheduleDateTime 使用本机时区解析一次性执行时间或固定间隔的首次执行时间。
func parseScheduleDateTime(value string) (time.Time, error) {
	trimmed := strings.TrimSpace(value)
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04", time.RFC3339} {
		if layout == time.RFC3339 {
			if parsed, err := time.Parse(layout, trimmed); err == nil {
				return parsed, nil
			}
			continue
		}
		if parsed, err := time.ParseInLocation(layout, trimmed, time.Local); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, errors.New("日期时间必须是 YYYY-MM-DD HH:mm[:ss]")
}

// weekdayCronName 将前端的 ISO 星期值转换为 Cron 星期名称，避免不同实现的数字歧义。
func weekdayCronName(weekday int) string {
	return []string{"MON", "TUE", "WED", "THU", "FRI", "SAT", "SUN"}[weekday-1]
}

// daysInMonth 返回指定年份月份的天数，用于校验每年任务日期。
func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.Local).Day()
}
