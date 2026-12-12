package ui

import (
	"sync"

	native "github.com/egoist/mygo/ui"
)

// pointerAPI 抽象系统指针调用，测试可注入替身而不移动真实鼠标。
type pointerAPI struct {
	lock   func(uintptr, native.Rect) bool
	delta  func() (int, int, bool)
	unlock func()
}

// pointerLock 串行化单个远程窗口的指针锁定状态。
type pointerLock struct {
	mu     sync.Mutex
	api    pointerAPI
	hwnd   uintptr
	bounds native.Rect
	locked bool
}

// newPointerLock 创建一个绑定当前实例身份的平台实现。
func newPointerLock() *pointerLock {
	p := &pointerLock{}
	p.api = newPlatformPointerAPI(p)
	return p
}

// lock 请求锁定视口；每次刷新都会检查焦点，但平台层只在几何变化时重设光标。
func (p *pointerLock) lock(hwnd uintptr, bounds native.Rect) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.api.lock == nil || bounds.W <= 1 || bounds.H <= 1 {
		p.unlockLocked()
		return false
	}
	if !p.api.lock(hwnd, bounds) {
		p.locked = false
		p.hwnd = 0
		p.bounds = native.Rect{}
		return false
	}
	p.hwnd, p.bounds, p.locked = hwnd, bounds, true
	return true
}

// delta 读取物理鼠标相对视口中心的位移，并在失败或失焦时自动释放。
func (p *pointerLock) delta() (int, int, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.locked || p.api.delta == nil {
		return 0, 0, false
	}
	dx, dy, ok := p.api.delta()
	if !ok {
		p.unlockLocked()
		return 0, 0, false
	}
	return dx, dy, true
}

// unlock 幂等释放当前实例持有的系统剪裁。
func (p *pointerLock) unlock() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.unlockLocked()
}

// unlockLocked 在已持有互斥锁时清理本地状态并通知平台层。
func (p *pointerLock) unlockLocked() {
	if p.locked && p.api.unlock != nil {
		p.api.unlock()
	}
	p.locked = false
	p.hwnd = 0
	p.bounds = native.Rect{}
}

// isLocked 返回当前实例是否仍认为系统剪裁有效。
func (p *pointerLock) isLocked() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.locked
}
