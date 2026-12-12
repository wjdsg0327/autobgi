package MaaRuntime

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"auto-bgi/autoLog"
	"auto-bgi/config"

	maa "github.com/MaaXYZ/maa-framework-go/v4"
	"github.com/MaaXYZ/maa-framework-go/v4/controller/win32"
	"github.com/gin-gonic/gin"
	winapi "golang.org/x/sys/windows"
)

type Service struct {
	mu                  sync.Mutex
	runMu               sync.Mutex
	taskPostMu          sync.Mutex
	tasker              *maa.Tasker
	ctrl                *maa.Controller
	baseCtrl            *maa.Controller
	baseWindowTitle     string
	baseWindowHandle    unsafe.Pointer
	res                 *maa.Resource
	cfg                 config.MaaConfig
	windowTitle         string
	windowHandle        unsafe.Pointer
	windowTargets       map[string]*runtimeWindowTarget
	launchedProcesses   map[string]uint32
	launchedExecutables map[string]string
	currentWindowAlias  string
	stopRequested       bool
	runPreparing        bool
	nodeLabels          map[string]string
	activeNodeID        string
	activeNodeLabel     string
	activeFailedPath    string
	taskNodes           map[uint64]string
	lastEntry           string
	lastStatus          string
	lastDetail          string
	lastError           string
	lastRunAt           time.Time
	activeAsyncJob      string
	activeTaskID        uint64
	activeTaskDone      chan struct{}
}

type RunRequest struct {
	Entry    string      `json:"entry"`
	Override interface{} `json:"override"`
	Async    bool        `json:"async"`
}

type StopRequest struct {
	JobID string `json:"jobId"`
}

type PipelineSaveRequest struct {
	File    string          `json:"file"`
	Content json.RawMessage `json:"content"`
}

type ocrModelInfo struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	HasDet  bool   `json:"hasDet"`
	HasRec  bool   `json:"hasRec"`
	HasKeys bool   `json:"hasKeys"`
}

type desktopWindowMetrics struct {
	WindowX      int32
	WindowY      int32
	WindowWidth  int32
	WindowHeight int32
	ClientWidth  int32
	ClientHeight int32
	Visible      bool
	Minimized    bool
}

type win32EnumeratedWindow struct {
	Handle unsafe.Pointer
	PID    uint32
}

type desktopWindowSelector struct {
	Handle      uintptr
	PID         uint32
	WindowName  string
	ClassName   string
	ProcessName string
	Legacy      bool
}

type win32WindowCandidate struct {
	window      *maa.DesktopWindow
	metrics     desktopWindowMetrics
	process     windowProcessInfo
	score       int
	exactHandle bool
}

type win32Rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

var DefaultService = &Service{}

var (
	user32                        = winapi.NewLazySystemDLL("user32.dll")
	procGetClientRect             = user32.NewProc("GetClientRect")
	procGetForegroundWindow       = user32.NewProc("GetForegroundWindow")
	procGetWindowRect             = user32.NewProc("GetWindowRect")
	procGetAncestor               = user32.NewProc("GetAncestor")
	procAttachThreadInput         = user32.NewProc("AttachThreadInput")
	procIsIconic                  = user32.NewProc("IsIconic")
	procIsWindow                  = user32.NewProc("IsWindow")
	procIsWindowVisible           = user32.NewProc("IsWindowVisible")
	procSetActiveWindow           = user32.NewProc("SetActiveWindow")
	procSetFocus                  = user32.NewProc("SetFocus")
	procSetForegroundWindow       = user32.NewProc("SetForegroundWindow")
	procSetWindowPos              = user32.NewProc("SetWindowPos")
	procShowWindowAsync           = user32.NewProc("ShowWindowAsync")
	procSwitchToThisWindow        = user32.NewProc("SwitchToThisWindow")
	minWin32ClientWidth     int32 = 320
	minWin32ClientHeight    int32 = 180
	preferredWin32Capture         = win32.ScreencapScreenDC
)

var ocrModelCache = struct {
	sync.Mutex
	models []ocrModelInfo
	root   string
	expire time.Time
}{}

const (
	swRestore                   uintptr = 9
	swShowWindow                uintptr = 5
	attachThreadInputAttach     uintptr = 1
	attachThreadInputDetach     uintptr = 0
	swpNoSize                   uintptr = 0x0001
	swpNoMove                   uintptr = 0x0002
	swpShowWindow               uintptr = 0x0040
	swpAsyncWindowPos           uintptr = 0x4000
	gaRoot                      uintptr = 2
	launchedPipelineTargetWait          = 30 * time.Second
	maaPostStopTaskEntry                = "MaaTaskerPostStop"
	maaTaskCallbackDrainTimeout         = 5 * time.Second
)

func InitHandler(c *gin.Context) {
	cfg := config.Cfg.Maa
	_ = c.ShouldBindJSON(&cfg)
	if cfg.LibDir == "" {
		cfg = config.Cfg.Maa
	}
	if !DefaultService.runMu.TryLock() {
		c.JSON(http.StatusConflict, gin.H{"status": "error", "message": "Maa 任务运行中，不能重新初始化", "data": DefaultService.Status()})
		return
	}
	defer DefaultService.runMu.Unlock()

	if err := DefaultService.Init(cfg); err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error(), "data": DefaultService.Status()})
		return
	}
	c.JSON(200, gin.H{"status": "success", "message": "Maa 初始化成功", "data": DefaultService.Status()})
}

func StatusHandler(c *gin.Context) {
	c.JSON(200, gin.H{"status": "success", "data": DefaultService.Status()})
}

func RunHandler(c *gin.Context) {
	var req RunRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"status": "error", "message": "参数格式错误: " + err.Error()})
		return
	}
	if req.Async {
		AsyncRunRequest(req, c)
		return
	}
	detail, err := DefaultService.Run(strings.TrimSpace(req.Entry), req.Override)
	if err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error(), "data": DefaultService.Status()})
		return
	}
	c.JSON(200, gin.H{"status": "success", "message": "Maa 任务执行完成", "data": detail})
}

func RunPipeline(windowName string, pipelineName string, entry string) (gin.H, error) {
	return DefaultService.RunPipeline(windowName, pipelineName, entry)
}

func RunPipelineWithConfig(runCfg PipelineRunConfig) (gin.H, error) {
	return DefaultService.RunPipelineWithConfig(runCfg)
}

func StopHandler(c *gin.Context) {
	var req StopRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "参数格式错误: " + err.Error()})
		return
	}
	jobID := strings.TrimSpace(req.JobID)
	if jobID != "" {
		accepted, err := requestMaaJobStop(jobID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": err.Error()})
			return
		}
		if !accepted {
			c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Maa 任务已结束", "data": DefaultService.Status()})
			return
		}
	}
	if err := DefaultService.StopTaskForJob(jobID); err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error(), "data": DefaultService.Status()})
		return
	}
	c.JSON(200, gin.H{"status": "success", "message": "已发送停止请求", "data": DefaultService.Status()})
}

func ShutdownHandler(c *gin.Context) {
	DefaultService.Shutdown()
	c.JSON(200, gin.H{"status": "success", "message": "Maa 运行时已释放", "data": DefaultService.Status()})
}

func ScreenshotHandler(c *gin.Context) {
	data, err := DefaultService.Screenshot()
	if err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error(), "data": DefaultService.Status()})
		return
	}
	c.JSON(200, gin.H{"status": "success", "data": data})
}

func WindowsHandler(c *gin.Context) {
	if err := ensureFramework(config.Cfg.Maa); err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}
	desktopWindows, err := maa.FindDesktopWindows()
	if err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}

	processes, _ := snapshotWindowProcesses()
	data := make([]gin.H, 0, len(desktopWindows))
	for _, w := range desktopWindows {
		metrics, metricsOK := getDesktopWindowMetrics(w.Handle)
		process := windowProcessMetadata(w.Handle, processes)
		usable := metricsOK && metrics.usable()
		available := metricsOK && (usable || metrics.restorable())
		data = append(data, gin.H{
			"handle":       formatDesktopWindowHandle(w.Handle),
			"className":    w.ClassName,
			"windowName":   w.WindowName,
			"windowX":      metrics.WindowX,
			"windowY":      metrics.WindowY,
			"windowWidth":  metrics.WindowWidth,
			"windowHeight": metrics.WindowHeight,
			"clientWidth":  metrics.ClientWidth,
			"clientHeight": metrics.ClientHeight,
			"visible":      metrics.Visible,
			"minimized":    metrics.Minimized,
			"usable":       usable,
			"available":    available,
			"pid":          process.PID,
			"parentPid":    process.ParentPID,
			"processName":  process.ProcessName,
		})
	}
	c.JSON(200, gin.H{"status": "success", "data": data})
}

func AdbDevicesHandler(c *gin.Context) {
	if err := ensureFramework(config.Cfg.Maa); err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}
	devices, err := findAdbDevices(config.Cfg.Maa.AdbPath)
	if err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}

	data := make([]gin.H, 0, len(devices))
	for _, d := range devices {
		data = append(data, gin.H{
			"name":            d.Name,
			"adbPath":         d.AdbPath,
			"address":         d.Address,
			"screencapMethod": d.ScreencapMethod.String(),
			"inputMethod":     d.InputMethod.String(),
			"config":          d.Config,
		})
	}
	c.JSON(200, gin.H{"status": "success", "data": data})
}

func ImageListHandler(c *gin.Context) {
	root, err := imageRoot()
	if err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}

	var files []string
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") {
			if d.IsDir() && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".png" && ext != ".jpg" && ext != ".jpeg" && ext != ".webp" && ext != ".bmp" {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}

	sort.Strings(files)
	c.JSON(200, gin.H{"status": "success", "data": files})
}

func OcrModelListHandler(c *gin.Context) {
	models, err := listOcrModels()
	if err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(200, gin.H{"status": "success", "data": models})
}

func listOcrModels() ([]ocrModelInfo, error) {
	root, err := ocrModelRoot()
	if err != nil {
		return nil, err
	}

	now := time.Now()
	ocrModelCache.Lock()
	if root == ocrModelCache.root && now.Before(ocrModelCache.expire) && ocrModelCache.models != nil {
		models := append([]ocrModelInfo(nil), ocrModelCache.models...)
		ocrModelCache.Unlock()
		return models, nil
	}
	ocrModelCache.Unlock()

	models := make([]ocrModelInfo, 0)
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") {
			if path != root {
				return filepath.SkipDir
			}
			return nil
		}
		if path == root {
			return nil
		}

		hasDet := regularFileExists(filepath.Join(path, "det.onnx"))
		hasRec := regularFileExists(filepath.Join(path, "rec.onnx"))
		hasKeys := regularFileExists(filepath.Join(path, "keys.txt"))
		if !hasDet && !hasRec {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		value := filepath.ToSlash(rel)
		models = append(models, ocrModelInfo{
			Name:    value,
			Value:   value,
			HasDet:  hasDet,
			HasRec:  hasRec,
			HasKeys: hasKeys,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(models, func(i, j int) bool {
		return models[i].Name < models[j].Name
	})

	ocrModelCache.Lock()
	ocrModelCache.root = root
	ocrModelCache.models = append([]ocrModelInfo(nil), models...)
	ocrModelCache.expire = now.Add(2 * time.Minute)
	ocrModelCache.Unlock()
	return models, nil
}

func PipelineListHandler(c *gin.Context) {
	root, err := pipelineRoot()
	if err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}

	var files []string
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") {
			if d.IsDir() && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !strings.HasSuffix(strings.ToLower(name), ".json") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}

	sort.Strings(files)
	c.JSON(200, gin.H{"status": "success", "data": files})
}

