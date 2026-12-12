package grdp

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nakagami/grdp/core"
	"github.com/nakagami/grdp/emission"
	"github.com/nakagami/grdp/protocol/pdu"
	"github.com/nakagami/grdp/protocol/t125"
	"github.com/nakagami/grdp/protocol/tpkt"
)

type decodeTestTransport struct {
	*emission.Emitter
	writes [][]byte
}

func newDecodeTestTransport() *decodeTestTransport {
	return &decodeTestTransport{Emitter: emission.NewEmitter()}
}

func (*decodeTestTransport) Read([]byte) (int, error) { return 0, io.EOF }
func (t *decodeTestTransport) Write(data []byte) (int, error) {
	t.writes = append(t.writes, append([]byte(nil), data...))
	return len(data), nil
}
func (*decodeTestTransport) Close() error { return nil }

type blockingRefreshTransport struct {
	*emission.Emitter
	writeStarted chan struct{}
	releaseWrite chan struct{}
}

func (*blockingRefreshTransport) Read([]byte) (int, error) { return 0, io.EOF }
func (t *blockingRefreshTransport) Write(data []byte) (int, error) {
	close(t.writeStarted)
	<-t.releaseWrite
	return len(data), nil
}
func (*blockingRefreshTransport) Close() error { return nil }

func TestSetDisplayUpdatesIsRetainedBeforeLogin(t *testing.T) {
	client := NewRdpClient("127.0.0.1:3389", 1920, 1080, nil)
	if !client.displayUpdates.Load() {
		t.Fatal("display updates should be enabled by default")
	}
	client.SetDisplayUpdates(false)
	if client.displayUpdates.Load() {
		t.Fatal("disabled display update state was not retained")
	}
	client.SetDisplayUpdates(true)
	if !client.displayUpdates.Load() {
		t.Fatal("enabled display update state was not retained")
	}
}

func TestGraphicsDecodeStateIsRetainedBeforeLogin(t *testing.T) {
	client := NewRdpClient("127.0.0.1:3389", 1920, 1080, nil)
	if !client.graphicsDecodeEnabled.Load() {
		t.Fatal("graphics decoding should be enabled by default")
	}

	client.SetGraphicsDecodeEnabled(false)
	if client.graphicsDecodeEnabled.Load() {
		t.Fatal("disabled graphics decode state was not retained")
	}

	client.SetGraphicsDecodeEnabled(true)
	if !client.graphicsDecodeEnabled.Load() {
		t.Fatal("enabled graphics decode state was not retained")
	}
}

func TestViewerOutputGateKeepsRDPGFXDecodeAndGatesLegacyDecode(t *testing.T) {
	client := NewRdpClient("127.0.0.1:3389", 1920, 1080, nil)
	client.SetViewerOutputEnabled(false)
	if client.viewerOutputEnabled.Load() {
		t.Fatal("viewer output state was not disabled")
	}
	if client.legacyBitmapDecodeEnabled() {
		t.Fatal("legacy bitmap decode remained enabled without a viewer")
	}
	if !client.graphicsDecodeEnabled.Load() {
		t.Fatal("disabling viewer output also disabled the shared RDPGFX decoder")
	}

	client.SetViewerOutputEnabled(true)
	if !client.viewerOutputEnabled.Load() {
		t.Fatal("viewer output state did not resume")
	}
	if !client.legacyBitmapDecodeEnabled() {
		t.Fatal("legacy bitmap decode did not resume with the viewer")
	}
}

func TestRequestRefreshSendsRefreshRectWithoutSuppressOutput(t *testing.T) {
	transport := newDecodeTestTransport()
	pduClient := pdu.NewClient(transport)
	client := NewRdpClient("127.0.0.1:3389", 1920, 1080, nil)
	client.displayPDU.Store(pduClient)
	client.eventReady.Store(true)

	client.RequestRefresh()

	if len(transport.writes) != 1 {
		t.Fatalf("refresh writes = %d, want 1", len(transport.writes))
	}
	written := transport.writes[0]
	if len(written) < 30 {
		t.Fatalf("refresh PDU too short: %d", len(written))
	}
	// Share Control Header 为 6 字节，Share Data Header 的 PDUType2 位于偏移 14。
	if got := written[14]; got != pdu.PDUTYPE2_REFRESH_RECT {
		t.Fatalf("PDUType2 = %#x, want RefreshRect %#x", got, pdu.PDUTYPE2_REFRESH_RECT)
	}
	if got := binary.LittleEndian.Uint16(written[len(written)-4 : len(written)-2]); got != 1919 {
		t.Fatalf("refresh right = %d, want 1919", got)
	}
	if got := binary.LittleEndian.Uint16(written[len(written)-2:]); got != 1079 {
		t.Fatalf("refresh bottom = %d, want 1079", got)
	}
}

func TestRequestRefreshDoesNotHoldDisplayLockDuringNetworkWrite(t *testing.T) {
	transport := &blockingRefreshTransport{
		Emitter:      emission.NewEmitter(),
		writeStarted: make(chan struct{}),
		releaseWrite: make(chan struct{}),
	}
	client := NewRdpClient("127.0.0.1:3389", 1920, 1080, nil)
	client.displayPDU.Store(pdu.NewClient(transport))
	client.eventReady.Store(true)

	refreshDone := make(chan struct{})
	go func() {
		client.RequestRefresh()
		close(refreshDone)
	}()
	select {
	case <-transport.writeStarted:
	case <-time.After(time.Second):
		t.Fatal("refresh network write did not start")
	}

	lockAcquired := make(chan struct{})
	go func() {
		client.displayMu.Lock()
		client.displayMu.Unlock()
		close(lockAcquired)
	}()
	select {
	case <-lockAcquired:
	case <-time.After(time.Second):
		t.Fatal("refresh held display lock during network write")
	}
	close(transport.releaseWrite)
	select {
	case <-refreshDone:
	case <-time.After(time.Second):
		t.Fatal("refresh did not finish after network write was released")
	}
}

