package genshin

import (
	"context"
	"fmt"
	"strings"
	"time"

	genshinservice "auto-bgi/genshin/service"
)

// Runtime 将定时入口绑定到手动接口使用的服务和实时安装配置。
type Runtime struct {
	service  *genshinservice.Service
	defaults func() genshinservice.Request
	logf     func(format string, args ...any)
}

// Update 等待本次运行的不可变结果，拒绝将失败、取消或恢复未完成视为成功。
func (r *Runtime) Update(ctx context.Context) error {
	// 值班表运行在更新助手中直接显示原生进度，不依赖网页。
	req := r.defaults()
	if r.logf != nil {
		r.logf("原神值班表更新配置: gameDir=%q gameExe=%q region=%q", req.GameDir, req.GameExe, req.Region)
	}
	// 启动正式任务前执行只读预检，预检失败只记录日志，不阻断后续更新。
	check, checkErr := (genshinservice.GoEngine{}).Check(ctx, req)
	if r.logf != nil {
		if checkErr != nil {
			r.logf("原神值班表更新预检失败: error=%v recoveryRequired=%t", checkErr, check.RecoveryRequired)
		} else {
			r.logf("原神值班表更新预检: currentVersion=%q targetVersion=%q canUpdate=%t preDownloadAvailable=%t preDownloadVersion=%q recoveryRequired=%t", check.CurrentVersion, check.TargetVersion, check.CanUpdate, check.PreDownloadAvailable, check.PreDownloadVersion, check.RecoveryRequired)
		}
	}
	run, err := r.service.StartScheduledRun(req)
	if err != nil {
		if r.logf != nil {
			r.logf("原神值班表更新启动失败: runID=%q status=%q targetVersion=%q error=%v", "", r.service.Status().Status, r.service.Status().TargetVersion, err)
		}
		return err
	}
	started := r.service.Status()
	if r.logf != nil {
		r.logf("原神值班表更新已启动: runID=%q status=%q targetVersion=%q error=%q", run.ID, started.Status, started.TargetVersion, started.Error)
	}
	result, err := run.Wait(ctx)
	if err != nil {
		if r.logf != nil {
			waiting := r.service.Status()
			r.logf("原神值班表更新等待结束: runID=%q status=%q targetVersion=%q error=%v", run.ID, waiting.Status, waiting.TargetVersion, err)
		}
		return err
	}
	if r.logf != nil {
		r.logf("原神值班表更新运行结束: runID=%q status=%q targetVersion=%q error=%q", run.ID, result.Status, result.TargetVersion, result.Error)
	}
	if result.ID != run.ID || result.Status != "completed" || result.RecoveryRequired {
		return fmt.Errorf("原神更新未成功: runID=%s status=%s error=%s", run.ID, result.Status, result.Error)
	}
	return nil
}

