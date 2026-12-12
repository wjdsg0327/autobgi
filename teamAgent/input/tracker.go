// Package input 把远控输入与系统注入分开，验证时无需操作用户的真实桌面。
package input

import (
	"errors"
	"fmt"
	"sort"
	"sync"

	"auto-bgi/teamProto"
)

// Backend 只负责一次系统输入，便于会话测试替换为无副作用的实现。
type Backend interface {
	Inject(teamProto.InputEvent) error
}

// InputStateTracker 串行化注入和断连释放，避免关闭与新的按下事件交错。
type InputStateTracker struct {
	mu      sync.Mutex
	backend Backend
	buttons map[teamProto.MouseButton]teamProto.InputEvent
	keys    map[keyIdentity]teamProto.InputEvent
	closed  bool
}

// keyIdentity 优先使用扫描码；扩展键单独记录，以区分主键区与小键盘。
type keyIdentity struct {
	scan     int
	vk       int
	extended bool
}

// NewTracker 为每条控制连接保存独立状态，避免断开一个观看端释放其他连接的状态集合。
func NewTracker(backend Backend) *InputStateTracker {
	return &InputStateTracker{
		backend: backend,
		buttons: make(map[teamProto.MouseButton]teamProto.InputEvent),
		keys:    make(map[keyIdentity]teamProto.InputEvent),
	}
}

// Apply 在成功注入后才更新状态，因此失败的按下不会生成虚假的待释放键。
func (tracker *InputStateTracker) Apply(event teamProto.InputEvent) error {
	if err := event.Validate(); err != nil {
		return err
	}
	tracker.mu.Lock()
	defer tracker.mu.Unlock()
	if event.Type == teamProto.InputReleaseAll {
		return tracker.releaseLocked()
	}
	if tracker.closed {
		return errors.New("远控输入已关闭")
	}
	if tracker.backend == nil {
		return errors.New("远控输入后端未配置")
	}
	if err := tracker.backend.Inject(event); err != nil {
		return err
	}
	tracker.recordLocked(event)
	return nil
}

// recordLocked 保留原始按下参数，补发抬起时无需重新猜测扫描码及扩展标记。
func (tracker *InputStateTracker) recordLocked(event teamProto.InputEvent) {
	switch event.Type {
	case teamProto.InputMouseButton:
		if event.Action == teamProto.ButtonDown {
			tracker.buttons[event.Button] = event
		} else {
			delete(tracker.buttons, event.Button)
		}
	case teamProto.InputKeyboard:
		identity := identifyKey(event)
		if event.Pressed {
			tracker.keys[identity] = event
			return
		}
		delete(tracker.keys, identity)
		// 部分控制端只在按下时提供扫描码；同一虚拟键的抬起仍应清除原状态。
		for key, pressed := range tracker.keys {
			if event.VK != 0 && pressed.VK == event.VK && pressed.Extended == event.Extended {
				delete(tracker.keys, key)
			}
		}
	}
}

// identifyKey 让有扫描码的键不受控制端可选 VK 字段变化影响。
func identifyKey(event teamProto.InputEvent) keyIdentity {
	if event.ScanCode != 0 {
		return keyIdentity{scan: event.ScanCode, extended: event.Extended}
	}
	return keyIdentity{vk: event.VK, extended: event.Extended}
}

// ReleaseAll 可重复调用；失败的抬起保留在集合中，供关闭或后续安全释放重试。
func (tracker *InputStateTracker) ReleaseAll() error {
	if tracker == nil {
		return nil
	}
	tracker.mu.Lock()
	defer tracker.mu.Unlock()
	return tracker.releaseLocked()
}

// releaseLocked 固定按钮与键盘顺序，使关闭结果可预测并减少组合键残留。
func (tracker *InputStateTracker) releaseLocked() error {
	if len(tracker.buttons) == 0 && len(tracker.keys) == 0 {
		return nil
	}
	if tracker.backend == nil {
		return errors.New("远控输入后端未配置")
	}
	var failures []error
	for _, button := range []teamProto.MouseButton{teamProto.MouseButtonLeft, teamProto.MouseButtonRight, teamProto.MouseButtonMiddle, teamProto.MouseButtonX1, teamProto.MouseButtonX2} {
		event, exists := tracker.buttons[button]
		if !exists {
			continue
		}
		event.Action = teamProto.ButtonUp
		if err := tracker.releaseEvent(event); err != nil {
			failures = append(failures, fmt.Errorf("释放鼠标 %s: %w", button, err))
			continue
		}
		delete(tracker.buttons, button)
	}
	keys := tracker.sortedKeys()
	for _, identity := range keys {
		event := tracker.keys[identity]
		event.Pressed = false
		if err := tracker.releaseEvent(event); err != nil {
			failures = append(failures, fmt.Errorf("释放键盘 VK=%d ScanCode=%d: %w", event.VK, event.ScanCode, err))
			continue
		}
		delete(tracker.keys, identity)
	}
	return errors.Join(failures...)
}

// releaseEvent 对系统临时拒绝做有限重试，防止一次短暂失败导致断连后永久卡键。
func (tracker *InputStateTracker) releaseEvent(event teamProto.InputEvent) error {
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if err = tracker.backend.Inject(event); err == nil {
			return nil
		}
	}
	return err
}

// sortedKeys 不依赖 Go map 的随机遍历顺序，便于诊断与重复验证。
func (tracker *InputStateTracker) sortedKeys() []keyIdentity {
	keys := make([]keyIdentity, 0, len(tracker.keys))
	for key := range tracker.keys {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].scan != keys[j].scan {
			return keys[i].scan < keys[j].scan
		}
		if keys[i].vk != keys[j].vk {
			return keys[i].vk < keys[j].vk
		}
		return !keys[i].extended && keys[j].extended
	})
	return keys
}

// Close 先禁止新的按下，再释放旧状态；重复关闭仍可重试此前失败的抬起。
func (tracker *InputStateTracker) Close() error {
	if tracker == nil {
		return nil
	}
	tracker.mu.Lock()
	defer tracker.mu.Unlock()
	tracker.closed = true
	return tracker.releaseLocked()
}
