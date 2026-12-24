//go:build windows

package SessionActions

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
)

const (
	// InteractiveLaunchTaskFolder 是普通 RDP 会话任务使用的计划任务目录。
	InteractiveLaunchTaskFolder = `\ABGI\InteractiveLaunch`
	// ChildSessionTaskFolder 是桌面分身任务使用的独立计划任务目录。
	ChildSessionTaskFolder    = `\ABGI\ChildSession`
	taskActionExec            = 0
	taskCreate                = 2
	taskLogonInteractiveToken = 3
	taskRunLevelLUA           = 0
	taskRunLevelHighest       = 1
	taskInstancesIgnoreNew    = 2
	taskRunUseSessionID       = 0x4
	taskRunUserSID            = 0x8
	taskRunFlags              = taskRunUseSessionID | taskRunUserSID
	taskEnumHidden            = 1
	taskStateDisabled         = 1
	taskStateQueued           = 2
	taskStateReady            = 3
	taskStateRunning          = 4
	launchConfirmationTimeout = 10 * time.Second
	launchCleanupTimeout      = 5 * time.Second
	launchPollInterval        = 100 * time.Millisecond
	launchMaxAttempts         = 2
	taskDescriptionPrefix     = "ABGI Session Action;created="
)

var (
	ErrSchedulerUnavailable = errors.New("task scheduler is unavailable")
	ErrSchedulerClosed      = errors.New("task scheduler adapter is closed")
	// ErrSchedulerRequestNotSubmitted means the request never crossed the
	// Task Scheduler STA worker boundary, so no COM side effect is possible.
	ErrSchedulerRequestNotSubmitted = errors.New("task scheduler request was not submitted")
	ErrLaunchFailed                 = errors.New("scheduled task launch failed")
	ErrTaskRunning                  = errors.New("scheduled task could not be confirmed idle")
	errAutomationObjectMissing      = errors.New("COM method returned no automation object")
)

const (
	hresultFileNotFound     = uint32(0x80070002)
	hresultPathNotFound     = uint32(0x80070003)
	hresultAccessDenied     = uint32(0x80070005)
	hresultInvalidArg       = uint32(0x80070057)
	hresultAlreadyExists    = uint32(0x800700b7) // 同名任务已存在时，预检不能删除此前的注册项。
	hresultLogonFailure     = uint32(0x8007052e)
	schedETaskNotReady      = uint32(0x8004130a)
	schedETaskNotRunning    = uint32(0x8004130b)
	schedEAccountInfoNotSet = uint32(0x8004130f)
	schedEUserNotLoggedOn   = uint32(0x80041320)
	schedETaskAttempted     = uint32(0x80041324)
	schedETaskDisabled      = uint32(0x80041326)
	schedEStartOnDemand     = uint32(0x80041328)
	schedSTaskHasNotRun     = uint32(0x00041303)
)

type sessionVerifier func(context.Context, uint32, string) (SessionInfo, error)

type schedulerRequest struct {
	operation func(*ole.IDispatch) (any, error)
	response  chan schedulerResponse
}

type schedulerResponse struct {
	value any
	err   error
}

// taskSchedulerConfig 保存某一类会话任务的目录、运行级别和会话校验器。
// 配置在构造调度器后保持不变，避免两个目录的任务相互访问。
type taskSchedulerConfig struct {
	folderPath           string
	pathPrefix           string
	runLevel             int
	verifySession        sessionVerifier
	stopRunningOnCleanup bool
}

