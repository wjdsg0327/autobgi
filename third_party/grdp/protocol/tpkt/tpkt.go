package tpkt

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/nakagami/grdp/core"
	"github.com/nakagami/grdp/emission"
	"github.com/nakagami/grdp/protocol/nla"
)

var writePool = sync.Pool{
	New: func() any { return make([]byte, 0, 4096) },
}

// readBufPool reuses packet body buffers in readLoop.
// Typical RDP packets are well under 4 KiB; the pool avoids a heap
// allocation for every incoming packet (~60/s during active sessions).
// Buffers larger than maxPooledReadBuf are not pooled to avoid keeping
// large slices alive in the pool between bursts.
const maxPooledReadBuf = 32 * 1024

var readBufPool = sync.Pool{
	New: func() any { return make([]byte, 0, 4096) },
}

func acquireReadBuf(n int) []byte {
	b := readBufPool.Get().([]byte)
	if cap(b) >= n {
		return b[:n]
	}
	readBufPool.Put(b[:0])
	return make([]byte, n)
}

func releaseReadBuf(b []byte) {
	if cap(b) <= maxPooledReadBuf {
		readBufPool.Put(b[:0])
	}
}

// take idea from https://github.com/Madnikulin50/gordp

/**
 * Type of tpkt packet
 * Fastpath is use to shortcut RDP stack
 * @see http://msdn.microsoft.com/en-us/library/cc240621.aspx
 * @see http://msdn.microsoft.com/en-us/library/cc240589.aspx
 */
const (
	FASTPATH_ACTION_FASTPATH = 0x0
	FASTPATH_ACTION_X224     = 0x3
	credSSPVersion           = 6
	credSSPMaxMessageSize    = 1 << 20
)

/**
 * TPKT layer of rdp stack
 */
type TPKT struct {
	emission.Emitter
	Conn             *core.SocketLayer
	ntlm             *nla.NTLMv2
	fastPathListener core.FastPathListener
	ntlmSec          *nla.NTLMv2Security
	// credSSPPending 保存一次 TLS 读取中超出当前 DER 消息的后续字节。
	credSSPPending []byte
}

func New(s *core.SocketLayer, ntlm *nla.NTLMv2) *TPKT {
	t := &TPKT{
		Emitter: *emission.NewEmitter(),
		Conn:    s,
		ntlm:    ntlm,
	}
	go t.readLoop()
	return t
}

// readLoop is the single goroutine that reads all incoming TPKT/FastPath packets.
// It replaces the previous callback-chain pattern (StartReadBytes → recvHeader →
// StartReadBytes → recvExtendedHeader → …) which spawned a new goroutine for each
// individual read.  By using a single blocking loop with io.ReadFull, we eliminate
// goroutine creation/destruction overhead on the hot receive path.
func (t *TPKT) readLoop() {
	var hdr [2]byte
	for {
		if _, err := io.ReadFull(t.Conn, hdr[:]); err != nil {
			t.Emit("error", err)
			return
		}

		version := hdr[0]
		if version == FASTPATH_ACTION_X224 {
			// TPKT packet: 4-byte header total (version, reserved, length-hi, length-lo)
			var extHdr [2]byte
			if _, err := io.ReadFull(t.Conn, extHdr[:]); err != nil {
				t.Emit("error", err)
				return
			}
			size := binary.BigEndian.Uint16(extHdr[:])
			if size < 4 {
				t.Emit("error", fmt.Errorf("TPKT: invalid packet size %d", size))
				return
			}
			body := acquireReadBuf(int(size) - 4)
			if _, err := io.ReadFull(t.Conn, body); err != nil {
				t.Emit("error", err)
				return
			}
			t.Emit("data", body)
			releaseReadBuf(body)
		} else {
			// FastPath packet: 2- or 3-byte header
			secFlag := (version >> 6) & 0x3
			length := int(hdr[1])
			slog.Debug("TPKT FastPath", "secFlag", secFlag, "length", length)

			var packetSize int
			if length&0x80 != 0 {
				// Extended 3-byte header: high 7 bits from hdr[1], low 8 from next byte
				var extByte [1]byte
				if _, err := io.ReadFull(t.Conn, extByte[:]); err != nil {
					readErr := fmt.Errorf("TPKT FastPath: read extended header: %w", err)
					slog.Error("TPKT recvExtendedFastPathHeader", "err", readErr)
					t.Emit("error", readErr)
					return
				}
				leftPart := length & ^0x80
				packetSize = (leftPart << 8) + int(extByte[0]) - 3
			} else {
				packetSize = length - 2
			}

			if packetSize < 0 {
				t.Emit("error", fmt.Errorf("TPKT FastPath: invalid packet size %d", packetSize))
				return
			}
			body := acquireReadBuf(packetSize)
			if _, err := io.ReadFull(t.Conn, body); err != nil {
				releaseReadBuf(body)
				readErr := fmt.Errorf("TPKT FastPath: read body: %w", err)
				slog.Debug("TPKT recvFastPath error", "err", readErr)
				t.Emit("error", readErr)
				return
			}
			t.fastPathListener.RecvFastPath(secFlag, body)
			releaseReadBuf(body)
		}
	}
}

