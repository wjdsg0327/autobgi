package MaaRuntime

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"auto-bgi/autoLog"
	"auto-bgi/config"
	maa "github.com/MaaXYZ/maa-framework-go/v4"
	"github.com/ebitengine/purego"
	winapi "golang.org/x/sys/windows"
)

const (
	acquireWindowActionName = "ABGIAcquireWindow"
	switchWindowActionName  = "ABGISwitchWindow"

	defaultAcquireWindowTimeout = 30 * time.Second
	maxAcquireWindowTimeout     = 10 * time.Minute
	defaultWindowPollInterval   = 500 * time.Millisecond
	minWindowPollInterval       = 50 * time.Millisecond
	maxWindowPollInterval       = 5 * time.Second
	defaultWindowStability      = time.Second
	maxWindowStability          = 30 * time.Second
	launchRootCandidateGrace    = 5 * time.Second
)

var (
	errWindowAliasRequired   = errors.New("窗口别名不能为空")
	errWindowSelectorMissing = errors.New("至少需要填写关联启动步骤、进程名、窗口标题或窗口类名")
	// 区分未发现窗口和匹配歧义，避免扫描故障或多候选触发自动启动。
	errWindowNotFound  = errors.New("没有匹配窗口")
	errWindowAmbiguous = errors.New("匹配到多个窗口")
)

// windowSelector 保存可重复执行的选窗条件，窗口句柄失效后会使用同一条件重新查找。
type windowSelector struct {
	Source       string `json:"source,omitempty"`
	LaunchStepID string `json:"launchStepId,omitempty"`
	ProcessName  string `json:"processName,omitempty"`
	WindowName   string `json:"windowName,omitempty"`
	ClassName    string `json:"className,omitempty"`
}

// acquireWindowParam 是获取窗口节点接受的参数，同时兼容旧页面可能写入的扁平选择器字段。
type acquireWindowParam struct {
	Alias                 string         `json:"alias"`
	Selector              windowSelector `json:"selector"`
	LaunchStepID          string         `json:"launchStepId,omitempty"`
	ProcessName           string         `json:"processName,omitempty"`
	WindowName            string         `json:"windowName,omitempty"`
	ClassName             string         `json:"className,omitempty"`
	IncludeChildProcesses bool           `json:"includeChildProcesses"`
	StartIfMissing        bool           `json:"startIfMissing"`
	// 自动启动配置和唯一匹配由新流程显式开启，旧流程保留最佳匹配行为。
	Launch         *windowLaunchParam `json:"launch,omitempty"`
	MatchPolicy    string             `json:"matchPolicy,omitempty"`
	TimeoutMs      int                `json:"timeoutMs"`
	PollIntervalMs int                `json:"pollIntervalMs"`
	StabilityMs    *int               `json:"stabilityMs,omitempty"`
	Restore        *bool              `json:"restore,omitempty"`
	Activate       *bool              `json:"activate,omitempty"`
}

// windowLaunchParam 描述自动启动目标程序的最小配置。
type windowLaunchParam struct {
	Executable       string   `json:"executable"`
	Arguments        []string `json:"arguments,omitempty"`
	WorkingDirectory string   `json:"workingDirectory,omitempty"`
}

// switchWindowParam 兼容旧的窗口别名切换和新的直接窗口选择器切换。
type switchWindowParam struct {
	Alias        string                    `json:"alias"`
	WindowHandle string                    `json:"windowHandle,omitempty"`
	WindowPID    uint32                    `json:"windowPID,omitempty"`
	Selector     switchWindowSelectorParam `json:"selector,omitempty"`
	Restore      *bool                     `json:"restore,omitempty"`
	Activate     *bool                     `json:"activate,omitempty"`
}

// switchWindowSelectorParam 兼容窗口选择器的简写字段和连接接口字段。
type switchWindowSelectorParam struct {
	Handle       string `json:"handle,omitempty"`
	PID          uint32 `json:"pid,omitempty"`
	Title        string `json:"title,omitempty"`
	Class        string `json:"class,omitempty"`
	Process      string `json:"process,omitempty"`
	WindowHandle string `json:"windowHandle,omitempty"`
	WindowPID    uint32 `json:"windowPID,omitempty"`
	WindowName   string `json:"windowName,omitempty"`
	ClassName    string `json:"className,omitempty"`
	ProcessName  string `json:"processName,omitempty"`
}

type normalizedAcquireWindowParam struct {
	Alias    string
	Selector windowSelector
	// 精确句柄仅用于编辑期预览，不写入流程选择器。
	ExpectedHandle uintptr
	ExpectedPID    uint32
	// 直接选择窗口只处理扫描列表中的可用窗口，避免失效句柄回退时逐个唤醒隐藏窗口。
	SkipHiddenFallback    bool
	FallbackProcessName   string
	FallbackExecutable    string
	StartIfMissing        bool
	Launch                *startProcessParam
	MatchPolicy           string
	IncludeChildProcesses bool
	Timeout               time.Duration
	PollInterval          time.Duration
	Stability             time.Duration
	Restore               bool
	Activate              bool
}

type runtimeWindowTarget struct {
	Alias    string
	Selector windowSelector
	// 保存启动和匹配规则，使回切重获窗口时沿用首次获取配置。
	StartIfMissing        bool
	Launch                *startProcessParam
	MatchPolicy           string
	IncludeChildProcesses bool
	// 直接选择窗口回切时继续跳过耗时的隐藏窗口兜底扫描。
	SkipHiddenFallback bool
	Timeout            time.Duration
	PollInterval       time.Duration
	Stability          time.Duration
	Restore            bool
	Activate           bool
	Controller         *maa.Controller
	Handle             unsafe.Pointer
	Title              string
	ClassName          string
	PID                uint32
	ParentPID          uint32
	ProcessName        string
}

type windowProcessInfo struct {
	PID         uint32
	ParentPID   uint32
	ProcessName string
	ProcessPath string
}

type runtimeWindowCandidate struct {
	Window      *maa.DesktopWindow
	Metrics     desktopWindowMetrics
	Process     windowProcessInfo
	LaunchDepth int
}

type acquireWindowAction struct {
	service *Service
}

type switchWindowAction struct {
	service *Service
}

// Run 查找目标窗口、建立原生 Win32 Controller，并同步重绑当前 Tasker。
func (action acquireWindowAction) Run(ctx *maa.Context, arg *maa.CustomActionArg) bool {
	param, err := decodeAcquireWindowParam(arg.CustomActionParam)
	if err != nil {
		action.report(arg.CurrentTaskName, "Window.Acquire.Failed", "获取窗口参数错误: "+err.Error())
		return false
	}
	if param.Alias == "window_auto" {
		param.Alias = autoWindowAlias(arg.CurrentTaskName)
	}
	if action.service == nil {
		action.report(arg.CurrentTaskName, "Window.Acquire.Failed", "Maa 窗口运行时不可用")
		return false
	}
	if err = action.service.acquireAndBindWindow(ctx, param); err != nil {
		action.report(arg.CurrentTaskName, "Window.Acquire.Failed", err.Error())
		return false
	}
	action.report(arg.CurrentTaskName, "Window.Acquire.Succeeded", fmt.Sprintf("已获取并切换到窗口 %s", param.Alias))
	return true
}

