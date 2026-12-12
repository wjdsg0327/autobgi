package macro

import (
	"bytes"
	"context"
	"image/jpeg"
	"strings"
	"sync"
	"time"

	"auto-bgi/control"

	"github.com/go-vgo/robotgo"
	"github.com/google/uuid"
	hook "github.com/robotn/gohook"
)

type hookStartFunc func(...int) chan hook.Event
type hookEndFunc func()

// panicHookStart/panicHookEnd 可在测试中替换，避免直接启动真实全局 hook。
var panicHookStart hookStartFunc = hook.Start
var panicHookEnd hookEndFunc = hook.End

// Recorder 负责把 gohook 的全局输入事件转换为 ABGI 宏事件。
type Recorder struct {
	startHook hookStartFunc
	endHook   hookEndFunc
}

// NewRecorder 创建默认录制器。
func NewRecorder() *Recorder {
	return &Recorder{startHook: hook.Start, endHook: hook.End}
}

// recordResult 是录制 goroutine 返回给 Service 的结果。
type recordResult struct {
	Macro   Macro
	Preview []byte
	Err     error
}

// Record 异步开始录制，并通过 channel 返回最终宏数据。
func (r *Recorder) Record(ctx context.Context, req StartRecordRequest, version string, progress func(int)) <-chan recordResult {
	out := make(chan recordResult, 1)
	go func() {
		m, preview, err := r.record(ctx, req, version, progress)
		out <- recordResult{Macro: m, Preview: preview, Err: err}
		close(out)
	}()
	return out
}

// record 执行实际录制流程：监听 gohook 事件、计算相对延迟、识别停止热键。
func (r *Recorder) record(ctx context.Context, req StartRecordRequest, version string, progress func(int)) (Macro, []byte, error) {
	screen := currentScreenInfo()
	preview := capturePreview(screen)
	stopHotkey := parseHotkey(req.StopHotkey)
	events := make([]Event, 0, 512)
	pressed := make(map[string]bool)
	var mu sync.Mutex
	startedAt := time.Now()
	lastAt := startedAt
	evChan := r.startHook()
	defer r.endHook()

	for {
		select {
		case <-ctx.Done():
			return buildRecordedMacro(req, version, screen, startedAt, events), preview, nil
		case ev, ok := <-evChan:
			if !ok {
				return buildRecordedMacro(req, version, screen, startedAt, events), preview, nil
			}
			now := time.Now()
			if ev.When.After(time.Time{}) {
				now = ev.When
			}
			// pressed 用于识别组合键；停止热键自身不会写入最终宏事件。
			keyName := hookKeyName(ev.Keycode, ev.Rawcode, ev.Keychar)
			pressedKey := normalizePressedKey(keyName)
			if ev.Kind == hook.KeyDown || ev.Kind == hook.KeyHold {
				if pressedKey != "" {
					pressed[pressedKey] = true
				}
				if pressedMatches(pressed, stopHotkey) {
					events = trimStopHotkeyTail(events, stopHotkey)
					return buildRecordedMacro(req, version, screen, startedAt, events), preview, nil
				}
			}
			if ev.Kind == hook.KeyUp && pressedKey != "" {
				delete(pressed, pressedKey)
			}
			event, ok := convertHookEvent(ev, now.Sub(lastAt).Milliseconds())
			if !ok {
				continue
			}
			if isStopHotkeyEvent(event, stopHotkey, pressed) {
				events = trimStopHotkeyTail(events, stopHotkey)
				return buildRecordedMacro(req, version, screen, startedAt, events), preview, nil
			}
			// 每个事件附带当前前台窗口标题，后续可用于回放前聚焦或排查。
			event.WindowTitle = control.GetWindows()
			mu.Lock()
			events = append(events, event)
			count := len(events)
			mu.Unlock()
			lastAt = now
			if progress != nil {
				progress(count)
			}
			if ev.Kind == hook.KeyUp && pressedKey != "" {
				delete(pressed, pressedKey)
			}
		}
	}
}

// trimStopHotkeyTail 从事件尾部移除用户按下停止热键留下的键盘事件。
func trimStopHotkeyTail(events []Event, stopHotkey map[string]bool) []Event {
	end := len(events)
	for end > 0 {
		event := events[end-1]
		if event.Type != EventKeyDown && event.Type != EventKeyUp && event.Type != EventKeyTap {
			break
		}
		key := mapRobotKeyAlias(event.Key)
		if key == "" || !stopHotkey[key] {
			break
		}
		end--
	}
	return events[:end]
}

