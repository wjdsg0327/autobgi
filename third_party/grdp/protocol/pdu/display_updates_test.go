package pdu

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/lunixbochs/struc"
	"github.com/nakagami/grdp/emission"
)

func TestClientEmitsTypedErrorInfo(t *testing.T) {
	tests := []struct {
		name       string
		code       uint32
		wantLogoff bool
	}{
		{name: "RPC initiated logoff", code: ERRINFO_RPC_INITIATED_LOGOFF, wantLogoff: true},
		{name: "logoff by user", code: ERRINFO_LOGOFF_BY_USER, wantLogoff: true},
		{name: "disconnected by other connection", code: ERRINFO_DISCONNECTED_BY_OTHER_CONNECTION, wantLogoff: false},
		{name: "unknown ErrorInfo", code: 0xDEADBEEF, wantLogoff: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := NewClient(newDecodeGateTransport())
			received := make(chan error, 1)
			client.On("error", func(err error) { received <- err })

			message := NewPDU(1001, NewDataPDU(&ErrorInfoDataPDU{ErrorInfo: test.code}, 0x12345678))
			client.recvPDU(message.serialize())

			select {
			case err := <-received:
				var infoErr *ErrorInfoError
				if !errors.As(err, &infoErr) {
					t.Fatalf("emitted error type = %T, want *ErrorInfoError", err)
				}
				if infoErr.Code != test.code {
					t.Fatalf("ErrorInfo code = 0x%08X, want 0x%08X", infoErr.Code, test.code)
				}
				if got := IsSessionLogoff(err); got != test.wantLogoff {
					t.Fatalf("IsSessionLogoff() = %v, want %v", got, test.wantLogoff)
				}
			default:
				t.Fatal("SET_ERROR_INFO_PDU did not emit an error")
			}
		})
	}
}

func TestIsSessionLogoffUsesErrorChain(t *testing.T) {
	err := fmt.Errorf("wrapped disconnect: %w", &ErrorInfoError{Code: ERRINFO_LOGOFF_BY_USER})
	if !IsSessionLogoff(err) {
		t.Fatal("wrapped logoff ErrorInfo was not recognized")
	}
	if IsSessionLogoff(errors.New("ordinary transport failure")) {
		t.Fatal("ordinary transport failure was recognized as a logoff")
	}
}

type decodeGateTransport struct {
	*emission.Emitter
	writes [][]byte
}

func newDecodeGateTransport() *decodeGateTransport {
	return &decodeGateTransport{Emitter: emission.NewEmitter()}
}

func (*decodeGateTransport) Read([]byte) (int, error) { return 0, io.EOF }
func (t *decodeGateTransport) Write(data []byte) (int, error) {
	t.writes = append(t.writes, append([]byte(nil), data...))
	return len(data), nil
}
func (*decodeGateTransport) Close() error { return nil }

func appendSurfaceBits(dst *bytes.Buffer, codecID uint8, bitmapData []byte) {
	_ = binary.Write(dst, binary.LittleEndian, uint16(CMDTYPE_SET_SURFACE_BITS))
	for range 4 {
		_ = binary.Write(dst, binary.LittleEndian, uint16(0))
	}
	dst.WriteByte(32)
	dst.WriteByte(0)
	dst.WriteByte(0)
	dst.WriteByte(codecID)
	_ = binary.Write(dst, binary.LittleEndian, uint16(1))
	_ = binary.Write(dst, binary.LittleEndian, uint16(1))
	_ = binary.Write(dst, binary.LittleEndian, uint32(len(bitmapData)))
	dst.Write(bitmapData)
}

func appendFrameMarker(dst *bytes.Buffer, action uint16, frameID uint32) {
	_ = binary.Write(dst, binary.LittleEndian, uint16(CMDTYPE_FRAME_MARKER))
	_ = binary.Write(dst, binary.LittleEndian, action)
	_ = binary.Write(dst, binary.LittleEndian, frameID)
}

func serializedDisplayUpdateBody(t *testing.T, enabled bool, width, height uint16) (*DataPDU, []byte) {
	t.Helper()
	dataPDU := NewDataPDU(newDisplayUpdatesPDU(enabled, width, height), 0x12345678)
	serialized := dataPDU.Serialize()
	headerSize, err := struc.Sizeof(dataPDU.Header)
	if err != nil {
		t.Fatalf("Share Data Header size: %v", err)
	}
	if len(serialized) < headerSize {
		t.Fatalf("serialized Data PDU length = %d, header length = %d", len(serialized), headerSize)
	}
	return dataPDU, serialized[headerSize:]
}