// Run 切换到已登记别名；原句柄失效时按登记的选择器重新获取。
func (action switchWindowAction) Run(ctx *maa.Context, arg *maa.CustomActionArg) bool {
	param, err := decodeSwitchWindowParam(arg.CustomActionParam)
	if err != nil {
		action.report(arg.CurrentTaskName, "Window.Switch.Failed", "切换窗口参数错误: "+err.Error())
		return false
	}
	if action.service == nil {
		action.report(arg.CurrentTaskName, "Window.Switch.Failed", "Maa 窗口运行时不可用")
		return false
	}
	reacquired, err := action.service.switchAndBindWindow(ctx, param)
	if err != nil {
		action.report(arg.CurrentTaskName, "Window.Switch.Failed", err.Error())
		return false
	}
	if reacquired {
		action.report(arg.CurrentTaskName, "Window.Reacquire.Succeeded", fmt.Sprintf("原窗口句柄已失效，已重新获取窗口 %s", strings.TrimSpace(param.Alias)))
	}
	action.report(arg.CurrentTaskName, "Window.Switch.Succeeded", fmt.Sprintf("已切换到窗口 %s", strings.TrimSpace(param.Alias)))
	return true
}

func (action acquireWindowAction) report(node, event, message string) {
	displayNode := node
	if action.service != nil {
		displayNode = firstMaaRuntimeLabel(action.service.resolveMaaNodeLabel(nil, node), node)
	}
	if strings.HasSuffix(event, ".Failed") {
		autoLog.Sugar.Errorf("Maa [%s] %s", displayNode, message)
	} else {
		autoLog.Sugar.Infof("Maa [%s] %s", displayNode, message)
	}
	if action.service != nil {
		action.service.appendActiveAsyncEvent(event, node, message)
	}
}

func (action switchWindowAction) report(node, event, message string) {
	displayNode := node
	if action.service != nil {
		displayNode = firstMaaRuntimeLabel(action.service.resolveMaaNodeLabel(nil, node), node)
	}
	if strings.HasSuffix(event, ".Failed") {
		autoLog.Sugar.Errorf("Maa [%s] %s", displayNode, message)
	} else {
		autoLog.Sugar.Infof("Maa [%s] %s", displayNode, message)
	}
	if action.service != nil {
		action.service.appendActiveAsyncEvent(event, node, message)
	}
}

func autoWindowAlias(nodeID string) string {
	alias := strings.TrimSpace(nodeID)
	alias = strings.NewReplacer(" ", "_", ".", "_", "/", "_", "\\", "_").Replace(alias)
	if alias == "" {
		return "window_auto"
	}
	return "window_" + alias
}

func decodeAcquireWindowParam(raw string) (normalizedAcquireWindowParam, error) {
	return decodeAcquireWindowParamValue(raw)
}

func decodeAcquireWindowParamValue(value interface{}) (normalizedAcquireWindowParam, error) {
	var param acquireWindowParam
	raw, err := windowActionParamJSON(value)
	if err != nil {
		return normalizedAcquireWindowParam{}, err
	}
	if err = json.Unmarshal(raw, &param); err != nil {
		return normalizedAcquireWindowParam{}, err
	}
	param.Alias = strings.TrimSpace(param.Alias)
	if param.Alias == "" {
		param.Alias = "window_auto"
	}
	if len(param.Alias) > 64 {
		return normalizedAcquireWindowParam{}, errors.New("窗口别名不能超过 64 个字符")
	}

	// 旧 startIfMissing 没有 launch 时仍保持等待窗口的兼容行为。
	policy := strings.ToLower(strings.TrimSpace(param.MatchPolicy))
	if policy == "" {
		policy = "best"
	}
	if policy != "best" && policy != "unique" {
		return normalizedAcquireWindowParam{}, errors.New("窗口匹配策略必须是 best 或 unique")
	}
	var launch *startProcessParam
	if param.Launch != nil && strings.TrimSpace(param.Launch.Executable) != "" {
		launch = &startProcessParam{Executable: param.Launch.Executable, Arguments: append([]string(nil), param.Launch.Arguments...), WorkingDir: param.Launch.WorkingDirectory}
		if err = validateStartProcessParam(launch); err != nil {
			return normalizedAcquireWindowParam{}, fmt.Errorf("自动启动配置不可用: %w", err)
		}
	}

	selector := param.Selector
	if strings.TrimSpace(selector.LaunchStepID) == "" {
		selector.LaunchStepID = param.LaunchStepID
	}
	if strings.TrimSpace(selector.ProcessName) == "" {
		selector.ProcessName = param.ProcessName
	}
	if strings.TrimSpace(selector.WindowName) == "" {
		selector.WindowName = param.WindowName
	}
	if strings.TrimSpace(selector.ClassName) == "" {
		selector.ClassName = param.ClassName
	}
	selector.Source = strings.ToLower(strings.TrimSpace(selector.Source))
	if selector.Source == "" {
		switch {
		case selector.LaunchStepID != "":
			selector.Source = "launchstep"
		case launch != nil:
			selector.Source = "launchexecutable"
		default:
			selector.Source = "foreground"
		}
	}
	if selector.Source != "foreground" && selector.Source != "launchstep" && selector.Source != "launchexecutable" && selector.Source != "selector" {
		return normalizedAcquireWindowParam{}, errors.New("窗口自动获取来源必须是 foreground、launchStep 或 selector")
	}
	selector.LaunchStepID = strings.TrimSpace(selector.LaunchStepID)
	selector.ProcessName = strings.TrimSpace(selector.ProcessName)
	selector.WindowName = strings.TrimSpace(selector.WindowName)
	selector.ClassName = strings.TrimSpace(selector.ClassName)
	// 嵌入式启动模式用启动器进程名做初始筛选，启动后允许子进程窗口接管。
	if launch != nil && selector.ProcessName == "" && selector.LaunchStepID == "" && selector.Source == "launchexecutable" {
		selector.ProcessName = filepath.Base(launch.Executable)
	}
	if launch != nil && param.StartIfMissing && selector.LaunchStepID != "" {
		return normalizedAcquireWindowParam{}, errors.New("自动启动配置不能同时关联其他启动步骤")
	}
	if selector.LaunchStepID == "" && selector.ProcessName == "" && selector.WindowName == "" && selector.ClassName == "" && selector.Source != "foreground" && selector.Source != "launchstep" && selector.Source != "launchexecutable" {
		return normalizedAcquireWindowParam{}, errWindowSelectorMissing
	}

	timeout := time.Duration(param.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = defaultAcquireWindowTimeout
	}
	if timeout > maxAcquireWindowTimeout {
		return normalizedAcquireWindowParam{}, fmt.Errorf("获取窗口超时不能超过 %s", maxAcquireWindowTimeout)
	}
	poll := time.Duration(param.PollIntervalMs) * time.Millisecond
	if poll <= 0 {
		poll = defaultWindowPollInterval
	}
	if poll < minWindowPollInterval || poll > maxWindowPollInterval {
		return normalizedAcquireWindowParam{}, fmt.Errorf("轮询间隔必须在 %d 到 %d 毫秒之间", minWindowPollInterval.Milliseconds(), maxWindowPollInterval.Milliseconds())
	}
	stability := defaultWindowStability
	if param.StabilityMs != nil {
		if *param.StabilityMs < 0 {
			return normalizedAcquireWindowParam{}, errors.New("窗口稳定等待不能小于 0 毫秒")
		}
		stability = time.Duration(*param.StabilityMs) * time.Millisecond
	} else {
		// 旧流程没有稳定等待字段，查找超时较短时自动缩短，避免升级后无法运行。
		available := timeout - poll
		if available <= 0 {
			stability = 0
		} else if stability > available {
			stability = available
		}
	}
	if stability > maxWindowStability {
		return normalizedAcquireWindowParam{}, fmt.Errorf("窗口稳定等待不能超过 %s", maxWindowStability)
	}
	if stability >= timeout {
		return normalizedAcquireWindowParam{}, errors.New("窗口稳定等待必须小于查找超时")
	}

	return normalizedAcquireWindowParam{
		Alias:                 param.Alias,
		Selector:              selector,
		StartIfMissing:        param.StartIfMissing && launch != nil,
		Launch:                launch,
		MatchPolicy:           policy,
		IncludeChildProcesses: param.IncludeChildProcesses,
		Timeout:               timeout,
		PollInterval:          poll,
		Stability:             stability,
		Restore:               boolValue(param.Restore, true),
		// ScreenDC 是前台采集方案，旧流程中的 activate=false 只能兼容读取，不能关闭前台要求。
		Activate: true,
	}, nil
}