func PipelineReadHandler(c *gin.Context) {
	content, file, firstEntry, err := readPipelineContentWithEntry(c.Query("file"))
	if err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}
	requestedEntry := strings.TrimSpace(c.Query("entry"))
	if requestedEntry == "" {
		requestedEntry = defaultPipelineEntryWithFirst(content, firstEntry)
	}
	requirements := analyzePipelineRunRequirements(content, requestedEntry)
	var responseContent interface{} = content
	if path, pathErr := pipelineFilePath(file); pathErr == nil {
		if raw, readErr := os.ReadFile(path); readErr == nil {
			// RawMessage 让响应保留 Pipeline 源文件的节点顺序。
			responseContent = json.RawMessage(raw)
		}
	}
	c.JSON(200, gin.H{"status": "success", "data": gin.H{
		"file":            file,
		"content":         responseContent,
		"entry":           requirements.Entry,
		"runRequirements": requirements,
	}})
}

func PipelineSaveHandler(c *gin.Context) {
	var req PipelineSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"status": "error", "message": "参数格式错误: " + err.Error()})
		return
	}
	resourceDir := strings.TrimSpace(config.Cfg.Maa.ResourceDir)
	if resourceDir == "" {
		resourceDir = "MaaResources"
	}
	if err := validateMaaPipelineBundleWithOverride(resourceDir, normalizedPipelineFile(req.File), req.Content); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	if err := writePipelineDocument(req.File, req.Content); err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(200, gin.H{"status": "success", "message": "Pipeline 已保存"})
}

func OptionReadHandler(c *gin.Context) {
	content, err := readMaaOption()
	if err != nil {
		c.JSON(400, gin.H{"status": "error", "message": "读取 Maa 基础选项失败: " + err.Error()})
		return
	}
	c.JSON(200, gin.H{"status": "success", "data": content})
}

func OptionSaveHandler(c *gin.Context) {
	var content map[string]interface{}
	if err := c.ShouldBindJSON(&content); err != nil {
		c.JSON(400, gin.H{"status": "error", "message": "Maa 基础选项 JSON 解析失败: " + err.Error()})
		return
	}

	normalized := normalizeMaaOption(content)
	if err := writeMaaOption(normalized); err != nil {
		c.JSON(400, gin.H{"status": "error", "message": "保存 Maa 基础选项失败: " + err.Error()})
		return
	}
	if maa.IsInited() {
		if err := applyMaaGlobalOptions(normalized); err != nil {
			c.JSON(400, gin.H{"status": "error", "message": "应用 Maa 基础选项失败: " + err.Error()})
			return
		}
	}
	c.JSON(200, gin.H{"status": "success", "message": "Maa 基础选项已保存", "data": normalized})
}

func (s *Service) Init(cfg config.MaaConfig) error {
	return s.InitWithDesktopWindow(cfg, desktopWindowSelector{})
}

// InitWithDesktopWindow 在普通配置之外保留页面选中的窗口身份。
func (s *Service) InitWithDesktopWindow(cfg config.MaaConfig, selector desktopWindowSelector) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	normalized, err := normalizeConfig(cfg)
	if err != nil {
		s.recordErrorLocked(err)
		return err
	}

	s.destroyLocked()

	if err = ensureFramework(normalized); err != nil {
		s.recordErrorLocked(err)
		return err
	}
	optionJSON, err := maaOptionJSON()
	if err != nil {
		err = fmt.Errorf("Maa toolkit 配置读取失败: %w", err)
		s.recordErrorLocked(err)
		return err
	}
	if err = maa.ConfigInitOption(normalized.UserDir, optionJSON); err != nil {
		err = fmt.Errorf("Maa toolkit 配置初始化失败: %w", err)
		s.recordErrorLocked(err)
		return err
	}

	if err = validateMaaPipelineBundle(normalized.ResourceDir); err != nil {
		s.recordErrorLocked(err)
		return err
	}

	ctrl, windowTitle, windowHandle, err := createController(normalized, selector)
	if err != nil {
		s.recordErrorLocked(err)
		return err
	}
	if !ctrl.PostConnect().Wait().Success() {
		inactiveAndDestroyController(ctrl)
		err = fmt.Errorf("Maa controller 连接失败")
		s.recordErrorLocked(err)
		return err
	}

	res, err := maa.NewResource()
	if err != nil {
		inactiveAndDestroyController(ctrl)
		s.recordErrorLocked(err)
		return err
	}
	_ = res.UseAutoExecutionProvider()
	if !res.PostBundle(normalized.ResourceDir).Wait().Success() {
		res.Destroy()
		inactiveAndDestroyController(ctrl)
		err = fmt.Errorf("Maa 资源加载失败: %s", normalized.ResourceDir)
		s.recordErrorLocked(err)
		return err
	}
	// 资源加载完成后注册受限的本地进程动作，避免 Pipeline 通过 Shell 执行任意命令。
	if err = res.RegisterCustomAction(startProcessActionName, startProcessAction{service: s}); err != nil {
		res.Destroy()
		inactiveAndDestroyController(ctrl)
		s.recordErrorLocked(err)
		return err
	}
	// 获取与切换窗口动作在 Pipeline 执行期间同步重绑同一个 Tasker。
	if err = res.RegisterCustomAction(acquireWindowActionName, acquireWindowAction{service: s}); err != nil {
		res.Destroy()
		inactiveAndDestroyController(ctrl)
		s.recordErrorLocked(err)
		return err
	}
	if err = res.RegisterCustomAction(switchWindowActionName, switchWindowAction{service: s}); err != nil {
		res.Destroy()
		inactiveAndDestroyController(ctrl)
		s.recordErrorLocked(err)
		return err
	}
	// 注册可读快捷键动作，按键释放由动作自身保证。
	if err = res.RegisterCustomAction(hotkeyActionName, hotkeyAction{service: s}); err != nil {
		res.Destroy()
		inactiveAndDestroyController(ctrl)
		s.recordErrorLocked(err)
		return err
	}

	if err = res.RegisterCustomAction(focusedClickActionName, focusedClickAction{service: s}); err != nil {
		res.Destroy()
		inactiveAndDestroyController(ctrl)
		s.recordErrorLocked(err)
		return err
	}

	tasker, err := maa.NewTasker()
	if err != nil {
		res.Destroy()
		inactiveAndDestroyController(ctrl)
		s.recordErrorLocked(err)
		return err
	}
	if err = tasker.BindController(ctrl); err != nil {
		tasker.Destroy()
		res.Destroy()
		inactiveAndDestroyController(ctrl)
		s.recordErrorLocked(err)
		return err
	}
	if err = tasker.BindResource(res); err != nil {
		tasker.Destroy()
		res.Destroy()
		inactiveAndDestroyController(ctrl)
		s.recordErrorLocked(err)
		return err
	}
	if !tasker.Initialized() {
		tasker.Destroy()
		res.Destroy()
		inactiveAndDestroyController(ctrl)
		err = fmt.Errorf("Maa tasker 初始化失败")
		s.recordErrorLocked(err)
		return err
	}
	// SDK sink 在任务和节点状态变化时回调，用于驱动异步任务的实时进度。
	tasker.OnTaskerTask(func(status maa.EventStatus, detail maa.TaskerTaskDetail) {
		s.onTaskerTaskEvent(status, detail)
	})
	tasker.OnNodePipelineNodeInContext(s.onPipelineNodeEvent)
	tasker.OnNodeRecognitionInContext(s.onRecognitionEvent)
	tasker.OnNodeActionInContext(s.onActionEvent)

	s.tasker = tasker
	s.ctrl = ctrl
	s.baseCtrl = ctrl
	s.baseWindowTitle = windowTitle
	s.baseWindowHandle = windowHandle
	s.res = res
	s.cfg = normalized
	s.windowTitle = windowTitle
	s.windowHandle = windowHandle
	s.windowTargets = make(map[string]*runtimeWindowTarget)
	s.launchedProcesses = make(map[string]uint32)
	s.launchedExecutables = make(map[string]string)
	s.currentWindowAlias = ""
	if !s.runPreparing {
		s.stopRequested = false
	}
	s.nodeLabels = make(map[string]string)
	s.activeNodeID = ""
	s.activeNodeLabel = ""
	s.activeFailedPath = ""
	s.taskNodes = make(map[uint64]string)
	s.lastStatus = "initialized"
	s.lastError = ""
	autoLog.Sugar.Infof("Maa 初始化成功: controller=%s resource=%s", normalized.Controller, normalized.ResourceDir)
	return nil
}

func (s *Service) Run(entry string, override interface{}) (gin.H, error) {
	entry = strings.TrimSpace(entry)
	if entry == "" {
		return nil, fmt.Errorf("entry 不能为空")
	}
	if err := validatePipelineOverrideWindowAliasOrder(override, entry); err != nil {
		return nil, fmt.Errorf("Pipeline 预检失败: %w", err)
	}

	s.runMu.Lock()
	defer s.runMu.Unlock()
	s.beginRunPreparation("")
	defer s.finishRunPreparation("")
	if err := s.ensurePipelineRunController(entry, override); err != nil {
		return nil, err
	}
	if err := s.beginPipelineRun(); err != nil {
		return nil, err
	}

	return s.runInitialized(entry, override)
}

// RunAsyncJob 让异步 HTTP 任务与 Maa SDK 回调中的任务 ID 建立关联。
func (s *Service) RunAsyncJob(entry string, override interface{}, jobID string) (gin.H, error) {
	entry = strings.TrimSpace(entry)
	if entry == "" {
		return nil, fmt.Errorf("entry 不能为空")
	}
	if err := validatePipelineOverrideWindowAliasOrder(override, entry); err != nil {
		return nil, fmt.Errorf("Pipeline 预检失败: %w", err)
	}

	s.runMu.Lock()
	defer s.runMu.Unlock()
	s.beginRunPreparation(jobID)
	defer s.finishRunPreparation(jobID)
	if maaJobStopRequested(jobID) {
		return maaTaskStoppedResult()
	}
	if err := s.ensurePipelineRunController(entry, override); err != nil {
		return nil, err
	}
	if maaJobStopRequested(jobID) {
		return maaTaskStoppedResult()
	}
	if err := s.beginPipelineRun(); err != nil {
		return nil, err
	}
	if maaJobStopRequested(jobID) {
		s.mu.Lock()
		s.stopRequested = true
		s.mu.Unlock()
		return maaTaskStoppedResult()
	}
	return s.runInitialized(entry, override)
}

func (s *Service) RunPipeline(windowName string, pipelineName string, entry string) (gin.H, error) {
	return s.RunPipelineWithConfig(PipelineRunConfig{
		Controller:   "win32",
		WindowName:   windowName,
		PipelineName: pipelineName,
		Entry:        entry,
	})
}

// PipelineRunConfig 描述定时任务或工作台发起 Pipeline 运行时的目标配置。
// Controller 为空时按 win32 处理，保持旧调用方的默认行为。
type PipelineRunConfig struct {
	Controller   string
	WindowName   string
	AdbAddress   string
	AdbPath      string
	AgentPath    string
	PipelineName string
	Entry        string
}