func TestOnBitmapSkipsDecompressionWhenGraphicsDecodeDisabled(t *testing.T) {
	client := NewRdpClient("127.0.0.1:3389", 1920, 1080, nil)
	client.SetGraphicsDecodeEnabled(false)
	client.pdu = pdu.NewClient(newDecodeTestTransport())

	poolGets := 0
	client.decompressPool = sync.Pool{New: func() any {
		poolGets++
		return []uint8(nil)
	}}
	paintCalls := 0
	client.OnBitmap(func([]Bitmap) { paintCalls++ })

	client.pdu.Emit("bitmap", []pdu.BitmapData{{
		Width:            1,
		Height:           1,
		BitsPerPixel:     32,
		Flags:            pdu.BITMAP_COMPRESSION,
		BitmapDataStream: []byte{0},
	}})

	if poolGets != 0 {
		t.Fatalf("decompression pool used %d times while decoding was disabled", poolGets)
	}
	if paintCalls != 0 {
		t.Fatalf("paint callback called %d times while decoding was disabled", paintCalls)
	}
}

func TestOnBitmapSkipsDecompressionWithoutViewerOutput(t *testing.T) {
	client := NewRdpClient("127.0.0.1:3389", 1920, 1080, nil)
	client.SetViewerOutputEnabled(false)
	client.pdu = pdu.NewClient(newDecodeTestTransport())

	poolGets := 0
	client.decompressPool = sync.Pool{New: func() any {
		poolGets++
		return []uint8(nil)
	}}
	paintCalls := 0
	client.OnBitmap(func([]Bitmap) { paintCalls++ })

	client.pdu.Emit("bitmap", []pdu.BitmapData{{
		Width:            1,
		Height:           1,
		BitsPerPixel:     32,
		Flags:            pdu.BITMAP_COMPRESSION,
		BitmapDataStream: []byte{0},
	}})

	if poolGets != 0 {
		t.Fatalf("decompression pool used %d times without viewer output", poolGets)
	}
	if paintCalls != 0 {
		t.Fatalf("paint callback called %d times without viewer output", paintCalls)
	}
}

func TestTPKTEmitsErrorForTruncatedFastPath(t *testing.T) {
	tests := []struct {
		name        string
		packet      []byte
		wantCause   error
		wantContext string
	}{
		{
			name:        "扩展头读取中断",
			packet:      []byte{tpkt.FASTPATH_ACTION_FASTPATH, 0x80},
			wantCause:   io.EOF,
			wantContext: "read extended header",
		},
		{
			name:        "正文读取中断",
			packet:      []byte{tpkt.FASTPATH_ACTION_FASTPATH, 0x80, 0x07, 0xaa, 0xbb},
			wantCause:   io.ErrUnexpectedEOF,
			wantContext: "read body",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clientConn, serverConn := net.Pipe()
			t.Cleanup(func() {
				_ = clientConn.Close()
				_ = serverConn.Close()
			})

			transport := tpkt.New(core.NewSocketLayer(clientConn, ""), nil)
			errCh := make(chan error, 1)
			transport.On("error", func(err error) {
				errCh <- err
			})

			if _, err := serverConn.Write(tt.packet); err != nil {
				t.Fatalf("写入测试数据失败: %v", err)
			}
			if err := serverConn.Close(); err != nil {
				t.Fatalf("关闭服务端连接失败: %v", err)
			}

			select {
			case err := <-errCh:
				if !errors.Is(err, tt.wantCause) {
					t.Fatalf("错误原因不匹配: got %v, want %v", err, tt.wantCause)
				}
				if !strings.Contains(err.Error(), tt.wantContext) {
					t.Fatalf("错误缺少读取阶段上下文: %v", err)
				}
			case <-time.After(time.Second):
				t.Fatal("FastPath 读取中断后未触发 error 事件")
			}
		})
	}
}

func TestDecodeDisconnectProviderUltimatumReason(t *testing.T) {
	tests := []struct {
		name   string
		first  byte
		second byte
		want   t125.DisconnectProviderUltimatumReason
	}{
		{name: "domain disconnected", first: 0x20, second: 0x00, want: t125.DisconnectReasonDomainDisconnected},
		{name: "provider initiated", first: 0x20, second: 0x80, want: t125.DisconnectReasonProviderInitiated},
		{name: "token purged", first: 0x21, second: 0x00, want: t125.DisconnectReasonTokenPurged},
		{name: "user requested", first: 0x21, second: 0x80, want: t125.DisconnectReasonUserRequested},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := t125.DecodeDisconnectProviderUltimatumReason(test.first, test.second); got != test.want {
				t.Fatalf("reason = %v, want %v", got, test.want)
			}
		})
	}

	err := &t125.DisconnectProviderUltimatumError{Reason: t125.DisconnectReasonUserRequested}
	if !errors.Is(err, t125.ErrDisconnectProviderUltimatum) {
		t.Fatalf("errors.Is(%v, ErrDisconnectProviderUltimatum) = false", err)
	}
	if !t125.IsUserRequestedDisconnect(err) {
		t.Fatalf("IsUserRequestedDisconnect(%v) = false", err)
	}
}
