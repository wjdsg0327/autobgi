package morale

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"image"
	"image/color"
	stddraw "image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	// 注册 WebP 解码器，使嵌入的 WebP 资源可以通过 image.Decode 读取。
	_ "golang.org/x/image/webp"
)

//go:embed assets/morale-report-bg.webp assets/HYW.ttf assets/dori-casual.webp
var reportAssets embed.FS

const (
	reportWidth  = 1200
	reportHeight = 1700
)

var (
	// 账页使用深蓝、米白和金色建立明确的阅读层级，背景只承担装饰作用。
	reportInk       = color.NRGBA{R: 35, G: 48, B: 78, A: 255}
	reportMuted     = color.NRGBA{R: 91, G: 99, B: 122, A: 255}
	reportGold      = color.NRGBA{R: 194, G: 139, B: 42, A: 255}
	reportPink      = color.NRGBA{R: 177, G: 58, B: 111, A: 255}
	reportBlue      = color.NRGBA{R: 67, G: 111, B: 171, A: 255}
	reportPaper     = color.NRGBA{R: 255, G: 249, B: 237, A: 248}
	reportPaperDark = color.NRGBA{R: 245, G: 235, B: 214, A: 255}
	reportCard      = color.NRGBA{R: 255, G: 252, B: 244, A: 255}
	reportNavy      = color.NRGBA{R: 38, G: 55, B: 94, A: 255}
	reportLine      = color.NRGBA{R: 207, G: 190, B: 158, A: 255}
)

// RenderPNG 将收益报告渲染为固定尺寸的本地 PNG 文件。
func RenderPNG(report Report, outputPath string) error {
	if strings.TrimSpace(outputPath) == "" {
		return errors.New("收益海报输出路径为空")
	}
	if report.TotalMorale <= 0 {
		return errors.New("收益海报没有可展示的有效收益")
	}
	background, err := loadBackground()
	if err != nil {
		return err
	}
	fontData, err := reportAssets.ReadFile("assets/HYW.ttf")
	if err != nil {
		return fmt.Errorf("读取收益海报字体失败：%w", err)
	}
	parsedFont, err := opentype.Parse(fontData)
	if err != nil {
		return fmt.Errorf("解析收益海报字体失败：%w", err)
	}
	canvas := image.NewRGBA(image.Rect(0, 0, reportWidth, reportHeight))
	xdraw.CatmullRom.Scale(canvas, canvas.Bounds(), background, background.Bounds(), stddraw.Over, nil)
	// 给背景增加轻微柔光，保留原神场景的色彩但降低视觉噪声。
	stddraw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.NRGBA{R: 255, G: 255, B: 255, A: 30}), image.Point{}, stddraw.Over)
	if err := drawReport(canvas, parsedFont, report); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("创建收益海报目录失败：%w", err)
	}
	file, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("创建收益海报文件失败：%w", err)
	}
	defer file.Close()
	if err := png.Encode(file, canvas); err != nil {
		return fmt.Errorf("写入收益海报 PNG 失败：%w", err)
	}
	return nil
}

// loadBackground 读取正式嵌入背景并解码。
func loadBackground() (image.Image, error) {
	data, err := reportAssets.ReadFile("assets/morale-report-bg.webp")
	if err != nil {
		return nil, fmt.Errorf("读取收益海报背景失败：%w", err)
	}
	background, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("解码收益海报背景失败：%w", err)
	}
	return background, nil
}

// drawReport 统一使用深色原神界面风格绘制正式收益海报。
func drawReport(canvas *image.RGBA, parsedFont *opentype.Font, report Report) error {
	return drawReportDark(canvas, parsedFont, report)
}

