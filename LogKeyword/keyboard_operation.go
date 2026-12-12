package LogKeyword

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"auto-bgi/autoLog"
	"auto-bgi/macro"
)

const (
	// 键盘配置版本用于区分结构化配置与历史单键字符串。
	keyboardConfigVersion = 1
	// 键盘配置限制步骤数量，避免日志触发时占用过多执行时间。
	keyboardMaxSteps = 100
	// 键盘配置限制每一步的按键数量，避免组合键数据失控。
	keyboardMaxKeysPerStep = 16
	// 键盘配置限制单步等待时间，单位为毫秒。
	keyboardMaxDelayMs = 600000
	// 组合键需要短暂保持按下状态，确保目标程序识别到按键重叠。
	keyboardHoldDuration = 50 * time.Millisecond
)

// KeyboardKey 描述键盘选择器可用的标准键名。
type KeyboardKey struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// KeyboardStep 描述一组同时按下的按键及释放后的等待时间。
type KeyboardStep struct {
	Keys    []string `json:"keys"`
	DelayMs int      `json:"delayMs"`
}

// KeyboardConfig 是键盘操作的结构化配置。
type KeyboardConfig struct {
	Version int            `json:"version"`
	Steps   []KeyboardStep `json:"steps"`
}

// keyboardKeyOptions 是前端编辑器使用的键目录，值必须与 robotgo 支持的名称一致。
var keyboardKeyOptions = []KeyboardKey{
	{Value: "a", Label: "A"}, {Value: "b", Label: "B"}, {Value: "c", Label: "C"},
	{Value: "d", Label: "D"}, {Value: "e", Label: "E"}, {Value: "f", Label: "F"},
	{Value: "g", Label: "G"}, {Value: "h", Label: "H"}, {Value: "i", Label: "I"},
	{Value: "j", Label: "J"}, {Value: "k", Label: "K"}, {Value: "l", Label: "L"},
	{Value: "m", Label: "M"}, {Value: "n", Label: "N"}, {Value: "o", Label: "O"},
	{Value: "p", Label: "P"}, {Value: "q", Label: "Q"}, {Value: "r", Label: "R"},
	{Value: "s", Label: "S"}, {Value: "t", Label: "T"}, {Value: "u", Label: "U"},
	{Value: "v", Label: "V"}, {Value: "w", Label: "W"}, {Value: "x", Label: "X"},
	{Value: "y", Label: "Y"}, {Value: "z", Label: "Z"},
	{Value: "0", Label: "0"}, {Value: "1", Label: "1"}, {Value: "2", Label: "2"},
	{Value: "3", Label: "3"}, {Value: "4", Label: "4"}, {Value: "5", Label: "5"},
	{Value: "6", Label: "6"}, {Value: "7", Label: "7"}, {Value: "8", Label: "8"},
	{Value: "9", Label: "9"},
	{Value: "`", Label: "反引号 `"}, {Value: "-", Label: "减号 -"}, {Value: "=", Label: "等号 ="},
	{Value: "[", Label: "左中括号 ["}, {Value: "]", Label: "右中括号 ]"},
	{Value: "\\", Label: "反斜杠 \\"}, {Value: ";", Label: "分号 ;"}, {Value: "'", Label: "单引号 '"},
	{Value: ",", Label: "逗号 ,"}, {Value: ".", Label: "句号 ."}, {Value: "/", Label: "斜杠 /"},
	{Value: "backspace", Label: "退格"}, {Value: "delete", Label: "Delete"}, {Value: "enter", Label: "回车"},
	{Value: "tab", Label: "Tab"}, {Value: "esc", Label: "Esc"}, {Value: "up", Label: "上方向键"},
	{Value: "down", Label: "下方向键"}, {Value: "left", Label: "左方向键"}, {Value: "right", Label: "右方向键"},
	{Value: "home", Label: "Home"}, {Value: "end", Label: "End"}, {Value: "pageup", Label: "Page Up"},
	{Value: "pagedown", Label: "Page Down"}, {Value: "insert", Label: "Insert"}, {Value: "menu", Label: "菜单键"},
	{Value: "f1", Label: "F1"}, {Value: "f2", Label: "F2"}, {Value: "f3", Label: "F3"},
	{Value: "f4", Label: "F4"}, {Value: "f5", Label: "F5"}, {Value: "f6", Label: "F6"},
	{Value: "f7", Label: "F7"}, {Value: "f8", Label: "F8"}, {Value: "f9", Label: "F9"},
	{Value: "f10", Label: "F10"}, {Value: "f11", Label: "F11"}, {Value: "f12", Label: "F12"},
	{Value: "f13", Label: "F13"}, {Value: "f14", Label: "F14"}, {Value: "f15", Label: "F15"},
	{Value: "f16", Label: "F16"}, {Value: "f17", Label: "F17"}, {Value: "f18", Label: "F18"},
	{Value: "f19", Label: "F19"}, {Value: "f20", Label: "F20"}, {Value: "f21", Label: "F21"},
	{Value: "f22", Label: "F22"}, {Value: "f23", Label: "F23"}, {Value: "f24", Label: "F24"},
	{Value: "ctrl", Label: "Ctrl"}, {Value: "lctrl", Label: "左 Ctrl"}, {Value: "rctrl", Label: "右 Ctrl"},
	{Value: "alt", Label: "Alt"}, {Value: "lalt", Label: "左 Alt"}, {Value: "ralt", Label: "右 Alt"},
	{Value: "shift", Label: "Shift"}, {Value: "lshift", Label: "左 Shift"}, {Value: "rshift", Label: "右 Shift"},
	{Value: "cmd", Label: "Win/Cmd"}, {Value: "lcmd", Label: "左 Win/Cmd"}, {Value: "rcmd", Label: "右 Win/Cmd"},
	{Value: "capslock", Label: "Caps Lock"}, {Value: "space", Label: "空格"},
	{Value: "printscreen", Label: "Print Screen"}, {Value: "num_lock", Label: "Num Lock"},
	{Value: "num0", Label: "小键盘 0"}, {Value: "num1", Label: "小键盘 1"}, {Value: "num2", Label: "小键盘 2"},
	{Value: "num3", Label: "小键盘 3"}, {Value: "num4", Label: "小键盘 4"}, {Value: "num5", Label: "小键盘 5"},
	{Value: "num6", Label: "小键盘 6"}, {Value: "num7", Label: "小键盘 7"}, {Value: "num8", Label: "小键盘 8"},
	{Value: "num9", Label: "小键盘 9"}, {Value: "num.", Label: "小键盘小数点"},
	{Value: "num+", Label: "小键盘加号"}, {Value: "num-", Label: "小键盘减号"}, {Value: "num*", Label: "小键盘乘号"},
	{Value: "num/", Label: "小键盘除号"}, {Value: "num_clear", Label: "小键盘 Clear"},
	{Value: "num_enter", Label: "小键盘回车"}, {Value: "num_equal", Label: "小键盘等号"},
}

