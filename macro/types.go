package macro

import "time"

const (
	// SchemaVersion 是宏包格式版本；导入时会拒绝不兼容版本。
	SchemaVersion = 1

	// EventMouseMove 到 EventKeyTap 是宏事件的白名单类型。
	EventMouseMove  = "mouse_move"
	EventMouseDown  = "mouse_down"
	EventMouseUp    = "mouse_up"
	EventMouseClick = "mouse_click"
	EventMouseWheel = "mouse_wheel"
	EventKeyDown    = "key_down"
	EventKeyUp      = "key_up"
	EventKeyTap     = "key_tap"

	// CoordinateModeAbsolute 表示按物理屏幕绝对坐标录制。
	CoordinateModeAbsolute = "absolute"

	// DefaultStopHotkey 是录制停止热键，DefaultPanicKey 是回放急停键。
	DefaultStopHotkey = "ctrl+alt+f12"
	DefaultPanicKey   = "esc"
)

const (
	statusIdle      = "idle"
	statusRecording = "recording"
	statusPlaying   = "playing"
)

// ScreenInfo 记录宏录制时的屏幕尺寸，用于回放时按比例缩放坐标。
type ScreenInfo struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Manifest 是宏包 manifest.json 的内容，描述宏的元信息和校验摘要。
type Manifest struct {
	SchemaVersion    int        `json:"schemaVersion"`
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	Description      string     `json:"description"`
	CreatedAt        time.Time  `json:"createdAt"`
	Screen           ScreenInfo `json:"screen"`
	EventCount       int        `json:"eventCount"`
	DurationMs       int64      `json:"durationMs"`
	SourceAppVersion string     `json:"sourceAppVersion"`
	CoordinateMode   string     `json:"coordinateMode"`
}

// Event 是单个鼠标或键盘动作。DelayMs 是相对上一事件的延迟。
type Event struct {
	Type        string `json:"type"`
	DelayMs     int64  `json:"delayMs"`
	X           int    `json:"x,omitempty"`
	Y           int    `json:"y,omitempty"`
	Button      string `json:"button,omitempty"`
	Clicks      int    `json:"clicks,omitempty"`
	Key         string `json:"key,omitempty"`
	Keycode     uint16 `json:"keycode,omitempty"`
	Rawcode     uint16 `json:"rawcode,omitempty"`
	WheelAmount int    `json:"wheelAmount,omitempty"`
	WheelDelta  int    `json:"wheelDelta,omitempty"`
	WindowTitle string `json:"windowTitle,omitempty"`
}

// Macro 是内存中的完整宏数据，对应宏包内的 manifest.json 和 events.json。
type Macro struct {
	Manifest Manifest `json:"manifest"`
	Events   []Event  `json:"events"`
}

// MacroSummary 是列表页使用的轻量信息，不包含完整事件数组。
type MacroSummary struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	Description      string     `json:"description"`
	CreatedAt        time.Time  `json:"createdAt"`
	Screen           ScreenInfo `json:"screen"`
	EventCount       int        `json:"eventCount"`
	DurationMs       int64      `json:"durationMs"`
	SourceAppVersion string     `json:"sourceAppVersion"`
	CoordinateMode   string     `json:"coordinateMode"`
	HasPreview       bool       `json:"hasPreview"`
	PreviewURL       string     `json:"previewUrl,omitempty"`
}

// MacroDetail 是详情接口返回的数据，包含事件数组。
type MacroDetail struct {
	MacroSummary
	Events []Event `json:"events"`
}

// StartRecordRequest 是开始录制时的参数。
type StartRecordRequest struct {
	Name           string `json:"name"`
	Description    string `json:"description"`
	StopHotkey     string `json:"stopHotkey"`
	CoordinateMode string `json:"coordinateMode"`
	// 热键触发入口传入的初始按键，仅供录制器内部使用。
	ignoreInitialKeys map[string]bool
}

// PlayRequest 是回放宏时的控制参数。
type PlayRequest struct {
	Speed            float64 `json:"speed"`
	ScaleCoordinates *bool   `json:"scaleCoordinates"`
	FocusWindowTitle string  `json:"focusWindowTitle"`
}

// RunMacroRequest 是日志编排和定时任务使用的宏调用参数。
type RunMacroRequest struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	Speed            float64 `json:"speed"`
	ScaleCoordinates *bool   `json:"scaleCoordinates"`
	FocusWindowTitle string  `json:"focusWindowTitle"`
}

// UpdateMacroRequest 用于修改宏名称和说明，不改变事件内容。
type UpdateMacroRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Status 描述当前宏服务状态，供前端轮询展示。
type Status struct {
	State        string        `json:"state"`
	MacroID      string        `json:"macroId,omitempty"`
	MacroName    string        `json:"macroName,omitempty"`
	EventCount   int           `json:"eventCount"`
	StartedAt    *time.Time    `json:"startedAt,omitempty"`
	ElapsedMs    int64         `json:"elapsedMs"`
	LastError    string        `json:"lastError,omitempty"`
	StopHotkey   string        `json:"stopHotkey,omitempty"`
	PanicHotkey  string        `json:"panicHotkey,omitempty"`
	DurationText string        `json:"durationText,omitempty"`
	Duration     time.Duration `json:"-"`
}
