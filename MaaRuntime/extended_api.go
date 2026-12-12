package MaaRuntime

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"auto-bgi/config"
	maa "github.com/MaaXYZ/maa-framework-go/v4"
	"github.com/gin-gonic/gin"
)

// SetupHandler 返回快速向导所需的环境诊断，即使 Maa 未启用也允许访问。
func SetupHandler(c *gin.Context) {
	result := gin.H{"enabled": config.Cfg.Maa.Enable, "framework": false, "resource": false, "pipeline": false, "user": false, "maaVersion": "", "dllVersion": "", "sdkVersion": ""}
	cfg := config.Cfg.Maa
	if cfg.LibDir == "" {
		cfg.LibDir = "lib\\MaaFramework\\bin"
	}
	if cfg.ResourceDir == "" {
		cfg.ResourceDir = "MaaResources"
	}
	if cfg.UserDir == "" {
		cfg.UserDir = "MaaUser"
	}
	if p, err := filepath.Abs(cfg.LibDir); err == nil {
		result["libDir"] = p
		if st, e := os.Stat(p); e == nil && st.IsDir() {
			result["framework"] = true
			if version, versionErr := windowsDLLVersion(filepath.Join(p, "MaaFramework.dll")); versionErr == nil {
				result["dllVersion"] = version
			}
		}
	}
	if p, err := filepath.Abs(cfg.ResourceDir); err == nil {
		result["resourceDir"] = p
		if st, e := os.Stat(p); e == nil && st.IsDir() {
			result["resource"] = true
		}
	}
	if p, err := filepath.Abs(filepath.Join(cfg.ResourceDir, "pipeline")); err == nil {
		result["pipelineDir"] = p
		if st, e := os.Stat(p); e == nil && st.IsDir() {
			result["pipeline"] = true
		} else if result["resource"] == true && os.MkdirAll(p, 0755) == nil {
			result["pipeline"] = true
		}
	}
	if p, err := filepath.Abs(cfg.UserDir); err == nil {
		result["userDir"] = p
		if st, e := os.Stat(p); e == nil && st.IsDir() {
			result["user"] = true
		} else if os.MkdirAll(p, 0755) == nil {
			result["user"] = true
		}
	}
	if p, err := filepath.Abs(filepath.Join("logs", "maa")); err == nil {
		result["logDir"] = p
	}
	result["sdkVersion"] = maaGoSDKVersion()
	if maa.IsInited() {
		result["maaVersion"] = maa.Version()
		result["dllVersion"] = maa.Version()
	}
	result["dynamicControllerRebind"] = true
	// 向工作台声明后端实际支持的简易自动化能力。
	result["capabilities"] = gin.H{"dynamicControllerRebind": true, "multiWindow": true, "mixedAdbAndWindows": false, "autoStartWindow": true, "uniqueWindowMatch": true, "targetPreview": true, "hotkey": true}
	result["ready"] = result["enabled"] == true && result["framework"] == true && result["resource"] == true && result["pipeline"] == true && result["user"] == true
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": result})
}

func maaGoSDKVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, dependency := range info.Deps {
		if dependency.Path == "github.com/MaaXYZ/maa-framework-go/v4" {
			if dependency.Replace != nil && dependency.Replace.Version != "" {
				return dependency.Replace.Version
			}
			return dependency.Version
		}
	}
	return ""
}

type connectionRequest struct {
	config.MaaConfig
	WindowHandle string `json:"WindowHandle"`
	WindowPID    uint32 `json:"WindowPID"`
	Restore      *bool  `json:"restore"`
	Activate     *bool  `json:"activate"`
	Persist      bool   `json:"persist"`
}

// ConnectionHandler 使用页面当前填写的目标配置建立连接。
func ConnectionHandler(c *gin.Context) {
	var req connectionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "参数格式错误: " + err.Error()})
		return
	}
	cfg := req.MaaConfig
	if cfg.Controller == "" {
		cfg.Controller = config.Cfg.Maa.Controller
	}
	if cfg.LibDir == "" {
		cfg.LibDir = config.Cfg.Maa.LibDir
	}
	if cfg.ResourceDir == "" {
		cfg.ResourceDir = config.Cfg.Maa.ResourceDir
	}
	if cfg.UserDir == "" {
		cfg.UserDir = config.Cfg.Maa.UserDir
	}
	if cfg.AdbPath == "" {
		cfg.AdbPath = config.Cfg.Maa.AdbPath
	}
	selector, err := newDesktopWindowSelector(req.WindowHandle, req.WindowPID, cfg.WindowName, cfg.WindowClassName, cfg.ProcessName)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error(), "data": DefaultService.Status()})
		return
	}
	if !DefaultService.runMu.TryLock() {
		c.JSON(http.StatusConflict, gin.H{"status": "error", "message": "Maa 任务运行中，不能重新连接目标", "data": DefaultService.Status()})
		return
	}
	defer DefaultService.runMu.Unlock()
	if err = DefaultService.InitWithDesktopWindow(cfg, selector); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error(), "data": DefaultService.Status()})
		return
	}
	activationError := ""
	if strings.EqualFold(strings.TrimSpace(cfg.Controller), "win32") && boolPointerValue(req.Activate, true) {
		if err = DefaultService.ensureWin32WindowReadyWithRestore(boolPointerValue(req.Restore, true)); err != nil {
			activationError = err.Error()
		}
	}
	if req.Persist {
		DefaultService.mu.Lock()
		persisted := DefaultService.cfg
		DefaultService.mu.Unlock()
		// 仅在写入默认目标期间持有配置锁，避免覆盖仓库选择或阻塞连接操作。
		unlockBGIUpdate := config.LockBGIUpdateConfig()
		config.Cfg.Maa = persisted
		config.Cfg.Maa.Enable = true
		writeErr := config.WriteConfig()
		unlockBGIUpdate()
		if writeErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "连接成功，但保存默认目标失败: " + writeErr.Error(), "data": DefaultService.Status()})
			return
		}
	}
	status := DefaultService.Status()
	if activationError != "" {
		status["activated"] = false
		status["activationError"] = activationError
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": status})
}

func boolPointerValue(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}

// ActivateTargetHandler 恢复并激活当前已连接的 Win32 窗口。
func ActivateTargetHandler(c *gin.Context) {
	if err := DefaultService.ActivateWindow(true); err != nil {
		status := DefaultService.Status()
		status["activated"] = false
		status["activationError"] = err.Error()
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error(), "data": status})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": DefaultService.Status()})
}

type targetScanRequest struct {
	Controller      string
	WindowName      string
	WindowClassName string
	ProcessName     string
	AdbPath         string
	AdbAddress      string
}