var (
	// keyboardPlayerFactory 允许测试替换输入执行器，生产环境始终使用 RobotPlayer。
	keyboardPlayerFactory = func() macro.Player { return macro.RobotPlayer{} }
	// keyboardSleepFunc 允许测试替换等待函数，生产环境使用真实睡眠。
	keyboardSleepFunc = time.Sleep
	// keyboardOperationMu 防止多个日志触发同时交叉发送按键。
	keyboardOperationMu sync.Mutex
)

// keyboardKeySet 用于快速校验结构化配置中的标准键名。
var keyboardKeySet = func() map[string]struct{} {
	result := make(map[string]struct{}, len(keyboardKeyOptions))
	for _, option := range keyboardKeyOptions {
		result[option.Value] = struct{}{}
	}
	return result
}()

// keyboardModifierSet 用于确保组合键的修饰键先按下。
var keyboardModifierSet = map[string]struct{}{
	"ctrl": {}, "lctrl": {}, "rctrl": {},
	"alt": {}, "lalt": {}, "ralt": {},
	"shift": {}, "lshift": {}, "rshift": {},
	"cmd": {}, "lcmd": {}, "rcmd": {},
}

// keyboardMetadata 返回行为接口使用的键目录副本，避免调用方修改全局切片。
func keyboardMetadata() []KeyboardKey {
	result := make([]KeyboardKey, len(keyboardKeyOptions))
	copy(result, keyboardKeyOptions)
	return result
}

