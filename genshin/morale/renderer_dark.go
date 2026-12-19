package morale

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	stddraw "image/draw"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
)

var (
	// 深色战报使用低饱和蓝色承载正文，再用金、粉、青三种颜色标识收益来源。
	darkReportPanel = color.NRGBA{R: 30, G: 45, B: 85, A: 235}
	darkReportRowA  = color.NRGBA{R: 39, G: 55, B: 99, A: 225}
	darkReportRowB  = color.NRGBA{R: 31, G: 46, B: 87, A: 225}
	darkReportText  = color.NRGBA{R: 245, G: 242, B: 231, A: 255}
	darkReportMuted = color.NRGBA{R: 188, G: 194, B: 215, A: 255}
	darkReportBlue  = color.NRGBA{R: 92, G: 137, B: 205, A: 255}
	darkReportCyan  = color.NRGBA{R: 82, G: 194, B: 194, A: 255}
	darkReportPink  = color.NRGBA{R: 214, G: 91, B: 145, A: 255}
)

// drawReportDark 绘制无描边的深色原神界面海报。
func drawReportDark(canvas *image.RGBA, parsedFont *opentype.Font, report Report) error {
	title, err := newFace(parsedFont, 58)
	if err != nil {
		return err
	}
	defer title.Close()
	section, err := newFace(parsedFont, 36)
	if err != nil {
		return err
	}
	defer section.Close()
	body, err := newFace(parsedFont, 28)
	if err != nil {
		return err
	}
	defer body.Close()
	small, err := newFace(parsedFont, 24)
	if err != nil {
		return err
	}
	defer small.Close()
	tiny, err := newFace(parsedFont, 18)
	if err != nil {
		return err
	}
	defer tiny.Close()

	// 叠加全屏深色滤镜，让内容直接落在背景上，不再套一层整页圆角卡片。
	stddraw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.NRGBA{R: 8, G: 15, B: 42, A: 188}), image.Point{}, stddraw.Over)

	// 缩减头部装饰与重复说明，让标题、时间和总金额占据首要视觉位置。
	drawText(canvas, tiny, reportGold, "ABGI  /  TRAVELER'S LEDGER", 64, 70)
	drawText(canvas, title, darkReportText, "今日收益战报", 64, 141)
	drawText(canvas, small, darkReportMuted, report.Start+"  →  "+report.End, 68, 187)
	drawRightText(canvas, small, reportGold, "04:00 刷新", 1136, 80)

	// 金额按可用宽度调整字号，单位跟随实际文字宽度，避免大额收益挤压单位。
	fillRoundRect(canvas, image.Rect(64, 219, 1136, 423), darkReportPanel, 24)
	drawText(canvas, small, darkReportMuted, "本刷新日收益", 96, 267)
	drawRightText(canvas, small, darkReportText, fmt.Sprintf("%s 笔收益", formatNumber(report.TotalCount)), 1104, 267)
	amount := "+" + formatNumber(report.TotalMorale)
	amountFace, err := newDarkFittedFace(parsedFont, 98, amount, 880)
	if err != nil {
		return err
	}
	defer amountFace.Close()
	drawText(canvas, amountFace, reportGold, amount, 92, 382)
	unitX := 92 + font.MeasureString(amountFace, amount).Ceil() + 20
	drawText(canvas, body, darkReportText, "摩拉", unitX, 374)

	// 每行并排两个来源，仅保留来源名称与摩拉金额，去掉笔数、占比和重复摘要。
	drawText(canvas, section, darkReportText, "收益来源", 64, 481)
	if err := drawDarkSourceRows(canvas, parsedFont, report); err != nil {
		return err
	}

	// 下半部左侧承载分类与精英明细，右侧为放大的坐姿立绘预留完整空间。
	drawText(canvas, section, darkReportText, "分类概览", 64, 803)
	if err := drawDarkStats(canvas, parsedFont, report, body); err != nil {
		return err
	}
	drawText(canvas, section, darkReportText, "精英明细", 64, 1207)
	drawText(canvas, small, darkReportMuted, fmt.Sprintf("共 %s 只 · %s", formatNumber(report.Monsters.EliteCount), formatMorale(report.Monsters.EliteMorale)), 68, 1242)
	if err := drawDarkEliteBreakdown(canvas, parsedFont, report.Elite, body); err != nil {
		return err
	}
	if err := drawDoriAt(canvas, image.Rect(630, 750, 1200, 1618)); err != nil {
		return err
	}

	// 页脚直接绘制在背景上，避免重新形成卡片外围的整页容器。
	drawText(canvas, tiny, darkReportMuted, "ABGI · 今日收益札记", 68, 1660)
	drawRightText(canvas, tiny, darkReportMuted, report.GeneratedAt.Format("2006-01-02 15:04:05"), 1136, 1660)
	return nil
}