// TargetsScanHandler 根据请求参数扫描窗口或 ADB 设备，不读取旧页面配置。
func TargetsScanHandler(c *gin.Context) {
	var req targetScanRequest
	_ = c.ShouldBindJSON(&req)
	controller := strings.ToLower(strings.TrimSpace(req.Controller))
	if controller == "adb" {
		devices, err := findAdbDevices(req.AdbPath)
		if err != nil {
			c.JSON(400, gin.H{"status": "error", "message": err.Error()})
			return
		}
		data := make([]gin.H, 0, len(devices))
		for _, d := range devices {
			if req.AdbAddress != "" && d.Address != req.AdbAddress {
				continue
			}
			data = append(data, gin.H{"name": d.Name, "address": d.Address, "adbPath": d.AdbPath, "screencapMethod": d.ScreencapMethod.String(), "inputMethod": d.InputMethod.String(), "config": d.Config})
		}
		c.JSON(200, gin.H{"status": "success", "data": data})
		return
	}
	if err := ensureFramework(config.Cfg.Maa); err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}
	windows, err := maaFindWindows()
	if err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}
	processes, _ := snapshotWindowProcesses()
	data := make([]gin.H, 0, len(windows))
	for _, w := range windows {
		if req.WindowName != "" && !fuzzyWindowFieldMatch(w.WindowName, req.WindowName) {
			continue
		}
		m, metricsOK := getDesktopWindowMetrics(w.Handle)
		process := windowProcessMetadata(w.Handle, processes)
		if req.WindowClassName != "" && !fuzzyWindowFieldMatch(w.ClassName, req.WindowClassName) {
			continue
		}
		if req.ProcessName != "" && !fuzzyProcessNameMatch(process.ProcessName, req.ProcessName) {
			continue
		}
		usable := metricsOK && m.usable()
		available := metricsOK && (usable || m.restorable())
		data = append(data, gin.H{"handle": formatDesktopWindowHandle(w.Handle), "className": w.ClassName, "windowName": w.WindowName, "windowX": m.WindowX, "windowY": m.WindowY, "windowWidth": m.WindowWidth, "windowHeight": m.WindowHeight, "clientWidth": m.ClientWidth, "clientHeight": m.ClientHeight, "visible": m.Visible, "minimized": m.Minimized, "usable": usable, "available": available, "pid": process.PID, "parentPid": process.ParentPID, "processName": process.ProcessName})
	}
	c.JSON(200, gin.H{"status": "success", "data": data})
}

// maaFindWindows 单独封装 SDK 调用，便于扫描接口复用。
func maaFindWindows() ([]*maa.DesktopWindow, error) { return maa.FindDesktopWindows() }

type templateInfo struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Controller  string                 `json:"controller"`
	Content     map[string]interface{} `json:"content"`
}

// preferredOcrModelName 从当前资源中选择完整 OCR 模型，避免模板绑定不存在的固定版本。
func preferredOcrModelName() string {
	models, err := listOcrModels()
	if err != nil {
		return ""
	}
	available := make(map[string]bool, len(models))
	for _, model := range models {
		if model.HasDet && model.HasRec && model.HasKeys {
			available[model.Value] = true
		}
	}
	for _, name := range []string{"ppocr_v6", "ppocr_v5/zh_cn", "ppocr_v4/zh_cn", "ppocr_v3/zh_cn"} {
		if available[name] {
			return name
		}
	}
	for _, model := range models {
		if available[model.Value] {
			return model.Value
		}
	}
	return ""
}

// TemplatesHandler 返回内置的新手模板，不依赖被忽略的资源目录。
func TemplatesHandler(c *gin.Context) {
	textClick := map[string]interface{}{"recognition": "OCR", "expected": []string{}, "action": "Click", "next": ""}
	if model := preferredOcrModelName(); model != "" {
		textClick["model"] = model
	}
	items := []templateInfo{
		{ID: "launch-program", Name: "启动 Windows 程序", Description: "启动本机 exe 程序，等待界面就绪后继续", Controller: "win32", Content: map[string]interface{}{"launch_program": map[string]interface{}{
			"recognition":   "DirectHit",
			"action":        "Custom",
			"custom_action": startProcessActionName,
			"custom_action_param": map[string]interface{}{
				"executable":       "",
				"arguments":        []interface{}{},
				"workingDirectory": "",
				"wait":             false,
				"startDelay":       1500,
			},
		}}},
		{ID: "launch-app", Name: "启动应用", Description: "通过应用包名启动目标应用", Controller: "adb", Content: map[string]interface{}{"launch_app": map[string]interface{}{"recognition": "DirectHit", "action": "StartApp", "package": ""}}},
		{ID: "stop-app", Name: "关闭应用", Description: "通过应用包名关闭目标应用", Controller: "adb", Content: map[string]interface{}{"stop_app": map[string]interface{}{"recognition": "DirectHit", "action": "StopApp", "package": ""}}},
		{ID: "text-click", Name: "识别文字并点击", Description: "识别屏幕上的文字后点击", Controller: "win32", Content: map[string]interface{}{"click_text": textClick}},
		{ID: "image-click", Name: "截图识别并点击", Description: "使用图片模板匹配后点击", Controller: "win32", Content: map[string]interface{}{"click_image": map[string]interface{}{"recognition": "TemplateMatch", "template": "", "action": "Click", "next": ""}}},
		{ID: "coordinate-click", Name: "固定坐标点击", Description: "激活当前目标窗口后点击固定坐标", Controller: "win32", Content: map[string]interface{}{"click_point": map[string]interface{}{"recognition": "DirectHit", "target": []interface{}{0, 0}, "action": "Custom", "custom_action": focusedClickActionName, "custom_action_param": map[string]interface{}{"target": []interface{}{0, 0}}}}},
		{ID: "input-text", Name: "输入文本", Description: "向当前目标输入一段文字", Controller: "win32", Content: map[string]interface{}{"input_text": map[string]interface{}{"recognition": "DirectHit", "action": "InputText", "input_text": ""}}},
		{ID: "key", Name: "按键", Description: "发送键盘按键", Controller: "win32", Content: map[string]interface{}{"press_key": map[string]interface{}{"recognition": "DirectHit", "action": "ClickKey", "key": 13}}},
		{ID: "wait", Name: "等待", Description: "等待指定时间后继续", Controller: "win32", Content: map[string]interface{}{"wait": map[string]interface{}{"recognition": "DirectHit", "action": "DoNothing", "post_delay": 1000}}},
		{ID: "loop", Name: "重复执行", Description: "按指定次数重复当前步骤", Controller: "win32", Content: map[string]interface{}{"repeat_step": map[string]interface{}{"recognition": "DirectHit", "action": "DoNothing", "repeat": 2, "repeat_delay": 500}}},
		{ID: "open-and-click", Name: "启动应用并点击", Description: "启动应用后等待界面出现，再识别图片并点击", Controller: "adb", Content: map[string]interface{}{
			"launch_app":  map[string]interface{}{"recognition": "DirectHit", "action": "StartApp", "package": "", "next": []interface{}{"click_image"}},
			"click_image": map[string]interface{}{"recognition": "TemplateMatch", "template": "", "action": "Click"},
		}},
	}
	c.JSON(200, gin.H{"status": "success", "data": items})
}

