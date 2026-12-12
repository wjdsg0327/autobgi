package macro

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"auto-bgi/control"

	"github.com/go-vgo/robotgo"
)

// Player 抽象 robotgo 操作，便于测试用 mock 验证回放顺序。
type Player interface {
	Move(x, y int)
	MouseDown(button string) error
	MouseUp(button string) error
	Click(button string, double bool)
	Scroll(delta int)
	KeyDown(key string) error
	KeyUp(key string) error
	KeyTap(key string) error
}

// RobotPlayer 是基于 robotgo 的真实桌面输入执行器。
type RobotPlayer struct{}

func (RobotPlayer) Move(x, y int) {
	robotgo.Move(x, y)
}

func (RobotPlayer) MouseDown(button string) error {
	return robotgo.MouseDown(button)
}

func (RobotPlayer) MouseUp(button string) error {
	return robotgo.MouseUp(button)
}

func (RobotPlayer) Click(button string, double bool) {
	robotgo.Click(button, double)
}

func (RobotPlayer) Scroll(delta int) {
	if delta == 0 {
		return
	}
	robotgo.Scroll(0, delta)
}

func (RobotPlayer) KeyDown(key string) error {
	return robotgo.KeyDown(key)
}

func (RobotPlayer) KeyUp(key string) error {
	return robotgo.KeyUp(key)
}

func (RobotPlayer) KeyTap(key string) error {
	return robotgo.KeyTap(key)
}

func playMacro(ctx context.Context, player Player, m Macro, req PlayRequest) error {
	return playMacroWithProgress(ctx, player, m, req, nil)
}

// playMacroWithProgress 按相对时间轴回放宏，并在每个事件完成后回调进度。
func playMacroWithProgress(ctx context.Context, player Player, m Macro, req PlayRequest, progress func(int)) error {
	if player == nil {
		player = RobotPlayer{}
	}
	if err := validateMacro(m); err != nil {
		return err
	}
	speed := req.Speed
	if speed <= 0 {
		speed = 1
	}
	if speed > 5 {
		speed = 5
	}
	scaleCoordinates := true
	if req.ScaleCoordinates != nil {
		scaleCoordinates = *req.ScaleCoordinates
	}
	if title := strings.TrimSpace(req.FocusWindowTitle); title != "" {
		// 聚焦窗口只做最佳努力；SwitchingScreens 内部负责按标题切换。
		control.SwitchingScreens(title)
		time.Sleep(350 * time.Millisecond)
	}
	targetScreen := currentScreenInfo()
	for index, event := range m.Events {
		delay := scaledDelay(event.DelayMs, speed)
		if delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
		if err := playEvent(ctx, player, event, m.Manifest.Screen, targetScreen, scaleCoordinates); err != nil {
			return err
		}
		if progress != nil {
			progress(index + 1)
		}
	}
	return nil
}

// scaledDelay 根据速度倍率计算实际等待时间，最短保留 1ms 防止事件挤成一团。
func scaledDelay(delayMs int64, speed float64) time.Duration {
	if delayMs <= 0 {
		return 0
	}
	scaled := float64(delayMs) / speed
	if scaled < 1 {
		scaled = 1
	}
	return time.Duration(math.Round(scaled)) * time.Millisecond
}

// playEvent 将单个宏事件转换为 Player 调用。
func playEvent(ctx context.Context, player Player, event Event, source ScreenInfo, target ScreenInfo, scaleCoordinates bool) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	x, y := scalePoint(event.X, event.Y, source, target, scaleCoordinates)
	switch event.Type {
	case EventMouseMove:
		player.Move(x, y)
	case EventMouseDown:
		player.Move(x, y)
		return player.MouseDown(normalizeMouseButton(event.Button))
	case EventMouseUp:
		player.Move(x, y)
		return player.MouseUp(normalizeMouseButton(event.Button))
	case EventMouseClick:
		player.Move(x, y)
		button := normalizeMouseButton(event.Button)
		if button == "" {
			button = "left"
		}
		player.Click(button, event.Clicks >= 2)
	case EventMouseWheel:
		delta := event.WheelDelta
		if delta == 0 {
			delta = event.WheelAmount
		}
		player.Scroll(delta)
	case EventKeyDown:
		key := robotKeyName(event)
		if key == "" {
			return errors.New("按键为空")
		}
		return player.KeyDown(key)
	case EventKeyUp:
		key := robotKeyName(event)
		if key == "" {
			return errors.New("按键为空")
		}
		return player.KeyUp(key)
	case EventKeyTap:
		key := robotKeyName(event)
		if key == "" {
			return errors.New("按键为空")
		}
		return player.KeyTap(key)
	default:
		return errors.New("不支持的事件类型")
	}
	return nil
}
