package redblood

import (
	"auto-bgi/Notice"
	"auto-bgi/abgiImage"
	"auto-bgi/autoLog"
	"auto-bgi/bgipath"
	"auto-bgi/config"
	"auto-bgi/control"
	"auto-bgi/desktopcapture" // 使用物理屏幕像素截取红血与复活检测区域。
	"auto-bgi/tools"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"image"
	_ "image/png"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 红血检测坐标以 BetterGI 校准的1920x1080游戏客户区为基准。
const (
	redBloodReferenceWidth    = 1920
	redBloodReferenceHeight   = 1080
	redBloodReferenceX        = 808
	redBloodProbeLeft         = 803
	redBloodProbeTop          = 1006
	redBloodProbeRight        = 816
	redBloodProbeBottom       = 1015
	redBloodConfirmFrames     = 2
	redBloodPressInterval     = time.Second
	redBloodDetectionInterval = 500 * time.Millisecond
	redBloodLogInterval       = 30 * time.Second

	reviveReferenceLeft     = 1810
	reviveReferenceTop      = 778
	reviveReferenceWidth    = 18
	reviveReferenceHeight   = 19
	reviveIconThreshold     = 0.80
	reviveDetectionInterval = 150 * time.Millisecond
	reviveRetryInterval     = 2 * time.Second
	reviveMissingDuration   = 450 * time.Millisecond
	reviveEpisodeResetAfter = 5 * time.Second
	reviveLogInterval       = 30 * time.Second
	reviveTemplateScale1080 = 1.0
)

//go:embed assets/RevivalUI.png
var reviveIconTemplateData []byte

var (
	checkRedBloodSum   int
	redBloodSumTime    time.Time
	redBloodMu         sync.Mutex
	detectorCancel     context.CancelFunc
	detectorRun        bool
	detectorGeneration uint64
)

var currentRuntimeStatusFunc func() RuntimeStatus

// SetCurrentRuntimeStatusFunc 注入当前运行状态读取函数，避免 redblood 反向依赖 bgiStatus。
func SetCurrentRuntimeStatusFunc(fn func() RuntimeStatus) {
	redBloodMu.Lock()
	defer redBloodMu.Unlock()
	currentRuntimeStatusFunc = fn
}

// Start 开启红血检测。
// 重复调用不会重复启动协程。
func Start() {
	redBloodMu.Lock()
	defer redBloodMu.Unlock()

	config.Cfg.Control.IsRedBlood = true
	ensureDetectorRunningLocked()
}

// Stop 关闭红血检测。
// 当复活检测仍开启时，共享检测协程会继续运行。
func Stop() {
	redBloodMu.Lock()
	config.Cfg.Control.IsRedBlood = false
	cancel := stopDetectorIfIdleLocked()
	redBloodMu.Unlock()

	if cancel != nil {
		cancel()
	}
}

// StartRevive 开启复活图标检测。
// 重复调用不会重复启动协程。
func StartRevive() {
	redBloodMu.Lock()
	defer redBloodMu.Unlock()

	config.Cfg.Control.IsReviveIcon = true
	ensureDetectorRunningLocked()
}

// StopRevive 关闭复活图标检测。
// 当红血检测仍开启时，共享检测协程会继续运行。
func StopRevive() {
	redBloodMu.Lock()
	config.Cfg.Control.IsReviveIcon = false
	cancel := stopDetectorIfIdleLocked()
	redBloodMu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func ensureDetectorRunningLocked() {
	if detectorRun {
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	detectorCancel = cancel
	detectorRun = true
	detectorGeneration++
	generation := detectorGeneration
	redBloodSumTime = time.Now()

	go check(ctx, generation)
}

func stopDetectorIfIdleLocked() context.CancelFunc {
	if config.Cfg.Control.IsRedBlood || config.Cfg.Control.IsReviveIcon || !detectorRun {
		return nil
	}

	cancel := detectorCancel
	detectorCancel = nil
	detectorRun = false
	detectorGeneration++
	return cancel
}

func enabledDetectionModesForGeneration(generation uint64) (redBloodEnabled, reviveEnabled, current bool) {
	redBloodMu.Lock()
	defer redBloodMu.Unlock()
	return config.Cfg.Control.IsRedBlood,
		config.Cfg.Control.IsReviveIcon,
		detectorRun && detectorGeneration == generation
}

func check(ctx context.Context, generation uint64) {
	autoLog.Sugar.Infof("红血/复活检测协程已启动。")
	defer autoLog.Sugar.Infof("红血/复活检测协程已停止。")

	ticker := time.NewTicker(reviveDetectionInterval)
	defer ticker.Stop()

	reviveTemplate, reviveTemplateErr := loadReviveIconTemplate()
	reviveState := newReviveDetectionState()
	quickUseGadgetKey, quickUseGadgetKeyErr := readQuickUseGadgetKey()
	if quickUseGadgetKeyErr != nil {
		autoLog.Sugar.Warnf("读取快捷使用小道具键位失败，复活检测回退使用Z键: %v", quickUseGadgetKeyErr)
	}
	redBloodState := newRedBloodDetectionState()
	redBloodPressState := newRedBloodPressState()
	var reviveNextLog time.Time
	var redBloodNextLog time.Time
	var nextRedBloodCheck time.Time
	processRedBloodPress := func(now time.Time) bool {
		if !redBloodPressState.active || now.Before(redBloodPressState.nextActionAt) {
			return true
		}

		redBloodEnabled, _, current := enabledDetectionModesForGeneration(generation)
		if !current {
			return false
		}
		if !redBloodEnabled {
			redBloodPressState.Reset()
			return true
		}

		if redBloodPressState.needsCheck {
			stillLowHP, err := detectCurrentRedBlood()
			if err != nil {
				if now.After(redBloodNextLog) {
					autoLog.Sugar.Warnf("红血复检失败，停止本轮连续按键: %v", err)
					redBloodNextLog = now.Add(redBloodLogInterval)
				}
				redBloodPressState.Reset()
				return true
			}
			if !stillLowHP {
				autoLog.Sugar.Infof("血条已脱离红血状态，停止本轮连续按键。")
				redBloodPressState.Reset()
				return true
			}
		}

		if err := control.PressKeyWithError(quickUseGadgetKey); err != nil {
			autoLog.Sugar.Errorf("自动按%s键失败: %v", strings.ToUpper(quickUseGadgetKey), err)
			redBloodPressState.Reset()
			return true
		}
		count := NextCount()
		if err := RecordHeal(); err != nil {
			autoLog.Sugar.Errorf("回血统计写入失败: %v", err)
		}
		autoLog.Sugar.Infof("自动按%s键，第%d次", strings.ToUpper(quickUseGadgetKey), count)
		redBloodPressState.remaining--
		redBloodPressState.needsCheck = true
		redBloodPressState.nextActionAt = now.Add(redBloodPressInterval)
		if redBloodPressState.remaining <= 0 {
			redBloodPressState.Reset()
		}
		return true
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		now := time.Now()
		redBloodEnabled, reviveEnabled, current := enabledDetectionModesForGeneration(generation)
		if !current {
			return
		}

		if redBloodEnabled {
			if redBloodPressState.active {
				if !processRedBloodPress(now) {
					return
				}
			} else if !now.Before(nextRedBloodCheck) {
				nextRedBloodCheck = now.Add(redBloodDetectionInterval)
				found, err := detectCurrentRedBlood()
				if err != nil {
					redBloodState.Reset()
					if now.After(redBloodNextLog) {
						//autoLog.Sugar.Warnf("红血检测已暂停: %v", err)
						redBloodNextLog = now.Add(redBloodLogInterval)
					}
				} else if redBloodState.Observe(found) {
					autoLog.Sugar.Infof("检测到红血条。")
					redBloodPressState.Start(config.Cfg.Control.RedBloodCount, now)
					if !processRedBloodPress(now) {
						return
					}
				}
			}
		} else if !redBloodEnabled {
			redBloodState.Reset()
			redBloodPressState.Reset()
		}

		now = time.Now()
		_, reviveEnabled, current = enabledDetectionModesForGeneration(generation)
		if !current {
			return
		}
		if !reviveEnabled {
			reviveState.Reset()
			continue
		}
		if reviveTemplateErr != nil {
			if now.After(reviveNextLog) {
				autoLog.Sugar.Errorf("复活图标内嵌模板加载失败，复活检测已暂停: %v", reviveTemplateErr)
				reviveNextLog = now.Add(reviveLogInterval)
			}
			continue
		}

		clientBounds, err := redBloodDetectionBounds()
		if err != nil {
			if now.After(reviveNextLog) {
				//autoLog.Sugar.Warnf("复活图标检测已暂停: %v", err)
				reviveNextLog = now.Add(reviveLogInterval)
			}
			continue
		}

		result, err := detectReviveIcon(reviveTemplate, clientBounds)
		if err != nil {
			if now.After(reviveNextLog) {
				autoLog.Sugar.Warnf("复活图标检测失败: %v", err)
				reviveNextLog = now.Add(reviveLogInterval)
			}
			continue
		}

		attempt, started, completed := reviveState.Observe(result, now)
		if completed {
			autoLog.Sugar.Infof("复活图标已持续消失，停止本次复活重试。")
		}
		if attempt == 0 {
			continue
		}

		_, reviveEnabled, current = enabledDetectionModesForGeneration(generation)
		if !current {
			return
		}
		if !reviveEnabled {
			reviveState.Reset()
			continue
		}

		pressErr := control.PressKeyWithError(quickUseGadgetKey)
		if started {
			// 通知可能包含网络请求，异步执行可避免阻塞后续复活重试。
			go recordReviveStarted()
		}
		if pressErr != nil {
			autoLog.Sugar.Errorf("复活按%s键失败，第%d次尝试: %v", strings.ToUpper(quickUseGadgetKey), attempt, pressErr)
			continue
		}
		autoLog.Sugar.Infof(
			"确认复活图标，立即按%s键，第%d次尝试，score=%.3f，scale=%.3f，客户区=(%d,%d)-(%d,%d)，位置=(%d,%d)",
			strings.ToUpper(quickUseGadgetKey),
			attempt,
			result.Score,
			result.Scale,
			clientBounds.Min.X,
			clientBounds.Min.Y,
			clientBounds.Max.X,
			clientBounds.Max.Y,
			result.X,
			result.Y,
		)
		if attempt == 3 {
			autoLog.Sugar.Warnf("复活图标连续存在，请检查是否已装备便携营养袋、是否有复活料理或料理仍在冷却。")
		}
	}
}

func currentMapTrackingLine() string {
	return currentRuntimeStatus().Route
}

// recordReviveStarted 记录首次执行复活按键的死亡事件，并发送一次通知。
func recordReviveStarted() {
	if err := RecordDeath(); err != nil {
		autoLog.Sugar.Errorf("复活统计写入失败: %v", err)
		Notice.SentText("检测到角色死亡，但复活统计写入失败:"+err.Error(), config.Cfg.Notice.Type)
		return
	}
	count := NextCount()
	autoLog.Sugar.Infof("确认复活图标，已记录本次死亡，第%d次", count)
	Notice.SentText("检测到角色死亡:"+currentMapTrackingLine(), config.Cfg.Notice.Type)
}

func currentRuntimeStatus() RuntimeStatus {
	redBloodMu.Lock()
	fn := currentRuntimeStatusFunc
	redBloodMu.Unlock()
	if fn == nil {
		return RuntimeStatus{}
	}
	return fn()
}

// NextCount 返回当天红血/补药累计次数，并在跨天时自动归零。
func NextCount() int {
	redBloodMu.Lock()
	defer redBloodMu.Unlock()

	now := time.Now()
	if redBloodSumTime.IsZero() || !tools.IsSameDay(redBloodSumTime, now) {
		checkRedBloodSum = 0
	}
	redBloodSumTime = now
	checkRedBloodSum++
	return checkRedBloodSum
}

func detectCurrentRedBlood() (bool, error) {
	clientBounds, err := redBloodDetectionBounds()
	if err != nil {
		return false, err
	}

	rect, err := redBloodProbeRect(clientBounds)
	if err != nil {
		return false, err
	}

	img, err := desktopcapture.CaptureRect(rect) // 在统一的线程 DPI 上下文中截取物理像素血条区域。
	if err != nil {
		return false, fmt.Errorf("截取血条区域失败: %w", err)
	}
	return detectRedBloodPixels(img), nil
}

func redBloodProbeRect(clientBounds image.Rectangle) (image.Rectangle, error) {
	scale, err := redBloodClientScale(clientBounds)
	if err != nil {
		return image.Rectangle{}, err
	}

	left := clientBounds.Min.X + int(math.Round(redBloodProbeLeft*scale))
	top := clientBounds.Min.Y + int(math.Round(redBloodProbeTop*scale))
	right := clientBounds.Min.X + int(math.Round(redBloodProbeRight*scale))
	bottom := clientBounds.Min.Y + int(math.Round(redBloodProbeBottom*scale))
	rect := image.Rect(left, top, right, bottom).Intersect(clientBounds)
	if rect.Dx() < 2 || rect.Dy() < 2 {
		return image.Rectangle{}, fmt.Errorf("缩放后的血条检测区域过小: %v", rect)
	}
	return rect, nil
}

// redBloodClientScale 校验客户区比例并返回相对1920宽度的缩放比例。
// 复活图标和血条都使用同一套16:9 HUD 坐标，避免窗口比例异常时误截屏。
func redBloodClientScale(clientBounds image.Rectangle) (float64, error) {
	width := clientBounds.Dx()
	height := clientBounds.Dy()
	if width <= 0 || height <= 0 {
		return 0, fmt.Errorf("原神客户区尺寸为空")
	}

	scale := float64(width) / redBloodReferenceWidth
	expectedHeight := float64(redBloodReferenceHeight) * scale
	allowedHeightError := math.Max(2, expectedHeight*0.003)
	if math.Abs(float64(height)-expectedHeight) > allowedHeightError {
		return 0, fmt.Errorf("原神客户区不是受支持的16:9分辨率: %dx%d", width, height)
	}
	return scale, nil
}

func detectRedBloodPixels(img image.Image) bool {
	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	if width <= 0 || height <= 0 {
		return false
	}

	// 红血条是连续的水平色带，按相邻行的重叠红色段判断可排除孤立噪点。
	minimumRun := maxInt(2, int(math.Ceil(float64(width)*0.23)))
	minimumRows := maxInt(2, int(math.Ceil(float64(height)*0.22)))
	anchorRatio := float64(redBloodReferenceX-redBloodProbeLeft) / float64(redBloodProbeRight-redBloodProbeLeft)
	anchorX := bounds.Min.X + int(math.Round(float64(width-1)*anchorRatio))
	consecutiveRows := 0
	sequenceHasReferenceRed := false
	previousStart := -1
	previousEnd := -1

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		rowStart, rowEnd, hasReferenceRed := redRunAroundAnchor(img, y, anchorX)
		if rowEnd-rowStart < minimumRun {
			consecutiveRows = 0
			sequenceHasReferenceRed = false
			previousStart = -1
			previousEnd = -1
			continue
		}

		if previousStart >= 0 && rowStart < previousEnd && rowEnd > previousStart {
			consecutiveRows++
		} else {
			consecutiveRows = 1
			sequenceHasReferenceRed = false
		}
		sequenceHasReferenceRed = sequenceHasReferenceRed || hasReferenceRed
		if consecutiveRows >= minimumRows && sequenceHasReferenceRed {
			return true
		}
		previousStart = rowStart
		previousEnd = rowEnd
	}
	return false
}

func redRunAroundAnchor(img image.Image, y, anchorX int) (start, end int, hasReferenceRed bool) {
	bounds := img.Bounds()
	bestStart := bounds.Min.X
	bestEnd := bounds.Min.X
	bestHasReferenceRed := false
	currentStart := -1

	finishRun := func(runEnd int) {
		if currentStart < 0 || currentStart > anchorX+1 || runEnd < anchorX {
			return
		}

		referenceRed := false
		for x := maxInt(currentStart, anchorX-1); x < minInt(runEnd, anchorX+2); x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if isReferenceRed(uint8(r>>8), uint8(g>>8), uint8(b>>8)) {
				referenceRed = true
				break
			}
		}
		currentLength := runEnd - currentStart
		bestLength := bestEnd - bestStart
		if (referenceRed && !bestHasReferenceRed) ||
			(referenceRed == bestHasReferenceRed && currentLength > bestLength) {
			bestStart = currentStart
			bestEnd = runEnd
			bestHasReferenceRed = referenceRed
		}
	}

	for x := bounds.Min.X; x < bounds.Max.X; x++ {
		r, g, b, _ := img.At(x, y).RGBA()
		if isRed(uint8(r>>8), uint8(g>>8), uint8(b>>8)) {
			if currentStart < 0 {
				currentStart = x
			}
			continue
		}

		finishRun(x)
		currentStart = -1
	}

	finishRun(bounds.Max.X)
	return bestStart, bestEnd, bestHasReferenceRed
}

func maxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}