// RunPipelineWithConfig 同时支持 Win32 窗口、ADB 设备和无需目标的启动程序 Pipeline。
func (s *Service) RunPipelineWithConfig(runCfg PipelineRunConfig) (gin.H, error) {
	if !config.Cfg.Maa.Enable {
		return nil, fmt.Errorf("Maa 功能未启用")
	}

	controller := strings.ToLower(strings.TrimSpace(runCfg.Controller))
	if controller == "" {
		controller = "win32"
	}
	windowName := strings.TrimSpace(runCfg.WindowName)
	adbAddress := strings.TrimSpace(runCfg.AdbAddress)
	pipelineName := strings.TrimSpace(runCfg.PipelineName)
	entry := strings.TrimSpace(runCfg.Entry)
	if pipelineName == "" {
		return nil, fmt.Errorf("Pipeline 名称不能为空")
	}

	content, file, firstEntry, err := readPipelineContentWithEntry(pipelineName)
	if err != nil {
		return nil, err
	}
	if entry == "" {
		entry = defaultPipelineEntryWithFirst(content, firstEntry)
	}
	if entry == "" {
		return nil, fmt.Errorf("Pipeline %s 没有可执行入口节点", file)
	}
	if _, ok := content[entry]; !ok {
		return nil, fmt.Errorf("Pipeline %s 不包含入口节点: %s", file, entry)
	}
	if err = validatePipelineWindowAliasOrder(content, entry); err != nil {
		return nil, fmt.Errorf("Pipeline %s 预检失败: %w", file, err)
	}
	requirements := analyzePipelineRunRequirements(content, entry)
	explicitPipelineController := controller == "blank" || controller == "none" || controller == "pipeline"
	if explicitPipelineController && requirements.TargetMode == pipelineTargetModeExternal {
		return nil, fmt.Errorf("Pipeline %s 需要外部目标，不能使用无目标控制方式", file)
	}
	if requirements.HasPipelineTarget && controller == "adb" {
		return nil, fmt.Errorf("首版不支持在同一 Pipeline 中混合 ADB 与 Windows 多窗口目标")
	}
	pipelineController := requirements.TargetMode != pipelineTargetModeExternal
	if pipelineController {
		controller = "blank"
		windowName = ""
	}
	launchPlan, launchEntry, err := parsePipelineStartProcessPlan(content[entry])
	if err != nil {
		return nil, err
	}
	if launchEntry && !pipelineController && len(launchPlan.Next) > 1 {
		return nil, fmt.Errorf("启动程序步骤有多个下一步，无法确定续跑入口")
	}
	if launchEntry && !pipelineController && len(launchPlan.Next) == 1 {
		if _, ok := content[launchPlan.Next[0]]; !ok {
			return nil, fmt.Errorf("启动程序步骤引用的下一节点不存在: %s", launchPlan.Next[0])
		}
	}
	targetRequired := !pipelineController && (!launchEntry || len(launchPlan.Next) == 1)
	if targetRequired {
		if controller == "adb" {
			if adbAddress == "" {
				return nil, fmt.Errorf("ADB 设备地址不能为空")
			}
		} else if windowName == "" {
			if launchEntry {
				return nil, fmt.Errorf("启动程序后的步骤需要填写窗口名称")
			}
			return nil, fmt.Errorf("窗口名称不能为空")
		}
	}

	s.runMu.Lock()
	defer s.runMu.Unlock()
	s.beginRunPreparation("")
	defer s.finishRunPreparation("")

	cfg := config.Cfg.Maa
	cfg.Controller = controller
	cfg.WindowName = windowName
	// 运行参数显式指定标题时，不沿用默认目标的类名和进程名，避免组合出无法命中的筛选条件。
	cfg.WindowClassName = ""
	cfg.ProcessName = ""
	cfg.AdbAddress = adbAddress
	if strings.TrimSpace(runCfg.AdbPath) != "" {
		cfg.AdbPath = strings.TrimSpace(runCfg.AdbPath)
	}
	if strings.TrimSpace(runCfg.AgentPath) != "" {
		cfg.AgentPath = strings.TrimSpace(runCfg.AgentPath)
	}
	if s.pipelineStopRequested() {
		return maaTaskStoppedResult()
	}
	if launchEntry && (!pipelineController || len(launchPlan.Next) == 0) {
		param := launchPlan.Param
		if param.Wait {
			param.Wait = false
			logMaaRuntimeEvent("Process.Start.WaitIgnored", entry, "连接目标前启动不会等待程序退出，已忽略等待设置")
		}
		launchResult, launchErr := executeStartProcess(param, func(event, _ string, message string) {
			logMaaRuntimeEvent(event, entry, message)
		})
		if launchErr != nil {
			s.recordError(launchErr)
			return gin.H{"pipeline": file, "entry": entry, "launch": launchResult}, launchErr
		}
		if s.pipelineStopRequested() {
			result, stopErr := maaTaskStoppedResult()
			result["pipeline"] = file
			result["entry"] = entry
			result["launch"] = launchResult
			return result, stopErr
		}
		if len(launchPlan.Next) == 0 {
			return gin.H{
				"success":    true,
				"message":    "Windows 程序已启动",
				"pipeline":   file,
				"entry":      entry,
				"launchOnly": true,
				"launch":     launchResult,
			}, nil
		}

		if err = s.waitForPipelineTarget(cfg, launchedPipelineTargetWait); err != nil {
			s.recordError(err)
			return gin.H{"pipeline": file, "entry": entry, "launch": launchResult}, err
		}
		if err = s.Init(cfg); err != nil {
			return gin.H{"pipeline": file, "entry": entry, "launch": launchResult}, err
		}
		if err = s.beginPipelineRun(); err != nil {
			return gin.H{"pipeline": file, "entry": entry, "launch": launchResult}, err
		}
		if launchResult.PID > 0 {
			s.recordLaunchedProcess(entry, uint32(launchResult.PID))
			s.recordLaunchedExecutable(entry, param.Executable)
		}
		result, runErr := s.runInitialized(launchPlan.Next[0], content)
		if result == nil {
			result = gin.H{}
		}
		result["pipeline"] = file
		result["controller"] = controller
		result["launchEntry"] = entry
		result["launch"] = launchResult
		if controller == "adb" {
			result["adbAddress"] = adbAddress
		} else {
			result["windowName"] = windowName
		}
		return result, runErr
	}
	if err = s.Init(cfg); err != nil {
		return nil, err
	}
	if err = s.beginPipelineRun(); err != nil {
		return nil, err
	}

	result, err := s.runInitialized(entry, content)
	if result != nil {
		result["pipeline"] = file
		result["controller"] = controller
		if controller == "adb" {
			result["adbAddress"] = adbAddress
		} else {
			result["windowName"] = windowName
		}
	}
	return result, err
}

func (s *Service) waitForPipelineTarget(cfg config.MaaConfig, timeout time.Duration) error {
	normalized, err := normalizeConfig(cfg)
	if err != nil {
		return err
	}
	if err = ensureFramework(normalized); err != nil {
		return err
	}
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		if s.pipelineStopRequested() {
			return errors.New("Maa 任务已停止")
		}
		lastErr = probePipelineTarget(normalized)
		if lastErr == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("程序已启动，但等待 Maa 目标超时: %w", lastErr)
		}
		time.Sleep(time.Second)
	}
}

func probePipelineTarget(cfg config.MaaConfig) error {
	if cfg.Controller == "adb" {
		devices, err := findAdbDevices(cfg.AdbPath)
		if err != nil {
			return err
		}
		for _, device := range devices {
			if cfg.AdbAddress == "" || device.Address == cfg.AdbAddress {
				return nil
			}
		}
		return fmt.Errorf("未发现 ADB 设备: %s", cfg.AdbAddress)
	}

	windows, err := maa.FindDesktopWindows()
	if err != nil {
		return err
	}
	processes, _ := snapshotWindowProcesses()
	selector := desktopWindowSelector{
		WindowName:  strings.TrimSpace(cfg.WindowName),
		ClassName:   strings.TrimSpace(cfg.WindowClassName),
		ProcessName: strings.TrimSpace(cfg.ProcessName),
	}
	selector.Legacy = selector.ClassName == "" && selector.ProcessName == ""
	matched := false
	for _, window := range windows {
		process := windowProcessMetadata(window.Handle, processes)
		if _, _, ok := desktopWindowSelectorScore(window, process, selector); !ok {
			continue
		}
		matched = true
		metrics, ok := getDesktopWindowMetrics(window.Handle)
		if ok && metrics.usable() {
			return nil
		}
		if ok && !metrics.usable() && metrics.restorable() {
			if restoreDesktopWindow(window.Handle) {
				if _, restored := waitDesktopWindowUsable(window.Handle, time.Second); restored {
					return nil
				}
			}
		}
	}
	if matched {
		return fmt.Errorf("Maa 目标窗口尚不可用: %s", describeDesktopWindowSelector(selector))
	}
	return fmt.Errorf("找不到 Maa 目标窗口: %s", describeDesktopWindowSelector(selector))
}

func (s *Service) runInitialized(entry string, override interface{}) (gin.H, error) {
	s.mu.Lock()
	tasker := s.tasker
	if tasker == nil || !tasker.Initialized() {
		s.mu.Unlock()
		return nil, fmt.Errorf("Maa 尚未初始化")
	}
	if tasker.Running() {
		s.mu.Unlock()
		return nil, fmt.Errorf("已有 Maa 任务正在运行")
	}
	s.mu.Unlock()

	if err := s.ensureWin32WindowReady(); err != nil {
		s.recordError(err)
		return nil, err
	}

	// 与 StopTaskForJob 串行化任务提交，避免停止请求落在 Running 检查与 PostTask 之间。
	s.taskPostMu.Lock()
	s.mu.Lock()
	tasker = s.tasker
	if tasker == nil || !tasker.Initialized() {
		s.mu.Unlock()
		s.taskPostMu.Unlock()
		return nil, fmt.Errorf("Maa 尚未初始化")
	}
	if tasker.Running() {
		s.mu.Unlock()
		s.taskPostMu.Unlock()
		return nil, fmt.Errorf("已有 Maa 任务正在运行")
	}
	if s.stopRequested {
		s.mu.Unlock()
		s.taskPostMu.Unlock()
		return maaTaskStoppedResult()
	}
	s.lastEntry = entry
	s.lastStatus = "running"
	s.lastError = ""
	s.lastRunAt = time.Now()
	entryLabel := firstMaaRuntimeLabel(maaOverrideNodeLabel(override, entry), entry)
	if s.nodeLabels == nil {
		s.nodeLabels = make(map[string]string)
	}
	s.nodeLabels[entry] = entryLabel
	s.activeNodeID = entry
	s.activeNodeLabel = entryLabel
	taskDone := make(chan struct{})
	s.activeTaskID = 0
	s.activeTaskDone = taskDone
	s.mu.Unlock()
	defer s.releaseActiveTaskWait(taskDone)
	defer s.inactivateControllers()

	autoLog.Sugar.Infof("Maa 开始执行任务: %s", entryLabel)

	var job *maa.TaskJob
	if override == nil {
		job = tasker.PostTask(entry)
	} else {
		job = tasker.PostTask(entry, override)
	}
	s.markRunSubmitted()
	s.taskPostMu.Unlock()
	job.Wait()
	// Maa v5 在停止时可能先让 Wait 返回 invalid，节点和 Tasker 终态会稍后回调。
	s.mu.Lock()
	shouldDrainCallbacks := s.stopRequested
	s.mu.Unlock()
	if shouldDrainCallbacks || job.Invalid() {
		select {
		case <-taskDone:
		case <-time.After(maaTaskCallbackDrainTimeout):
			autoLog.Sugar.Warnf("Maa 等待任务终态回调超时: entry=%s", entryLabel)
		}
	}

	detail, err := job.GetDetail()
	if err != nil {
		s.mu.Lock()
		stopped := s.stopRequested
		if stopped {
			s.lastStatus = "stopped"
			s.lastError = ""
		}
		s.mu.Unlock()
		if stopped {
			return gin.H{"entry": entry, "status": "stopped", "success": false}, errors.New("Maa 任务已停止")
		}
		s.recordError(err)
		return nil, err
	}

	s.mu.Lock()
	nodeID := strings.TrimSpace(s.activeNodeID)
	nodeLabel := firstMaaRuntimeLabel(s.activeNodeLabel, nodeID)
	windowAlias := strings.TrimSpace(s.currentWindowAlias)
	failedPath := strings.TrimSpace(s.activeFailedPath)
	stopped := s.stopRequested
	s.mu.Unlock()

	runStatus := detail.Status.String()
	if stopped {
		runStatus = "stopped"
	}
	result := gin.H{
		"id":      detail.ID,
		"entry":   detail.Entry,
		"status":  runStatus,
		"nodes":   len(detail.Nodes),
		"success": job.Success() && !stopped,
	}
	if nodeID != "" {
		result["nodeId"] = nodeID
		result["nodeLabel"] = nodeLabel
	}
	if windowAlias != "" {
		result["windowAlias"] = windowAlias
	}
	if failedPath != "" {
		result["failedPath"] = failedPath
	}

	failureMessage := ""
	if stopped {
		failureMessage = "Maa 任务已停止"
	} else if job.Failure() {
		if nodeLabel != "" {
			failureMessage = "Maa 任务执行失败: " + nodeLabel
		} else {
			failureMessage = "Maa 任务执行失败"
		}
		result["message"] = failureMessage
	}

	s.mu.Lock()
	s.lastStatus = runStatus
	s.lastDetail = fmt.Sprintf("entry=%s status=%s nodes=%d node=%s", detail.Entry, runStatus, len(detail.Nodes), firstMaaRuntimeLabel(nodeLabel, nodeID))
	if stopped {
		s.lastError = ""
	} else {
		s.lastError = failureMessage
	}
	s.mu.Unlock()

	if stopped {
		autoLog.Sugar.Warnf("Maa 任务结束: entry=%s status=%s node=%s message=%s", detail.Entry, runStatus, firstMaaRuntimeLabel(nodeLabel, nodeID), failureMessage)
		return result, errors.New(failureMessage)
	}
	if failureMessage != "" {
		autoLog.Sugar.Errorf("Maa 任务结束: entry=%s status=%s node=%s error=%s", detail.Entry, detail.Status.String(), firstMaaRuntimeLabel(nodeLabel, nodeID), failureMessage)
		return result, errors.New(failureMessage)
	}
	autoLog.Sugar.Infof("Maa 任务结束: entry=%s status=%s nodes=%d", detail.Entry, detail.Status.String(), len(detail.Nodes))
	return result, nil
}