func decodeSwitchWindowParam(raw string) (switchWindowParam, error) {
	return decodeSwitchWindowParamValue(raw)
}

func decodeSwitchWindowParamValue(value interface{}) (switchWindowParam, error) {
	var param switchWindowParam
	raw, err := windowActionParamJSON(value)
	if err != nil {
		return switchWindowParam{}, err
	}
	if err = json.Unmarshal(raw, &param); err != nil {
		return switchWindowParam{}, err
	}
	param.Alias = strings.TrimSpace(param.Alias)
	if param.Alias == "" {
		if !switchWindowParamHasSelector(param) {
			return switchWindowParam{}, errWindowAliasRequired
		}
		param.Alias = switchWindowParamAlias(param)
	}
	return param, nil
}

// switchWindowParamHasSelector 判断切换动作是否携带了直接窗口选择器。
func switchWindowParamHasSelector(param switchWindowParam) bool {
	selector := param.Selector
	return strings.TrimSpace(param.WindowHandle) != "" ||
		param.WindowPID != 0 ||
		strings.TrimSpace(selector.Handle) != "" ||
		selector.PID != 0 ||
		strings.TrimSpace(selector.Title) != "" ||
		strings.TrimSpace(selector.Class) != "" ||
		strings.TrimSpace(selector.Process) != "" ||
		strings.TrimSpace(selector.WindowHandle) != "" ||
		selector.WindowPID != 0 ||
		strings.TrimSpace(selector.WindowName) != "" ||
		strings.TrimSpace(selector.ClassName) != "" ||
		strings.TrimSpace(selector.ProcessName) != ""
}

// switchWindowParamAlias 为没有显式别名的直接选择器生成稳定的运行时别名。
func switchWindowParamAlias(param switchWindowParam) string {
	selector := param.Selector
	seed := strings.TrimSpace(param.WindowHandle)
	if seed == "" {
		seed = strings.TrimSpace(selector.Handle)
	}
	if seed == "" {
		seed = strings.TrimSpace(selector.WindowHandle)
	}
	if seed == "" && param.WindowPID != 0 {
		seed = fmt.Sprintf("pid_%d", param.WindowPID)
	}
	if seed == "" && selector.PID != 0 {
		seed = fmt.Sprintf("pid_%d", selector.PID)
	}
	if seed == "" {
		seed = firstMaaRuntimeLabel(selector.Title, selector.WindowName, selector.Process, selector.ProcessName, "selected")
	}
	return autoWindowAlias(seed)
}

// switchWindowSelector 将直接选择器转换为运行时可重复匹配的窗口条件。
func switchWindowSelector(param switchWindowParam) (windowSelector, uintptr, uint32, bool, error) {
	selector := param.Selector
	handleValue := strings.TrimSpace(param.WindowHandle)
	if handleValue == "" {
		handleValue = strings.TrimSpace(selector.Handle)
	}
	if handleValue == "" {
		handleValue = strings.TrimSpace(selector.WindowHandle)
	}
	var handle uintptr
	if handleValue != "" {
		parsed, err := strconv.ParseUint(handleValue, 0, 64)
		if err != nil || parsed == 0 || uint64(uintptr(parsed)) != parsed {
			return windowSelector{}, 0, 0, false, fmt.Errorf("窗口句柄格式无效: %s", handleValue)
		}
		handle = uintptr(parsed)
	}
	pid := param.WindowPID
	if pid == 0 {
		pid = selector.PID
	}
	if pid == 0 {
		pid = selector.WindowPID
	}
	windowName := strings.TrimSpace(selector.Title)
	if windowName == "" {
		windowName = strings.TrimSpace(selector.WindowName)
	}
	className := strings.TrimSpace(selector.Class)
	if className == "" {
		className = strings.TrimSpace(selector.ClassName)
	}
	processName := strings.TrimSpace(selector.Process)
	if processName == "" {
		processName = strings.TrimSpace(selector.ProcessName)
	}
	hasSelector := handle != 0 || pid != 0 || windowName != "" || className != "" || processName != ""
	return windowSelector{
		Source:      "selector",
		ProcessName: processName,
		WindowName:  windowName,
		ClassName:   className,
	}, handle, pid, hasSelector, nil
}

func windowActionParamJSON(value interface{}) ([]byte, error) {
	switch typed := value.(type) {
	case string:
		if strings.TrimSpace(typed) == "" {
			return nil, errors.New("动作参数不能为空")
		}
		return []byte(strings.TrimSpace(typed)), nil
	case []byte:
		return typed, nil
	default:
		return json.Marshal(typed)
	}
}

func boolValue(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}

func (s *Service) acquireAndBindWindow(ctx *maa.Context, param normalizedAcquireWindowParam) error {
	if ctx == nil {
		return errors.New("Maa 上下文不可用")
	}
	candidate, err := s.waitForWindowCandidate(param)
	if err != nil {
		return err
	}
	return s.bindWindowCandidate(ctx, param, candidate)
}

