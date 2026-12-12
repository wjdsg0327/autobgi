package ui

import (
	"fmt"
	"math"
	"reflect"
	"time"

	"auto-bgi/teamClient/internal/gateway"
	"auto-bgi/teamProto"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	native "github.com/egoist/mygo/ui"
)

// remoteViewState 的信号及按键集合仅在当前原生窗口的 UI 线程中使用。
type remoteViewState struct {
	model                          *remoteModel
	context                        *native.Context
	snapshot                       *native.Signal[remoteSnapshot]
	width, height                  *native.Signal[int]
	original, syncClipboard        *native.Signal[bool]
	mouseMode                      *native.Signal[mouseMode]
	hideLocal                      *native.Signal[bool]
	suspended                      bool
	clipboardOpen, hotkeysOpen     *native.Signal[bool]
	draft                          *native.Signal[string]
	panX, panY                     *native.Signal[float32]
	hudVisible                     *native.Signal[bool]
	pixelScale                     *native.Signal[float32]
	viewport                       native.Element
	viewportSize                   native.Reader[native.Size]
	lastX, lastY                   float32
	anchored                       bool
	buttons                        map[teamProto.MouseButton]bool
	keys                           map[remoteKey]bool
	clipboardVersion, releaseEpoch uint64
	lastClipboard                  string
	nextClipboardCheck             time.Time
	hideHUD                        func()
	emergencyLatched               bool
}

// view 建立纯 Go 控件树；后台数据由定时取样合并，不会随每帧创建 Bitmap 或控件。
func (m *remoteModel) view() {
	m.buildView()
}

// buildView 把控件生命周期与输入状态集中在当前窗口，便于独立构造和验证。
func (m *remoteModel) buildView() *remoteViewState {
	c := native.Current()
	c.SetTheme(native.DarkTheme())
	v := &remoteViewState{model: m, context: c, snapshot: native.NewSignalFunc(m.currentSnapshot(), equalRemoteSnapshot), width: native.NewSignal(0), height: native.NewSignal(0),
		original: native.NewSignal(false), mouseMode: native.NewSignal(mouseModeSmart), hideLocal: native.NewSignal(true), syncClipboard: native.NewSignal(false),
		clipboardOpen: native.NewSignal(false), hotkeysOpen: native.NewSignal(false), draft: native.NewSignal(""),
		panX: native.NewSignal(float32(0)), panY: native.NewSignal(float32(0)), hudVisible: native.NewSignal(true), pixelScale: native.NewSignal(float32(1)),
		buttons: make(map[teamProto.MouseButton]bool), keys: make(map[remoteKey]bool)}
	native.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#090d14"))).Children(func() {
		native.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			native.Show(func() bool { return !v.snapshot.Get().fullScreen }, v.hud)
			v.video()
			native.Show(v.clipboardOpen.Get, v.clipboardPanel)
			native.Show(v.hotkeysOpen.Get, v.hotkeysPanel)
		})
		native.Show(func() bool { return v.snapshot.Get().fullScreen && v.hudVisible.Get() }, func() {
			native.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0)).OnPointerMove(func(float32, float32) { v.touchHUD() }).Children(v.hud)
		})
	})
	native.Shortcut(native.Ctrl|native.Alt, native.KeyEscape, v.release)
	// UI 定时器在窗口卸载时取消，回调不会接触已销毁的控件。
	var cancelTick func()
	var tick func()
	tick = func() {
		if v.refresh() {
			cancelTick = c.After(time.Second/60, tick)
		}
	}
	cancelTick = c.After(time.Second/60, tick)
	native.OnCleanup(func() {
		cancelTick()
		if v.hideHUD != nil {
			v.hideHUD()
		}
		m.release()
	})
	return v
}

// equalRemoteSnapshot 防止无变化的每帧取样重建 HUD 与快捷键控件树。
func equalRemoteSnapshot(a, b remoteSnapshot) bool { return reflect.DeepEqual(a, b) }

