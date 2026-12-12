package genshinservice

import (
	"time"

	"github.com/gin-gonic/gin"
)

// TaskResponse 定义前端任务协议，将引擎阶段映射为稳定的界面状态。
type TaskResponse struct {
	RecoveryRequired bool   `json:"recoveryRequired"`
	ID               string `json:"id,omitempty"`
	// 来源随运行身份返回，标识值班表任务或手动更新。
	Source          string     `json:"source,omitempty"`
	State           string     `json:"state"`
	Running         bool       `json:"running"`
	Phase           string     `json:"phase,omitempty"`
	Progress        float64    `json:"progress"`
	Message         string     `json:"message,omitempty"`
	Error           string     `json:"error,omitempty"`
	InstallPath     string     `json:"installPath,omitempty"`
	CurrentVersion  string     `json:"currentVersion,omitempty"`
	TargetVersion   string     `json:"targetVersion,omitempty"`
	CurrentFile     string     `json:"currentFile,omitempty"`
	DownloadedBytes int64      `json:"downloadedBytes"`
	TotalBytes      int64      `json:"totalBytes"`
	StartedAt       time.Time  `json:"startedAt,omitempty"`
	FinishedAt      *time.Time `json:"finishedAt,omitempty"`
}

func taskResponse(task Task) TaskResponse {
	running := task.Status == "pending" || task.Status == "running"
	state := task.Status
	if running {
		switch task.Stage {
		case "checking":
			state = "checking"
		case "downloading":
			state = "downloading"
		case "verifying":
			state = "verifying"
		case "committing", "completed":
			state = "installing"
		default:
			state = "preparing"
		}
	}
	return TaskResponse{RecoveryRequired: task.RecoveryRequired, ID: task.ID, Source: task.Source, State: state, Running: running, Phase: task.Stage,
		Progress: task.Progress.Progress, Message: task.Message, Error: task.Error,
		InstallPath: task.Request.GameDir, CurrentVersion: task.Request.currentVersion, TargetVersion: task.TargetVersion,
		CurrentFile: task.CurrentFile, DownloadedBytes: task.DownloadedBytes, TotalBytes: task.DownloadBytes,
		StartedAt: task.StartedAt, FinishedAt: task.FinishedAt}
}

func respondTask(c *gin.Context, code int, task Task) {
	c.JSON(code, gin.H{"status": "success", "data": taskResponse(task)})
}

type CheckResponse struct {
	RecoveryRequired bool     `json:"recoveryRequired"`
	InstallPath      string   `json:"installPath"`
	CurrentVersion   string   `json:"currentVersion"`
	TargetVersion    string   `json:"targetVersion"`
	Region           string   `json:"region"`
	AudioLanguages   []string `json:"audioLanguages"`
	EngineReady      bool     `json:"engineReady"`
	CanUpdate        bool     `json:"canUpdate"`
	DownloadBytes    int64    `json:"downloadBytes"`
	RequiredBytes    int64    `json:"requiredBytes"`
	Message          string   `json:"message"`
}
