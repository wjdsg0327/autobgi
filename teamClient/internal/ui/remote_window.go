package ui

import (
	"context"
	"errors"
	"image"
	"sync"

	"auto-bgi/teamClient/internal/decoder"
	"auto-bgi/teamClient/internal/gateway"
	"auto-bgi/teamClient/internal/webrtc"
	"auto-bgi/teamClient/internal/window"
	"auto-bgi/teamProto"
	"github.com/egoist/mygo"
	native "github.com/egoist/mygo/ui"
	pion "github.com/pion/webrtc/v4"
)

// remoteSession 仅暴露界面所需能力，便于用回环替身验证关闭和防卡键路径。
type remoteSession interface {
	SendInput(teamProto.InputEvent) error
	ReleaseAll() error
	SendClipboard(string) error
	SetStreamConfig(string, int, int) error
	Close() error
	Done() <-chan struct{}
}

// RemoteWindows 让每个节点拥有独立原生窗口，并与主窗口共用去重索引。
type RemoteWindows struct {
	mu      sync.Mutex
	service *gateway.ClientService
	manager *window.Manager
	windows map[string]*remoteModel
	closed  bool
	icon    []byte
}

// SetIcon 保存统一图标副本，后续新建的每个远控窗口都使用同一资源。
func (r *RemoteWindows) SetIcon(icon []byte) {
	r.mu.Lock()
	r.icon = append([]byte(nil), icon...)
	r.mu.Unlock()
}

// NewRemoteWindows 不创建原生资源，所有窗口都由用户的远控操作按需创建。
func NewRemoteWindows(service *gateway.ClientService, manager *window.Manager) *RemoteWindows {
	return &RemoteWindows{service: service, manager: manager, windows: make(map[string]*remoteModel)}
}

// Open 必须由原生 UI 事件调用；同节点重复操作只恢复并激活已有窗口。
func (r *RemoteWindows) Open(nodeID, name string) error {
	r.mu.Lock()
	closed := r.closed
	r.mu.Unlock()
	if closed {
		return window.ErrClosed
	}
	if r.service == nil || r.manager == nil {
		return errors.New("远控服务尚未初始化")
	}
	_, _, err := r.manager.OpenRemote(nodeID, func() (window.Handle, error) {
		model := newRemoteModel(r.service, nodeID, name)
		model.win = mygo.NewWindow(mygo.WindowOptions{Title: name + " · 远程控制", Width: 1440, Height: 900,
			MinWidth: 800, MinHeight: 520, Content: native.View(model.view)})
		r.mu.Lock()
		icon := append([]byte(nil), r.icon...)
		r.mu.Unlock()
		if len(icon) != 0 {
			_ = model.win.SetIcon(icon)
		}
		r.mu.Lock()
		if r.closed {
			r.mu.Unlock()
			model.stop()
			model.win.Destroy()
			return nil, window.ErrClosed
		}
		r.windows[nodeID] = model
		r.mu.Unlock()
		// 原生窗口事件先释放输入再取消，Close 不会在任何 WebRTC 回调中执行。
		model.win.OnBlur(model.release)
		model.win.OnMinimize(model.release)
		model.win.OnClose(func(*mygo.CloseEvent) { model.stop() })
		model.win.OnClosed(func() {
			model.stop()
			r.manager.RemoveRemote(nodeID, model.win.ID())
			r.mu.Lock()
			if r.windows[nodeID] == model {
				delete(r.windows, nodeID)
			}
			r.mu.Unlock()
		})
		model.win.OnEnterFullScreen(func() { model.setFullScreen(true) })
		model.win.OnLeaveFullScreen(func() { model.setFullScreen(false) })
		model.start()
		return &remoteHandle{model}, nil
	})
	return err
}

// CloseAll 用于最终退出，等待会话拥有者完成清理；拥有者绝不等待 UI 派发。
func (r *RemoteWindows) CloseAll() { r.closeWindows(true) }