// ImageUploadHandler 支持 multipart 文件或 JSON dataUrl 上传图片资源。
func ImageUploadHandler(c *gin.Context) {
	root, err := imageRoot()
	if err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}
	name := strings.TrimSpace(c.PostForm("name"))
	var data []byte
	if file, h, e := c.Request.FormFile("file"); e == nil {
		defer file.Close()
		name = firstNonEmpty(name, h.Filename)
		// 多读取 1 字节用于识别超限文件，避免将截断内容误存为完整图片。
		data, err = io.ReadAll(io.LimitReader(file, (10<<20)+1))
	} else {
		var req struct {
			Name    string `json:"name"`
			DataURL string `json:"dataUrl"`
		}
		if e = c.ShouldBindJSON(&req); e != nil {
			c.JSON(400, gin.H{"status": "error", "message": "请上传图片文件或 dataUrl"})
			return
		}
		name = firstNonEmpty(name, req.Name)
		raw := req.DataURL
		if i := strings.Index(raw, ","); i >= 0 {
			raw = raw[i+1:]
		}
		if len(raw) > 14<<20 {
			c.JSON(400, gin.H{"status": "error", "message": "图片大小不能超过 10 MB"})
			return
		}
		data, err = base64.StdEncoding.DecodeString(raw)
	}
	if err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}
	if len(data) == 0 || len(data) > 10<<20 {
		c.JSON(400, gin.H{"status": "error", "message": "图片大小必须大于 0 且不超过 10 MB"})
		return
	}
	name, err = safeImageName(name)
	if err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}
	path := filepath.Join(root, name)
	if err = os.MkdirAll(filepath.Dir(path), 0755); err == nil {
		err = os.WriteFile(path, data, 0644)
	}
	if err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(200, gin.H{"status": "success", "data": gin.H{"name": filepath.ToSlash(name), "size": len(data)}})
}

// ImageDeleteHandler 删除资源目录中的图片。
func ImageDeleteHandler(c *gin.Context) {
	name, err := safeImageName(c.Query("name"))
	if err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}
	root, err := imageRoot()
	if err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}
	path := filepath.Join(root, name)
	if err = os.Remove(path); err != nil {
		c.JSON(404, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(200, gin.H{"status": "success"})
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
func safeImageName(name string) (string, error) {
	name = filepath.Clean(filepath.FromSlash(strings.TrimSpace(name)))
	if name == "" || filepath.IsAbs(name) || strings.HasPrefix(name, "..") || strings.Contains(name, string(filepath.Separator)+".."+string(filepath.Separator)) {
		return "", fmt.Errorf("非法图片文件名")
	}
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".bmp":
	default:
		return "", fmt.Errorf("不支持的图片格式")
	}
	return name, nil
}

type validateRequest struct {
	File    string                 `json:"file"`
	Entry   string                 `json:"entry"`
	Content map[string]interface{} `json:"content"`
}

// PipelineValidateHandler 对节点、入口、引用和常见资源参数进行预检。
func PipelineValidateHandler(c *gin.Context) {
	var req validateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}
	content := req.Content
	entry := strings.TrimSpace(req.Entry)
	if content == nil && req.File != "" {
		var err error
		var firstEntry string
		content, _, firstEntry, err = readPipelineContentWithEntry(req.File)
		if err != nil {
			c.JSON(400, gin.H{"status": "error", "message": err.Error()})
			return
		}
		if entry == "" {
			entry = defaultPipelineEntryWithFirst(content, firstEntry)
		}
	}
	result := validatePipelineAtEntry(content, entry)
	c.JSON(200, gin.H{"status": "success", "data": result})
}

func validatePipeline(content map[string]interface{}) gin.H {
	return validatePipelineAtEntry(content, "")
}