// Preload 同步等待本次原神预下载运行结束。
func (r *Runtime) Preload(ctx context.Context) (string, error) {
	req := r.defaults()
	if r.logf != nil {
		r.logf("原神值班表预下载配置: gameDir=%q gameExe=%q region=%q", req.GameDir, req.GameExe, req.Region)
	}
	// 预下载前执行限时只读预检，避免无可用内容时启动任务。
	checkCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	check, checkErr := (genshinservice.GoEngine{}).Check(checkCtx, req)
	cancel()
	if r.logf != nil {
		if checkErr != nil {
			r.logf("原神值班表预下载预检失败: error=%v", checkErr)
		} else {
			r.logf("原神值班表预下载预检: available=%t completed=%t version=%q error=%q", check.PreDownloadAvailable, check.PreDownloadCompleted, check.PreDownloadVersion, check.PreDownloadError)
		}
	}
	if checkErr != nil {
		return "", fmt.Errorf("检查原神版本失败: %w", checkErr)
	}
	if check.PreDownloadError != "" {
		return "", fmt.Errorf("检查预下载失败: %s", check.PreDownloadError)
	}
	if !check.PreDownloadAvailable {
		return "当前没有可用的原神预下载", nil
	}
	if check.PreDownloadCompleted {
		return fmt.Sprintf("原神预下载（%s）已完成，无需重复下载", check.PreDownloadVersion), nil
	}
	run, err := r.service.StartPreloadRun(req)
	if err != nil {
		if r.logf != nil {
			r.logf("原神值班表预下载启动失败: error=%v", err)
		}
		return "", err
	}
	started := r.service.Status()
	if r.logf != nil {
		r.logf("原神值班表预下载已启动: runID=%q status=%q targetVersion=%q", run.ID, started.Status, started.TargetVersion)
	}
	result, err := run.Wait(ctx)
	if err != nil {
		if r.logf != nil {
			waiting := r.service.Status()
			r.logf("原神值班表预下载等待结束: runID=%q status=%q error=%v", run.ID, waiting.Status, err)
		}
		return "", err
	}
	if r.logf != nil {
		r.logf("原神值班表预下载运行结束: runID=%q status=%q targetVersion=%q error=%q", run.ID, result.Status, result.TargetVersion, result.Error)
	}
	if result.ID != run.ID || result.Status != "completed" {
		return "", fmt.Errorf("原神预下载未成功: runID=%s status=%s error=%s", run.ID, result.Status, result.Error)
	}
	if result.TargetVersion != "" {
		return fmt.Sprintf("预下载原神（%s）成功", result.TargetVersion), nil
	}
	return "预下载原神成功", nil
}

// StartUpdate 异步启动原神更新，不弹出原生进度窗口。
func (r *Runtime) StartUpdate() (genshinservice.Task, error) {
	// 正式更新运行中时拒绝重复请求；运行中的预下载由 Start 负责抢占。
	current := r.service.Status()
	if (current.Status == "pending" || current.Status == "running") && current.Action != genshinservice.ActionPreload {
		return genshinservice.Task{}, genshinservice.ErrBusy
	}
	req := r.defaults()
	if r.logf != nil {
		r.logf("原神异步更新配置: gameDir=%q gameExe=%q region=%q", req.GameDir, req.GameExe, req.Region)
	}
	// 更新前用限时只读预检判断是否确有更新或恢复任务。
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	check, checkErr := (genshinservice.GoEngine{}).Check(ctx, req)
	cancel()
	if r.logf != nil {
		if checkErr != nil {
			r.logf("原神异步更新预检失败: error=%v", checkErr)
		} else {
			r.logf("原神异步更新预检: currentVersion=%q targetVersion=%q canUpdate=%t recoveryRequired=%t", check.CurrentVersion, check.TargetVersion, check.CanUpdate, check.RecoveryRequired)
		}
	}
	if checkErr != nil {
		return genshinservice.Task{}, fmt.Errorf("检查原神版本失败: %w", checkErr)
	}
	if !check.CanUpdate && !check.RecoveryRequired {
		version := check.CurrentVersion
		if version == "" {
			version = check.TargetVersion
		}
		return genshinservice.Task{Progress: genshinservice.Progress{TargetVersion: check.TargetVersion, Message: fmt.Sprintf("当前原神已是最新版本（%s），无需更新", version)}}, nil
	}
	task, err := r.service.Start(req)
	if r.logf != nil {
		if err != nil {
			r.logf("原神异步更新启动失败: status=%q targetVersion=%q error=%v", task.Status, task.TargetVersion, err)
		} else {
			r.logf("原神异步更新已启动: taskID=%q status=%q targetVersion=%q", task.ID, task.Status, task.TargetVersion)
		}
	}
	return task, err
}

