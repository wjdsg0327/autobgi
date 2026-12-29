package moongazer

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// 解析后的字体持有原始字节；只共享只读字体，每次绘制单独创建字形缓存。
var todayFontOnce sync.Once
var todayFont *opentype.Font

func loadTodayFont() {
	windows := filepath.Join(os.Getenv("WINDIR"), "Fonts")
	for _, path := range []string{
		filepath.Join("abgiSSE", "abgiFont", "HYW.ttf"), filepath.Join("..", "abgiSSE", "abgiFont", "HYW.ttf"),
		filepath.Join(windows, "msyh.ttc"), filepath.Join(windows, "simhei.ttf"), filepath.Join(windows, "simsun.ttc"),
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		// ParseCollection 也接受单字体 TTF，并将其作为仅含一项的集合。
		collection, err := opentype.ParseCollection(data)
		if err != nil {
			continue
		}
		if f, err := collection.Font(0); err == nil {
			todayFont = f
			return
		}
	}
}

// 卡片统一使用的深色鎏金调色板。
const (
	todayBgTop     = 0x0D1322
	todayBgMid     = 0x161F34
	todayBgBot     = 0x0F1525
	todayGold      = 0xF6D386
	todayGoldDeep  = 0xD8A852
	todayHit       = 0xFFE294
	todayWhite     = 0xF5F8FF
	todaySubWhite  = 0xC7D2E6
	todayMuted     = 0x8F9DB8
	todayFooterInk = 0x7B89A6
	todayPending   = 0x8594B0
	todayCardTop   = 0x1F2940
	todayCardBot   = 0x172033
	todayBorder    = 0x324161
)

type todayCanvas struct {
	*image.RGBA
	title, name, body, small, tiny font.Face
}

func todayRGB(c int) color.RGBA { return color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 255} }

func todayMix(a, b color.RGBA, t float64) color.RGBA {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	mix := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t + 0.5) }
	return color.RGBA{mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B), 255}
}

func (c todayCanvas) blend(x, y int, col color.RGBA, alpha float64) {
	if alpha <= 0 || x < 0 || y < 0 || x >= c.Bounds().Dx() || y >= c.Bounds().Dy() {
		return
	}
	if alpha > 1 {
		alpha = 1
	}
	c.SetRGBA(x, y, todayMix(c.RGBAAt(x, y), col, alpha))
}

// 像素中心到圆角边界的距离决定覆盖率；内缩一像素形成平滑描边。
func (c todayCanvas) box(x, y, w, h, r, top, bottom, stroke int) {
	if w <= 0 || h <= 0 {
		return
	}
	denom := float64(max(1, h-1))
	for j := 0; j < h; j++ {
		py := y + j
		if py < 0 || py >= c.Bounds().Dy() {
			continue
		}
		fill := todayMix(todayRGB(top), todayRGB(bottom), float64(j)/denom)
		dy := max(0, r-min(j, h-1-j))
		for i := 0; i < w; i++ {
			px := x + i
			if px < 0 || px >= c.Bounds().Dx() {
				continue
			}
			dx := max(0, r-min(i, w-1-i))
			coverage := float64(r) + 0.5 - math.Hypot(max(0, float64(dx)-0.5), max(0, float64(dy)-0.5))
			if coverage <= 0 {
				continue
			}
			pixel := fill
			if stroke != 0 {
				pixel = todayMix(todayRGB(stroke), fill, coverage-1)
			}
			if coverage < 1 {
				pixel = todayMix(c.RGBAAt(px, py), pixel, coverage)
			}
			c.SetRGBA(px, py, pixel)
		}
	}
}

// softShadow 在圆角卡片外围绘制轻微的深色柔影以拉开层级。
func (c todayCanvas) softShadow(x, y, w, h, r int) {
	for _, layer := range []struct {
		pad, oy int
		alpha   float64
	}{{2, 3, 0.28}, {1, 2, 0.22}} {
		lx, ly, lw, lh := x-layer.pad, y-layer.pad+layer.oy, w+layer.pad*2, h+layer.pad*2
		lr := r + layer.pad
		for j := 0; j < lh; j++ {
			py := ly + j
			if py < 0 || py >= c.Bounds().Dy() {
				continue
			}
			dy := max(0, lr-min(j, lh-1-j))
			for i := 0; i < lw; i++ {
				px := lx + i
				if px < 0 || px >= c.Bounds().Dx() {
					continue
				}
				dx := max(0, lr-min(i, lw-1-i))
				cov := float64(lr) + 0.5 - math.Hypot(max(0, float64(dx)-0.5), max(0, float64(dy)-0.5))
				if cov > 0 {
					c.blend(px, py, color.RGBA{4, 7, 14, 255}, layer.alpha*min(1, cov))
				}
			}
		}
	}
}

