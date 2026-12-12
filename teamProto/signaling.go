// Package teamProto 集中约定两端的传输格式，避免桌面框架依赖进入被控端。
package teamProto

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ProtocolVersion 只在协议兼容性发生变化时调整，防止不同端静默误读。
const ProtocolVersion = 1

// MaxSignalBytes 限制单条信令大小，给 SDP 留出空间并避免无限制内存分配。
const MaxSignalBytes = 2 * 1024 * 1024

// SignalType 使用固定字符串，便于 Go 与前端采用同一份线协议。
type SignalType string

const (
	SignalAuth           SignalType = "auth"
	SignalAuthOK         SignalType = "auth_ok"
	SignalAuthErr        SignalType = "auth_err"
	SignalCapabilities   SignalType = "capabilities"
	SignalOffer          SignalType = "offer"
	SignalAnswer         SignalType = "answer"
	SignalCandidate      SignalType = "candidate"
	SignalControlRequest SignalType = "control_request"
	SignalStreamConfig   SignalType = "stream_config"
	SignalPing           SignalType = "ping"
	SignalPong           SignalType = "pong"
	SignalError          SignalType = "error"
)

// SignalEnvelope 的时间戳采用 Unix 毫秒；RequestID 用于关联响应，鉴权前允许空会话。
type SignalEnvelope struct {
	Version   int             `json:"version"`
	Type      SignalType      `json:"type"`
	SessionID string          `json:"sessionId,omitempty"`
	RequestID string          `json:"requestId"`
	Timestamp int64           `json:"timestamp"`
	Payload   json.RawMessage `json:"payload"`
}

// AuthMode 明确指定凭证种类，避免不同部署模式误用其他凭证。
type AuthMode string

const (
	AuthAPIKey       AuthMode = "api_key"
	AuthClusterToken AuthMode = "cluster_token"
	AuthDeviceCode   AuthMode = "device_code"
)

// AuthPayload 一次只允许一种凭证，调用方不可把凭证放进日志。
type AuthPayload struct {
	Mode       AuthMode `json:"mode"`
	APIKey     string   `json:"apiKey,omitempty"`
	Token      string   `json:"token,omitempty"`
	DeviceCode string   `json:"deviceCode,omitempty"`
}

// AuthOKPayload 回传被控设备身份，使后续会话明确关联同一设备。
type AuthOKPayload struct {
	DeviceID string `json:"deviceId"`
}

// ErrorPayload 给程序稳定错误码，同时为界面保留可读原因。
type ErrorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// VideoCodec 是协商能力名；遥测中的具体编码实现另行描述。
type VideoCodec string

const (
	CodecH264         VideoCodec = "h264"
	CodecJPEGFallback VideoCodec = "jpeg_fallback"
)

// CapabilitiesPayload 明确传输零值布尔能力，避免把缺失值误认为不支持。
type CapabilitiesPayload struct {
	ScreenWidth   int             `json:"screenWidth"`
	ScreenHeight  int             `json:"screenHeight"`
	Codecs        []VideoCodec    `json:"codecs"`
	Audio         bool            `json:"audio"`
	KeyboardMouse bool            `json:"keyboardMouse"`
	Clipboard     bool            `json:"clipboard"`
	ICEServers    []ICEServerInfo `json:"iceServers,omitempty"`
}

// ICEServerInfo 使用浏览器通用字段，控制端可直接复用被控端的打洞及中继配置。
type ICEServerInfo struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

// StreamConfigPayload 以数值作为最终上限，档位名称仅说明用户选择，避免两端预设漂移。
type StreamConfigPayload struct {
	Preset      string `json:"preset,omitempty"`
	FPS         int    `json:"fps"`
	BitrateKbps int    `json:"bitrateKbps"`
}

// SDPPayload 由信封类型区分 offer 与 answer，避免重复类型字段发生冲突。
type SDPPayload struct {
	SDP string `json:"sdp"`
}

// CandidatePayload 保留可选指针，使线路索引零与未提供可以区分。
type CandidatePayload struct {
	Candidate        string  `json:"candidate"`
	SDPMid           *string `json:"sdpMid,omitempty"`
	SDPMLineIndex    *uint16 `json:"sdpMLineIndex,omitempty"`
	UsernameFragment *string `json:"usernameFragment,omitempty"`
}

// ControlRequestPayload 表达控制权申请，后续授权策略由业务层决定。
type ControlRequestPayload struct {
	ControllerID string `json:"controllerId"`
}

// HeartbeatPayload 允许空对象，往返关联使用信封 RequestID。
type HeartbeatPayload struct{}

// ValidateVersion 在处理载荷前拒绝不兼容版本，避免误触发控制指令。
func ValidateVersion(version int) error {
	if version != ProtocolVersion {
		return fmt.Errorf("不支持的协议版本 %d，当前版本为 %d", version, ProtocolVersion)
	}
	return nil
}