// DisconnectAll 用于托盘断开，保留以后重新打开远控的能力。
func (r *RemoteWindows) DisconnectAll() { r.closeWindows(false) }

// closeWindows 先取消全部连接，再等待网络结束，最后销毁原生窗口。
func (r *RemoteWindows) closeWindows(final bool) {
	r.mu.Lock()
	r.closed = r.closed || final
	models := make([]*remoteModel, 0, len(r.windows))
	for _, model := range r.windows {
		models = append(models, model)
	}
	r.mu.Unlock()
	for _, model := range models {
		model.stop()
	}
	for _, model := range models {
		<-model.done
		model.win.Destroy()
	}
}

// remoteHandle 在被管理器直接销毁时也保持先释放输入的顺序。
type remoteHandle struct{ model *remoteModel }

// ID 使用原生窗口身份供管理器安全注销，旧事件不会移除新建窗口。
func (h *remoteHandle) ID() int { return h.model.win.ID() }

// Focus 恢复最小化窗口，确保重复打开时确实可见。
func (h *remoteHandle) Focus() {
	if h.model.win.IsMinimized() {
		h.model.win.Restore()
	}
	h.model.win.Show()
	h.model.win.Focus()
}

// Destroy 与原生关闭事件共用幂等的取消入口。
func (h *remoteHandle) Destroy() { h.model.stop(); h.model.win.Destroy() }

// remoteSnapshot 是后台生产、UI 定时取样的最新状态，避免高频回调堆积 UI 队列。
type remoteSnapshot struct {
	stats            webrtc.Stats
	capabilities     teamProto.CapabilitiesPayload
	state, message   string
	inputMessage     bool
	clipboard        string
	clipboardVersion uint64
	releaseEpoch     uint64
	fullScreen       bool
	hotkeys          gateway.HotKeyCatalog
	stream           teamProto.StreamConfigPayload
	cursorVisible    *bool
}

// remoteFrame 是容量固定为一的最新帧槽；NV12 和 JPEG 使用相同覆盖顺序。
type remoteFrame struct {
	nv12 *decoder.NV12Frame
	jpeg image.Image
}

// remoteModel 中受锁字段可由任意后台回调更新；Bitmap 与控件信号仅由 view 使用。
type remoteModel struct {
	service      *gateway.ClientService
	nodeID       string
	name         string
	win          *mygo.Window
	ctx          context.Context
	cancel       context.CancelFunc
	mu           sync.Mutex
	session      remoteSession
	snapshot     remoteSnapshot
	pending      remoteFrame
	stopped      bool
	startOne     sync.Once
	stopOne      sync.Once
	done         chan struct{}
	bitmap       *native.Bitmap
	pointer      *pointerLock
	mouseMode    mouseMode
	pointerArmed bool
}

// newRemoteModel 在窗口创建前准备上下文与唯一 Bitmap，后续分辨率变化只更新它。
func newRemoteModel(service *gateway.ClientService, nodeID, name string) *remoteModel {
	ctx, cancel := context.WithCancel(context.Background())
	return &remoteModel{service: service, nodeID: nodeID, name: name, ctx: ctx, cancel: cancel,
		pointer: newPointerLock(), pointerArmed: true,
		done: make(chan struct{}), bitmap: native.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1, 1))),
		snapshot: remoteSnapshot{state: "连接中", stream: teamProto.StreamConfigPayload{Preset: "ultra", FPS: 60, BitrateKbps: 16000}}}
}

// start 的独立拥有者在取消后关闭会话，回调自身只更新状态或取消上下文。
func (m *remoteModel) start() {
	m.startOne.Do(func() {
		go func() {
			defer close(m.done)
			if m.ctx.Err() != nil {
				return
			}
			session, err := m.service.ConnectRemote(m.ctx, m.nodeID, m.options())
			if err != nil {
				m.setMessage(err)
				m.update(func(s *remoteSnapshot) { s.state = "连接失败" })
				return
			}
			// 回调之外再同步一次能力；在模型锁内读取最新会话快照，避免覆盖并发的新能力通知。
			m.update(func(s *remoteSnapshot) { s.capabilities = session.Capabilities() })
			m.ownSession(session)
		}()
	})
}