func decodeWrittenDataPDU(t *testing.T, written []byte) (*ShareDataHeader, []byte) {
	t.Helper()
	reader := bytes.NewReader(written)
	controlHeader := &ShareControlHeader{}
	if err := struc.Unpack(reader, controlHeader); err != nil {
		t.Fatalf("unpack share control header: %v", err)
	}
	if controlHeader.PDUType != PDUTYPE_DATAPDU {
		t.Fatalf("share control PDU type = 0x%x, want data PDU", controlHeader.PDUType)
	}
	dataHeader := &ShareDataHeader{}
	if err := struc.Unpack(reader, dataHeader); err != nil {
		t.Fatalf("unpack share data header: %v", err)
	}
	body, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read share data body: %v", err)
	}
	return dataHeader, body
}

func TestDisplayUpdatesSuppressWireFormatOmitsDesktopRectangle(t *testing.T) {
	dataPDU, body := serializedDisplayUpdateBody(t, false, 1920, 1080)
	if !bytes.Equal(body, []byte{0, 0, 0, 0}) {
		t.Fatalf("suppress output body = % x, want 4 zero bytes", body)
	}
	if dataPDU.Header.UncompressedLength != 8 {
		t.Fatalf("suppress output uncompressed length = %d, want 8", dataPDU.Header.UncompressedLength)
	}
}

func TestDisplayUpdatesResumeWireFormatIncludesDesktopRectangle(t *testing.T) {
	dataPDU, body := serializedDisplayUpdateBody(t, true, 1920, 1080)
	if len(body) != 12 {
		t.Fatalf("resume output body length = %d, want 12: % x", len(body), body)
	}
	if body[0] != 1 || !bytes.Equal(body[1:4], []byte{0, 0, 0}) {
		t.Fatalf("resume output flags = % x, want 01 00 00 00", body[:4])
	}
	if left, top := binary.LittleEndian.Uint16(body[4:6]), binary.LittleEndian.Uint16(body[6:8]); left != 0 || top != 0 {
		t.Fatalf("resume output origin = (%d,%d), want (0,0)", left, top)
	}
	if right, bottom := binary.LittleEndian.Uint16(body[8:10]), binary.LittleEndian.Uint16(body[10:12]); right != 1919 || bottom != 1079 {
		t.Fatalf("resume output extent = (%d,%d), want (1919,1079)", right, bottom)
	}
	if dataPDU.Header.UncompressedLength != 16 {
		t.Fatalf("resume output uncompressed length = %d, want 16", dataPDU.Header.UncompressedLength)
	}
}

func TestDisplayUpdatesResumeClampsEmptyDimensions(t *testing.T) {
	_, body := serializedDisplayUpdateBody(t, true, 0, 0)
	if right, bottom := binary.LittleEndian.Uint16(body[8:10]), binary.LittleEndian.Uint16(body[10:12]); right != 0 || bottom != 0 {
		t.Fatalf("empty-dimension resume extent = (%d,%d), want (0,0)", right, bottom)
	}
}

func TestDisplaySuppressionDisabledBlocksSuppressWrite(t *testing.T) {
	transport := newDecodeGateTransport()
	client := NewClient(transport)
	client.DisableDisplaySuppression()

	client.SetDisplayUpdates(false, 1920, 1080)

	if len(transport.writes) != 0 {
		t.Fatalf("transport writes = %d, want none", len(transport.writes))
	}
}

func TestForceRefreshWithDisplaySuppressionDisabledSendsRefreshRectOnly(t *testing.T) {
	transport := newDecodeGateTransport()
	client := NewClient(transport)
	client.DisableDisplaySuppression()

	client.SendForceRefresh(1920, 1080)

	if len(transport.writes) != 1 {
		t.Fatalf("transport writes = %d, want one refresh rectangle", len(transport.writes))
	}
	header, body := decodeWrittenDataPDU(t, transport.writes[0])
	if header.PDUType2 != PDUTYPE2_REFRESH_RECT {
		t.Fatalf("data PDU type = 0x%x, want refresh rectangle", header.PDUType2)
	}
	refresh := &RefreshRectPDU{}
	if err := struc.Unpack(bytes.NewReader(body), refresh); err != nil {
		t.Fatalf("unpack refresh rectangle: %v", err)
	}
	if refresh.NumberOfAreas != 1 || refresh.Left != 0 || refresh.Top != 0 || refresh.Right != 1919 || refresh.Bottom != 1079 {
		t.Fatalf("refresh rectangle = areas:%d (%d,%d)-(%d,%d), want areas:1 (0,0)-(1919,1079)",
			refresh.NumberOfAreas, refresh.Left, refresh.Top, refresh.Right, refresh.Bottom)
	}
}