// drawReportLedger 保留旧版账页布局，便于后续视觉回退和对照。
func drawReportLedger(canvas *image.RGBA, parsedFont *opentype.Font, report Report) error {
	title, err := newFace(parsedFont, 54)
	if err != nil {
		return err
	}
	subtitle, err := newFace(parsedFont, 25)
	if err != nil {
		return err
	}
	large, err := newFace(parsedFont, 76)
	if err != nil {
		return err
	}
	section, err := newFace(parsedFont, 31)
	if err != nil {
		return err
	}
	body, err := newFace(parsedFont, 25)
	if err != nil {
		return err
	}
	small, err := newFace(parsedFont, 20)
	if err != nil {
		return err
	}
	tiny, err := newFace(parsedFont, 16)
	if err != nil {
		return err
	}

	// 中央账页使用接近不透明的米白底，避免背景插画穿过正文。
	fillRoundRect(canvas, image.Rect(60, 45, 1140, 1650), reportPaper, 30)
	strokeRoundRect(canvas, image.Rect(60, 45, 1140, 1650), reportGold, 30, 3)
	fillRoundRect(canvas, image.Rect(78, 63, 1122, 1632), color.NRGBA{R: 255, G: 255, B: 255, A: 34}, 24)
	drawLedgerFrame(canvas, tiny)

	// 顶部标题左对齐，右侧印章承担品牌识别，减少居中堆叠感。
	drawText(canvas, title, reportInk, "今日收益札记", 112, 135)
	drawText(canvas, subtitle, reportMuted, report.Start+"  至  "+report.End, 116, 184)
	drawText(canvas, small, reportGold, "旅行者账本  ·  从 04:00 开始记录", 116, 220)
	fillRoundRect(canvas, image.Rect(920, 92, 1082, 188), reportNavy, 20)
	strokeRoundRect(canvas, image.Rect(920, 92, 1082, 188), reportGold, 20, 2)
	drawCentered(canvas, small, reportGold, "ABGI", 1001, 132)
	drawCentered(canvas, tiny, color.NRGBA{R: 232, G: 222, B: 194, A: 255}, "DAILY LEDGER", 1001, 163)

	// 总收益使用深蓝主视觉区，金额与单位拆开后更容易快速扫读。
	fillRoundRect(canvas, image.Rect(100, 258, 1100, 470), reportNavy, 24)
	drawText(canvas, small, color.NRGBA{R: 225, G: 218, B: 190, A: 255}, "本刷新日 · 已入账", 136, 309)
	drawText(canvas, large, reportGold, "+"+formatNumber(report.TotalMorale), 136, 405)
	drawText(canvas, subtitle, color.NRGBA{R: 248, G: 240, B: 222, A: 255}, "摩拉", 500, 402)
	drawRightText(canvas, small, color.NRGBA{R: 226, G: 222, B: 210, A: 255}, fmt.Sprintf("共记录 %s 笔收益", formatNumber(report.TotalCount)), 1060, 334)
	drawRightText(canvas, tiny, color.NRGBA{R: 204, G: 207, B: 220, A: 255}, "从 04:00 起算", 1060, 370)
	fillRoundRect(canvas, image.Rect(136, 430, 1060, 432), reportGold, 1)

	// 来源表格用固定列对齐金额、笔数和占比，避免进度条与下一行文字碰撞。
	drawText(canvas, section, reportInk, "摩拉从哪里来", 112, 535)
	drawText(canvas, small, reportMuted, formatPrimaryCategory(report.Categories), 116, 566)
	drawText(canvas, tiny, reportMuted, "来源", 116, 592)
	drawText(canvas, tiny, reportMuted, "记录", 410, 592)
	drawText(canvas, tiny, reportMuted, "占比", 560, 592)
	drawRightText(canvas, tiny, reportMuted, "摩拉", 1060, 592)
	drawCategoryBars(canvas, body, small, report.Categories, report.TotalMorale)

	// 分类统计改为一组轻量信息格，保留数据而不再堆叠相同的大白卡。
	drawText(canvas, section, reportInk, "冒险收获分布", 112, 950)
	drawText(canvas, tiny, reportMuted, "怪物拆为精英与小怪，宝箱、任务和探索单列", 116, 976)
	stats := []statRow{
		{"怪物合计", report.Monsters.TotalCount, report.Monsters.TotalMorale, reportBlue},
		{"精英怪", report.Monsters.EliteCount, report.Monsters.EliteMorale, reportGold},
		{"小怪", report.Monsters.SmallCount, report.Monsters.SmallMorale, color.NRGBA{R: 77, G: 157, B: 157, A: 255}},
	}
	otherCount := 0
	otherMorale := 0
	for _, category := range report.Categories {
		switch category.Key {
		case "chest":
			stats = append(stats, statRow{"宝箱", category.Count, category.Morale, reportGold})
		case "task":
			stats = append(stats, statRow{"任务", category.Count, category.Morale, reportBlue})
		case "other", "exploration":
			otherCount += category.Count
			otherMorale += category.Morale
		}
	}
	if otherCount > 0 || otherMorale > 0 {
		stats = append(stats, statRow{"探索/其他", otherCount, otherMorale, reportMuted})
	}
	drawStats(canvas, body, small, stats)

	// 精英档位单独作为核心明细区，六个固定档位以 2×3 格子展示。
	drawText(canvas, section, reportInk, "精英怪掉落档位", 112, 1195)
	drawText(canvas, tiny, reportMuted, fmt.Sprintf("六档收益 · 共击败 %s 只", formatNumber(report.Monsters.EliteCount)), 116, 1220)
	drawEliteBreakdown(canvas, body, small, report.Elite)

	// 多莉放在账页右下角的装饰区，扩大尺寸但不覆盖精英数据。
	drawDori(canvas)

	// 页脚只保留品牌和生成时间，不再输出本地记录或远程更新提示。
	fillRoundRect(canvas, image.Rect(100, 1590, 1100, 1632), reportPaperDark, 12)
	drawText(canvas, tiny, reportMuted, "本地生成 · ABGI 提瓦特旅行账本", 120, 1617)
	drawRightText(canvas, tiny, reportMuted, report.GeneratedAt.Format("2006-01-02 15:04:05"), 1080, 1617)
	return nil
}

