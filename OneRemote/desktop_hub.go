package OneRemote

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"math/bits"
	"sync"
	"time"
)

var ErrDesktopUnavailable = errors.New("RDP 桌面当前不可用")

// desktopCoverageGrace 防止首帧因远端只上报局部区域而长期等待。
const desktopCoverageGrace = 1500 * time.Millisecond

type DesktopFrame struct {
	X        int
	Y        int
	Width    int
	Height   int
	Sequence uint32
	JPEG     []byte
}

type DesktopInput struct {
	Type     string  `json:"type"`
	Shortcut string  `json:"shortcut,omitempty"`
	Text     string  `json:"text,omitempty"`
	X        int     `json:"x,omitempty"`
	Y        int     `json:"y,omitempty"`
	Button   int     `json:"button,omitempty"`
	Delta    float64 `json:"delta,omitempty"`
	ScanCode int     `json:"scanCode,omitempty"`
}

type DesktopHub struct {
	mu                       sync.Mutex
	frame                    *image.RGBA
	coverage                 desktopFrameCoverage
	coverageDeadline         time.Time
	frameRevision            uint64
	dirty                    image.Rectangle
	sequence                 uint32
	subscribers              map[chan DesktopFrame]bool
	subscriberChangeHandler  func()
	subscriberChangeRevision uint64
	stop                     chan struct{}
	wake                     chan struct{}
	closeOnce                sync.Once
	wg                       sync.WaitGroup
}

type desktopFrameCoverage struct {
	bounds    image.Rectangle
	words     []uint64
	stride    int
	remaining int
}

func newDesktopFrameCoverage(bounds image.Rectangle) desktopFrameCoverage {
	return desktopFrameCoverage{
		bounds: bounds, stride: (bounds.Dx() + 63) / 64, remaining: bounds.Dx() * bounds.Dy(),
	}
}

func (coverage *desktopFrameCoverage) add(region image.Rectangle, previous *desktopFrameCoverage) {
	if coverage.remaining == 0 || region.Empty() {
		return
	}
	copyMask := previous != nil && previous.remaining > 0
	if copyMask && previous.words == nil {
		return
	}
	if !copyMask && region == coverage.bounds {
		coverage.remaining = 0
		coverage.words = nil
		return
	}
	if coverage.words == nil {
		coverage.words = make([]uint64, coverage.stride*coverage.bounds.Dy())
	}
	first, last := region.Min.X/64, (region.Max.X-1)/64
	leftMask := ^uint64(0) << (region.Min.X % 64)
	rightMask := ^uint64(0) >> (63 - (region.Max.X-1)%64)
	for row := region.Min.Y; row < region.Max.Y; row++ {
		for column := first; column <= last; column++ {
			mask := ^uint64(0)
			if copyMask {
				mask = previous.words[row*previous.stride+column]
			}
			if column == first {
				mask &= leftMask
			}
			if column == last {
				mask &= rightMask
			}
			index := row*coverage.stride + column
			coverage.remaining -= bits.OnesCount64(mask &^ coverage.words[index])
			coverage.words[index] |= mask
		}
	}
	if coverage.remaining == 0 {
		coverage.words = nil
	}
}

func NewDesktopHub(width, height int) *DesktopHub {
	bounds := image.Rect(0, 0, width, height)
	hub := &DesktopHub{
		frame:       image.NewRGBA(bounds),
		coverage:    newDesktopFrameCoverage(bounds),
		subscribers: make(map[chan DesktopFrame]bool),
		stop:        make(chan struct{}),
		wake:        make(chan struct{}, 1),
	}
	hub.wg.Add(1)
	go hub.encodeLoop()
	return hub
}

func (h *DesktopHub) Resize(width, height int) {
	if width <= 0 || height <= 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.frame == nil {
		return
	}
	if h.frame.Bounds().Dx() == width && h.frame.Bounds().Dy() == height {
		return
	}
	next := image.NewRGBA(image.Rect(0, 0, width, height))
	overlap := h.frame.Bounds().Intersect(next.Bounds())
	draw.Draw(next, overlap, h.frame, overlap.Min, draw.Src)
	coverage := newDesktopFrameCoverage(next.Bounds())
	coverage.add(overlap, &h.coverage)
	h.coverage = coverage
	h.frame = next
	h.frameRevision++
	if len(h.subscribers) > 0 && coverage.remaining > 0 {
		// 订阅期间发生尺寸变化时，同样给首帧兜底一个宽限期。
		h.coverageDeadline = time.Now().Add(desktopCoverageGrace)
	} else if coverage.remaining == 0 {
		h.coverageDeadline = time.Time{}
	}
	if h.coverage.remaining == 0 {
		h.dirty = next.Bounds()
		if len(h.subscribers) > 0 {
			select {
			case h.wake <- struct{}{}:
			default:
			}
		}
	} else {
		h.dirty = image.Rectangle{}
	}
}

