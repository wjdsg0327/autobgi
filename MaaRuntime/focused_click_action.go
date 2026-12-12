package MaaRuntime

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"auto-bgi/autoLog"
	maa "github.com/MaaXYZ/maa-framework-go/v4"
)

const focusedClickActionName = "ABGIFocusedClick"

type focusedClickAction struct {
	service *Service
}

type focusedClickParam struct {
	Contact int `json:"contact,omitempty"`
}

// Run 在点击真正下发前重新确认窗口焦点，再交回 Maa 执行坐标换算和原生点击。
func (action focusedClickAction) Run(ctx *maa.Context, arg *maa.CustomActionArg) bool {
	if action.service == nil || ctx == nil || arg == nil {
		action.report("", "Input.Click.Failed", "Maa 聚焦点击运行时不可用")
		return false
	}
	param, err := decodeFocusedClickParam(arg.CustomActionParam)
	if err != nil {
		action.report(arg.CurrentTaskName, "Input.Click.Failed", "固定坐标参数错误: "+err.Error())
		return false
	}
	if arg.Box.Width() <= 0 || arg.Box.Height() <= 0 {
		action.report(arg.CurrentTaskName, "Input.Click.Failed", "Maa 未解析出有效点击区域")
		return false
	}
	if err := action.service.prepareCurrentWindowInput(ctx); err != nil {
		action.report(arg.CurrentTaskName, "Input.Focus.Failed", err.Error())
		return false
	}

	detail, err := ctx.RunActionDirect(
		maa.ActionTypeClick,
		&maa.ClickParam{
			// true 表示复用 Custom Action 已解析的 arg.Box，兼容坐标、矩形和节点引用。
			Target:  maa.NewTargetBool(true),
			Contact: param.Contact,
		},
		arg.Box,
		arg.RecognitionDetail,
	)
	if err != nil {
		action.report(arg.CurrentTaskName, "Input.Click.Failed", "Maa 原生点击执行失败: "+err.Error())
		return false
	}
	if detail == nil {
		action.report(arg.CurrentTaskName, "Input.Click.Failed", "Maa 原生点击没有返回动作结果")
		return false
	}
	if !detail.Success {
		action.report(arg.CurrentTaskName, "Input.Click.Failed", fmt.Sprintf("Maa 原生点击未成功: target=[%d,%d,%d,%d]", arg.Box.X(), arg.Box.Y(), arg.Box.Width(), arg.Box.Height()))
		return false
	}
	action.report(arg.CurrentTaskName, "Input.Click.Succeeded", fmt.Sprintf("已在前台窗口点击 Maa 目标区域 [%d,%d,%d,%d]", arg.Box.X(), arg.Box.Y(), arg.Box.Width(), arg.Box.Height()))
	return true
}

func decodeFocusedClickParam(raw string) (focusedClickParam, error) {
	var param focusedClickParam
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return param, nil
	}
	if err := json.Unmarshal([]byte(trimmed), &param); err != nil {
		return param, fmt.Errorf("解析失败: %w", err)
	}
	if param.Contact < 0 || param.Contact > 2 {
		return param, errors.New("contact 必须是 0（左键）、1（右键）或 2（中键）")
	}
	return param, nil
}

func (action focusedClickAction) report(node, event, message string) {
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

// prepareCurrentWindowInput 保证动态窗口仍绑定在当前 Tasker，并在输入前置于前台。
func (s *Service) prepareCurrentWindowInput(ctx *maa.Context) error {
	if s == nil || ctx == nil {
		return errors.New("Maa 输入上下文不可用")
	}

	s.mu.Lock()
	alias := strings.TrimSpace(s.currentWindowAlias)
	target := s.windowTargets[alias]
	controller := s.ctrl
	handle := s.windowHandle
	title := s.windowTitle
	controllerType := strings.ToLower(strings.TrimSpace(s.cfg.Controller))
	s.mu.Unlock()

	if alias != "" {
		if target == nil {
			return fmt.Errorf("当前窗口别名已失效: %s", alias)
		}
		if !runtimeWindowTargetReady(target, target.Restore) || !target.Controller.Connected() {
			if _, err := s.switchAndBindWindow(ctx, switchWindowParam{Alias: alias}); err != nil {
				return fmt.Errorf("点击前重新获取窗口 %s 失败: %w", alias, err)
			}
			s.mu.Lock()
			target = s.windowTargets[alias]
			s.mu.Unlock()
			if target == nil {
				return fmt.Errorf("重新获取窗口后别名仍不可用: %s", alias)
			}
		}
		controller = target.Controller
		handle = target.Handle
		title = target.Title
	}

	// ADB 不依赖桌面前台窗口，直接继续使用 Maa Controller。
	if handle == nil {
		if controllerType == "adb" {
			return nil
		}
		return errors.New("点击前没有可用的当前窗口，请先执行获取窗口节点")
	}
	if controller == nil || !controller.Connected() {
		return errors.New("点击前 Maa 窗口 Controller 未连接")
	}
	if !focusConnectedWin32Controller(controller, handle) || !isForegroundWindow(handle) {
		return fmt.Errorf("点击前无法激活目标窗口: %s，请确认 ABGI 与目标程序权限级别一致", title)
	}

	foreground, _, _ := procGetForegroundWindow.Call()
	autoLog.Sugar.Infof("Maa 点击前窗口已激活: alias=%s handle=0x%X foreground=0x%X title=%s", alias, uintptr(handle), foreground, title)
	return nil
}