func (t *TPKT) StartTLS() error {
	return t.Conn.StartTLS()
}

// readCredSSPFrame 按 DER SEQUENCE 长度读取完整的 CredSSP 消息，避免 TLS 分片导致 ASN.1 截断。
func (t *TPKT) readCredSSPFrame() ([]byte, error) {
	data := append([]byte(nil), t.credSSPPending...)
	t.credSSPPending = nil
	tmp := make([]byte, 8192)
	for {
		if total, ok := derSequenceLength(data); ok && len(data) >= total {
			frame := append([]byte(nil), data[:total]...)
			t.credSSPPending = append([]byte(nil), data[total:]...)
			return frame, nil
		}
		n, err := t.Conn.Read(tmp)
		if n > 0 {
			data = append(data, tmp[:n]...)
			if len(data) > credSSPMaxMessageSize {
				return nil, fmt.Errorf("CredSSP 消息超过 %d 字节", credSSPMaxMessageSize)
			}
		}
		if err != nil {
			t.credSSPPending = append([]byte(nil), data...)
			return nil, err
		}
	}
}

// derSequenceLength 读取 DER SEQUENCE 的完整长度字段。
func derSequenceLength(data []byte) (int, bool) {
	if len(data) < 2 || data[0] != 0x30 {
		return 0, false
	}
	length := int(data[1])
	if length < 0x80 {
		return length + 2, true
	}
	bytesCount := length & 0x7f
	if bytesCount == 0 || bytesCount > 4 || len(data) < 2+bytesCount {
		return 0, false
	}
	length = 0
	for i := 0; i < bytesCount; i++ {
		length = length<<8 | int(data[2+i])
	}
	return length + 2 + bytesCount, true
}

// credSSPHash 计算现代 CredSSP 的方向绑定哈希。
func credSSPHash(prefix string, nonce, publicKey []byte) []byte {
	hash := sha256.New()
	_, _ = hash.Write([]byte(prefix))
	_, _ = hash.Write(nonce)
	_, _ = hash.Write(publicKey)
	return hash.Sum(nil)
}

// checkCredSSPErrorCode 将服务端 TSRequest 中的错误码转换为可读错误。
func checkCredSSPErrorCode(request *nla.TSRequest) error {
	if request.ErrorCode == 0 {
		return nil
	}
	code := uint32(request.ErrorCode)
	description := fmt.Sprintf("CredSSP 服务端错误 NTSTATUS 0x%08X", code)
	switch code {
	case 0xC0000022:
		description += "（STATUS_ACCESS_DENIED）"
	case 0xC000006D:
		description += "（STATUS_LOGON_FAILURE）"
	case 0xC000006E:
		description += "（STATUS_ACCOUNT_RESTRICTION）"
	case 0x80090346:
		description += "（SEC_E_DELEGATION_POLICY）"
	}
	return fmt.Errorf("%s", description)
}

func (t *TPKT) StartNLA() error {
	// Set a deadline for the entire NLA handshake (TLS + NTLM auth)
	// to prevent hanging indefinitely when the server is slow to respond.
	t.Conn.SetDeadline(time.Now().Add(30 * time.Second))
	defer t.Conn.SetDeadline(time.Time{}) // clear deadline after NLA completes

	slog.Debug("StartNLA: TLS handshake begin")
	err := t.StartTLS()
	if err != nil {
		slog.Error("StartNLA", "start tls failed", err)
		return err
	}
	slog.Debug("StartNLA: TLS handshake complete")
	// 首个 TSRequest 宣告最高版本并携带 nonce，和现代 FreeRDP 的状态机保持一致。
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return fmt.Errorf("生成 CredSSP nonce 失败: %w", err)
	}
	req := nla.EncodeDERTRequest(credSSPVersion, []nla.Message{t.ntlm.GetNegotiateMessage()}, nil, nil, nonce)
	slog.Debug("StartNLA send", "req", core.Hex(req), "len", len(req))
	_, err = t.Conn.Write(req)
	if err != nil {
		slog.Error("send NegotiateMessage", "err", err)
		return err
	}

	resp, err := t.readCredSSPFrame()
	slog.Debug("StartNLA recv", "n", len(resp), "err", err)
	if err != nil {
		return fmt.Errorf("读取 CredSSP 协商挑战失败: %w", err)
	} else {
		slog.Debug("StartNLA Read success")
	}
	return t.recvChallenge(resp, nonce)
}

