package Notice // 提供游戏主体结构变化检测功能。

import (
	"fmt"          // 格式化错误和检测指标。
	"image"        // 处理图片和诊断块坐标。
	_ "image/jpeg" // 注册 JPEG 图片解码器。
	_ "image/png"  // 注册 PNG 图片解码器。
	"math"         // 计算局部纹理和归一化结构相关性。
	"os"           // 读取待比较的截图文件。

	"golang.org/x/image/draw" // 使用双线性插值统一截图检测尺寸。
)

const (
	screenStructureWidth            = 384
	screenStructureHeight           = 192
	screenStructureBlurRadius       = 5
	screenSubjectLeft               = 96
	screenSubjectRight              = 288
	screenSubjectTop                = 32
	screenSubjectBottom             = 160
	screenCoreLeft                  = 128
	screenCoreRight                 = 256
	screenCoreTop                   = 64
	screenCoreBottom                = 128
	screenLogRight                  = 160
	screenLogTop                    = 128
	screenStructureBlockSize        = 32
	screenStructureMaxShift         = 3
	screenStructureMinStd           = 2.0
	screenStructureVarianceEpsilon  = 1e-9
	screenStructureMinChangedBlocks = 3
)

// ScreenChangeSensitivity 控制画面变化判定的灵敏度。
type ScreenChangeSensitivity string

const (
	ScreenChangeSensitivityLow    ScreenChangeSensitivity = "低"
	ScreenChangeSensitivityMedium ScreenChangeSensitivity = "中"
	ScreenChangeSensitivityHigh   ScreenChangeSensitivity = "高"
)

// ScreenChangeOptions 保存画面比较阈值。
type ScreenChangeOptions struct {
	SimilarityThreshold float64
	ChangedRatio        float64
	CoreChangedRatio    float64
}

// DefaultScreenChangeOptions 返回当前默认的中等灵敏度参数。
func DefaultScreenChangeOptions() ScreenChangeOptions {
	return ScreenChangeOptions{SimilarityThreshold: 0.65, ChangedRatio: 0.35, CoreChangedRatio: 0.50}
}

// ScreenChangeOptionsForSensitivity 根据用户选择生成比较参数。
func ScreenChangeOptionsForSensitivity(sensitivity string) ScreenChangeOptions {
	switch ScreenChangeSensitivity(sensitivity) {
	case ScreenChangeSensitivityLow:
		return ScreenChangeOptions{SimilarityThreshold: 0.55, ChangedRatio: 0.45, CoreChangedRatio: 0.60}
	case ScreenChangeSensitivityHigh:
		return ScreenChangeOptions{SimilarityThreshold: 0.75, ChangedRatio: 0.25, CoreChangedRatio: 0.40}
	default:
		return DefaultScreenChangeOptions()
	}
}

// ScreenChangeBlock 描述一个主体块，供诊断图标记和日志诊断使用。
type ScreenChangeBlock struct {
	Bounds     image.Rectangle
	Similarity float64
	Changed    bool
	Masked     bool
	Core       bool
}

// ScreenChangeResult 描述中央游戏主体的结构变化。
type ScreenChangeResult struct {
	Changed                 bool
	SizeChanged             bool
	MeanStructureSimilarity float64
	ChangedBlockRatio       float64
	ComparedBlocks          int
	ChangedBlocks           int
	CoreChangedBlockRatio   float64
	CoreComparedBlocks      int
	CoreChangedBlocks       int
	Blocks                  []ScreenChangeBlock
}

// String 返回适合通知和定时任务日志的中文主体检测指标。
func (result ScreenChangeResult) String() string {
	return fmt.Sprintf("有效主体变化=%t，平均结构相似度=%.3f，主体变化块=%.2f%%（%d/%d），核心变化块=%.2f%%（%d/%d），截图尺寸变化=%t", result.Changed, result.MeanStructureSimilarity, result.ChangedBlockRatio*100, result.ChangedBlocks, result.ComparedBlocks, result.CoreChangedBlockRatio*100, result.CoreChangedBlocks, result.CoreComparedBlocks, result.SizeChanged)
}

// CompareSimilarity 保留历史文件比较入口，使用默认中等灵敏度参数。
func CompareSimilarity(path1, path2 string) (ScreenChangeResult, error) {
	first, err := decodeScreenImage(path1)
	if err != nil {
		return ScreenChangeResult{}, err
	}
	second, err := decodeScreenImage(path2)
	if err != nil {
		return ScreenChangeResult{}, err
	}
	return CompareScreenImagesWithOptions(first, second, DefaultScreenChangeOptions())
}

