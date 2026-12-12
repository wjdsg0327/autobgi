package genshinservice

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"auto-bgi/genshin/maintenance"
)

var ErrBusy = errors.New("原神更新任务正在运行")
var ErrNoTask = errors.New("没有正在运行的原神更新任务")

// 更新来源仅由服务端启动入口设置，用于区分值班表原生窗口与手动更新。
const (
	SourceManual   = "manual"
	SourceSchedule = "schedule"
)

type Request struct {
	GameDir        string `json:"gameDir"`
	InstallPath    string `json:"installPath,omitempty"`
	GameExe        string `json:"gameExe,omitempty"`
	Region         string `json:"region,omitempty"`
	Action         string `json:"action,omitempty"`
	currentVersion string
	// 仅值班表入口启用原生窗口，不允许网页请求修改显示方式。
	nativeProgress bool
}

type Progress struct {
	TargetVersion   string  `json:"targetVersion,omitempty"`
	Stage           string  `json:"stage,omitempty"`
	Message         string  `json:"message,omitempty"`
	Progress        float64 `json:"progress"`
	CurrentFile     string  `json:"currentFile,omitempty"`
	DownloadedBytes int64   `json:"downloadedBytes"`
	DownloadBytes   int64   `json:"downloadBytes"`
	CompletedFiles  int     `json:"completedFiles"`
	TotalFiles      int     `json:"totalFiles"`
}

