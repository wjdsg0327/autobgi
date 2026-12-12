package teamProto

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"unicode/utf8"
)

// 通道名固定后两端可以独立升级，避免依赖创建顺序识别通道用途。
const (
	DataChannelInput         = "input"
	DataChannelClipboard     = "clipboard"
	DataChannelAbgi          = "abgi"
	DataChannelTelemetry     = "telemetry"
	DataChannelFallbackVideo = "video-fallback"
	MaxClipboardBytes        = 1024 * 1024
)

// InputAction 明确区分安全释放与普通输入，断连时无需重建按键状态。
type InputAction string

const (
	InputMouseMove   InputAction = "mouse_move"
	InputMouseButton InputAction = "mouse_button"
	InputMouseWheel  InputAction = "mouse_wheel"
	InputKeyboard    InputAction = "keyboard"
	InputReleaseAll  InputAction = "release_all"
)

// MouseMoveMode 避免坐标零值被误判为相对模式。
type MouseMoveMode string

const (
	MouseMoveAbsolute MouseMoveMode = "absolute"
	MouseMoveRelative MouseMoveMode = "relative"
)

// MouseButton 只开放协议承诺的五种按键，避免平台相关值泄漏到线路上。
type MouseButton string

const (
	MouseButtonLeft   MouseButton = "left"
	MouseButtonRight  MouseButton = "right"
	MouseButtonMiddle MouseButton = "middle"
	MouseButtonX1     MouseButton = "x1"
	MouseButtonX2     MouseButton = "x2"
)

// ButtonAction 与键盘布尔状态分别表达平台原生输入所需的动作。
type ButtonAction string

const (
	ButtonDown ButtonAction = "down"
	ButtonUp   ButtonAction = "up"
)

// InputEvent 使用有符号坐标以便校验负数；零坐标和按键抬起仍是合法值。
type InputEvent struct {
	Type     InputAction   `json:"type"`
	Mode     MouseMoveMode `json:"mode,omitempty"`
	X        int           `json:"x,omitempty"`
	Y        int           `json:"y,omitempty"`
	DX       int           `json:"dx,omitempty"`
	DY       int           `json:"dy,omitempty"`
	Button   MouseButton   `json:"button,omitempty"`
	Action   ButtonAction  `json:"action,omitempty"`
	DeltaX   int           `json:"deltaX,omitempty"`
	DeltaY   int           `json:"deltaY,omitempty"`
	VK       int           `json:"vk,omitempty"`
	ScanCode int           `json:"scanCode,omitempty"`
	Extended bool          `json:"extended,omitempty"`
	Pressed  bool          `json:"pressed,omitempty"`
}

// Validate 同时拒绝错误动作和无关参数，避免输入注入端产生优先级分歧。
func (event InputEvent) Validate() error {
	canonical, err := event.canonical()
	if err != nil {
		return err
	}
	if event != canonical {
		return errors.New("输入事件含有当前动作不使用的参数")
	}
	return nil
}

// canonical 只保留当前动作需要的值，用于统一识别互斥与多余参数。
func (event InputEvent) canonical() (InputEvent, error) {
	result := InputEvent{Type: event.Type}
	switch event.Type {
	case InputMouseMove:
		return event.canonicalMove()
	case InputMouseButton:
		if !validMouseButton(event.Button) || (event.Action != ButtonDown && event.Action != ButtonUp) {
			return result, errors.New("鼠标按键或动作无效")
		}
		result.Button, result.Action = event.Button, event.Action
	case InputMouseWheel:
		if !signed32(event.DeltaX) || !signed32(event.DeltaY) {
			return result, errors.New("滚轮增量超出 int32 范围")
		}
		result.DeltaX, result.DeltaY = event.DeltaX, event.DeltaY
	case InputKeyboard:
		if event.VK < 0 || event.VK > 255 || event.ScanCode < 0 || event.ScanCode > 65535 || (event.VK == 0 && event.ScanCode == 0) {
			return result, errors.New("键盘需要合法的非零虚拟键码或扫描码")
		}
		result.VK, result.ScanCode, result.Extended, result.Pressed = event.VK, event.ScanCode, event.Extended, event.Pressed
	case InputReleaseAll:
		// 安全释放不依赖任何键码，因此断连清理可以无条件发送。
	default:
		return result, fmt.Errorf("未知输入动作 %q", event.Type)
	}
	return result, nil
}

// canonicalMove 将绝对和相对坐标明确分开，避免零点及负位移产生歧义。
func (event InputEvent) canonicalMove() (InputEvent, error) {
	result := InputEvent{Type: event.Type, Mode: event.Mode}
	switch event.Mode {
	case MouseMoveAbsolute:
		if event.X < 0 || event.X > 65535 || event.Y < 0 || event.Y > 65535 {
			return result, errors.New("鼠标绝对坐标必须位于 [0, 65535]")
		}
		result.X, result.Y = event.X, event.Y
	case MouseMoveRelative:
		if !signed32(event.DX) || !signed32(event.DY) {
			return result, errors.New("鼠标相对位移超出 int32 范围")
		}
		result.DX, result.DY = event.DX, event.DY
	default:
		return result, fmt.Errorf("未知鼠标移动模式 %q", event.Mode)
	}
	return result, nil
}