// beginRunPreparation 登记任务准备期，使停止请求在 Controller 初始化期间也不会丢失。
func (s *Service) beginRunPreparation(jobID string) {
	s.mu.Lock()
	s.runPreparing = true
	s.stopRequested = false
	s.activeAsyncJob = strings.TrimSpace(jobID)
	s.mu.Unlock()
}

// markRunSubmitted 在 PostTask 与停止请求共用的临界区内结束准备期。
func (s *Service) markRunSubmitted() {
	s.mu.Lock()
	s.runPreparing = false
	s.mu.Unlock()
}

// finishRunPreparation 清理未能提交任务的准备状态，并隔离旧异步任务编号。
func (s *Service) finishRunPreparation(jobID string) {
	jobID = strings.TrimSpace(jobID)
	s.mu.Lock()
	s.runPreparing = false
	if jobID != "" && s.activeAsyncJob == jobID {
		s.activeAsyncJob = ""
	}
	s.mu.Unlock()
}

func (s *Service) StopTask() error {
	return s.StopTaskForJob("")
}

// StopTaskForJob 只停止指定的异步任务，避免迟到请求影响后续任务。
func (s *Service) StopTaskForJob(jobID string) error {
	jobID = strings.TrimSpace(jobID)
	s.taskPostMu.Lock()
	defer s.taskPostMu.Unlock()

	s.mu.Lock()
	if jobID == "" && s.activeAsyncJob != "" {
		s.mu.Unlock()
		return errors.New("停止异步 Maa 任务必须提供 jobId")
	}
	if jobID != "" && s.activeAsyncJob != jobID {
		s.mu.Unlock()
		return nil
	}
	tasker := s.tasker
	if tasker == nil {
		if s.runPreparing {
			s.stopRequested = true
			s.mu.Unlock()
			return nil
		}
		s.mu.Unlock()
		if jobID != "" {
			return nil
		}
		return fmt.Errorf("Maa 尚未初始化")
	}
	if !tasker.Running() {
		// 任务可能正处于 Controller 准备阶段，提交前会读取该标记并取消。
		if jobID != "" || s.runPreparing {
			s.stopRequested = true
		}
		s.mu.Unlock()
		return nil
	}
	s.stopRequested = true
	// 在任务归属校验仍受保护时投递停止动作，避免迟到请求跨过任务切换边界。
	stopJob := tasker.PostStop()
	s.mu.Unlock()
	if !stopJob.Wait().Success() {
		return fmt.Errorf("Maa 停止任务失败")
	}
	return nil
}

func maaTaskStoppedResult() (gin.H, error) {
	return gin.H{"status": "stopped", "success": false}, errors.New("Maa 任务已停止")
}

func (s *Service) Screenshot() (gin.H, error) {
	if !s.runMu.TryLock() {
		return nil, fmt.Errorf("Maa 任务运行中，不能单独测试截图")
	}
	defer s.runMu.Unlock()

	if err := s.ensureWin32WindowReady(); err != nil {
		s.recordError(err)
		return nil, err
	}

	s.mu.Lock()
	controller := s.ctrl
	initialized := s.tasker != nil && s.tasker.Initialized()
	s.mu.Unlock()
	if controller == nil || !initialized {
		return nil, fmt.Errorf("Maa 尚未初始化")
	}
	defer inactivateController(controller)
	if !controller.PostScreencap().Wait().Success() {
		return nil, fmt.Errorf("Maa 窗口截图失败")
	}

	img, err := controller.CacheImage()
	if err != nil {
		return nil, fmt.Errorf("读取 Maa 窗口截图失败: %w", err)
	}
	if img == nil {
		return nil, fmt.Errorf("Maa 窗口截图为空")
	}

	var buf bytes.Buffer
	if err = png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("编码 Maa 窗口截图失败: %w", err)
	}

	bounds := img.Bounds()
	encoded := base64.StdEncoding.EncodeToString(buf.Bytes())
	return gin.H{
		"mimeType": "image/png",
		"base64":   encoded,
		"dataUrl":  "data:image/png;base64," + encoded,
		"width":    bounds.Dx(),
		"height":   bounds.Dy(),
	}, nil
}

func (s *Service) Shutdown() {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.destroyLocked()
	s.lastStatus = "shutdown"
}

func (s *Service) Status() gin.H {
	s.mu.Lock()
	defer s.mu.Unlock()

	running := false
	initialized := s.tasker != nil && s.tasker.Initialized()
	if s.tasker != nil {
		running = s.tasker.Running()
	}

	version := ""
	if maa.IsInited() {
		version = maa.Version()
	}
	cfg := s.cfg
	if cfg.LibDir == "" {
		cfg = config.Cfg.Maa
	}
	activated := initialized
	if initialized && (cfg.Controller == "win32" || (s.currentWindowAlias != "" && s.windowHandle != nil)) {
		// Pipeline 动态窗口使用 blank 配置，但当前句柄仍代表实际 Win32 目标。
		activated = isForegroundWindow(s.windowHandle)
	}

	lastRunAt := ""
	if !s.lastRunAt.IsZero() {
		lastRunAt = s.lastRunAt.Format("2006-01-02 15:04:05")
	}

	return gin.H{
		"maaInited":          maa.IsInited(),
		"version":            version,
		"initialized":        initialized,
		"running":            running,
		"controller":         cfg.Controller,
		"activated":          activated,
		"config":             cfg,
		"windowTitle":        s.windowTitle,
		"currentWindowAlias": s.currentWindowAlias,
		"windowAliases":      runtimeWindowAliases(s.windowTargets),
		"lastEntry":          s.lastEntry,
		"lastStatus":         s.lastStatus,
		"lastDetail":         s.lastDetail,
		"lastError":          s.lastError,
		"lastRunAt":          lastRunAt,
	}
}

func (s *Service) controllersLocked() map[*maa.Controller]struct{} {
	controllers := make(map[*maa.Controller]struct{})
	if s.ctrl != nil {
		controllers[s.ctrl] = struct{}{}
	}
	if s.baseCtrl != nil {
		controllers[s.baseCtrl] = struct{}{}
	}
	for _, target := range s.windowTargets {
		if target != nil && target.Controller != nil {
			controllers[target.Controller] = struct{}{}
		}
	}
	return controllers
}

// inactivateControllers 在任务结束后恢复窗口状态并解除 Seize 输入占用。
func (s *Service) inactivateControllers() {
	s.mu.Lock()
	controllers := s.controllersLocked()
	s.mu.Unlock()
	for controller := range controllers {
		inactivateController(controller)
	}
}

func inactivateController(controller *maa.Controller) {
	if controller == nil || !controller.Connected() {
		return
	}
	if !controller.PostInactive().Wait().Success() {
		autoLog.Sugar.Warn("Maa Controller 恢复窗口与输入状态失败")
	}
}

func inactiveAndDestroyController(controller *maa.Controller) {
	if controller == nil {
		return
	}
	inactivateController(controller)
	controller.Destroy()
}

func (s *Service) destroyLocked() {
	controllers := s.controllersLocked()
	if s.tasker != nil {
		s.tasker.Destroy()
		s.tasker = nil
	}
	for controller := range controllers {
		inactiveAndDestroyController(controller)
	}
	s.ctrl = nil
	s.baseCtrl = nil
	s.baseWindowTitle = ""
	s.baseWindowHandle = nil
	if s.res != nil {
		s.res.Destroy()
		s.res = nil
	}
	s.windowTitle = ""
	s.windowHandle = nil
	s.windowTargets = nil
	s.launchedProcesses = nil
	s.launchedExecutables = nil
	s.currentWindowAlias = ""
	if !s.runPreparing {
		s.stopRequested = false
	}
	s.nodeLabels = nil
	s.activeNodeID = ""
	s.activeNodeLabel = ""
	s.activeFailedPath = ""
	s.taskNodes = nil
}

func (s *Service) recordError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recordErrorLocked(err)
}

func (s *Service) recordErrorLocked(err error) {
	s.lastStatus = "error"
	if err != nil {
		s.lastError = err.Error()
	}
}

// onTaskerTaskEvent 将 Maa 任务生命周期事件写入当前异步任务。
func (s *Service) onTaskerTaskEvent(status maa.EventStatus, detail maa.TaskerTaskDetail) {
	// 停止命令是 Maa 生成的内部任务，不能覆盖正在运行的业务任务 ID 和终态。
	if strings.EqualFold(strings.TrimSpace(detail.Entry), maaPostStopTaskEntry) {
		return
	}
	s.mu.Lock()
	jobID := s.activeAsyncJob
	if status == maa.EventStatusStarting && s.activeTaskDone != nil && s.activeTaskID == 0 {
		s.activeTaskID = detail.TaskID
	}
	s.mu.Unlock()
	event := maaEventName("Tasker.Task", status)
	message := maaTaskEventMessage(status, s.resolveMaaNodeLabel(nil, detail.Entry))
	if jobID != "" {
		bindMaaJobTask(jobID, int64(detail.TaskID))
		appendMaaJobEvent(jobID, event, "", int64(detail.TaskID), message)
	}
	logMaaRuntimeEvent(event, "", message)
	if status == maa.EventStatusSucceeded || status == maa.EventStatusFailed {
		s.forgetMaaTaskNode(detail.TaskID)
		unbindMaaJobTask(int64(detail.TaskID))
		s.signalActiveTaskDone(detail.TaskID)
	}
}