func (h *DesktopHub) Update(x, y int, update *image.RGBA) {
	if update == nil || update.Bounds().Empty() {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.frame == nil || len(h.subscribers) == 0 {
		return
	}
	destination := image.Rect(x, y, x+update.Bounds().Dx(), y+update.Bounds().Dy()).Intersect(h.frame.Bounds())
	if destination.Empty() {
		return
	}
	sourcePoint := image.Pt(update.Bounds().Min.X+destination.Min.X-x, update.Bounds().Min.Y+destination.Min.Y-y)
	draw.Draw(h.frame, destination, update, sourcePoint, draw.Src)
	if h.coverage.remaining > 0 {
		h.coverage.add(destination, nil)
		if h.coverage.remaining > 0 {
			if h.coverageDeadline.IsZero() {
				h.coverageDeadline = time.Now().Add(desktopCoverageGrace)
			}
			// 未凑满整屏覆盖时保持编码循环苏醒，宽限期结束后发布兜底首帧。
			select {
			case h.wake <- struct{}{}:
			default:
			}
			return
		}
		h.coverageDeadline = time.Time{}
		h.dirty = h.frame.Bounds()
	} else if h.dirty.Empty() {
		h.dirty = destination
	} else {
		h.dirty = h.dirty.Union(destination)
	}
	select {
	case h.wake <- struct{}{}:
	default:
	}
}

func (h *DesktopHub) Subscribe() (<-chan DesktopFrame, func()) {
	// 缓冲适当放大，轻微的发送背压不至于触发丢帧恢复逻辑。
	channel := make(chan DesktopFrame, 4)
	h.mu.Lock()
	select {
	case <-h.stop:
		close(channel)
		h.mu.Unlock()
		return channel, func() {}
	default:
	}
	if h.frame == nil {
		close(channel)
		h.mu.Unlock()
		return channel, func() {}
	}
	wasIdle := len(h.subscribers) == 0
	h.subscribers[channel] = true
	if h.coverage.remaining > 0 && h.coverageDeadline.IsZero() {
		// 新订阅进入时若整屏覆盖尚未凑齐，开启首帧宽限期计时。
		h.coverageDeadline = time.Now().Add(desktopCoverageGrace)
	}
	handler := h.subscriberChangeHandler
	h.mu.Unlock()
	select {
	case h.wake <- struct{}{}:
	default:
	}
	if wasIdle && handler != nil {
		handler()
	}

	return channel, func() {
		h.mu.Lock()
		onIdle := h.removeSubscriberLocked(channel)
		h.mu.Unlock()
		if onIdle != nil {
			onIdle()
		}
	}
}

func (h *DesktopHub) removeSubscriberLocked(channel chan DesktopFrame) func() {
	if _, exists := h.subscribers[channel]; !exists {
		return nil
	}
	delete(h.subscribers, channel)
	close(channel)
	if len(h.subscribers) == 0 {
		return h.subscriberChangeHandler
	}
	return nil
}

// HasSubscribers reports whether at least one browser is currently viewing
// this desktop. Bitmap callbacks use it to avoid pixel conversion while idle.
func (h *DesktopHub) HasSubscribers() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.frame != nil && len(h.subscribers) > 0
}

// SetSubscriberChangeHandler installs the connection-level viewer state
// callback. The returned function removes only this registration, so an old
// RDP connection cannot detach a newer connection's handler after reconnect.
func (h *DesktopHub) SetSubscriberChangeHandler(handler func()) func() {
	h.mu.Lock()
	h.subscriberChangeRevision++
	revision := h.subscriberChangeRevision
	h.subscriberChangeHandler = handler
	h.mu.Unlock()

	return func() {
		h.mu.Lock()
		if h.subscriberChangeRevision == revision {
			h.subscriberChangeHandler = nil
		}
		h.mu.Unlock()
	}
}

func (h *DesktopHub) Dimensions() (int, int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.frame == nil {
		return 0, 0
	}
	return h.frame.Bounds().Dx(), h.frame.Bounds().Dy()
}

func (h *DesktopHub) Close() {
	h.closeOnce.Do(func() {
		close(h.stop)
		h.wg.Wait()
		h.mu.Lock()
		h.subscriberChangeRevision++
		h.subscriberChangeHandler = nil
		for channel := range h.subscribers {
			close(channel)
			delete(h.subscribers, channel)
		}
		h.frame = nil
		h.coverage = desktopFrameCoverage{}
		h.dirty = image.Rectangle{}
		h.mu.Unlock()
	})
}