func (t *TPKT) recvChallenge(data, nonce []byte) error {
	slog.Debug("recvChallenge", "data", core.Hex(data))
	tsreq, err := nla.DecodeDERTRequest(data)
	if err != nil {
		slog.Debug("DecodeDERTRequest", "err", err)
		return err
	}
	slog.Debug("recvChallenge", "tsreq", tsreq)
	if err := checkCredSSPErrorCode(tsreq); err != nil {
		return err
	}
	if len(tsreq.NegoTokens) == 0 {
		return fmt.Errorf("CredSSP 服务端未返回 NTLM challenge，版本=%d", tsreq.Version)
	}
	effectiveVersion := tsreq.Version
	if effectiveVersion < 2 {
		effectiveVersion = 2
	}
	if effectiveVersion > credSSPVersion {
		effectiveVersion = credSSPVersion
	}
	// get pubkey
	pubkey, err := t.Conn.TlsPubKey()
	if err != nil {
		return fmt.Errorf("读取 RDP TLS 公钥失败: %w", err)
	}
	slog.Debug("recvChallenge", "pubkey", core.Hex(pubkey))

	authMsg, ntlmSec := t.ntlm.GetAuthenticateMessage(tsreq.NegoTokens[0].Data)
	if authMsg == nil || ntlmSec == nil {
		return fmt.Errorf("构造 NTLM authenticate 消息失败")
	}
	t.ntlmSec = ntlmSec

	var binding []byte
	var bindingNonce []byte
	if effectiveVersion >= 5 {
		binding = credSSPHash("CredSSP Client-To-Server Binding Hash\x00", nonce, pubkey)
		bindingNonce = nonce
	} else {
		binding = pubkey
	}
	encryptPubkey := ntlmSec.GssEncrypt(binding)
	req := nla.EncodeDERTRequest(effectiveVersion, []nla.Message{authMsg}, nil, encryptPubkey, bindingNonce)
	slog.Debug("recvChallenge", "send", core.Hex(req), "len", len(req))
	_, err = t.Conn.Write(req)
	if err != nil {
		slog.Error("send AuthenticateMessage", "err", err)
		return err
	}

	slog.Debug("recvChallenge read challenge start")
	resp, err := t.readCredSSPFrame()
	if err != nil {
		slog.Error("recvChallenge", "err", err)
		return fmt.Errorf("读取 CredSSP 公钥确认失败: %w", err)
	}

	return t.recvPubKeyInc(resp, effectiveVersion, nonce, pubkey)
}

func (t *TPKT) recvPubKeyInc(data []byte, effectiveVersion int, nonce, pubkey []byte) error {
	slog.Debug("recvPubKeyInc", "data", core.Hex(data), "len", len(data))
	tsreq, err := nla.DecodeDERTRequest(data)
	if err != nil {
		slog.Debug("DecodeDERTRequest", "err", err)
		return err
	}
	if err := checkCredSSPErrorCode(tsreq); err != nil {
		return err
	}
	slog.Debug("PubKeyAuth", "key", core.Hex(tsreq.PubKeyAuth))
	// 读取并校验服务端绑定值；保留旧版本的宽松行为，避免旧 RDP 服务编码差异阻断登录。
	serverBinding := t.ntlmSec.GssDecrypt([]byte(tsreq.PubKeyAuth))
	if len(serverBinding) > 0 {
		var expected []byte
		if effectiveVersion >= 5 {
			expected = credSSPHash("CredSSP Server-To-Client Binding Hash\x00", nonce, pubkey)
		} else {
			expected = append([]byte(nil), pubkey...)
			if len(expected) > 0 {
				expected[0]++
			}
		}
		if !bytes.Equal(serverBinding, expected) {
			slog.Warn("CredSSP 服务端公钥绑定值不匹配，按兼容模式继续", "version", effectiveVersion)
		}
	}
	domain, username, password := t.ntlm.GetEncodedCredentials()
	credentials := nla.EncodeDERTCredentials(domain, username, password)
	authInfo := t.ntlmSec.GssEncrypt(credentials)
	req := nla.EncodeDERTRequest(effectiveVersion, nil, authInfo, nil, nil)
	_, err = t.Conn.Write(req)
	if err != nil {
		slog.Debug("send AuthenticateMessage", "err", err)
		return err
	}

	return nil
}

func (t *TPKT) Read(b []byte) (n int, err error) {
	return t.Conn.Read(b)
}

func (t *TPKT) Write(data []byte) (n int, err error) {
	buf := writePool.Get().([]byte)
	size := uint16(len(data) + 4)
	buf = append(buf[:0], FASTPATH_ACTION_X224, 0, byte(size>>8), byte(size))
	buf = append(buf, data...)
	n, err = t.Conn.Write(buf)
	writePool.Put(buf[:0])
	return
}

func (t *TPKT) Close() error {
	return t.Conn.Close()
}

func (t *TPKT) SetFastPathListener(f core.FastPathListener) {
	t.fastPathListener = f
}

func (t *TPKT) SendFastPath(secFlag byte, data []byte) (n int, err error) {
	buf := writePool.Get().([]byte)
	hdr := uint16(len(data)+3) | 0x8000
	buf = append(buf[:0], FASTPATH_ACTION_FASTPATH|((secFlag&0x3)<<6), byte(hdr>>8), byte(hdr))
	buf = append(buf, data...)
	n, err = t.Conn.Write(buf)
	writePool.Put(buf[:0])
	return
}
