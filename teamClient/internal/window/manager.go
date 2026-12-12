// Package window 将窗口索引与原生 GUI 分离，使生命周期规则能在无桌面环境下验证。
package window

import (
	"errors"
	"strings"
	"sync"
)

var (
	ErrClosed         = errors.New("窗口管理器已关闭")
	ErrOpening        = errors.New("窗口正在创建")
	ErrInvalidNodeID  = errors.New("节点 ID 不能为空或包含首尾空白")
	ErrInvalidFactory = errors.New("窗口创建函数不能为空")
	ErrMissingHandle  = errors.New("窗口创建函数没有返回窗口")
	ErrWindowClosed   = errors.New("窗口在完成注册前已关闭")
)

// Handle 只保留生命周期所需能力，避免单元测试依赖原生窗口和消息循环。
type Handle interface {
	ID() int
	Focus()
	Destroy()
}

// Factory 允许原生创建失败时撤销占位，使同一节点后续仍可重新打开。
type Factory func() (Handle, error)

// entry 保存注册时的实例 ID，锁内比较时无需调用任何原生窗口方法。
type entry struct {
	id     int
	handle Handle
}

// Manager 在创建窗口前占位，避免并发打开同一节点时出现重复原生窗口。
type Manager struct {
	mu      sync.Mutex
	windows map[string]entry
	pending map[string]map[int]bool
	closed  bool
}

// New 集中初始化索引，主窗口和节点窗口共享同一套关闭规则。
func New() *Manager {
	return &Manager{
		windows: make(map[string]entry),
		pending: make(map[string]map[int]bool),
	}
}

// OpenMain 重复打开时聚焦已有主窗口，避免创建多个应用入口。
func (m *Manager) OpenMain(create Factory) (Handle, bool, error) {
	return m.open("main", create)
}

// OpenRemote 保留节点 ID 的精确语义，拒绝空白标识以免误合并不同连接。
func (m *Manager) OpenRemote(nodeID string, create Factory) (Handle, bool, error) {
	if nodeID == "" || strings.TrimSpace(nodeID) != nodeID {
		return nil, false, ErrInvalidNodeID
	}
	return m.open("node:"+nodeID, create)
}

// open 不在锁内调用原生方法，因为 GUI 关闭回调可能重新进入管理器。
func (m *Manager) open(key string, create Factory) (Handle, bool, error) {
	if create == nil {
		return nil, false, ErrInvalidFactory
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, false, ErrClosed
	}
	if current, ok := m.windows[key]; ok {
		m.mu.Unlock()
		current.handle.Focus()
		return current.handle, false, nil
	}
	if _, ok := m.pending[key]; ok {
		m.mu.Unlock()
		// 主线程不能等待后台创建；后台工厂可能正在等待主线程派发原生调用。
		return nil, false, ErrOpening
	}
	m.pending[key] = make(map[int]bool)
	m.mu.Unlock()
	return m.create(key, create)
}

// create 在发布窗口前再次检查退出状态，防止退出过程留下刚创建的窗口。
func (m *Manager) create(key string, factory Factory) (Handle, bool, error) {
	handle, err := factory()
	if err == nil && handle == nil {
		err = ErrMissingHandle
	}
	var windowID int
	if err == nil {
		windowID = handle.ID()
	}
	m.mu.Lock()
	// 原生窗口可能在后台工厂返回后立即关闭，关闭记录必须早于窗口发布生效。
	alreadyClosed := m.pending[key][windowID]
	delete(m.pending, key)
	if m.closed && err == nil {
		err = ErrClosed
	}
	if alreadyClosed && err == nil {
		err = ErrWindowClosed
	}
	if err == nil {
		m.windows[key] = entry{id: windowID, handle: handle}
	}
	m.mu.Unlock()
	if err != nil {
		if handle != nil {
			handle.Destroy()
		}
		return nil, false, err
	}
	return handle, true, nil
}

// RemoveMain 校验窗口实例，防止旧窗口的延迟关闭事件移除新窗口。
func (m *Manager) RemoveMain(windowID int) bool {
	return m.remove("main", windowID)
}

// RemoveRemote 仅移除对应实例，让关闭后的节点能够再次打开。
func (m *Manager) RemoveRemote(nodeID string, windowID int) bool {
	return m.remove("node:"+nodeID, windowID)
}

// remove 只更新索引，原生关闭事件自身已经完成窗口销毁。
func (m *Manager) remove(key string, windowID int) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.windows[key]
	if !ok || current.id != windowID {
		if closing, creating := m.pending[key]; creating {
			closing[windowID] = true
		}
		return false
	}
	delete(m.windows, key)
	return true
}

// CloseAll 先清空索引再销毁，保证退出清理幂等且关闭回调不会发生锁重入。
func (m *Manager) CloseAll() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	handles := make([]Handle, 0, len(m.windows))
	for _, current := range m.windows {
		handles = append(handles, current.handle)
	}
	clear(m.windows)
	m.mu.Unlock()
	for _, handle := range handles {
		handle.Destroy()
	}
}