func isRed(r, g, b uint8) bool {
	return redColorDistanceSquared(r, g, b) <= 40*40 &&
		r >= 215 && absInt(int(g)-int(b)) <= 24
}

func isReferenceRed(r, g, b uint8) bool {
	return redColorDistanceSquared(r, g, b) <= 24*24
}

func redColorDistanceSquared(r, g, b uint8) int {
	redDistance := int(r) - 255
	greenDistance := int(g) - 90
	blueDistance := int(b) - 90
	return redDistance*redDistance + greenDistance*greenDistance + blueDistance*blueDistance
}

func loadReviveIconTemplate() (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(reviveIconTemplateData))
	if err != nil {
		return nil, err
	}
	return img, nil
}

// readQuickUseGadgetKey 从 BetterGI 配置读取快捷使用小道具键，并转换为 robotgo 键名。
// BetterGI 当前把键位保存为 Windows 虚拟键码；配置缺失或无法解析时回退到默认 Z 键。
func readQuickUseGadgetKey() (string, error) {
	const fallback = "z"
	configPath, pathErr := bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "Config.json")
	if pathErr != nil {
		return fallback, pathErr
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		return fallback, err
	}

	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return fallback, fmt.Errorf("解析BetterGI配置失败: %w", err)
	}
	bindingsRaw, ok := jsonMapValue(root, "keyBindingsConfig")
	if !ok {
		return fallback, fmt.Errorf("配置中没有keyBindingsConfig")
	}
	var bindings map[string]json.RawMessage
	if err := json.Unmarshal(bindingsRaw, &bindings); err != nil {
		return fallback, fmt.Errorf("解析keyBindingsConfig失败: %w", err)
	}
	keyRaw, ok := jsonMapValue(bindings, "quickUseGadget")
	if !ok {
		return fallback, fmt.Errorf("配置中没有quickUseGadget")
	}
	key, err := quickUseGadgetRobotKey(keyRaw)
	if err != nil {
		return fallback, err
	}
	return key, nil
}