func validatePipelineAtEntry(content map[string]interface{}, requestedEntry string) gin.H {
	errs := make([]gin.H, 0)
	missingImages := []string{}
	missingModels := []string{}
	if len(content) == 0 {
		errs = append(errs, gin.H{"path": "", "code": "empty", "level": "error", "message": "Pipeline 没有节点"})
	}
	entry := pipelineAnalysisEntry(content, requestedEntry)
	if requested := strings.TrimSpace(requestedEntry); requested != "" {
		if _, exists := content[requested]; !exists {
			entry = ""
			errs = append(errs, gin.H{"path": "entry", "code": "invalid_entry", "level": "error", "message": "入口步骤不存在: " + requested})
		}
	} else if entry == "" && len(content) > 0 {
		errs = append(errs, gin.H{"path": "", "code": "entry", "level": "error", "message": "找不到开始步骤"})
	}
	for id, raw := range content {
		node, ok := raw.(map[string]interface{})
		if !ok {
			errs = append(errs, gin.H{"path": id, "stepId": id, "code": "invalid_node", "level": "error", "message": "步骤内容必须是对象"})
			continue
		}
		params := flattenMaaNode(node)
		recognition := maaNodeType(node["recognition"], "DirectHit")
		action := maaNodeType(node["action"], "DoNothing")
		for _, key := range []string{"next", "on_error", "onError"} {
			if v, ok := node[key]; ok {
				checkRefsAtPath(v, id, key, content, &errs)
			}
		}
		if roi, exists := params["roi"]; exists && !validMaaRect(roi) {
			errs = append(errs, gin.H{"path": "roi", "stepId": id, "code": "invalid_roi", "level": "error", "message": "识别范围必须是 [x, y, 宽, 高]，且宽高大于 0"})
		}
		if strings.EqualFold(recognition, "TemplateMatch") {
			if t, ok := params["template"].(string); ok && strings.TrimSpace(t) != "" {
				t = strings.TrimSpace(t)
				if _, e := safeImageName(t); e == nil {
					root, _ := imageRoot()
					if _, e = os.Stat(filepath.Join(root, filepath.FromSlash(t))); os.IsNotExist(e) {
						missingImages = append(missingImages, t)
						errs = append(errs, gin.H{"path": "template", "stepId": id, "code": "missing_image", "level": "error", "message": "图片资源不存在: " + t})
					}
				} else {
					errs = append(errs, gin.H{"path": "template", "stepId": id, "code": "invalid_image", "level": "error", "message": "图片资源路径不合法"})
				}
			} else {
				errs = append(errs, gin.H{"path": "template", "stepId": id, "code": "required", "level": "error", "message": "请配置图片资源"})
			}
		}
		if strings.EqualFold(recognition, "OCR") {
			m := ""
			if raw, exists := params["model"]; exists && raw != nil {
				value, ok := raw.(string)
				if !ok {
					errs = append(errs, gin.H{"path": "model", "stepId": id, "code": "invalid_model", "level": "error", "message": "OCR 模型必须是目录名称"})
					continue
				}
				m = strings.TrimSpace(value)
			}

			root, rootErr := ocrModelRoot()
			if rootErr != nil {
				errs = append(errs, gin.H{"path": "model", "stepId": id, "code": "model_root", "level": "error", "message": "读取 OCR 模型目录失败: " + rootErr.Error()})
				continue
			}
			modelDir := root
			modelName := "默认模型"
			if m != "" {
				clean := filepath.Clean(filepath.FromSlash(m))
				if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
					errs = append(errs, gin.H{"path": "model", "stepId": id, "code": "invalid_model", "level": "error", "message": "OCR 模型目录不合法"})
					continue
				}
				modelDir = filepath.Join(root, clean)
				modelName = m
			}

			onlyRec, _ := params["only_rec"].(bool)
			requiredFiles := []string{"rec.onnx", "keys.txt"}
			if !onlyRec {
				requiredFiles = append([]string{"det.onnx"}, requiredFiles...)
			}
			missingFiles := make([]string, 0, len(requiredFiles))
			for _, name := range requiredFiles {
				if !regularFileExists(filepath.Join(modelDir, name)) {
					missingFiles = append(missingFiles, name)
				}
			}
			if len(missingFiles) > 0 {
				if m != "" {
					missingModels = append(missingModels, m)
				}
				message := fmt.Sprintf("OCR 模型不可用: %s（缺少 %s）", modelName, strings.Join(missingFiles, "、"))
				if m == "" {
					message += "，请在快速模式中选择模型或在 OCR 根目录配置默认模型"
				}
				errs = append(errs, gin.H{"path": "model", "stepId": id, "code": "missing_model", "level": "error", "message": message})
			}
		}
		switch action {
		case "Click":
			if target, exists := params["target"]; exists {
				if targetName, isName := target.(string); isName {
					checkRefsAtPath(targetName, id, "target", content, &errs)
				} else if !validMaaPointOrRect(target) {
					errs = append(errs, gin.H{"path": "target", "stepId": id, "code": "invalid_target", "level": "error", "message": "点击位置必须是 [x, y]、[x, y, 宽, 高] 或其他步骤名称"})
				}
			}
		case "ClickKey", "Key":
			if key, exists := params["key"]; !exists || strings.TrimSpace(fmt.Sprint(key)) == "" {
				errs = append(errs, gin.H{"path": "key", "stepId": id, "code": "required", "level": "error", "message": "按键步骤需要配置按键"})
			}
		case "InputText":
			if input, exists := params["input_text"]; !exists || strings.TrimSpace(fmt.Sprint(input)) == "" {
				errs = append(errs, gin.H{"path": "input_text", "stepId": id, "code": "required", "level": "error", "message": "输入文本步骤需要填写内容"})
			}
		case "StartApp", "StopApp":
			if packageName, ok := params["package"].(string); !ok || strings.TrimSpace(packageName) == "" {
				errs = append(errs, gin.H{"path": "package", "stepId": id, "code": "required", "level": "error", "message": "应用步骤需要填写包名"})
			}
		case "Custom":
			customAction, _ := params["custom_action"].(string)
			customAction = strings.TrimSpace(customAction)
			if customAction == "" {
				errs = append(errs, gin.H{"path": "custom_action", "stepId": id, "code": "required", "level": "error", "message": "自定义动作需要填写动作名称"})
				break
			}
			if customAction == startProcessActionName {
				raw, exists := params["custom_action_param"]
				if !exists {
					errs = append(errs, gin.H{"path": "custom_action_param.executable", "stepId": id, "code": "required", "level": "error", "message": "启动 Windows 程序需要填写 exe 路径"})
					break
				}
				processParam, parseErr := decodeStartProcessParam(raw)
				if parseErr != nil {
					errs = append(errs, gin.H{"path": "custom_action_param", "stepId": id, "code": "invalid_process_param", "level": "error", "message": "Windows 程序启动参数格式错误: " + parseErr.Error()})
					break
				}
				if validateErr := validateStartProcessParam(&processParam); validateErr != nil {
					errs = append(errs, gin.H{"path": "custom_action_param", "stepId": id, "code": "invalid_process_param", "level": "error", "message": "Windows 程序启动配置不可用: " + validateErr.Error()})
				}
			} else if customAction == acquireWindowActionName {
				raw, exists := params["custom_action_param"]
				if !exists {
					errs = append(errs, gin.H{"path": "custom_action_param", "stepId": id, "code": "required", "level": "error", "message": "获取窗口需要填写窗口选择条件"})
					break
				}
				windowParam, parseErr := decodeAcquireWindowParamValue(raw)
				if parseErr != nil {
					errs = append(errs, gin.H{"path": "custom_action_param", "stepId": id, "code": "invalid_window_param", "level": "error", "message": "获取窗口参数不可用: " + parseErr.Error()})
					break
				}
				if launchStepID := windowParam.Selector.LaunchStepID; launchStepID != "" {
					linkedRaw, linkedExists := content[launchStepID]
					if !linkedExists {
						errs = append(errs, gin.H{"path": "custom_action_param.selector.launchStepId", "stepId": id, "code": "broken_reference", "level": "error", "message": "关联的启动步骤不存在: " + launchStepID})
					} else if linkedNode, linkedOK := linkedRaw.(map[string]interface{}); !linkedOK || !strings.EqualFold(maaNodeType(linkedNode["action"], ""), "Custom") || strings.TrimSpace(fmt.Sprint(flattenMaaNode(linkedNode)["custom_action"])) != startProcessActionName {
						errs = append(errs, gin.H{"path": "custom_action_param.selector.launchStepId", "stepId": id, "code": "invalid_launch_reference", "level": "error", "message": "关联步骤必须是“启动程序”节点: " + launchStepID})
					}
				}
			} else if customAction == switchWindowActionName {
				raw, exists := params["custom_action_param"]
				if !exists {
					errs = append(errs, gin.H{"path": "custom_action_param", "stepId": id, "code": "required", "level": "error", "message": "切换窗口需要填写窗口别名或直接选择器"})
					break
				}
				if _, parseErr := decodeSwitchWindowParamValue(raw); parseErr != nil {
					errs = append(errs, gin.H{"path": "custom_action_param", "stepId": id, "code": "invalid_window_param", "level": "error", "message": "切换窗口参数不可用: " + parseErr.Error()})
				}
			} else if customAction == focusedClickActionName {
				if target, exists := params["target"]; exists {
					if targetName, isName := target.(string); isName {
						checkRefsAtPath(targetName, id, "target", content, &errs)
					} else if !validMaaPointOrRect(target) {
						errs = append(errs, gin.H{"path": "target", "stepId": id, "code": "invalid_target", "level": "error", "message": "点击位置必须是 [x, y]、[x, y, 宽, 高] 或其他步骤名称"})
					}
				}
			} else if customAction == hotkeyActionName {
				raw, exists := params["custom_action_param"]
				if !exists {
					errs = append(errs, gin.H{"path": "custom_action_param.keys", "stepId": id, "code": "required", "level": "error", "message": "快捷键需要配置按键序列"})
				} else if _, parseErr := decodeHotkeyParam(raw); parseErr != nil {
					errs = append(errs, gin.H{"path": "custom_action_param.keys", "stepId": id, "code": "invalid_hotkey", "level": "error", "message": "快捷键参数不可用: " + parseErr.Error()})
				}
			}
		}
	}
	if entry != "" {
		for _, issue := range analyzePipelineWindowAliases(content, entry) {
			errs = append(errs, gin.H{
				"path":    "nodes." + issue.NodeID + ".custom_action_param.alias",
				"stepId":  issue.NodeID,
				"code":    "window-alias-not-acquired",
				"level":   "error",
				"message": "窗口别名尚未在所有路径上获取: " + issue.Alias,
			})
		}
		for _, issue := range analyzePipelineWindowContexts(content, entry) {
			errs = append(errs, gin.H{
				"path":    "nodes." + issue.NodeID + ".window",
				"stepId":  issue.NodeID,
				"code":    "ambiguous-window-context",
				"level":   "error",
				"message": "步骤存在多个窗口来源（" + strings.Join(issue.Aliases, "、") + "），请在前面显式加入切换窗口步骤",
			})
		}
	}
	missingImages = uniqueSortedStrings(missingImages)
	missingModels = uniqueSortedStrings(missingModels)
	return gin.H{"valid": len(errs) == 0, "errors": errs, "missingImages": missingImages, "missingModels": missingModels}
}

func checkRefs(v interface{}, from string, content map[string]interface{}, errs *[]gin.H) {
	checkRefsAtPath(v, from, "next", content, errs)
}

