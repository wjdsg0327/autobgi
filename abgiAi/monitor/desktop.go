package monitor

import (
	"errors"
	"image"
)

// gameFrame 将发给模型的像素绑定到采集时的进程、窗口及物理屏幕位置。
type gameFrame struct {
	Pixels *image.RGBA
	Bounds image.Rectangle
	Window uintptr
	PID    uint32
}

// errGameNotForeground 供定时任务识别常见的跳过情形。
var errGameNotForeground = errors.New("原神不在前台")

// errGameNotRunning 表示本轮应发送桌面截图并跳过模型请求。
var errGameNotRunning = errors.New("原神未运行")

// sameInputTarget 确认准备操作的目标及其周围界面仍与模型看到的一致。
func sameInputTarget(old, current *image.RGBA, target image.Rectangle, state string) bool {
	if old == nil || current == nil || old.Bounds().Size() != current.Bounds().Size() {
		return false
	}
	size := old.Bounds().Size()
	bounds := image.Rectangle{Max: size}
	if !target.In(bounds) || target.Dx() < 4 || target.Dy() < 4 {
		return false
	}
	// 门界面底部是叠在动画上的文字，单独核对字形和画面中央的门以识别遮挡弹窗。
	if state == "entry_gate" {
		if hasModalConfirmBar(old) || hasModalConfirmBar(current) || !sameTextEdges(old, current, target) {
			return false
		}
		halfWidth := min(size.X/8, size.Y/8)
		door := image.Rect(size.X/2-halfWidth, size.Y*2/5, size.X/2+halfWidth, size.Y*7/10)
		return sameDoorScene(old, current, door)
	}
	// 多种弹窗都使用“确认”。适龄提示须另外核实上方的标题和按钮中央的文字仍在原处。
	if state == "age_notice" {
		if !ageNoticeConfirmTarget(size, target) || !hasModalConfirmBar(old) || !hasModalConfirmBar(current) {
			return false
		}
		mid := size.X / 2
		half := min(size.Y/8, mid)
		leftTitle := image.Rect(mid-half, size.Y/7, mid, size.Y*19/100)
		rightTitle := leftTitle.Add(image.Pt(half, 0))
		if !matchingPixels(old, current, leftTitle, true) || !matchingPixels(old, current, rightTitle, true) {
			return false
		}
		// 标签附近没有左右图标和按钮圆角，单凭空按钮的边缘无法通过笔画复核。
		y := target.Min.Y + target.Dy()/2
		labelHalf := min(size.Y/16, mid)
		label := image.Rect(mid-labelHalf, y-size.Y/40, mid+labelHalf, y+size.Y/40)
		if !sameTextEdges(old, current, label) {
			return false
		}
	}
	// 按钮内容需要能看出轮廓；纯色小块不能作为点击依据。
	if !matchingPixels(old, current, target, true) {
		return false
	}
	// 忽略场景四周的动态画面，比较按钮上方常见的提示正文和面板。
	panel := image.Rect(target.Min.X-target.Dx()/2, target.Min.Y-size.Y/4, target.Max.X+target.Dx()/2, target.Min.Y).Intersect(bounds)
	return panel.Empty() || matchingPixels(old, current, panel, false)
}

// hasModalConfirmBar 在确认文字的两侧各取一列，核对浅色按钮和上下深色遮罩，识别仍覆盖着启动门的前景控件。
func hasModalConfirmBar(frame *image.RGBA) bool {
	bounds := frame.Bounds()
	midX, midY := bounds.Min.X+bounds.Dx()/2, bounds.Min.Y+bounds.Dy()*13/16
	side := min(bounds.Dy()/12, bounds.Dx()/4)
	pad := bounds.Dy() / 15
	for _, x := range []int{midX - side, midX + side} {
		button := int(frame.RGBAAt(x, midY).G)
		above := int(frame.RGBAAt(x, midY-pad).G)
		below := int(frame.RGBAAt(x, midY+pad).G)
		if button < 150 || button-max(above, below) < 64 {
			return false
		}
	}
	return true
}