// jsonMapValue 按不区分大小写的方式读取 JSON 对象字段，兼容不同 BetterGI 版本的属性命名。
func jsonMapValue(values map[string]json.RawMessage, name string) (json.RawMessage, bool) {
	for key, value := range values {
		if strings.EqualFold(key, name) {
			return value, true
		}
	}
	return nil, false
}

// quickUseGadgetRobotKey 将 BetterGI 的虚拟键码或键名转换成 robotgo 可接受的键名。
func quickUseGadgetRobotKey(raw json.RawMessage) (string, error) {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		text = strings.TrimSpace(text)
		if text == "" {
			return "", fmt.Errorf("quickUseGadget键值为空")
		}
		if code, err := strconv.ParseInt(text, 0, 64); err == nil {
			return virtualKeyToRobotKey(code)
		}
		return namedKeyToRobotKey(text)
	}

	var number json.Number
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&number); err != nil {
		return "", fmt.Errorf("quickUseGadget键值格式错误: %w", err)
	}
	code, err := strconv.ParseInt(string(number), 10, 64)
	if err != nil {
		return "", fmt.Errorf("quickUseGadget虚拟键码错误: %w", err)
	}
	return virtualKeyToRobotKey(code)
}

// virtualKeyToRobotKey 只映射键盘按键，鼠标和未知键回退由上层处理。
func virtualKeyToRobotKey(code int64) (string, error) {
	switch {
	case code >= 0x41 && code <= 0x5A:
		return strings.ToLower(string(rune(code))), nil
	case code >= 0x30 && code <= 0x39:
		return string(rune(code)), nil
	case code >= 0x60 && code <= 0x69:
		return fmt.Sprintf("num%d", code-0x60), nil
	case code >= 0x70 && code <= 0x7B:
		return fmt.Sprintf("f%d", code-0x6F), nil
	}
	known := map[int64]string{
		0x08: "backspace",
		0x09: "tab",
		0x0D: "enter",
		0x0E: "num_enter",
		0x1B: "esc",
		0x14: "capslock",
		0x20: "space",
		0x21: "pageup",
		0x22: "pagedown",
		0x23: "end",
		0x24: "home",
		0x25: "left",
		0x26: "up",
		0x27: "right",
		0x28: "down",
		0x2C: "printscreen",
		0x2D: "insert",
		0x2E: "delete",
		0x5B: "lcmd",
		0x5C: "rcmd",
		0x5D: "menu",
		0x6A: "num*",
		0x6B: "num+",
		0x6D: "num-",
		0x6E: "num.",
		0x6F: "num/",
		0x90: "num_lock",
		0xA0: "lshift",
		0xA1: "rshift",
		0xA2: "lctrl",
		0xA3: "rctrl",
		0xA4: "lalt",
		0xA5: "ralt",
		0xBA: ";",
		0xBB: "=",
		0xBC: ",",
		0xBD: "-",
		0xBE: ".",
		0xBF: "/",
		0xC0: "`",
		0xDB: "[",
		0xDC: "\\",
		0xDD: "]",
		0xDE: "'",
		0xE2: "\\",
	}
	if key, ok := known[code]; ok {
		return key, nil
	}
	return "", fmt.Errorf("不支持的quickUseGadget虚拟键码: %d", code)
}

