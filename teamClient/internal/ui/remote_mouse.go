package ui

import (
	"auto-bgi/teamProto"
	s "github.com/egoist/mygo/style"
	native "github.com/egoist/mygo/ui"
)

// receiveTelemetry 独立保存高频光标状态，避免每秒本地统计覆盖它。
func (m *remoteModel) receiveTelemetry(stats teamProto.TelemetryStats) {
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return
	}
	wasRelative := relativeMode(m.mouseMode, m.snapshot.cursorVisible)
	m.snapshot.stats.EncodingMode, m.snapshot.stats.TargetFPS, m.snapshot.stats.TargetBitrateKbps = stats.EncodingMode, stats.TargetFPS, stats.TargetBitrateKbps
	m.snapshot.cursorVisible = nil
	if stats.CursorVisible != nil {
		visible := *stats.CursorVisible
		m.snapshot.cursorVisible = &visible
	}
	isRelative := relativeMode(m.mouseMode, m.snapshot.cursorVisible)
	if !wasRelative && isRelative {
		m.pointerArmed = true
	}
	var session remoteSession
	if wasRelative && !isRelative {
		// 与加锁入口共用模型互斥锁，旧 UI 快照不能在通知后重新限制鼠标。
		m.pointer.unlock()
		m.pointerArmed = false
		m.snapshot.releaseEpoch++
		session = m.session
	}
	m.mu.Unlock()
	if session != nil {
		_ = session.ReleaseAll()
	}
}

// armPointer 仅由画布点击或模式切换恢复主动释放后的锁定资格。
func (m *remoteModel) armPointer(mode mouseMode) {
	m.mu.Lock()
	m.mouseMode = mode
	m.pointerArmed = !m.stopped
	m.mu.Unlock()
}

// lockPointer 使用最新模型状态复核，阻止断连或显示光标后被旧快照重新锁定。
func (m *remoteModel) lockPointer(hwnd uintptr, bounds native.Rect) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped || !m.pointerArmed || m.session == nil || !m.snapshot.capabilities.KeyboardMouse || !relativeMode(m.mouseMode, m.snapshot.cursorVisible) {
		m.pointer.unlock()
		return false
	}
	return m.pointer.lock(hwnd, bounds)
}

// effectiveRelative 将三种用户模式与最新远端光标状态合成为实际输入模式。
func (v *remoteViewState) effectiveRelative() bool {
	return relativeMode(v.mouseMode.Peek(), v.snapshot.Peek().cursorVisible)
}

// mouseModeLabel 读取响应式信号，让工具栏随高频状态通知自动更新。
func (v *remoteViewState) mouseModeLabel() string {
	switch mode := v.mouseMode.Get(); mode {
	case mouseModeAbsolute:
		return "强制绝对"
	case mouseModeRelative:
		return "强制相对"
	default:
		if v.snapshot.Get().cursorVisible != nil && !*v.snapshot.Get().cursorVisible {
			return "智能 · 游戏锁定"
		}
		return "智能 · 桌面绝对"
	}
}

// cycleMouseMode 每次切换先释放，再让用户选择模式后的第一次画布点击重新启用锁定。
func (v *remoteViewState) cycleMouseMode() {
	next := (v.mouseMode.Peek() + 1) % 3
	v.release()
	v.mouseMode.Set(next)
	v.model.armPointer(next)
	v.suspended = false
	v.viewport.Focus()
	v.syncPointerLock()
}

// cursorShape 仅在视频画布内隐藏箭头，悬停工具栏和抽屉会恢复系统光标。
func (v *remoteViewState) cursorShape() s.CursorShape {
	mode, snapshot, hide := v.mouseMode.Get(), v.snapshot.Get(), v.hideLocal.Get()
	relative := relativeMode(mode, snapshot.cursorVisible)
	if !v.context.WindowActive().Get() || v.clipboardOpen.Get() || v.hotkeysOpen.Get() || relative && v.suspended {
		return s.CursorDefault
	}
	if relative || hide && snapshot.cursorVisible != nil {
		return s.CursorNone
	}
	return s.CursorDefault
}

// syncPointerLock 按焦点、覆盖层、窗口激活和远端状态维护系统剪裁。
func (v *remoteViewState) syncPointerLock() {
	if v.model == nil || v.model.pointer == nil {
		return
	}
	allowed := v.effectiveRelative() && !v.suspended && !v.clipboardOpen.Peek() && !v.hotkeysOpen.Peek() &&
		v.context.WindowActive().Get() && v.viewport.Focused()
	if !allowed {
		if v.model.pointer.isLocked() {
			v.release()
		}
		return
	}
	bounds := v.viewport.Bounds()
	x, y, width, height := v.imageRect()
	left, top := max(float32(0), x), max(float32(0), y)
	right, bottom := min(bounds.W, x+width), min(bounds.H, y+height)
	bounds.X, bounds.Y = bounds.X+left, bounds.Y+top
	bounds.W, bounds.H = right-left, bottom-top
	if bounds.W <= 1 || bounds.H <= 1 || v.width.Peek() <= 0 || v.height.Peek() <= 0 {
		v.model.pointer.unlock()
		return
	}
	var hwnd uintptr
	if v.model.win != nil {
		hwnd = v.model.win.NativeHandle()
	}
	v.model.lockPointer(hwnd, bounds)
}

// showPanel 先解锁和释放输入，再切换覆盖内容，焦点返回后须由画布重新点击。
func (v *remoteViewState) showPanel(hotkeys bool) {
	v.release()
	if hotkeys {
		v.hotkeysOpen.Set(!v.hotkeysOpen.Peek())
		if v.hotkeysOpen.Peek() {
			v.clipboardOpen.Set(false)
			v.loadHotkeys()
		}
		return
	}
	v.clipboardOpen.Set(!v.clipboardOpen.Peek())
	if v.clipboardOpen.Peek() {
		v.hotkeysOpen.Set(false)
	}
}
