package TaskCron

import (
	"encoding/json"
	"fmt"
	"strings"

	"auto-bgi/abgiObs"
)

// runOBSSceneItemTask 解析定时任务保存的结构化场景项参数。
func runOBSSceneItemTask(data string) error {
	var req abgiObs.SceneItemEnabledRequest
	raw := make(map[string]json.RawMessage)
	payload := []byte(strings.TrimSpace(data))
	if err := json.Unmarshal(payload, &raw); err != nil {
		return fmt.Errorf("来源显隐参数必须是合法 JSON: %w", err)
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return err
	}
	if raw["enabled"] == nil {
		return fmt.Errorf("来源显隐参数缺少 enabled")
	}
	return abgiObs.SetSceneItemEnabled(req)
}

// runOBSInputMuteTask 要求显式提供 muted，避免定时任务意外取消静音。
func runOBSInputMuteTask(data string) error {
	var req abgiObs.InputMuteRequest
	raw := make(map[string]json.RawMessage)
	payload := []byte(strings.TrimSpace(data))
	if err := json.Unmarshal(payload, &raw); err != nil {
		return fmt.Errorf("输入静音参数必须是合法 JSON: %w", err)
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return err
	}
	if raw["muted"] == nil {
		return fmt.Errorf("输入静音参数缺少 muted")
	}
	return abgiObs.SetInputMute(req)
}

// runOBSInputVolumeTask 解析音量参数，范围校验由 abgiObs Manager 统一完成。
func runOBSInputVolumeTask(data string) error {
	var req abgiObs.InputVolumeRequest
	raw := make(map[string]json.RawMessage)
	payload := []byte(strings.TrimSpace(data))
	if err := json.Unmarshal(payload, &raw); err != nil {
		return fmt.Errorf("输入音量参数必须是合法 JSON: %w", err)
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return err
	}
	if raw["volumePercent"] == nil {
		return fmt.Errorf("输入音量参数缺少 volumePercent")
	}
	return abgiObs.SetInputVolume(req)
}

// runOBSScreenshotTask 兼容简单来源名称和完整 JSON 截图参数。
func runOBSScreenshotTask(data string) error {
	data = strings.TrimSpace(data)
	if data == "" {
		return fmt.Errorf("截图来源不能为空")
	}
	req := abgiObs.SourceScreenshotRequest{SourceName: data}
	if strings.HasPrefix(data, "{") {
		if err := json.Unmarshal([]byte(data), &req); err != nil {
			return fmt.Errorf("来源截图参数必须是合法 JSON: %w", err)
		}
	}
	_, err := abgiObs.SaveSourceScreenshot(req)
	return err
}
