package redblood

import (
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"context"
	"fmt"
	"image"
	"log"
	"path/filepath"
	"sync"

	"time"

	"github.com/go-vgo/robotgo"
	"github.com/kbinani/screenshot"
	"github.com/nfnt/resize"
	"github.com/yalue/onnxruntime_go"
)

const (
	inferInterval = 500 * time.Millisecond
)

type Point struct {
	X int
	Y int
}

// 固定截图区域，直接改这里
var regionPoints = []Point{
	{X: 1764, Y: 912},  // 左上
	{X: 1877, Y: 914},  // 右上
	{X: 1765, Y: 1080}, // 右下
	{X: 1761, Y: 1080}, // 左下
}

var data = map[int]string{
	0: "空能量有cd",
	1: "空能量无cd",
	2: "满能量无cd",
	3: "满能量有cd",
	4: "半能量无cd",
	5: "半能量有cd",
}

type Detector struct {
	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc
	done    chan struct{}

	frame int64

	inputData    []float32
	inputTensor  *onnxruntime_go.Tensor[float32]
	outputTensor *onnxruntime_go.Tensor[float32]
	session      *onnxruntime_go.AdvancedSession
}

var detector *Detector

var (
	qInitMu       sync.Mutex
	qControlMu    sync.Mutex
	initQDetector = InitDetector
	writeQConfig  = config.WriteConfig
)

// InitDetector 初始化函数：程序启动时调用一次
func InitDetector() error {
	qInitMu.Lock()
	defer qInitMu.Unlock()

	if detector != nil {
		return nil
	}

	dllPath, err := filepath.Abs("bin\\onnxruntime.dll")
	if err != nil {
		return fmt.Errorf("获取 DLL 路径失败: %w", err)
	}

	modelPath, err := filepath.Abs(config.Cfg.BetterGIAddress + "\\Assets\\Model\\Common\\q_classify_sim.onnx")
	if err != nil {
		return fmt.Errorf("获取模型路径失败: %w", err)
	}

	onnxruntime_go.SetSharedLibraryPath(dllPath)

	if err := onnxruntime_go.InitializeEnvironment(); err != nil {
		return fmt.Errorf("初始化 ONNX Runtime 失败: %w, DLL路径: %s", err, dllPath)
	}

	fmt.Println("ONNX Runtime 初始化成功")
	fmt.Println("ONNX Runtime 版本:", onnxruntime_go.GetVersion())

	inputData := make([]float32, 1*3*64*64)

	inputShape := onnxruntime_go.NewShape(1, 3, 64, 64)
	inputTensor, err := onnxruntime_go.NewTensor(inputShape, inputData)
	if err != nil {
		return fmt.Errorf("创建输入 Tensor 失败: %w", err)
	}

	outputShape := onnxruntime_go.NewShape(1, 6)
	outputTensor, err := onnxruntime_go.NewEmptyTensor[float32](outputShape)
	if err != nil {
		inputTensor.Destroy()
		return fmt.Errorf("创建输出 Tensor 失败: %w", err)
	}

	session, err := onnxruntime_go.NewAdvancedSession(
		modelPath,
		[]string{"images"},
		[]string{"output0"},
		[]onnxruntime_go.Value{inputTensor},
		[]onnxruntime_go.Value{outputTensor},
		nil,
	)
	if err != nil {
		inputTensor.Destroy()
		outputTensor.Destroy()
		autoLog.Sugar.Errorf("%s", err)
		return fmt.Errorf("创建 Session 失败: %w", err)
	}

	captureRect, err := getRegionRectByFourPoints(regionPoints)
	if err != nil {
		session.Destroy()
		inputTensor.Destroy()
		outputTensor.Destroy()
		return fmt.Errorf("截图区域配置错误: %w", err)
	}

	fmt.Println("当前截图区域:", captureRect)
	fmt.Println("区域宽度:", captureRect.Dx())
	fmt.Println("区域高度:", captureRect.Dy())

	detector = &Detector{
		inputData:    inputData,
		inputTensor:  inputTensor,
		outputTensor: outputTensor,
		session:      session,
	}

	return nil
}

// 启动检测
func startDetect() error {
	if detector == nil {
		return fmt.Errorf("detector 未初始化")
	}

	return detector.Start()
}

// 关闭检测
func stopDetect() {
	if detector == nil {
		return
	}

	detector.Stop()
}

func (d *Detector) Start() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.running {
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())

	d.cancel = cancel
	d.done = make(chan struct{})
	d.running = true

	go d.detectLoop(ctx, d.done)

	fmt.Println("检测已启动")
	return nil
}

func (d *Detector) Stop() {
	d.mu.Lock()

	if !d.running {
		d.mu.Unlock()
		fmt.Println("检测未运行")
		return
	}

	cancel := d.cancel
	done := d.done

	d.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	if done != nil {
		<-done
	}

	fmt.Println("检测已关闭")
}

func (d *Detector) detectLoop(ctx context.Context, done chan struct{}) {
	defer func() {
		d.mu.Lock()
		d.running = false
		d.cancel = nil
		d.done = nil
		d.mu.Unlock()

		close(done)
	}()

	ticker := time.NewTicker(inferInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			if err := d.detectOnce(); err != nil {
				log.Printf("检测失败: %v", err)
			}
		}
	}
}

