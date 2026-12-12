package rdpgfx

import (
	"encoding/binary"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type decodeGateTestDecoder struct {
	decodeCalls atomic.Int32
	closeCalls  atomic.Int32
}

func (d *decodeGateTestDecoder) Decode([]byte) (*H264Frame, error) {
	d.decodeCalls.Add(1)
	return nil, nil
}
func (d *decodeGateTestDecoder) NeedsKeyframe() bool            { return true }
func (d *decodeGateTestDecoder) NeedsIDR() bool                 { return true }
func (d *decodeGateTestDecoder) IsBroken() bool                 { return false }
func (d *decodeGateTestDecoder) BrokenReason() H264BrokenReason { return H264BrokenReasonNone }
func (d *decodeGateTestDecoder) ForceBroken(H264BrokenReason)   {}
func (d *decodeGateTestDecoder) HardResetCount() int            { return 0 }
func (d *decodeGateTestDecoder) LastReceiveTime() time.Time     { return time.Time{} }
func (d *decodeGateTestDecoder) Close()                         { d.closeCalls.Add(1) }

func newDecodeGateTestHandler(onBitmap func([]BitmapUpdate)) *GfxHandler {
	g := &GfxHandler{
		surfaces:             make(map[uint16]*surface),
		cacheEntries:         make(map[uint16]cacheEntry),
		clearCtx:             newClearCodecCtx(),
		zgfx:                 newZgfxContext(),
		rfx:                  newRfxDecoder(),
		progressive:          newRfxProgressiveDecoder(),
		onBitmap:             onBitmap,
		decodeCh:             make(chan decodePkt, 4),
		decodeStateCh:        make(chan struct{}, 1),
		decodeAppliedState:   initialDecodeState,
		decodeAppliedEnabled: true,
		ackCh:                make(chan []byte, 4),
		doneCh:               make(chan struct{}),
		watchdogCh:           make(chan struct{}, 4),
		h264Capable:          true,
	}
	g.decodeState.Store(initialDecodeState)
	return g
}

func gfxTestPDU(cmdID uint16, body []byte) []byte {
	pdu := make([]byte, headerSize+len(body))
	binary.LittleEndian.PutUint16(pdu[0:], cmdID)
	binary.LittleEndian.PutUint32(pdu[4:], uint32(len(pdu)))
	copy(pdu[headerSize:], body)
	return pdu
}

func gfxTestCreateSurfaceBody(id, width, height uint16) []byte {
	body := make([]byte, 7)
	binary.LittleEndian.PutUint16(body[0:], id)
	binary.LittleEndian.PutUint16(body[2:], width)
	binary.LittleEndian.PutUint16(body[4:], height)
	body[6] = pixelFormatXRGB8888
	return body
}

func gfxTestWTS1Body(surfaceID, codecID uint16, bitmap []byte) []byte {
	body := make([]byte, 17+len(bitmap))
	binary.LittleEndian.PutUint16(body[0:], surfaceID)
	binary.LittleEndian.PutUint16(body[2:], codecID)
	body[4] = pixelFormatXRGB8888
	binary.LittleEndian.PutUint16(body[9:], 1)
	binary.LittleEndian.PutUint16(body[11:], 1)
	binary.LittleEndian.PutUint32(body[13:], uint32(len(bitmap)))
	copy(body[17:], bitmap)
	return body
}

func gfxTestWTS2Body(surfaceID, codecID uint16, bitmap []byte) []byte {
	body := make([]byte, 13+len(bitmap))
	binary.LittleEndian.PutUint16(body[0:], surfaceID)
	binary.LittleEndian.PutUint16(body[2:], codecID)
	body[8] = pixelFormatXRGB8888
	binary.LittleEndian.PutUint32(body[9:], uint32(len(bitmap)))
	copy(body[13:], bitmap)
	return body
}

func gfxTestProgressiveRegionBody(x, y, width, height uint16) []byte {
	// 最小 Progressive REGION：包含一个零系数 TILE_SIMPLE，能实际更新 surface shadow。
	tileBody := make([]byte, 16)
	tile := make([]byte, 6+len(tileBody))
	binary.LittleEndian.PutUint16(tile[0:], progWBTTileSimple)
	binary.LittleEndian.PutUint32(tile[2:], uint32(len(tile)))
	copy(tile[6:], tileBody)

	region := make([]byte, 20+len(tile))
	region[0] = 64
	binary.LittleEndian.PutUint16(region[1:], 1)
	binary.LittleEndian.PutUint16(region[6:], 1)
	binary.LittleEndian.PutUint32(region[8:], uint32(len(tile)))
	binary.LittleEndian.PutUint16(region[12:], x)
	binary.LittleEndian.PutUint16(region[14:], y)
	binary.LittleEndian.PutUint16(region[16:], width)
	binary.LittleEndian.PutUint16(region[18:], height)
	copy(region[20:], tile)

	body := make([]byte, 6+len(region))
	binary.LittleEndian.PutUint16(body[0:], progWBTRegion)
	binary.LittleEndian.PutUint32(body[2:], uint32(len(body)))
	copy(body[6:], region)
	return body
}

func TestDecodeGateSkipsPixelCodecs(t *testing.T) {
	var bitmapCalls atomic.Int32
	g := newDecodeGateTestHandler(func([]BitmapUpdate) { bitmapCalls.Add(1) })
	g.surfaces[1] = &surface{
		width: 1, height: 1, format: pixelFormatXRGB8888,
		data: make([]byte, 4), mapped: true,
	}

	codecs := []uint16{
		codecUncompressed, codecPlanar, codecCaVideo, codecProgressive,
		codecAVC420, codecAVC444, codecAVC444v2,
	}
	for _, codecID := range codecs {
		g.onWireToSurface1Decode(gfxTestWTS1Body(1, codecID, []byte{1, 2, 3, 4}), false, true)
		g.onWireToSurface2Decode(gfxTestWTS2Body(1, codecID, []byte{1, 2, 3, 4}), false, true)
	}

	if got := bitmapCalls.Load(); got != 0 {
		t.Fatalf("disabled decode published %d bitmap updates", got)
	}
	if got := g.surfaces[1].data; got[0] != 0 || got[1] != 0 || got[2] != 0 || got[3] != 0 {
		t.Fatalf("disabled decode modified the surface shadow: %v", got)
	}
}

func TestDecodeGateSkipsSurfacePixelComposition(t *testing.T) {
	var bitmapCalls atomic.Int32
	g := newDecodeGateTestHandler(func([]BitmapUpdate) { bitmapCalls.Add(1) })
	g.surfaces[1] = &surface{
		width: 1, height: 1, format: pixelFormatXRGB8888,
		data: []byte{1, 2, 3, 4}, mapped: true,
	}
	g.surfaces[2] = &surface{
		width: 1, height: 1, format: pixelFormatXRGB8888,
		data: []byte{5, 6, 7, 8}, mapped: true,
	}
	g.cacheEntries[3] = cacheEntry{width: 1, height: 1, data: []byte{9, 10, 11, 12}}

	solidFill := make([]byte, 16)
	binary.LittleEndian.PutUint16(solidFill[0:], 1)
	solidFill[2], solidFill[3], solidFill[4] = 20, 21, 22
	binary.LittleEndian.PutUint16(solidFill[6:], 1)
	binary.LittleEndian.PutUint16(solidFill[12:], 1)

	surfaceCopy := make([]byte, 18)
	binary.LittleEndian.PutUint16(surfaceCopy[0:], 1)
	binary.LittleEndian.PutUint16(surfaceCopy[2:], 2)
	binary.LittleEndian.PutUint16(surfaceCopy[8:], 1)
	binary.LittleEndian.PutUint16(surfaceCopy[16:], 1)

	cacheCopy := make([]byte, 10)
	binary.LittleEndian.PutUint16(cacheCopy[0:], 3)
	binary.LittleEndian.PutUint16(cacheCopy[2:], 2)
	binary.LittleEndian.PutUint16(cacheCopy[4:], 1)

	g.dispatchDecode(cmdidSolidFill, solidFill, false, true)
	g.dispatchDecode(cmdidSurfaceToSurface, surfaceCopy, false, true)
	g.dispatchDecode(cmdidCacheToSurface, cacheCopy, false, true)

	if got := g.surfaces[1].data; got[0] != 1 || got[1] != 2 || got[2] != 3 || got[3] != 4 {
		t.Fatalf("disabled SolidFill changed source surface: %v", got)
	}
	if got := g.surfaces[2].data; got[0] != 5 || got[1] != 6 || got[2] != 7 || got[3] != 8 {
		t.Fatalf("disabled surface composition changed destination surface: %v", got)
	}
	if got := bitmapCalls.Load(); got != 0 {
		t.Fatalf("disabled surface composition published %d bitmap updates", got)
	}
}

func TestDecodeGateKeepsControlPDUsAndEndFrameAck(t *testing.T) {
	g := newDecodeGateTestHandler(nil)
	g.SetDecodeEnabled(false)
	state := g.applyRequestedDecodeState()

	frameID := uint32(73)
	endFrame := make([]byte, 4)
	binary.LittleEndian.PutUint32(endFrame, frameID)
	data := append(gfxTestPDU(cmdidCreateSurface, gfxTestCreateSurfaceBody(9, 2, 3)),
		gfxTestPDU(cmdidWireToSurface1, gfxTestWTS1Body(9, codecUncompressed, make([]byte, 24)))...)
	data = append(data, gfxTestPDU(cmdidEndFrame, endFrame)...)

	g.decodePDUs(data, decodeStateGeneration(state))

	if s := g.surfaces[9]; s == nil || s.width != 2 || s.height != 3 {
		t.Fatalf("control PDU was not processed while decode was disabled: %+v", s)
	}
	select {
	case ack := <-g.ackCh:
		defer ackPDUPool.Put(ack)
		if got := binary.LittleEndian.Uint16(ack[0:]); got != cmdidFrameAcknowledge {
			t.Fatalf("unexpected ACK command: %#x", got)
		}
		if got := binary.LittleEndian.Uint32(ack[12:]); got != frameID {
			t.Fatalf("unexpected ACK frame ID: %d", got)
		}
		if got := binary.LittleEndian.Uint32(ack[8:]); got == suspendFrameAcknowledge {
			t.Fatal("idle decode must not suspend server frame delivery")
		}
	default:
		t.Fatal("EndFrame was not acknowledged while decode was disabled")
	}
}

func TestDecodeGateQueueOverflowAckDoesNotSuspendServerWhileIdle(t *testing.T) {
	g := newDecodeGateTestHandler(nil)
	g.SetDecodeEnabled(false)
	g.applyRequestedDecodeState()

	frameID := uint32(81)
	endFrame := make([]byte, 4)
	binary.LittleEndian.PutUint32(endFrame, frameID)
	g.ackDroppedFrames(decodePkt{
		data:       gfxTestPDU(cmdidEndFrame, endFrame),
		generation: decodeStateGeneration(g.decodeState.Load()),
	})

	select {
	case ack := <-g.ackCh:
		defer ackPDUPool.Put(ack)
		if got := binary.LittleEndian.Uint32(ack[8:]); got == suspendFrameAcknowledge {
			t.Fatal("idle overflow ACK suspended server frame delivery")
		}
		if got := binary.LittleEndian.Uint32(ack[12:]); got != frameID {
			t.Fatalf("unexpected ACK frame ID: %d", got)
		}
	default:
		t.Fatal("idle overflow EndFrame was not acknowledged")
	}
}

func TestViewerOutputGateKeepsDecoderAndSuppressesBitmapCallback(t *testing.T) {
	var bitmapCalls atomic.Int32
	g := newDecodeGateTestHandler(func([]BitmapUpdate) { bitmapCalls.Add(1) })
	g.bitmapOutputEnabled.Store(true)
	g.surfaces[1] = &surface{
		width: 1, height: 1, format: pixelFormatXRGB8888,
		data: make([]byte, 4), mapped: true,
	}

	g.SetBitmapOutputEnabled(false)
	g.onWireToSurface1Decode(gfxTestWTS1Body(1, codecUncompressed, []byte{1, 2, 3, 4}), false, false)
	if got := bitmapCalls.Load(); got != 0 {
		t.Fatalf("viewer output disabled but published %d bitmap updates", got)
	}
	if !g.decodeAppliedEnabled {
		t.Fatal("viewer output gate disabled the shared decoder")
	}
	if got := g.surfaces[1].data; got[0] != 1 || got[1] != 2 || got[2] != 3 || got[3] != 4 {
		t.Fatalf("viewer output gate stopped surface decoding: %v", got)
	}

	g.SetBitmapOutputEnabled(true)
	g.onWireToSurface1Decode(gfxTestWTS1Body(1, codecUncompressed, []byte{5, 6, 7, 8}), false, false)
	if got := bitmapCalls.Load(); got != 1 {
		t.Fatalf("viewer output resumed with %d bitmap updates, want 1", got)
	}
}

func TestViewerOutputGateSkipsProgressiveRegionBuffers(t *testing.T) {
	var bitmapCalls atomic.Int32
	g := newDecodeGateTestHandler(func([]BitmapUpdate) { bitmapCalls.Add(1) })
	g.bitmapOutputEnabled.Store(true)
	g.surfaces[1] = &surface{
		width: 64, height: 64, format: pixelFormatXRGB8888,
		data: make([]byte, 64*64*4), mapped: true,
	}

	var poolGets atomic.Int32
	regionPool = sync.Pool{New: func() any {
		poolGets.Add(1)
		return []byte(nil)
	}}
	defer func() {
		regionPool = sync.Pool{New: func() any { return []byte(nil) }}
	}()

	g.SetBitmapOutputEnabled(false)
	g.onWireToSurface2Decode(gfxTestWTS2Body(1, codecProgressive,
		gfxTestProgressiveRegionBody(0, 0, 64, 64)), false, false)

	if got := poolGets.Load(); got != 0 {
		t.Fatalf("viewer output disabled but progressive region pool used %d times", got)
	}
	if got := bitmapCalls.Load(); got != 0 {
		t.Fatalf("viewer output disabled but progressive published %d bitmap updates", got)
	}
	if got := g.surfaces[1].data[:4]; got[0] != 128 || got[1] != 128 || got[2] != 128 || got[3] != 255 {
		t.Fatalf("progressive surface shadow was not updated: %v", got)
	}
}

func TestDecodeGateResumeRejectsOldGenerationAndRequestsOneKeyframe(t *testing.T) {
	oldBackend := h264Backend
	defer func() { h264Backend = oldBackend }()

	var created atomic.Int32
	h264Backend = &H264DecoderBackend{
		NewHW: func(chan<- struct{}) H264Decoder {
			created.Add(1)
			return &decodeGateTestDecoder{}
		},
	}

	var bitmapCalls atomic.Int32
	g := newDecodeGateTestHandler(func([]BitmapUpdate) { bitmapCalls.Add(1) })
	initialDecoder := &decodeGateTestDecoder{}
	g.h264dec = initialDecoder
	g.surfaces[1] = &surface{
		width: 1, height: 1, format: pixelFormatXRGB8888,
		data: make([]byte, 4), mapped: true,
	}

	var keyframeCalls atomic.Int32
	g.SetKeyframeRequestFunc(func() { keyframeCalls.Add(1) })
	oldGeneration := decodeStateGeneration(initialDecodeState)

	g.SetDecodeEnabled(false)
	disabledState := g.applyRequestedDecodeState()
	if decodeStateEnabled(disabledState) || g.h264dec != nil {
		t.Fatal("idle transition did not disable and release the main decoder")
	}
	if got := initialDecoder.closeCalls.Load(); got != 1 {
		t.Fatalf("idle transition closed main decoder %d times, want 1", got)
	}
	if !g.surfaces[1].shadowStale {
		t.Fatal("idle transition did not mark surface shadow stale")
	}

	reset := make([]byte, 12)
	binary.LittleEndian.PutUint32(reset[0:], 1920)
	binary.LittleEndian.PutUint32(reset[4:], 1080)
	g.onResetGraphics(reset)
	if g.h264dec != nil || created.Load() != 0 {
		t.Fatal("RESET_GRAPHICS recreated H.264 decoder while decode was disabled")
	}

	g.SetDecodeEnabled(true)
	resumedState := g.applyRequestedDecodeState()
	if !decodeStateEnabled(resumedState) || g.h264dec == nil {
		t.Fatal("resume did not create a fresh main decoder")
	}
	if got := created.Load(); got != 1 {
		t.Fatalf("resume created %d decoders, want 1", got)
	}
	if got := keyframeCalls.Load(); got != 1 {
		t.Fatalf("resume requested %d keyframes, want 1", got)
	}

	frameID := uint32(99)
	endFrame := make([]byte, 4)
	binary.LittleEndian.PutUint32(endFrame, frameID)
	data := append(gfxTestPDU(cmdidCreateSurface, gfxTestCreateSurfaceBody(1, 1, 1)),
		gfxTestPDU(cmdidWireToSurface1, gfxTestWTS1Body(1, codecUncompressed, []byte{7, 8, 9, 10}))...)
	data = append(data, gfxTestPDU(cmdidEndFrame, endFrame)...)
	g.decodePDUs(data, oldGeneration)

	if g.surfaces[1] == nil {
		t.Fatal("old-generation control PDU was not processed")
	}
	if got := bitmapCalls.Load(); got != 0 {
		t.Fatalf("old-generation packet published %d bitmap updates", got)
	}
	select {
	case ack := <-g.ackCh:
		ackPDUPool.Put(ack)
	default:
		t.Fatal("old-generation EndFrame was not acknowledged")
	}
}