func checkRefsAtPath(v interface{}, from, path string, content map[string]interface{}, errs *[]gin.H) {
	switch x := v.(type) {
	case string:
		reference := parseMaaNodeReference(x)
		if reference.Anchor {
			return
		}
		if target := reference.Name; target != "" {
			if _, ok := content[target]; !ok {
				*errs = append(*errs, gin.H{"path": path, "stepId": from, "code": "broken_reference", "level": "error", "message": "引用的步骤不存在: " + target})
			}
		}
	case map[string]interface{}:
		reference := parseMaaNodeReference(x)
		if reference.Anchor {
			return
		}
		checkRefsAtPath(reference.Name, from, path, content, errs)
	case []interface{}:
		for _, item := range x {
			checkRefsAtPath(item, from, path, content, errs)
		}
	case []string:
		for _, item := range x {
			checkRefsAtPath(item, from, path, content, errs)
		}
	}
}

func flattenMaaNode(node map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{}, len(node)+8)
	for key, value := range node {
		result[key] = value
	}
	for _, key := range []string{"recognition", "action"} {
		if typed, ok := node[key].(map[string]interface{}); ok {
			if params, ok := typed["param"].(map[string]interface{}); ok {
				for paramKey, value := range params {
					result[paramKey] = value
				}
			}
		}
	}
	return result
}

func maaNodeType(value interface{}, fallback string) string {
	if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
		return strings.TrimSpace(text)
	}
	if typed, ok := value.(map[string]interface{}); ok {
		for _, key := range []string{"type", "name"} {
			if text, ok := typed[key].(string); ok && strings.TrimSpace(text) != "" {
				return strings.TrimSpace(text)
			}
		}
	}
	return fallback
}

func validMaaRect(value interface{}) bool {
	numbers, ok := maaNumberSlice(value)
	return ok && len(numbers) == 4 && numbers[2] > 0 && numbers[3] > 0
}

func validMaaPointOrRect(value interface{}) bool {
	numbers, ok := maaNumberSlice(value)
	if !ok {
		return false
	}
	return len(numbers) == 2 || len(numbers) == 4 && numbers[2] > 0 && numbers[3] > 0
}

func maaNumberSlice(value interface{}) ([]float64, bool) {
	items, ok := value.([]interface{})
	if !ok {
		switch typed := value.(type) {
		case []int:
			result := make([]float64, len(typed))
			for index, item := range typed {
				result[index] = float64(item)
			}
			return result, true
		case []float64:
			return typed, true
		default:
			return nil, false
		}
	}
	result := make([]float64, 0, len(items))
	for _, item := range items {
		number, ok := maaNumber(item)
		if !ok {
			return nil, false
		}
		result = append(result, number)
	}
	return result, true
}

func maaNumber(value interface{}) (float64, bool) {
	switch number := value.(type) {
	case float64:
		return number, true
	case float32:
		return float64(number), true
	case int:
		return float64(number), true
	case int32:
		return float64(number), true
	case int64:
		return float64(number), true
	case json.Number:
		parsed, err := number.Float64()
		return parsed, err == nil
	default:
		return 0, false
	}
}

func uniqueSortedStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

type maaJob struct {
	ID            string        `json:"id"`
	Status        string        `json:"status"`
	Entry         string        `json:"entry"`
	MaaTaskID     int64         `json:"maaTaskId,omitempty"`
	CurrentNode   string        `json:"currentNode,omitempty"`
	NodeID        string        `json:"nodeId,omitempty"`
	NodeLabel     string        `json:"nodeLabel,omitempty"`
	WindowAlias   string        `json:"windowAlias,omitempty"`
	FailedPath    string        `json:"failedPath,omitempty"`
	Progress      int           `json:"progress"`
	TotalNodes    int           `json:"totalNodes,omitempty"`
	Events        []maaJobEvent `json:"events"`
	Result        gin.H         `json:"result,omitempty"`
	Error         string        `json:"error,omitempty"`
	StartedAt     time.Time     `json:"startedAt"`
	FinishedAt    *time.Time    `json:"finishedAt,omitempty"`
	stopRequested bool
	completed     map[string]struct{}
}

// maaJobEvent 保存 Maa 回调中的任务和节点状态，供轮询接口展示。
type maaJobEvent struct {
	At          time.Time `json:"at"`
	Type        string    `json:"type"`
	Node        string    `json:"node,omitempty"`
	NodeID      string    `json:"nodeId,omitempty"`
	NodeLabel   string    `json:"nodeLabel,omitempty"`
	WindowAlias string    `json:"windowAlias,omitempty"`
	FailedPath  string    `json:"failedPath,omitempty"`
	TaskID      int64     `json:"taskId,omitempty"`
	Message     string    `json:"message,omitempty"`
}

type maaJobEventContext struct {
	NodeID      string
	NodeLabel   string
	WindowAlias string
	FailedPath  string
}

var maaJobs = struct {
	sync.RWMutex
	values map[string]*maaJob
}{values: map[string]*maaJob{}}

var maaTaskJobs = struct {
	sync.RWMutex
	values map[int64]string
}{values: map[int64]string{}}

// AsyncRunHandler 异步执行 Pipeline，前端可通过 jobs 接口轮询状态。
func AsyncRunHandler(c *gin.Context) {
	var req RunRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"status": "error", "message": err.Error()})
		return
	}
	AsyncRunRequest(req, c)
}

// AsyncRunRequest 创建异步任务并立即返回任务编号。
func AsyncRunRequest(req RunRequest, c *gin.Context) {
	id := fmt.Sprintf("maa-%d", time.Now().UnixNano())
	job := &maaJob{
		ID:         id,
		Status:     "queued",
		Entry:      strings.TrimSpace(req.Entry),
		Progress:   1,
		TotalNodes: maaOverrideNodeCount(req.Override),
		StartedAt:  time.Now(),
		Events:     make([]maaJobEvent, 0, 16),
		completed:  make(map[string]struct{}),
	}
	maaJobs.Lock()
	pruneMaaJobsLocked()
	maaJobs.values[id] = job
	maaJobs.Unlock()
	go func() {
		maaJobs.Lock()
		job.Status = "running"
		job.Progress = 3
		maaJobs.Unlock()
		appendMaaJobEvent(id, "Tasker.Task.Queued", "", 0, "等待 Maa 执行器")
		logMaaRuntimeEvent("Tasker.Task.Queued", "", "等待 Maa 执行器")
		result, err := DefaultService.RunAsyncJob(req.Entry, req.Override, id)
		now := time.Now()
		maaJobs.Lock()
		job.FinishedAt = &now
		stopped, failed := maaRunTerminalState(result, err, job.stopRequested)
		if stopped {
			job.Status = "stopped"
			job.Result = result
			job.Error = ""
		} else if failed {
			job.Status = "failed"
			job.Result = result
			if err != nil {
				job.Error = err.Error()
			} else {
				job.Error = "Maa 任务执行失败"
				if label := firstMaaRuntimeLabel(job.NodeLabel, job.CurrentNode); label != "" {
					job.Error += ": " + label
				}
			}
		} else {
			job.Status = "success"
			job.Result = result
			// on_error 分支已恢复时，终态不能继续携带中间失败路径。
			job.FailedPath = ""
		}
		job.Progress = 100
		taskID := job.MaaTaskID
		errorMessage := job.Error
		currentNode := job.CurrentNode
		currentLabel := job.NodeLabel
		windowAlias := job.WindowAlias
		failedPath := job.FailedPath
		maaJobs.Unlock()
		if stopped {
			appendMaaJobEventWithContext(id, "Job.Stopped", maaJobEventContext{NodeID: currentNode, NodeLabel: currentLabel, WindowAlias: windowAlias, FailedPath: failedPath}, taskID, "Maa 任务已停止")
			logMaaRuntimeEvent("Job.Stopped", firstMaaRuntimeLabel(currentLabel, currentNode), "Maa 任务已停止")
		} else if failed {
			appendMaaJobEventWithContext(id, "Job.Failed", maaJobEventContext{NodeID: currentNode, NodeLabel: currentLabel, WindowAlias: windowAlias, FailedPath: failedPath}, taskID, errorMessage)
			logMaaRuntimeEvent("Job.Failed", firstMaaRuntimeLabel(currentLabel, currentNode), errorMessage)
		} else {
			appendMaaJobEvent(id, "Job.Succeeded", "", taskID, "任务执行成功")
			logMaaRuntimeEvent("Job.Succeeded", "", "任务执行成功")
		}
		unbindMaaJobTask(taskID)
	}()
	c.JSON(202, gin.H{"status": "success", "data": gin.H{"jobId": id, "status": "queued"}})
}