// fadeLine 绘制中央亮、两端渐隐的装饰细线。
func (c todayCanvas) fadeLine(x, y, w, h, colHex int, peak float64) {
	col := todayRGB(colHex)
	half := float64(w) / 2
	for i := 0; i < w; i++ {
		dist := math.Abs(float64(i)+0.5-half) / math.Max(1, half)
		a := peak * math.Pow(math.Max(0, 1-dist), 1.6)
		for j := 0; j < h; j++ {
			c.blend(x+i, y+j, col, a)
		}
	}
}

// glow 在局部包围盒内叠加柔和径向光晕。
func (c todayCanvas) glow(cx, cy, radius int, colHex int, peak float64) {
	col := todayRGB(colHex)
	r := float64(radius)
	x0, x1 := max(0, cx-radius), min(c.Bounds().Dx()-1, cx+radius)
	y0, y1 := max(0, cy-radius), min(c.Bounds().Dy()-1, cy+radius)
	for py := y0; py <= y1; py++ {
		dy := float64(py - cy)
		for px := x0; px <= x1; px++ {
			d := math.Hypot(float64(px-cx), dy) / r
			if d >= 1 {
				continue
			}
			a := peak * (1 - d) * (1 - d)
			c.blend(px, py, col, a)
		}
	}
}

// sparkle 绘制克制的矢量四角星芒。
func (c todayCanvas) sparkle(cx, cy, r int, colHex int, alpha float64) {
	col := todayRGB(colHex)
	rf := float64(r)
	for j := -r; j <= r; j++ {
		for i := -r; i <= r; i++ {
			ax, ay := math.Abs(float64(i)), math.Abs(float64(j))
			// 菱形内凹曲线形成精致四角星芒
			dist := math.Pow(ax/rf, 0.55) + math.Pow(ay/rf, 0.55)
			cov := 1.0 - (dist-0.78)*4.0
			if cov > 0 {
				c.blend(cx+i, cy+j, col, alpha*min(1, cov))
			}
		}
	}
}

// star4 绘制小号五星菱形星点，适合图标框底部的 5★ 装饰带。
func (c todayCanvas) star4(cx, cy int, r float64, colHex int, alpha float64) {
	col := todayRGB(colHex)
	lim := int(math.Ceil(r)) + 1
	for j := -lim; j <= lim; j++ {
		for i := -lim; i <= lim; i++ {
			ax, ay := math.Abs(float64(i)), math.Abs(float64(j))
			// 结合尖角与中心厚度，保证小尺寸下仍清晰锐利
			dist := math.Sqrt(math.Pow(ax/r, 1.0)+math.Pow(ay/r, 1.0)) * 0.9
			d := ax/r + ay/r
			shape := math.Min(d, dist)
			cov := 1.0 - (shape-0.68)*3.6
			if cov > 0 {
				c.blend(cx+i, cy+j, col, alpha*min(1, cov))
			}
		}
	}
}

// crescent 绘制居中金色新月与伴星（望月空状态纹章）。
func (c todayCanvas) crescent(cx, cy int, outerR float64) {
	c.glow(cx, cy, int(outerR*2.2), 0xCFA04B, 0.16)
	innerX := float64(cx) + outerR*0.42
	innerY := float64(cy) - outerR*0.18
	innerR := outerR * 0.84
	lim := int(math.Ceil(outerR)) + 2
	col := todayRGB(todayGold)
	for j := -lim; j <= lim; j++ {
		py := cy + j
		for i := -lim; i <= lim; i++ {
			px := cx + i
			dOut := math.Hypot(float64(i), float64(j))
			covOut := outerR + 0.5 - dOut
			if covOut <= 0 {
				continue
			}
			dIn := math.Hypot(float64(px)-innerX, float64(py)-innerY)
			covIn := dIn - (innerR - 0.5)
			if covIn <= 0 {
				continue
			}
			cov := min(min(1, covOut), min(1, covIn))
			// 月牙自左上到右下呈现柔和金光渐变
			t := float64(i+j+lim*2) / float64(lim*4)
			pixel := todayMix(todayRGB(0xFCE7AC), todayRGB(0xC9953F), t)
			c.blend(px, py, pixel, cov)
			_ = col
		}
	}
	c.sparkle(cx+int(outerR*0.58), cy-int(outerR*0.48), max(5, int(outerR*0.30)), 0xFFF0C2, 0.95)
	c.sparkle(cx+int(outerR*0.92), cy-int(outerR*0.05), max(3, int(outerR*0.15)), todayGold, 0.72)
}

