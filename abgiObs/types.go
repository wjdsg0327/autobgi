package abgiObs

import (
	"errors"
	"time"
)

// 对外统一暴露的错误类别，HTTP 层会据此转换为稳定的状态码。
var (
	ErrOBSUnavailable  = errors.New("OBS WebSocket 不可用")
	ErrUnsupported     = errors.New("当前 OBS 不支持此功能")
	ErrInvalidArgument = errors.New("参数错误")
	ErrConflict        = errors.New("OBS 当前状态不允许此操作")
)

// ConnectionConfig 描述建立 OBS WebSocket 连接所需的运行时配置。
type ConnectionConfig struct {
	Enabled  bool
	Address  string
	Password string
	SavePath string
}

// Capabilities 以 OBS 返回的 AvailableRequests 为基础，并结合输出运行时状态动态降级。
// 例如协议虽然提供回放接口，但 OBS 未启用回放缓存时 ReplayBufferControl 仍为 false。
type Capabilities struct {
	PauseRecording      bool `json:"pauseRecording"`
	ResumeRecording     bool `json:"resumeRecording"`
	SplitRecording      bool `json:"splitRecording"`
	RecordChapter       bool `json:"recordChapter"`
	ReplayBufferControl bool `json:"replayBufferControl"`
	StreamControl       bool `json:"streamControl"`
	SceneControl        bool `json:"sceneControl"`
	SceneItemControl    bool `json:"sceneItemControl"`
	InputMuteControl    bool `json:"inputMuteControl"`
	InputVolumeControl  bool `json:"inputVolumeControl"`
	SourceScreenshot    bool `json:"sourceScreenshot"`
	ReplayBufferPath    bool `json:"replayBufferPath"`
}

// RecordingState 是与 goobs 解耦后的录制状态快照。
type RecordingState struct {
	Active     bool    `json:"active"`
	Paused     bool    `json:"paused"`
	Bytes      float64 `json:"bytes"`
	DurationMS float64 `json:"durationMs"`
	Timecode   string  `json:"timecode"`
}

// ReplayBufferState 描述回放缓冲是否正在运行。
type ReplayBufferState struct {
	Active bool `json:"active"`
}

// StreamState 汇总推流状态、拥塞和丢帧指标。
type StreamState struct {
	Active        bool    `json:"active"`
	Reconnecting  bool    `json:"reconnecting"`
	Congestion    float64 `json:"congestion"`
	Bytes         float64 `json:"bytes"`
	DurationMS    float64 `json:"durationMs"`
	SkippedFrames float64 `json:"skippedFrames"`
	TotalFrames   float64 `json:"totalFrames"`
	Timecode      string  `json:"timecode"`
}

// HealthStats 保存 OBS 渲染和主机资源指标，不做持久化。
type HealthStats struct {
	FPS                    float64 `json:"fps"`
	CPUPercent             float64 `json:"cpuPercent"`
	MemoryMB               float64 `json:"memoryMb"`
	AvailableDiskSpaceMB   float64 `json:"availableDiskSpaceMb"`
	AverageFrameRenderTime float64 `json:"averageFrameRenderTime"`
	OutputSkippedFrames    float64 `json:"outputSkippedFrames"`
	OutputTotalFrames      float64 `json:"outputTotalFrames"`
	RenderSkippedFrames    float64 `json:"renderSkippedFrames"`
	RenderTotalFrames      float64 `json:"renderTotalFrames"`
}

// OBSStatus 是控制台轮询使用的聚合状态模型。
type OBSStatus struct {
	Connected           bool              `json:"connected"`
	LastError           string            `json:"lastError,omitempty"`
	LastErrorAt         *time.Time        `json:"lastErrorAt,omitempty"`
	OBSVersion          string            `json:"obsVersion,omitempty"`
	WebSocketVersion    string            `json:"webSocketVersion,omitempty"`
	ProtocolVersion     string            `json:"protocolVersion,omitempty"`
	RPCVersion          float64           `json:"rpcVersion,omitempty"`
	Platform            string            `json:"platform,omitempty"`
	PlatformDescription string            `json:"platformDescription,omitempty"`
	RecordDirectory     string            `json:"recordDirectory,omitempty"`
	ConfiguredSavePath  string            `json:"configuredSavePath,omitempty"`
	DirectoryMismatch   bool              `json:"directoryMismatch"`
	CurrentScene        string            `json:"currentScene,omitempty"`
	Capabilities        Capabilities      `json:"capabilities"`
	Recording           RecordingState    `json:"recording"`
	ReplayBuffer        ReplayBufferState `json:"replayBuffer"`
	Stream              StreamState       `json:"stream"`
	Health              HealthStats       `json:"health"`
	UpdatedAt           time.Time         `json:"updatedAt"`
}

// SceneItemInfo 描述场景中的单个来源实例。
type SceneItemInfo struct {
	ID         int    `json:"id"`
	SourceName string `json:"sourceName"`
	SourceUUID string `json:"sourceUuid"`
	SourceType string `json:"sourceType"`
	InputKind  string `json:"inputKind"`
	Enabled    bool   `json:"enabled"`
	Locked     bool   `json:"locked"`
	IsGroup    bool   `json:"isGroup"`
}

// SceneInfo 描述主 Canvas 中的场景及其来源。
type SceneInfo struct {
	Name    string          `json:"name"`
	UUID    string          `json:"uuid"`
	Index   int             `json:"index"`
	Current bool            `json:"current"`
	Items   []SceneItemInfo `json:"items"`
}

// InputInfo 描述可控制的 OBS 音频输入。
type InputInfo struct {
	Name          string  `json:"name"`
	UUID          string  `json:"uuid"`
	Kind          string  `json:"kind"`
	Muted         bool    `json:"muted"`
	VolumePercent float64 `json:"volumePercent"`
}

// OBSInventory 为自动化编辑器和控制台提供可选择的 OBS 资源。
type OBSInventory struct {
	Scenes []SceneInfo `json:"scenes"`
	Inputs []InputInfo `json:"inputs"`
}

// ConnectionTestResult 是临时连接测试返回的非敏感信息。
type ConnectionTestResult struct {
	OBSVersion       string  `json:"obsVersion"`
	WebSocketVersion string  `json:"webSocketVersion"`
	ProtocolVersion  string  `json:"protocolVersion"`
	RPCVersion       float64 `json:"rpcVersion"`
	RecordDirectory  string  `json:"recordDirectory"`
}

// MediaSaveResult 返回最终可用路径；重命名失败时 Warning 会说明已保留原文件。
type MediaSaveResult struct {
	Path    string `json:"path"`
	Warning string `json:"warning,omitempty"`
}

// SceneItemEnabledRequest 指定场景项及目标显示状态。
type SceneItemEnabledRequest struct {
	SceneName   string `json:"sceneName"`
	SceneItemID int    `json:"sceneItemId"`
	Enabled     bool   `json:"enabled"`
}

// InputMuteRequest 指定音频输入及目标静音状态。
type InputMuteRequest struct {
	InputName string `json:"inputName"`
	Muted     bool   `json:"muted"`
}

// InputVolumeRequest 使用 0-100 的界面音量值，适配器会转换为 OBS multiplier。
type InputVolumeRequest struct {
	InputName     string  `json:"inputName"`
	VolumePercent float64 `json:"volumePercent"`
}

// SourceScreenshotRequest 指定截图来源和可选文件名。
type SourceScreenshotRequest struct {
	SourceName string `json:"sourceName"`
	FileName   string `json:"fileName"`
}