// refresh 只上传最新一帧，并同步连接指标、原生全屏状态和远端剪贴板。
func (v *remoteViewState) refresh() bool {
	frame, snapshot, stopped := v.model.takeFrame()
	if stopped {
		return false
	}
	previous := v.snapshot.Peek()
	v.snapshot.Set(snapshot)
	if previous.fullScreen != snapshot.fullScreen {
		v.touchHUD()
		// 原生全屏事件也可能由系统触发，进出全屏后都把键盘重新交还画布。
		v.viewport.Focus()
		v.anchored = false
	}
	if v.model.win != nil {
		scale := mygo.Screen.DisplayMatching(v.model.win.Bounds()).ScaleFactor
		v.pixelScale.Set(float32(max(1, scale)))
	}
	if frame.nv12 != nil || frame.jpeg != nil {
		if width, height, ok := uploadFrame(v.model.bitmap, frame); ok {
			v.width.Set(width)
			v.height.Set(height)
		} else {
			v.model.setMessage(fmt.Errorf("已丢弃尺寸或平面数据无效的视频帧"))
		}
	}
	v.syncReleaseEpoch(snapshot.releaseEpoch)
	// 从桌面重新进入游戏时自动恢复；主动释放后则等待用户再次点击画布。
	if !relativeMode(v.mouseMode.Peek(), previous.cursorVisible) && v.effectiveRelative() {
		v.suspended = false
	}
	v.syncPointerLock()
	if snapshot.clipboardVersion != v.clipboardVersion {
		v.clipboardVersion = snapshot.clipboardVersion
		if v.syncClipboard.Peek() && snapshot.capabilities.Clipboard {
			v.draft.Set(snapshot.clipboard)
			v.context.WriteClipboard(snapshot.clipboard)
			v.lastClipboard = snapshot.clipboard
		}
	}
	if v.syncClipboard.Peek() && snapshot.capabilities.Clipboard && !v.context.Now().Before(v.nextClipboardCheck) {
		v.nextClipboardCheck = v.context.Now().Add(500 * time.Millisecond)
		text := v.context.Clipboard().Text()
		if text != v.lastClipboard {
			// 只有实际写入通道后才记录本地文本，建连期间失败的内容会在下一轮重试。
			if v.pushClipboard(text) {
				v.lastClipboard = text
			}
		}
	}
	return true
}

// syncReleaseEpoch 先吸收已执行的远端释放，旧快照不能再次清掉随后新按下的输入。
func (v *remoteViewState) syncReleaseEpoch(epoch uint64) {
	if epoch <= v.releaseEpoch {
		return
	}
	v.releaseEpoch = epoch
	clear(v.keys)
	clear(v.buttons)
	v.anchored = false
	v.suspended = true
}

// touchHUD 让全屏工具栏在顶边移动时出现，并在三秒无操作后隐藏。
func (v *remoteViewState) touchHUD() {
	v.hudVisible.Set(true)
	if v.hideHUD != nil {
		v.hideHUD()
	}
	v.hideHUD = v.context.After(3*time.Second, func() {
		if v.snapshot.Peek().fullScreen && !v.clipboardOpen.Peek() && !v.hotkeysOpen.Peek() {
			v.hudVisible.Set(false)
		}
	})
}

// remoteRoute 使用实际选中候选对的类型显示链路，不将未选中的 TURN 当作中继。
func remoteRoute(candidate string) string {
	switch candidate {
	case "host":
		return "局域网直连"
	case "srflx", "prflx":
		return "P2P 打洞"
	case "relay":
		return "中继转发"
	default:
		return "探测中"
	}
}