// EncodeSignal 在发送端同样校验，避免错误报文进入网络后才暴露。
func EncodeSignal(envelope SignalEnvelope) ([]byte, error) {
	if err := envelope.Validate(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(envelope)
	if err == nil && len(data) > MaxSignalBytes {
		return nil, errors.New("信令报文超过大小限制")
	}
	return data, err
}

// DecodeSignal 只接受完整的一条 JSON 对象，不容忍未知字段或隐藏的尾随报文。
func DecodeSignal(data []byte) (SignalEnvelope, error) {
	var envelope SignalEnvelope
	if len(data) > MaxSignalBytes {
		return envelope, errors.New("信令报文超过大小限制")
	}
	if err := decodeStrict(data, &envelope); err != nil {
		return envelope, err
	}
	if err := requireFields(data, "version", "type", "requestId", "timestamp", "payload"); err != nil {
		return envelope, err
	}
	return envelope, envelope.Validate()
}

// Validate 将公共信封约束与各类载荷校验收敛，保证收发两侧执行相同规则。
func (envelope SignalEnvelope) Validate() error {
	if err := ValidateVersion(envelope.Version); err != nil {
		return err
	}
	if blank(envelope.RequestID) || envelope.Timestamp <= 0 {
		return errors.New("信令需要非空 requestId 和正数 Unix 毫秒 timestamp")
	}
	if !utf8.ValidString(envelope.SessionID) {
		return errors.New("sessionId 必须是有效 UTF-8")
	}
	if requiresSession(envelope.Type) && blank(envelope.SessionID) {
		return errors.New("鉴权后的信令需要 sessionId")
	}
	return validateSignalPayload(envelope.Type, envelope.Payload)
}

// requiresSession 让鉴权失败和通用错误可以在尚未建立会话时发送。
func requiresSession(kind SignalType) bool {
	switch kind {
	case SignalAuthOK, SignalCapabilities, SignalOffer, SignalAnswer, SignalCandidate, SignalControlRequest, SignalStreamConfig, SignalPing, SignalPong:
		return true
	default:
		return false
	}
}

// validateSignalPayload 先选定具体结构，防止透传任意 JSON 绕过协议边界。
func validateSignalPayload(kind SignalType, payload json.RawMessage) error {
	switch kind {
	case SignalAuth:
		return decodePayload(payload, &AuthPayload{}, "mode")
	case SignalAuthOK:
		return decodePayload(payload, &AuthOKPayload{}, "deviceId")
	case SignalAuthErr, SignalError:
		return decodePayload(payload, &ErrorPayload{}, "code", "message")
	case SignalCapabilities:
		return decodePayload(payload, &CapabilitiesPayload{}, "screenWidth", "screenHeight", "codecs", "audio", "keyboardMouse", "clipboard")
	case SignalOffer, SignalAnswer:
		return decodePayload(payload, &SDPPayload{}, "sdp")
	case SignalCandidate:
		return decodePayload(payload, &CandidatePayload{}, "candidate")
	case SignalControlRequest:
		return decodePayload(payload, &ControlRequestPayload{}, "controllerId")
	case SignalStreamConfig:
		return decodePayload(payload, &StreamConfigPayload{}, "fps", "bitrateKbps")
	case SignalPing, SignalPong:
		return decodePayload(payload, &HeartbeatPayload{})
	default:
		return fmt.Errorf("未知信令类型 %q", kind)
	}
}

// decodePayload 对载荷继续严格解码，避免只校验信封而放过内部拼写错误。
func decodePayload(payload []byte, dst any, fields ...string) error {
	if err := decodeStrict(payload, dst); err != nil {
		return err
	}
	if err := requireFields(payload, fields...); err != nil {
		return err
	}
	if validator, ok := dst.(interface{ Validate() error }); ok {
		return validator.Validate()
	}
	return nil
}

// Validate 限制凭证互斥，避免认证端对多种凭证采用不同优先级。
func (payload AuthPayload) Validate() error {
	credentials := map[AuthMode]string{AuthAPIKey: payload.APIKey, AuthClusterToken: payload.Token, AuthDeviceCode: payload.DeviceCode}
	credential, exists := credentials[payload.Mode]
	if !exists || blank(credential) {
		return errors.New("鉴权模式无效或缺少对应凭证")
	}
	for mode, value := range credentials {
		if mode != payload.Mode && value != "" {
			return errors.New("鉴权载荷只能携带一种凭证")
		}
	}
	return nil
}

// Validate 在建立会话前保证设备身份可用于窗口及连接索引。
func (payload AuthOKPayload) Validate() error {
	if blank(payload.DeviceID) {
		return errors.New("deviceId 不能为空")
	}
	return nil
}

// Validate 保证错误同时具备可判断的代码和可展示的说明。
func (payload ErrorPayload) Validate() error {
	if blank(payload.Code) || blank(payload.Message) {
		return errors.New("错误载荷需要 code 和 message")
	}
	return nil
}

// Validate 限制屏幕及编码枚举，避免后续渲染模块接受无意义参数。
func (payload CapabilitiesPayload) Validate() error {
	if err := validateScreen(payload.ScreenWidth, payload.ScreenHeight); err != nil {
		return err
	}
	if len(payload.Codecs) == 0 {
		return errors.New("至少需要一种视频编码能力")
	}
	seen := make(map[VideoCodec]bool)
	for _, codec := range payload.Codecs {
		if (codec != CodecH264 && codec != CodecJPEGFallback) || seen[codec] {
			return fmt.Errorf("视频编码能力未知或重复: %q", codec)
		}
		seen[codec] = true
	}
	// 限制候选服务数量，避免远端配置意外触发大量并行 DNS 和 ICE 请求。
	if len(payload.ICEServers) > 32 {
		return errors.New("ICE 服务配置不能超过 32 项")
	}
	for _, server := range payload.ICEServers {
		if err := server.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// UnmarshalJSON 对嵌套的 ICE 配置单独严格解码，防止大小写错误被标准库默默接受。
func (server *ICEServerInfo) UnmarshalJSON(data []byte) error {
	type plainServer ICEServerInfo
	var decoded plainServer
	if err := decodePayload(data, &decoded, "urls"); err != nil {
		return err
	}
	value := ICEServerInfo(decoded)
	if err := value.Validate(); err != nil {
		return err
	}
	*server = value
	return nil
}

// Validate 在协商前拒绝无效 URL 和半份凭证，避免两端以不同配置收集候选。
func (server ICEServerInfo) Validate() error {
	if len(server.URLs) == 0 || len(server.URLs) > 32 {
		return errors.New("ICE 服务需要 1 到 32 个 URL")
	}
	if !utf8.ValidString(server.Username) || !utf8.ValidString(server.Credential) || (server.Username == "") != (server.Credential == "") {
		return errors.New("ICE 用户名与凭证需要同时提供且必须是有效 UTF-8")
	}
	for _, address := range server.URLs {
		if err := validateICEURL(address); err != nil {
			return err
		}
	}
	return nil
}

// validateICEURL 只允许 ICE 使用的 URI，避免将普通网页地址或错误端口传给连接层。
func validateICEURL(address string) error {
	parsed, err := url.Parse(address)
	if err != nil || blank(address) || strings.ContainsAny(address, " \t\r\n") {
		return errors.New("ICE URL 格式无效")
	}
	switch parsed.Scheme {
	case "stun", "stuns", "turn", "turns":
	default:
		return errors.New("ICE URL 仅支持 stun、stuns、turn 或 turns")
	}
	host, err := url.Parse("ice://" + parsed.Opaque)
	if err != nil || host.Hostname() == "" || host.User != nil || host.Path != "" || parsed.Fragment != "" {
		return errors.New("ICE URL 需要合法主机且不能包含路径或凭证")
	}
	if port := host.Port(); port != "" {
		value, err := strconv.Atoi(port)
		if err != nil || value < 1 || value > 65535 {
			return errors.New("ICE 端口必须位于 [1, 65535]")
		}
	}
	if parsed.RawQuery != "" {
		query, err := url.ParseQuery(parsed.RawQuery)
		if err != nil || len(query) != 1 || len(query["transport"]) != 1 || (query.Get("transport") != "udp" && query.Get("transport") != "tcp") || strings.HasPrefix(parsed.Scheme, "stun") {
			return errors.New("ICE URL 查询参数仅允许 TURN transport=udp 或 tcp")
		}
	}
	return nil
}

// Validate 将运行时调档限制到编码器支持的范围，避免无效控制消息改变活跃会话。
func (payload StreamConfigPayload) Validate() error {
	if payload.FPS < 1 || payload.FPS > 60 || payload.BitrateKbps < 1 || payload.BitrateKbps > 50000 {
		return errors.New("推流帧率必须位于 [1, 60]，码率必须位于 [1, 50000] Kbps")
	}
	switch payload.Preset {
	case "", "smooth", "hd", "ultra", "custom":
		return nil
	default:
		return errors.New("未知推流档位")
	}
}

// Validate 拒绝空 SDP，避免连接层收到没有协商内容的请求。
func (payload SDPPayload) Validate() error {
	if blank(payload.SDP) {
		return errors.New("sdp 不能为空")
	}
	return nil
}

// Validate 要求候选定位信息，避免把同一候选错误应用到其他媒体段。
func (payload CandidatePayload) Validate() error {
	if blank(payload.Candidate) {
		return errors.New("candidate 不能为空")
	}
	if payload.SDPMid == nil && payload.SDPMLineIndex == nil {
		return errors.New("candidate 需要 sdpMid 或 sdpMLineIndex")
	}
	if payload.SDPMid != nil && blank(*payload.SDPMid) {
		return errors.New("sdpMid 不能为空")
	}
	if payload.UsernameFragment != nil && blank(*payload.UsernameFragment) {
		return errors.New("usernameFragment 不能为空且必须是有效 UTF-8")
	}
	return nil
}

// Validate 保证控制权申请具有可审计的申请方身份。
func (payload ControlRequestPayload) Validate() error {
	if blank(payload.ControllerID) {
		return errors.New("controllerId 不能为空")
	}
	return nil
}

// blank 将空白或无效编码视为缺失，避免标准库编码时静默替换身份及凭证内容。
func blank(value string) bool { return !utf8.ValidString(value) || strings.TrimSpace(value) == "" }