// validateKeyboardData 校验保存或执行阶段的键盘参数，并拒绝模板变量。
func validateKeyboardData(payload string) error {
	payload = strings.TrimSpace(payload)
	if payload == "" {
		return errors.New("键盘操作参数不能为空")
	}
	if strings.Contains(payload, "{{") || strings.Contains(payload, "}}") {
		return errors.New("键盘操作参数不支持日志模板")
	}
	if _, structured, err := parseKeyboardConfig(payload); structured {
		return err
	}
	return nil
}

// parseKeyboardConfig 解析结构化键盘配置；第二个返回值表示是否识别为结构化数据。
func parseKeyboardConfig(payload string) (KeyboardConfig, bool, error) {
	payload = strings.TrimSpace(payload)
	// 单字符左大括号是旧版可执行按键，其他以大括号开头的内容都按新配置校验。
	if payload == "" || !strings.HasPrefix(payload, "{") || payload == "{" {
		return KeyboardConfig{}, false, nil
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payload), &raw); err != nil {
		return KeyboardConfig{}, true, fmt.Errorf("键盘配置必须是合法 JSON: %w", err)
	}
	if raw["version"] == nil && raw["steps"] == nil {
		// 合法 JSON 对象不再按历史按键字符串处理，避免把错误配置带入执行阶段。
		return KeyboardConfig{}, true, errors.New("键盘配置需要 version 和 steps")
	}

	var config KeyboardConfig
	if err := json.Unmarshal([]byte(payload), &config); err != nil {
		return KeyboardConfig{}, true, fmt.Errorf("键盘配置 JSON 无效: %w", err)
	}
	var rawConfig struct {
		Steps []map[string]json.RawMessage `json:"steps"`
	}
	if err := json.Unmarshal([]byte(payload), &rawConfig); err != nil {
		return KeyboardConfig{}, true, fmt.Errorf("键盘配置 JSON 无效: %w", err)
	}
	for stepIndex, rawStep := range rawConfig.Steps {
		if rawDelay, ok := rawStep["delayMs"]; ok && string(rawDelay) == "null" {
			return KeyboardConfig{}, true, fmt.Errorf("键盘第 %d 步延迟必须是整数毫秒", stepIndex+1)
		}
	}
	if err := normalizeKeyboardConfig(&config); err != nil {
		return KeyboardConfig{}, true, err
	}
	return config, true, nil
}

// normalizeKeyboardConfig 规范化键名并严格校验结构化配置边界。
func normalizeKeyboardConfig(config *KeyboardConfig) error {
	if config.Version != keyboardConfigVersion {
		return fmt.Errorf("键盘配置版本必须为 %d", keyboardConfigVersion)
	}
	if len(config.Steps) < 1 || len(config.Steps) > keyboardMaxSteps {
		return fmt.Errorf("键盘步骤数量必须在 1-%d 之间", keyboardMaxSteps)
	}
	for stepIndex := range config.Steps {
		step := &config.Steps[stepIndex]
		if len(step.Keys) < 1 || len(step.Keys) > keyboardMaxKeysPerStep {
			return fmt.Errorf("键盘第 %d 步按键数量必须在 1-%d 之间", stepIndex+1, keyboardMaxKeysPerStep)
		}
		if step.DelayMs < 0 || step.DelayMs > keyboardMaxDelayMs {
			return fmt.Errorf("键盘第 %d 步延迟必须在 0-%d 毫秒之间", stepIndex+1, keyboardMaxDelayMs)
		}
		seen := make(map[string]struct{}, len(step.Keys))
		for keyIndex, key := range step.Keys {
			key = strings.ToLower(strings.TrimSpace(key))
			if key == "" {
				return fmt.Errorf("键盘第 %d 步第 %d 个按键不能为空", stepIndex+1, keyIndex+1)
			}
			if !utf8.ValidString(key) {
				return fmt.Errorf("键盘第 %d 步第 %d 个按键不是有效文本", stepIndex+1, keyIndex+1)
			}
			if _, ok := keyboardKeySet[key]; !ok {
				return fmt.Errorf("键盘第 %d 步包含未知按键 %q", stepIndex+1, key)
			}
			if _, duplicate := seen[key]; duplicate {
				return fmt.Errorf("键盘第 %d 步按键 %q 重复", stepIndex+1, key)
			}
			seen[key] = struct{}{}
			step.Keys[keyIndex] = key
		}
	}
	return nil
}