// CompareScreenImagesWithOptions 比较内存中的两张图片并返回每个块的诊断信息。
func CompareScreenImagesWithOptions(first, second image.Image, options ScreenChangeOptions) (ScreenChangeResult, error) {
	return compareScreenImagesMasked(first, second, options, nil)
}

// CompareScreenSequence 比较基准帧和连续采样帧，并自动屏蔽局部动画块。
func CompareScreenSequence(baseline image.Image, frames []image.Image, options ScreenChangeOptions) (ScreenChangeResult, error) {
	if baseline == nil || len(frames) == 0 {
		return ScreenChangeResult{}, fmt.Errorf("基准帧和采样帧不能为空")
	}
	for _, frame := range frames {
		if frame == nil || frame.Bounds().Empty() {
			return ScreenChangeResult{}, fmt.Errorf("采样帧不能为空且尺寸必须大于零")
		}
	}
	if len(frames) == 1 {
		return CompareScreenImagesWithOptions(baseline, frames[0], options)
	}
	var masked = make(map[image.Point]bool)
	for index := 1; index < len(frames); index++ {
		motion, err := compareScreenImagesMasked(frames[index-1], frames[index], options, nil)
		if err != nil {
			return ScreenChangeResult{}, err
		}
		if motion.Changed {
			result, err := CompareScreenImagesWithOptions(baseline, frames[len(frames)-1], options)
			if err == nil {
				result.Changed = true
			}
			return result, err
		}
		for _, block := range motion.Blocks {
			if block.Changed {
				masked[block.Bounds.Min] = true
			}
		}
	}
	return compareScreenImagesMasked(baseline, frames[len(frames)-1], options, masked)
}

func decodeScreenImage(path string) (image.Image, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("读取截图 %q 失败: %w", path, err)
	}
	defer file.Close()
	decoded, _, err := image.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("解码截图 %q 失败: %w", path, err)
	}
	return decoded, nil
}

func compareScreenImagesMasked(first, second image.Image, options ScreenChangeOptions, masked map[image.Point]bool) (ScreenChangeResult, error) {
	if first == nil || second == nil {
		return ScreenChangeResult{}, fmt.Errorf("截图不能为空")
	}
	firstBounds, secondBounds := first.Bounds(), second.Bounds()
	if firstBounds.Empty() || secondBounds.Empty() {
		return ScreenChangeResult{}, fmt.Errorf("截图尺寸必须大于零")
	}
	if options.SimilarityThreshold == 0 {
		options = DefaultScreenChangeOptions()
	}
	result := ScreenChangeResult{MeanStructureSimilarity: 1, SizeChanged: firstBounds.Size() != secondBounds.Size()}
	firstStructure, secondStructure := screenStructurePixels(first), screenStructurePixels(second)
	similaritySum := 0.0
	for top := screenSubjectTop; top < screenSubjectBottom; top += screenStructureBlockSize {
		for left := screenSubjectLeft; left < screenSubjectRight; left += screenStructureBlockSize {
			if left < screenLogRight && top >= screenLogTop {
				continue
			}
			point := image.Pt(left, top)
			isMasked := masked != nil && masked[point]
			similarity, active := screenBlockSimilarity(firstStructure, secondStructure, left, top)
			block := ScreenChangeBlock{Bounds: image.Rect(left, top, left+screenStructureBlockSize, top+screenStructureBlockSize), Similarity: similarity, Masked: isMasked, Core: left >= screenCoreLeft && left < screenCoreRight && top >= screenCoreTop && top < screenCoreBottom}
			if !active {
				result.Blocks = append(result.Blocks, block)
				continue
			}
			block.Changed = similarity < options.SimilarityThreshold
			result.Blocks = append(result.Blocks, block)
			if isMasked {
				continue
			}
			result.ComparedBlocks++
			similaritySum += similarity
			if block.Changed {
				result.ChangedBlocks++
			}
			if block.Core {
				result.CoreComparedBlocks++
				if block.Changed {
					result.CoreChangedBlocks++
				}
			}
		}
	}
	if result.ComparedBlocks > 0 {
		result.MeanStructureSimilarity = similaritySum / float64(result.ComparedBlocks)
		result.ChangedBlockRatio = float64(result.ChangedBlocks) / float64(result.ComparedBlocks)
		result.Changed = result.ChangedBlocks >= screenStructureMinChangedBlocks && result.ChangedBlockRatio >= options.ChangedRatio
	}
	if result.CoreComparedBlocks > 0 {
		result.CoreChangedBlockRatio = float64(result.CoreChangedBlocks) / float64(result.CoreComparedBlocks)
		result.Changed = result.Changed || (result.CoreChangedBlocks >= screenStructureMinChangedBlocks && result.CoreChangedBlockRatio >= options.CoreChangedRatio)
	}
	return result, nil
}

