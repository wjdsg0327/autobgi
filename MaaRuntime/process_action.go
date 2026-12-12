package MaaRuntime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"auto-bgi/autoLog"
	maa "github.com/MaaXYZ/maa-framework-go/v4"
	"github.com/gin-gonic/gin"
)

const (
	startProcessActionName = "ABGIStartProcess"
	maxProcessStartDelay   = 10 * time.Minute
	defaultProcessWaitTime = 10 * time.Minute
	maxProcessWaitTime     = 60 * time.Minute
)

var (
	errInvalidStartProcessPath  = errors.New("启动程序必须是存在的绝对 .exe 或 .com 文件")
	errInvalidStartProcessArgs  = errors.New("启动程序参数不合法")
	errInvalidStartProcessDelay = errors.New("启动程序等待时间不合法")
)

// startProcessParam 是 ABGIStartProcess 自定义动作的受限启动参数。
type startProcessParam struct {
	Executable    string   `json:"executable"`
	Arguments     []string `json:"arguments"`
	WorkingDir    string   `json:"workingDirectory"`
	Wait          bool     `json:"wait"`
	StartDelay    int      `json:"startDelay"`
	WaitTimeoutMs int      `json:"waitTimeoutMs"`
}

type startProcessResult struct {
	PID              int    `json:"pid"`
	Executable       string `json:"executable"`
	WorkingDirectory string `json:"workingDirectory"`
	Waited           bool   `json:"waited"`
	Exited           bool   `json:"exited"`
}

type pipelineStartProcessPlan struct {
	Param startProcessParam
	Next  []string
}

// parsePipelineStartProcessPlan 识别 Pipeline 入口是否为连接目标前执行的启动程序步骤。
func parsePipelineStartProcessPlan(raw interface{}) (pipelineStartProcessPlan, bool, error) {
	node, ok := raw.(map[string]interface{})
	if !ok {
		return pipelineStartProcessPlan{}, false, nil
	}
	if !strings.EqualFold(maaNodeType(node["action"], ""), "Custom") {
		return pipelineStartProcessPlan{}, false, nil
	}
	params := flattenMaaNode(node)
	customAction := strings.TrimSpace(fmt.Sprint(params["custom_action"]))
	if customAction != startProcessActionName {
		return pipelineStartProcessPlan{}, false, nil
	}
	rawParam, exists := params["custom_action_param"]
	if !exists {
		return pipelineStartProcessPlan{}, true, errors.New("启动 Windows 程序缺少启动参数")
	}
	param, err := decodeStartProcessParam(rawParam)
	if err != nil {
		return pipelineStartProcessPlan{}, true, fmt.Errorf("启动 Windows 程序参数解析失败: %w", err)
	}
	if err = validateStartProcessParam(&param); err != nil {
		return pipelineStartProcessPlan{}, true, fmt.Errorf("启动 Windows 程序配置不可用: %w", err)
	}
	return pipelineStartProcessPlan{Param: param, Next: pipelineNextNodes(node["next"])}, true, nil
}

func pipelineNextNodes(value interface{}) []string {
	var values []interface{}
	switch typed := value.(type) {
	case nil:
		return nil
	case string:
		values = []interface{}{typed}
	case []string:
		values = make([]interface{}, 0, len(typed))
		for _, item := range typed {
			values = append(values, item)
		}
	case []interface{}:
		values = typed
	default:
		values = []interface{}{typed}
	}

	result := make([]string, 0, len(values))
	for _, value := range values {
		reference := parseMaaNodeReference(value)
		if reference.Name != "" && !reference.Anchor {
			result = append(result, reference.Name)
		}
	}
	return result
}

type maaNodeReference struct {
	Name     string
	JumpBack bool
	Anchor   bool
}

// parseMaaNodeReference 统一解析对象属性和 Maa v5 的方括号前缀写法。
func parseMaaNodeReference(value interface{}) maaNodeReference {
	var result maaNodeReference
	var name string
	switch typed := value.(type) {
	case string:
		name = typed
	case map[string]interface{}:
		name = firstMaaNodeName(typed["name"], typed["node"])
		result.JumpBack, _ = typed["jump_back"].(bool)
		result.Anchor, _ = typed["anchor"].(bool)
	default:
		return result
	}

	name = strings.TrimSpace(name)
	for strings.HasPrefix(name, "[") {
		end := strings.IndexByte(name, ']')
		if end <= 1 {
			break
		}
		switch strings.ToLower(strings.TrimSpace(name[1:end])) {
		case "jumpback":
			result.JumpBack = true
		case "anchor":
			result.Anchor = true
		default:
			result.Name = name
			return result
		}
		name = strings.TrimSpace(name[end+1:])
	}
	result.Name = name
	return result
}

