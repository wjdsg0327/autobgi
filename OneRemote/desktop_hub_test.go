package OneRemote

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"testing"
	"time"
)

func receiveDesktopFrame(t *testing.T, frames <-chan DesktopFrame) DesktopFrame {
	t.Helper()
	select {
	case frame, ok := <-frames:
		if !ok {
			t.Fatal("desktop frame subscription closed unexpectedly")
		}
		return frame
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for desktop frame")
		return DesktopFrame{}
	}
}

func TestDesktopHubPublishesInitialAndDirtyFrames(t *testing.T) {
	hub := NewDesktopHub(32, 24)
	defer hub.Close()
	frames, unsubscribe := hub.Subscribe()
	defer unsubscribe()

	if batches := hub.snapshotBatches(); len(batches) != 0 {
		t.Fatal("new desktop published a frame before receiving pixels")
	}
	black := image.NewRGBA(image.Rect(0, 0, 32, 24))
	draw.Draw(black, black.Bounds(), image.Black, image.Point{}, draw.Src)
	hub.Update(0, 0, black.SubImage(image.Rect(0, 0, 16, 24)).(*image.RGBA))
	hub.Update(16, 12, black.SubImage(image.Rect(16, 12, 32, 24)).(*image.RGBA))
	if batches := hub.snapshotBatches(); len(batches) != 0 {
		t.Fatal("partial updates with an unpainted gap produced a complete frame")
	}
	hub.Update(16, 0, black.SubImage(image.Rect(16, 0, 32, 12)).(*image.RGBA))
	initial := receiveDesktopFrame(t, frames)
	if initial.X != 0 || initial.Y != 0 || initial.Width != 32 || initial.Height != 24 {
		t.Fatalf("initial frame bounds = (%d,%d %dx%d)", initial.X, initial.Y, initial.Width, initial.Height)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(initial.JPEG))
	if err != nil {
		t.Fatalf("initial JPEG decode error = %v", err)
	}
	if red, green, blue, _ := decoded.At(16, 8).RGBA(); red != 0 || green != 0 || blue != 0 {
		t.Fatalf("painted black desktop pixel = (%d,%d,%d)", red, green, blue)
	}

	update := image.NewRGBA(image.Rect(0, 0, 4, 3))
	draw.Draw(update, update.Bounds(), &image.Uniform{C: color.RGBA{R: 220, G: 30, B: 20, A: 255}}, image.Point{}, draw.Src)
	hub.Update(5, 6, update)
	dirty := receiveDesktopFrame(t, frames)
	if dirty.X != 5 || dirty.Y != 6 || dirty.Width != 4 || dirty.Height != 3 {
		t.Fatalf("dirty frame bounds = (%d,%d %dx%d)", dirty.X, dirty.Y, dirty.Width, dirty.Height)
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(dirty.JPEG))
	if err != nil {
		t.Fatalf("dirty JPEG decode error = %v", err)
	}
	if config.Width != 4 || config.Height != 3 {
		t.Fatalf("dirty JPEG dimensions = %dx%d, want 4x3", config.Width, config.Height)
	}
	if dirty.Sequence <= initial.Sequence {
		t.Fatalf("dirty sequence = %d, want greater than %d", dirty.Sequence, initial.Sequence)
	}
}

func TestDesktopHubSubscriberChangeHandlerOnlyReportsEdgeTransitions(t *testing.T) {
	hub := NewDesktopHub(32, 24)
	defer hub.Close()
	states := make(chan bool, 4)
	removeHandler := hub.SetSubscriberChangeHandler(func() {
		// Calling back into the hub proves the handler is not invoked under mu.
		states <- hub.HasSubscribers()
	})
	defer removeHandler()

	_, unsubscribeFirst := hub.Subscribe()
	if state := <-states; !state {
		t.Fatal("first subscriber reported idle state")
	}
	_, unsubscribeSecond := hub.Subscribe()
	select {
	case state := <-states:
		t.Fatalf("second subscriber produced transition state %v", state)
	case <-time.After(20 * time.Millisecond):
	}

	unsubscribeFirst()
	select {
	case state := <-states:
		t.Fatalf("removing one of two subscribers produced transition state %v", state)
	case <-time.After(20 * time.Millisecond):
	}
	unsubscribeSecond()
	if state := <-states; state {
		t.Fatal("last unsubscribe reported active state")
	}
}

func TestDesktopHubUpdateIsIgnoredWithoutSubscribers(t *testing.T) {
	hub := NewDesktopHub(32, 24)
	defer hub.Close()
	update := image.NewRGBA(image.Rect(0, 0, 4, 3))
	hub.Update(5, 6, update)

	hub.mu.Lock()
	dirty := hub.dirty
	hub.mu.Unlock()
	if !dirty.Empty() {
		t.Fatalf("idle desktop retained dirty region %v", dirty)
	}
}

