package AbgiBot

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// GenshinUpdateStatus 保存机器人展示原神更新任务所需的状态快照。
type GenshinUpdateStatus struct {
	ID              string
	Action          string
	Status          string
	TargetVersion   string
	Stage           string
	Message         string
	Progress        float64
	CurrentFile     string
	DownloadedBytes int64
	DownloadBytes   int64
	CompletedFiles  int
	TotalFiles      int
	Error           string
	StartedAt       time.Time
	FinishedAt      *time.Time
}

// genshinUpdateHandlers 的读写通过互斥锁保护，允许初始化注册与机器人并发调用。
var genshinUpdateHandlers struct {
	sync.RWMutex
	startUpdate  func() (GenshinUpdateStatus, error)
	startPreload func() (GenshinUpdateStatus, error)
	getStatus    func() GenshinUpdateStatus
}

// RegisterGenshinUpdateHandlers 注册原神任务操作和状态查询入口。
func RegisterGenshinUpdateHandlers(startUpdate func() (GenshinUpdateStatus, error), startPreload func() (GenshinUpdateStatus, error), getStatus func() GenshinUpdateStatus) {
	genshinUpdateHandlers.Lock()
	defer genshinUpdateHandlers.Unlock()
	genshinUpdateHandlers.startUpdate = startUpdate
	genshinUpdateHandlers.startPreload = startPreload
	genshinUpdateHandlers.getStatus = getStatus
}

// startGenshinUpdateTask 按已注册的启动入口异步受理任务，不等待任务完成。
func startGenshinUpdateTask(preload bool) string {
	genshinUpdateHandlers.RLock()
	starter := genshinUpdateHandlers.startUpdate
	name := "更新原神"
	if preload {
		starter = genshinUpdateHandlers.startPreload
		name = "预下载原神"
	}
	genshinUpdateHandlers.RUnlock()
	if starter == nil {
		return name + "失败：原神更新服务尚未初始化"
	}
	status, err := starter()
	if err != nil {
		return fmt.Sprintf("%s失败：%v", name, err)
	}
	// 无任务编号表示前置检查已判断无需创建后台任务，直接展示提示。
	if status.ID == "" && status.Message != "" {
		return status.Message
	}
	message := "已开始" + name
	if status.ID != "" {
		message += "\n任务编号：" + status.ID
	}
	if status.TargetVersion != "" {
		message += "\n目标版本：" + status.TargetVersion
	}
	return message
}

// formatGenshinBytes 将字节数格式化为便于阅读的单位。
func formatGenshinBytes(size int64) string {
	if size < 0 {
		size = 0
	}
	value := float64(size)
	for _, unit := range []string{"B", "KB", "MB", "GB", "TB"} {
		if value < 1024 || unit == "TB" {
			if unit == "B" {
				return fmt.Sprintf("%d %s", size, unit)
			}
			return fmt.Sprintf("%.1f %s", value, unit)
		}
		value /= 1024
	}
	return "0 B"
}

// genshinActionName 将服务内部操作标记转换为用户可读名称。
func genshinActionName(action string) string {
	if action == "preload" {
		return "预下载"
	}
	return "正式更新"
}

// queryGenshinUpdateStatus 按服务端状态语义生成当前任务的中文进度摘要。
func queryGenshinUpdateStatus() string {
	genshinUpdateHandlers.RLock()
	getter := genshinUpdateHandlers.getStatus
	genshinUpdateHandlers.RUnlock()
	if getter == nil {
		return "查询原神更新进度失败：原神更新服务尚未初始化"
	}
	status := getter()
	if status.Status == "" || status.Status == "idle" {
		return "当前没有正在进行的原神更新或预下载任务"
	}
	var lines []string
	lines = append(lines, "操作类型："+genshinActionName(status.Action))
	if status.TargetVersion != "" {
		lines = append(lines, "目标版本："+status.TargetVersion)
	}
	switch status.Status {
	case "completed", "failed", "cancelled":
		result := map[string]string{"completed": "成功", "failed": "失败", "cancelled": "已取消"}[status.Status]
		lines = append(lines, "任务结果："+result)
		if status.Error != "" {
			lines = append(lines, "错误信息："+status.Error)
		}
		if status.FinishedAt != nil {
			lines = append(lines, "完成时间："+status.FinishedAt.Format("2006-01-02 15:04:05"))
		}
		return strings.Join(lines, "\n")
	}
	if status.Stage != "" {
		lines = append(lines, "阶段："+status.Stage)
	}
	// service.Progress 明确以 0 至 100 保存百分数。
	lines = append(lines, fmt.Sprintf("进度：%.1f%%", status.Progress))
	lines = append(lines, "已下载/总大小："+formatGenshinBytes(status.DownloadedBytes)+" / "+formatGenshinBytes(status.DownloadBytes))
	lines = append(lines, fmt.Sprintf("已完成/总文件数：%d / %d", status.CompletedFiles, status.TotalFiles))
	if status.Message != "" {
		lines = append(lines, "状态信息："+status.Message)
	}
	if status.CurrentFile != "" {
		lines = append(lines, "当前文件："+status.CurrentFile)
	}
	return strings.Join(lines, "\n")
}