const maxMaaJobEvents = 200
const maxMaaJobs = 50

func maaJobTerminal(status string) bool {
	return status == "success" || status == "failed" || status == "stopped"
}

// requestMaaJobStop 先登记取消意图，使尚在排队或准备 Controller 的任务也能被可靠停止。
func requestMaaJobStop(jobID string) (bool, error) {
	jobID = strings.TrimSpace(jobID)
	maaJobs.Lock()
	defer maaJobs.Unlock()
	job, ok := maaJobs.values[jobID]
	if !ok || job == nil {
		return false, fmt.Errorf("Maa 任务不存在: %s", jobID)
	}
	if maaJobTerminal(job.Status) {
		return false, nil
	}
	job.stopRequested = true
	return true, nil
}

func maaJobStopRequested(jobID string) bool {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return false
	}
	maaJobs.RLock()
	job := maaJobs.values[jobID]
	requested := job != nil && job.stopRequested
	maaJobs.RUnlock()
	return requested
}

// pruneMaaJobsLocked 只淘汰最早结束的内存任务，当前运行任务始终保留。
func pruneMaaJobsLocked() {
	if len(maaJobs.values) < maxMaaJobs {
		return
	}
	type finishedJob struct {
		id string
		at time.Time
	}
	finished := make([]finishedJob, 0, len(maaJobs.values))
	for id, job := range maaJobs.values {
		if job == nil || !maaJobTerminal(job.Status) {
			continue
		}
		at := job.StartedAt
		if job.FinishedAt != nil {
			at = *job.FinishedAt
		}
		finished = append(finished, finishedJob{id: id, at: at})
	}
	sort.Slice(finished, func(i, j int) bool { return finished[i].at.Before(finished[j].at) })
	removeCount := len(maaJobs.values) - maxMaaJobs + 1
	for index := 0; index < removeCount && index < len(finished); index++ {
		delete(maaJobs.values, finished[index].id)
	}
}

// bindMaaJobTask 建立 HTTP 任务与 Maa SDK 任务 ID 的对应关系。
func bindMaaJobTask(jobID string, taskID int64) {
	if jobID == "" || taskID == 0 {
		return
	}
	maaJobs.Lock()
	if job, ok := maaJobs.values[jobID]; ok {
		// 根任务最先进入回调，后续子任务只建立反向映射，不能覆盖根任务 ID。
		if job.MaaTaskID == 0 {
			job.MaaTaskID = taskID
		}
	}
	maaJobs.Unlock()
	maaTaskJobs.Lock()
	maaTaskJobs.values[taskID] = jobID
	maaTaskJobs.Unlock()
}

func maaJobIDByTask(taskID int64) string {
	maaTaskJobs.RLock()
	jobID := maaTaskJobs.values[taskID]
	maaTaskJobs.RUnlock()
	return jobID
}

func unbindMaaJobTask(taskID int64) {
	if taskID == 0 {
		return
	}
	maaTaskJobs.Lock()
	delete(maaTaskJobs.values, taskID)
	maaTaskJobs.Unlock()
}

func maaOverrideNodeCount(override interface{}) int {
	content, ok := override.(map[string]interface{})
	if !ok {
		return 0
	}
	if nested, ok := content["content"].(map[string]interface{}); ok {
		return len(nested)
	}
	return len(content)
}

func maaRunResultFailed(result gin.H) bool {
	if result == nil {
		return false
	}
	success, exists := result["success"].(bool)
	return exists && !success
}

func maaRunResultStopped(result gin.H) bool {
	if result == nil {
		return false
	}
	status, _ := result["status"].(string)
	return strings.EqualFold(strings.TrimSpace(status), "stopped")
}

// maaRunTerminalState 在任务锁内合并 SDK 结果与 HTTP 取消意图，避免终态交接期间错报成功。
func maaRunTerminalState(result gin.H, err error, stopRequested bool) (bool, bool) {
	stopped := stopRequested || maaRunResultStopped(result) || (err != nil && strings.Contains(err.Error(), "已停止"))
	failed := !stopped && (err != nil || maaRunResultFailed(result))
	return stopped, failed
}

// appendMaaJobEvent 写入有限长度的事件队列，并同步当前执行节点。
func appendMaaJobEvent(jobID, event, node string, taskID int64, message string) {
	appendMaaJobEventWithContext(jobID, event, maaJobEventContext{NodeID: node, NodeLabel: node}, taskID, message)
}

// clearMaaJobFailure 在新节点开始时清理上一条失败分支，不额外制造一条错误节点事件。
func clearMaaJobFailure(jobID string) {
	if jobID == "" {
		return
	}
	maaJobs.Lock()
	if job, ok := maaJobs.values[jobID]; ok {
		job.FailedPath = ""
	}
	maaJobs.Unlock()
}

func appendMaaJobEventWithContext(jobID, event string, context maaJobEventContext, taskID int64, message string) {
	if jobID == "" {
		return
	}
	maaJobs.Lock()
	defer maaJobs.Unlock()
	job, ok := maaJobs.values[jobID]
	if !ok {
		return
	}
	nodeID := strings.TrimSpace(context.NodeID)
	nodeLabel := firstMaaRuntimeLabel(context.NodeLabel, nodeID)
	if nodeID != "" {
		job.CurrentNode = nodeID
		job.NodeID = nodeID
		job.NodeLabel = nodeLabel
	}
	if context.WindowAlias != "" {
		job.WindowAlias = context.WindowAlias
	}
	if context.FailedPath != "" {
		job.FailedPath = context.FailedPath
	} else if event == "Node.PipelineNode.Starting" || event == "Node.Recognition.Starting" || event == "Node.Action.Starting" {
		job.FailedPath = ""
	}
	switch {
	case strings.HasSuffix(event, ".Queued"):
		if job.Progress < 3 {
			job.Progress = 3
		}
	case event == "Tasker.Task.Starting":
		if job.Progress < 5 {
			job.Progress = 5
		}
	case event == "Node.PipelineNode.Starting" || event == "Node.Recognition.Starting":
		if job.Progress < 8 {
			job.Progress = 8
		}
	case event == "Node.PipelineNode.Succeeded" && nodeID != "":
		if job.completed == nil {
			job.completed = make(map[string]struct{})
		}
		if _, exists := job.completed[nodeID]; !exists {
			job.completed[nodeID] = struct{}{}
			if job.TotalNodes > 0 {
				job.Progress = 8 + len(job.completed)*87/job.TotalNodes
				if job.Progress > 95 {
					job.Progress = 95
				}
			}
		}
	}
	job.Events = append(job.Events, maaJobEvent{
		At:          time.Now(),
		Type:        event,
		Node:        nodeID,
		NodeID:      nodeID,
		NodeLabel:   nodeLabel,
		WindowAlias: context.WindowAlias,
		FailedPath:  context.FailedPath,
		TaskID:      taskID,
		Message:     message,
	})
	if len(job.Events) > maxMaaJobEvents {
		job.Events = append([]maaJobEvent(nil), job.Events[len(job.Events)-maxMaaJobEvents:]...)
	}
}