// executeKeyboardOperation 执行历史单键字符串或结构化键盘步骤。
func executeKeyboardOperation(ctx ActionContext) (string, error) {
	payload := strings.TrimSpace(ctx.Payload)
	if err := validateKeyboardData(payload); err != nil {
		return "keyboard_operation", err
	}
	config, structured, err := parseKeyboardConfig(payload)
	if err != nil {
		return "keyboard_operation", err
	}

	keyboardOperationMu.Lock()
	defer keyboardOperationMu.Unlock()

	player := keyboardPlayerFactory()
	if player == nil {
		player = macro.RobotPlayer{}
	}
	if !structured {
		// 历史字符串必须继续交给 KeyTap，保留大写字母和符号的 robotgo 自动处理语义。
		if err := player.KeyTap(payload); err != nil {
			autoLog.Sugar.Errorf("按键失败: %v", err)
			return "keyboard_operation", err
		}
		return "keyboard_operation", nil
	}
	if err := playKeyboardConfig(player, config); err != nil {
		return "keyboard_operation", err
	}
	return "keyboard_operation", nil
}

// playKeyboardConfig 按步骤执行组合键，并在失败时释放当前步骤已按下的键。
func playKeyboardConfig(player macro.Player, config KeyboardConfig) error {
	if player == nil {
		return errors.New("键盘执行器不能为空")
	}
	if err := normalizeKeyboardConfig(&config); err != nil {
		return err
	}
	for stepIndex, step := range config.Steps {
		orderedKeys := orderKeyboardStepKeys(step.Keys)
		pressed := make([]string, 0, len(orderedKeys))
		for _, key := range orderedKeys {
			if err := player.KeyDown(key); err != nil {
				cleanupErr := releaseKeyboardKeys(player, pressed)
				if cleanupErr != nil {
					return fmt.Errorf("键盘第 %d 步按下键 %q 失败: %w；清理按键失败: %v", stepIndex+1, key, err, cleanupErr)
				}
				return fmt.Errorf("键盘第 %d 步按下键 %q 失败: %w", stepIndex+1, key, err)
			}
			pressed = append(pressed, key)
		}

		// 所有按键都按下后保持固定短暂时间，让组合键形成重叠状态。
		keyboardSleepFunc(keyboardHoldDuration)
		if err := releaseKeyboardKeys(player, pressed); err != nil {
			return fmt.Errorf("键盘第 %d 步释放按键失败: %w", stepIndex+1, err)
		}
		if step.DelayMs > 0 {
			keyboardSleepFunc(time.Duration(step.DelayMs) * time.Millisecond)
		}
	}
	return nil
}

// orderKeyboardStepKeys 将修饰键排到普通键之前，同时保持各自原有顺序。
func orderKeyboardStepKeys(keys []string) []string {
	ordered := make([]string, 0, len(keys))
	for _, key := range keys {
		if _, ok := keyboardModifierSet[key]; ok {
			ordered = append(ordered, key)
		}
	}
	for _, key := range keys {
		if _, ok := keyboardModifierSet[key]; !ok {
			ordered = append(ordered, key)
		}
	}
	return ordered
}

// releaseKeyboardKeys 按逆序释放按键，并继续尝试清理所有剩余按键。
func releaseKeyboardKeys(player macro.Player, pressed []string) error {
	var firstErr error
	for index := len(pressed) - 1; index >= 0; index-- {
		if err := player.KeyUp(pressed[index]); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("释放键 %q 失败: %w", pressed[index], err)
		}
	}
	return firstErr
}