// signalActiveTaskDone 在业务 Tasker 终态事件已经写入任务队列后再唤醒等待方。
func (s *Service) signalActiveTaskDone(taskID uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeTaskDone == nil || (s.activeTaskID != 0 && s.activeTaskID != taskID) {
		return
	}
	done := s.activeTaskDone
	s.activeTaskDone = nil
	s.activeTaskID = 0
	close(done)
}

// releaseActiveTaskWait 只清理当前运行创建的等待通道，避免影响后续任务。
func (s *Service) releaseActiveTaskWait(done chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeTaskDone != done {
		return
	}
	s.activeTaskDone = nil
	s.activeTaskID = 0
}

// onPipelineNodeEvent 使用 node_id 查询真实节点，规避 Maa v5 顶层 name 滞后一拍的问题。
func (s *Service) onPipelineNodeEvent(ctx *maa.Context, status maa.EventStatus, detail maa.NodePipelineNodeDetail) {
	if status == maa.EventStatusStarting {
		s.clearActiveFailure()
		s.forgetMaaTaskNode(detail.TaskID)
		jobID := maaJobIDByTask(int64(detail.TaskID))
		if jobID == "" {
			s.mu.Lock()
			jobID = s.activeAsyncJob
			s.mu.Unlock()
		}
		clearMaaJobFailure(jobID)
		// 真实节点名会紧接着由 Node.Recognition 回调给出，不能使用此处的旧 name。
		return
	}
	nodeID := s.resolveMaaPipelineNodeName(ctx, detail)
	s.rememberMaaTaskNode(detail.TaskID, nodeID)
	eventContext := s.buildMaaJobEventContext(ctx, nodeID, "")
	if status == maa.EventStatusFailed {
		eventContext.FailedPath = s.activeFailurePath()
	}
	jobID := maaJobIDByTask(int64(detail.TaskID))
	if jobID == "" {
		s.mu.Lock()
		jobID = s.activeAsyncJob
		s.mu.Unlock()
	}
	event := maaEventName("Node.PipelineNode", status)
	message := maaNodeEventMessage(status, "步骤")
	if jobID != "" {
		appendMaaJobEventWithContext(jobID, event, eventContext, int64(detail.TaskID), message)
	}
	logMaaRuntimeEvent(event, eventContext.NodeLabel, message)
	if status == maa.EventStatusSucceeded || status == maa.EventStatusFailed {
		s.forgetMaaTaskNode(detail.TaskID)
	}
}

// onRecognitionEvent 记录 Maa v5 实际发送的识别阶段事件。
func (s *Service) onRecognitionEvent(ctx *maa.Context, status maa.EventStatus, detail maa.NodeRecognitionDetail) {
	s.rememberMaaTaskNode(detail.TaskID, detail.Name)
	if status == maa.EventStatusFailed {
		// 候选节点未命中并不代表任务失败；最终失败由 Pipeline 事件统一上报。
		s.setActiveFailure("recognition")
		return
	}
	s.clearActiveFailure()
	s.appendNodePhaseEvent(ctx, "Node.Recognition", status, detail.Name, int64(detail.TaskID), "识别", "")
}

// onActionEvent 记录 Maa v5 实际发送的动作阶段事件。
func (s *Service) onActionEvent(ctx *maa.Context, status maa.EventStatus, detail maa.NodeActionDetail) {
	s.rememberMaaTaskNode(detail.TaskID, detail.Name)
	failurePath := ""
	if status != maa.EventStatusFailed {
		s.clearActiveFailure()
	} else {
		failurePath = s.activeFailurePath()
		if failurePath == "" {
			failurePath = "action"
		}
	}
	s.appendNodePhaseEvent(ctx, "Node.Action", status, detail.Name, int64(detail.TaskID), "动作", failurePath)
}

func (s *Service) resolveMaaPipelineNodeName(ctx *maa.Context, detail maa.NodePipelineNodeDetail) string {
	if ctx != nil && detail.NodeID != 0 {
		if tasker := ctx.GetTasker(); tasker != nil {
			if node, err := tasker.GetNodeDetail(int64(detail.NodeID)); err == nil {
				if name := strings.TrimSpace(node.Name); name != "" {
					return name
				}
			}
		}
	}
	if name := s.maaTaskNode(detail.TaskID); name != "" {
		return name
	}
	// 顶层 name 已确认可能滞后一拍；查询失败时宁可不标节点，也不能误标为上一步。
	return ""
}

func (s *Service) rememberMaaTaskNode(taskID uint64, nodeID string) {
	nodeID = strings.TrimSpace(nodeID)
	if taskID == 0 || nodeID == "" {
		return
	}
	s.mu.Lock()
	if s.taskNodes == nil {
		s.taskNodes = make(map[uint64]string)
	}
	s.taskNodes[taskID] = nodeID
	s.mu.Unlock()
}