// hud 分成可换行的指标行和操作行，缩窄窗口时控件不会互相覆盖。
func (v *remoteViewState) hud() {
	native.Column().Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(5), s.NoShrink(true), s.Background(s.Hex("#151e2c")), s.TextColor(s.Hex("#edf3ff"))).Children(func() {
		native.Row().Style(s.Wrap(true), s.Gap(12), s.Align(s.Center)).Children(func() {
			native.Text(func() string { return "● " + v.snapshot.Get().state + " · " + v.model.name }).Style(s.MaxWidth(360))
			native.Text(func() string { return remoteRoute(v.snapshot.Get().stats.CandidateType) })
			native.Text(func() string {
				stats := v.snapshot.Get().stats
				mode := string(stats.EncodingMode)
				if mode == "" {
					mode = "等待画面"
				}
				return fmt.Sprintf("%s  ·  %.1f FPS  ·  %.0f Kbps  ·  RTT %.0f ms  ·  %d×%d", mode, stats.FPS, stats.BitrateKbps, stats.RTTMilliseconds, v.width.Get(), v.height.Get())
			})
		})
		native.Row().Style(s.Wrap(true), s.Gap(6), s.Align(s.Center)).Children(func() {
			for _, preset := range []struct {
				name, label  string
				fps, bitrate int
			}{{"ultra", "超清 60F/16M", 60, 16000}, {"hd", "高清 45F/8M", 45, 8000}, {"smooth", "流畅 30F/4M", 30, 4000}} {
				p := preset
				native.Button(func() string {
					if v.snapshot.Get().stream.Preset == p.name {
						return "✓ " + p.label
					}
					return p.label
				}).OnClick(func() {
					if session := v.model.active(); session != nil {
						v.model.setMessage(session.SetStreamConfig(p.name, p.fps, p.bitrate))
					}
				})
			}
			native.Button(func() string {
				if v.original.Get() {
					return "原画 1:1 ✓"
				}
				return "自适应 (Fit)"
			}).OnClick(func() { v.original.Set(!v.original.Peek()); v.panX.Set(0); v.panY.Set(0); v.anchored = false })
			native.Button(func() string {
				if v.snapshot.Get().fullScreen {
					return "退出全屏"
				}
				return "全屏"
			}).OnClick(func() {
				if v.model.win != nil {
					v.model.win.ToggleFullScreen()
				}
				// 点击工具栏会先将焦点交给按钮，立即归还画布，避免随后的按键触发本地按钮。
				v.viewport.Focus()
			})
			native.Button(v.mouseModeLabel).Disabled(func() bool { return !v.snapshot.Get().capabilities.KeyboardMouse }).OnClick(v.cycleMouseMode)
			native.Switch(v.hideLocal, "隐藏本地光标")
			native.Button("BGI 快捷键").OnClick(func() { v.showPanel(true) })
			native.Button("剪贴板同步").Disabled(func() bool { return !v.snapshot.Get().capabilities.Clipboard }).OnClick(func() { v.showPanel(false) })
			native.Button("释放全部按键").OnClick(v.release)
			native.Button("断开连接").OnClick(func() {
				v.model.stop()
				if v.model.win != nil {
					v.model.win.Close()
				}
			})
		})
		native.Text(func() string { return v.snapshot.Get().message }).Style(s.TextColor(s.Hex("#f4be74")))
		native.Show(v.original.Get, func() {
			native.Text("原画模式：Ctrl + 滚轮纵向平移，Ctrl + Shift + 滚轮横向平移").Style(s.TextColor(s.Hex("#b5c3d9")))
		})
	})
}

// video 使用同一个矩形进行绘制和反算；原画模式用 Ctrl 滚轮移动视口，Shift 改为横向。
func (v *remoteViewState) video() {
	v.viewport = native.Box().Style(s.Grow(1), s.MinHeight(80), s.Width(s.Fill), s.Overflow(s.Clip), s.Background(s.Hex("#05070b")), s.Cursor(v.cursorShape)).
		Focusable().AutoFocus().OnFocus(func(focused bool) {
		if !focused {
			v.release()
		} else {
			v.syncPointerLock()
		}
	}).
		// MyGo 的 OnPointerMove 只接收未按键的悬停移动，拖动由 OnPointer 单独接收，二者不会重复发包。
		OnPointer(v.pointer).OnPointerMove(func(x, y float32) {
		if y < 16 {
			v.touchHUD()
		}
		v.move(x, y)
	}).
		OnKey(func(event native.KeyEvent) bool { return v.key(event, true) }).OnKeyUp(func(event native.KeyEvent) bool { return v.key(event, false) }).OnScroll(v.scroll)
	v.viewportSize = v.viewport.Size()
	v.viewport.Children(func() {
		native.Show(func() bool { return v.width.Get() > 0 }, func() {
			native.Image(v.model.bitmap).Fit(native.FillBox).Style(s.Position(s.Absolute),
				s.Left(func() float32 { x, _, _, _ := v.imageRect(); return x }), s.Top(func() float32 { _, y, _, _ := v.imageRect(); return y }),
				s.Width(func() float32 { _, _, w, _ := v.imageRect(); return max(1, w) }), s.Height(func() float32 { _, _, _, h := v.imageRect(); return max(1, h) }))
		}, func() {
			native.Text("正在建立安全连接，等待远端画面…").Style(s.Margin(24), s.TextColor(s.Hex("#b5c3d9")))
		})
	})
}

