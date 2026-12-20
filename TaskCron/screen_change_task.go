package TaskCron // 实现检查画面变化定时任务。

import (
	"auto-bgi/AbgiBot"
	"auto-bgi/Notice"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"strings"
	"sync"
	"time"
)

const screenChangeBaselinePath = "CronJtLast.png"
const screenChangeBaselineMetaPath = "CronJtLast.json"

type screenChangeBaselineMeta struct {
	Source string `json:"source"` // 记录基准截图来源。
	Width  int    `json:"width"`  // 记录基准截图宽度。
	Height int    `json:"height"` // 记录基准截图高度。
}

type screenChangeTaskConfig struct {
	Commands    []string `json:"commands"`
	Confirm     int      `json:"confirm"`
	Sensitivity string   `json:"sensitivity"`
}

var screenChangeConfirmState = struct {
	sync.Mutex
	counts map[string]int
}{counts: make(map[string]int)}

func parseScreenChangeTaskConfig(data string) screenChangeTaskConfig {
	result := screenChangeTaskConfig{Confirm: 2, Sensitivity: "中"}
	trimmed := strings.TrimSpace(data)
	if strings.HasPrefix(trimmed, "{") {
		if err := json.Unmarshal([]byte(trimmed), &result); err != nil {
			autoLog.Sugar.Warnf("检查画面变化参数 JSON 解析失败，使用默认配置: %v", err)
			result = screenChangeTaskConfig{Confirm: 2, Sensitivity: "中"}
		}
	} else {
		result.Commands = parseScreenChangeCommands(trimmed)
	}
	if result.Confirm < 1 || result.Confirm > 10 {
		result.Confirm = 2
	}
	if result.Sensitivity != "低" && result.Sensitivity != "中" && result.Sensitivity != "高" {
		result.Sensitivity = "中"
	}
	return result
}

func runScreenChangeTask(data string) error {
	options := parseScreenChangeTaskConfig(data)
	baseline, err := loadScreenChangeBaseline()
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("读取画面变化基准失败: %w", err)
	}
	baselineMeta, metaErr := loadScreenChangeBaselineMeta()
	if metaErr != nil && !os.IsNotExist(metaErr) {
		return fmt.Errorf("读取画面变化基准元数据失败: %w", metaErr)
	}
	frames := make([]image.Image, 0, 3)
	sources := make([]string, 0, 3)
	reasons := make([]string, 0, 3)
	for index := 0; index < 3; index++ {
		frame, reason, captureErr := captureScreenChangeFrame()
		if captureErr != nil {
			return fmt.Errorf("第 %d 帧截图失败: %w", index+1, captureErr)
		}
		source := "game"
		if reason != "" {
			source = "screen"
			reasons = append(reasons, reason)
		}
		frames = append(frames, frame)
		sources = append(sources, source)
		if index < 2 {
			time.Sleep(time.Second)
		}
	}
	if len(reasons) > 0 {
		autoLog.Sugar.Infof("检查画面变化-已回退主屏截图：%s", strings.Join(uniqueScreenChangeReasons(reasons), "；"))
	}
	latest := frames[len(frames)-1]
	currentMeta := screenChangeBaselineMeta{Source: sources[0], Width: latest.Bounds().Dx(), Height: latest.Bounds().Dy()}
	for index := range frames {
		bounds := frames[index].Bounds()
		if sources[index] != currentMeta.Source || bounds.Dx() != currentMeta.Width || bounds.Dy() != currentMeta.Height {
			autoLog.Sugar.Infof("检查画面变化-采样期间截图来源变化，本轮跳过")
			return nil
		}
	}
	if baseline == nil {
		if err := saveScreenChangeBaseline(latest, currentMeta); err != nil {
			return fmt.Errorf("保存首次画面变化基准失败: %w", err)
		}
		autoLog.Sugar.Infof("检查画面变化-首次运行，已保存基准截图:%s", screenChangeBaselinePath)
		return nil
	}
	if metaErr != nil || baselineMeta != currentMeta {
		oldSource := "未知"
		if metaErr == nil {
			oldSource = baselineMeta.Source
		}
		if err := saveScreenChangeBaseline(latest, currentMeta); err != nil {
			return fmt.Errorf("重置画面变化基准失败: %w", err)
		}
		resetScreenChangeConfirm(data)
		autoLog.Sugar.Infof("检查画面变化-截图来源变化（%s→%s），已重置基准", oldSource, currentMeta.Source)
		return nil
	}
	result, err := Notice.CompareScreenSequence(baseline, frames, Notice.ScreenChangeOptionsForSensitivity(options.Sensitivity))
	if err != nil {
		return fmt.Errorf("比较画面变化失败: %w", err)
	}
	if err := saveScreenChangeBaseline(latest, currentMeta); err != nil {
		return fmt.Errorf("更新画面变化基准失败: %w", err)
	}
	if result.Changed {
		resetScreenChangeConfirm(data)
		autoLog.Sugar.Infof("检查画面变化-检测到游戏正常变化，%s", result)
		return sendScreenChangeJPEG(latest, "游戏正常")
	}
	count := increaseScreenChangeConfirm(data)
	autoLog.Sugar.Infof("检查画面变化-疑似无变化 %d/%d，%s", count, options.Confirm, result)
	if count < options.Confirm {
		return nil
	}
	resetScreenChangeConfirm(data)
	message := fmt.Sprintf("通知-连续%d次未检测到游戏主体有效变化，请检查是否停滞", options.Confirm)
	Notice.SentText(message, config.Cfg.Notice.Type)
	if err := saveScreenChangeDiagnostic(latest, result); err != nil {
		return fmt.Errorf("保存画面变化诊断图失败: %w", err)
	}
	autoLog.Sugar.Infof("检查画面变化-诊断图已保存:%s", "CronJtDiff.png")
	runScreenChangeCommandsWithConfig(options.Commands)
	return nil
}