func (s *Service) maaTaskNode(taskID uint64) string {
	if taskID == 0 {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.TrimSpace(s.taskNodes[taskID])
}

func (s *Service) forgetMaaTaskNode(taskID uint64) {
	if taskID == 0 {
		return
	}
	s.mu.Lock()
	delete(s.taskNodes, taskID)
	s.mu.Unlock()
}

func (s *Service) appendNodePhaseEvent(ctx *maa.Context, prefix string, status maa.EventStatus, node string, taskID int64, phase string, failurePath string) {
	if status == maa.EventStatusStarting {
		s.clearActiveFailure()
	}
	if status != maa.EventStatusFailed {
		failurePath = ""
	}
	eventContext := s.buildMaaJobEventContext(ctx, node, failurePath)
	jobID := maaJobIDByTask(taskID)
	if jobID == "" {
		s.mu.Lock()
		jobID = s.activeAsyncJob
		s.mu.Unlock()
	}
	event := maaEventName(prefix, status)
	message := maaNodeEventMessage(status, phase)
	if jobID != "" {
		appendMaaJobEventWithContext(jobID, event, eventContext, taskID, message)
	}
	logMaaRuntimeEvent(event, eventContext.NodeLabel, message)
}

// appendActiveAsyncEvent 允许自定义动作把详细错误写入当前异步任务。
func (s *Service) appendActiveAsyncEvent(event, node, message string) {
	failurePath := maaCustomActionFailurePath(event)
	eventContext := s.buildMaaJobEventContext(nil, node, failurePath)
	s.mu.Lock()
	jobID := s.activeAsyncJob
	s.mu.Unlock()
	if jobID == "" {
		return
	}
	appendMaaJobEventWithContext(jobID, event, eventContext, 0, message)
}

func (s *Service) buildMaaJobEventContext(ctx *maa.Context, nodeID, failurePath string) maaJobEventContext {
	nodeID = strings.TrimSpace(nodeID)
	label := s.resolveMaaNodeLabel(ctx, nodeID)
	s.mu.Lock()
	if nodeID != "" {
		s.activeNodeID = nodeID
		s.activeNodeLabel = label
	}
	if failurePath != "" {
		s.activeFailedPath = failurePath
	}
	windowAlias := s.currentWindowAlias
	s.mu.Unlock()
	return maaJobEventContext{NodeID: nodeID, NodeLabel: label, WindowAlias: windowAlias, FailedPath: failurePath}
}

func (s *Service) resolveMaaNodeLabel(ctx *maa.Context, nodeID string) string {
	if nodeID == "" {
		return ""
	}
	s.mu.Lock()
	cached := s.nodeLabels[nodeID]
	s.mu.Unlock()
	if cached != "" {
		return cached
	}
	label := nodeID
	if ctx != nil {
		if node, err := ctx.GetNode(nodeID); err == nil {
			label = firstMaaRuntimeLabel(maaNodeAttachLabel(node.Attach), nodeID)
		}
	}
	s.mu.Lock()
	if s.nodeLabels == nil {
		s.nodeLabels = make(map[string]string)
	}
	s.nodeLabels[nodeID] = label
	s.mu.Unlock()
	return label
}

func maaNodeAttachLabel(attach map[string]any) string {
	if len(attach) == 0 {
		return ""
	}
	if abgi, ok := attach["abgi"].(map[string]any); ok {
		if label, ok := abgi["label"].(string); ok {
			return strings.TrimSpace(label)
		}
	}
	if label, ok := attach["abgi.label"].(string); ok {
		return strings.TrimSpace(label)
	}
	return ""
}

// maaOverrideNodeLabel 在 SDK 回调开始前从本次 Pipeline 读取用户步骤名称。
func maaOverrideNodeLabel(override interface{}, nodeID string) string {
	node, ok := pipelineOverrideContent(override)[strings.TrimSpace(nodeID)].(map[string]interface{})
	if !ok {
		return ""
	}
	attach, _ := node["attach"].(map[string]interface{})
	return maaNodeAttachLabel(attach)
}

func firstMaaRuntimeLabel(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func (s *Service) clearActiveFailure() {
	s.mu.Lock()
	s.activeFailedPath = ""
	s.mu.Unlock()
}

func (s *Service) setActiveFailure(path string) {
	s.mu.Lock()
	s.activeFailedPath = strings.TrimSpace(path)
	s.mu.Unlock()
}

func (s *Service) activeFailurePath() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activeFailedPath
}

func maaCustomActionFailurePath(event string) string {
	if !strings.HasSuffix(event, ".Failed") {
		return ""
	}
	if strings.HasPrefix(event, "Process.") || strings.HasPrefix(event, "Window.") {
		return "custom_action_param"
	}
	return "action"
}

func maaTaskEventMessage(status maa.EventStatus, entry string) string {
	switch status {
	case maa.EventStatusStarting:
		return "Maa 任务开始，入口: " + entry
	case maa.EventStatusSucceeded:
		return "Maa 任务执行完成"
	case maa.EventStatusFailed:
		return "Maa 任务执行失败"
	default:
		return "Maa 任务状态已更新"
	}
}

func maaNodeEventMessage(status maa.EventStatus, phase string) string {
	switch status {
	case maa.EventStatusStarting:
		return "开始" + phase
	case maa.EventStatusSucceeded:
		return phase + "成功"
	case maa.EventStatusFailed:
		return phase + "失败"
	default:
		return phase + "状态已更新"
	}
}

func logMaaRuntimeEvent(event, node, message string) {
	prefix := "Maa"
	if node != "" {
		prefix += " [" + node + "]"
	}
	if strings.HasSuffix(event, ".Failed") {
		autoLog.Sugar.Errorf("%s %s", prefix, message)
		return
	}
	autoLog.Sugar.Infof("%s %s", prefix, message)
}

func maaEventName(event string, status maa.EventStatus) string {
	switch status {
	case maa.EventStatusStarting:
		return event + ".Starting"
	case maa.EventStatusSucceeded:
		return event + ".Succeeded"
	case maa.EventStatusFailed:
		return event + ".Failed"
	default:
		return event
	}
}

func (s *Service) ensureWin32WindowReady() error {
	return s.ensureWin32WindowReadyWithRestore(true)
}

// ActivateWindow 恢复并激活当前已连接的 Win32 窗口。
func (s *Service) ActivateWindow(restore bool) error {
	if !s.runMu.TryLock() {
		return errors.New("Maa 任务运行中，不能单独激活窗口")
	}
	defer s.runMu.Unlock()

	s.mu.Lock()
	initialized := s.tasker != nil && s.tasker.Initialized()
	controller := s.cfg.Controller
	running := s.tasker != nil && s.tasker.Running()
	s.mu.Unlock()
	if !initialized {
		return errors.New("Maa 尚未连接目标")
	}
	if controller != "win32" {
		s.mu.Lock()
		dynamicWindow := s.currentWindowAlias != "" && s.windowHandle != nil
		s.mu.Unlock()
		if !dynamicWindow {
			return errors.New("当前 Maa 目标不是 Windows 窗口")
		}
	}
	if running {
		return errors.New("Maa 任务运行中，不能单独激活窗口")
	}
	return s.ensureWin32WindowReadyWithRestore(restore)
}

func (s *Service) ensureWin32WindowReadyWithRestore(restore bool) error {
	s.mu.Lock()
	cfg := s.cfg
	handle := s.windowHandle
	title := s.windowTitle
	controller := s.ctrl
	initialized := s.tasker != nil && s.tasker.Initialized()
	s.mu.Unlock()

	if !initialized || (cfg.Controller != "win32" && handle == nil) {
		return nil
	}
	if handle == nil {
		return fmt.Errorf("Maa Win32 目标窗口句柄为空，请重新初始化")
	}
	if title == "" {
		title = cfg.WindowName
	}

	metrics, ok := getDesktopWindowMetrics(handle)
	if !ok {
		return fmt.Errorf("Maa 目标窗口状态读取失败，请重新扫描窗口并初始化: %s", title)
	}
	if !metrics.usable() && restore && (metrics.Minimized || !metrics.Visible) {
		if !restoreDesktopWindow(handle) {
			return fmt.Errorf("Maa 目标窗口恢复失败: %s", title)
		}
		metrics, ok = waitDesktopWindowUsable(handle, time.Second)
	}
	if !ok || !metrics.usable() {
		return fmt.Errorf(
			"Maa 目标窗口不可用: %s client=%dx%d visible=%t minimized=%t，请恢复窗口并确认窗口未被关闭",
			title,
			metrics.ClientWidth,
			metrics.ClientHeight,
			metrics.Visible,
			metrics.Minimized,
		)
	}
	if isForegroundWindow(handle) {
		return nil
	}
	if !focusConnectedWin32Controller(controller, handle) {
		return fmt.Errorf("Maa 目标窗口未聚焦，已尝试置前但失败: %s，请确认 ABGI 与目标程序位于同一桌面且权限级别一致，或手动切换后重试", title)
	}

	autoLog.Sugar.Infof("Maa 目标窗口已置前: %s", title)
	return nil
}

func normalizeConfig(cfg config.MaaConfig) (config.MaaConfig, error) {
	if strings.TrimSpace(cfg.LibDir) == "" {
		cfg.LibDir = "lib\\MaaFramework\\bin"
	}
	if strings.TrimSpace(cfg.ResourceDir) == "" {
		cfg.ResourceDir = "MaaResources"
	}
	if strings.TrimSpace(cfg.UserDir) == "" {
		cfg.UserDir = "MaaUser"
	}
	if strings.TrimSpace(cfg.Controller) == "" {
		cfg.Controller = "win32"
	}
	cfg.Controller = strings.ToLower(strings.TrimSpace(cfg.Controller))
	cfg.WindowName = strings.TrimSpace(cfg.WindowName)
	cfg.WindowClassName = strings.TrimSpace(cfg.WindowClassName)
	cfg.ProcessName = strings.TrimSpace(cfg.ProcessName)
	if cfg.Controller == "win32" && strings.TrimSpace(cfg.WindowName) == "" && strings.TrimSpace(cfg.WindowClassName) == "" && strings.TrimSpace(cfg.ProcessName) == "" {
		cfg.WindowName = "原神"
	}

	var err error
	cfg.LibDir, err = absExistingDir(cfg.LibDir, "MaaFramework动态库目录")
	if err != nil {
		return cfg, err
	}
	cfg.ResourceDir, err = absExistingDir(cfg.ResourceDir, "Maa资源目录")
	if err != nil {
		return cfg, err
	}
	cfg.UserDir, err = absOrCreateDir(cfg.UserDir)
	if err != nil {
		return cfg, fmt.Errorf("创建 Maa 用户目录失败: %w", err)
	}
	if cfg.AgentPath != "" {
		cfg.AgentPath, err = filepath.Abs(cfg.AgentPath)
		if err != nil {
			return cfg, err
		}
	}
	return cfg, nil
}

func ensureFramework(cfg config.MaaConfig) error {
	normalized, err := normalizeConfig(cfg)
	if err != nil {
		return err
	}
	if maa.IsInited() {
		return nil
	}

	option, err := readMaaOption()
	if err != nil {
		return err
	}
	logDir, err := absOrCreateDir(filepath.Join("logs", "maa"))
	if err != nil {
		return err
	}
	if err = maa.Init(
		maa.WithLibDir(normalized.LibDir),
		maa.WithLogDir(logDir),
		maa.WithSaveDraw(boolOption(option, "save_draw", false)),
		maa.WithStdoutLevel(maa.LoggingLevel(intOption(option, "stdout_level", 2))),
	); err != nil {
		return fmt.Errorf("MaaFramework 加载失败: %w", err)
	}
	return applyMaaGlobalOptions(option)
}

func createController(cfg config.MaaConfig, selector desktopWindowSelector) (*maa.Controller, string, unsafe.Pointer, error) {
	switch cfg.Controller {
	case "adb":
		ctrl, title, err := createAdbController(cfg)
		return ctrl, title, nil, err
	case "win32":
		return createWin32Controller(cfg, selector)
	case "blank", "none", "pipeline":
		ctrl, err := maa.NewBlankController()
		return ctrl, "Pipeline 内管理目标", nil, err
	default:
		return nil, "", nil, fmt.Errorf("不支持的 Maa controller: %s", cfg.Controller)
	}
}

func createWin32Controller(cfg config.MaaConfig, selector desktopWindowSelector) (*maa.Controller, string, unsafe.Pointer, error) {
	if selector.empty() {
		selector.WindowName = strings.TrimSpace(cfg.WindowName)
		selector.ClassName = strings.TrimSpace(cfg.WindowClassName)
		selector.ProcessName = strings.TrimSpace(cfg.ProcessName)
		selector.Legacy = selector.ClassName == "" && selector.ProcessName == ""
	}
	desktopWindows, err := maa.FindDesktopWindows()
	if err != nil {
		return nil, "", nil, err
	}

	processes, _ := snapshotWindowProcesses()
	candidates := make([]win32WindowCandidate, 0)
	for _, w := range desktopWindows {
		process := windowProcessMetadata(w.Handle, processes)
		score, exactHandle, matched := desktopWindowSelectorScore(w, process, selector)
		if !matched {
			continue
		}
		metrics, ok := getDesktopWindowMetrics(w.Handle)
		if !ok {
			continue
		}
		if !metrics.usable() && metrics.restorable() {
			restoreDesktopWindow(w.Handle)
			if refreshed, restored := waitDesktopWindowUsable(w.Handle, time.Second); restored {
				metrics = refreshed
			}
		}
		candidates = append(candidates, win32WindowCandidate{window: w, metrics: metrics, process: process, score: score, exactHandle: exactHandle})
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].exactHandle != candidates[j].exactHandle {
			return candidates[i].exactHandle
		}
		leftUsable := candidates[i].metrics.usable()
		rightUsable := candidates[j].metrics.usable()
		if leftUsable != rightUsable {
			return leftUsable
		}
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return candidates[i].metrics.clientArea() > candidates[j].metrics.clientArea()
	})

	if len(candidates) > 0 && candidates[0].exactHandle && !candidates[0].metrics.usable() {
		return nil, "", nil, fmt.Errorf("页面选中的 Maa 窗口当前不可用: %s", describeWin32Candidates(candidates[:1]))
	}
	for _, candidate := range candidates {
		if !candidate.metrics.usable() {
			continue
		}
		ctrl, err := newPreparedWin32Controller(candidate.window.Handle)
		title := fmt.Sprintf(
			"%s [%dx%d]",
			candidate.window.WindowName,
			candidate.metrics.ClientWidth,
			candidate.metrics.ClientHeight,
		)
		return ctrl, title, candidate.window.Handle, err
	}

	if len(candidates) > 0 {
		return nil, "", nil, fmt.Errorf("找到 Maa 目标窗口但尺寸/状态不可用: %s", describeWin32Candidates(candidates))
	}
	return nil, "", nil, fmt.Errorf("找不到 Maa 目标窗口: %s", describeDesktopWindowSelector(selector))
}

// newPreparedWin32Controller 在 ScreenDC 连接测速前恢复并置前目标窗口。
func newPreparedWin32Controller(handle unsafe.Pointer) (*maa.Controller, error) {
	if !restoreDesktopWindow(handle) {
		return nil, errors.New("目标窗口恢复失败")
	}
	if !focusDesktopWindow(handle) {
		return nil, errors.New("目标窗口激活失败，ScreenDC 连接前需要目标位于前台，请确认 ABGI 与目标程序权限级别一致")
	}
	return maa.NewWin32Controller(handle, preferredWin32Capture, win32.InputSeize, win32.InputSeize)
}

func createAdbController(cfg config.MaaConfig) (*maa.Controller, string, error) {
	devices, err := findAdbDevices(cfg.AdbPath)
	if err != nil {
		return nil, "", err
	}
	if len(devices) == 0 {
		return nil, "", fmt.Errorf("未发现 ADB 设备")
	}

	device := devices[0]
	if cfg.AdbAddress != "" {
		for _, d := range devices {
			if d.Address == cfg.AdbAddress {
				device = d
				break
			}
		}
	}

	adbPath := device.AdbPath
	if cfg.AdbPath != "" {
		adbPath = cfg.AdbPath
	}
	ctrl, err := maa.NewAdbController(
		adbPath,
		device.Address,
		device.ScreencapMethod,
		device.InputMethod,
		device.Config,
		cfg.AgentPath,
	)
	return ctrl, device.Name + " " + device.Address, err
}

func newDesktopWindowSelector(handleValue string, pid uint32, windowName, className, processName string) (desktopWindowSelector, error) {
	selector := desktopWindowSelector{
		PID:         pid,
		WindowName:  strings.TrimSpace(windowName),
		ClassName:   strings.TrimSpace(className),
		ProcessName: strings.TrimSpace(processName),
	}
	handleValue = strings.TrimSpace(handleValue)
	if handleValue == "" {
		selector.Legacy = selector.PID == 0 && selector.ClassName == "" && selector.ProcessName == ""
		return selector, nil
	}
	parsed, err := strconv.ParseUint(handleValue, 0, 64)
	if err != nil || parsed == 0 || uint64(uintptr(parsed)) != parsed {
		return desktopWindowSelector{}, fmt.Errorf("窗口句柄格式无效: %s", handleValue)
	}
	selector.Handle = uintptr(parsed)
	return selector, nil
}

func (selector desktopWindowSelector) empty() bool {
	return selector.Handle == 0 && selector.PID == 0 && selector.WindowName == "" && selector.ClassName == "" && selector.ProcessName == ""
}

func formatDesktopWindowHandle(handle unsafe.Pointer) string {
	if handle == nil {
		return ""
	}
	return fmt.Sprintf("0x%X", uintptr(handle))
}