func firstMaaNodeName(values ...interface{}) string {
	for _, value := range values {
		if name, ok := value.(string); ok && strings.TrimSpace(name) != "" {
			return strings.TrimSpace(name)
		}
	}
	return ""
}

// startProcessAction 使用标准库直接启动经过校验的 Windows 可执行程序。
type startProcessAction struct {
	service *Service
}

func (action startProcessAction) Run(_ *maa.Context, arg *maa.CustomActionArg) bool {
	param, err := decodeStartProcessParam(arg.CustomActionParam)
	if err != nil {
		action.report(arg.CurrentTaskName, "Process.Start.Failed", "error", fmt.Sprintf("启动参数解析失败: %v", err))
		return false
	}
	if err = validateStartProcessParam(&param); err != nil {
		action.report(arg.CurrentTaskName, "Process.Start.Failed", "error", fmt.Sprintf("启动参数不合法: %v", err))
		return false
	}
	result, err := executeStartProcess(param, func(event, level, message string) {
		action.report(arg.CurrentTaskName, event, level, message)
	})
	if result.PID > 0 && action.service != nil {
		action.service.recordLaunchedProcess(arg.CurrentTaskName, uint32(result.PID))
		action.service.recordLaunchedExecutable(arg.CurrentTaskName, param.Executable)
	}
	return err == nil
}

// StartProcessHandler 在 Maa Controller 建立前启动受限的本地程序。
func StartProcessHandler(c *gin.Context) {
	var raw map[string]interface{}
	if err := c.ShouldBindJSON(&raw); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "参数格式错误: " + err.Error()})
		return
	}
	param, err := decodeStartProcessParam(raw)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "启动参数解析失败: " + err.Error()})
		return
	}
	if err = validateStartProcessParam(&param); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "启动参数不合法: " + err.Error()})
		return
	}

	autoLog.Sugar.Infof("Maa 连接前启动 Windows 程序: client=%s executable=%s", c.ClientIP(), param.Executable)
	result, err := executeStartProcess(param, func(event, _ string, message string) {
		logMaaRuntimeEvent(event, "", message)
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error(), "data": result})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Windows 程序已启动", "data": result})
}

// executeStartProcess 只执行已经校验过的参数，供 Maa 自定义动作和连接前启动接口共用。
func executeStartProcess(param startProcessParam, report func(event, level, message string)) (startProcessResult, error) {
	result := startProcessResult{
		Executable:       param.Executable,
		WorkingDirectory: param.WorkingDir,
		Waited:           param.Wait,
	}
	report("Process.Start.Starting", "info", "正在启动 Windows 程序: "+param.Executable)

	var (
		cmd    *exec.Cmd
		ctx    context.Context
		cancel context.CancelFunc
	)
	if param.Wait {
		ctx, cancel = context.WithTimeout(context.Background(), time.Duration(param.WaitTimeoutMs)*time.Millisecond)
		defer cancel()
		cmd = exec.CommandContext(ctx, param.Executable, param.Arguments...)
	} else {
		cmd = exec.Command(param.Executable, param.Arguments...)
	}
	cmd.Dir = param.WorkingDir
	if err := cmd.Start(); err != nil {
		message := fmt.Sprintf("启动 Windows 程序失败: %v", err)
		report("Process.Start.Failed", "error", message)
		return result, errors.New(message)
	}
	result.PID = cmd.Process.Pid
	report("Process.Start.Succeeded", "info", fmt.Sprintf("Windows 程序已启动，PID=%d", result.PID))

	// 启动后延迟用于等待窗口和界面就绪，再继续执行后续 Maa 节点。
	if param.StartDelay > 0 {
		delay := time.Duration(param.StartDelay) * time.Millisecond
		if param.Wait {
			timer := time.NewTimer(delay)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				report("Process.Wait.Failed", "error", "等待程序时已超时")
				_ = cmd.Wait()
				return result, errors.New("等待程序时已超时")
			}
		} else {
			time.Sleep(delay)
		}
	}

	if !param.Wait {
		// 不等待退出时立即释放进程句柄，目标程序继续独立运行。
		if err := cmd.Process.Release(); err != nil {
			autoLog.Sugar.Warnf("Maa 释放 Windows 程序句柄失败: pid=%d error=%v", result.PID, err)
		}
		return result, nil
	}
	if err := cmd.Wait(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			report("Process.Wait.Failed", "error", "等待 Windows 程序退出超时")
			return result, errors.New("等待 Windows 程序退出超时")
		} else {
			message := fmt.Sprintf("Windows 程序异常退出: %v", err)
			report("Process.Wait.Failed", "error", message)
			return result, errors.New(message)
		}
	}
	result.Exited = true
	report("Process.Wait.Succeeded", "info", "Windows 程序已正常退出")
	return result, nil
}

