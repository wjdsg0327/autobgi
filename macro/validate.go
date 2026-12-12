package macro

import (
	"errors"
	"fmt"
	"strings"
)

const (
	maxMacroEvents = 200000
	maxMacroName   = 80
	maxDescription = 600
	maxDelayMs     = int64(10 * 60 * 1000)
)

var allowedEventTypes = map[string]bool{
	EventMouseMove:  true,
	EventMouseDown:  true,
	EventMouseUp:    true,
	EventMouseClick: true,
	EventMouseWheel: true,
	EventKeyDown:    true,
	EventKeyUp:      true,
	EventKeyTap:     true,
}

// validateMacro 校验宏整体一致性，尤其是事件数和总时长摘要。
func validateMacro(m Macro) error {
	if err := validateManifest(m.Manifest); err != nil {
		return err
	}
	if len(m.Events) > maxMacroEvents {
		return fmt.Errorf("宏事件过多: %d", len(m.Events))
	}
	if m.Manifest.EventCount != len(m.Events) {
		return fmt.Errorf("manifest 事件数不匹配: manifest=%d events=%d", m.Manifest.EventCount, len(m.Events))
	}
	var duration int64
	for i, event := range m.Events {
		if err := validateEvent(event); err != nil {
			return fmt.Errorf("第 %d 个事件无效: %w", i+1, err)
		}
		duration += event.DelayMs
	}
	if m.Manifest.DurationMs < 0 {
		return errors.New("durationMs 不能为负数")
	}
	if duration != m.Manifest.DurationMs {
		return fmt.Errorf("manifest 时长不匹配: manifest=%d events=%d", m.Manifest.DurationMs, duration)
	}
	return nil
}

// validateManifest 校验 manifest 元信息，避免导入不兼容或畸形宏包。
func validateManifest(manifest Manifest) error {
	if manifest.SchemaVersion != SchemaVersion {
		return fmt.Errorf("不支持的宏版本: %d", manifest.SchemaVersion)
	}
	if strings.TrimSpace(manifest.ID) != manifest.ID {
		return errors.New("宏 ID 不能包含首尾空白")
	}
	if _, err := cleanID(manifest.ID); err != nil {
		return err
	}
	name := strings.TrimSpace(manifest.Name)
	if name == "" {
		return errors.New("宏名称不能为空")
	}
	if len([]rune(name)) > maxMacroName {
		return fmt.Errorf("宏名称不能超过 %d 个字符", maxMacroName)
	}
	if len([]rune(manifest.Description)) > maxDescription {
		return fmt.Errorf("宏说明不能超过 %d 个字符", maxDescription)
	}
	if manifest.Screen.Width <= 0 || manifest.Screen.Height <= 0 {
		return errors.New("录制屏幕尺寸无效")
	}
	if manifest.EventCount < 0 {
		return errors.New("事件数不能为负数")
	}
	if manifest.CoordinateMode == "" {
		return nil
	}
	if manifest.CoordinateMode != CoordinateModeAbsolute {
		return fmt.Errorf("不支持的坐标模式: %s", manifest.CoordinateMode)
	}
	return nil
}

// validateEvent 校验单个声明式事件；这里不允许任何脚本或外部命令。
func validateEvent(event Event) error {
	if !allowedEventTypes[event.Type] {
		return fmt.Errorf("不支持的事件类型: %s", event.Type)
	}
	if event.DelayMs < 0 {
		return errors.New("delayMs 不能为负数")
	}
	if event.DelayMs > maxDelayMs {
		return fmt.Errorf("单个事件延迟过长: %dms", event.DelayMs)
	}
	switch event.Type {
	case EventMouseMove, EventMouseDown, EventMouseUp, EventMouseClick:
		if event.X < -100000 || event.Y < -100000 || event.X > 100000 || event.Y > 100000 {
			return fmt.Errorf("鼠标坐标异常: %d,%d", event.X, event.Y)
		}
		if event.Type != EventMouseMove && normalizeMouseButton(event.Button) == "" {
			return fmt.Errorf("鼠标按钮无效: %s", event.Button)
		}
	case EventMouseWheel:
		if event.WheelDelta == 0 && event.WheelAmount == 0 {
			return errors.New("滚轮事件缺少滚动量")
		}
	case EventKeyDown, EventKeyUp, EventKeyTap:
		if strings.TrimSpace(event.Key) == "" && event.Keycode == 0 && event.Rawcode == 0 {
			return errors.New("键盘事件缺少按键")
		}
	}
	return nil
}

// normalizeCoordinateMode 规范化坐标模式，第一版仅支持 absolute。
func normalizeCoordinateMode(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return CoordinateModeAbsolute
	}
	return value
}

// trimMacroText 裁剪用户输入文本，避免名称和说明无限增长。
func trimMacroText(value string, max int) string {
	value = strings.TrimSpace(value)
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max])
}