// geometry 让当前显示尺寸与输入坐标共享 DPI、黑边及滚动偏移。
func (v *remoteViewState) geometry() remoteViewport {
	size := v.viewportSize.Get()
	return remoteViewport{Width: size.Width, Height: size.Height, VideoWidth: float32(v.width.Get()), VideoHeight: float32(v.height.Get()),
		Native: v.original.Get(), ScrollX: v.panX.Get(), ScrollY: v.panY.Get(), PixelScale: v.pixelScale.Get()}
}

// imageRect 与 point 的等比例计算一致，原画像素按当前显示器 DPI 转换为 DIP。
func (v *remoteViewState) imageRect() (float32, float32, float32, float32) {
	g := v.geometry()
	if g.VideoWidth <= 0 || g.VideoHeight <= 0 {
		return 0, 0, 1, 1
	}
	scale := min(g.Width/g.VideoWidth, g.Height/g.VideoHeight)
	if g.Native {
		scale = 1 / max(1, g.PixelScale)
	}
	w, h := g.VideoWidth*scale, g.VideoHeight*scale
	x, y := (g.Width-w)/2, (g.Height-h)/2
	if g.Native {
		x, y = max(0, x)-g.ScrollX, max(0, y)-g.ScrollY
	}
	return x, y, w, h
}

// sendInput 仅在实际发送成功时返回真，未就绪的输入不能写入本地按键账本。
func (v *remoteViewState) sendInput(event teamProto.InputEvent) bool {
	if !v.snapshot.Peek().capabilities.KeyboardMouse {
		return false
	}
	if session := v.model.active(); session != nil {
		err := session.SendInput(event)
		v.model.setInputMessage(err)
		return err == nil
	}
	return false
}

// move 绝对坐标按可见矩形归一化，相对位移直接采用系统物理像素。
func (v *remoteViewState) move(x, y float32) bool {
	v.syncReleaseEpoch(v.model.currentSnapshot().releaseEpoch)
	g := v.geometry()
	ax, ay, ok := g.point(x, y)
	if !ok {
		v.anchored = false
		return false
	}
	if v.effectiveRelative() {
		v.syncPointerLock()
		if dx, dy, moved := v.model.pointer.delta(); moved && (dx != 0 || dy != 0) {
			v.sendInput(teamProto.InputEvent{Type: teamProto.InputMouseMove, Mode: teamProto.MouseMoveRelative, DX: dx, DY: dy})
		}
	} else {
		v.sendInput(teamProto.InputEvent{Type: teamProto.InputMouseMove, Mode: teamProto.MouseMoveAbsolute, X: ax, Y: ay})
	}
	v.lastX, v.lastY, v.anchored = x, y, true
	return true
}

// pointer 点击画布即获取焦点；黑边内不转发按下，外部松开已按按钮时仍发送抬起以防卡键。
func (v *remoteViewState) pointer(event native.PointerEvent) {
	v.syncReleaseEpoch(v.model.currentSnapshot().releaseEpoch)
	if event.Kind == native.PointerCancel {
		v.release()
		return
	}
	if event.Mods&(native.Ctrl|native.Alt) == native.Ctrl|native.Alt {
		v.release()
		return
	}
	if event.Kind == native.PointerMove {
		v.move(event.X, event.Y)
		return
	}
	button, ok := remoteButton(event.Button)
	if !ok {
		return
	}
	if event.Kind == native.PointerPress {
		// MyGo 仅会为左键自动聚焦；右键、中键以及等待首帧时也应立即接管后续键盘输入。
		v.viewport.Focus()
		if v.effectiveRelative() {
			v.suspended = false
			v.model.armPointer(v.mouseMode.Peek())
			v.syncPointerLock()
		}
	}
	inside := false
	if v.effectiveRelative() {
		_, _, inside = v.geometry().point(event.X, event.Y)
	} else {
		inside = v.move(event.X, event.Y)
	}
	if event.Kind == native.PointerPress && inside {
		v.syncModifiers(event.Mods)
		// 通道未打开时没有远端按下状态，不能把失败的按下保留为已按住。
		if v.sendInput(teamProto.InputEvent{Type: teamProto.InputMouseButton, Button: button, Action: teamProto.ButtonDown}) {
			v.buttons[button] = true
		}
	} else if event.Kind == native.PointerRelease && v.buttons[button] {
		delete(v.buttons, button)
		v.sendInput(teamProto.InputEvent{Type: teamProto.InputMouseButton, Button: button, Action: teamProto.ButtonUp})
	}
}