// MarshalJSON 按动作输出字段，并显式保留零坐标及 false，保证收发校验对称。
func (event InputEvent) MarshalJSON() ([]byte, error) {
	if err := event.Validate(); err != nil {
		return nil, err
	}
	fields := event.fields()
	return json.Marshal(fields)
}

// fields 只输出当前动作涉及的字段，避免多动作信息在同一事件中混用。
func (event InputEvent) fields() map[string]any {
	fields := map[string]any{"type": event.Type}
	switch event.Type {
	case InputMouseMove:
		fields["mode"] = event.Mode
		if event.Mode == MouseMoveAbsolute {
			fields["x"], fields["y"] = event.X, event.Y
		} else {
			fields["dx"], fields["dy"] = event.DX, event.DY
		}
	case InputMouseButton:
		fields["button"], fields["action"] = event.Button, event.Action
	case InputMouseWheel:
		fields["deltaX"], fields["deltaY"] = event.DeltaX, event.DeltaY
	case InputKeyboard:
		fields["vk"], fields["scanCode"] = event.VK, event.ScanCode
		fields["extended"], fields["pressed"] = event.Extended, event.Pressed
	}
	return fields
}

// UnmarshalJSON 先核对动作对应的必填字段，避免 JSON 缺字段被零值悄悄补齐。
func (event *InputEvent) UnmarshalJSON(data []byte) error {
	type plainInput InputEvent
	var decoded plainInput
	if err := decodeStrict(data, &decoded); err != nil {
		return err
	}
	value := InputEvent(decoded)
	if err := value.Validate(); err != nil {
		return err
	}
	fields := value.fields()
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	if err := requireFields(data, names...); err != nil {
		return err
	}
	if err := onlyFields(data, names); err != nil {
		return err
	}
	*event = value
	return nil
}

// EncodeInputEvent 供通道发送端使用，同时与标准 JSON 接口保持同一校验入口。
func EncodeInputEvent(event InputEvent) ([]byte, error) { return json.Marshal(event) }

// DecodeInputEvent 供接收端直接调用，避免忘记执行输入参数校验。
func DecodeInputEvent(data []byte) (InputEvent, error) {
	var event InputEvent
	err := json.Unmarshal(data, &event)
	return event, err
}

// ClipboardMessage 采用来源标识避免双向同步时将同一文本反复回传。
type ClipboardMessage struct {
	Type     string `json:"type"`
	Text     string `json:"text"`
	OriginID string `json:"originId"`
}

// Validate 按 UTF-8 字节限制大小，避免中文字符数量与实际传输开销不一致。
func (message ClipboardMessage) Validate() error {
	if message.Type != "text" || blank(message.OriginID) {
		return errors.New("剪贴板仅支持 text 类型且需要 originId")
	}
	if !utf8.ValidString(message.Text) || !utf8.ValidString(message.OriginID) {
		return errors.New("剪贴板文本和来源必须是有效 UTF-8")
	}
	if len(message.Text) > MaxClipboardBytes {
		return errors.New("剪贴板文本超过 1 MiB")
	}
	return nil
}

// DecodeClipboardMessage 对空文本保留合法性，同时拒绝缺失 text 字段。
func DecodeClipboardMessage(data []byte) (ClipboardMessage, error) {
	var message ClipboardMessage
	err := decodePayload(data, &message, "type", "text", "originId")
	return message, err
}

// EncodingMode 将具体编码后端与能力协商所用的通用编码名分开。
type EncodingMode string

const (
	EncodingH264MF       EncodingMode = "h264-mf"
	EncodingH264Software EncodingMode = "h264-sw"
	EncodingJPEGFallback EncodingMode = "jpeg-fallback"
)

// TelemetryStats 使用毫秒与 Kbps 固定单位，避免各端展示时重复换算。
type TelemetryStats struct {
	EncodingMode      EncodingMode `json:"encodingMode"`
	FPS               float64      `json:"fps"`
	BitrateKbps       int          `json:"bitrateKbps"`
	RTTMilliseconds   float64      `json:"rttMilliseconds"`
	ScreenWidth       int          `json:"screenWidth"`
	ScreenHeight      int          `json:"screenHeight"`
	TargetFPS         int          `json:"targetFPS,omitempty"`
	TargetBitrateKbps int          `json:"targetBitrateKbps,omitempty"`
	CandidateType     string       `json:"candidateType,omitempty"`
	// CursorVisible 省略时兼容旧端；明确的布尔值表示系统光标当前是否显示。
	CursorVisible *bool `json:"cursorVisible,omitempty"`
}