func loadScreenChangeBaseline() (image.Image, error) {
	file, err := os.Open(screenChangeBaselinePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	result, _, err := image.Decode(file)
	return result, err
}

func loadScreenChangeBaselineMeta() (screenChangeBaselineMeta, error) {
	var meta screenChangeBaselineMeta
	data, err := os.ReadFile(screenChangeBaselineMetaPath)
	if err != nil {
		return meta, err
	}
	err = json.Unmarshal(data, &meta)
	return meta, err
}

func saveScreenChangeBaseline(frame image.Image, meta screenChangeBaselineMeta) error {
	file, err := os.Create(screenChangeBaselinePath)
	if err != nil {
		return err
	}
	encodeErr := png.Encode(file, frame)
	closeErr := file.Close()
	if encodeErr != nil {
		return encodeErr
	}
	if closeErr != nil {
		return closeErr
	}
	data, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	return os.WriteFile(screenChangeBaselineMetaPath, data, 0644)
}

// uniqueScreenChangeReasons 保留回退原因首次出现的顺序并去重。
func uniqueScreenChangeReasons(reasons []string) []string {
	seen := make(map[string]bool)
	unique := make([]string, 0, len(reasons))
	for _, reason := range reasons {
		if !seen[reason] {
			seen[reason] = true
			unique = append(unique, reason)
		}
	}
	return unique
}

func sendScreenChangeJPEG(frame image.Image, caption string) error {
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, frame, &jpeg.Options{Quality: 85}); err != nil {
		return fmt.Errorf("编码截图失败: %w", err)
	}
	if err := os.WriteFile(screenChangeScreenshotPath, encoded.Bytes(), 0644); err != nil {
		return fmt.Errorf("保存发送截图失败: %w", err)
	}
	defer os.Remove(screenChangeScreenshotPath)
	return Notice.SendImageWithCaption(screenChangeScreenshotPath, caption)
}

func saveScreenChangeDiagnostic(frame image.Image, result Notice.ScreenChangeResult) error {
	output := image.NewRGBA(frame.Bounds())
	draw.Draw(output, output.Bounds(), frame, frame.Bounds().Min, draw.Src)
	for _, block := range result.Blocks {
		if !block.Changed && !block.Masked {
			continue
		}
		colour := color.RGBA{R: 180, G: 180, B: 180, A: 255}
		if block.Changed {
			colour = color.RGBA{R: 255, A: 255}
		}
		if block.Masked {
			colour = color.RGBA{R: 255, G: 210, A: 255}
		}
		drawDiagnosticRect(output, scaleScreenChangeBlock(block.Bounds, output.Bounds()), colour)
	}
	file, err := os.Create("CronJtDiff.png")
	if err != nil {
		return err
	}
	defer file.Close()
	return png.Encode(file, output)
}

// scaleScreenChangeBlock 将算法统一坐标映射回最新截图的实际像素坐标。
func scaleScreenChangeBlock(source, target image.Rectangle) image.Rectangle {
	return image.Rect(
		target.Min.X+source.Min.X*target.Dx()/384,
		target.Min.Y+source.Min.Y*target.Dy()/192,
		target.Min.X+source.Max.X*target.Dx()/384,
		target.Min.Y+source.Max.Y*target.Dy()/192,
	)
}

func drawDiagnosticRect(target *image.RGBA, bounds image.Rectangle, colour color.RGBA) {
	for x := bounds.Min.X; x < bounds.Max.X; x++ {
		target.SetRGBA(x, bounds.Min.Y, colour)
		target.SetRGBA(x, bounds.Max.Y-1, colour)
	}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		target.SetRGBA(bounds.Min.X, y, colour)
		target.SetRGBA(bounds.Max.X-1, y, colour)
	}
}

func increaseScreenChangeConfirm(data string) int {
	screenChangeConfirmState.Lock()
	defer screenChangeConfirmState.Unlock()
	screenChangeConfirmState.counts[data]++
	return screenChangeConfirmState.counts[data]
}

func resetScreenChangeConfirm(data string) {
	screenChangeConfirmState.Lock()
	delete(screenChangeConfirmState.counts, data)
	screenChangeConfirmState.Unlock()
}

func runScreenChangeCommandsWithConfig(commands []string) {
	if len(commands) == 0 {
		return
	}
	go func() {
		for _, command := range commands {
			result := AbgiBot.BotCommand(command)
			message := fmt.Sprintf("定时任务启动：检查画面变化-执行命令[%s]结果: %s", command, result)
			autoLog.Sugar.Info(message)
			Notice.SentText(message, config.Cfg.Notice.Type)
			time.Sleep(screenChangeCommandIntervalSecond * time.Second)
		}
	}()
}

func runScreenChangeCommands(data string) {
	runScreenChangeCommandsWithConfig(parseScreenChangeTaskConfig(data).Commands)
}

func parseScreenChangeCommands(data string) []string {
	var commands []string
	for _, item := range strings.Split(data, "-") {
		if command := strings.TrimSpace(item); command != "" {
			commands = append(commands, command)
		}
	}
	return commands
}