// JobStatusHandler 返回异步任务状态。
func JobStatusHandler(c *gin.Context) {
	maaJobs.RLock()
	job, ok := maaJobs.values[c.Param("id")]
	var snapshot maaJob
	if ok {
		snapshot = cloneMaaJob(job)
	}
	maaJobs.RUnlock()
	if !ok {
		c.JSON(404, gin.H{"status": "error", "message": "任务不存在"})
		return
	}
	c.JSON(200, gin.H{"status": "success", "data": snapshot})
}

// JobsEventsHandler 无任务参数时保持旧的 JSON 快照，指定任务时使用 SSE 推送状态。
func JobsEventsHandler(c *gin.Context) {
	jobID := strings.TrimSpace(c.Query("jobId"))
	if jobID != "" {
		streamMaaJobEvents(c, jobID)
		return
	}
	maaJobs.RLock()
	items := make([]*maaJob, 0, len(maaJobs.values))
	for _, job := range maaJobs.values {
		copy := cloneMaaJob(job)
		items = append(items, &copy)
	}
	maaJobs.RUnlock()
	sort.Slice(items, func(i, j int) bool { return items[i].StartedAt.Before(items[j].StartedAt) })
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": items})
}

func streamMaaJobEvents(c *gin.Context, jobID string) {
	maaJobs.RLock()
	_, exists := maaJobs.values[jobID]
	maaJobs.RUnlock()
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "任务不存在"})
		return
	}

	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	c.Writer.Flush()

	writeSnapshot := func() (bool, error) {
		maaJobs.RLock()
		job, ok := maaJobs.values[jobID]
		if !ok {
			maaJobs.RUnlock()
			return true, fmt.Errorf("任务不存在")
		}
		snapshot := cloneMaaJob(job)
		maaJobs.RUnlock()
		payload, err := json.Marshal(gin.H{"status": "success", "data": snapshot})
		if err != nil {
			return true, err
		}
		if _, err = fmt.Fprintf(c.Writer, "event: snapshot\ndata: %s\n\n", payload); err != nil {
			return true, err
		}
		c.Writer.Flush()
		terminal := maaJobTerminal(snapshot.Status)
		return terminal, nil
	}

	if terminal, err := writeSnapshot(); err != nil || terminal {
		return
	}
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-ticker.C:
			if terminal, err := writeSnapshot(); err != nil || terminal {
				return
			}
		}
	}
}

// cloneMaaJob 在锁内复制可变事件切片，避免编码响应时与 SDK 回调竞争。
func cloneMaaJob(job *maaJob) maaJob {
	copy := *job
	copy.Events = append([]maaJobEvent(nil), job.Events...)
	return copy
}

type maaProjectSaveRequest struct {
	File     string                 `json:"file"`
	Metadata map[string]interface{} `json:"metadata"`
}

const maaProjectSchemaVersion = 2

type maaProjectViewport struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Zoom float64 `json:"zoom"`
}

type maaProjectNodePosition struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type maaProjectMetadataV2 struct {
	SchemaVersion int                               `json:"schemaVersion"`
	File          string                            `json:"file"`
	Entry         string                            `json:"entry"`
	Viewport      maaProjectViewport                `json:"viewport"`
	Nodes         map[string]maaProjectNodePosition `json:"nodes"`
	UpdatedAt     string                            `json:"updatedAt"`
}

type maaProjectMetadataV2Input struct {
	Entry     string                            `json:"entry"`
	Viewport  *maaProjectViewport               `json:"viewport"`
	Nodes     map[string]maaProjectNodePosition `json:"nodes"`
	UpdatedAt string                            `json:"updatedAt"`
}

// normalizeMaaProjectMetadataV2 只提取布局字段，避免执行配置、历史和旧编辑字段继续落盘。
func normalizeMaaProjectMetadataV2(file string, metadata map[string]interface{}, updatedAt string) (maaProjectMetadataV2, error) {
	raw, err := json.Marshal(metadata)
	if err != nil {
		return maaProjectMetadataV2{}, fmt.Errorf("项目元数据编码失败: %w", err)
	}
	var input maaProjectMetadataV2Input
	if err = json.Unmarshal(raw, &input); err != nil {
		return maaProjectMetadataV2{}, fmt.Errorf("项目布局格式错误: %w", err)
	}
	viewport := maaProjectViewport{Zoom: 1}
	if input.Viewport != nil {
		viewport = *input.Viewport
		if viewport.Zoom <= 0 {
			viewport.Zoom = 1
		}
	}
	nodes := make(map[string]maaProjectNodePosition, len(input.Nodes))
	for nodeID, position := range input.Nodes {
		if id := strings.TrimSpace(nodeID); id != "" {
			nodes[id] = position
		}
	}
	if updatedAt == "" {
		updatedAt = strings.TrimSpace(input.UpdatedAt)
	}
	return maaProjectMetadataV2{
		SchemaVersion: maaProjectSchemaVersion,
		File:          normalizedPipelineFile(file),
		Entry:         strings.TrimSpace(input.Entry),
		Viewport:      viewport,
		Nodes:         nodes,
		UpdatedAt:     updatedAt,
	}, nil
}

func maaProjectMetadataSchemaVersion(metadata map[string]interface{}) int {
	switch value := metadata["schemaVersion"].(type) {
	case float64:
		return int(value)
	case float32:
		return int(value)
	case int:
		return value
	case int64:
		return int(value)
	case json.Number:
		version, _ := value.Int64()
		return int(version)
	default:
		return 0
	}
}

type maaDraftSaveRequest struct {
	File    string          `json:"file"`
	Content json.RawMessage `json:"content"`
}

type maaPipelineCopyRequest struct {
	File   string `json:"file"`
	Target string `json:"target"`
}

// ProjectReadHandler 读取快速向导的项目元数据。
func ProjectReadHandler(c *gin.Context) {
	path, err := maaProjectFile(c.Query("file"), "project.json")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		metadata, normalizeErr := normalizeMaaProjectMetadataV2(c.Query("file"), nil, "")
		if normalizeErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": normalizeErr.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": metadata})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	var metadata map[string]interface{}
	if err = json.Unmarshal(data, &metadata); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "项目元数据解析失败: " + err.Error()})
		return
	}
	// v1 原样返回 steps，前端显式保存 Pipeline 时会把旧名称和类型迁入 attach.abgi。
	if maaProjectMetadataSchemaVersion(metadata) >= maaProjectSchemaVersion {
		normalized, normalizeErr := normalizeMaaProjectMetadataV2(c.Query("file"), metadata, "")
		if normalizeErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": normalizeErr.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": normalized})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": metadata})
}

