package macro

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	hook "github.com/robotn/gohook"
)

type Service struct {
	store    *Store
	recorder *Recorder
	player   Player
	version  string

	hotkeyMu sync.Mutex
	hotkey *recordHotkeyLease
	registerStartHotkey func(startHotkeySpec, func()) (func(), error)

	mu           sync.Mutex
	state        string
	cancel       context.CancelFunc
	startedAt    time.Time
	activeID     string
	activeName   string
	eventCount   int
	lastError    string
	stopHotkey   string
	panicHotkey  string
	recordResult <-chan recordResult
	recordDone   chan recordFinish
}

// recordFinish 是 StopRecord 等待录制 goroutine 落盘后的结果。
type recordFinish struct {
	Summary MacroSummary
	Err     error
}

// NewService 创建宏服务实例。root 是宏文件目录，version 会写入宏 manifest。
func NewService(root string, version string) *Service {
	return &Service{
		store:    NewStore(root),
		recorder: NewRecorder(),
		player:   RobotPlayer{},
		version:  strings.TrimSpace(version),
		state:    statusIdle,
		registerStartHotkey: newStartHotkey,
	}
}

// List 返回本地宏列表。
func (s *Service) List() ([]MacroSummary, error) {
	return s.store.List()
}

// Detail 返回宏详情，包含事件数据。
func (s *Service) Detail(id string) (MacroDetail, error) {
	return s.store.Detail(id)
}

// ResolveID 支持按宏 ID 或宏名称解析最终 ID。
func (s *Service) ResolveID(value string) (string, error) {
	return s.store.ResolveID(value)
}

// StartRecord 启动全局录制。宏服务内部保证同一时间只能录制或回放一个任务。
func (s *Service) StartRecord(req StartRecordRequest) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != statusIdle {
		return s.snapshotLocked(), errors.New("已有宏任务正在运行")
	}
	req.Name = trimMacroText(req.Name, maxMacroName)
	req.Description = trimMacroText(req.Description, maxDescription)
	req.StopHotkey = strings.TrimSpace(req.StopHotkey)
	if req.StopHotkey == "" {
		req.StopHotkey = DefaultStopHotkey
	}
	req.CoordinateMode = normalizeCoordinateMode(req.CoordinateMode)
	if req.CoordinateMode != CoordinateModeAbsolute {
		return s.snapshotLocked(), fmt.Errorf("不支持的坐标模式: %s", req.CoordinateMode)
	}
	if strings.TrimSpace(req.Name) == "" {
		return s.snapshotLocked(), errors.New("宏名称不能为空")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.state = statusRecording
	s.cancel = cancel
	s.startedAt = time.Now()
	s.activeName = req.Name
	s.activeID = ""
	s.eventCount = 0
	s.lastError = ""
	s.stopHotkey = req.StopHotkey
	s.panicHotkey = ""
	resultCh := s.recorder.Record(ctx, req, s.version, func(count int) {
		// 录制 goroutine 只上报计数；状态由 Service 串行维护，避免 UI 读到乱序值。
		s.mu.Lock()
		if s.state == statusRecording {
			s.eventCount = count
		}
		s.mu.Unlock()
	})
	done := make(chan recordFinish, 1)
	s.recordResult = resultCh
	s.recordDone = done
	go s.finishRecordWhenReady(resultCh, done)
	return s.snapshotLocked(), nil
}

// StopRecord 取消录制并等待 recorder 生成宏文件后返回保存结果。
func (s *Service) StopRecord() (MacroSummary, error) {
	s.mu.Lock()
	if s.state != statusRecording {
		s.mu.Unlock()
		return MacroSummary{}, errors.New("当前没有录制任务")
	}
	cancel := s.cancel
	done := s.recordDone
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	finish := <-done
	return finish.Summary, finish.Err
}

// Play 异步回放宏，适合前端页面点击回放后继续轮询状态。
func (s *Service) Play(id string, req PlayRequest) (Status, error) {
	status, _, err := s.startPlay(id, req)
	return status, err
}

// PlayAndWait 同步回放宏，适合日志编排和定时任务按顺序执行。
func (s *Service) PlayAndWait(id string, req PlayRequest) (Status, error) {
	status, done, err := s.startPlay(id, req)
	if err != nil {
		return status, err
	}
	playErr := <-done
	status = s.Status()
	if playErr != nil {
		return status, playErr
	}
	return status, nil
}