// bindWindowCandidate 为动态获取和直接选择共用 Controller 创建、激活和 Tasker 绑定流程。
func (s *Service) bindWindowCandidate(ctx *maa.Context, param normalizedAcquireWindowParam, candidate runtimeWindowCandidate) error {
	if ctx == nil || candidate.Window == nil {
		return errors.New("Maa 窗口上下文不可用")
	}
	controller, err := newConnectedWin32Controller(candidate.Window.Handle)
	if err != nil {
		return fmt.Errorf("创建窗口 %s 的 Maa Controller 失败: %w", candidate.Window.WindowName, err)
	}
	// 查找和连接之间再次检查停止，避免取消后仍绑定新窗口。
	if s.pipelineStopRequested() {
		inactiveAndDestroyController(controller)
		return errors.New("获取窗口已停止")
	}
	if !focusConnectedWin32Controller(controller, candidate.Window.Handle) {
		inactiveAndDestroyController(controller)
		return fmt.Errorf(
			"目标窗口激活失败: title=%q process=%q pid=%d，请确认 ABGI 与目标程序位于同一桌面且权限级别一致",
			candidate.Window.WindowName,
			candidate.Process.ProcessName,
			candidate.Process.PID,
		)
	}
	target := &runtimeWindowTarget{
		Alias:                 param.Alias,
		Selector:              param.Selector,
		IncludeChildProcesses: param.IncludeChildProcesses,
		Timeout:               param.Timeout,
		PollInterval:          param.PollInterval,
		Stability:             param.Stability,
		Restore:               param.Restore,
		Activate:              param.Activate,
		StartIfMissing:        param.StartIfMissing,
		Launch:                param.Launch,
		MatchPolicy:           param.MatchPolicy,
		SkipHiddenFallback:    param.SkipHiddenFallback,
		Controller:            controller,
		Handle:                candidate.Window.Handle,
		Title:                 candidate.Window.WindowName,
		ClassName:             candidate.Window.ClassName,
		PID:                   candidate.Process.PID,
		ParentPID:             candidate.Process.ParentPID,
		ProcessName:           candidate.Process.ProcessName,
	}
	if err = s.bindRuntimeWindow(ctx.GetTasker(), target); err != nil {
		inactiveAndDestroyController(controller)
		return err
	}
	return nil
}

func (s *Service) switchAndBindWindow(ctx *maa.Context, param switchWindowParam) (bool, error) {
	if ctx == nil {
		return false, errors.New("Maa 上下文不可用")
	}
	// 新版切换动作可以直接携带窗口句柄和选择器，不必依赖前置获取窗口节点。
	if switchWindowParamHasSelector(param) {
		selector, expectedHandle, expectedPID, hasSelector, err := switchWindowSelector(param)
		if err != nil {
			return false, err
		}
		if !hasSelector {
			return false, errWindowSelectorMissing
		}
		normalized := normalizedAcquireWindowParam{
			Alias:          param.Alias,
			Selector:       selector,
			ExpectedHandle: expectedHandle,
			ExpectedPID:    expectedPID,
			// 直接选择器来自可用窗口扫描，失效后只按稳定字段查找可见窗口。
			SkipHiddenFallback: true,
			MatchPolicy:        "best",
			Timeout:            defaultAcquireWindowTimeout,
			PollInterval:       defaultWindowPollInterval,
			Stability:          0,
			Restore:            boolValue(param.Restore, true),
			Activate:           true,
		}
		// 精确句柄存在时优先相信 HWND 与 PID，避免进程元数据读取失败阻断已选窗口。
		findParam := normalized
		if expectedHandle != 0 {
			findParam.Selector.ProcessName = ""
			findParam.Selector.WindowName = ""
			findParam.Selector.ClassName = ""
		}
		candidate, _, findErr := findRuntimeWindowCandidate(findParam, nil, 0)
		reacquired := false
		// 句柄失效时去掉句柄约束，使用同一组 PID、标题、类名和进程名重新查找。
		if findErr != nil && expectedHandle != 0 && (selector.ProcessName != "" || selector.WindowName != "" || selector.ClassName != "" || expectedPID != 0) {
			findParam.ExpectedHandle = 0
			findParam.Selector = selector
			// 进程重启后 PID 可能变化，存在标题、类名或进程名时允许按这些稳定信息重获窗口。
			if selector.ProcessName != "" || selector.WindowName != "" || selector.ClassName != "" {
				findParam.ExpectedPID = 0
			}
			candidate, _, findErr = findRuntimeWindowCandidate(findParam, nil, 0)
			reacquired = findErr == nil
			// WPF 等框架可能每次启动都生成新的窗口类名，类名失效时退回标题和进程名。
			if findErr != nil && selector.ClassName != "" && (selector.ProcessName != "" || selector.WindowName != "") {
				findParam.Selector.ClassName = ""
				candidate, _, findErr = findRuntimeWindowCandidate(findParam, nil, 0)
				reacquired = findErr == nil
			}
		}
		if findErr != nil {
			return false, findErr
		}
		if err = s.bindWindowCandidate(ctx, normalized, candidate); err != nil {
			return false, err
		}
		return reacquired, nil
	}
	s.mu.Lock()
	target := s.windowTargets[param.Alias]
	s.mu.Unlock()
	if target == nil {
		return false, fmt.Errorf("窗口别名未登记: %s，请先执行获取窗口步骤", param.Alias)
	}
	restore := boolValue(param.Restore, target.Restore)
	// ScreenDC 与 Seize 都要求目标处于前台，旧参数中的 activate=false 只能兼容读取。
	activate := true
	if runtimeWindowTargetReady(target, restore) && target.Controller.Connected() {
		if activate && !focusConnectedWin32Controller(target.Controller, target.Handle) {
			return false, fmt.Errorf("切换到窗口 %s 后激活失败，请确认权限级别一致或手动切换窗口", target.Title)
		}
		if err := s.bindExistingRuntimeWindow(ctx.GetTasker(), target); err != nil {
			return false, err
		}
		return false, nil
	}

	autoLog.Sugar.Infof("Maa 窗口句柄失效，按原选择器重新获取: alias=%s", target.Alias)
	// 自动启动目标允许应用重启后更换 PID，旧流程继续锁定原进程。
	expectedPID := target.PID
	if target.StartIfMissing && target.Launch != nil {
		expectedPID = 0
	}
	err := s.acquireAndBindWindow(ctx, normalizedAcquireWindowParam{
		Alias:                 target.Alias,
		Selector:              target.Selector,
		ExpectedPID:           expectedPID,
		StartIfMissing:        target.StartIfMissing,
		Launch:                target.Launch,
		MatchPolicy:           target.MatchPolicy,
		IncludeChildProcesses: target.IncludeChildProcesses,
		SkipHiddenFallback:    target.SkipHiddenFallback,
		Timeout:               target.Timeout,
		PollInterval:          target.PollInterval,
		Stability:             target.Stability,
		Restore:               restore,
		Activate:              activate,
	})
	return true, err
}

func (s *Service) bindRuntimeWindow(tasker *maa.Tasker, target *runtimeWindowTarget) error {
	if tasker == nil || target == nil || target.Controller == nil {
		return errors.New("Maa 窗口 Controller 不可用")
	}
	if err := tasker.BindController(target.Controller); err != nil {
		return fmt.Errorf("动态绑定窗口 Controller 失败: %w", err)
	}

	s.mu.Lock()
	if s.windowTargets == nil {
		s.windowTargets = make(map[string]*runtimeWindowTarget)
	}
	previous := s.windowTargets[target.Alias]
	baseController := s.baseCtrl
	s.windowTargets[target.Alias] = target
	s.ctrl = target.Controller
	s.windowHandle = target.Handle
	s.windowTitle = target.Title
	s.currentWindowAlias = target.Alias
	s.mu.Unlock()

	if previous != nil && previous.Controller != nil && previous.Controller != target.Controller && previous.Controller != baseController {
		inactiveAndDestroyController(previous.Controller)
	}
	autoLog.Sugar.Infof("Maa 动态绑定窗口成功: alias=%s pid=%d process=%s title=%s stability=%dms", target.Alias, target.PID, target.ProcessName, target.Title, target.Stability.Milliseconds())
	return nil
}

