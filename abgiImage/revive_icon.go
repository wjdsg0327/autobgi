package abgiImage

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"

	xdraw "golang.org/x/image/draw"
)

const (
	defaultReviveThreshold = 0.80
	defaultAlphaThreshold  = 10
)

var defaultReviveScales = []float64{0.75, 0.80, 0.85, 0.90, 0.95, 1.00, 1.05, 1.10, 1.15, 1.20}

type TemplateMatchOptions struct {
	// Threshold 是判定存在图标的最低相似度，模板较干净时可用 0.80~0.88。
	Threshold float64
	// Region 是截图中的搜索区域；为空时默认搜索右下角区域。
	Region image.Rectangle
	// Scales 用于兼容分辨率缩放；为空时只按 1.0 倍匹配。
	Scales []float64
	// AlphaThreshold 用于透明模板图，alpha 小于等于该值的像素会被忽略。
	AlphaThreshold uint8
}

type TemplateMatchResult struct {
	Found     bool    `json:"found"`
	Score     float64 `json:"score"`
	X         int     `json:"x"`
	Y         int     `json:"y"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	Scale     float64 `json:"scale"`
	Threshold float64 `json:"threshold"`
}

// DetectReviveIconFromFiles 检测截图右下角是否出现复活图标。
// screenPath 传当前截图，templatePath 传裁剪好的复活图标模板。
func DetectReviveIconFromFiles(screenPath, templatePath string) (TemplateMatchResult, error) {
	return DetectReviveIconFromFilesWithOptions(screenPath, templatePath, TemplateMatchOptions{})
}

// DetectReviveIconFromFilesWithOptions 检测截图中是否出现复活图标，并允许调用方指定 ROI、阈值和缩放范围。
func DetectReviveIconFromFilesWithOptions(screenPath, templatePath string, opts TemplateMatchOptions) (TemplateMatchResult, error) {
	screen, err := decodeImageFile(screenPath)
	if err != nil {
		return TemplateMatchResult{}, fmt.Errorf("读取截图失败: %w", err)
	}
	template, err := decodeImageFile(templatePath)
	if err != nil {
		return TemplateMatchResult{}, fmt.Errorf("读取复活图标模板失败: %w", err)
	}
	return DetectReviveIcon(screen, template, opts)
}

// DetectReviveIcon 使用默认右下角 ROI 和多尺度匹配检测复活图标。
func DetectReviveIcon(screen image.Image, template image.Image, opts TemplateMatchOptions) (TemplateMatchResult, error) {
	if opts.Threshold <= 0 {
		opts.Threshold = defaultReviveThreshold
	}
	if len(opts.Scales) == 0 {
		opts.Scales = defaultReviveScales
	}
	if opts.AlphaThreshold == 0 {
		opts.AlphaThreshold = defaultAlphaThreshold
	}
	if opts.Region.Empty() {
		opts.Region = defaultBottomRightRegion(screen.Bounds())
	}
	return MatchTemplate(screen, template, opts)
}

// MatchTemplate 在指定区域内做归一化模板匹配，返回最高分位置。
func MatchTemplate(screen image.Image, template image.Image, opts TemplateMatchOptions) (TemplateMatchResult, error) {
	if screen == nil {
		return TemplateMatchResult{}, fmt.Errorf("截图为空")
	}
	if template == nil {
		return TemplateMatchResult{}, fmt.Errorf("模板为空")
	}
	if opts.Threshold <= 0 {
		opts.Threshold = defaultReviveThreshold
	}
	if len(opts.Scales) == 0 {
		opts.Scales = []float64{1}
	}
	if opts.AlphaThreshold == 0 {
		opts.AlphaThreshold = defaultAlphaThreshold
	}

	screenBounds := screen.Bounds()
	region := opts.Region.Intersect(screenBounds)
	if region.Empty() {
		return TemplateMatchResult{}, fmt.Errorf("搜索区域为空")
	}

	searchImage := newRGBImage(screen, region)
	best := TemplateMatchResult{Score: math.Inf(-1), Threshold: opts.Threshold}
	hasCandidate := false

	for _, scale := range opts.Scales {
		if scale <= 0 {
			continue
		}
		scaled := resizeImage(template, scale)
		tpl, err := newTemplateData(scaled, opts.AlphaThreshold)
		if err != nil {
			return TemplateMatchResult{}, err
		}
		if tpl.width > searchImage.width || tpl.height > searchImage.height {
			continue
		}
		hasCandidate = true

		score, x, y := matchPreparedTemplate(searchImage, tpl)
		if score > best.Score {
			best.Score = score
			best.X = region.Min.X + x
			best.Y = region.Min.Y + y
			best.Width = tpl.width
			best.Height = tpl.height
			best.Scale = scale
		}
	}

	if !hasCandidate {
		return TemplateMatchResult{}, fmt.Errorf("模板尺寸大于搜索区域")
	}
	best.Found = best.Score >= best.Threshold
	return best, nil
}

func decodeImageFile(path string) (image.Image, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	img, _, err := image.Decode(file)
	return img, err
}

func defaultBottomRightRegion(bounds image.Rectangle) image.Rectangle {
	width := bounds.Dx()
	height := bounds.Dy()
	left := bounds.Min.X + int(float64(width)*0.78)
	top := bounds.Min.Y + int(float64(height)*0.58)
	return image.Rect(left, top, bounds.Max.X, bounds.Max.Y)
}

func resizeImage(src image.Image, scale float64) image.Image {
	srcBounds := src.Bounds()
	width := int(math.Round(float64(srcBounds.Dx()) * scale))
	height := int(math.Round(float64(srcBounds.Dy()) * scale))
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	if width == srcBounds.Dx() && height == srcBounds.Dy() {
		return src
	}

	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, srcBounds, xdraw.Over, nil)
	return dst
}

type rgbImage struct {
	width  int
	height int
	r      []float64
	g      []float64
	b      []float64
}

func newRGBImage(src image.Image, rect image.Rectangle) rgbImage {
	width := rect.Dx()
	height := rect.Dy()
	img := rgbImage{
		width:  width,
		height: height,
		r:      make([]float64, width*height),
		g:      make([]float64, width*height),
		b:      make([]float64, width*height),
	}

	i := 0
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			r, g, b, _ := src.At(x, y).RGBA()
			img.r[i] = float64(r >> 8)
			img.g[i] = float64(g >> 8)
			img.b[i] = float64(b >> 8)
			i++
		}
	}
	return img
}

type templatePixel struct {
	x int
	y int
	r float64
	g float64
	b float64
}

type templateData struct {
	width      int
	height     int
	pixels     []templatePixel
	normSquare float64
}

func newTemplateData(src image.Image, alphaThreshold uint8) (templateData, error) {
	bounds := src.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	if width <= 0 || height <= 0 {
		return templateData{}, fmt.Errorf("模板尺寸为空")
	}

	type rawPixel struct {
		x int
		y int
		r float64
		g float64
		b float64
	}
	rawPixels := make([]rawPixel, 0, width*height)
	var sumR, sumG, sumB float64

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, a := src.At(x, y).RGBA()
			if uint8(a>>8) <= alphaThreshold {
				continue
			}
			px := rawPixel{
				x: x - bounds.Min.X,
				y: y - bounds.Min.Y,
				r: float64(r >> 8),
				g: float64(g >> 8),
				b: float64(b >> 8),
			}
			rawPixels = append(rawPixels, px)
			sumR += px.r
			sumG += px.g
			sumB += px.b
		}
	}
	if len(rawPixels) == 0 {
		return templateData{}, fmt.Errorf("模板没有可匹配像素")
	}

	count := float64(len(rawPixels))
	meanR := sumR / count
	meanG := sumG / count
	meanB := sumB / count
	tpl := templateData{
		width:  width,
		height: height,
		pixels: make([]templatePixel, 0, len(rawPixels)),
	}

	for _, px := range rawPixels {
		p := templatePixel{
			x: px.x,
			y: px.y,
			r: px.r - meanR,
			g: px.g - meanG,
			b: px.b - meanB,
		}
		tpl.normSquare += p.r*p.r + p.g*p.g + p.b*p.b
		tpl.pixels = append(tpl.pixels, p)
	}
	if tpl.normSquare == 0 {
		return templateData{}, fmt.Errorf("模板颜色变化太少，无法匹配")
	}
	return tpl, nil
}

func matchPreparedTemplate(search rgbImage, tpl templateData) (float64, int, int) {
	bestScore := math.Inf(-1)
	bestX := 0
	bestY := 0
	count := float64(len(tpl.pixels))

	maxY := search.height - tpl.height
	maxX := search.width - tpl.width
	for y := 0; y <= maxY; y++ {
		for x := 0; x <= maxX; x++ {
			var cross, sumR, sumG, sumB, sumR2, sumG2, sumB2 float64

			for _, px := range tpl.pixels {
				idx := (y+px.y)*search.width + x + px.x
				r := search.r[idx]
				g := search.g[idx]
				b := search.b[idx]

				cross += px.r*r + px.g*g + px.b*b
				sumR += r
				sumG += g
				sumB += b
				sumR2 += r * r
				sumG2 += g * g
				sumB2 += b * b
			}

			regionNorm := sumR2 + sumG2 + sumB2 - (sumR*sumR+sumG*sumG+sumB*sumB)/count
			if regionNorm <= 0 {
				continue
			}

			score := cross / math.Sqrt(tpl.normSquare*regionNorm)
			if score > bestScore {
				bestScore = score
				bestX = x
				bestY = y
			}
		}
	}

	if math.IsInf(bestScore, -1) {
		return 0, 0, 0
	}
	return bestScore, bestX, bestY
}