// scroll 的 Ctrl 本地平移不进入远端，其余滚轮只在真实画面范围转发。
func (v *remoteViewState) scroll(event native.ScrollEvent) bool {
	v.syncReleaseEpoch(v.model.currentSnapshot().releaseEpoch)
	if event.Mods&(native.Ctrl|native.Alt) == native.Ctrl|native.Alt {
		v.release()
		return true
	}
	g := v.geometry()
	if g.Native && event.Mods&native.Ctrl != 0 {
		dx, dy := event.DX, event.DY
		if event.Mods&native.Shift != 0 {
			dx, dy = dy, dx
		}
		v.panX.Set(min(max(0, v.panX.Peek()+dx), max(0, g.VideoWidth/max(1, g.PixelScale)-g.Width)))
		v.panY.Set(min(max(0, v.panY.Peek()+dy), max(0, g.VideoHeight/max(1, g.PixelScale)-g.Height)))
		v.anchored = false
		return true
	}
	if _, _, ok := g.point(event.X, event.Y); !ok {
		return true
	}
	v.syncModifiers(event.Mods)
	v.sendInput(teamProto.InputEvent{Type: teamProto.InputMouseWheel, DeltaX: int(math.Round(float64(event.DX * 3))), DeltaY: -int(math.Round(float64(event.DY * 3)))})
	return true
}

// release 同时清空本地状态，随后按键重复会重新建立准确的远端状态。
func (v *remoteViewState) release() {
	clear(v.keys)
	clear(v.buttons)
	v.anchored = false
	v.suspended = true
	v.model.release()
	v.syncReleaseEpoch(v.model.currentSnapshot().releaseEpoch)
	v.snapshot.Set(v.model.currentSnapshot())
}

// modifierMask 识别左右物理修饰键，防止同步时把右侧按键合并成左侧。
func modifierMask(key remoteKey) native.Modifiers {
	switch key.vk {
	case 0xa0, 0xa1:
		return native.Shift
	case 0xa2, 0xa3:
		return native.Ctrl
	case 0xa4, 0xa5:
		return native.Alt
	case 0x5b, 0x5c:
		return native.Super
	}
	return 0
}

// syncModifiers 补齐点击画布前已经按住的修饰键，并释放平台报告已松开的状态。
func (v *remoteViewState) syncModifiers(mods native.Modifiers) {
	for _, item := range []struct {
		mask native.Modifiers
		code native.KeyCode
	}{{native.Shift, native.CodeShiftLeft}, {native.Ctrl, native.CodeControlLeft}, {native.Alt, native.CodeAltLeft}, {native.Super, native.CodeSuperLeft}} {
		held := false
		for key := range v.keys {
			if modifierMask(key) == item.mask {
				held = true
				if mods&item.mask == 0 {
					delete(v.keys, key)
					v.sendInput(teamProto.InputEvent{Type: teamProto.InputKeyboard, VK: key.vk, ScanCode: key.scan, Extended: key.ext, Pressed: false})
				}
			}
		}
		if mods&item.mask != 0 && !held {
			key := remoteCodes[item.code]
			// 建连期间未成功的修饰键会在下次输入时补发，避免按住 Ctrl 后连接成功却漏发组合键。
			if v.sendInput(teamProto.InputEvent{Type: teamProto.InputKeyboard, VK: key.vk, ScanCode: key.scan, Extended: key.ext, Pressed: true}) {
				v.keys[key] = true
			}
		}
	}
}

// key 优先物理键码并转发重复按下；Ctrl+Alt+Esc 始终作为本地释放捷径。
func (v *remoteViewState) key(event native.KeyEvent, pressed bool) bool {
	v.syncReleaseEpoch(v.model.currentSnapshot().releaseEpoch)
	emergency := event.Mods&(native.Ctrl|native.Alt) == native.Ctrl|native.Alt
	if !emergency {
		v.emergencyLatched = false
	}
	if emergency && !v.emergencyLatched {
		v.emergencyLatched = true
		v.release()
		return true
	}
	if emergency || event.Key == native.KeyEscape && v.emergencyLatched {
		return true
	}
	input, ok := keyboardEvent(event, pressed)
	if !ok {
		return false
	}
	key := remoteKey{input.VK, input.ScanCode, input.Extended}
	if modifierMask(key) == 0 {
		v.syncModifiers(event.Mods)
	}
	// 只有远端收到按下后才标记为持有，松开仍及时移除本地状态。
	sent := v.sendInput(input)
	if pressed && sent {
		v.keys[key] = true
	} else {
		delete(v.keys, key)
	}
	return true
}

