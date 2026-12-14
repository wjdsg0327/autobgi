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

// sameTextEdges 以一像素邻域匹配横向笔画，允许云层移动、文字亮度呼吸和轻微栅格位移。
func sameTextEdges(old, current *image.RGBA, target image.Rectangle) bool {
	const edgeThreshold = 18
	beforeEdges := make(map[image.Point]int)
	currentEdges := make(map[image.Point]int)
	for y := target.Min.Y; y < target.Max.Y; y++ {
		for x := target.Min.X; x+1 < target.Max.X; x++ {
			before := horizontalGreenEdge(old, x, y)
			if before >= edgeThreshold || before <= -edgeThreshold {
				beforeEdges[image.Pt(x, y)] = sign(before)
			}
			after := horizontalGreenEdge(current, x, y)
			if after >= edgeThreshold || after <= -edgeThreshold {
				currentEdges[image.Pt(x, y)] = sign(after)
			}
		}
	}
	matchedBefore, matchedCurrent := 0, 0
	for point, direction := range beforeEdges {
		if hasNearbyTextEdge(current, target, point, direction, edgeThreshold) {
			matchedBefore++
		}
	}
	for point, direction := range currentEdges {
		if hasNearbyTextEdge(old, target, point, direction, edgeThreshold) {
			matchedCurrent++
		}
	}
	// 两帧都须含有足量且方向相同的字形笔画，避免把纹理背景或纯色加载屏当作按钮。
	return len(beforeEdges) >= 8 && len(currentEdges) >= 8 && matchedBefore*100 >= len(beforeEdges)*55 && matchedCurrent*100 >= len(currentEdges)*55
}

// horizontalGreenEdge 返回客户区相对坐标处绿色通道的横向亮度差。
func horizontalGreenEdge(frame *image.RGBA, x, y int) int {
	left := frame.PixOffset(frame.Rect.Min.X+x, frame.Rect.Min.Y+y)
	return int(frame.Pix[left+5]) - int(frame.Pix[left+1])
}

// hasNearbyTextEdge 查找相邻一像素范围内同方向的字形笔画。
func hasNearbyTextEdge(frame *image.RGBA, target image.Rectangle, point image.Point, direction, threshold int) bool {
	for dy := -1; dy <= 1; dy++ {
		y := point.Y + dy
		if y < target.Min.Y || y >= target.Max.Y {
			continue
		}
		for dx := -1; dx <= 1; dx++ {
			x := point.X + dx
			if x < target.Min.X || x+1 >= target.Max.X {
				continue
			}
			edge := horizontalGreenEdge(frame, x, y)
			if direction > 0 && edge >= threshold || direction < 0 && edge <= -threshold {
				return true
			}
		}
	}
	return false
}

// sign 返回数值的方向，调用处只传入超过阈值的笔画差值。
func sign(value int) int {
	if value > 0 {
		return 1
	}
	return -1
}

// sameDoorScene 稀疏比较门区；容许明显的光效变化，同时拦截覆盖大半门体的弹窗和纯色加载屏。
func sameDoorScene(old, current *image.RGBA, door image.Rectangle) bool {
	if door.Empty() {
		return false
	}
	var similar, total int
	for y := door.Min.Y; y < door.Max.Y; y += max(1, door.Dy()/16) {
		for x := door.Min.X; x < door.Max.X; x += max(1, door.Dx()/16) {
			i := old.PixOffset(old.Rect.Min.X+x, old.Rect.Min.Y+y)
			j := current.PixOffset(current.Rect.Min.X+x, current.Rect.Min.Y+y)
			maxDiff := 0
			for c := 0; c < 3; c++ {
				a, b := int(old.Pix[i+c]), int(current.Pix[j+c])
				maxDiff = max(maxDiff, a-b, b-a)
			}
			if maxDiff <= 64 {
				similar++
			}
			total++
		}
	}
	return total > 0 && similar*100 >= total*50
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