func (s *Service) bindExistingRuntimeWindow(tasker *maa.Tasker, target *runtimeWindowTarget) error {
	if tasker == nil || target == nil || target.Controller == nil {
		return errors.New("Maa 窗口 Controller 不可用")
	}
	if err := tasker.BindController(target.Controller); err != nil {
		return fmt.Errorf("切换窗口 Controller 失败: %w", err)
	}
	s.mu.Lock()
	s.ctrl = target.Controller
	s.windowHandle = target.Handle
	s.windowTitle = target.Title
	s.currentWindowAlias = target.Alias
	s.mu.Unlock()
	autoLog.Sugar.Infof("Maa 已切换窗口: alias=%s pid=%d process=%s title=%s", target.Alias, target.PID, target.ProcessName, target.Title)
	return nil
}

func (s *Service) waitForWindowCandidate(param normalizedAcquireWindowParam) (runtimeWindowCandidate, error) {
	deadline := time.Now().Add(param.Timeout)
	trackedPIDs := make(map[uint32]bool)
	var launchPID uint32
	var lastDetail string
	var stableCandidate runtimeWindowCandidate
	var stableSince time.Time
	started := false
	for {
		if !time.Now().Before(deadline) {
			return runtimeWindowCandidate{}, windowCandidateTimeoutError(param, lastDetail)
		}
		if s.pipelineStopRequested() {
			return runtimeWindowCandidate{}, errors.New("获取窗口已停止")
		}
		if param.Selector.LaunchStepID != "" {
			if executable := s.launchedProcessExecutable(param.Selector.LaunchStepID); executable != "" {
				param.FallbackProcessName = filepath.Base(executable)
				param.FallbackExecutable = executable
			}
			if pid := s.launchedProcessPID(param.Selector.LaunchStepID); pid != 0 {
				launchPID = pid
				trackedPIDs[pid] = true
				if processes, processErr := snapshotWindowProcesses(); processErr == nil {
					if _, alive := processes[pid]; !alive {
						if executable := s.launchedProcessExecutable(param.Selector.LaunchStepID); executable != "" {
							param.FallbackProcessName = filepath.Base(executable)
							param.FallbackExecutable = executable
						}
					}
				}
			} else if param.FallbackExecutable != "" {
				lastDetail = "启动程序可能使用了已有单实例，按同一 exe 查找窗口"
			} else if len(trackedPIDs) == 0 {
				lastDetail = "关联的启动步骤尚未产生进程 PID: " + param.Selector.LaunchStepID
			}
		}
		candidate, detail, err := findRuntimeWindowCandidate(param, trackedPIDs, launchPID)
		// unique 策略遇到多候选立即失败，避免自动启动重复实例。
		if errors.Is(err, errWindowAmbiguous) {
			return runtimeWindowCandidate{}, errors.New(detail)
		}
		if errors.Is(err, errWindowNotFound) && !strings.HasPrefix(detail, "读取进程信息失败") && param.StartIfMissing && param.Launch != nil && !started {
			if processSelectorExists(param.Selector) {
				lastDetail = "目标进程已存在但窗口尚未出现，继续等待"
			} else {
				launchParam := *param.Launch
				launchParam.Wait = false
				launchParam.StartDelay = 0
				result, launchErr := executeStartProcess(launchParam, func(event, _, message string) { logMaaRuntimeEvent(event, param.Alias, message) })
				if launchErr != nil {
					return runtimeWindowCandidate{}, fmt.Errorf("自动启动窗口失败: %w", launchErr)
				}
				started = true
				launchPID = uint32(result.PID)
				trackedPIDs[launchPID] = true
				lastDetail = fmt.Sprintf("已启动目标程序 PID=%d，等待窗口就绪", result.PID)
			}
		}
		now := time.Now()
		ready := false
		if err == nil {
			requiredStability := runtimeWindowCandidateStability(param, candidate, launchPID)
			if requiredStability <= 0 {
				ready = true
			} else if sameRuntimeWindowCandidate(stableCandidate, candidate) {
				if now.Sub(stableSince) >= requiredStability {
					ready = true
				}
			} else {
				stableCandidate = candidate
				stableSince = now
			}
			if launchPID != 0 && param.IncludeChildProcesses && candidate.LaunchDepth == 0 && requiredStability > param.Stability {
				lastDetail = fmt.Sprintf("已匹配启动器窗口 %q，正在等待子进程主窗口，最长 %d 毫秒", candidate.Window.WindowName, requiredStability.Milliseconds())
			} else {
				lastDetail = fmt.Sprintf("已匹配窗口 %q，正在等待标题和尺寸稳定 %d 毫秒", candidate.Window.WindowName, requiredStability.Milliseconds())
			}
		} else {
			stableCandidate = runtimeWindowCandidate{}
			stableSince = time.Time{}
			if detail != "没有匹配窗口" || lastDetail == "" {
				lastDetail = detail
			}
		}
		if !now.Before(deadline) {
			return runtimeWindowCandidate{}, windowCandidateTimeoutError(param, lastDetail)
		}
		if ready {
			return candidate, nil
		}

		delay := param.PollInterval
		if stableCandidate.Window != nil {
			requiredStability := runtimeWindowCandidateStability(param, stableCandidate, launchPID)
			remainingStability := requiredStability - now.Sub(stableSince)
			if remainingStability > 0 && remainingStability < delay {
				delay = remainingStability
			}
		}
		if remainingTimeout := time.Until(deadline); remainingTimeout < delay {
			delay = remainingTimeout
		}
		if delay > 0 {
			time.Sleep(delay)
		}
	}
}

func windowCandidateTimeoutError(param normalizedAcquireWindowParam, lastDetail string) error {
	selector := describeWindowSelector(param.Selector)
	if param.ExpectedPID != 0 {
		selector += fmt.Sprintf(", 原进程 PID=%d", param.ExpectedPID)
	}
	if lastDetail != "" {
		return fmt.Errorf("获取窗口超时: %s，最近状态: %s", selector, lastDetail)
	}
	return fmt.Errorf("获取窗口超时: %s", selector)
}

func sameRuntimeWindowCandidate(left, right runtimeWindowCandidate) bool {
	if left.Window == nil || right.Window == nil {
		return false
	}
	return left.Window.Handle == right.Window.Handle &&
		left.Window.WindowName == right.Window.WindowName &&
		left.Window.ClassName == right.Window.ClassName &&
		left.Process.PID == right.Process.PID &&
		left.Metrics.ClientWidth == right.Metrics.ClientWidth &&
		left.Metrics.ClientHeight == right.Metrics.ClientHeight
}

func runtimeWindowCandidateStability(param normalizedAcquireWindowParam, candidate runtimeWindowCandidate, launchPID uint32) time.Duration {
	stability := param.Stability
	// 启动器自己的窗口通常先出现，短暂稳定不代表真正的子进程主窗口已经就绪。
	if launchPID != 0 && param.IncludeChildProcesses && candidate.Process.PID == launchPID && launchRootCandidateGrace > stability {
		return launchRootCandidateGrace
	}
	return stability
}