func TestForceRefreshDefaultModeSendsSuppressThenAllow(t *testing.T) {
	transport := newDecodeGateTransport()
	client := NewClient(transport)

	client.SendForceRefresh(1920, 1080)

	if len(transport.writes) != 2 {
		t.Fatalf("transport writes = %d, want suppress and allow", len(transport.writes))
	}
	for i, written := range transport.writes {
		header, body := decodeWrittenDataPDU(t, written)
		if header.PDUType2 != PDUTYPE2_SUPPRESS_OUTPUT {
			t.Fatalf("write %d data PDU type = 0x%x, want suppress output", i, header.PDUType2)
		}
		if len(body) == 0 {
			t.Fatalf("write %d suppress output body is empty", i)
		}
		if want := byte(i); body[0] != want {
			t.Fatalf("write %d display update flag = %d, want %d", i, body[0], want)
		}
	}
}

func TestParseSurfaceCommandsDecodeDisabledSkipsPixelsAndKeepsFrameMarkers(t *testing.T) {
	oldDecodeRemoteFX := DecodeRemoteFX
	defer func() { DecodeRemoteFX = oldDecodeRemoteFX }()

	decodeCalls := 0
	DecodeRemoteFX = func([]byte, int, int) []byte {
		decodeCalls++
		return []byte{1, 2, 3, 4}
	}

	var payload bytes.Buffer
	appendSurfaceBits(&payload, 0, []byte{1, 2, 3, 4})
	appendSurfaceBits(&payload, 1, []byte{0xbb})
	appendSurfaceBits(&payload, 3, []byte{0xaa})
	appendFrameMarker(&payload, SURFCMD_FRAMEACTION_BEGIN, 40)
	appendFrameMarker(&payload, SURFCMD_FRAMEACTION_END, 41)

	result := parseSurfaceCommands(payload.Bytes(), false)
	if decodeCalls != 0 {
		t.Fatalf("RemoteFX decoder called %d times while decoding was disabled", decodeCalls)
	}
	if len(result.Rects) != 0 {
		t.Fatalf("decoded %d rectangles while decoding was disabled", len(result.Rects))
	}
	if len(result.FrameIDs) != 1 || result.FrameIDs[0] != 41 {
		t.Fatalf("frame IDs = %v, want [41]", result.FrameIDs)
	}

	var compatibilityPayload bytes.Buffer
	appendSurfaceBits(&compatibilityPayload, 3, []byte{0xaa})
	result = ParseSurfaceCommands(compatibilityPayload.Bytes())
	if decodeCalls != 1 {
		t.Fatalf("compatibility parser called decoder %d times, want 1", decodeCalls)
	}
	if len(result.Rects) != 1 {
		t.Fatalf("compatibility parser decoded %d rectangles, want 1", len(result.Rects))
	}
}

func TestRecvFastPathDecodeDisabledStillAcknowledgesSurfaceFrame(t *testing.T) {
	oldDecodeRemoteFX := DecodeRemoteFX
	defer func() { DecodeRemoteFX = oldDecodeRemoteFX }()

	decodeCalls := 0
	DecodeRemoteFX = func([]byte, int, int) []byte {
		decodeCalls++
		return []byte{1, 2, 3, 4}
	}

	transport := newDecodeGateTransport()
	client := NewClient(transport)
	if !client.decodeEnabled.Load() {
		t.Fatal("PDU decoding should be enabled by default")
	}
	client.SetDecodeEnabled(false)

	bitmapCalls := 0
	client.On("bitmap", func([]BitmapData) { bitmapCalls++ })

	var payload bytes.Buffer
	appendSurfaceBits(&payload, 3, []byte{0xaa})
	appendFrameMarker(&payload, SURFCMD_FRAMEACTION_END, 77)

	var fastPath bytes.Buffer
	fastPath.WriteByte(FASTPATH_UPDATETYPE_SURFCMDS | FASTPATH_FRAGMENT_SINGLE)
	_ = binary.Write(&fastPath, binary.LittleEndian, uint16(payload.Len()))
	fastPath.Write(payload.Bytes())
	client.RecvFastPath(0, fastPath.Bytes())

	if decodeCalls != 0 {
		t.Fatalf("RemoteFX decoder called %d times while decoding was disabled", decodeCalls)
	}
	if bitmapCalls != 0 {
		t.Fatalf("bitmap event emitted %d times while decoding was disabled", bitmapCalls)
	}
	if len(transport.writes) != 1 {
		t.Fatalf("transport writes = %d, want one frame acknowledgement", len(transport.writes))
	}
	written := transport.writes[0]
	if len(written) < 4 || binary.LittleEndian.Uint32(written[len(written)-4:]) != 77 {
		t.Fatalf("frame acknowledgement does not end with frame ID 77: % x", written)
	}
}