func (h *DesktopHub) encodeLoop() {
	defer h.wg.Done()
	var timer *time.Timer
	var timerC <-chan time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for {
		select {
		case <-h.wake:
			// Coalesce bursts of RDP bitmap updates into one dirty-region encode.
			// The timer exists only while a viewer has caused work, so idle
			// sessions do not wake a goroutine 20 times per second.
			if timer == nil {
				timer = time.NewTimer(50 * time.Millisecond)
				timerC = timer.C
			}
		case <-timerC:
			h.releaseInitialCoverageIfDue()
			h.encodeDirtyFrame()
			timer = nil
			timerC = nil
			h.mu.Lock()
			coverageDeadline := h.coverageDeadline
			coveragePending := h.frame != nil && h.coverage.remaining > 0 && len(h.subscribers) > 0
			h.mu.Unlock()
			if coveragePending && !coverageDeadline.IsZero() {
				delay := time.Until(coverageDeadline)
				if delay < 0 {
					delay = 0
				}
				timer = time.NewTimer(delay)
				timerC = timer.C
			}
		case <-h.stop:
			return
		}
	}
}

// releaseInitialCoverageIfDue 在首帧覆盖等待超时后发布当前缓存画面。
func (h *DesktopHub) releaseInitialCoverageIfDue() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.frame == nil || h.coverage.remaining == 0 || len(h.subscribers) == 0 || h.coverageDeadline.IsZero() || time.Now().Before(h.coverageDeadline) {
		return
	}
	h.coverage.remaining = 0
	h.coverage.words = nil
	h.coverageDeadline = time.Time{}
	h.dirty = h.frame.Bounds()
}

type desktopFrameBatch struct {
	pixels     *image.RGBA
	recipients []chan DesktopFrame
	revision   uint64
	sequence   uint32
}

func (h *DesktopHub) snapshotBatches() []desktopFrameBatch {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.frame == nil || h.frame.Bounds().Empty() || h.coverage.remaining > 0 || len(h.subscribers) == 0 {
		return nil
	}
	dirty := h.dirty.Intersect(h.frame.Bounds())
	h.dirty = image.Rectangle{}
	groups := make(map[image.Rectangle][]chan DesktopFrame, 2)
	snapshotRegion := image.Rectangle{}
	for channel, needsFullFrame := range h.subscribers {
		region := dirty
		if needsFullFrame {
			region = h.frame.Bounds()
		}
		if !region.Empty() {
			groups[region] = append(groups[region], channel)
			snapshotRegion = snapshotRegion.Union(region)
		}
	}
	if len(groups) == 0 {
		return nil
	}
	if !dirty.Empty() || h.sequence == 0 {
		h.sequence++
	}
	snapshot := image.NewRGBA(snapshotRegion)
	draw.Draw(snapshot, snapshotRegion, h.frame, snapshotRegion.Min, draw.Src)
	batches := make([]desktopFrameBatch, 0, len(groups))
	for region, recipients := range groups {
		batches = append(batches, desktopFrameBatch{
			pixels: snapshot.SubImage(region).(*image.RGBA), recipients: recipients,
			revision: h.frameRevision, sequence: h.sequence,
		})
	}
	return batches
}

func (h *DesktopHub) publishBatch(batch desktopFrameBatch) {
	var encoded bytes.Buffer
	err := jpeg.Encode(&encoded, batch.pixels, &jpeg.Options{Quality: 75})
	region := batch.pixels.Bounds()
	frame := DesktopFrame{
		X: region.Min.X, Y: region.Min.Y, Width: region.Dx(), Height: region.Dy(),
		Sequence: batch.sequence, JPEG: encoded.Bytes(),
	}

	h.mu.Lock()
	if h.frame == nil || h.coverage.remaining > 0 || h.frameRevision != batch.revision {
		h.mu.Unlock()
		return
	}
	for _, channel := range batch.recipients {
		if _, exists := h.subscribers[channel]; !exists {
			continue
		}
		if err == nil {
			select {
			case channel <- frame:
				h.subscribers[channel] = false
				continue
			default:
				// 浏览器短暂卡顿时丢弃积压帧，保留订阅并要求下一次发送全帧。
				for len(channel) > 0 {
					<-channel
				}
				h.subscribers[channel] = true
				// 排空后通道必然有空间，先送出最新帧；部分帧仍保留全帧标记。
				channel <- frame
				if frame.X == 0 && frame.Y == 0 && h.frame != nil {
					bounds := h.frame.Bounds()
					if frame.Width == bounds.Dx() && frame.Height == bounds.Dy() {
						h.subscribers[channel] = false
					}
				}
			}
			continue
		}
	}
	h.mu.Unlock()
}

func (h *DesktopHub) encodeDirtyFrame() {
	for _, batch := range h.snapshotBatches() {
		h.publishBatch(batch)
	}
}