// namedKeyToRobotKey 兼容 BetterGI 导出的枚举名称和常见键名。
func namedKeyToRobotKey(name string) (string, error) {
	name = strings.TrimSpace(name)
	if strings.Contains(name, ".") {
		name = name[strings.LastIndexByte(name, '.')+1:]
	}
	if len(name) == 1 {
		if (name[0] >= 'A' && name[0] <= 'Z') || (name[0] >= 'a' && name[0] <= 'z') {
			return strings.ToLower(name), nil
		}
		if name[0] >= '0' && name[0] <= '9' {
			return name, nil
		}
	}
	normalized := strings.ToLower(name)
	if len(normalized) == 2 && normalized[0] == 'd' && normalized[1] >= '0' && normalized[1] <= '9' {
		return normalized[1:], nil
	}
	if strings.HasPrefix(normalized, "f") {
		if functionNumber, err := strconv.Atoi(strings.TrimPrefix(normalized, "f")); err == nil && functionNumber >= 1 && functionNumber <= 12 {
			return fmt.Sprintf("f%d", functionNumber), nil
		}
	}
	if strings.HasPrefix(normalized, "numpad") && len(normalized) == len("numpad0") {
		digit := normalized[len(normalized)-1]
		if digit >= '0' && digit <= '9' {
			return "num" + string(digit), nil
		}
	}
	known := map[string]string{
		"escape": "esc", "esc": "esc", "enter": "enter", "return": "enter",
		"backspace": "backspace", "back": "backspace", "space": "space", "tab": "tab",
		"left": "left", "up": "up", "right": "right", "down": "down",
		"printscreen": "printscreen", "insert": "insert", "delete": "delete",
		"home": "home", "end": "end", "pageup": "pageup", "pagedown": "pagedown",
		"capslock": "capslock", "leftshift": "lshift", "rightshift": "rshift",
		"leftctrl": "lctrl", "rightctrl": "rctrl", "leftalt": "lalt", "rightalt": "ralt",
		"leftwin": "lcmd", "rightwin": "rcmd", "apps": "menu", "numlock": "num_lock",
		"decimal": "num.", "divide": "num/", "multiply": "num*", "subtract": "num-",
		"add": "num+", "numenter": "num_enter", "apostrophe": "'", "comma": ",",
		"minus": "-", "equal": "=", "period": ".", "slash": "/", "backslash": "\\",
		"semicolon": ";", "leftsquarebracket": "[", "rightsquarebracket": "]", "tilde": "`",
	}
	if key, ok := known[normalized]; ok {
		return key, nil
	}
	return "", fmt.Errorf("不支持的quickUseGadget键名: %s", name)
}