// ProjectSaveHandler 保存快速向导的项目元数据，不改写原生 Pipeline。
func ProjectSaveHandler(c *gin.Context) {
	var req maaProjectSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	path, err := maaProjectFile(req.File, "project.json")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	metadata, err := normalizeMaaProjectMetadataV2(req.File, req.Metadata, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	if err = writeJSONFile(path, metadata); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": metadata})
}

// DraftReadHandler 读取未保存的 Pipeline 草稿。
func DraftReadHandler(c *gin.Context) {
	path, err := maaProjectFile(c.Query("file"), "draft.json")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": nil})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	var draft interface{}
	if err = json.Unmarshal(data, &draft); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "草稿解析失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": draft})
}

// DraftSaveHandler 保存未完成的 Pipeline 草稿。
func DraftSaveHandler(c *gin.Context) {
	var req maaDraftSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	path, err := maaProjectFile(req.File, "draft.json")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	var content interface{}
	if err = json.Unmarshal(req.Content, &content); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "草稿 JSON 解析失败: " + err.Error()})
		return
	}
	if err = writeJSONFile(path, gin.H{"file": normalizedPipelineFile(req.File), "updatedAt": time.Now().Format(time.RFC3339), "content": content}); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success"})
}

// DraftDeleteHandler 删除已保存或被用户放弃的草稿。
func DraftDeleteHandler(c *gin.Context) {
	path, err := maaProjectFile(c.Query("file"), "draft.json")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	if err = os.Remove(path); err != nil && !os.IsNotExist(err) {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success"})
}

// remapCopiedPipelineNodeIDs gives a copied Pipeline a namespace derived from its target file.
// Maa loads every pipeline file into one node namespace, so copying must rewrite internal references too.
func remapCopiedPipelineNodeIDs(content map[string]interface{}, targetFile string) map[string]interface{} {
	if len(content) == 0 {
		return content
	}
	digest := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(targetFile))))
	prefix := "copy_" + hex.EncodeToString(digest[:4]) + "_"
	mapping := make(map[string]string, len(content))
	for nodeID := range content {
		mapping[nodeID] = prefix + nodeID
	}
	result := make(map[string]interface{}, len(content))
	for nodeID, raw := range content {
		mapped := remapPipelineEmbeddedValue(raw, "", mapping)
		result[mapping[nodeID]] = mapped
	}
	return result
}

func remapPipelineEmbeddedValue(value interface{}, key string, mapping map[string]string) interface{} {
	referenceField := key == "next" || key == "on_error" || key == "onError" || key == "target" || key == "launchStepId" || key == "launch_step_id"
	switch typed := value.(type) {
	case string:
		if referenceField {
			return remapPipelineReference(typed, mapping)
		}
		return typed
	case []interface{}:
		result := make([]interface{}, len(typed))
		for index, item := range typed {
			result[index] = remapPipelineEmbeddedValue(item, key, mapping)
		}
		return result
	case map[string]interface{}:
		for childKey, childValue := range typed {
			if referenceField && (childKey == "name" || childKey == "node") {
				if name, ok := childValue.(string); ok {
					typed[childKey] = remapPipelineReference(name, mapping)
					continue
				}
			}
			typed[childKey] = remapPipelineEmbeddedValue(childValue, childKey, mapping)
		}
		return typed
	default:
		return value
	}
}

func remapPipelineReference(value string, mapping map[string]string) string {
	trimmed := strings.TrimSpace(value)
	prefix := ""
	for {
		lower := strings.ToLower(trimmed)
		switch {
		case strings.HasPrefix(lower, "[jumpback]"):
			prefix += trimmed[:len("[JumpBack]")] + " "
			trimmed = strings.TrimSpace(trimmed[len("[JumpBack]"):])
		case strings.HasPrefix(lower, "[anchor]"):
			prefix += trimmed[:len("[Anchor]")] + " "
			trimmed = strings.TrimSpace(trimmed[len("[Anchor]"):])
		default:
			if mapped, ok := mapping[trimmed]; ok {
				return prefix + mapped
			}
			return value
		}
	}
}

// PipelineCopyHandler 复制 Pipeline，同时为目标创建独立项目目录。
func PipelineCopyHandler(c *gin.Context) {
	var req maaPipelineCopyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	content, _, err := readPipelineContent(req.File)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	content = remapCopiedPipelineNodeIDs(content, normalizedPipelineFile(req.Target))
	raw, _ := json.Marshal(content)
	if err = writePipelineDocument(req.Target, raw); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": gin.H{"file": normalizedPipelineFile(req.Target)}})
}

// PipelineDeleteHandler 删除当前 Pipeline，不保留历史版本。
func PipelineDeleteHandler(c *gin.Context) {
	file := c.Query("file")
	path, err := pipelineFilePath(file)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	projectDir, err := maaProjectDir(file)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	if err = os.Remove(path); err != nil {
		if os.IsNotExist(err) {
			c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Pipeline 不存在"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	if err = removeMaaProjectDirectory(projectDir); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Pipeline 已删除，但项目数据清理失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success"})
}

// PipelineExportHandler 以附件形式导出原生 Pipeline JSON。
func PipelineExportHandler(c *gin.Context) {
	path, err := pipelineFilePath(c.Query("file"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	if _, err = os.Stat(path); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Pipeline 不存在"})
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(path)))
	c.File(path)
}

// writePipelineDocument 校验并覆盖当前 Pipeline，只保留最新内容。
func writePipelineDocument(file string, raw json.RawMessage) error {
	path, err := pipelineFilePath(file)
	if err != nil {
		return err
	}
	var content map[string]interface{}
	if err = json.Unmarshal(raw, &content); err != nil {
		return fmt.Errorf("Pipeline JSON 解析失败: %w", err)
	}
	pretty, err := json.MarshalIndent(content, "", "    ")
	if err != nil {
		return fmt.Errorf("Pipeline JSON 格式化失败: %w", err)
	}
	if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, append(pretty, '\n'), 0644)
}

func maaProjectFile(file, name string) (string, error) {
	dir, err := maaProjectDir(file)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

func maaProjectDir(file string) (string, error) {
	path, err := pipelineFilePath(file)
	if err != nil {
		return "", err
	}
	root, err := filepath.Abs(filepath.Join("MaaUser", "maa-projects"))
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(path))))
	return filepath.Join(root, hex.EncodeToString(hash[:8])), nil
}

// removeMaaProjectDirectory 只允许删除项目根目录下的单个哈希目录。
func removeMaaProjectDirectory(projectDir string) error {
	root, err := filepath.Abs(filepath.Join("MaaUser", "maa-projects"))
	if err != nil {
		return err
	}
	target, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(root, target)
	if err != nil || relative == "." || relative == ".." || filepath.IsAbs(relative) || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("项目目录超出允许范围")
	}
	directoryName := strings.ToLower(filepath.Base(target))
	if filepath.Clean(filepath.Dir(target)) != filepath.Clean(root) || len(directoryName) != 16 || strings.Trim(directoryName, "0123456789abcdef") != "" {
		return fmt.Errorf("项目目录名称不合法")
	}
	return os.RemoveAll(target)
}

func normalizedPipelineFile(file string) string {
	path, err := pipelineFilePath(file)
	if err != nil {
		return strings.TrimSpace(file)
	}
	return filepath.Base(path)
}

func writeJSONFile(path string, value interface{}) error {
	data, err := json.MarshalIndent(value, "", "    ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0644)
}
