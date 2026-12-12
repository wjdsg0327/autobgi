package MaaRuntime

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"auto-bgi/autoLog"
	maa "github.com/MaaXYZ/maa-framework-go/v4"
)

const hotkeyActionName = "ABGIHotkey"

// hotkeyParam 表示用户可读快捷键解析后的虚拟键码序列。
type hotkeyParam struct {
	Keys []int `json:"keys"`
}

// hotkeyAction 通过当前 Tasker Controller 发送组合键。
type hotkeyAction struct{ service *Service }

// Run 按顺序按下组合键并逆序释放，确保中断时不会遗留修饰键状态。
func (action hotkeyAction) Run(ctx *maa.Context, arg *maa.CustomActionArg) bool {
	if action.service == nil || ctx == nil || arg == nil {
		return false
	}
	var param hotkeyParam
	raw := strings.TrimSpace(arg.CustomActionParam)
	if raw == "" || json.Unmarshal([]byte(raw), &param) != nil || len(param.Keys) < 1 || len(param.Keys) > 8 {
		action.report(arg.CurrentTaskName, "Input.Hotkey.Failed", "快捷键需要 1 到 8 个虚拟键码")
		return false
	}
	for _, key := range param.Keys {
		if key <= 0 || key > 255 {
			action.report(arg.CurrentTaskName, "Input.Hotkey.Failed", "快捷键虚拟键码必须在 1 到 255 之间")
			return false
		}
	}
	if err := action.service.prepareCurrentWindowInput(ctx); err != nil {
		action.report(arg.CurrentTaskName, "Input.Hotkey.Failed", err.Error())
		return false
	}
	ctrl := ctx.GetTasker().GetController()
	if ctrl == nil || !ctrl.Connected() {
		action.report(arg.CurrentTaskName, "Input.Hotkey.Failed", "当前 Controller 未连接")
		return false
	}
	pressed := 0
	defer func() {
		for i := pressed - 1; i >= 0; i-- {
			_ = ctrl.PostKeyUp(int32(param.Keys[i])).Wait().Success()
		}
	}()
	for i, key := range param.Keys {
		if action.service.pipelineStopRequested() {
			action.report(arg.CurrentTaskName, "Input.Hotkey.Failed", "快捷键执行已停止")
			return false
		}
		if !ctrl.PostKeyDown(int32(key)).Wait().Success() {
			action.report(arg.CurrentTaskName, "Input.Hotkey.Failed", fmt.Sprintf("按下快捷键第 %d 个键失败", i+1))
			return false
		}
		pressed++
	}
	for i := pressed - 1; i >= 0; i-- {
		if !ctrl.PostKeyUp(int32(param.Keys[i])).Wait().Success() {
			action.report(arg.CurrentTaskName, "Input.Hotkey.Failed", "释放快捷键失败")
			return false
		}
	}
	pressed = 0
	action.report(arg.CurrentTaskName, "Input.Hotkey.Succeeded", "快捷键执行成功")
	return true
}

// report 将快捷键结果写入日志和异步任务事件。
func (action hotkeyAction) report(node, event, message string) {
	if strings.HasSuffix(event, ".Failed") {
		autoLog.Sugar.Errorf("Maa [%s] %s", node, message)
	} else {
		autoLog.Sugar.Infof("Maa [%s] %s", node, message)
	}
	if action.service != nil {
		action.service.appendActiveAsyncEvent(event, node, message)
	}
}

// decodeHotkeyParam 供 Pipeline 预检统一校验快捷键参数。
func decodeHotkeyParam(value interface{}) (hotkeyParam, error) {
	raw, err := windowActionParamJSON(value)
	if err != nil {
		return hotkeyParam{}, err
	}
	var param hotkeyParam
	if err = json.Unmarshal(raw, &param); err != nil {
		return hotkeyParam{}, err
	}
	if len(param.Keys) < 1 || len(param.Keys) > 8 {
		return hotkeyParam{}, errors.New("快捷键需要 1 到 8 个虚拟键码")
	}
	for _, key := range param.Keys {
		if key <= 0 || key > 255 {
			return hotkeyParam{}, errors.New("快捷键虚拟键码必须在 1 到 255 之间")
		}
	}
	return param, nil
}