// drawLedgerFrame 在账页边缘增加细线、节点和侧签，填补留白并强化章节节奏。
func drawLedgerFrame(canvas *image.RGBA, tiny font.Face) {
	rail := color.NRGBA{R: 194, G: 139, B: 42, A: 92}
	railSoft := color.NRGBA{R: 194, G: 139, B: 42, A: 48}
	fillRoundRect(canvas, image.Rect(86, 270, 90, 1555), railSoft, 2)
	fillRoundRect(canvas, image.Rect(1110, 270, 1114, 1555), railSoft, 2)
	for _, y := range []int{258, 470, 535, 930, 1195, 1590} {
		fillRoundRect(canvas, image.Rect(80, y-6, 96, y+10), rail, 8)
		fillRoundRect(canvas, image.Rect(1104, y-6, 1120, y+10), rail, 8)
	}
	// 侧签完全放在正文卡片左侧，避免被总收益卡片覆盖。
	fillRoundRect(canvas, image.Rect(64, 288, 98, 337), reportNavy, 8)
	drawCentered(canvas, tiny, reportGold, "04", 81, 309)
	drawCentered(canvas, tiny, color.NRGBA{R: 232, G: 222, B: 194, A: 255}, "DAY", 81, 329)
	fillRoundRect(canvas, image.Rect(1068, 500, 1120, 545), reportPaperDark, 8)
	drawCentered(canvas, tiny, reportMuted, "MORA", 1094, 528)
}

// statRow 保存海报统计卡片需要展示的一行数据。
type statRow struct {
	label  string
	count  int
	morale int
	color  color.NRGBA
}

// drawCategoryBars 绘制收益来源的紧凑表格和横向占比条。
func drawCategoryBars(canvas *image.RGBA, body, small font.Face, categories []Category, total int) {
	y := 625
	for index, category := range categories {
		if index >= 5 {
			break
		}
		share := category.Share
		if share <= 0 && total > 0 {
			share = float64(category.Morale) * 100 / float64(total)
		}
		label := category.Label
		if label == "" {
			label = category.Key
		}
		drawText(canvas, body, reportInk, label, 116, y)
		drawText(canvas, small, reportMuted, fmt.Sprintf("%s 笔", formatNumber(category.Count)), 410, y)
		drawText(canvas, small, reportMuted, fmt.Sprintf("%.2f%%", share), 560, y)
		drawRightText(canvas, body, reportInk, formatMorale(category.Morale), 1060, y)
		fillRoundRect(canvas, image.Rect(116, y+15, 1060, y+21), color.NRGBA{R: 222, G: 215, B: 218, A: 255}, 3)
		width := int(944 * clamp(share, 0, 100) / 100)
		if width > 0 {
			fillRoundRect(canvas, image.Rect(116, y+15, 116+width, y+21), reportPink, 3)
		}
		// 进度条已经承担了行分隔作用，留出更宽的呼吸间距，避免线条穿过下一行文字。
		y += 65
	}
}

