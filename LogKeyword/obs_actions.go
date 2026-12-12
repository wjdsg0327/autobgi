package LogKeyword

import (
	"encoding/json"
	"fmt"
	"strings"

	"auto-bgi/abgiObs"
)

// 使用函数变量隔离自动化注册与具体实现，便于测试校验参数转发。
var (
	obsPauseRecordingFunc       = abgiObs.PauseRecording
	obsResumeRecordingFunc      = abgiObs.ResumeRecording
	obsSplitRecordingFunc       = abgiObs.SplitRecording
	obsCreateRecordChapterFunc  = abgiObs.CreateRecordChapter
	obsStartStreamFunc          = abgiObs.StartStream
	obsStopStreamFunc           = abgiObs.StopStream
	obsSetProgramSceneFunc      = abgiObs.SetProgramScene
	obsSetSceneItemEnabledFunc  = abgiObs.SetSceneItemEnabled
	obsSetInputMuteFunc         = abgiObs.SetInputMute
	obsSetInputVolumeFunc       = abgiObs.SetInputVolume
	obsSaveSourceScreenshotFunc = abgiObs.SaveSourceScreenshot
)

// executeOBSNoArgAction 统一无参数 OBS 行为的返回标识和错误传递。
func executeOBSNoArgAction(id string, command func() error) func(ActionContext) (string, error) {
	return func(ActionContext) (string, error) {
		if err := command(); err != nil {
			return id, err
		}
		return id, nil
	}
}

// 以下执行器只负责从关键词上下文取参数并转发，严格校验集中在对应 parse 函数中。
func executeOBSChapterAction(ctx ActionContext) (string, error) {
	name := strings.TrimSpace(ctx.Payload)
	if name == "" {
		return "obs_create_chapter", fmt.Errorf("章节名称不能为空")
	}
	return "obs_create_chapter", obsCreateRecordChapterFunc(name)
}

func executeOBSSceneAction(ctx ActionContext) (string, error) {
	name := strings.TrimSpace(ctx.Payload)
	if name == "" {
		return "obs_set_program_scene", fmt.Errorf("场景名称不能为空")
	}
	return "obs_set_program_scene", obsSetProgramSceneFunc(name)
}

func executeOBSSceneItemAction(ctx ActionContext) (string, error) {
	req, err := parseOBSSceneItemPayload(ctx.Payload)
	if err != nil {
		return "obs_set_scene_item_enabled", err
	}
	return "obs_set_scene_item_enabled", obsSetSceneItemEnabledFunc(req)
}

func executeOBSInputMuteAction(ctx ActionContext) (string, error) {
	req, err := parseOBSInputMutePayload(ctx.Payload)
	if err != nil {
		return "obs_set_input_mute", err
	}
	return "obs_set_input_mute", obsSetInputMuteFunc(req)
}

func executeOBSInputVolumeAction(ctx ActionContext) (string, error) {
	req, err := parseOBSInputVolumePayload(ctx.Payload)
	if err != nil {
		return "obs_set_input_volume", err
	}
	return "obs_set_input_volume", obsSetInputVolumeFunc(req)
}

func executeOBSScreenshotAction(ctx ActionContext) (string, error) {
	req, err := parseOBSScreenshotPayload(ctx.Payload)
	if err != nil {
		return "obs_save_source_screenshot", err
	}
	_, err = obsSaveSourceScreenshotFunc(req)
	return "obs_save_source_screenshot", err
}

// parseOBSSceneItemPayload 严格要求显式提供 enabled，避免缺省 false 被误解为“隐藏”。
func parseOBSSceneItemPayload(payload string) (abgiObs.SceneItemEnabledRequest, error) {
	var req abgiObs.SceneItemEnabledRequest
	raw := make(map[string]json.RawMessage)
	data := []byte(strings.TrimSpace(payload))
	if err := json.Unmarshal(data, &raw); err != nil {
		return req, fmt.Errorf("来源显隐参数必须是合法 JSON: %w", err)
	}
	if err := json.Unmarshal(data, &req); err != nil {
		return req, err
	}
	if strings.TrimSpace(req.SceneName) == "" || req.SceneItemID <= 0 || raw["enabled"] == nil {
		return req, fmt.Errorf("来源显隐参数需要 sceneName、sceneItemId 和 enabled")
	}
	return req, nil
}

// parseOBSInputMutePayload 严格要求显式提供 muted，避免缺省值造成误操作。
func parseOBSInputMutePayload(payload string) (abgiObs.InputMuteRequest, error) {
	var req abgiObs.InputMuteRequest
	raw := make(map[string]json.RawMessage)
	data := []byte(strings.TrimSpace(payload))
	if err := json.Unmarshal(data, &raw); err != nil {
		return req, fmt.Errorf("输入静音参数必须是合法 JSON: %w", err)
	}
	if err := json.Unmarshal(data, &req); err != nil {
		return req, err
	}
	if strings.TrimSpace(req.InputName) == "" || raw["muted"] == nil {
		return req, fmt.Errorf("输入静音参数需要 inputName 和 muted")
	}
	return req, nil
}

// parseOBSInputVolumePayload 校验输入名称及 0-100 的音量范围。
func parseOBSInputVolumePayload(payload string) (abgiObs.InputVolumeRequest, error) {
	var req abgiObs.InputVolumeRequest
	raw := make(map[string]json.RawMessage)
	data := []byte(strings.TrimSpace(payload))
	if err := json.Unmarshal(data, &raw); err != nil {
		return req, fmt.Errorf("输入音量参数必须是合法 JSON: %w", err)
	}
	if err := json.Unmarshal(data, &req); err != nil {
		return req, err
	}
	if strings.TrimSpace(req.InputName) == "" || raw["volumePercent"] == nil || req.VolumePercent < 0 || req.VolumePercent > 100 {
		return req, fmt.Errorf("输入音量参数需要 inputName，volumePercent 必须在 0-100 之间")
	}
	return req, nil
}

// parseOBSScreenshotPayload 同时兼容简单来源名称和带文件名的 JSON 参数。
func parseOBSScreenshotPayload(payload string) (abgiObs.SourceScreenshotRequest, error) {
	payload = strings.TrimSpace(payload)
	if payload == "" {
		return abgiObs.SourceScreenshotRequest{}, fmt.Errorf("截图来源不能为空")
	}
	if !strings.HasPrefix(payload, "{") {
		return abgiObs.SourceScreenshotRequest{SourceName: payload}, nil
	}
	var req abgiObs.SourceScreenshotRequest
	if err := json.Unmarshal([]byte(payload), &req); err != nil {
		return req, fmt.Errorf("来源截图参数必须是合法 JSON: %w", err)
	}
	if strings.TrimSpace(req.SourceName) == "" {
		return req, fmt.Errorf("来源截图参数需要 sourceName")
	}
	return req, nil
}

// validateOBSActionPayload 在规则保存阶段阻止不完整参数进入数据库。
func validateOBSActionPayload(behavior, payload string) error {
	payload = strings.TrimSpace(payload)
	switch behavior {
	case "obs_create_chapter", "obs_set_program_scene":
		if payload == "" {
			return fmt.Errorf("该 OBS 行为需要填写参数")
		}
	case "obs_set_scene_item_enabled":
		_, err := parseOBSSceneItemPayload(payload)
		return err
	case "obs_set_input_mute":
		_, err := parseOBSInputMutePayload(payload)
		return err
	case "obs_set_input_volume":
		_, err := parseOBSInputVolumePayload(payload)
		return err
	case "obs_save_source_screenshot":
		_, err := parseOBSScreenshotPayload(payload)
		return err
	}
	return nil
}