func (c todayCanvas) background() {
	w, h := c.Bounds().Dx(), c.Bounds().Dy()
	top, mid, bot := todayRGB(todayBgTop), todayRGB(todayBgMid), todayRGB(todayBgBot)
	midY := float64(h) * 0.42
	for y := 0; y < h; y++ {
		var col color.RGBA
		if float64(y) <= midY {
			col = todayMix(top, mid, float64(y)/math.Max(1, midY))
		} else {
			col = todayMix(mid, bot, (float64(y)-midY)/math.Max(1, float64(h)-midY))
		}
		for x := 0; x < w; x++ {
			c.SetRGBA(x, y, col)
		}
	}
	// 顶部暖金与右上方月蓝氛围光晕，营造深空鎏金层次感
	c.glow(w/5, -30, max(240, w/2), 0x8F6B2E, 0.14)
	c.glow(w-60, 20, max(220, w/3), 0x3B5E99, 0.15)
	// 克制的微星芒点缀（避开顶部标题与右侧状态胶囊）
	c.sparkle(w-20, 86, 6, todayGold, 0.26)
	c.sparkle(w-46, 108, 4, 0xC8D8F5, 0.20)
	c.sparkle(20, h-54, 4, todayGold, 0.18)
	// 顶部中央亮金渐隐饰条
	c.fadeLine(0, 0, w, 3, todayGold, 0.88)
}

func todayWidth(f font.Face, s string) int { return font.MeasureString(f, s).Ceil() }

func (c todayCanvas) text(f font.Face, s string, x, cy, ink int) {
	m := f.Metrics()
	d := font.Drawer{Dst: c.RGBA, Src: image.NewUniform(todayRGB(ink)), Face: f, Dot: fixed.P(x, cy+(m.Ascent-m.Descent).Round()/2)}
	d.DrawString(s)
}

func todayFit(f font.Face, s string, w int) string {
	if todayWidth(f, s) <= w {
		return s
	}
	end := 0
	for i := range s {
		if todayWidth(f, s[:i]+"…") > w {
			break
		}
		end = i
	}
	if w < todayWidth(f, "…") {
		return ""
	}
	return s[:end] + "…"
}

func todayWrap(f font.Face, s string, w int) []string {
	var lines []string
	for _, p := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		start := 0
		for i, ch := range p {
			if i > start && todayWidth(f, p[start:i]+string(ch)) > w {
				lines = append(lines, p[start:i])
				start = i
			}
		}
		lines = append(lines, p[start:])
	}
	return lines
}

// 图标保留透明通道和宽高比，底部叠加 5 颗金星；缺少或损坏时使用部位单字。
func (c todayCanvas) icon(a TodayArtifact, x, y int) {
	const size = 88
	c.box(x, y, size, size, 13, 0x6F4819, 0xC8943E, 0xF2CE82)
	c.glow(x+size/2, y+size/2-6, 38, 0xFFF0BE, 0.20)
	drawn := false
	if a.IconPath != "" {
		if file, err := os.Open(a.IconPath); err == nil {
			defer file.Close()
			if src, _, err := image.Decode(file); err == nil {
				b := src.Bounds()
				scale := 72 / float64(max(b.Dx(), b.Dy()))
				w, h := max(1, int(math.Round(float64(b.Dx())*scale))), max(1, int(math.Round(float64(b.Dy())*scale)))
				dst := image.Rect(0, 0, w, h).Add(image.Pt(x+(size-w)/2, y+(size-16-h)/2+2))
				xdraw.CatmullRom.Scale(c.RGBA, dst, src, b, draw.Over, nil)
				drawn = true
			}
		}
	}
	if !drawn {
		label := map[string]string{"flower": "花", "plume": "羽", "sands": "沙", "goblet": "杯", "circlet": "冠"}[a.SlotKey]
		if label == "" {
			label = "?"
		}
		c.text(c.title, label, x+size/2-todayWidth(c.title, label)/2, y+(size-14)/2+1, todayWhite)
	}
	// 底部内嵌圆角半透明托带与 5★ 星阵（按圆角边界裁剪，避免直角突出）
	const innerR = 11.0
	for j := size - 19; j < size-2; j++ {
		t := float64(j-(size-19)) / 16.0
		dy := max(0, int(innerR)-min(j-2, size-3-j))
		for i := 2; i < size-2; i++ {
			dx := max(0, int(innerR)-min(i-2, size-3-i))
			cov := innerR + 0.5 - math.Hypot(max(0, float64(dx)-0.5), max(0, float64(dy)-0.5))
			if cov > 0 {
				c.blend(x+i, y+j, color.RGBA{18, 12, 6, 255}, (0.20+0.36*t)*min(1, cov))
			}
		}
	}
	starY := y + size - 10
	for k := 0; k < 5; k++ {
		sx := x + size/2 + (k-2)*12
		c.star4(sx, starY, 3.8, 0xFFE393, 0.96)
	}
}