func findRuntimeWindowCandidate(param normalizedAcquireWindowParam, trackedPIDs map[uint32]bool, launchPID uint32) (runtimeWindowCandidate, string, error) {
	processes, _ := snapshotWindowProcesses()
	selector := param.Selector
	if param.FallbackProcessName != "" {
		selector.Source = "launchexecutable"
		selector.LaunchStepID = ""
		selector.ProcessName = param.FallbackProcessName
	}
	if selector.Source == "foreground" {
		foreground := foregroundDesktopWindowHandle()
		if foreground == nil {
			return runtimeWindowCandidate{}, "当前没有可用的前台窗口", errWindowNotFound
		}
		windows, err := maa.FindDesktopWindows()
		if err != nil {
			return runtimeWindowCandidate{}, err.Error(), err
		}
		for _, window := range windows {
			if uintptr(window.Handle) != uintptr(foreground) {
				continue
			}
			process := windowProcessMetadata(window.Handle, processes)
			metrics, ok := getDesktopWindowMetrics(window.Handle)
			if !ok || !metrics.usable() {
				return runtimeWindowCandidate{}, "当前前台窗口不可用", errWindowNotFound
			}
			return runtimeWindowCandidate{Window: window, Metrics: metrics, Process: process, LaunchDepth: -1}, "", nil
		}
		return runtimeWindowCandidate{}, "当前前台窗口不是 Maa 可枚举的顶层窗口", errWindowNotFound
	}
	if param.Selector.LaunchStepID != "" {
		// launchStep 模式严格限制在启动进程树内，不能误接管其它前台窗口。
		if launchPID == 0 && len(trackedPIDs) == 0 {
			return runtimeWindowCandidate{}, "关联的启动步骤尚未产生进程 PID", errWindowNotFound
		}
	}

	if param.IncludeChildProcesses {
		expandTrackedProcessIDs(processes, trackedPIDs)
	}
	windows, err := maa.FindDesktopWindows()
	if err != nil {
		return runtimeWindowCandidate{}, err.Error(), err
	}
	candidates := make([]runtimeWindowCandidate, 0)
	matched := 0
	for _, window := range windows {
		// 编辑期预览可指定精确句柄，避免同类窗口被模糊条件误选。
		if param.ExpectedHandle != 0 && uintptr(window.Handle) != param.ExpectedHandle {
			continue
		}
		process := windowProcessMetadata(window.Handle, processes)
		if param.FallbackExecutable != "" {
			if process.ProcessPath == "" || !fuzzyProcessPathMatch(process.ProcessPath, param.FallbackExecutable) {
				continue
			}
		}
		if !windowMatchesSelector(window, process, selector, trackedPIDs, param.ExpectedPID) {
			continue
		}
		matched++
		metrics, ok := getDesktopWindowMetrics(window.Handle)
		if !ok {
			continue
		}
		if !metrics.usable() && metrics.restorable() && param.Restore {
			if !restoreDesktopWindow(window.Handle) {
				continue
			}
			metrics, ok = waitDesktopWindowUsable(window.Handle, time.Second)
		}
		if !ok || !metrics.usable() {
			continue
		}
		candidates = append(candidates, runtimeWindowCandidate{
			Window:      window,
			Metrics:     metrics,
			Process:     process,
			LaunchDepth: processDescendantDepth(processes, process.PID, launchPID),
		})
	}
	// 直接窗口选择不进入逐个恢复隐藏窗口的兜底分支，避免失效句柄导致长时间串行等待。
	if len(candidates) == 0 && !param.SkipHiddenFallback {
		if hiddenCandidates := findHiddenRuntimeWindowCandidates(param, processes, trackedPIDs, launchPID); len(hiddenCandidates) > 0 {
			candidates = hiddenCandidates
		}
	}
	if len(candidates) == 0 {
		if matched > 0 {
			return runtimeWindowCandidate{}, fmt.Sprintf("已匹配 %d 个窗口，但窗口当前不可用", matched), errors.New("匹配窗口不可用")
		}
		if len(trackedPIDs) > 0 || param.FallbackExecutable != "" {
			return runtimeWindowCandidate{}, "程序可能已在托盘运行，但没有可恢复窗口，请先从托盘菜单打开主窗口", errWindowNotFound
		}
		return runtimeWindowCandidate{}, "没有匹配窗口", errWindowNotFound
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return runtimeWindowCandidatePreferred(candidates[i], candidates[j], param, launchPID)
	})
	if param.MatchPolicy == "unique" && len(candidates) > 1 {
		return runtimeWindowCandidate{}, fmt.Sprintf("唯一匹配要求仅有一个窗口，当前匹配到 %d 个", len(candidates)), errWindowAmbiguous
	}
	return candidates[0], "", nil
}

// processSelectorExists 检测已有同名进程，避免 startIfMissing 重复启动隐藏实例。
func fuzzyProcessPathMatch(path, executable string) bool {
	left, err := filepath.Abs(path)
	if err != nil {
		left = path
	}
	right, err := filepath.Abs(executable)
	if err != nil {
		right = executable
	}
	return strings.EqualFold(filepath.Clean(left), filepath.Clean(right))
}

func findHiddenRuntimeWindowCandidates(param normalizedAcquireWindowParam, processes map[uint32]windowProcessInfo, trackedPIDs map[uint32]bool, launchPID uint32) []runtimeWindowCandidate {
	enumerated, err := enumerateTopLevelWindows()
	if err != nil {
		return nil
	}
	candidates := make([]runtimeWindowCandidate, 0)
	for _, item := range enumerated {
		if item.Handle == nil {
			continue
		}
		process := windowProcessMetadata(item.Handle, processes)
		if param.ExpectedPID != 0 && process.PID != param.ExpectedPID {
			continue
		}
		if param.FallbackExecutable != "" && (process.ProcessPath == "" || !fuzzyProcessPathMatch(process.ProcessPath, param.FallbackExecutable)) {
			continue
		}
		if param.Selector.LaunchStepID != "" && !trackedPIDs[process.PID] && param.FallbackExecutable == "" {
			continue
		}
		metrics, ok := getDesktopWindowMetrics(item.Handle)
		if !ok || !metrics.restorable() {
			continue
		}
		if param.Restore && !restoreDesktopWindow(item.Handle) {
			continue
		}
		metrics, ok = waitDesktopWindowUsable(item.Handle, time.Second)
		if !ok {
			continue
		}
		windows, findErr := maa.FindDesktopWindows()
		if findErr != nil {
			continue
		}
		for _, window := range windows {
			if uintptr(window.Handle) != uintptr(item.Handle) {
				continue
			}
			if !windowMatchesSelector(window, process, param.Selector, trackedPIDs, param.ExpectedPID) && param.FallbackExecutable == "" {
				continue
			}
			candidates = append(candidates, runtimeWindowCandidate{Window: window, Metrics: metrics, Process: process, LaunchDepth: processDescendantDepth(processes, process.PID, launchPID)})
		}
	}
	return candidates
}

func processSelectorExists(selector windowSelector) bool {
	if selector.ProcessName == "" {
		return false
	}
	processes, err := snapshotWindowProcesses()
	if err != nil {
		return false
	}
	for _, process := range processes {
		if fuzzyProcessNameMatch(process.ProcessName, selector.ProcessName) {
			return true
		}
	}
	return false
}