// ageNoticeConfirmTarget 约束适龄提示的单一确认按钮；解析和实际输入都使用客户区像素范围。
func ageNoticeConfirmTarget(size image.Point, target image.Rectangle) bool {
	band := image.Rect(size.X*3/8, size.Y*3/4, size.X*5/8, size.Y*7/8)
	center := target.Min.Add(target.Size().Div(2))
	return !target.Empty() && target.In(band) && target.Dx() <= size.X*22/100 && target.Dy() <= size.Y*8/100 &&
		center.X >= size.X/2-size.X/30 && center.X <= size.X/2+size.X/30 &&
		center.Y >= size.Y*79/100 && center.Y <= size.Y*84/100
}

// sameTextEdges 比较文字笔画的横向明暗边缘，允许云层或文字呼吸效果改变整体亮度。
func sameTextEdges(old, current *image.RGBA, target image.Rectangle) bool {
	var beforeEdges, afterEdges, matched int
	for y := target.Min.Y; y < target.Max.Y; y++ {
		for x := target.Min.X; x+1 < target.Max.X; x++ {
			// 在绿色通道比对深浅文字的笔画方向，容许亮度小幅变化。
			i := old.PixOffset(old.Rect.Min.X+x, old.Rect.Min.Y+y)
			j := current.PixOffset(current.Rect.Min.X+x, current.Rect.Min.Y+y)
			before := int(old.Pix[i+5]) - int(old.Pix[i+1])
			after := int(current.Pix[j+5]) - int(current.Pix[j+1])
			if before >= 18 || before <= -18 {
				beforeEdges++
			}
			if after >= 18 || after <= -18 {
				afterEdges++
			}
			if before >= 18 && after >= 18 || before <= -18 && after <= -18 {
				matched++
			}
		}
	}
	// 同时约束两个方向的匹配率，防止提示消失、换字或被另一行文字覆盖后仍然点击。
	return matched >= 12 && matched*100 >= beforeEdges*75 && matched*100 >= afterEdges*75
}

// sameDoorScene 在门扉所在区域稀疏采样；容许光效轻微变化，拒绝新弹窗或加载画面遮住门扉。
func sameDoorScene(old, current *image.RGBA, door image.Rectangle) bool {
	var unchanged, total int
	for y := door.Min.Y; y < door.Max.Y; y += max(1, door.Dy()/16) {
		for x := door.Min.X; x < door.Max.X; x += max(1, door.Dx()/16) {
			i := old.PixOffset(old.Rect.Min.X+x, old.Rect.Min.Y+y)
			j := current.PixOffset(current.Rect.Min.X+x, current.Rect.Min.Y+y)
			maxDiff := 0
			for c := 0; c < 3; c++ {
				a, b := int(old.Pix[i+c]), int(current.Pix[j+c])
				maxDiff = max(maxDiff, a-b, b-a)
			}
			if maxDiff <= 36 {
				unchanged++
			}
			total++
		}
	}
	return total > 0 && unchanged*100 >= total*80
}

// matchingPixels 统计采样点的显著色差，并额外检验含字形和边缘的高对比采样点。
func matchingPixels(old, current *image.RGBA, area image.Rectangle, needEdges bool) bool {
	var total, different, edges, changedEdges int
	step := max(1, min(area.Dx(), area.Dy())/100)
	for y := area.Min.Y; y < area.Max.Y; y += step {
		for x := area.Min.X; x < area.Max.X; x += step {
			left := old.PixOffset(old.Rect.Min.X+x, old.Rect.Min.Y+y)
			right := current.PixOffset(current.Rect.Min.X+x, current.Rect.Min.Y+y)
			delta, edge := 0, 0
			for channel := 0; channel < 3; channel++ {
				before := int(old.Pix[left+channel])
				now := int(current.Pix[right+channel])
				delta = max(delta, before-now, now-before)
				if x+1 < area.Max.X {
					next := int(old.Pix[left+4+channel])
					edge = max(edge, before-next, next-before)
				}
			}
			total++
			if delta > 24 {
				different++
			}
			if edge > 24 {
				edges++
				if delta > 24 {
					changedEdges++
				}
			}
		}
	}
	return total > 0 && different*100 <= total*5 && (!needEdges || edges >= 4) && changedEdges*100 <= edges*12
}