// 绘制单行副词条；命中条件整行暖金高亮，待激活词条显示独立胶囊标签。
func (c todayCanvas) stat(s RecommendationArtifactSubStat, pending bool, filters []TodayArtifactSubstat, x, w, y int) {
	name, percent := strings.CutSuffix(combatPanelStatName(s.Key), "%")
	value := fmt.Sprintf("%g", s.Value)
	if percent {
		value = fmt.Sprintf("%.1f%%", s.Value)
	}
	hit := false
	for _, f := range filters {
		if f.Key == s.Key && s.Value+0.05 >= f.MinValue {
			hit = true
			break
		}
	}
	if hit {
		c.box(x-8, y-14, w+16, 28, 7, 0x332A1A, 0x292216, 0x6A5126)
		c.box(x-6, y-7, 3, 14, 2, todayGold, todayGoldDeep, 0)
	}
	ink := todayWhite
	if pending {
		ink = todayPending
	}
	if hit {
		ink = todayHit
	}
	valW := todayWidth(c.body, value)
	vx := x + w - valW
	nameX := x + 4
	if hit {
		nameX = x + 6
	}
	// 待激活小胶囊紧随词条名右侧
	tagW := 0
	if pending {
		tagW = todayWidth(c.tiny, "待激活") + 12 + 8
	}
	maxNameW := vx - nameX - 16 - tagW
	fitName := todayFit(c.body, name, maxNameW)
	c.text(c.body, fitName, nameX, y, ink)
	if pending {
		tx := nameX + todayWidth(c.body, fitName) + 8
		tagBg, tagStroke, tagInk := 0x232F46, 0x3A4A68, 0x8FA0BF
		if hit {
			tagBg, tagStroke, tagInk = 0x3D3018, 0x8D6B2F, todayGold
		}
		pillW := todayWidth(c.tiny, "待激活") + 12
		c.box(tx, y-9, pillW, 18, 9, tagBg, tagBg, tagStroke)
		c.text(c.tiny, "待激活", tx+6, y, tagInk)
	}
	c.text(c.body, value, vx, y, ink)
}

func (c todayCanvas) card(a TodayArtifact, filters []TodayArtifactSubstat, x, y, w, h int) {
	c.softShadow(x, y, w, h, 16)
	c.box(x, y, w, h, 16, todayCardTop, todayCardBot, todayBorder)
	// 卡片顶部鎏金微光饰线
	c.fadeLine(x+24, y+1, w-48, 2, todayGold, 0.72)

	c.icon(a, x+20, y+20)
	left, right := x+124, x+w-20
	set := RecommendationArtifactByKey(a.SetKey).Name
	c.text(c.name, todayFit(c.name, set, right-left), left, y+34, todayWhite)

	level := fmt.Sprintf("+%d", a.Level)
	badge := todayWidth(c.small, level) + 18
	slot := todayFit(c.body, combatPanelRelicPosition(a.SlotKey), right-left-badge-10)
	c.text(c.body, slot, left, y+65, todayGold)
	bx := left + todayWidth(c.body, slot) + 10
	c.box(bx, y+54, badge, 22, 8, 0x2E3E5C, 0x25324B, 0x4A608A)
	c.text(c.small, level, bx+9, y+65, todayGold)

	nick := strings.TrimSpace(a.Nickname)
	if nick == "" {
		nick = "未记录昵称"
	}
	uid := " · UID " + maskTodayArtifactUID(a.UID)
	c.text(c.small, todayFit(c.small, nick, right-left-todayWidth(c.small, uid))+uid, left, y+95, todayMuted)

	// 主词条区块
	c.box(x+18, y+124, w-36, 46, 10, 0x273552, 0x1F2B44, 0x3A4E74)
	c.box(x+30, y+138, 3, 18, 2, todayGold, todayGoldDeep, 0)
	c.text(c.small, "主词条", x+41, y+147, todayMuted)
	main := todayFit(c.name, combatPanelStatName(a.MainStat), w-146)
	c.text(c.name, main, x+w-32-todayWidth(c.name, main), y+147, todayHit)

	// 副词条列表
	cy := y + 196
	for i, group := range [][]RecommendationArtifactSubStat{a.Substats, a.UnactivatedSubstats} {
		for _, s := range group {
			c.stat(s, i == 1, filters, x+32, w-64, cy)
			cy += 32
		}
	}
}