// drawDarkSourceRows 绘制两列三行来源卡片，名称与金额在同一行对齐。
func drawDarkSourceRows(canvas *image.RGBA, parsedFont *opentype.Font, report Report) error {
	colors := []color.NRGBA{darkReportPink, reportGold, darkReportCyan, color.NRGBA{R: 152, G: 121, B: 214, A: 255}, reportGold}
	for index, category := range report.Categories {
		if index >= 5 {
			break
		}
		x := 64 + index%2*548
		y := 508 + index/2*84
		rowColor := darkReportRowA
		if index/2%2 == 1 {
			rowColor = darkReportRowB
		}
		fillRoundRect(canvas, image.Rect(x, y, x+524, y+70), rowColor, 16)
		colorMark := colors[index%len(colors)]
		fillRoundRect(canvas, image.Rect(x+18, y+22, x+24, y+48), colorMark, 3)
		label := category.Label
		if label == "" {
			label = category.Key
		}
		// 来源名称也限制宽度，为金额保留稳定空间，接口返回长名称时仍可正常生成。
		labelFace, err := newDarkFittedFace(parsedFont, 28, label, 176)
		if err != nil {
			return err
		}
		drawText(canvas, labelFace, darkReportText, label, x+40, y+45)
		labelWidth := font.MeasureString(labelFace, label).Ceil()
		labelFace.Close()
		amount := formatMorale(category.Morale)
		amountWidth := 524 - 40 - labelWidth - 16 - 24
		if err := drawDarkFittedAmount(canvas, parsedFont, colorMark, amount, x+500, y+45, amountWidth, 32); err != nil {
			return err
		}
	}
	return nil
}

// drawDarkStats 绘制两列分类卡片，金额独占第二行，不与名称和数量争抢空间。
func drawDarkStats(canvas *image.RGBA, parsedFont *opentype.Font, report Report, body font.Face) error {
	rows := buildDarkStatRows(report)
	for index, row := range rows {
		if index >= 6 {
			break
		}
		x := 64 + index%2*312
		y := 828 + index/2*112
		fillRoundRect(canvas, image.Rect(x, y, x+294, y+100), darkReportRowB, 16)
		drawText(canvas, body, darkReportText, row.label, x+20, y+36)
		count := fmt.Sprintf("%s %s", formatNumber(row.count), row.unit)
		countWidth := 294 - 40 - font.MeasureString(body, row.label).Ceil() - 12
		if err := drawDarkFittedAmount(canvas, parsedFont, darkReportMuted, count, x+274, y+35, countWidth, 24); err != nil {
			return err
		}
		if err := drawDarkFittedAmount(canvas, parsedFont, row.color, formatMorale(row.morale), x+274, y+80, 254, 30); err != nil {
			return err
		}
	}
	return nil
}

// darkStatRow 保存深色分类芯片的显示单位。
type darkStatRow struct {
	label  string
	count  int
	unit   string
	morale int
	color  color.NRGBA
}

// buildDarkStatRows 将怪物、宝箱、任务和探索数据转换为界面芯片。
func buildDarkStatRows(report Report) []darkStatRow {
	rows := []darkStatRow{
		{label: "怪物合计", count: report.Monsters.TotalCount, unit: "只", morale: report.Monsters.TotalMorale, color: darkReportBlue},
		{label: "精英怪", count: report.Monsters.EliteCount, unit: "只", morale: report.Monsters.EliteMorale, color: reportGold},
		{label: "小怪", count: report.Monsters.SmallCount, unit: "只", morale: report.Monsters.SmallMorale, color: darkReportCyan},
	}
	otherCount, otherMorale := 0, 0
	for _, category := range report.Categories {
		switch category.Key {
		case "chest":
			rows = append(rows, darkStatRow{label: "宝箱", count: category.Count, unit: "个", morale: category.Morale, color: reportGold})
		case "task":
			rows = append(rows, darkStatRow{label: "任务", count: category.Count, unit: "次", morale: category.Morale, color: darkReportBlue})
		case "other", "exploration":
			otherCount += category.Count
			otherMorale += category.Morale
		}
	}
	if otherCount > 0 || otherMorale > 0 {
		rows = append(rows, darkStatRow{label: "探索/其他", count: otherCount, unit: "次", morale: otherMorale, color: darkReportMuted})
	}
	return rows
}