// Validate 拒绝负数和非有限浮点值，保证遥测可安全交给图表及汇总逻辑。
func (stats TelemetryStats) Validate() error {
	if stats.EncodingMode != EncodingH264MF && stats.EncodingMode != EncodingH264Software && stats.EncodingMode != EncodingJPEGFallback {
		return errors.New("未知遥测编码模式")
	}
	if !nonnegativeFinite(stats.FPS) || !nonnegativeFinite(stats.RTTMilliseconds) || stats.BitrateKbps < 0 {
		return errors.New("遥测速率及延迟必须是非负有限数")
	}
	// 扩展字段允许零值省略，旧版遥测快照因此仍可通过原有必填字段校验。
	if stats.TargetFPS < 0 || stats.TargetFPS > 60 || stats.TargetBitrateKbps < 0 || stats.TargetBitrateKbps > 50000 {
		return errors.New("遥测目标帧率或目标码率超出支持范围")
	}
	switch stats.CandidateType {
	case "", "host", "srflx", "prflx", "relay":
	default:
		return errors.New("未知 ICE 候选类型")
	}
	return validateScreen(stats.ScreenWidth, stats.ScreenHeight)
}

// DecodeTelemetryStats 要求完整快照，避免缺失字段被误展示为零延迟。
func DecodeTelemetryStats(data []byte) (TelemetryStats, error) {
	var stats TelemetryStats
	err := decodePayload(data, &stats, "encodingMode", "fps", "bitrateKbps", "rttMilliseconds", "screenWidth", "screenHeight")
	// 可选字段允许不发送，但一旦出现就必须是真正的布尔值，不能用 null 冒充旧端。
	if err == nil {
		var fields map[string]json.RawMessage
		if err = json.Unmarshal(data, &fields); err == nil {
			if _, exists := fields["cursorVisible"]; exists {
				err = requireFields(data, "cursorVisible")
			}
		}
	}
	return stats, err
}

// AbgiAction 先预留业务类别，实际执行与授权留给 ABGI 业务桥接层。
type AbgiAction string

const (
	AbgiStatusQuery AbgiAction = "status_query"
	AbgiShortcut    AbgiAction = "shortcut"
	AbgiOneDragon   AbgiAction = "one_dragon"
	AbgiConfigGroup AbgiAction = "config_group"
)

// AbgiControlMessage 的载荷保留扩展对象，避免协议骨架绑定现有业务实现。
type AbgiControlMessage struct {
	Action    AbgiAction      `json:"action"`
	RequestID string          `json:"requestId"`
	Payload   json.RawMessage `json:"payload"`
}

// Validate 只确认桥接类别和对象格式，具体业务参数在执行端校验。
func (message AbgiControlMessage) Validate() error {
	switch message.Action {
	case AbgiStatusQuery, AbgiShortcut, AbgiOneDragon, AbgiConfigGroup:
	default:
		return errors.New("未知 ABGI 业务动作")
	}
	if blank(message.RequestID) {
		return errors.New("ABGI 业务消息需要 requestId")
	}
	var payload map[string]json.RawMessage
	if err := decodeStrict(message.Payload, &payload); err != nil {
		return err
	}
	return requireFields(message.Payload)
}

// DecodeAbgiControlMessage 要求明确的载荷对象，便于后续无歧义扩展业务参数。
func DecodeAbgiControlMessage(data []byte) (AbgiControlMessage, error) {
	var message AbgiControlMessage
	err := decodePayload(data, &message, "action", "requestId", "payload")
	return message, err
}

// onlyFields 拒绝当前动作不使用的字段，包括看似无害的零值字段。
func onlyFields(data []byte, names []string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	allowed := make(map[string]bool, len(names))
	for _, name := range names {
		allowed[name] = true
	}
	for name := range fields {
		if !allowed[name] {
			return fmt.Errorf("当前输入动作不允许字段 %q", name)
		}
	}
	return nil
}

// validMouseButton 集中维护枚举，避免校验与编码路径各自扩展。
func validMouseButton(button MouseButton) bool {
	switch button {
	case MouseButtonLeft, MouseButtonRight, MouseButtonMiddle, MouseButtonX1, MouseButtonX2:
		return true
	default:
		return false
	}
}

// validateScreen 使用归一化坐标上限作为尺寸上限，防止明显异常的分辨率。
func validateScreen(width, height int) error {
	if width <= 0 || height <= 0 || width > 65535 || height > 65535 {
		return errors.New("屏幕宽高必须位于 [1, 65535]")
	}
	return nil
}

// signed32 使不同平台 int 宽度下的输入范围一致。
func signed32(value int) bool { return int64(value) >= math.MinInt32 && int64(value) <= math.MaxInt32 }

// nonnegativeFinite 避免 NaN 绕过普通的大小比较。
func nonnegativeFinite(value float64) bool {
	return value >= 0 && !math.IsInf(value, 0) && !math.IsNaN(value)
}