// RenderTodayArtifactNotificationImage 将今日胚子检测结果渲染为 PNG（超 1.8MB 时自动转高质量 JPEG）。
// 返回图片字节、扩展名（.png 或 .jpg）和错误。
func RenderTodayArtifactNotificationImage(options TodayArtifactOptions, result TodayArtifactResult, mark string, now time.Time) ([]byte, string, error) {
	todayFontOnce.Do(loadTodayFont)
	if todayFont == nil {
		return nil, "", fmt.Errorf("未找到可用的望月通知中文字体")
	}
	var c todayCanvas
	for _, spec := range []struct {
		face *font.Face
		size float64
	}{
		{&c.title, 28}, {&c.name, 20}, {&c.body, 16}, {&c.small, 14}, {&c.tiny, 11.5},
	} {
		f, err := opentype.NewFace(todayFont, &opentype.FaceOptions{Size: spec.size, DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			return nil, "", err
		}
		defer f.Close()
		*spec.face = f
	}

	// 布局测量
	width, cols := 720, 1
	if len(result.Matched) >= 2 {
		width, cols = 880, 2
	}
	padX := 28
	cardGap := 24
	cardW := (width - padX*2 - (cols-1)*cardGap) / cols

	var notes []string
	if mark = strings.TrimSpace(mark); mark != "" {
		notes = todayWrap(c.small, "备注："+mark, width-padX*2-40)
	}
	conditions := todayWrap(c.body, "检测条件："+FormatTodayArtifactOptions(options), width-padX*2-34)

	// 头部高度动态累加：标题行 + 可选备注胶囊 + 检测条件条带
	yCursor := 76
	if len(notes) > 0 {
		yCursor += len(notes)*22 + 12 + 12
	}
	condBoxH := len(conditions)*24 + 18
	yCursor += condBoxH + 20
	gridY := yCursor

	heights := make([]int, (len(result.Matched)+cols-1)/cols)
	for i, a := range result.Matched {
		heights[i/cols] = max(heights[i/cols], 196+32*(len(a.Substats)+len(a.UnactivatedSubstats))+8)
	}
	contentBottom := gridY
	if len(heights) > 0 {
		for i, h := range heights {
			if i > 0 {
				contentBottom += 20
			}
			contentBottom += h
		}
	} else {
		contentBottom += 196
	}

	footerH := 52
	height := contentBottom + footerH
	if height > 32000 {
		return nil, "", fmt.Errorf("望月通知画布过高：%dpx", height)
	}

	c.RGBA = image.NewRGBA(image.Rect(0, 0, width, height))
	c.background()

	// 顶部品牌与标题栏：ABGI 徽章 + 标题 + 状态胶囊
	brandText := "ABGI"
	brandW := todayWidth(c.small, brandText) + 22
	c.box(padX, 27, brandW, 28, 8, 0x3D2E16, 0x2D2111, todayGoldDeep)
	c.text(c.small, brandText, padX+11, 41, 0xF8DA90)
	c.text(c.title, "望月今日胚子检测", padX+brandW+12, 41, todayGold)

	// 右侧状态胶囊（先画命中数，再画今日五星数）
	rx := width - padX
	if len(result.Matched) > 0 {
		hitLabel := fmt.Sprintf("命中 ×%d", len(result.Matched))
		hw := todayWidth(c.small, hitLabel) + 24
		rx -= hw
		c.box(rx, 26, hw, 30, 15, 0x4A3617, 0x352610, 0xD8A852)
		c.text(c.small, hitLabel, rx+12, 41, 0xFFE393)
		rx -= 10
	}
	totalLabel := fmt.Sprintf("今日五星 ×%d", result.TotalNew)
	tw := todayWidth(c.small, totalLabel) + 24
	rx -= tw
	c.box(rx, 26, tw, 30, 15, 0x23314B, 0x1B263B, 0x3A4F75)
	c.text(c.small, totalLabel, rx+12, 41, todayGold)

	// 备注胶囊（仅存在备注时绘制）
	y := 76
	if len(notes) > 0 {
		maxW := 0
		for _, s := range notes {
			maxW = max(maxW, todayWidth(c.small, s))
		}
		nw := maxW + 40
		nh := len(notes)*22 + 12
		c.box(padX, y, nw, nh, 12, 0x3D2D16, 0x2E2212, 0xC7933E)
		c.box(padX+12, y+nh/2-6, 3, 12, 2, todayGold, todayGoldDeep, 0)
		for i, s := range notes {
			c.text(c.small, s, padX+24, y+17+i*22, 0xF8DA90)
		}
		y += nh + 12
	}

	// 检测条件条带
	c.box(padX, y, width-padX*2, condBoxH, 10, 0x182236, 0x141D2E, 0x2B3956)
	for i, s := range conditions {
		c.text(c.body, s, padX+17, y+21+i*24, todaySubWhite)
	}

	// 正文：空状态或圣遗物卡片网格
	if len(heights) == 0 {
		emptyH := contentBottom - gridY
		ex, ey, ew := padX, gridY, width-padX*2
		c.softShadow(ex, ey, ew, emptyH, 16)
		c.box(ex, ey, ew, emptyH, 16, 0x1E283D, 0x161F31, todayBorder)
		c.fadeLine(ex+36, ey+1, ew-72, 2, todayGold, 0.72)
		c.crescent(width/2, ey+58, 22)
		line1 := fmt.Sprintf("吾已收摄 %d 件五星圣遗物", result.TotalNew)
		line2 := "然此间并无契合天命之遗物降世。"
		c.text(c.name, line1, (width-todayWidth(c.name, line1))/2, ey+118, todayGold)
		c.fadeLine(width/2-110, ey+138, 220, 1, todayGoldDeep, 0.45)
		c.text(c.body, line2, (width-todayWidth(c.body, line2))/2, ey+162, todaySubWhite)
	} else {
		cy := gridY
		for i, a := range result.Matched {
			h := heights[i/cols]
			c.card(a, options.Substats, padX+i%cols*(cardW+cardGap), cy, cardW, h)
			if i%cols == cols-1 {
				cy += h + 20
			}
		}
	}

	// 底部 ABGI 品牌页脚
	fy := height - 22
	c.fadeLine(padX, height-40, width-padX*2, 1, 0x3D4F72, 0.75)
	c.text(c.small, "ABGI × 望月 · 今日圣遗物胚子检测", padX, fy, todayFooterInk)
	stamp := now.Format("2006-01-02 15:04")
	c.text(c.small, stamp, width-padX-todayWidth(c.small, stamp), fy, todayFooterInk)

	return encodeTodayImage(c.RGBA)
}

// PNG 超限后始终从原始画布编码，避免重复有损压缩。
func encodeTodayImage(img image.Image) ([]byte, string, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, "", err
	}
	ext := ".png"
	for _, q := range []int{90, 80} {
		if buf.Len() <= 1_800_000 {
			break
		}
		buf.Reset()
		ext = ".jpg"
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: q}); err != nil {
			return nil, "", err
		}
	}
	return buf.Bytes(), ext, nil
}

// SendTodayArtifactImage 在同步发送期间保留临时图片，关闭后交给渠道读取。
func SendTodayArtifactImage(data []byte, ext string, send func(string) error) error {
	file, err := os.CreateTemp("", "abgi-moongazer-today-*"+ext)
	if err != nil {
		return fmt.Errorf("创建临时图片：%w", err)
	}
	path := file.Name()
	defer os.Remove(path)
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil {
		return fmt.Errorf("写入临时图片：%w", writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("关闭临时图片：%w", closeErr)
	}
	if err := send(path); err != nil {
		return fmt.Errorf("发送图片：%w", err)
	}
	return nil
}