// StartPreload 异步启动原神预下载。
func (r *Runtime) StartPreload() (genshinservice.Task, error) {
	// 预下载不能与其他活动任务并发启动。
	current := r.service.Status()
	if current.Status != "idle" && current.Status != "completed" && current.Status != "failed" && current.Status != "cancelled" {
		return genshinservice.Task{}, genshinservice.ErrBusy
	}
	req := r.defaults()
	if r.logf != nil {
		r.logf("原神预下载配置: gameDir=%q gameExe=%q region=%q", req.GameDir, req.GameExe, req.Region)
	}
	// 预下载前进行限时只读预检，避免无可用内容时启动任务。
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	check, checkErr := (genshinservice.GoEngine{}).Check(ctx, req)
	cancel()
	if r.logf != nil {
		if checkErr != nil {
			r.logf("原神预下载预检失败: error=%v", checkErr)
		} else {
			r.logf("原神预下载预检: available=%t completed=%t version=%q error=%q", check.PreDownloadAvailable, check.PreDownloadCompleted, check.PreDownloadVersion, check.PreDownloadError)
		}
	}
	if checkErr != nil {
		return genshinservice.Task{}, fmt.Errorf("检查原神版本失败: %w", checkErr)
	}
	if check.PreDownloadError != "" {
		return genshinservice.Task{}, fmt.Errorf("检查预下载失败: %s", check.PreDownloadError)
	}
	if !check.PreDownloadAvailable {
		return genshinservice.Task{Progress: genshinservice.Progress{Message: "当前没有可用的原神预下载"}}, nil
	}
	if check.PreDownloadCompleted {
		ver := check.PreDownloadVersion
		return genshinservice.Task{Progress: genshinservice.Progress{TargetVersion: ver, Message: fmt.Sprintf("原神预下载（%s）已完成，无需重复下载", ver)}}, nil
	}
	task, err := r.service.StartPreload(req)
	if r.logf != nil {
		if err != nil {
			r.logf("原神预下载启动失败: status=%q targetVersion=%q error=%v", task.Status, task.TargetVersion, err)
		} else {
			r.logf("原神预下载已启动: taskID=%q status=%q targetVersion=%q", task.ID, task.Status, task.TargetVersion)
		}
	}
	return task, err
}

// TaskStatus 返回当前原神更新任务状态。
func (r *Runtime) TaskStatus() genshinservice.Task {
	return r.service.Status()
}

// VersionUpdateParam 表示四种规范参数，更新与关机均须显式启用。
type VersionUpdateParam struct {
	Date     time.Time
	Update   bool
	Shutdown bool
}

// ParseVersionUpdateParam 完整消费参数，拒绝多余、乱序及重复字段。
func ParseVersionUpdateParam(data string, location *time.Location) (VersionUpdateParam, error) {
	fields := strings.Fields(data)
	if len(fields) < 1 || len(fields) > 3 {
		return VersionUpdateParam{}, fmt.Errorf("参数格式应为 YYYY-MM-DD [更新] [关机]")
	}
	date, err := time.ParseInLocation("2006-01-02", fields[0], location)
	if err != nil {
		return VersionUpdateParam{}, fmt.Errorf("解析版本更新时间失败: %w", err)
	}
	// 与日期控件保持一致，只允许真实年份及完整的年月日格式。
	if date.Year() < 1 || date.Format("2006-01-02") != fields[0] {
		return VersionUpdateParam{}, fmt.Errorf("版本更新日期必须是有效的 YYYY-MM-DD")
	}
	param := VersionUpdateParam{Date: date}
	switch strings.ToLower(strings.Join(fields[1:], " ")) {
	case "":
	case "不关机", "否", "false", "0", "no", "n":
		// 保留旧任务的布尔写法，格式化后统一为四种规范模式。
	case "关机", "是", "true", "1", "yes", "y":
		param.Shutdown = true
	case "更新":
		param.Update = true
	case "更新 关机":
		param.Update, param.Shutdown = true, true
	default:
		return VersionUpdateParam{}, fmt.Errorf("参数仅支持：日期、日期 关机、日期 更新、日期 更新 关机")
	}
	return param, nil
}

// FormatVersionUpdateParam 在日期顺延时保留更新与关机选项。
func FormatVersionUpdateParam(param VersionUpdateParam) string {
	data := param.Date.Format("2006-01-02")
	if param.Update {
		data += " 更新"
	}
	if param.Shutdown {
		data += " 关机"
	}
	return data
}