func detectReviveIcon(template image.Image, clientBounds image.Rectangle) (abgiImage.TemplateMatchResult, error) {
	region, err := reviveIconRegion(clientBounds)
	if err != nil {
		return abgiImage.TemplateMatchResult{}, err
	}

	img, err := desktopcapture.CaptureRect(region) // 在统一的线程 DPI 上下文中截取物理像素复活图标区域。
	if err != nil {
		return abgiImage.TemplateMatchResult{}, err
	}

	result, err := abgiImage.DetectReviveIcon(img, template, abgiImage.TemplateMatchOptions{
		Threshold: reviveIconThreshold,
		Region:    img.Bounds(),
		Scales:    reviveIconScales(clientBounds),
	})
	if err != nil {
		return result, err
	}

	result.X += region.Min.X
	result.Y += region.Min.Y
	return result, nil
}

func reviveIconScales(bounds image.Rectangle) []float64 {
	// 内嵌模板来自 BetterGI 的 1920x1080 资源，按客户区宽度等比缩放。
	scale, err := redBloodClientScale(bounds)
	if err != nil {
		return []float64{reviveTemplateScale1080}
	}
	expected := reviveTemplateScale1080 * scale
	if expected < 0.5 {
		expected = 0.5
	}
	if expected > 2.0 {
		expected = 2.0
	}
	return []float64{maxFloat(0.5, expected*0.95), expected, minFloat(2.0, expected*1.05)}
}