func desktopWindowSelectorScore(window *maa.DesktopWindow, process windowProcessInfo, selector desktopWindowSelector) (int, bool, bool) {
	if window == nil {
		return 0, false, false
	}
	if selector.Handle != 0 {
		if uintptr(window.Handle) != selector.Handle || (selector.PID != 0 && process.PID != selector.PID) {
			return 0, false, false
		}
		return 100000, true, true
	}

	score := 0
	criteria := 0
	if selector.PID != 0 {
		criteria++
		if process.PID != selector.PID {
			return 0, false, false
		}
		score += 1000
	}
	if selector.WindowName != "" {
		criteria++
		fieldScore := fuzzyWindowFieldScore(window.WindowName, selector.WindowName)
		if selector.Legacy {
			classScore := fuzzyWindowFieldScore(window.ClassName, selector.WindowName)
			if fieldScore < 0 && classScore < 0 {
				return 0, false, false
			}
			fieldScore = max(fieldScore*10, classScore)
		} else if fieldScore < 0 {
			return 0, false, false
		}
		score += fieldScore * 100
	}
	if selector.ProcessName != "" {
		criteria++
		fieldScore := fuzzyProcessNameScore(process.ProcessName, selector.ProcessName)
		if fieldScore < 0 {
			return 0, false, false
		}
		score += fieldScore * 10
	}
	if selector.ClassName != "" {
		criteria++
		fieldScore := fuzzyWindowFieldScore(window.ClassName, selector.ClassName)
		if fieldScore < 0 {
			return 0, false, false
		}
		score += fieldScore
	}
	if criteria == 0 {
		return 0, false, false
	}
	return score, false, true
}

func describeDesktopWindowSelector(selector desktopWindowSelector) string {
	parts := make([]string, 0, 5)
	if selector.Handle != 0 {
		parts = append(parts, fmt.Sprintf("句柄=0x%X", selector.Handle))
	}
	if selector.PID != 0 {
		parts = append(parts, fmt.Sprintf("PID=%d", selector.PID))
	}
	if selector.WindowName != "" {
		parts = append(parts, "标题="+selector.WindowName)
	}
	if selector.ClassName != "" {
		parts = append(parts, "类名="+selector.ClassName)
	}
	if selector.ProcessName != "" {
		parts = append(parts, "进程="+selector.ProcessName)
	}
	if len(parts) == 0 {
		return "未提供窗口筛选条件"
	}
	return strings.Join(parts, ", ")
}

func matchDesktopWindow(window *maa.DesktopWindow, keyword string) bool {
	if strings.TrimSpace(keyword) == "" {
		return true
	}
	return fuzzyWindowFieldMatch(window.WindowName, keyword) ||
		fuzzyWindowFieldMatch(window.ClassName, keyword)
}

// fuzzyWindowFieldMatch 对窗口元数据执行忽略大小写的包含匹配。
func fuzzyWindowFieldMatch(value, keyword string) bool {
	return fuzzyWindowFieldScore(value, keyword) >= 0
}

// fuzzyWindowFieldScore 让精确、前缀和普通包含命中按稳定顺序选择候选窗口。
func fuzzyWindowFieldScore(value, keyword string) int {
	value = strings.ToLower(strings.TrimSpace(value))
	keyword = strings.ToLower(strings.TrimSpace(keyword))
	if keyword == "" {
		return 0
	}
	if value == keyword {
		return 3
	}
	if strings.HasPrefix(value, keyword) {
		return 2
	}
	keywords := strings.Fields(keyword)
	if len(keywords) > 0 {
		for _, token := range keywords {
			if !strings.Contains(value, token) {
				return -1
			}
		}
		return 1
	}
	return -1
}

// fuzzyProcessNameMatch 同时兼容完整 exe 名和省略扩展名的进程名片段。
func fuzzyProcessNameMatch(value, keyword string) bool {
	return fuzzyProcessNameScore(value, keyword) >= 0
}

func fuzzyProcessNameScore(value, keyword string) int {
	normalize := func(name string) string {
		name = strings.ToLower(strings.TrimSpace(filepath.Base(name)))
		return strings.TrimSuffix(name, ".exe")
	}
	normalizedKeyword := normalize(keyword)
	if normalizedKeyword == "" && strings.TrimSpace(keyword) != "" {
		return -1
	}
	return fuzzyWindowFieldScore(normalize(value), normalizedKeyword)
}

func getDesktopWindowMetrics(handle unsafe.Pointer) (desktopWindowMetrics, bool) {
	hwnd := uintptr(handle)
	if hwnd == 0 {
		return desktopWindowMetrics{}, false
	}

	var clientRect win32Rect
	if ret, _, _ := procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&clientRect))); ret == 0 {
		return desktopWindowMetrics{}, false
	}

	var windowRect win32Rect
	if ret, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&windowRect))); ret == 0 {
		return desktopWindowMetrics{}, false
	}

	visible, _, _ := procIsWindowVisible.Call(hwnd)
	minimized, _, _ := procIsIconic.Call(hwnd)

	return desktopWindowMetrics{
		WindowX:      windowRect.Left,
		WindowY:      windowRect.Top,
		WindowWidth:  windowRect.Right - windowRect.Left,
		WindowHeight: windowRect.Bottom - windowRect.Top,
		ClientWidth:  clientRect.Right - clientRect.Left,
		ClientHeight: clientRect.Bottom - clientRect.Top,
		Visible:      visible != 0,
		Minimized:    minimized != 0,
	}, true
}

func enumerateTopLevelWindows() ([]win32EnumeratedWindow, error) {
	windows := make([]win32EnumeratedWindow, 0, 32)
	callback := winapi.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		if hwnd == 0 || isChildWindow(hwnd) {
			return 1
		}
		var pid uint32
		winapi.GetWindowThreadProcessId(winapi.HWND(hwnd), &pid)
		windows = append(windows, win32EnumeratedWindow{Handle: unsafe.Pointer(hwnd), PID: pid})
		return 1
	})
	if err := winapi.EnumWindows(callback, nil); err != nil {
		return windows, err
	}
	return windows, nil
}

func isChildWindow(hwnd uintptr) bool {
	parent, _, _ := user32.NewProc("GetParent").Call(hwnd)
	return parent != 0
}

func foregroundDesktopWindowHandle() unsafe.Pointer {
	foreground, _, _ := procGetForegroundWindow.Call()
	if foreground == 0 {
		return nil
	}
	root, _, _ := procGetAncestor.Call(foreground, gaRoot)
	if root != 0 {
		foreground = root
	}
	return unsafe.Pointer(foreground)
}

func isForegroundWindow(handle unsafe.Pointer) bool {
	hwnd := uintptr(handle)
	if hwnd == 0 {
		return false
	}
	foreground, _, _ := procGetForegroundWindow.Call()
	return foreground != 0 && foreground == hwnd
}

func isDesktopWindow(handle unsafe.Pointer) bool {
	hwnd := uintptr(handle)
	if hwnd == 0 {
		return false
	}
	ret, _, _ := procIsWindow.Call(hwnd)
	return ret != 0
}

func restoreDesktopWindow(handle unsafe.Pointer) bool {
	hwnd := uintptr(handle)
	if hwnd == 0 || !isDesktopWindow(handle) {
		return false
	}
	if metrics, ok := getDesktopWindowMetrics(handle); ok && metrics.Visible && !metrics.Minimized {
		return true
	}
	procShowWindowAsync.Call(hwnd, swRestore)
	// 托盘程序有时使用隐藏状态而不是普通最小化；再次显示后等待窗口可用。
	procShowWindowAsync.Call(hwnd, swShowWindow)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if metrics, ok := getDesktopWindowMetrics(handle); ok && metrics.Visible && !metrics.Minimized {
			return true
		}
		time.Sleep(40 * time.Millisecond)
	}
	return false
}