func processDescendantDepth(processes map[uint32]windowProcessInfo, pid, rootPID uint32) int {
	if pid == 0 || rootPID == 0 {
		return -1
	}
	visited := make(map[uint32]bool)
	for depth, current := 0, pid; current != 0 && !visited[current]; depth++ {
		if current == rootPID {
			return depth
		}
		visited[current] = true
		process, ok := processes[current]
		if !ok {
			break
		}
		current = process.ParentPID
	}
	return -1
}

func runtimeWindowCandidatePreferred(left, right runtimeWindowCandidate, param normalizedAcquireWindowParam, launchPID uint32) bool {
	if launchPID != 0 && param.IncludeChildProcesses {
		leftChild := left.LaunchDepth > 0
		rightChild := right.LaunchDepth > 0
		if leftChild != rightChild {
			return leftChild
		}
		foreground := foregroundDesktopWindowHandle()
		if foreground != nil {
			leftForeground := uintptr(left.Window.Handle) == uintptr(foreground)
			rightForeground := uintptr(right.Window.Handle) == uintptr(foreground)
			if leftForeground != rightForeground {
				return leftForeground
			}
		}
	}
	leftScore := runtimeWindowCandidateScore(left, param.Selector)
	rightScore := runtimeWindowCandidateScore(right, param.Selector)
	if leftScore != rightScore {
		return leftScore > rightScore
	}
	return left.Metrics.clientArea() > right.Metrics.clientArea()
}

func windowMatchesSelector(window *maa.DesktopWindow, process windowProcessInfo, selector windowSelector, trackedPIDs map[uint32]bool, expectedPID uint32) bool {
	if expectedPID != 0 && process.PID != expectedPID {
		return false
	}
	if selector.WindowName != "" && !fuzzyWindowFieldMatch(window.WindowName, selector.WindowName) {
		return false
	}
	if selector.ClassName != "" && !fuzzyWindowFieldMatch(window.ClassName, selector.ClassName) {
		return false
	}
	if selector.Source == "launchexecutable" && len(trackedPIDs) > 0 && selector.ProcessName != "" {
		// 启动程序可能把 UI 交给子进程；进程树已锁定时不再要求窗口自身匹配启动器进程名。
	} else if selector.ProcessName != "" && !fuzzyProcessNameMatch(process.ProcessName, selector.ProcessName) {
		return false
	}
	if selector.LaunchStepID != "" && !trackedPIDs[process.PID] {
		if selector.Source != "launchstep" || selector.ProcessName == "" {
			return false
		}
	}
	return true
}

func runtimeWindowCandidateScore(candidate runtimeWindowCandidate, selector windowSelector) int {
	score := 0
	if selector.WindowName != "" {
		score += fuzzyWindowFieldScore(candidate.Window.WindowName, selector.WindowName) * 100
	}
	if selector.ProcessName != "" {
		score += fuzzyProcessNameScore(candidate.Process.ProcessName, selector.ProcessName) * 10
	}
	if selector.ClassName != "" {
		score += fuzzyWindowFieldScore(candidate.Window.ClassName, selector.ClassName)
	}
	return score
}

func runtimeWindowTargetReady(target *runtimeWindowTarget, restore bool) bool {
	if target == nil || target.Handle == nil || target.Controller == nil {
		return false
	}
	if target.PID != 0 {
		var currentPID uint32
		_, _ = winapi.GetWindowThreadProcessId(winapi.HWND(uintptr(target.Handle)), &currentPID)
		if currentPID != target.PID {
			return false
		}
	}
	metrics, ok := getDesktopWindowMetrics(target.Handle)
	if ok && !metrics.usable() && metrics.restorable() && restore {
		if !restoreDesktopWindow(target.Handle) {
			return false
		}
		metrics, ok = waitDesktopWindowUsable(target.Handle, time.Second)
	}
	return ok && metrics.usable()
}

func newConnectedWin32Controller(handle unsafe.Pointer) (*maa.Controller, error) {
	controller, err := newPreparedWin32Controller(handle)
	if err != nil {
		return nil, err
	}
	if !controller.PostConnect().Wait().Success() || !controller.Connected() {
		inactiveAndDestroyController(controller)
		return nil, errors.New("窗口 Controller 连接失败")
	}
	return controller, nil
}

// focusConnectedWin32Controller 先使用 Win32 前台切换，再让 ScreenDC 触发运行库自身的前台恢复逻辑。
func focusConnectedWin32Controller(controller *maa.Controller, handle unsafe.Pointer) bool {
	if focusDesktopWindow(handle) {
		return true
	}
	if controller == nil || !controller.Connected() {
		return false
	}
	_ = controller.PostScreencap().Wait().Success()
	focused := focusDesktopWindow(handle)
	if !focused {
		inactivateController(controller)
	}
	return focused
}

func (s *Service) recordLaunchedProcess(stepID string, pid uint32) {
	stepID = strings.TrimSpace(stepID)
	if stepID == "" || pid == 0 {
		return
	}
	s.mu.Lock()
	if s.launchedProcesses == nil {
		s.launchedProcesses = make(map[string]uint32)
	}
	s.launchedProcesses[stepID] = pid
	s.mu.Unlock()
}

func (s *Service) recordLaunchedExecutable(stepID, executable string) {
	stepID = strings.TrimSpace(stepID)
	executable = strings.TrimSpace(executable)
	if stepID == "" || executable == "" {
		return
	}
	s.mu.Lock()
	if s.launchedExecutables == nil {
		s.launchedExecutables = make(map[string]string)
	}
	s.launchedExecutables[stepID] = executable
	s.mu.Unlock()
}

func (s *Service) launchedProcessExecutable(stepID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.launchedExecutables[strings.TrimSpace(stepID)]
}

func (s *Service) beginPipelineRun() error {
	s.mu.Lock()
	tasker := s.tasker
	baseController := s.baseCtrl
	baseWindowTitle := s.baseWindowTitle
	baseWindowHandle := s.baseWindowHandle
	previousTargets := s.windowTargets
	s.mu.Unlock()

	if tasker != nil && baseController != nil {
		if err := tasker.BindController(baseController); err != nil {
			return fmt.Errorf("恢复 Maa 初始 Controller 失败: %w", err)
		}
	}

	s.mu.Lock()
	s.windowTargets = make(map[string]*runtimeWindowTarget)
	s.launchedProcesses = make(map[string]uint32)
	s.launchedExecutables = make(map[string]string)
	s.ctrl = baseController
	s.windowTitle = baseWindowTitle
	s.windowHandle = baseWindowHandle
	s.currentWindowAlias = ""
	// 准备阶段收到的停止请求必须保留到 PostTask 前的最终检查。
	if !s.runPreparing {
		s.stopRequested = false
	}
	s.nodeLabels = make(map[string]string)
	s.activeNodeID = ""
	s.activeNodeLabel = ""
	s.activeFailedPath = ""
	s.taskNodes = make(map[uint64]string)
	s.mu.Unlock()

	controllers := make(map[*maa.Controller]struct{})
	for _, target := range previousTargets {
		if target != nil && target.Controller != nil && target.Controller != baseController {
			controllers[target.Controller] = struct{}{}
		}
	}
	for controller := range controllers {
		inactiveAndDestroyController(controller)
	}
	return nil
}

func (s *Service) pipelineStopRequested() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stopRequested
}

func (s *Service) launchedProcessPID(stepID string) uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.launchedProcesses[strings.TrimSpace(stepID)]
}