// formatPrimaryCategory 生成来源区域的动态摘要，让数字与结论同时出现。
func formatPrimaryCategory(categories []Category) string {
	if len(categories) == 0 {
		return "暂无可分类的收益来源"
	}
	primary := categories[0]
	for _, category := range categories[1:] {
		if category.Morale > primary.Morale {
			primary = category
		}
	}
	label := primary.Label
	if label == "" {
		label = primary.Key
	}
	return fmt.Sprintf("主要来源：%s · %s（%.2f%%）", label, formatMorale(primary.Morale), primary.Share)
}

// drawStats 绘制三列两行的轻量分类信息格。
func drawStats(canvas *image.RGBA, body, small font.Face, rows []statRow) {
	for index, row := range rows {
		column := index % 3
		line := index / 3
		x := 112 + column*330
		y := 990 + line*96
		fillRoundRect(canvas, image.Rect(x, y, x+300, y+76), reportCard, 14)
		strokeRoundRect(canvas, image.Rect(x, y, x+300, y+76), reportLine, 14, 1)
		fillRoundRect(canvas, image.Rect(x+18, y+18, x+28, y+58), row.color, 5)
		drawText(canvas, body, reportInk, row.label, x+42, y+31)
		drawText(canvas, small, reportMuted, fmt.Sprintf("%s 次", formatNumber(row.count)), x+42, y+59)
		drawRightText(canvas, small, row.color, formatMorale(row.morale), x+280, y+47)
	}
}

// drawEliteBreakdown 将页面中的六个精英收益档位绘制为清晰的 2×3 明细格。
func drawEliteBreakdown(canvas *image.RGBA, body, small font.Face, rows []EliteBreakdown) {
	for index, row := range rows {
		column := index % 2
		line := index / 2
		x := 112 + column*335
		y := 1240 + line*94
		fillRoundRect(canvas, image.Rect(x, y, x+305, y+76), color.NRGBA{R: 248, G: 242, B: 228, A: 255}, 14)
		strokeRoundRect(canvas, image.Rect(x, y, x+305, y+76), reportLine, 14, 1)
		drawText(canvas, small, reportMuted, fmt.Sprintf("%d 摩拉", row.Morale), x+20, y+27)
		drawText(canvas, body, reportInk, formatNumber(row.Count), x+20, y+59)
		drawText(canvas, small, reportMuted, "只", x+98, y+58)
		drawRightText(canvas, small, reportGold, formatMorale(row.Morale*row.Count), x+282, y+47)
	}
}

// drawDori 在海报右下角绘制成熟商会风多莉装饰，不遮挡精英明细文字。
func drawDori(canvas *image.RGBA) {
	data, err := reportAssets.ReadFile("assets/dori-casual.webp")
	if err != nil {
		return
	}
	dori, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return
	}
	target := image.Rect(780, 1160, 1125, 1590)
	xdraw.CatmullRom.Scale(canvas, target, dori, dori.Bounds(), stddraw.Over, nil)
}