func TestDesktopHubRetainsCachedFrameAcrossIdle(t *testing.T) {
	hub := NewDesktopHub(32, 24)
	defer hub.Close()
	frames, unsubscribe := hub.Subscribe()
	hub.Update(0, 0, image.NewRGBA(image.Rect(0, 0, 32, 24)))
	_ = receiveDesktopFrame(t, frames)

	oldUpdate := image.NewRGBA(image.Rect(0, 0, 4, 3))
	draw.Draw(oldUpdate, oldUpdate.Bounds(), &image.Uniform{C: color.RGBA{R: 220, A: 255}}, image.Point{}, draw.Src)
	hub.Update(5, 6, oldUpdate)
	_ = receiveDesktopFrame(t, frames)
	unsubscribe()

	resumedFrames, unsubscribeResumed := hub.Subscribe()
	defer unsubscribeResumed()
	resumed := receiveDesktopFrame(t, resumedFrames)
	if resumed.X != 0 || resumed.Y != 0 || resumed.Width != 32 || resumed.Height != 24 {
		t.Fatalf("resumed frame bounds = (%d,%d %dx%d)", resumed.X, resumed.Y, resumed.Width, resumed.Height)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(resumed.JPEG))
	if err != nil {
		t.Fatalf("resumed JPEG decode error = %v", err)
	}
	r, g, b, _ := decoded.At(6, 7).RGBA()
	if r <= g || r <= b {
		t.Fatalf("resumed cached pixel = (%d,%d,%d), want red dominant", r, g, b)
	}
}

func TestDesktopHubKeepsSubscriberWhenFrameChannelIsFull(t *testing.T) {
	hub := NewDesktopHub(32, 24)
	defer hub.Close()
	frames, unsubscribe := hub.Subscribe()
	defer unsubscribe()

	hub.mu.Lock()
	// 直接准备一个已完成覆盖的桌面，避免异步编码干扰背压场景。
	hub.coverage.remaining = 0
	hub.coverage.words = nil
	var channel chan DesktopFrame
	for candidate := range hub.subscribers {
		channel = candidate
		break
	}
	revision := hub.frameRevision
	hub.mu.Unlock()
	if channel == nil {
		t.Fatal("desktop subscriber channel was not registered")
	}

	pixels := image.NewRGBA(image.Rect(0, 0, 32, 24))
	for sequence := uint32(1); sequence <= 6; sequence++ {
		hub.publishBatch(desktopFrameBatch{
			pixels: pixels, recipients: []chan DesktopFrame{channel},
			revision: revision, sequence: sequence,
		})
	}

	first := receiveDesktopFrame(t, frames)
	if first.Sequence != 5 {
		t.Fatalf("first queued sequence = %d, want 5 after draining old frames", first.Sequence)
	}
	latest := receiveDesktopFrame(t, frames)
	if latest.Sequence != 6 {
		t.Fatalf("latest queued sequence = %d, want 6", latest.Sequence)
	}
	if latest.X != 0 || latest.Y != 0 || latest.Width != 32 || latest.Height != 24 {
		t.Fatalf("latest frame bounds = (%d,%d %dx%d), want full desktop", latest.X, latest.Y, latest.Width, latest.Height)
	}
	if !hub.HasSubscribers() {
		t.Fatal("subscriber was removed after frame channel backpressure")
	}
}

func TestDesktopHubPublishesPartialInitialFrameAfterCoverageGrace(t *testing.T) {
	hub := NewDesktopHub(32, 24)
	defer hub.Close()
	frames, unsubscribe := hub.Subscribe()
	defer unsubscribe()

	hub.Update(0, 0, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	select {
	case frame := <-frames:
		t.Fatalf("partial initial update published too early: %+v", frame)
	case <-time.After(100 * time.Millisecond):
	}

	select {
	case frame, ok := <-frames:
		if !ok {
			t.Fatal("desktop frame subscription closed during coverage grace")
		}
		if frame.X != 0 || frame.Y != 0 || frame.Width != 32 || frame.Height != 24 {
			t.Fatalf("fallback frame bounds = (%d,%d %dx%d), want full desktop", frame.X, frame.Y, frame.Width, frame.Height)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for fallback initial frame")
	}
}

func TestEncodeDesktopFrameHeader(t *testing.T) {
	frame := DesktopFrame{X: 7, Y: 8, Width: 640, Height: 480, Sequence: 99, JPEG: []byte{1, 2, 3}}
	payload := encodeDesktopFrame(frame)
	if len(payload) != 19 || string(payload[:4]) != "ARF1" {
		t.Fatalf("payload prefix/length = %q/%d", payload[:4], len(payload))
	}
	if got := binary.LittleEndian.Uint16(payload[4:6]); got != 7 {
		t.Fatalf("x = %d, want 7", got)
	}
	if got := binary.LittleEndian.Uint16(payload[6:8]); got != 8 {
		t.Fatalf("y = %d, want 8", got)
	}
	if got := binary.LittleEndian.Uint16(payload[8:10]); got != 640 {
		t.Fatalf("width = %d, want 640", got)
	}
	if got := binary.LittleEndian.Uint16(payload[10:12]); got != 480 {
		t.Fatalf("height = %d, want 480", got)
	}
	if got := binary.LittleEndian.Uint32(payload[12:16]); got != 99 {
		t.Fatalf("sequence = %d, want 99", got)
	}
	if !bytes.Equal(payload[16:], frame.JPEG) {
		t.Fatalf("JPEG payload = %v, want %v", payload[16:], frame.JPEG)
	}
}