func snapshotWindowProcesses() (map[uint32]windowProcessInfo, error) {
	result := make(map[uint32]windowProcessInfo)
	snapshot, err := winapi.CreateToolhelp32Snapshot(winapi.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return result, err
	}
	defer winapi.CloseHandle(snapshot)

	var entry winapi.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err = winapi.Process32First(snapshot, &entry); err != nil {
		return result, err
	}
	for {
		result[entry.ProcessID] = windowProcessInfo{
			PID:         entry.ProcessID,
			ParentPID:   entry.ParentProcessID,
			ProcessName: winapi.UTF16ToString(entry.ExeFile[:]),
			ProcessPath: processImagePath(entry.ProcessID),
		}
		if err = winapi.Process32Next(snapshot, &entry); err != nil {
			if errors.Is(err, winapi.ERROR_NO_MORE_FILES) {
				return result, nil
			}
			return result, err
		}
	}
}

func processImagePath(pid uint32) string {
	handle, err := winapi.OpenProcess(winapi.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer winapi.CloseHandle(handle)
	buffer := make([]uint16, winapi.MAX_PATH)
	size := uint32(len(buffer))
	if err := winapi.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return ""
	}
	return strings.TrimSpace(winapi.UTF16ToString(buffer[:size]))
}

func windowProcessMetadata(handle unsafe.Pointer, processes map[uint32]windowProcessInfo) windowProcessInfo {
	var pid uint32
	if handle != nil {
		_, _ = winapi.GetWindowThreadProcessId(winapi.HWND(uintptr(handle)), &pid)
	}
	if process, ok := processes[pid]; ok {
		return process
	}
	return windowProcessInfo{PID: pid}
}

func expandTrackedProcessIDs(processes map[uint32]windowProcessInfo, tracked map[uint32]bool) {
	for changed := true; changed; {
		changed = false
		for pid, process := range processes {
			if !tracked[pid] && tracked[process.ParentPID] {
				tracked[pid] = true
				changed = true
			}
		}
	}
}

func describeWindowSelector(selector windowSelector) string {
	parts := make([]string, 0, 4)
	if selector.LaunchStepID != "" {
		parts = append(parts, "启动步骤="+selector.LaunchStepID)
	}
	if selector.ProcessName != "" {
		parts = append(parts, "进程="+selector.ProcessName)
	}
	if selector.WindowName != "" {
		parts = append(parts, "标题="+selector.WindowName)
	}
	if selector.ClassName != "" {
		parts = append(parts, "类名="+selector.ClassName)
	}
	return strings.Join(parts, ", ")
}

func runtimeWindowAliases(targets map[string]*runtimeWindowTarget) []string {
	aliases := make([]string, 0, len(targets))
	for alias := range targets {
		aliases = append(aliases, alias)
	}
	sort.Strings(aliases)
	return aliases
}

// ensurePipelineRunController 仅为流程内管理窗口或纯启动程序任务自动准备空控制器。
func (s *Service) ensurePipelineRunController(entry string, override interface{}) error {
	content := pipelineOverrideContent(override)
	if len(content) == 0 {
		return nil
	}
	requirements := analyzePipelineRunRequirements(content, entry)
	s.mu.Lock()
	initialized := s.tasker != nil && s.tasker.Initialized()
	controller := strings.ToLower(strings.TrimSpace(s.cfg.Controller))
	s.mu.Unlock()
	if initialized && requirements.HasPipelineTarget && controller == "adb" {
		return errors.New("首版不支持在同一 Pipeline 中混合 ADB 与 Windows 多窗口目标")
	}
	if requirements.TargetMode == pipelineTargetModeExternal {
		if !initialized || controller == "blank" || controller == "none" || controller == "pipeline" {
			return errors.New("当前 Pipeline 需要外部目标，请先连接 Windows 窗口或 ADB 设备")
		}
		return nil
	}
	if initialized {
		if controller == "blank" || controller == "none" || controller == "pipeline" {
			return nil
		}
	}
	cfg := config.Cfg.Maa
	cfg.Controller = "blank"
	cfg.WindowName = ""
	return s.Init(cfg)
}

func pipelineCanRunWithBlank(content map[string]interface{}, entry string) bool {
	return analyzePipelineRunRequirements(content, entry).TargetMode == pipelineTargetModeNone
}

func pipelineOverrideContent(override interface{}) map[string]interface{} {
	var content map[string]interface{}
	switch typed := override.(type) {
	case map[string]interface{}:
		content = typed
	case json.RawMessage:
		_ = json.Unmarshal(typed, &content)
	case []byte:
		_ = json.Unmarshal(typed, &content)
	case string:
		_ = json.Unmarshal([]byte(typed), &content)
	default:
		raw, err := json.Marshal(typed)
		if err == nil {
			_ = json.Unmarshal(raw, &content)
		}
	}
	if nested, ok := content["content"].(map[string]interface{}); ok {
		return nested
	}
	return content
}

func windowsDLLVersion(path string) (string, error) {
	var zero winapi.Handle
	size, err := winapi.GetFileVersionInfoSize(path, &zero)
	if err != nil {
		return maaDLLExportedVersion(path)
	}
	if size == 0 {
		return maaDLLExportedVersion(path)
	}
	buffer := make([]byte, size)
	if err = winapi.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&buffer[0])); err != nil {
		return maaDLLExportedVersion(path)
	}
	var fixedInfo *winapi.VS_FIXEDFILEINFO
	fixedInfoSize := uint32(unsafe.Sizeof(*fixedInfo))
	if err = winapi.VerQueryValue(unsafe.Pointer(&buffer[0]), `\`, unsafe.Pointer(&fixedInfo), &fixedInfoSize); err != nil {
		return maaDLLExportedVersion(path)
	}
	if fixedInfo == nil {
		return maaDLLExportedVersion(path)
	}
	return fmt.Sprintf("%d.%d.%d.%d",
		(fixedInfo.FileVersionMS>>16)&0xffff,
		fixedInfo.FileVersionMS&0xffff,
		(fixedInfo.FileVersionLS>>16)&0xffff,
		fixedInfo.FileVersionLS&0xffff,
	), nil
}

// maaDLLExportedVersion 在 DLL 没有 Windows 文件版本资源时直接读取 MaaVersion 导出函数。
func maaDLLExportedVersion(path string) (string, error) {
	module, err := winapi.LoadLibraryEx(path, 0, winapi.LOAD_WITH_ALTERED_SEARCH_PATH)
	if err != nil {
		return "", err
	}
	defer winapi.FreeLibrary(module)
	procedure, err := winapi.GetProcAddress(module, "MaaVersion")
	if err != nil {
		return "", err
	}
	var readVersion func() string
	purego.RegisterFunc(&readVersion, procedure)
	version := strings.TrimSpace(readVersion())
	if version == "" {
		return "", errors.New("MaaVersion 返回空版本")
	}
	return version, nil
}

// pipelineUsesDynamicWindow 从指定入口保守遍历成功和失败分支，判断是否由 Pipeline 自己获取窗口。
func pipelineUsesDynamicWindow(content map[string]interface{}, entry string) bool {
	return analyzePipelineRunRequirements(content, entry).TargetMode == pipelineTargetModePipeline
}