// startPlay 初始化回放状态并返回完成通道；实际执行在后台 goroutine 中完成。
func (s *Service) startPlay(id string, req PlayRequest) (Status, <-chan error, error) {
	m, err := s.store.Read(id)
	if err != nil {
		return Status{}, nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != statusIdle {
		return s.snapshotLocked(), nil, errors.New("已有宏任务正在运行")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.state = statusPlaying
	s.cancel = cancel
	s.startedAt = time.Now()
	s.activeID = m.Manifest.ID
	s.activeName = m.Manifest.Name
	s.eventCount = 0
	s.lastError = ""
	s.stopHotkey = ""
	s.panicHotkey = DefaultPanicKey + " / " + DefaultStopHotkey
	done := make(chan error, 1)

	go func() {
		var playErr error
		// 回放期间额外启动急停监听。该 watcher 自己保证 hook.End 只调用一次。
		stopPanicWatcher := startPanicWatcher(ctx, cancel)
		defer stopPanicWatcher()
		playErr = playMacroWithProgress(ctx, s.player, m, req, func(count int) {
			s.mu.Lock()
			if s.state == statusPlaying && s.activeID == m.Manifest.ID {
				s.eventCount = count
			}
			s.mu.Unlock()
		})
		s.mu.Lock()
		defer s.mu.Unlock()
		if playErr != nil && !errors.Is(playErr, context.Canceled) {
			s.lastError = playErr.Error()
		}
		s.state = statusIdle
		s.cancel = nil
		s.eventCount = m.Manifest.EventCount
		s.panicHotkey = ""
		// 先写回最终状态再通知等待方，避免 PlayAndWait 读到旧状态。
		done <- playErr
		close(done)
	}()

	return s.snapshotLocked(), done, nil
}

// Run 是日志编排/定时任务的统一入口，支持纯 ID/名称或 JSON 参数。
func (s *Service) Run(value string) (Status, error) {
	req, err := parseRunMacroRequest(value)
	if err != nil {
		return Status{}, err
	}
	identifier := strings.TrimSpace(req.ID)
	if identifier == "" {
		identifier = strings.TrimSpace(req.Name)
	}
	id, err := s.ResolveID(identifier)
	if err != nil {
		return Status{}, err
	}
	return s.PlayAndWait(id, PlayRequest{
		Speed:            req.Speed,
		ScaleCoordinates: req.ScaleCoordinates,
		FocusWindowTitle: req.FocusWindowTitle,
	})
}

// StopPlay 取消当前回放，最终状态由回放 goroutine 收尾。
func (s *Service) StopPlay() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != statusPlaying {
		return errors.New("当前没有回放任务")
	}
	if s.cancel != nil {
		s.cancel()
	}
	return nil
}

// parseRunMacroRequest 解析日志编排和定时任务参数。
// 普通字符串按宏 ID/名称处理，JSON 字符串可额外指定速度、坐标缩放和聚焦窗口。
func parseRunMacroRequest(value string) (RunMacroRequest, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return RunMacroRequest{}, errors.New("宏 ID 或名称不能为空")
	}
	if strings.HasPrefix(value, "{") {
		var req RunMacroRequest
		if err := json.Unmarshal([]byte(value), &req); err != nil {
			return RunMacroRequest{}, fmt.Errorf("宏参数 JSON 格式错误: %w", err)
		}
		if strings.TrimSpace(req.ID) == "" && strings.TrimSpace(req.Name) == "" {
			return RunMacroRequest{}, errors.New("宏参数必须包含 id 或 name")
		}
		return req, nil
	}
	return RunMacroRequest{ID: value}, nil
}

// Status 返回当前服务快照。
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

// Delete 删除宏；正在运行的宏不允许删除。
func (s *Service) Delete(id string) error {
	s.mu.Lock()
	if s.state != statusIdle && s.activeID == id {
		s.mu.Unlock()
		return errors.New("宏正在运行，不能删除")
	}
	s.mu.Unlock()
	return s.store.Delete(id)
}

// UpdateMetadata 修改宏名称和说明；运行中不允许修改。
func (s *Service) UpdateMetadata(id string, req UpdateMacroRequest) (MacroSummary, error) {
	s.mu.Lock()
	if s.state != statusIdle {
		s.mu.Unlock()
		return MacroSummary{}, errors.New("宏任务运行中，不能修改")
	}
	s.mu.Unlock()
	return s.store.UpdateMetadata(id, req)
}

// Export 将宏打包写入 writer。
func (s *Service) Export(id string, w io.Writer) error {
	return s.store.Export(id, w)
}

// Import 从已保存到本地的上传文件导入宏包。
func (s *Service) Import(uploadPath string) (MacroSummary, error) {
	return s.store.Import(uploadPath)
}

// PreviewPath 返回宏预览图路径。
func (s *Service) PreviewPath(id string) (string, error) {
	return s.store.PreviewPath(id)
}

// PackageFileName 生成导出宏包文件名。
func (s *Service) PackageFileName(id string) (string, error) {
	manifest, err := s.store.ReadManifest(id)
	if err != nil {
		return "", err
	}
	name := sanitizeFileName(manifest.Name)
	if name == "" {
		name = manifest.ID
	}
	return name + packageExt, nil
}