// newFace 创建指定字号的中文字体。
func newFace(parsedFont *opentype.Font, size float64) (font.Face, error) {
	return opentype.NewFace(parsedFont, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
}

// drawText 在指定基线位置绘制文字。
func drawText(canvas *image.RGBA, face font.Face, textColor color.Color, text string, x, y int) {
	drawer := font.Drawer{Dst: canvas, Src: image.NewUniform(textColor), Face: face, Dot: fixed.P(x, y)}
	drawer.DrawString(text)
}

// drawCentered 绘制水平居中的文字。
func drawCentered(canvas *image.RGBA, face font.Face, textColor color.Color, text string, centerX, y int) {
	width := int(font.MeasureString(face, text) >> 6)
	drawText(canvas, face, textColor, text, centerX-width/2, y)
}

// drawRightText 绘制右对齐文字。
func drawRightText(canvas *image.RGBA, face font.Face, textColor color.Color, text string, rightX, y int) {
	width := int(font.MeasureString(face, text) >> 6)
	drawText(canvas, face, textColor, text, rightX-width, y)
}

// fillRoundRect 绘制带透明度的圆角矩形。
func fillRoundRect(canvas *image.RGBA, rectangle image.Rectangle, fill color.NRGBA, radius int) {
	if radius <= 0 {
		stddraw.Draw(canvas, rectangle, image.NewUniform(fill), image.Point{}, stddraw.Over)
		return
	}
	patch := image.NewRGBA(image.Rect(0, 0, rectangle.Dx(), rectangle.Dy()))
	for y := 0; y < patch.Bounds().Dy(); y++ {
		for x := 0; x < patch.Bounds().Dx(); x++ {
			if roundedPixel(x, y, patch.Bounds().Dx(), patch.Bounds().Dy(), radius) {
				patch.Set(x, y, fill)
			}
		}
	}
	stddraw.Draw(canvas, rectangle, patch, image.Point{}, stddraw.Over)
}

// strokeRoundRect 绘制圆角矩形边框，用于区分账页分组而不增加大面积色块。
func strokeRoundRect(canvas *image.RGBA, rectangle image.Rectangle, stroke color.NRGBA, radius, width int) {
	if width <= 0 {
		return
	}
	if radius < 0 {
		radius = 0
	}
	if width*2 >= rectangle.Dx() || width*2 >= rectangle.Dy() {
		fillRoundRect(canvas, rectangle, stroke, radius)
		return
	}
	patch := image.NewRGBA(image.Rect(0, 0, rectangle.Dx(), rectangle.Dy()))
	innerWidth := rectangle.Dx() - width*2
	innerHeight := rectangle.Dy() - width*2
	innerRadius := radius - width
	if innerRadius < 0 {
		innerRadius = 0
	}
	for y := 0; y < rectangle.Dy(); y++ {
		for x := 0; x < rectangle.Dx(); x++ {
			if !roundedPixel(x, y, rectangle.Dx(), rectangle.Dy(), radius) {
				continue
			}
			insideInner := x >= width && y >= width &&
				x < width+innerWidth && y < width+innerHeight &&
				roundedPixel(x-width, y-width, innerWidth, innerHeight, innerRadius)
			if !insideInner {
				patch.Set(x, y, stroke)
			}
		}
	}
	stddraw.Draw(canvas, rectangle, patch, image.Point{}, stddraw.Over)
}

// roundedPixel 判断像素是否落在圆角矩形内部。
func roundedPixel(x, y, width, height, radius int) bool {
	if x >= radius && x < width-radius || y >= radius && y < height-radius {
		return true
	}
	cx := radius - 1
	if x >= width-radius {
		cx = width - radius
	}
	cy := radius - 1
	if y >= height-radius {
		cy = height - radius
	}
	dx := x - cx
	dy := y - cy
	return dx*dx+dy*dy <= radius*radius
}

// clamp 将占比限制在进度条允许的范围内。
func clamp(value, min, max float64) float64 {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

// formatMorale 为摩拉金额添加正号和中文单位。
func formatMorale(value int) string {
	sign := ""
	if value > 0 {
		sign = "+"
	}
	return sign + formatNumber(value) + " 摩拉"
}

// formatNumber 为整数添加千位分隔符，方便聊天软件阅读。
func formatNumber(value int) string {
	text := fmt.Sprintf("%d", value)
	start := 0
	if strings.HasPrefix(text, "-") {
		start = 1
	}
	for index := len(text) - 3; index > start; index -= 3 {
		text = text[:index] + "," + text[index:]
	}
	return text
}
