package Ocr

import (
	"auto-bgi/config"
	"errors"
	"fmt"
	goOcr "github.com/getcharzp/go-ocr"
	"github.com/vcaesar/screenshot"
	"image"
	"os"
	"path/filepath"
	"sync"
)

var (
	engineMu sync.Mutex
	engine   *goOcr.PaddleOcrEngine
)

// ROI 表示桌面绝对坐标区域: [x, y, w, h]。
type ROI [4]int

// NewPaddleOcrEngine 初始化全局 OCR 引擎。重复调用是安全的。
func NewPaddleOcrEngine() error {
	engineMu.Lock()
	defer engineMu.Unlock()

	if engine != nil {
		return nil
	}

	// 使用绝对路径加载 ONNX Runtime，避免 Windows 加载到其他目录下的同名 DLL。
	dllPath, err := findRuntimeDLL()
	if err != nil {
		return err
	}
	appDir := filepath.Dir(filepath.Dir(dllPath))

	// 根目录没有 dict.txt 时，从识别模型的 inference.yml 自动导出。
	dictPath, err := ensureDictFile(
		filepath.Join(config.Cfg.BetterGIAddress, "Assets", "Model", "PaddleOCR", "Rec", "V6", "PP-OCRv6_small_rec_infer", "inference.yml"),
		filepath.Join(appDir, "dict.txt"),
	)
	if err != nil {
		return fmt.Errorf("准备 OCR 字典失败: %w", err)
	}

	// 初始化由“文本检测 Det + 文本识别 Rec”组成的 OCR 流水线。
	newEngine, err := goOcr.NewPaddleOcrEngine(goOcr.Config{
		OnnxRuntimeLibPath: dllPath,
		DetModelPath:       filepath.Join(config.Cfg.BetterGIAddress, "Assets", "Model", "PaddleOCR", "Det", "V6", "PP-OCRv6_small_det_infer", "slim.onnx"),
		RecModelPath:       filepath.Join(config.Cfg.BetterGIAddress, "Assets", "Model", "PaddleOCR", "Rec", "V6", "PP-OCRv6_small_rec_infer", "slim.onnx"),
		DictPath:           dictPath,

		RecHeight:          48,    // PP-OCRv6 Rec 模型的固定输入高度。
		RecModelNumClasses: 18710, // 1 个 CTC blank + 18708 个字典字符 + 1 个空格。
		HeatmapThreshold:   0.2,   // Det 热力图中判定为文字区域的最低概率。
	})
	if err != nil {
		return fmt.Errorf("PaddleOCR 初始化失败: %w", err)
	}

	engine = newEngine
	return nil
}

func RunOCR(img image.Image) ([]goOcr.RecResult, error) {
	if img == nil {
		return nil, errors.New("OCR 图像不能为空")
	}

	// 底层检测 session 不保证并发安全，同时持锁可防止识别期间引擎被销毁。
	engineMu.Lock()
	defer engineMu.Unlock()

	if engine == nil {
		return nil, errors.New("PaddleOCR 引擎尚未初始化")
	}

	results, err := engine.RunOCR(img)
	if err != nil {
		return nil, fmt.Errorf("PaddleOCR 识别失败: %w", err)
	}
	return results, nil
}

func RunDesktopOCR(roi ROI) ([]goOcr.RecResult, error) {
	x, y, width, height := roi[0], roi[1], roi[2], roi[3]
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("OCR ROI 宽高必须大于 0: %v", roi)
	}

	img, err := screenshot.CaptureRect(image.Rect(x, y, x+width, y+height))
	if err != nil {
		return nil, fmt.Errorf("桌面截图失败: %w", err)
	}

	results, err := RunOCR(img)
	if err != nil {
		return nil, err
	}

	for i := range results {
		results[i].Box[0] += x
		results[i].Box[1] += y
		results[i].Box[2] += x
		results[i].Box[3] += y
	}
	return results, nil
}

// ClosePaddleOcrEngine 释放 OCR 引擎资源。重复调用是安全的。
func ClosePaddleOcrEngine() {
	engineMu.Lock()
	defer engineMu.Unlock()

	if engine == nil {
		return
	}
	engine.Destroy()
	engine = nil
}

func findRuntimeDLL() (string, error) {
	var candidates []string
	if executable, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(executable), "lib", "onnxruntime.dll"))
	}
	if workingDir, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(workingDir, "lib", "onnxruntime.dll"))
	}

	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() {
			absolutePath, absErr := filepath.Abs(candidate)
			if absErr != nil {
				return "", fmt.Errorf("获取 ONNX Runtime 绝对路径失败: %w", absErr)
			}
			return absolutePath, nil
		}
	}

	return "", fmt.Errorf("未找到 ONNX Runtime DLL，已检查: %v", candidates)
}