func reviveIconRegion(bounds image.Rectangle) (image.Rectangle, error) {
	scale, err := redBloodClientScale(bounds)
	if err != nil {
		return image.Rectangle{}, err
	}
	left := bounds.Min.X + int(math.Round(float64(reviveReferenceLeft)*scale))
	top := bounds.Min.Y + int(math.Round(float64(reviveReferenceTop)*scale))
	right := left + int(math.Round(float64(reviveReferenceWidth)*scale))
	bottom := top + int(math.Round(float64(reviveReferenceHeight)*scale))
	region := image.Rect(left, top, right, bottom).Intersect(bounds)
	if region.Empty() || region.Dx() < 2 || region.Dy() < 2 {
		return image.Rectangle{}, fmt.Errorf("缩放后的复活图标搜索区域过小: %v", region)
	}
	return region, nil
}

func maxFloat(left, right float64) float64 {
	if left > right {
		return left
	}
	return right
}

func minFloat(left, right float64) float64 {
	if left < right {
		return left
	}
	return right
}

type redBloodDetectionState struct {
	foundFrames int
}

type redBloodPressState struct {
	active       bool
	remaining    int
	needsCheck   bool
	nextActionAt time.Time
}

func newRedBloodPressState() *redBloodPressState {
	return &redBloodPressState{}
}