// pushClipboard 在数据通道能力可用时推送文本；协议层负责长度限制和去重。
func (v *remoteViewState) pushClipboard(text string) bool {
	if !v.snapshot.Peek().capabilities.Clipboard {
		return false
	}
	if session := v.model.active(); session != nil {
		// 剪贴板也可能早于数据通道打开，使用与鼠标键盘一致的瞬态提示处理。
		err := session.SendClipboard(text)
		v.model.setInputMessage(err)
		return err == nil
	}
	return false
}

// clipboardPanel 同步默认关闭，手动拉取展示最近一次远端通知而非伪造请求。
func (v *remoteViewState) clipboardPanel() {
	native.Column().Style(s.Padding(12), s.Gap(8), s.NoShrink(true), s.Background(s.Hex("#151e2c"))).Children(func() {
		native.Row().Style(s.Wrap(true), s.Gap(8)).Children(func() {
			native.Switch(v.syncClipboard, "双向自动同步").Disabled(func() bool { return !v.snapshot.Get().capabilities.Clipboard })
			native.Button("推送文本到远端").OnClick(func() { v.pushClipboard(v.draft.Peek()) })
			native.Button("拉取最近远端文本").OnClick(func() {
				text := v.snapshot.Peek().clipboard
				v.draft.Set(text)
				v.context.WriteClipboard(text)
				v.lastClipboard = text
			})
			native.Button("读取本机剪贴板").OnClick(func() { v.draft.Set(v.context.Clipboard().Text()) })
			native.Button("收起").OnClick(func() { v.clipboardOpen.Set(false) })
		})
		native.TextArea(v.draft).Label("剪贴板文本").Style(s.Width(s.Fill), s.Height(88))
	})
}

// loadHotkeys 使用后台服务加载目录，窗口取消后不会继续发布数据。
func (v *remoteViewState) loadHotkeys() {
	if v.model.service == nil {
		return
	}
	go func() {
		catalog, err := v.model.service.HotKeys(v.model.ctx, v.model.nodeID)
		if err != nil {
			v.model.setMessage(err)
			return
		}
		v.model.update(func(snap *remoteSnapshot) { snap.hotkeys = catalog })
	}()
}

// hotkeysPanel 同时呈现系统与用户动作，点击通过已有服务触发。
func (v *remoteViewState) hotkeysPanel() {
	native.Column().Style(s.Padding(12), s.Gap(8), s.NoShrink(true), s.Background(s.Hex("#151e2c"))).Children(func() {
		native.Text("BGI 快捷键 · 系统与自定义")
		// 快捷键目录可能较长，限制抽屉高度并让目录独立滚动，画布和收起按钮始终可达。
		native.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(150)).Children(func() {
			native.Row().Style(s.Wrap(true), s.Gap(6), s.Width(s.Fill)).Children(func() {
				native.Dynamic(func() {
					catalog := v.snapshot.Get().hotkeys
					for _, item := range catalog.System {
						v.hotkey(item)
					}
					for _, item := range catalog.Custom {
						v.hotkey(gateway.HotKeyItem{Name: item.Name, Key: item.Key})
					}
					if len(catalog.System)+len(catalog.Custom) == 0 {
						native.Text("暂无快捷键，可刷新目录。")
					}
				})
			})
		})
		native.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
			native.Button("刷新快捷键").OnClick(v.loadHotkeys)
			native.Button("收起").OnClick(func() { v.hotkeysOpen.Set(false) })
		})
	})
}

// hotkey 不阻塞 UI 消息循环，结果经共享快照在下一次刷新呈现。
func (v *remoteViewState) hotkey(item gateway.HotKeyItem) {
	native.Button(item.Name + "  " + item.Key).OnClick(func() {
		if v.model.service != nil {
			go func() { v.model.setMessage(v.model.service.PressHotKey(v.model.ctx, v.model.nodeID, item.Key)) }()
		}
	})
}