// ownSession 作为唯一关闭拥有者等待取消，Close 的回调可以安全回写状态而不等待自身。
func (m *remoteModel) ownSession(session remoteSession) {
	m.mu.Lock()
	m.session = session
	stopped := m.stopped
	m.mu.Unlock()
	if !stopped {
		select {
		case <-m.ctx.Done():
		case <-session.Done():
		}
	}
	m.release()
	_ = session.Close()
	m.mu.Lock()
	m.session = nil
	m.pending = remoteFrame{}
	m.snapshot.state = "已断开"
	m.mu.Unlock()
}

// options 所有回调均为非阻塞状态投递，不能同步关闭它们所属的会话。
func (m *remoteModel) options() webrtc.Options {
	return webrtc.Options{
		OnNV12Frame:     func(frame decoder.NV12Frame) { m.offer(remoteFrame{nv12: &frame}) },
		OnFallbackImage: func(img image.Image) { m.offer(remoteFrame{jpeg: img}) },
		OnStats:         func(stats webrtc.Stats) { m.update(func(s *remoteSnapshot) { s.stats = stats }) },
		// 远端编码模式可先于每秒统计到达，仅补充后端身份和目标参数，实际帧率仍来自收包统计。
		OnTelemetry: func(stats teamProto.TelemetryStats) {
			m.receiveTelemetry(stats)
		},
		OnCapabilities: func(c teamProto.CapabilitiesPayload) { m.update(func(s *remoteSnapshot) { s.capabilities = c }) },
		OnStreamConfig: func(c teamProto.StreamConfigPayload) { m.update(func(s *remoteSnapshot) { s.stream = c }) },
		OnClipboard: func(text string) {
			m.update(func(s *remoteSnapshot) { s.clipboard = text; s.clipboardVersion++ })
		},
		OnState: func(state pion.PeerConnectionState) {
			if state == pion.PeerConnectionStateDisconnected || state == pion.PeerConnectionStateFailed || state == pion.PeerConnectionStateClosed {
				m.release()
			}
			m.update(func(s *remoteSnapshot) {
				s.state = remoteState(state)
				// 媒体连接恢复时清理旧输入提示；数据通道仍在打开时继续忽略其等待状态。
				if state == pion.PeerConnectionStateConnected && s.inputMessage {
					s.message, s.inputMessage = "", false
				}
			})
			if state == pion.PeerConnectionStateFailed || state == pion.PeerConnectionStateClosed {
				m.cancel()
			}
		},
		OnError: m.setMessage,
	}
}

// remoteState 使用用户可理解的连接状态说明。
func remoteState(state pion.PeerConnectionState) string {
	switch state {
	case pion.PeerConnectionStateConnected:
		return "已连接"
	case pion.PeerConnectionStateDisconnected:
		return "连接中断"
	case pion.PeerConnectionStateFailed:
		return "连接失败"
	case pion.PeerConnectionStateClosed:
		return "已断开"
	default:
		return "连接中"
	}
}

// update 统一拒绝关闭后的回调，后台线程不接触任何 UI Signal。
func (m *remoteModel) update(fn func(*remoteSnapshot)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.stopped {
		fn(&m.snapshot)
	}
}

// setMessage 不打印原始凭据，服务错误本身已使用受控提示。
func (m *remoteModel) setMessage(err error) {
	m.update(func(s *remoteSnapshot) {
		s.message, s.inputMessage = "", false
		if err != nil {
			s.message = err.Error()
		}
	})
}