// drawDarkEliteBreakdown 放大精英明细卡片，首行只显示摩拉数和数量，次行突出合计。
func drawDarkEliteBreakdown(canvas *image.RGBA, parsedFont *opentype.Font, rows []EliteBreakdown, body font.Face) error {
	for index, row := range rows {
		if index >= 6 {
			break
		}
		x := 64 + index%2*312
		y := 1262 + index/2*114
		fillRoundRect(canvas, image.Rect(x, y, x+294, y+102), color.NRGBA{R: 247, G: 239, B: 216, A: 255}, 16)
		label := fmt.Sprintf("%d 摩拉", row.Morale)
		drawText(canvas, body, reportInk, label, x+20, y+35)
		countWidth := 294 - 40 - font.MeasureString(body, label).Ceil() - 12
		if err := drawDarkFittedAmount(canvas, parsedFont, reportMuted, fmt.Sprintf("%s 只", formatNumber(row.Count)), x+274, y+34, countWidth, 24); err != nil {
			return err
		}
		if err := drawDarkFittedAmount(canvas, parsedFont, reportGold, formatMorale(row.Morale*row.Count), x+274, y+82, 254, 34); err != nil {
			return err
		}
	}
	return nil
}

// newDarkFittedFace 根据实际文字宽度选择字号，较大金额也不会超出卡片。
func newDarkFittedFace(parsedFont *opentype.Font, size float64, text string, maxWidth int) (font.Face, error) {
	if maxWidth <= 0 {
		return nil, fmt.Errorf("收益海报文字区域宽度无效：%d", maxWidth)
	}
	// 字体提示会对字形间距取整，缩小后重新度量，不能只按初次测量的比例计算。
	for {
		face, err := newFace(parsedFont, size)
		if err != nil {
			return nil, err
		}
		width := font.MeasureString(face, text).Ceil()
		if width <= maxWidth {
			return face, nil
		}
		face.Close()
		size *= float64(maxWidth) / float64(width) * 0.96
	}
}

// drawDarkFittedAmount 在限定宽度内右对齐数值，避免金额或数量遮挡相邻字段。
func drawDarkFittedAmount(canvas *image.RGBA, parsedFont *opentype.Font, ink color.NRGBA, text string, rightX, baseline, maxWidth int, size float64) error {
	face, err := newDarkFittedFace(parsedFont, size, text, maxWidth)
	if err != nil {
		return err
	}
	defer face.Close()
	drawRightText(canvas, face, ink, text, rightX, baseline)
	return nil
}

// drawDoriAt 按原始比例缩放立绘并底部对齐，保留坐姿人物的长腿比例。
func drawDoriAt(canvas *image.RGBA, target image.Rectangle) error {
	data, err := reportAssets.ReadFile("assets/dori-casual.webp")
	if err != nil {
		return fmt.Errorf("读取收益海报人物失败：%w", err)
	}
	dori, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("解码收益海报人物失败：%w", err)
	}
	// 使用等比例容纳方式，透明边距与卡片之间的空隙一同保留。
	bounds := dori.Bounds()
	width, height := target.Dx(), target.Dx()*bounds.Dy()/bounds.Dx()
	if height > target.Dy() {
		width, height = target.Dy()*bounds.Dx()/bounds.Dy(), target.Dy()
	}
	left := target.Min.X + (target.Dx()-width)/2
	placement := image.Rect(left, target.Max.Y-height, left+width, target.Max.Y)
	xdraw.CatmullRom.Scale(canvas, placement, dori, bounds, stddraw.Over, nil)
	return nil
}