func (action startProcessAction) report(node, event, level, message string) {
	displayNode := node
	if action.service != nil {
		displayNode = firstMaaRuntimeLabel(action.service.resolveMaaNodeLabel(nil, node), node)
	}
	if level == "error" {
		autoLog.Sugar.Errorf("Maa [%s] %s", displayNode, message)
	} else {
		autoLog.Sugar.Infof("Maa [%s] %s", displayNode, message)
	}
	if action.service != nil {
		action.service.appendActiveAsyncEvent(event, node, message)
	}
}

func decodeStartProcessParam(value interface{}) (startProcessParam, error) {
	var (
		param startProcessParam
		raw   []byte
		err   error
	)
	switch typed := value.(type) {
	case string:
		raw = []byte(strings.TrimSpace(typed))
	case []byte:
		raw = typed
	default:
		raw, err = json.Marshal(typed)
		if err != nil {
			return param, err
		}
	}
	if len(raw) == 0 {
		return param, errors.New("启动参数不能为空")
	}
	if err = json.Unmarshal(raw, &param); err != nil {
		return param, err
	}
	return param, nil
}

func validateStartProcessParam(param *startProcessParam) error {
	param.Executable = strings.TrimSpace(param.Executable)
	if param.Executable == "" || !filepath.IsAbs(param.Executable) {
		return errInvalidStartProcessPath
	}
	lowerPath := strings.ToLower(param.Executable)
	if strings.HasPrefix(param.Executable, `\\`) || strings.HasPrefix(lowerPath, `\\?\`) || strings.HasPrefix(lowerPath, `\\.\`) {
		return errInvalidStartProcessPath
	}
	path, err := filepath.Abs(param.Executable)
	if err != nil || !filepath.IsAbs(path) {
		return errInvalidStartProcessPath
	}
	path = filepath.Clean(path)
	volume := filepath.VolumeName(path)
	if len(volume) != 2 || volume[1] != ':' || strings.HasPrefix(path, `\\`) {
		return errInvalidStartProcessPath
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".exe" && ext != ".com" {
		return errInvalidStartProcessPath
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return errInvalidStartProcessPath
	}
	param.Executable = path

	param.WorkingDir = strings.TrimSpace(param.WorkingDir)
	if param.WorkingDir == "" {
		param.WorkingDir = filepath.Dir(path)
	} else {
		workingDir, err := filepath.Abs(param.WorkingDir)
		if err != nil {
			return errInvalidStartProcessPath
		}
		workingDir = filepath.Clean(workingDir)
		workingInfo, err := os.Stat(workingDir)
		if err != nil || !workingInfo.IsDir() {
			return errInvalidStartProcessPath
		}
		param.WorkingDir = workingDir
	}
	if len(param.Arguments) > 128 {
		return errInvalidStartProcessArgs
	}
	for _, value := range param.Arguments {
		if strings.ContainsRune(value, 0) {
			return errInvalidStartProcessArgs
		}
	}
	if param.StartDelay < 0 || time.Duration(param.StartDelay)*time.Millisecond > maxProcessStartDelay {
		return errInvalidStartProcessDelay
	}
	if param.Wait && param.WaitTimeoutMs == 0 {
		param.WaitTimeoutMs = int(defaultProcessWaitTime / time.Millisecond)
	}
	if param.WaitTimeoutMs < 0 || time.Duration(param.WaitTimeoutMs)*time.Millisecond > maxProcessWaitTime {
		return errInvalidStartProcessDelay
	}
	return nil
}
