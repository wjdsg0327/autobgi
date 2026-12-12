package input

import (
	"crypto/sha256"
	"errors"
	"sync"

	"auto-bgi/teamProto"
)

// Clipboard 隔离系统剪贴板，测试及无桌面部署可以提供内存实现。
type Clipboard interface {
	ReadText() (string, error)
	WriteText(string) error
}

// ClipboardBridge 同时记住本机内容与来源摘要，防止双向同步反复回传相同文本。
type ClipboardBridge struct {
	mu         sync.Mutex
	clipboard  Clipboard
	originID   string
	latest     [sha256.Size]byte
	hasLatest  bool
	seen       map[string][sha256.Size]byte
	originFIFO []string
}

// NewClipboardBridge 使用会话唯一来源标识，重连后不会把旧会话的消息误认成本机。
func NewClipboardBridge(clipboard Clipboard, originID string) *ClipboardBridge {
	return &ClipboardBridge{clipboard: clipboard, originID: originID, seen: make(map[string][sha256.Size]byte)}
}

// Poll 只返回变化后的文本，远端成功写入的内容已经登记，不再被轮询回传。
func (bridge *ClipboardBridge) Poll() (teamProto.ClipboardMessage, bool, error) {
	bridge.mu.Lock()
	defer bridge.mu.Unlock()
	if bridge.clipboard == nil {
		return teamProto.ClipboardMessage{}, false, errors.New("剪贴板后端未配置")
	}
	text, err := bridge.clipboard.ReadText()
	if err != nil {
		return teamProto.ClipboardMessage{}, false, err
	}
	message := teamProto.ClipboardMessage{Type: "text", Text: text, OriginID: bridge.originID}
	if err := message.Validate(); err != nil {
		return teamProto.ClipboardMessage{}, false, err
	}
	hash := sha256.Sum256([]byte(text))
	if bridge.hasLatest && hash == bridge.latest {
		return teamProto.ClipboardMessage{}, false, nil
	}
	bridge.latest, bridge.hasLatest = hash, true
	return message, true, nil
}

// Apply 在写入成功后登记摘要，系统暂时忙碌时仍允许对方重试同一条消息。
func (bridge *ClipboardBridge) Apply(message teamProto.ClipboardMessage) error {
	if err := message.Validate(); err != nil {
		return err
	}
	bridge.mu.Lock()
	defer bridge.mu.Unlock()
	if message.OriginID == bridge.originID {
		return nil
	}
	if bridge.clipboard == nil {
		return errors.New("剪贴板后端未配置")
	}
	hash := sha256.Sum256([]byte(message.Text))
	if previous, exists := bridge.seen[message.OriginID]; exists && previous == hash {
		return nil
	}
	if !bridge.hasLatest || bridge.latest != hash {
		if err := bridge.clipboard.WriteText(message.Text); err != nil {
			return err
		}
	}
	bridge.latest, bridge.hasLatest = hash, true
	bridge.rememberOrigin(message.OriginID, hash)
	return nil
}

// rememberOrigin 限制来源数量，避免不断变换来源标识造成无限内存增长。
func (bridge *ClipboardBridge) rememberOrigin(origin string, hash [sha256.Size]byte) {
	if _, exists := bridge.seen[origin]; !exists {
		if len(bridge.originFIFO) == 64 {
			delete(bridge.seen, bridge.originFIFO[0])
			bridge.originFIFO = bridge.originFIFO[1:]
		}
		bridge.originFIFO = append(bridge.originFIFO, origin)
	}
	bridge.seen[origin] = hash
}
