package bgiStatus

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type oneDragonConfigRequest struct {
	OriginalName string          `json:"originalName"`
	Config       OneDragonConfig `json:"config"`
	Revision     string          `json:"revision"`
	Force        bool            `json:"force"`
}

type oneDragonNameRequest struct {
	Name     string `json:"name"`
	NewName  string `json:"newName"`
	Revision string `json:"revision"`
	Force    bool   `json:"force"`
}

func writeOneDragonError(context *gin.Context, err error) {
	status := http.StatusInternalServerError
	code := "BGI_CONFIG_ERROR"
	message := err.Error()
	var typeError *json.UnmarshalTypeError
	switch {
	case errors.As(err, &typeError), strings.Contains(message, "invalid character"), strings.Contains(message, "unexpected end"):
		status, code = http.StatusBadRequest, "BGI_CONFIG_REQUEST_INVALID"
	case errors.Is(err, ErrOneDragonNotFound):
		status, code = http.StatusNotFound, "BGI_CONFIG_NOT_FOUND"
	case errors.Is(err, ErrOneDragonUnsupported):
		status, code = http.StatusConflict, "BGI_CONFIG_FORMAT_UNSUPPORTED"
		message = "当前文件不是新版公版 BGI 一条龙格式，请先在 BGI 原生页面保存一次后再编辑"
	case errors.Is(err, ErrOneDragonInvalid):
		status, code = http.StatusUnprocessableEntity, "BGI_CONFIG_INVALID"
	case errors.Is(err, ErrOneDragonConflict):
		status, code = http.StatusConflict, "BGI_CONFIG_CONFLICT"
	case errors.Is(err, ErrBetterGIRunning):
		status, code = http.StatusConflict, "BGI_RUNNING_CONFIRM_REQUIRED"
		message = "BetterGI 正在运行，继续写入可能被覆盖，请确认继续"
	case strings.Contains(message, "配置已存在"):
		status, code = http.StatusConflict, "BGI_CONFIG_ALREADY_EXISTS"
	case strings.Contains(message, "配置名"):
		status, code = http.StatusBadRequest, "BGI_CONFIG_NAME_INVALID"
	case strings.Contains(message, "任务") || strings.Contains(message, "数值") || strings.Contains(message, "树脂") || strings.Contains(message, "星级") || strings.Contains(message, "首领") || strings.Contains(message, "从此执行"):
		status, code = http.StatusBadRequest, "BGI_CONFIG_VALIDATION_FAILED"
	}
	context.JSON(status, gin.H{"success": false, "code": code, "error_code": code, "message": message, "error": message})
}

// ReadBgiConfig reads one current-format OneDragon JSON file.
func ReadBgiConfig(context *gin.Context) {
	name := context.Query("configName")
	result, _, err := readOneDragonConfig(name)
	if err != nil {
		writeOneDragonError(context, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

// ModifyBgiConfig updates only the fields represented by the visual editor and
// preserves all unknown fields from the source JSON.
func ModifyBgiConfig(context *gin.Context) {
	var request oneDragonConfigRequest
	if err := context.ShouldBindJSON(&request); err != nil {
		writeOneDragonError(context, err)
		return
	}
	if strings.TrimSpace(request.OriginalName) == "" {
		request.OriginalName = request.Config.Name
	}
	if request.OriginalName != request.Config.Name {
		writeOneDragonError(context, errors.New("原配置名与当前配置名不一致"))
		return
	}
	if err := validateConfig(request.Config); err != nil {
		writeOneDragonError(context, err)
		return
	}
	if err := ensureWritable(request.Force); err != nil {
		writeOneDragonError(context, err)
		return
	}
	result, err := writeOneDragonConfig(request.Config, request.Revision)
	if err != nil {
		writeOneDragonError(context, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "data": result, "message": "修改成功"})
}

func ReadBgiConfigAll(context *gin.Context) {
	items, err := listOneDragonConfigs()
	if err != nil {
		writeOneDragonError(context, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"items": items, "betterGIRunning": CheckBetterGIRunning()}})
}

func ReadBgiConfigOptions(context *gin.Context) {
	// 只有编排画布需要项目数，普通设置页继续仅读取组名。
	context.JSON(http.StatusOK, gin.H{"success": true, "data": oneDragonEditorOptions(context.Query("includeGroupCounts") == "true")})
}

// ReadBgiConfigGroups 返回指定一条龙配置中可用于定时控制的内置任务和配置组。
func ReadBgiConfigGroups(context *gin.Context) {
	name := context.Query("configName")
	result, _, err := readOneDragonConfig(name)
	if err != nil {
		writeOneDragonError(context, err)
		return
	}
	builtIn := make(map[string]struct{}, len(builtInOneDragonTasks))
	for _, taskName := range builtInOneDragonTasks {
		builtIn[taskName] = struct{}{}
	}
	items := make([]gin.H, 0, len(result.Config.Tasks))
	for _, task := range result.Config.Tasks {
		// 用 builtIn 标记区分 BGI 原生任务和本地配置组，保留所有任务供定时任务统一控制。
		_, isBuiltIn := builtIn[task.Name]
		items = append(items, gin.H{"name": task.Name, "enabled": task.Enabled, "builtIn": isBuiltIn})
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "data": items})
}

func CreateBgiConfig(context *gin.Context) {
	var request oneDragonNameRequest
	if err := context.ShouldBindJSON(&request); err != nil {
		writeOneDragonError(context, err)
		return
	}
	if err := ensureWritable(request.Force); err != nil {
		writeOneDragonError(context, err)
		return
	}
	result, err := createOneDragonConfig(OneDragonConfig{Name: request.Name})
	if err != nil {
		writeOneDragonError(context, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "data": result, "message": "创建成功"})
}

func RenameBgiConfig(context *gin.Context) {
	var request oneDragonNameRequest
	if err := context.ShouldBindJSON(&request); err != nil {
		writeOneDragonError(context, err)
		return
	}
	if err := ensureWritable(request.Force); err != nil {
		writeOneDragonError(context, err)
		return
	}
	// 改名和新文件版本来自同一次写入，画布可以保留仍在编辑的草稿。
	revision, err := renameOneDragonConfig(request.Name, request.NewName, request.Revision)
	if err != nil {
		writeOneDragonError(context, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"revision": revision}, "message": "重命名成功"})
}

func DeleteBgiConfig(context *gin.Context) {
	var request oneDragonNameRequest
	if err := context.ShouldBindJSON(&request); err != nil {
		writeOneDragonError(context, err)
		return
	}
	if err := ensureWritable(request.Force); err != nil {
		writeOneDragonError(context, err)
		return
	}
	if err := deleteOneDragonConfig(request.Name, request.Revision); err != nil {
		writeOneDragonError(context, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "message": "删除成功"})
}