type Task struct {
	RecoveryRequired bool   `json:"recoveryRequired"`
	ID               string `json:"id,omitempty"`
	// 来源在创建时固定，轮询和终态快照都保留同一次运行的入口信息。
	Source string `json:"source,omitempty"`
	Status string `json:"status"`
	Progress
	Request    Request    `json:"request"`
	Error      string     `json:"error,omitempty"`
	StartedAt  time.Time  `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
}

// Engine is synchronous: returning means all writes and child processes have stopped.
// This is essential before releasing maintenance or accepting the next task.
type Engine interface {
	Run(context.Context, Request, func(Progress)) error
}

type Processes interface {
	Stop(context.Context, string) error
}

type Service struct {
	mu        sync.Mutex
	engine    Engine
	processes Processes
	task      Task
	cancel    context.CancelFunc
	done      chan struct{}
	sequence  uint64
}

func New(engine Engine, processes Processes) *Service {
	return &Service{engine: engine, processes: processes, task: Task{Status: "idle"}}
}

func (s *Service) Status() Task {
	s.mu.Lock()
	defer s.mu.Unlock()
	task := s.task
	if guard, ok := s.engine.(interface{ RecoveryRequired(Request) bool }); ok {
		task.RecoveryRequired = guard.RecoveryRequired(task.Request)
	}
	if task.FinishedAt != nil {
		finished := *task.FinishedAt
		task.FinishedAt = &finished
	}
	return task
}

// Start 保留手动接口协议，与定时任务使用同一启动路径。
func (s *Service) Start(req Request) (Task, error) {
	task, _, err := s.start(req, SourceManual)
	return task, err
}

// StartRun 返回绑定本次 runID 的手动运行句柄，后续任务不能覆盖它的结果。
func (s *Service) StartRun(req Request) (*Run, error) {
	_, run, err := s.start(req, SourceManual)
	return run, err
}

// StartScheduledRun 复用相同引擎和互斥保护，仅标记值班表来源供界面自动展示。
func (s *Service) StartScheduledRun(req Request) (*Run, error) {
	_, run, err := s.start(req, SourceSchedule)
	return run, err
}

// start 在同一把锁内建立任务、维护保护和运行句柄。
func (s *Service) start(req Request, source string) (Task, *Run, error) {
	if req.GameDir == "" && req.GameExe == "" {
		return Task{}, nil, errors.New("未配置原神安装目录")
	}
	if req.Action == "" {
		req.Action = "update"
	}
	if req.Action != "update" {
		return Task{}, nil, fmt.Errorf("不支持的更新操作: %s", req.Action)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return Task{}, nil, ErrBusy
	}
	if validator, ok := s.engine.(interface {
		Validate(Request) (Request, error)
	}); ok {
		validated, err := validator.Validate(req)
		if err != nil {
			return Task{}, nil, err
		}
		req = validated
	}
	// 原生进度只跟随值班表任务；首页手动更新保留原有交互。
	req.nativeProgress = source == SourceSchedule
	if guard, ok := s.engine.(interface{ RecoveryRequired(Request) bool }); ok {
		maintenance.TrackRecovery(req.GameDir, func() bool { return guard.RecoveryRequired(req) })
	}
	release, err := maintenance.Begin()
	if err != nil {
		return Task{}, nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.done = make(chan struct{})
	s.sequence++
	s.task = Task{ID: fmt.Sprintf("%d-%d", time.Now().UnixNano(), s.sequence), Source: source, Status: "pending", Request: req, StartedAt: time.Now(), Progress: Progress{Stage: "preparing", Message: "正在准备更新"}}
	if guard, ok := s.engine.(interface{ RecoveryRequired(Request) bool }); ok {
		s.task.RecoveryRequired = guard.RecoveryRequired(req)
	}
	task := s.task
	// 句柄独占完成通道和终态快照，不依赖可被下次启动替换的 Status。
	run := &Run{ID: task.ID, done: s.done}
	go s.run(ctx, req, release, run)
	return task, run, nil
}

func (s *Service) run(ctx context.Context, req Request, release func(), run *Run) {
	var runErr error
	defer func() {
		if recovered := recover(); recovered != nil {
			runErr = fmt.Errorf("更新任务异常: %v", recovered)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if guard, ok := s.engine.(interface{ RecoveryRequired(Request) bool }); ok {
			s.task.RecoveryRequired = guard.RecoveryRequired(req)
		}
		finished := time.Now()
		s.task.FinishedAt = &finished
		// 即使引擎在取消后正常返回，也不能把用户取消的运行用于自动关机。
		if runErr == nil {
			runErr = ctx.Err()
		}
		switch {
		case errors.Is(runErr, context.Canceled):
			s.task.Status = "cancelled"
			s.task.Message = "更新已取消"
		case runErr != nil:
			s.task.Status = "failed"
			s.task.Error = runErr.Error()
			s.task.Message = runErr.Error()
		case s.task.RecoveryRequired:
			s.task.Status = "failed"
			s.task.Error = maintenance.ErrRecoveryRequired.Error()
			s.task.Message = s.task.Error
		default:
			s.task.Status = "completed"
			s.task.Progress.Progress = 100
			s.task.Message = "原神更新完成"
		}
		// Finish process cleanup before allowing monitors and a subsequent update to resume.
		release()
		s.cancel()
		s.cancel = nil
		// 先保存本次终态，再关闭通道；通道同步保证等待者读到完整结果。
		run.result = s.task
		close(run.done)
	}()
	s.report(Progress{Stage: "stopping", Message: "正在关闭当前会话的游戏与 BetterGI"})
	if s.processes != nil {
		if runErr = s.processes.Stop(ctx, req.GameDir); runErr != nil {
			return
		}
	}
	if runErr = ctx.Err(); runErr != nil {
		return
	}
	runErr = s.engine.Run(ctx, req, s.report)
}

func (s *Service) report(progress Progress) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if progress.Progress < 0 {
		progress.Progress = 0
	}
	if progress.Progress > 100 {
		progress.Progress = 100
	}
	s.task.Status = "running"
	s.task.Progress = progress
}

// Cancel retains the busy/maintenance reservation until the engine actually exits.
func (s *Service) Cancel() (Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel == nil {
		return s.task, ErrNoTask
	}
	s.cancel()
	if guard, ok := s.engine.(interface{ RecoveryRequired(Request) bool }); ok {
		s.task.RecoveryRequired = guard.RecoveryRequired(s.task.Request)
	}
	if s.task.Stage == "committing" {
		s.task.Message = "提交已开始，正在等待一致提交完成"
	} else {
		s.task.Message = "正在取消更新并等待文件操作结束"
	}
	return s.task, nil
}

func (s *Service) Wait(ctx context.Context) error {
	s.mu.Lock()
	done := s.done
	s.mu.Unlock()
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