func waitDesktopWindowUsable(handle unsafe.Pointer, timeout time.Duration) (desktopWindowMetrics, bool) {
	deadline := time.Now().Add(timeout)
	for {
		metrics, ok := getDesktopWindowMetrics(handle)
		if ok && metrics.usable() {
			return metrics, true
		}
		if time.Now().After(deadline) {
			return metrics, false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func focusDesktopWindow(handle unsafe.Pointer) bool {
	hwnd := uintptr(handle)
	if hwnd == 0 || !isDesktopWindow(handle) {
		return false
	}
	if isForegroundWindow(handle) {
		return true
	}

	restoreDesktopWindow(handle)
	firstBring, firstForeground := requestDesktopWindowFocus(hwnd)
	if waitDesktopWindowFocused(handle, 160*time.Millisecond) {
		return true
	}

	// Windows 会限制后台进程抢占前台，共享输入队列后才能为其他线程的窗口设置键盘焦点。
	attached, secondBring, secondForeground := focusDesktopWindowWithAttachedInput(hwnd)
	focused := waitDesktopWindowFocused(handle, 500*time.Millisecond)
	if !focused {
		// Windows 前台锁仍拒绝 SetForegroundWindow 时，使用系统任务切换路径完成最后一次激活。
		procSwitchToThisWindow.Call(hwnd, 1)
		focused = waitDesktopWindowFocused(handle, 500*time.Millisecond)
	}
	if !focused {
		foreground, _, _ := procGetForegroundWindow.Call()
		var targetPID uint32
		targetThreadID, _ := winapi.GetWindowThreadProcessId(winapi.HWND(hwnd), &targetPID)
		var foregroundPID uint32
		foregroundThreadID, _ := winapi.GetWindowThreadProcessId(winapi.HWND(foreground), &foregroundPID)
		autoLog.Sugar.Warnf(
			"Maa 窗口激活失败: target=0x%X pid=%d tid=%d foreground=0x%X pid=%d tid=%d attached=%d bring=%t/%t setForeground=%t/%t",
			hwnd, targetPID, targetThreadID, foreground, foregroundPID, foregroundThreadID, attached, firstBring, secondBring, firstForeground, secondForeground,
		)
	}
	return focused
}

func requestDesktopWindowFocus(hwnd uintptr) (bool, bool) {
	procShowWindowAsync.Call(hwnd, swRestore)
	// 跨线程窗口必须异步调整层级，避免目标消息队列繁忙时阻塞 HTTP 请求。
	positioned, _, _ := procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoSize|swpNoMove|swpShowWindow|swpAsyncWindowPos)
	foregroundFirst, _, _ := procSetForegroundWindow.Call(hwnd)
	procSetActiveWindow.Call(hwnd)
	procSetFocus.Call(hwnd)
	foregroundSecond, _, _ := procSetForegroundWindow.Call(hwnd)
	return positioned != 0, foregroundFirst != 0 || foregroundSecond != 0
}

func waitDesktopWindowFocused(handle unsafe.Pointer, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if isForegroundWindow(handle) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(40 * time.Millisecond)
	}
}

func focusDesktopWindowWithAttachedInput(hwnd uintptr) (int, bool, bool) {
	// GetCurrentThreadId 与后续 Win32 调用必须位于同一系统线程。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	currentThreadID := winapi.GetCurrentThreadId()
	foreground, _, _ := procGetForegroundWindow.Call()
	foregroundThreadID, _ := winapi.GetWindowThreadProcessId(winapi.HWND(foreground), nil)
	targetThreadID, _ := winapi.GetWindowThreadProcessId(winapi.HWND(hwnd), nil)

	attached := make([]uint32, 0, 2)
	seen := map[uint32]bool{currentThreadID: true}
	for _, threadID := range []uint32{foregroundThreadID, targetThreadID} {
		if threadID == 0 || seen[threadID] {
			continue
		}
		seen[threadID] = true
		if ret, _, _ := procAttachThreadInput.Call(uintptr(currentThreadID), uintptr(threadID), attachThreadInputAttach); ret != 0 {
			attached = append(attached, threadID)
		}
	}
	defer func() {
		for index := len(attached) - 1; index >= 0; index-- {
			procAttachThreadInput.Call(uintptr(currentThreadID), uintptr(attached[index]), attachThreadInputDetach)
		}
	}()

	brought, foregroundSet := requestDesktopWindowFocus(hwnd)
	return len(attached), brought, foregroundSet
}

func (m desktopWindowMetrics) clientArea() int64 {
	return int64(m.ClientWidth) * int64(m.ClientHeight)
}

func (m desktopWindowMetrics) usable() bool {
	return m.Visible &&
		!m.Minimized &&
		m.ClientWidth >= minWin32ClientWidth &&
		m.ClientHeight >= minWin32ClientHeight &&
		m.WindowWidth > 0 &&
		m.WindowHeight > 0
}

// restorable 标记可通过 ShowWindow 恢复的隐藏或最小化顶层窗口。
func (m desktopWindowMetrics) restorable() bool {
	return (m.Minimized || !m.Visible) && m.WindowWidth > 0 && m.WindowHeight > 0
}

func describeWin32Candidates(candidates []win32WindowCandidate) string {
	limit := len(candidates)
	if limit > 5 {
		limit = 5
	}
	parts := make([]string, 0, limit)
	for i := 0; i < limit; i++ {
		candidate := candidates[i]
		parts = append(parts, fmt.Sprintf(
			"%q handle=%s class=%q process=%q pid=%d client=%dx%d visible=%t minimized=%t pos=%d,%d",
			candidate.window.WindowName,
			formatDesktopWindowHandle(candidate.window.Handle),
			candidate.window.ClassName,
			candidate.process.ProcessName,
			candidate.process.PID,
			candidate.metrics.ClientWidth,
			candidate.metrics.ClientHeight,
			candidate.metrics.Visible,
			candidate.metrics.Minimized,
			candidate.metrics.WindowX,
			candidate.metrics.WindowY,
		))
	}
	return strings.Join(parts, "; ")
}

func findAdbDevices(adbPath string) ([]*maa.AdbDevice, error) {
	if adbPath != "" {
		absAdbPath, err := filepath.Abs(adbPath)
		if err == nil {
			adbPath = absAdbPath
		}
		return maa.FindAdbDevices(adbPath)
	}
	return maa.FindAdbDevices()
}

func absExistingDir(pathValue string, label string) (string, error) {
	absPath, err := filepath.Abs(pathValue)
	if err != nil {
		return "", err
	}
	stat, err := os.Stat(absPath)
	if err != nil {
		return "", fmt.Errorf("%s不存在: %s", label, absPath)
	}
	if !stat.IsDir() {
		return "", fmt.Errorf("%s不是目录: %s", label, absPath)
	}
	return absPath, nil
}

func absOrCreateDir(pathValue string) (string, error) {
	absPath, err := filepath.Abs(pathValue)
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(absPath, 0755); err != nil {
		return "", err
	}
	return absPath, nil
}

// validateMaaPipelineBundle catches errors that MaaFramework reports only as a generic PostBundle failure.
// Pipeline node IDs share one namespace across the whole resource bundle, so duplicate IDs in separate
// JSON files must be rejected before the native loader is called.
func validateMaaPipelineBundle(resourceDir string) error {
	return validateMaaPipelineBundleWithOverride(resourceDir, "", nil)
}

// validateMaaPipelineBundleWithOverride validates the current resource bundle while treating overrideFile
// as the content that is about to be written. This prevents the save endpoint from creating a conflict
// that will only be discovered on the next Maa initialization.
func validateMaaPipelineBundleWithOverride(resourceDir, overrideFile string, overrideRaw json.RawMessage) error {
	pipelineDir := filepath.Join(resourceDir, "pipeline")
	overrideFile = filepath.ToSlash(filepath.Clean(strings.TrimSpace(overrideFile)))
	seen := make(map[string]string)
	var files int
	validateNodes := func(path string, raw []byte) error {
		var nodes map[string]json.RawMessage
		if err := json.Unmarshal(raw, &nodes); err != nil {
			return fmt.Errorf("Pipeline JSON 格式错误 %s: %w", path, err)
		}
		for nodeID := range nodes {
			if previous, exists := seen[nodeID]; exists {
				return fmt.Errorf("Pipeline 节点 ID 重复: %q 同时存在于 %s 和 %s", nodeID, previous, path)
			}
			seen[nodeID] = path
		}
		return nil
	}
	foundOverride := false
	if err := filepath.WalkDir(pipelineDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".json" && ext != ".jsonc" {
			return nil
		}
		files++
		relative, err := filepath.Rel(pipelineDir, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if overrideRaw != nil && relative == overrideFile {
			foundOverride = true
			return validateNodes(path, overrideRaw)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("读取 Pipeline 文件失败 %s: %w", path, err)
		}
		return validateNodes(path, raw)
	}); err != nil {
		return fmt.Errorf("Maa 资源包预检失败: %w", err)
	}
	if overrideRaw != nil && !foundOverride {
		files++
		if err := validateNodes(filepath.Join(pipelineDir, filepath.FromSlash(overrideFile)), overrideRaw); err != nil {
			return fmt.Errorf("Maa 资源包预检失败: %w", err)
		}
	}
	if files == 0 {
		return fmt.Errorf("Maa 资源包预检失败: %s 中没有 Pipeline JSON 文件", pipelineDir)
	}
	return nil
}

func pipelineRoot() (string, error) {
	root, err := filepath.Abs(filepath.Join("MaaResources", "pipeline"))
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(root, 0755); err != nil {
		return "", err
	}
	return root, nil
}

func imageRoot() (string, error) {
	root, err := filepath.Abs(filepath.Join("MaaResources", "image"))
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(root, 0755); err != nil {
		return "", err
	}
	return root, nil
}

func ocrModelRoot() (string, error) {
	root, err := filepath.Abs(filepath.Join("MaaResources", "model", "ocr"))
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(root, 0755); err != nil {
		return "", err
	}
	return root, nil
}

func maaOptionFilePath() (string, error) {
	root, err := filepath.Abs(filepath.Join("MaaUser", "config"))
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(root, 0755); err != nil {
		return "", err
	}
	return filepath.Join(root, "maa_option.json"), nil
}

func defaultMaaOption() map[string]interface{} {
	return map[string]interface{}{
		"draw_quality":  85,
		"logging":       true,
		"save_draw":     false,
		"save_on_error": true,
		"stdout_level":  2,
	}
}

func readMaaOption() (map[string]interface{}, error) {
	path, err := maaOptionFilePath()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		content := defaultMaaOption()
		if writeErr := writeMaaOption(content); writeErr != nil {
			return nil, writeErr
		}
		return content, nil
	}
	if err != nil {
		return nil, err
	}

	var content map[string]interface{}
	if err = json.Unmarshal(data, &content); err != nil {
		return nil, err
	}
	return normalizeMaaOption(content), nil
}

func writeMaaOption(content map[string]interface{}) error {
	path, err := maaOptionFilePath()
	if err != nil {
		return err
	}

	pretty, err := json.MarshalIndent(normalizeMaaOption(content), "", "    ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(pretty, '\n'), 0644)
}

func maaOptionJSON() (string, error) {
	content, err := readMaaOption()
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(content)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func normalizeMaaOption(content map[string]interface{}) map[string]interface{} {
	if content == nil {
		content = map[string]interface{}{}
	}
	for key, value := range defaultMaaOption() {
		if _, ok := content[key]; !ok {
			content[key] = value
		}
	}

	content["logging"] = boolOption(content, "logging", true)
	content["save_on_error"] = boolOption(content, "save_on_error", true)
	content["save_draw"] = boolOption(content, "save_draw", false)
	content["draw_quality"] = clampMaaOptionInt(intOption(content, "draw_quality", 85), 0, 100)
	content["stdout_level"] = clampMaaOptionInt(intOption(content, "stdout_level", 2), int(maa.LoggingLevelOff), int(maa.LoggingLevelAll))
	return content
}

func applyMaaGlobalOptions(content map[string]interface{}) error {
	if err := maa.SetSaveDraw(boolOption(content, "save_draw", false)); err != nil {
		return err
	}
	if err := maa.SetStdoutLevel(maa.LoggingLevel(intOption(content, "stdout_level", 2))); err != nil {
		return err
	}
	if err := maa.SetSaveOnError(boolOption(content, "save_on_error", true)); err != nil {
		return err
	}
	if err := maa.SetDrawQuality(int32(intOption(content, "draw_quality", 85))); err != nil {
		return err
	}
	return nil
}

func boolOption(content map[string]interface{}, key string, fallback bool) bool {
	value, ok := content[key]
	if !ok || value == nil {
		return fallback
	}
	switch v := value.(type) {
	case bool:
		return v
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(v))
		if err == nil {
			return parsed
		}
	case float64:
		return v != 0
	case int:
		return v != 0
	}
	return fallback
}

func intOption(content map[string]interface{}, key string, fallback int) int {
	value, ok := content[key]
	if !ok || value == nil {
		return fallback
	}
	switch v := value.(type) {
	case int:
		return v
	case int32:
		return int(v)
	case int64:
		return int(v)
	case float32:
		return int(v)
	case float64:
		return int(v)
	case json.Number:
		parsed, err := v.Int64()
		if err == nil {
			return int(parsed)
		}
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(v))
		if err == nil {
			return parsed
		}
	}
	return fallback
}

func clampMaaOptionInt(value int, min int, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func regularFileExists(path string) bool {
	stat, err := os.Stat(path)
	return err == nil && !stat.IsDir()
}

func pipelineFilePath(file string) (string, error) {
	file = strings.TrimSpace(file)
	if file == "" {
		return "", fmt.Errorf("file 不能为空")
	}
	file = filepath.Clean(filepath.FromSlash(file))
	if filepath.IsAbs(file) || strings.HasPrefix(file, "..") || strings.Contains(file, string(filepath.Separator)+".."+string(filepath.Separator)) {
		return "", fmt.Errorf("非法 Pipeline 文件路径: %s", file)
	}
	if !strings.HasSuffix(strings.ToLower(file), ".json") {
		file += ".json"
	}

	root, err := pipelineRoot()
	if err != nil {
		return "", err
	}
	path := filepath.Join(root, file)
	rel, err := filepath.Rel(root, path)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", fmt.Errorf("非法 Pipeline 文件路径: %s", file)
	}
	return path, nil
}

func readPipelineContent(file string) (map[string]interface{}, string, error) {
	content, normalizedFile, _, err := readPipelineContentWithEntry(file)
	return content, normalizedFile, err
}

func readPipelineContentWithEntry(file string) (map[string]interface{}, string, string, error) {
	path, err := pipelineFilePath(file)
	if err != nil {
		return nil, "", "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", "", err
	}

	var content map[string]interface{}
	if err = json.Unmarshal(data, &content); err != nil {
		return nil, "", "", fmt.Errorf("Pipeline JSON 解析失败: %w", err)
	}
	return content, filepath.Base(path), firstPipelineJSONKey(data), nil
}

func firstPipelineJSONKey(data []byte) string {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return ""
	}
	if !decoder.More() {
		return ""
	}
	token, err := decoder.Token()
	if err != nil {
		return ""
	}
	name, _ := token.(string)
	return strings.TrimSpace(name)
}

func defaultPipelineEntry(content map[string]interface{}) string {
	return defaultPipelineEntryWithFirst(content, "")
}

func defaultPipelineEntryWithFirst(content map[string]interface{}, firstEntry string) string {
	if len(content) == 0 {
		return ""
	}
	preferred := []string{"Startup", "Start", "Entry", "Main"}
	for _, name := range preferred {
		if _, ok := content[name]; ok {
			return name
		}
	}
	if firstEntry = strings.TrimSpace(firstEntry); firstEntry != "" {
		if _, ok := content[firstEntry]; ok {
			return firstEntry
		}
	}

	names := make([]string, 0, len(content))
	for name := range content {
		names = append(names, name)
	}
	sort.Strings(names)
	return names[0]
}
