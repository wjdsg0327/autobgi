package genshinservice

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"auto-bgi/genshin/maintenance"
)

var ErrBusy = errors.New("原神更新任务正在运行")
var ErrNoTask = errors.New("没有正在运行的原神更新任务")

// 操作和来源由服务端启动入口固定，值班表只执行正式更新。
const (
	ActionUpdate  = "update"
	ActionPreload = "preload"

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
	Action           string `json:"action,omitempty"`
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
	// 启动锁跨越让位等待，状态锁仍可供进度、取消和收尾使用。
	startMu   sync.Mutex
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
	task, _, err := s.start(req, SourceManual, ActionUpdate)
	return task, err
}

// StartPreload 是唯一允许启动后台预下载的入口。
func (s *Service) StartPreload(req Request) (Task, error) {
	task, _, err := s.start(req, SourceManual, ActionPreload)
	return task, err
}

// StartRun 返回绑定本次 runID 的手动运行句柄，后续任务不能覆盖它的结果。
func (s *Service) StartRun(req Request) (*Run, error) {
	_, run, err := s.start(req, SourceManual, ActionUpdate)
	return run, err
}

// StartPreloadRun 返回绑定本次预下载 runID 的运行句柄。
func (s *Service) StartPreloadRun(req Request) (*Run, error) {
	_, run, err := s.start(req, SourceManual, ActionPreload)
	return run, err
}

// StartScheduledRun 复用相同引擎和互斥保护，仅标记值班表来源供界面自动展示。
func (s *Service) StartScheduledRun(req Request) (*Run, error) {
	_, run, err := s.start(req, SourceSchedule, ActionUpdate)
	return run, err
}

// start 由入口固定操作，值班表和手动更新都优先于预下载。
func (s *Service) start(req Request, source, action string) (Task, *Run, error) {
	if req.GameDir == "" && req.GameExe == "" {
		return Task{}, nil, errors.New("未配置原神安装目录")
	}
	req.Action = action
	if action == ActionPreload {
		if !s.startMu.TryLock() {
			return Task{}, nil, ErrBusy
		}
	} else {
		s.startMu.Lock()
	}
	defer s.startMu.Unlock()
	s.mu.Lock()
	if s.cancel != nil {
		if action != ActionUpdate || s.task.Action != ActionPreload {
			s.mu.Unlock()
			return Task{}, nil, ErrBusy
		}
		// 仅发送协作取消，等待助手退出、资源锁释放和旧任务终态写入。
		done := s.done
		s.cancel()
		s.task.Message = "正在取消预下载，等待正式更新"
		s.mu.Unlock()
		<-done
		s.mu.Lock()
	}
	defer s.mu.Unlock()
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
	req.Action = action
	req.nativeProgress = source == SourceSchedule && action == ActionUpdate
	// 待恢复时只接受正式更新，预下载不进入维护模式。
	var recovery bool
	if guard, ok := s.engine.(interface{ RecoveryRequired(Request) bool }); ok {
		recovery = guard.RecoveryRequired(req)
		maintenance.TrackRecovery(req.GameDir, func() bool { return guard.RecoveryRequired(req) })
	}
	var release func()
	message := "正在准备更新"
	if action == ActionPreload {
		if recovery {
			return Task{}, nil, maintenance.ErrRecoveryRequired
		}
		message = "正在准备预下载"
	} else {
		var err error
		release, err = maintenance.Begin()
		if err != nil {
			return Task{}, nil, err
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.done = make(chan struct{})
	s.sequence++
	s.task = Task{ID: fmt.Sprintf("%d-%d", time.Now().UnixNano(), s.sequence), Source: source, Action: action,
		Status: "pending", Request: req, StartedAt: time.Now(), RecoveryRequired: recovery,
		Progress: Progress{Stage: "preparing", Message: message}}
	task := s.task
	// 句柄独占完成通道和终态快照，不依赖可被下次启动替换的 Status。
	run := &Run{ID: task.ID, done: s.done}
	go s.run(ctx, req, release, run)
	return task, run, nil
}

func (s *Service) run(ctx context.Context, req Request, release func(), run *Run) {
	// 终态提示随本次运行固定，不依赖后续任务。
	operation := "更新"
	if req.Action == ActionPreload {
		operation = "预下载"
	}
	var runErr error
	defer func() {
		if recovered := recover(); recovered != nil {
			runErr = fmt.Errorf("%s任务异常: %v", operation, recovered)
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
			s.task.Message = operation + "已取消"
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
			s.task.Message = "原神" + operation + "完成"
		}
		// 助手已标注预下载失败时避免重复添加前缀。
		if req.Action == ActionPreload && s.task.Status == "failed" && !strings.HasPrefix(s.task.Error, "原神预下载失败") {
			s.task.Message = "原神预下载失败: " + s.task.Error
		}
		// 只有正式更新持有维护锁。
		if release != nil {
			release()
		}
		s.cancel()
		s.cancel = nil
		// 先保存本次终态，再关闭通道；通道同步保证等待者读到完整结果。
		run.result = s.task
		close(run.done)
	}()
	// 预下载可与游戏和 BetterGI 并行，只有正式更新需要停止进程。
	report := func(p Progress) { s.report(run.ID, p) }
	if req.Action == ActionUpdate {
		report(Progress{Stage: "stopping", Message: "正在关闭当前会话的游戏与 BetterGI"})
		if s.processes != nil {
			if runErr = s.processes.Stop(ctx, req.GameDir); runErr != nil {
				return
			}
		}
	}
	if runErr = ctx.Err(); runErr != nil {
		return
	}
	runErr = s.engine.Run(ctx, req, report)
}

func (s *Service) report(id string, progress Progress) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// 丢弃迟到的回调和预下载不可能执行的阶段。
	if s.cancel == nil || s.task.ID != id {
		return
	}
	if s.task.Action == ActionPreload && (progress.Stage == "stopping" || progress.Stage == "committing" || progress.Stage == "installing") {
		return
	}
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
	return s.cancelTask(nil)
}

// 任务身份检查与取消共用状态锁，避免旧页面误取消已接管的正式更新。
func (s *Service) cancelTask(id *string) (Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel == nil {
		return s.task, ErrNoTask
	}
	if id != nil && *id != s.task.ID {
		return s.task, errors.New("运行任务已切换，请刷新任务状态")
	}
	s.cancel()
	if guard, ok := s.engine.(interface{ RecoveryRequired(Request) bool }); ok {
		s.task.RecoveryRequired = guard.RecoveryRequired(s.task.Request)
	}
	if s.task.Action == ActionPreload {
		s.task.Message = "正在取消预下载并等待文件操作结束"
	} else if s.task.Stage == "committing" {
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