func resizeScreenImage(source image.Image) *image.RGBA {
	resized := image.NewRGBA(image.Rect(0, 0, screenStructureWidth, screenStructureHeight))
	draw.BiLinear.Scale(resized, resized.Bounds(), source, source.Bounds(), draw.Src, nil)
	return resized
}

func screenStructurePixels(source image.Image) []float64 {
	pixels := resizeScreenImage(source)
	gray := make([]float64, screenStructureWidth*screenStructureHeight)
	prefixWidth := screenStructureWidth + 1
	prefix := make([]float64, prefixWidth*(screenStructureHeight+1))
	for y := 0; y < screenStructureHeight; y++ {
		rowSum := 0.0
		for x := 0; x < screenStructureWidth; x++ {
			offset := y*pixels.Stride + x*4
			value := 0.299*float64(pixels.Pix[offset]) + 0.587*float64(pixels.Pix[offset+1]) + 0.114*float64(pixels.Pix[offset+2])
			gray[y*screenStructureWidth+x] = value
			rowSum += value
			prefix[(y+1)*prefixWidth+x+1] = prefix[y*prefixWidth+x+1] + rowSum
		}
	}
	structure := make([]float64, len(gray))
	for y := 0; y < screenStructureHeight; y++ {
		top, bottom := max(0, y-screenStructureBlurRadius), min(screenStructureHeight, y+screenStructureBlurRadius+1)
		for x := 0; x < screenStructureWidth; x++ {
			left, right := max(0, x-screenStructureBlurRadius), min(screenStructureWidth, x+screenStructureBlurRadius+1)
			sum := prefix[bottom*prefixWidth+right] - prefix[top*prefixWidth+right] - prefix[bottom*prefixWidth+left] + prefix[top*prefixWidth+left]
			structure[y*screenStructureWidth+x] = gray[y*screenStructureWidth+x] - sum/float64((bottom-top)*(right-left))
		}
	}
	return structure
}

func screenBlockSimilarity(first, second []float64, left, top int) (float64, bool) {
	bestSimilarity, bestActive := -2.0, false
	for shiftY := -screenStructureMaxShift; shiftY <= screenStructureMaxShift; shiftY++ {
		for shiftX := -screenStructureMaxShift; shiftX <= screenStructureMaxShift; shiftX++ {
			similarity, firstStd, secondStd := screenBlockCorrelation(first, second, left, top, shiftX, shiftY)
			active := firstStd >= screenStructureMinStd || secondStd >= screenStructureMinStd
			if !active {
				similarity = 1
			}
			if similarity > bestSimilarity {
				bestSimilarity, bestActive = similarity, active
			}
		}
	}
	return bestSimilarity, bestActive
}

func screenBlockCorrelation(first, second []float64, left, top, shiftX, shiftY int) (float64, float64, float64) {
	firstSum, secondSum, firstSquared, secondSquared, productSum := 0.0, 0.0, 0.0, 0.0, 0.0
	for y := top; y < top+screenStructureBlockSize; y++ {
		for x := left; x < left+screenStructureBlockSize; x++ {
			firstValue, secondValue := first[y*screenStructureWidth+x], second[(y+shiftY)*screenStructureWidth+x+shiftX]
			firstSum, secondSum = firstSum+firstValue, secondSum+secondValue
			firstSquared, secondSquared = firstSquared+firstValue*firstValue, secondSquared+secondValue*secondValue
			productSum += firstValue * secondValue
		}
	}
	pixelCount := float64(screenStructureBlockSize * screenStructureBlockSize)
	firstVariance := max(0, firstSquared-firstSum*firstSum/pixelCount)
	secondVariance := max(0, secondSquared-secondSum*secondSum/pixelCount)
	firstStd, secondStd := math.Sqrt(firstVariance/pixelCount), math.Sqrt(secondVariance/pixelCount)
	if firstVariance <= screenStructureVarianceEpsilon || secondVariance <= screenStructureVarianceEpsilon {
		return 0, firstStd, secondStd
	}
	similarity := (productSum - firstSum*secondSum/pixelCount) / math.Sqrt(firstVariance*secondVariance)
	return max(-1, min(1, similarity)), firstStd, secondStd
}