// defaultTaskSchedulerConfig 保持既有 RDP 调度器的目录、低权限和会话选择规则。
func defaultTaskSchedulerConfig() taskSchedulerConfig {
	return taskSchedulerConfig{
		folderPath:           InteractiveLaunchTaskFolder,
		pathPrefix:           InteractiveLaunchTaskFolder + `\`,
		runLevel:             taskRunLevelLUA,
		verifySession:        ValidateRDPSessionBySID,
		stopRunningOnCleanup: true,
	}
}

// TaskScheduler serializes every Task Scheduler COM operation on one locked
// STA thread. COM interface pointers never leave its worker goroutine.
type TaskScheduler struct {
	mu       sync.RWMutex
	closed   bool
	requests chan schedulerRequest
	stopping chan struct{}
	done     chan struct{}
	config   taskSchedulerConfig
}

var _ Scheduler = (*TaskScheduler)(nil)

// NewTaskScheduler 创建普通 RDP 调度器，不改变已有会话任务的执行权限。
func NewTaskScheduler() (*TaskScheduler, error) {
	return newTaskScheduler(defaultTaskSchedulerConfig())
}

// NewChildSessionTaskScheduler 创建只操作桌面分身会话的计划任务调度器。
// childSessionID 必须由调用方先通过 ResolveChildSession 获取并核对用户 SID。
// 该调度器使用更高运行级别和独立目录，不会触碰普通 RDP 会话任务。
func NewChildSessionTaskScheduler(childSessionID uint32, userSID string) (*TaskScheduler, error) {
	userSID = strings.TrimSpace(userSID)
	if childSessionID == 0 || childSessionID == ^uint32(0) {
		return nil, fmt.Errorf("child session ID must be greater than zero")
	}
	if userSID == "" {
		return nil, errors.New("child session account SID is empty")
	}
	if _, err := windows.StringToSid(userSID); err != nil {
		return nil, fmt.Errorf("invalid child session account SID: %w", err)
	}
	config := taskSchedulerConfig{
		folderPath:           ChildSessionTaskFolder,
		pathPrefix:           ChildSessionTaskFolder + `\`,
		runLevel:             taskRunLevelHighest,
		stopRunningOnCleanup: false,
	}
	// 将会话 ID 和 SID 固定在调度器内，避免调用方误把另一个会话传入同一实例。
	config.verifySession = func(ctx context.Context, sessionID uint32, expectedSID string) (SessionInfo, error) {
		if sessionID != childSessionID {
			return SessionInfo{}, fmt.Errorf("child session ID changed from %d to %d", childSessionID, sessionID)
		}
		if !strings.EqualFold(strings.TrimSpace(expectedSID), userSID) {
			return SessionInfo{}, errors.New("child session account SID changed")
		}
		return ValidateChildSessionBySID(ctx, childSessionID, userSID)
	}
	return newTaskScheduler(config)
}

// newTaskScheduler 统一初始化单线程 COM 工作器，构造差异只保留在不可变配置中。
func newTaskScheduler(config taskSchedulerConfig) (*TaskScheduler, error) {
	scheduler := &TaskScheduler{
		requests: make(chan schedulerRequest),
		stopping: make(chan struct{}),
		done:     make(chan struct{}),
		config:   config,
	}
	ready := make(chan error, 1)
	go scheduler.worker(ready)
	if err := <-ready; err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSchedulerUnavailable, err)
	}
	return scheduler, nil
}

func NewScheduler() (*TaskScheduler, error) {
	return NewTaskScheduler()
}

func (s *TaskScheduler) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		<-s.done
		return nil
	}
	s.closed = true
	close(s.stopping)
	s.mu.Unlock()
	<-s.done
	return nil
}

// Launch 在当前目录规则和会话身份均核验通过后，通过单线程工作器启动任务。
func (s *TaskScheduler) Launch(ctx context.Context, spec LaunchSpec) (ScheduledLaunch, error) {
	if err := validateLaunchSpec(spec, s.config.pathPrefix); err != nil {
		return ScheduledLaunch{}, fmt.Errorf("%w: %w", ErrSchedulerRequestNotSubmitted, err)
	}
	verifySession := s.config.verifySession
	if verifySession == nil {
		verifySession = ValidateRDPSessionBySID
	}
	value, err := s.submit(ctx, func(service *ole.IDispatch) (any, error) {
		return launchCOM(ctx, service, spec, verifySession, s.config)
	})
	if value == nil {
		return ScheduledLaunch{}, err
	}
	return value.(ScheduledLaunch), err
}

// Preflight 通过注册并删除禁用任务，提前检查目录、执行级别和账号的注册权限。
// 预检从不调用 RunEx，不启动程序；它不能保证后续投递时系统状态仍然不变。
func (s *TaskScheduler) Preflight(ctx context.Context, spec LaunchSpec) error {
	if err := validateLaunchSpec(spec, s.config.pathPrefix); err != nil {
		return fmt.Errorf("%w: %w", ErrSchedulerRequestNotSubmitted, err)
	}
	_, err := s.submit(ctx, func(service *ole.IDispatch) (any, error) {
		return nil, preflightCOM(ctx, service, spec, s.config)
	})
	return err
}

func (s *TaskScheduler) IsTaskRunning(ctx context.Context, taskPath, instanceGUID string) (bool, error) {
	launch, err := s.inspect(ctx, taskPath, instanceGUID)
	if err != nil {
		if isTaskMissingError(err) {
			return false, nil
		}
		return false, err
	}
	return launch.Active, nil
}

func (s *TaskScheduler) Inspect(ctx context.Context, taskPath, instanceGUID string) (ScheduledLaunch, error) {
	return s.inspect(ctx, taskPath, instanceGUID)
}

// inspect 只检查当前调度器目录下的指定任务，不接受其他目录的任务路径。
func (s *TaskScheduler) inspect(ctx context.Context, taskPath, instanceGUID string) (ScheduledLaunch, error) {
	if _, err := s.taskName(taskPath); err != nil {
		return ScheduledLaunch{}, err
	}
	value, err := s.submit(ctx, func(service *ole.IDispatch) (any, error) {
		return inspectCOM(ctx, service, taskPath, instanceGUID, s.config)
	})
	if err != nil {
		return ScheduledLaunch{}, err
	}
	return value.(ScheduledLaunch), nil
}

// DeleteTaskIfIdle 仅删除当前目录内已经空闲的注册项，不会终止运行中的程序。
func (s *TaskScheduler) DeleteTaskIfIdle(ctx context.Context, taskPath string) (bool, error) {
	if _, err := s.taskName(taskPath); err != nil {
		return false, err
	}
	value, err := s.submit(ctx, func(service *ole.IDispatch) (any, error) {
		return deleteTaskIfIdleCOM(ctx, service, taskPath, s.config)
	})
	if err != nil {
		return false, err
	}
	return value.(bool), nil
}

// CleanupLaunch 仅回滚当前调度器目录下、本次投递所持有的任务实例。
func (s *TaskScheduler) CleanupLaunch(ctx context.Context, launch ScheduledLaunch) (bool, error) {
	name, err := s.taskName(launch.TaskPath)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, launchCleanupTimeout)
	defer cancel()
	value, err := s.submit(ctx, func(service *ole.IDispatch) (any, error) {
		folder, err := getTaskFolder(service, s.config.folderPath)
		if err != nil {
			if isTaskMissingError(err) {
				return true, nil
			}
			return false, err
		}
		defer folder.Release()
		if s.config.stopRunningOnCleanup {
			// 普通 RDP 回滚继续停止本次捕获的实例，再尝试删除注册项。
			return cleanupTaskFromFolder(ctx, folder, name, launch.InstanceGUID, nil)
		}
		// 分身可能已经启动 BetterGI，清理只能删除空闲任务，绝不能调用 Stop。
		cleaned, cleanupErr := deleteTaskIfIdleFromFolder(ctx, folder, name)
		if !cleaned && cleanupErr == nil {
			return false, ErrTaskRunning
		}
		return cleaned, cleanupErr
	})
	if err != nil {
		return false, err
	}
	return value.(bool), nil
}

func (s *TaskScheduler) Delete(ctx context.Context, taskPath string) error {
	deleted, err := s.DeleteTaskIfIdle(ctx, taskPath)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrTaskRunning
	}
	return nil
}

// CleanupStale 清理当前目录下超过指定时间且已经空闲的 ABGI 注册项。
func (s *TaskScheduler) CleanupStale(ctx context.Context, before time.Time) (CleanupResult, error) {
	value, err := s.submit(ctx, func(service *ole.IDispatch) (any, error) {
		return cleanupStaleCOM(ctx, service, before, s.config)
	})
	if err != nil {
		return CleanupResult{}, err
	}
	return value.(CleanupResult), nil
}

func (s *TaskScheduler) Cleanup(ctx context.Context, before time.Time) error {
	_, err := s.CleanupStale(ctx, before)
	return err
}

func (s *TaskScheduler) submit(ctx context.Context, operation func(*ole.IDispatch) (any, error)) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSchedulerRequestNotSubmitted, err)
	}
	request := schedulerRequest{operation: operation, response: make(chan schedulerResponse, 1)}

	s.mu.RLock()
	if s.closed {
		s.mu.RUnlock()
		return nil, fmt.Errorf("%w: %w", ErrSchedulerRequestNotSubmitted, ErrSchedulerClosed)
	}
	stopping := s.stopping
	s.mu.RUnlock()
	select {
	case s.requests <- request:
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: %w", ErrSchedulerRequestNotSubmitted, ctx.Err())
	case <-stopping:
		return nil, fmt.Errorf("%w: %w", ErrSchedulerRequestNotSubmitted, ErrSchedulerClosed)
	case <-s.done:
		return nil, fmt.Errorf("%w: %w", ErrSchedulerRequestNotSubmitted, ErrSchedulerClosed)
	}

	select {
	case response := <-request.response:
		return response.value, response.err
	case <-s.done:
		select {
		case response := <-request.response:
			return response.value, response.err
		default:
			return nil, ErrSchedulerClosed
		}
	}
}

func (s *TaskScheduler) worker(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(s.done)

	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		ready <- fmt.Errorf("initialize Task Scheduler COM apartment: %w", err)
		return
	}
	defer ole.CoUninitialize()

	service, err := connectTaskService()
	if err != nil {
		ready <- err
		return
	}
	defer service.Release()
	ready <- nil

	for {
		// Prefer shutdown over accepting another queued caller. This keeps Close
		// bounded by the operation already running on the STA, not by backlog.
		select {
		case <-s.stopping:
			return
		default:
		}
		select {
		case <-s.stopping:
			return
		case request := <-s.requests:
			value, err := request.operation(service)
			request.response <- schedulerResponse{value: value, err: err}
		}
	}
}

func connectTaskService() (*ole.IDispatch, error) {
	unknown, err := oleutil.CreateObject("Schedule.Service")
	if err != nil {
		return nil, fmt.Errorf("create Task Scheduler service: %w", err)
	}
	defer unknown.Release()
	service, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return nil, fmt.Errorf("query Task Scheduler automation interface: %w", err)
	}
	if err := callVoid(service, "Connect"); err != nil {
		service.Release()
		return nil, fmt.Errorf("connect Task Scheduler service: %w", err)
	}
	return service, nil
}

// preflightCOM 使用真实任务定义验证注册权限，但把任务禁用以保证预检没有启动副作用。
func preflightCOM(ctx context.Context, service *ole.IDispatch, spec LaunchSpec, config taskSchedulerConfig) (resultErr error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := config.verifySession(ctx, spec.SessionID, spec.UserID); err != nil {
		return fmt.Errorf("%w: preflight identity check: %w", ErrSessionChanged, err)
	}
	folder, err := ensureTaskFolder(service, config.folderPath)
	if err != nil {
		return fmt.Errorf("%w: preflight task folder: %w", ErrLaunchFailed, err)
	}
	defer folder.Release()
	definition, err := callDispatch(service, "NewTask", 0)
	if err != nil {
		return fmt.Errorf("%w: preflight task definition: %w", ErrLaunchFailed, err)
	}
	defer definition.Release()
	if err := configureTaskDefinition(definition, spec, config.runLevel); err != nil {
		return fmt.Errorf("%w: preflight task definition: %w", ErrLaunchFailed, err)
	}
	settings, err := getDispatch(definition, "Settings")
	if err != nil {
		return fmt.Errorf("%w: preflight task settings: %w", ErrLaunchFailed, err)
	}
	err = put(settings, "Enabled", false)
	settings.Release()
	if err != nil {
		return fmt.Errorf("%w: disable preflight task: %w", ErrLaunchFailed, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	name, _ := taskNameForPrefix(spec.TaskPath, config.pathPrefix)
	registered, registerErr := callDispatch(folder, "RegisterTaskDefinition", name, definition,
		taskCreate, spec.UserID, nil, taskLogonInteractiveToken, nil)
	if registered != nil {
		defer registered.Release()
	}
	// TASK_CREATE 的同名冲突未创建本次任务，不能把原有空闲项当作失败残留删除。
	if isTaskAlreadyExistsError(registerErr) {
		return fmt.Errorf("%w: preflight task already exists: %w", ErrLaunchFailed, registerErr)
	}
	// 注册调用即使返回错误也可能已经写入定义，先登记兜底清理，再处理返回值。
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), launchCleanupTimeout)
		defer cancel()
		deleted, cleanupErr := deleteTaskIfIdleFromFolder(cleanupCtx, folder, name)
		if cleanupErr != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("cleanup disabled preflight task: %w", cleanupErr))
		} else if !deleted {
			resultErr = errors.Join(resultErr, ErrTaskRunning)
		}
	}()
	if registerErr != nil && !errors.Is(registerErr, errAutomationObjectMissing) {
		return fmt.Errorf("%w: register disabled preflight task: %w", ErrLaunchFailed, registerErr)
	}
	if registerErr != nil {
		return fmt.Errorf("%w: inspect disabled preflight registration: %w", ErrLaunchFailed, registerErr)
	}
	return ctx.Err()
}

// launchCOM 依照实例配置注册并启动任务；每次系统投递前都重新核对目标会话。
func launchCOM(ctx context.Context, service *ole.IDispatch, spec LaunchSpec, verifySession sessionVerifier, config taskSchedulerConfig) (launch ScheduledLaunch, resultErr error) {
	if err := ctx.Err(); err != nil {
		return ScheduledLaunch{}, err
	}
	// 在注册任何计划任务前核对目标身份，断开的分身不会留下无效任务。
	if _, err := verifySession(ctx, spec.SessionID, spec.UserID); err != nil {
		return ScheduledLaunch{}, fmt.Errorf("%w: session %d failed the pre-registration identity check: %w", ErrSessionChanged, spec.SessionID, err)
	}
	folder, err := ensureTaskFolder(service, config.folderPath)
	if err != nil {
		return ScheduledLaunch{}, fmt.Errorf("%w: %w", ErrLaunchFailed, err)
	}
	defer folder.Release()

	definition, err := callDispatch(service, "NewTask", 0)
	if err != nil {
		return ScheduledLaunch{}, fmt.Errorf("%w: create task definition: %w", ErrLaunchFailed, err)
	}
	defer definition.Release()
	if err := configureTaskDefinition(definition, spec, config.runLevel); err != nil {
		return ScheduledLaunch{}, fmt.Errorf("%w: %w", ErrLaunchFailed, err)
	}
	if err := ctx.Err(); err != nil {
		return ScheduledLaunch{}, err
	}

	name, _ := taskNameForPrefix(spec.TaskPath, config.pathPrefix)
	registered, registerErr := callDispatch(folder, "RegisterTaskDefinition", name, definition,
		taskCreate, spec.UserID, nil, taskLogonInteractiveToken, nil)
	if registerErr != nil {
		registerErr = fmt.Errorf("%w: register task %q: %w", ErrLaunchFailed, spec.TaskPath, registerErr)
		if !errors.Is(registerErr, errAutomationObjectMissing) {
			return ScheduledLaunch{}, registerErr
		}
	} else {
		defer registered.Release()
	}
	registration := ScheduledLaunch{TaskPath: spec.TaskPath, SessionID: spec.SessionID}
	launch = registration
	var running *ole.IDispatch
	defer func() {
		if running != nil {
			defer running.Release()
		}
		// Cancellation can race RunEx or the last successful confirmation read.
		// Keep its exact IRunningTask until rollback is done, even without a GUID.
		if err := ctx.Err(); err != nil && !errors.Is(resultErr, err) {
			if resultErr == nil {
				resultErr = fmt.Errorf("%w: %w", ErrLaunchUnconfirmed, err)
			} else {
				resultErr = errors.Join(resultErr, err)
			}
		}
		if resultErr != nil {
			cleanupCtx, cancel := context.WithTimeout(context.Background(), launchCleanupTimeout)
			defer cancel()
			var cleaned bool
			var err error
			if config.stopRunningOnCleanup {
				// 普通 RDP 任务失败时沿用原有的停止实例回滚。
				cleaned, err = cleanupTaskFromFolder(cleanupCtx, folder, name, launch.InstanceGUID, running)
			} else {
				// 分身任务失败原因可能只是确认超时，禁止停止可能已经运行的 BetterGI。
				cleaned, err = deleteTaskIfIdleFromFolder(cleanupCtx, folder, name)
				if !cleaned && err == nil {
					err = ErrTaskRunning
				}
			}
			resultErr = withLaunchCleanupResult(resultErr, cleaned, err)
		}
	}()

	if registerErr != nil {
		// Registration succeeded without a usable automation object. The
		// temporary task can exist, but this worker cannot have called RunEx.
		return launch, registerErr
	}
	if _, err := verifySession(ctx, spec.SessionID, spec.UserID); err != nil {
		return launch, fmt.Errorf("%w: session %d failed the post-registration identity check: %w", ErrSessionChanged, spec.SessionID, err)
	}
	if spec.BeforeRun != nil {
		if err := spec.BeforeRun(); err != nil {
			return launch, fmt.Errorf("%w: before RunEx: %w", ErrLaunchFailed, err)
		}
	}
	var previousRunTime string
	if spec.OneShot {
		previousRunTime, _ = getString(registered, "LastRunTime")
	}
	for attempt := 1; ; attempt++ {
		if _, err := verifySession(ctx, spec.SessionID, spec.UserID); err != nil {
			return launch, fmt.Errorf("%w: session %d failed the pre-RunEx identity check: %w", ErrSessionChanged, spec.SessionID, err)
		}
		if err := ctx.Err(); err != nil {
			return launch, fmt.Errorf("%w: canceled before RunEx: %w", ErrLaunchFailed, err)
		}
		running, err = callDispatch(registered, "RunEx", nil, taskRunFlags, int32(spec.SessionID), spec.UserID)
		if err != nil {
			if !isDefiniteRunExRejection(err) {
				return launch, fmt.Errorf("%w: RunEx result was indeterminate: %w", ErrLaunchUnconfirmed, err)
			}
			return launch, fmt.Errorf("%w: RunEx rejected session %d: %w", ErrLaunchFailed, spec.SessionID, err)
		}
		retry, err := confirmTaskLaunch(ctx, registered, running, &launch, spec.OneShot, previousRunTime)
		if spec.OneShot || !retry || attempt == launchMaxAttempts {
			return launch, err
		}
		// This attempt was proven never to have started. Its identity must not
		// be associated with an indeterminate second RunEx.
		running.Release()
		running = nil
		launch = registration
	}
}

func confirmTaskLaunch(ctx context.Context, registered, running *ole.IDispatch, launch *ScheduledLaunch, oneShot bool, previousRunTime string) (bool, error) {
	instanceGUID, err := getString(running, "InstanceGuid")
	launch.InstanceGUID = strings.TrimSpace(instanceGUID)
	if !oneShot {
		if err != nil {
			return false, fmt.Errorf("%w: read task instance GUID: %w", ErrLaunchUnconfirmed, err)
		}
		if launch.InstanceGUID == "" {
			return false, fmt.Errorf("%w: task returned an empty instance GUID", ErrLaunchUnconfirmed)
		}
	}

	deadline := time.NewTimer(launchConfirmationTimeout)
	defer deadline.Stop()
	ticker := time.NewTicker(launchPollInterval)
	defer ticker.Stop()
	for first := true; ; first = false {
		if err := ctx.Err(); err != nil {
			return false, fmt.Errorf("%w: %w", ErrLaunchUnconfirmed, err)
		}
		// Inspect the RunEx snapshot first, then refresh its cached properties.
		if launch.InstanceGUID != "" && (first || callVoid(running, "Refresh") == nil) {
			state, stateErr := getInt32(running, "State")
			pid, pidErr := getUint32(running, "EnginePID")
			if stateErr == nil && pidErr == nil && state == taskStateRunning && pid != 0 {
				launch.Active, launch.EnginePID = true, pid
				return false, nil
			}
		}
		if previousRunTime != "" {
			if completed, err := completedCommandResult(registered, previousRunTime); completed {
				launch.Completed = err == nil
				return false, err
			}
		}
		select {
		case <-ctx.Done():
			return false, fmt.Errorf("%w: %w", ErrLaunchUnconfirmed, ctx.Err())
		case <-deadline.C:
			if oneShot {
				return false, fmt.Errorf("%w: command did not reach a confirmed running or completed state", ErrLaunchUnconfirmed)
			}
			retryable, inspectErr := taskDefinitelyNeverStarted(registered)
			if inspectErr != nil {
				return false, fmt.Errorf("%w: inspect unconfirmed task: %w", ErrLaunchUnconfirmed, inspectErr)
			}
			return retryable, fmt.Errorf("%w: task did not reach Running with a non-zero engine PID", ErrLaunchUnconfirmed)
		case <-ticker.C:
		}
	}
}

func completedCommandResult(registered *ole.IDispatch, previousRunTime string) (bool, error) {
	lastRunTime, err := getString(registered, "LastRunTime")
	if err != nil || lastRunTime == "" || lastRunTime == previousRunTime {
		return false, nil
	}
	state, err := getInt32(registered, "State")
	if err != nil || state != taskStateReady {
		return false, nil
	}
	count, err := taskInstanceCount(registered)
	if err != nil || count != 0 {
		return false, nil
	}
	lastResult, err := getInt32(registered, "LastTaskResult")
	if err != nil || uint32(lastResult) == schedSTaskHasNotRun {
		return false, nil
	}
	if lastResult != 0 {
		return true, fmt.Errorf("%w: command returned 0x%08x", ErrLaunchFailed, uint32(lastResult))
	}
	return true, nil
}

func taskDefinitelyNeverStarted(registered *ole.IDispatch) (bool, error) {
	lastResult, err := getInt32(registered, "LastTaskResult")
	if err != nil {
		return false, fmt.Errorf("read task last result: %w", err)
	}
	count, err := taskInstanceCount(registered)
	if err != nil || !canRetryUnstartedTask(uint32(lastResult), count) {
		return false, err
	}
	// Do not retry a queued task just because its instance is not visible yet.
	state, err := getInt32(registered, "State")
	return state == taskStateReady, err
}

func taskInstanceCount(task *ole.IDispatch) (int32, error) {
	instances, err := callDispatch(task, "GetInstances", 0)
	if err != nil {
		return 0, fmt.Errorf("enumerate task instances: %w", err)
	}
	defer instances.Release()
	return getInt32(instances, "Count")
}

func canRetryUnstartedTask(lastResult uint32, activeInstances int32) bool {
	return lastResult == schedSTaskHasNotRun && activeInstances == 0
}

// configureTaskDefinition 设置交互式任务，普通 RDP 与分身仅使用各自约定的运行级别。
func configureTaskDefinition(definition *ole.IDispatch, spec LaunchSpec, runLevel int) error {
	registration, err := getDispatch(definition, "RegistrationInfo")
	if err != nil {
		return fmt.Errorf("get task registration info: %w", err)
	}
	if err := put(registration, "Author", "ABGI"); err == nil {
		err = put(registration, "Source", "ABGI")
	}
	if err == nil {
		err = put(registration, "Description", taskDescriptionPrefix+time.Now().UTC().Format(time.RFC3339Nano))
	}
	registration.Release()
	if err != nil {
		return fmt.Errorf("configure task registration info: %w", err)
	}

	principal, err := getDispatch(definition, "Principal")
	if err != nil {
		return fmt.Errorf("get task principal: %w", err)
	}
	if err = put(principal, "UserId", spec.UserID); err == nil {
		err = put(principal, "LogonType", taskLogonInteractiveToken)
	}
	if err == nil {
		err = put(principal, "RunLevel", runLevel)
	}
	principal.Release()
	if err != nil {
		return fmt.Errorf("configure interactive task principal: %w", err)
	}

	settings, err := getDispatch(definition, "Settings")
	if err != nil {
		return fmt.Errorf("get task settings: %w", err)
	}
	settingsValues := []struct {
		name  string
		value any
	}{
		{"Enabled", true},
		{"AllowDemandStart", true},
		{"DisallowStartIfOnBatteries", false},
		{"StopIfGoingOnBatteries", false},
		{"RunOnlyIfIdle", false},
		{"RunOnlyIfNetworkAvailable", false},
		{"StartWhenAvailable", false},
		{"WakeToRun", false},
		{"ExecutionTimeLimit", "PT0S"},
		{"MultipleInstances", taskInstancesIgnoreNew},
	}
	for _, setting := range settingsValues {
		if err = put(settings, setting.name, setting.value); err != nil {
			settings.Release()
			return fmt.Errorf("set task setting %s: %w", setting.name, err)
		}
	}
	settings.Release()

	actions, err := getDispatch(definition, "Actions")
	if err != nil {
		return fmt.Errorf("get task actions: %w", err)
	}
	action, err := callDispatch(actions, "Create", taskActionExec)
	actions.Release()
	if err != nil {
		return fmt.Errorf("create task exec action: %w", err)
	}
	if err = put(action, "Path", spec.ExecutablePath); err == nil {
		err = put(action, "Arguments", JoinWindowsArgs(spec.Arguments))
	}
	if err == nil {
		err = put(action, "WorkingDirectory", spec.WorkingDirectory)
	}
	action.Release()
	if err != nil {
		return fmt.Errorf("configure task exec action: %w", err)
	}
	return nil
}

// inspectCOM 在实例配置的目录下读取任务状态，避免跨目录误识别同名任务。
func inspectCOM(ctx context.Context, service *ole.IDispatch, taskPath, instanceGUID string, config taskSchedulerConfig) (ScheduledLaunch, error) {
	folder, err := getTaskFolder(service, config.folderPath)
	if err != nil {
		return ScheduledLaunch{}, err
	}
	defer folder.Release()
	name, _ := taskNameForPrefix(taskPath, config.pathPrefix)
	result := ScheduledLaunch{TaskPath: taskPath, InstanceGUID: instanceGUID}
	err = visitTaskInstances(ctx, folder, name, instanceGUID, func(instance *ole.IDispatch, guid string) (bool, error) {
		state, err := getInt32(instance, "State")
		if err != nil {
			return false, fmt.Errorf("read task instance state: %w", err)
		}
		if !isActiveTaskState(state) {
			return false, nil
		}
		result.InstanceGUID, result.Active = guid, true
		if state == taskStateRunning {
			result.EnginePID, _ = getUint32(instance, "EnginePID")
		}
		return true, nil
	})
	return result, err
}

// visitTaskInstances visits only the requested GUID, or any instance for a
// task-wide inspection. The visitor borrows the reference and may stop the scan.
func visitTaskInstances(ctx context.Context, folder *ole.IDispatch, name, instanceGUID string, visit func(*ole.IDispatch, string) (bool, error)) error {
	task, err := callDispatch(folder, "GetTask", name)
	if err != nil {
		return fmt.Errorf("get task %q: %w", name, err)
	}
	instances, err := callDispatch(task, "GetInstances", 0)
	task.Release()
	if err != nil {
		return fmt.Errorf("enumerate instances for %q: %w", name, err)
	}
	defer instances.Release()
	count, err := getInt32(instances, "Count")
	if err != nil {
		return err
	}
	// A different instance can disappear (or be unreadable) during the scan.
	// Keep looking for a definitive match; never turn a partial scan into an
	// assertion that the requested instance is absent.
	var scanErr error
	requestedGUID := strings.TrimSpace(instanceGUID)
	for index := int32(1); index <= count; index++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		instance, err := getDispatch(instances, "Item", index)
		if err != nil {
			scanErr = err
			continue
		}
		guid, err := getString(instance, "InstanceGuid")
		if err != nil {
			instance.Release()
			scanErr = fmt.Errorf("read task instance GUID: %w", err)
			continue
		}
		guid = strings.TrimSpace(guid)
		if guid == "" && instanceGUID != "" {
			instance.Release()
			scanErr = errors.New("task instance has an empty GUID")
			continue
		}
		var done bool
		if instanceGUID == "" || strings.EqualFold(requestedGUID, guid) {
			done, err = visit(instance, guid)
		}
		instance.Release()
		if done || err != nil {
			return err
		}
	}
	return scanErr
}

func cleanupTaskFromFolder(ctx context.Context, folder *ole.IDispatch, name, instanceGUID string, running *ole.IDispatch) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	// RunEx's own object is authoritative even if its GUID was unreadable.
	// After that object is released, only a matching GUID proves ownership;
	// neither an engine PID nor a single instance under the path is enough.
	var stopRequested bool
	var stopErr error
	stop := func(instance *ole.IDispatch, _ string) (bool, error) {
		if err := ctx.Err(); err != nil {
			return true, err
		}
		stopRequested = true
		// IRunningTask::Stop() has no flags. IRegisteredTask::Stop(0) would
		// instead stop every instance of the registered task.
		err := callVoid(instance, "Stop")
		if err != nil && !isTaskMissingError(err) && !matchesCOMHRESULT(err, schedETaskNotRunning) {
			return true, fmt.Errorf("stop instance of task %q: %w", name, err)
		}
		return true, nil
	}
	if running != nil {
		_, stopErr = stop(running, "")
	} else if guid := strings.TrimSpace(instanceGUID); guid != "" {
		stopErr = visitTaskInstances(ctx, folder, name, guid, stop)
		if isTaskMissingError(stopErr) {
			stopErr = nil // Recheck task existence/idleness below.
		}
	}

	// Even a failed Stop can race normal exit. Always try an idle-only
	// delete, but wait for a state transition only if we actually sent Stop.
	for {
		if err := ctx.Err(); err != nil {
			return false, errors.Join(stopErr, err)
		}
		deleted, err := deleteTaskIfIdleFromFolder(ctx, folder, name)
		if deleted || err != nil || stopErr != nil || !stopRequested {
			return deleted && stopErr == nil, errors.Join(stopErr, err)
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(launchPollInterval):
		}
	}
}

// deleteTaskIfIdleCOM 只在实例目录中执行空闲删除，不会访问其他计划任务目录。
func deleteTaskIfIdleCOM(ctx context.Context, service *ole.IDispatch, taskPath string, config taskSchedulerConfig) (bool, error) {
	folder, err := getTaskFolder(service, config.folderPath)
	if err != nil {
		if isTaskMissingError(err) {
			return true, nil
		}
		return false, err
	}
	defer folder.Release()
	name, _ := taskNameForPrefix(taskPath, config.pathPrefix)
	return deleteTaskIfIdleFromFolder(ctx, folder, name)
}

func deleteTaskIfIdleFromFolder(ctx context.Context, folder *ole.IDispatch, name string) (bool, error) {
	task, err := callDispatch(folder, "GetTask", name)
	if err != nil {
		if isTaskMissingError(err) {
			return true, nil
		}
		return false, fmt.Errorf("get task %q: %w", name, err)
	}
	defer task.Release()
	count, err := taskInstanceCount(task)
	if err != nil {
		return false, fmt.Errorf("inspect instances of task %q: %w", name, err)
	}
	if count != 0 {
		return false, nil
	}
	// A just-queued instance need not be visible in the collection yet.
	// Unknown or active registered task state is not evidence of idleness.
	state, err := getInt32(task, "State")
	if err != nil {
		return false, fmt.Errorf("read state of task %q: %w", name, err)
	}
	if state != taskStateReady && state != taskStateDisabled {
		return false, nil
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := callVoid(folder, "DeleteTask", name, 0); err != nil {
		if isTaskMissingError(err) {
			return true, nil
		}
		return false, fmt.Errorf("delete task %q: %w", name, err)
	}
	return true, nil
}

// cleanupStaleCOM 通过 ABGI 标记及创建时间筛选当前目录内可回收的历史任务。
func cleanupStaleCOM(ctx context.Context, service *ole.IDispatch, before time.Time, config taskSchedulerConfig) (CleanupResult, error) {
	folder, err := getTaskFolder(service, config.folderPath)
	if err != nil {
		if isTaskMissingError(err) {
			return CleanupResult{}, nil
		}
		return CleanupResult{}, err
	}
	defer folder.Release()
	tasks, err := callDispatch(folder, "GetTasks", taskEnumHidden)
	if err != nil {
		return CleanupResult{}, fmt.Errorf("enumerate ABGI session action tasks: %w", err)
	}
	defer tasks.Release()
	count, err := getInt32(tasks, "Count")
	if err != nil {
		return CleanupResult{}, err
	}
	result := CleanupResult{}
	for index := int32(1); index <= count; index++ {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		task, itemErr := getDispatch(tasks, "Item", index)
		if itemErr != nil {
			return result, itemErr
		}
		name, nameErr := getString(task, "Name")
		definition, definitionErr := getDispatch(task, "Definition")
		task.Release()
		if nameErr != nil || definitionErr != nil {
			if definition != nil {
				definition.Release()
			}
			continue
		}
		registration, registrationErr := getDispatch(definition, "RegistrationInfo")
		definition.Release()
		if registrationErr != nil {
			continue
		}
		description, descriptionErr := getString(registration, "Description")
		registration.Release()
		if descriptionErr != nil || !strings.HasPrefix(description, taskDescriptionPrefix) {
			continue
		}
		created, parseErr := time.Parse(time.RFC3339Nano, strings.TrimPrefix(description, taskDescriptionPrefix))
		if parseErr != nil || !created.Before(before) {
			continue
		}
		result.Examined++
		deleted, deleteErr := deleteTaskIfIdleFromFolder(ctx, folder, name)
		if deleteErr != nil {
			return result, deleteErr
		}
		if deleted {
			result.Deleted++
		}
	}
	return result, nil
}

// ensureTaskFolder 仅创建当前调度器使用的二级目录，分身和普通任务互不混用。
func ensureTaskFolder(service *ole.IDispatch, folderPath string) (*ole.IDispatch, error) {
	root, err := callDispatch(service, "GetFolder", `\`)
	if err != nil {
		return nil, fmt.Errorf("get Task Scheduler root folder: %w", err)
	}
	defer root.Release()
	abgi, err := callDispatch(service, "GetFolder", `\ABGI`)
	if err != nil {
		abgi, err = callDispatch(root, "CreateFolder", "ABGI", nil)
		if err != nil {
			return nil, fmt.Errorf("create Task Scheduler folder \\ABGI: %w", err)
		}
	}
	defer abgi.Release()
	folder, err := callDispatch(service, "GetFolder", folderPath)
	if err == nil {
		return folder, nil
	}
	childFolderName := strings.TrimPrefix(folderPath, `\ABGI\`)
	folder, err = callDispatch(abgi, "CreateFolder", childFolderName, nil)
	if err != nil {
		return nil, fmt.Errorf("create Task Scheduler folder %s: %w", folderPath, err)
	}
	return folder, nil
}

// getTaskFolder 只读访问当前目录，清理流程不能顺带创建新计划任务目录。
func getTaskFolder(service *ole.IDispatch, folderPath string) (*ole.IDispatch, error) {
	folder, err := callDispatch(service, "GetFolder", folderPath)
	if err != nil {
		return nil, fmt.Errorf("get Task Scheduler folder %s: %w", folderPath, err)
	}
	return folder, nil
}

// validateLaunchSpec 同时校验所属目录、本机可执行路径和独立参数，拒绝不完整请求。
func validateLaunchSpec(spec LaunchSpec, pathPrefix string) error {
	if _, err := taskNameForPrefix(spec.TaskPath, pathPrefix); err != nil {
		return err
	}
	if spec.SessionID == 0 {
		return errors.New("session ID must be greater than zero")
	}
	if _, err := windows.StringToSid(strings.TrimSpace(spec.UserID)); err != nil {
		return fmt.Errorf("invalid account SID: %w", err)
	}
	if spec.UserID != strings.TrimSpace(spec.UserID) {
		return errors.New("account SID must not contain surrounding whitespace")
	}
	if strings.ContainsRune(spec.ExecutablePath, 0) || strings.ContainsRune(spec.WorkingDirectory, 0) {
		return errors.New("launch paths cannot contain NUL")
	}
	if !isLocalAbsolutePath(spec.ExecutablePath) || !strings.EqualFold(filepath.Ext(spec.ExecutablePath), ".exe") {
		return errors.New("executable path must be an absolute .exe path")
	}
	info, err := os.Stat(spec.ExecutablePath)
	if err != nil {
		return errors.New("executable path is not an existing file")
	}
	if info.IsDir() {
		return errors.New("executable path is a directory")
	}
	if spec.WorkingDirectory != "" && !isLocalAbsolutePath(spec.WorkingDirectory) {
		return errors.New("working directory must be absolute")
	}
	if spec.WorkingDirectory != "" {
		info, err = os.Stat(spec.WorkingDirectory)
		if err != nil {
			return errors.New("working directory is not an existing directory")
		}
		if !info.IsDir() {
			return errors.New("working directory is not a directory")
		}
	}
	for _, argument := range spec.Arguments {
		if strings.ContainsRune(argument, 0) {
			return errors.New("arguments cannot contain NUL")
		}
	}
	if len(utf16.Encode([]rune(JoinWindowsArgs(spec.Arguments)))) > 32767 {
		return errors.New("task arguments exceed the Windows command line limit")
	}
	return nil
}

// isTaskAlreadyExistsError 同时识别系统错误和 COM 封装后的同名注册冲突。
func isTaskAlreadyExistsError(err error) bool {
	return errors.Is(err, windows.ERROR_ALREADY_EXISTS) || matchesCOMHRESULT(err, hresultAlreadyExists)
}

func isTaskMissingError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
		return true
	}
	return matchesCOMHRESULT(err, hresultFileNotFound, hresultPathNotFound)
}

func isDefiniteRunExRejection(err error) bool {
	return matchesCOMHRESULT(err,
		hresultAccessDenied, hresultInvalidArg, hresultLogonFailure,
		schedETaskNotReady, schedEAccountInfoNotSet, schedEUserNotLoggedOn,
		schedETaskAttempted, schedETaskDisabled, schedEStartOnDemand,
	)
}

func matchesCOMHRESULT(err error, codes ...uint32) bool {
	var oleErr *ole.OleError
	if !errors.As(err, &oleErr) {
		return false
	}
	matches := func(code uint32) bool {
		for _, candidate := range codes {
			if code == candidate {
				return true
			}
		}
		return false
	}
	if matches(uint32(oleErr.Code())) {
		return true
	}

	// IDispatch reports Task Scheduler failures as DISP_E_EXCEPTION and puts
	// the real HRESULT in the nested EXCEPINFO instead of OleError.Code().
	if exception, ok := oleErr.SubError().(interface{ SCODE() uint32 }); ok && matches(exception.SCODE()) {
		return true
	}
	if exception, ok := oleErr.SubError().(interface{ WCode() uint16 }); ok && exception.WCode() != 0 {
		return matches(uint32(exception.WCode()))
	}
	return false
}

func isActiveTaskState(state int32) bool {
	return state == taskStateQueued || state == taskStateRunning
}

func isLocalAbsolutePath(path string) bool {
	path = strings.TrimSpace(path)
	if path == "" || !filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) || strings.Contains(path, "%") {
		return false
	}
	volume := filepath.VolumeName(path)
	return len(volume) == 2 && volume[1] == ':'
}

// taskName 限制公开操作只能访问当前调度器自己的目录。
func (s *TaskScheduler) taskName(taskPath string) (string, error) {
	return taskNameForPrefix(taskPath, s.config.pathPrefix)
}

// taskNameForPrefix 只允许单层安全任务名，防止路径穿越或跨目录操作。
func taskNameForPrefix(taskPath, pathPrefix string) (string, error) {
	taskPath = strings.TrimSpace(taskPath)
	if pathPrefix == "" || !strings.HasPrefix(strings.ToLower(taskPath), strings.ToLower(pathPrefix)) {
		return "", fmt.Errorf("task path must be below %s", strings.TrimSuffix(pathPrefix, "\\"))
	}
	name := taskPath[len(pathPrefix):]
	if name == "" || strings.ContainsAny(name, `\/`) || name == "." || name == ".." || len(name) > 128 {
		return "", errors.New("task name is invalid")
	}
	for _, char := range name {
		if !(char >= 'a' && char <= 'z') && !(char >= 'A' && char <= 'Z') &&
			!(char >= '0' && char <= '9') && char != '-' && char != '_' {
			return "", errors.New("task name may contain only letters, digits, hyphen, and underscore")
		}
	}
	return name, nil
}

func callDispatch(dispatch *ole.IDispatch, name string, params ...any) (*ole.IDispatch, error) {
	variant, err := oleutil.CallMethod(dispatch, name, params...)
	if err != nil {
		if variant != nil {
			_ = variant.Clear()
		}
		return nil, err
	}
	if variant == nil {
		return nil, fmt.Errorf("%w: %s returned an empty result", errAutomationObjectMissing, name)
	}
	result := variant.ToIDispatch()
	if result == nil {
		_ = variant.Clear()
		return nil, fmt.Errorf("%w: %s returned no automation object", errAutomationObjectMissing, name)
	}
	// The caller owns the returned reference and releases it on this STA.
	variant.VT = ole.VT_EMPTY
	variant.Val = 0
	return result, nil
}

func getDispatch(dispatch *ole.IDispatch, name string, params ...any) (*ole.IDispatch, error) {
	variant, err := oleutil.GetProperty(dispatch, name, params...)
	if err != nil {
		if variant != nil {
			_ = variant.Clear()
		}
		return nil, err
	}
	if variant == nil {
		return nil, fmt.Errorf("%s returned an empty result", name)
	}
	result := variant.ToIDispatch()
	if result == nil {
		_ = variant.Clear()
		return nil, fmt.Errorf("%s returned no automation object", name)
	}
	// The caller owns the returned reference and releases it on this STA.
	variant.VT = ole.VT_EMPTY
	variant.Val = 0
	return result, nil
}

func callVoid(dispatch *ole.IDispatch, name string, params ...any) error {
	variant, err := oleutil.CallMethod(dispatch, name, params...)
	if variant != nil {
		_ = variant.Clear()
	}
	return err
}

func put(dispatch *ole.IDispatch, name string, value any) error {
	variant, err := oleutil.PutProperty(dispatch, name, value)
	if variant != nil {
		_ = variant.Clear()
	}
	return err
}

func getString(dispatch *ole.IDispatch, name string) (string, error) {
	variant, err := oleutil.GetProperty(dispatch, name)
	if err != nil {
		if variant != nil {
			_ = variant.Clear()
		}
		return "", err
	}
	defer variant.Clear()
	value := variant.Value()
	if value == nil {
		return "", nil
	}
	if text, ok := value.(string); ok {
		return text, nil
	}
	return fmt.Sprint(value), nil
}

func getInt32(dispatch *ole.IDispatch, name string) (int32, error) {
	variant, err := oleutil.GetProperty(dispatch, name)
	if err != nil {
		if variant != nil {
			_ = variant.Clear()
		}
		return 0, err
	}
	defer variant.Clear()
	switch value := variant.Value().(type) {
	case int32:
		return value, nil
	case uint32:
		return int32(value), nil
	case int:
		return int32(value), nil
	case string:
		parsed, parseErr := strconv.ParseInt(value, 10, 32)
		return int32(parsed), parseErr
	default:
		return 0, fmt.Errorf("property %s is not an integer", name)
	}
}

func getUint32(dispatch *ole.IDispatch, name string) (uint32, error) {
	value, err := getInt32(dispatch, name)
	if err != nil || value < 0 {
		return 0, err
	}
	return uint32(value), nil
}