func (d *Detector) detectOnce() error {
	d.frame++

	img, err := captureCustomRegion()
	if err != nil {
		return fmt.Errorf("截屏失败: %w", err)
	}

	if err := fillInputFromImage(img, d.inputData); err != nil {
		return fmt.Errorf("图片预处理失败: %w", err)
	}

	if err := d.session.Run(); err != nil {
		return fmt.Errorf("推理失败: %w", err)
	}

	outputData := d.outputTensor.GetData()
	if len(outputData) == 0 {
		return fmt.Errorf("模型输出为空")
	}

	maxIndex := 0
	maxValue := outputData[0]

	for i, datum := range outputData {
		if datum > maxValue {
			maxValue = datum
			maxIndex = i
		}
	}

	label := data[maxIndex]
	if label == "" {
		label = "未知"
	}

	fmt.Printf(
		"[%s] 第 %d 帧 => 结果: %s, index=%d, score=%f\n",
		time.Now().Format("15:04:05.000"),
		d.frame,
		label,
		maxIndex,
		maxValue,
	)

	if maxIndex == 2 {
		robotgo.KeyTap("q")
		//Notice.SentText("检测到Q可以了，放大招", "Wechat")
	}

	return nil
}

func (d *Detector) Close() {
	d.Stop()

	d.mu.Lock()
	defer d.mu.Unlock()

	if d.session != nil {
		d.session.Destroy()
		d.session = nil
	}

	if d.inputTensor != nil {
		d.inputTensor.Destroy()
		d.inputTensor = nil
	}

	if d.outputTensor != nil {
		d.outputTensor.Destroy()
		d.outputTensor = nil
	}

	if err := onnxruntime_go.DestroyEnvironment(); err != nil {
		log.Printf("释放 ONNX Runtime 失败: %v", err)
	}
}

// 根据四个点计算截图矩形区域
func getRegionRectByFourPoints(points []Point) (image.Rectangle, error) {
	if len(points) != 4 {
		return image.Rectangle{}, fmt.Errorf("必须传入 4 个点")
	}

	minX := points[0].X
	maxX := points[0].X
	minY := points[0].Y
	maxY := points[0].Y

	for _, p := range points {
		if p.X < minX {
			minX = p.X
		}
		if p.X > maxX {
			maxX = p.X
		}
		if p.Y < minY {
			minY = p.Y
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}

	if maxX <= minX || maxY <= minY {
		return image.Rectangle{}, fmt.Errorf(
			"区域坐标不合法: minX=%d, minY=%d, maxX=%d, maxY=%d",
			minX,
			minY,
			maxX,
			maxY,
		)
	}

	return image.Rect(minX, minY, maxX, maxY), nil
}

// 截取指定区域
func captureCustomRegion() (*image.RGBA, error) {
	rect, err := getRegionRectByFourPoints(regionPoints)
	if err != nil {
		return nil, err
	}

	return screenshot.CaptureRect(rect)
}

// 将截图处理为 [1, 3, 64, 64]
func fillInputFromImage(src image.Image, inputData []float32) error {
	if len(inputData) != 1*3*64*64 {
		return fmt.Errorf("inputData 长度错误，需要 %d，实际 %d", 1*3*64*64, len(inputData))
	}

	resizedImg := resize.Resize(64, 64, src, resize.Bilinear)
	bounds := resizedImg.Bounds()

	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			r, g, b, _ := resizedImg.At(x+bounds.Min.X, y+bounds.Min.Y).RGBA()

			red := float32(r>>8) / 255.0
			green := float32(g>>8) / 255.0
			blue := float32(b>>8) / 255.0

			inputData[0*64*64+y*64+x] = red
			inputData[1*64*64+y*64+x] = green
			inputData[2*64*64+y*64+x] = blue
		}
	}

	return nil
}

// 开启
func StartQ() {
	err := startDetect()
	if err != nil {
		autoLog.Sugar.Errorf("开启Q检测失败")
	}
	autoLog.Sugar.Warnf("开启Q检测")
}

func StopQ() {
	stopDetect()
	autoLog.Sugar.Warnf("停止Q检测")
}

// EnableQDetection 持久化开启 Q 检测功能。
// 这里只初始化检测器，实际检测由下一条战斗开始日志触发。
func EnableQDetection() error {
	qControlMu.Lock()
	defer qControlMu.Unlock()

	if err := initQDetector(); err != nil {
		return fmt.Errorf("初始化Q检测失败: %w", err)
	}

	previous := config.Cfg.Control.IsQScreenshot
	config.Cfg.Control.IsQScreenshot = true
	if err := writeQConfig(); err != nil {
		config.Cfg.Control.IsQScreenshot = previous
		return fmt.Errorf("保存Q检测开关失败: %w", err)
	}

	autoLog.Sugar.Warnf("已启用Q检测，等待战斗日志触发")
	return nil
}

// DisableQDetection 立即停止检测并持久化关闭 Q 检测功能。
func DisableQDetection() error {
	qControlMu.Lock()
	defer qControlMu.Unlock()

	StopQ()
	config.Cfg.Control.IsQScreenshot = false
	if err := writeQConfig(); err != nil {
		return fmt.Errorf("保存Q检测开关失败: %w", err)
	}

	autoLog.Sugar.Warnf("已禁用Q检测")
	return nil
}