// buildRecordedMacro 根据录制到的事件生成完整 Macro。
func buildRecordedMacro(req StartRecordRequest, version string, screen ScreenInfo, startedAt time.Time, events []Event) Macro {
	duration := int64(0)
	for _, event := range events {
		duration += event.DelayMs
	}
	id := uuid.NewString()
	name := trimMacroText(req.Name, maxMacroName)
	if name == "" {
		name = "未命名宏"
	}
	mode := normalizeCoordinateMode(req.CoordinateMode)
	if mode != CoordinateModeAbsolute {
		mode = CoordinateModeAbsolute
	}
	return Macro{
		Manifest: Manifest{
			SchemaVersion:    SchemaVersion,
			ID:               id,
			Name:             name,
			Description:      trimMacroText(req.Description, maxDescription),
			CreatedAt:        startedAt,
			Screen:           screen,
			EventCount:       len(events),
			DurationMs:       duration,
			SourceAppVersion: strings.TrimSpace(version),
			CoordinateMode:   mode,
		},
		Events: events,
	}
}

// convertHookEvent 将 gohook 事件映射为宏包允许的声明式事件。
func convertHookEvent(ev hook.Event, delayMs int64) (Event, bool) {
	if delayMs < 0 {
		delayMs = 0
	}
	base := Event{DelayMs: delayMs}
	switch ev.Kind {
	case hook.MouseMove, hook.MouseDrag:
		base.Type = EventMouseMove
		base.X = int(ev.X)
		base.Y = int(ev.Y)
	case hook.MouseDown:
		button := hookMouseButtonName(ev.Button)
		if button == "" {
			return Event{}, false
		}
		base.Type = EventMouseDown
		base.X = int(ev.X)
		base.Y = int(ev.Y)
		base.Button = button
		base.Clicks = int(ev.Clicks)
	case hook.MouseUp:
		button := hookMouseButtonName(ev.Button)
		if button == "" {
			return Event{}, false
		}
		base.Type = EventMouseUp
		base.X = int(ev.X)
		base.Y = int(ev.Y)
		base.Button = button
		base.Clicks = int(ev.Clicks)
	case hook.MouseWheel:
		base.Type = EventMouseWheel
		base.WheelAmount = int(ev.Amount)
		if ev.Rotation != 0 {
			base.WheelDelta = int(ev.Rotation)
		} else if ev.Direction == 1 {
			base.WheelDelta = -int(ev.Amount)
		} else {
			base.WheelDelta = int(ev.Amount)
		}
	case hook.KeyDown:
		base.Type = EventKeyDown
		base.Key = hookKeyName(ev.Keycode, ev.Rawcode, ev.Keychar)
		base.Keycode = ev.Keycode
		base.Rawcode = ev.Rawcode
	case hook.KeyUp:
		base.Type = EventKeyUp
		base.Key = hookKeyName(ev.Keycode, ev.Rawcode, ev.Keychar)
		base.Keycode = ev.Keycode
		base.Rawcode = ev.Rawcode
	case hook.KeyHold:
		return Event{}, false
	default:
		return Event{}, false
	}
	return base, true
}

// isStopHotkeyEvent 检查当前键盘事件是否触发停止热键。
func isStopHotkeyEvent(event Event, stopHotkey map[string]bool, pressed map[string]bool) bool {
	if event.Type != EventKeyDown {
		return false
	}
	key := mapRobotKeyAlias(event.Key)
	if key != "" {
		pressed[key] = true
	}
	return pressedMatches(pressed, stopHotkey)
}

// capturePreview 录制开始时截一张预览图；失败时返回 nil，不影响录制。
func capturePreview(screen ScreenInfo) []byte {
	bmp := robotgo.CaptureScreen(0, 0, screen.Width, screen.Height)
	if bmp == nil {
		return nil
	}
	defer robotgo.FreeBitmap(bmp)
	img := robotgo.ToImage(bmp)
	if img == nil {
		return nil
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 65}); err != nil {
		return nil
	}
	return buf.Bytes()
}