func (s *redBloodPressState) Start(count int, now time.Time) {
	s.Reset()
	if count <= 0 {
		return
	}
	s.active = true
	s.remaining = count
	s.nextActionAt = now
}

func (s *redBloodPressState) Reset() {
	*s = redBloodPressState{}
}

func newRedBloodDetectionState() *redBloodDetectionState {
	return &redBloodDetectionState{}
}

// Observe 只在连续多帧都识别为红血时确认，避免瞬时画面噪点触发按键。
func (s *redBloodDetectionState) Observe(found bool) bool {
	if !found {
		s.Reset()
		return false
	}

	s.foundFrames++
	if s.foundFrames < redBloodConfirmFrames {
		return false
	}
	s.Reset()
	return true
}

func (s *redBloodDetectionState) Reset() {
	s.foundFrames = 0
}

type reviveDetectionState struct {
	active             bool
	attempts           int
	missingSince       time.Time
	lastPressAt        time.Time
	completionReported bool
}

func newReviveDetectionState() *reviveDetectionState {
	return &reviveDetectionState{}
}

func (s *reviveDetectionState) Reset() {
	*s = reviveDetectionState{}
}

func (s *reviveDetectionState) resetEpisode() {
	lastPressAt := s.lastPressAt
	*s = reviveDetectionState{lastPressAt: lastPressAt}
}

// Observe 在图标持续存在时立即触发首次按键，并按固定间隔持续安排重试。
// started 表示本次事件第一次实际按键，completed 表示图标稳定消失并停止本次重试。
func (s *reviveDetectionState) Observe(result abgiImage.TemplateMatchResult, now time.Time) (attempt int, started bool, completed bool) {
	if !result.Found {
		if !s.active {
			return 0, false, false
		}
		if s.missingSince.IsZero() {
			s.missingSince = now
		}
		if now.Sub(s.missingSince) < reviveMissingDuration {
			return 0, false, false
		}
		if !s.completionReported && s.attempts > 0 {
			s.completionReported = true
			return 0, false, true
		}
		if now.Sub(s.missingSince) >= reviveEpisodeResetAfter {
			s.resetEpisode()
		}
		return 0, false, false
	}

	s.missingSince = time.Time{}
	if !s.active {
		s.active = true
		s.attempts = 0
	}
	if !s.lastPressAt.IsZero() && now.Sub(s.lastPressAt) < reviveRetryInterval {
		return 0, false, false
	}
	started = s.attempts == 0
	s.attempts++
	s.lastPressAt = now
	return s.attempts, started, false
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