// SaveUpload 将上传流保存到临时目录，并限制文件类型和体积。
func (s *Service) SaveUpload(reader io.Reader, filename string) (string, error) {
	if err := os.MkdirAll(filepath.Join("uploads", "macros"), 0o755); err != nil {
		return "", err
	}
	if !strings.HasSuffix(strings.ToLower(filename), packageExt) && !strings.HasSuffix(strings.ToLower(filename), ".zip") {
		return "", errors.New("只支持 .abgimacro.zip 宏包")
	}
	dst := filepath.Join("uploads", "macros", fmt.Sprintf("%d-%s", time.Now().UnixNano(), sanitizeFileName(filename)))
	file, err := os.Create(dst)
	if err != nil {
		return "", err
	}
	defer file.Close()
	limited := io.LimitReader(reader, 30*1024*1024+1)
	n, err := io.Copy(file, limited)
	if err != nil {
		return "", err
	}
	if n > 30*1024*1024 {
		_ = os.Remove(dst)
		return "", errors.New("宏包不能超过 30MB")
	}
	return dst, nil
}

// finishWithError 将录制失败统一收敛为 idle 状态并保留错误信息。
func (s *Service) finishWithError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = statusIdle
	s.cancel = nil
	s.recordResult = nil
	s.recordDone = nil
	s.lastError = err.Error()
	s.stopHotkey = ""
	s.panicHotkey = ""
}

// finishRecordWhenReady 等待 recorder 结果，校验并保存宏文件。
func (s *Service) finishRecordWhenReady(resultCh <-chan recordResult, done chan<- recordFinish) {
	result := <-resultCh
	if result.Err != nil {
		s.finishWithError(result.Err)
		done <- recordFinish{Err: result.Err}
		return
	}
	if err := s.store.Save(result.Macro, result.Preview); err != nil {
		s.finishWithError(err)
		done <- recordFinish{Err: err}
		return
	}
	summary := manifestToSummary(result.Macro.Manifest)
	if len(result.Preview) > 0 {
		summary.HasPreview = true
		summary.PreviewURL = "/api/macro/preview/" + result.Macro.Manifest.ID
	}
	s.mu.Lock()
	s.state = statusIdle
	s.cancel = nil
	s.recordResult = nil
	s.recordDone = nil
	s.activeID = result.Macro.Manifest.ID
	s.activeName = result.Macro.Manifest.Name
	s.eventCount = result.Macro.Manifest.EventCount
	s.stopHotkey = ""
	s.mu.Unlock()
	done <- recordFinish{Summary: summary}
}

// snapshotLocked 在已持有 s.mu 的前提下生成状态快照。
func (s *Service) snapshotLocked() Status {
	var started *time.Time
	elapsed := int64(0)
	var duration time.Duration
	if !s.startedAt.IsZero() && s.state != statusIdle {
		copyStarted := s.startedAt
		started = &copyStarted
		duration = time.Since(s.startedAt)
		elapsed = duration.Milliseconds()
	}
	return Status{
		State:        s.state,
		MacroID:      s.activeID,
		MacroName:    s.activeName,
		EventCount:   s.eventCount,
		StartedAt:    started,
		ElapsedMs:    elapsed,
		LastError:    s.lastError,
		StopHotkey:   s.stopHotkey,
		PanicHotkey:  s.panicHotkey,
		DurationText: duration.Round(time.Millisecond).String(),
		Duration:     duration,
	}
}

// sanitizeFileName 清理导出文件名，避免非法路径字符进入下载文件名。
func sanitizeFileName(value string) string {
	value = strings.TrimSpace(value)
	replacer := strings.NewReplacer("\\", "_", "/", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	value = replacer.Replace(value)
	value = strings.Trim(value, ". ")
	if len([]rune(value)) > 80 {
		value = string([]rune(value)[:80])
	}
	if value == "" {
		return "macro"
	}
	return value
}

// startPanicWatcher 监听回放急停键。返回的 stop 函数是幂等的，防止 gohook.End 重复调用。
func startPanicWatcher(ctx context.Context, cancel context.CancelFunc) func() {
	watcherCtx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	var stopOnce sync.Once
	go func() {
		defer close(done)
		evChan := panicHookStart()
		defer panicHookEnd()
		pressed := make(map[string]bool)
		panicHotkey := parseHotkey(DefaultStopHotkey)
		for {
			select {
			case <-ctx.Done():
				return
			case <-watcherCtx.Done():
				return
			case ev, ok := <-evChan:
				if !ok {
					return
				}
				key := hookKeyName(ev.Keycode, ev.Rawcode, ev.Keychar)
				if key == "" {
					continue
				}
				key = mapRobotKeyAlias(key)
				switch ev.Kind {
				case hook.KeyDown, hook.KeyHold:
					pressed[key] = true
					if key == DefaultPanicKey || pressedMatches(pressed, panicHotkey) {
						cancel()
						return
					}
				case hook.KeyUp:
					delete(pressed, key)
				}
			}
		}
	}()
	return func() {
		stopOnce.Do(func() {
			stop()
			select {
			case <-done:
			case <-time.After(500 * time.Millisecond):
			}
		})
	}
}