// setInputMessage 忽略建连期等待，发送恢复后只清理键鼠或剪贴板提示，保留其他业务错误。
func (m *remoteModel) setInputMessage(err error) {
	m.update(func(s *remoteSnapshot) {
		if err == nil || errors.Is(err, webrtc.ErrDataChannelNotReady) {
			if s.inputMessage {
				s.message, s.inputMessage = "", false
			}
			return
		}
		s.message, s.inputMessage = err.Error(), true
	})
}

// setFullScreen 从原生窗口事件同步真实状态，包含系统快捷键触发的变化。
func (m *remoteModel) setFullScreen(value bool) {
	m.update(func(s *remoteSnapshot) { s.fullScreen = value })
}

// offer 覆盖尚未渲染的旧帧，内存占用不随网络帧率增长。
func (m *remoteModel) offer(frame remoteFrame) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.stopped {
		m.pending = frame
	}
}

// takeFrame 在 UI 定时器内取走当前快照，GPU 上传全程留在 UI 线程。
func (m *remoteModel) takeFrame() (remoteFrame, remoteSnapshot, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	frame := m.pending
	m.pending = remoteFrame{}
	return frame, m.snapshot, m.stopped
}

// currentSnapshot 在视图初次挂载时加锁读取，后台建连可能已先于 UI 完成状态更新。
func (m *remoteModel) currentSnapshot() remoteSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshot
}

// active 只短暂持锁取出会话，发送与关闭都不在状态锁内执行。
func (m *remoteModel) active() remoteSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped {
		return nil
	}
	return m.session
}

// release 在失焦、最小化和离开画布焦点时立即发送安全释放。
func (m *remoteModel) release() {
	// 先解除本机限制，再处理可能等待网络的远端释放。
	m.mu.Lock()
	m.pointer.unlock()
	m.pointerArmed = false
	m.snapshot.releaseEpoch++
	session := m.session
	m.mu.Unlock()
	if session != nil {
		_ = session.ReleaseAll()
	}
}

// stop 幂等取消；真正的 Close 始终由 start 中的外部拥有者执行。
func (m *remoteModel) stop() {
	m.stopOne.Do(func() {
		m.release()
		m.mu.Lock()
		m.stopped = true
		m.pending = remoteFrame{}
		m.mu.Unlock()
		m.cancel()
	})
}

// validNV12 先验证完整平面与偶数字节色度步长，错误帧不能进入 GPU 上传。
func validNV12(frame *decoder.NV12Frame) bool {
	if frame == nil || frame.Width <= 0 || frame.Height <= 0 || frame.Width > 16384 || frame.Height > 16384 ||
		frame.YStride < frame.Width || frame.YStride > 65536 || frame.UVStride < (frame.Width+1)&^1 || frame.UVStride > 65536 || frame.UVStride%2 != 0 {
		return false
	}
	return len(frame.Y) >= frame.YStride*frame.Height && len(frame.UV) >= frame.UVStride*((frame.Height+1)/2)
}

// uploadFrame 仅供 UI 线程调用，复用 Bitmap 并在 JPEG 回退与尺寸切换时保留实例。
func uploadFrame(bitmap *native.Bitmap, frame remoteFrame) (int, int, bool) {
	if bitmap == nil {
		return 0, 0, false
	}
	if frame.nv12 != nil {
		if !validNV12(frame.nv12) {
			return 0, 0, false
		}
		f := frame.nv12
		bitmap.UpdateYUV(&native.YUVImage{Format: native.NV12, Width: f.Width, Height: f.Height,
			Planes: [3][]byte{f.Y, f.UV, nil}, Strides: [3]int{f.YStride, f.UVStride, 0}, Matrix: native.BT601})
		return f.Width, f.Height, true
	}
	if frame.jpeg != nil {
		bounds := frame.jpeg.Bounds()
		if bounds.Dx() <= 0 || bounds.Dy() <= 0 || bounds.Dx() > 16384 || bounds.Dy() > 16384 {
			return 0, 0, false
		}
		bitmap.Update(frame.jpeg)
		return bounds.Dx(), bounds.Dy(), true
	}
	return 0, 0, false
}
