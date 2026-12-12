package decoder

import (
	"encoding/binary"
	"errors"
	"sync"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
)

const (
	maxAccessUnitBytes = 32 << 20
	// 小窗口只等待短暂乱序和快速重传，不为正常顺序包增加一帧延迟。
	maxReorderPackets = 64
	reorderWait       = 20 * time.Millisecond
)

// bufferedRTPPacket 保留到达时刻，让多个缺口共享已经过去的等待时间。
type bufferedRTPPacket struct {
	packet     *rtp.Packet
	receivedAt time.Time
}

// H264Depacketizer 按 RTP 时间戳聚合访问单元，残缺帧及其 FU 状态绝不进入解码器。
type H264Depacketizer struct {
	mu                                       sync.Mutex
	packet                                   codecs.H264Packet
	buffer                                   []byte
	timestamp                                uint32
	sequence                                 uint16
	started, haveSequence, damaged, fragment bool
	fragmentNAL                              byte
	frameBytes                               int
	requestPLI                               func()
	lastPLI                                  time.Time
	pliInterval                              time.Duration
	now                                      func() time.Time
	awaitingKeyframe                         bool
	pending                                  map[uint16]bufferedRTPPacket
	pendingBytes                             int
	gapSince                                 time.Time
}

// NewH264Depacketizer 起流先等待完整 IDR，每两百毫秒至多请求一次关键帧。
func NewH264Depacketizer(requestPLI func()) *H264Depacketizer {
	return &H264Depacketizer{requestPLI: requestPLI, pliInterval: 200 * time.Millisecond, now: time.Now,
		awaitingKeyframe: true, pending: make(map[uint16]bufferedRTPPacket)}
}

// Push 在 Marker 或时间戳变更时输出完整帧；返回的切片不会被后续 RTP 包覆盖。
func (d *H264Depacketizer) Push(packet *rtp.Packet) ([][]byte, error) {
	if packet == nil {
		return nil, errors.New("RTP 包为空")
	}
	d.mu.Lock()
	frames, err, pli := d.push(packet)
	d.mu.Unlock()
	// 回调在锁外执行，允许调用者关闭会话或重设播放器而不会造成回入死锁。
	if pli && d.requestPLI != nil {
		d.requestPLI()
	}
	return frames, err
}

// RequireKeyframe 在原生解码失败时关闭参考链，已经积累的半帧也必须丢弃。
func (d *H264Depacketizer) RequireKeyframe() {
	d.mu.Lock()
	d.awaitingKeyframe = true
	if d.started {
		d.damageFrame()
	}
	pli := d.markLoss()
	d.mu.Unlock()
	if pli && d.requestPLI != nil {
		d.requestPLI()
	}
}

// Poll 让接收循环在没有新包时也能结束缺口等待，静止桌面不会无限卡住恢复。
func (d *H264Depacketizer) Poll() ([][]byte, error) {
	d.mu.Lock()
	frames, err, pli := d.drainPending(true)
	d.mu.Unlock()
	if pli && d.requestPLI != nil {
		d.requestPLI()
	}
	return frames, err
}

// push 只缓存超前包；正常包及补齐缺口的重传包立刻按序进入组帧器。
func (d *H264Depacketizer) push(packet *rtp.Packet) (frames [][]byte, err error, pli bool) {
	if !d.haveSequence {
		d.haveSequence, d.sequence = true, packet.SequenceNumber-1
	}
	distance := int16(packet.SequenceNumber - d.sequence)
	if distance <= 0 || d.pending[packet.SequenceNumber].packet != nil {
		return nil, nil, false
	}
	if distance > maxReorderPackets || d.pendingBytes+len(packet.Payload) > maxAccessUnitBytes {
		// 窗口溢出时重新定位，不能保留可能缺少首片的当前访问单元。
		d.pending = make(map[uint16]bufferedRTPPacket)
		d.pendingBytes = 0
		d.sequence = packet.SequenceNumber - 1
		pli = d.skipGap(packet)
	}
	d.pending[packet.SequenceNumber] = bufferedRTPPacket{packet: packet.Clone(), receivedAt: d.now()}
	d.pendingBytes += len(packet.Payload)
	frames, err, requested := d.drainPending(true)
	return frames, err, requested || pli
}

// drainPending 按连续序号消费，不把尚在短窗口内的缺口误判为丢包。
func (d *H264Depacketizer) drainPending(expire bool) (frames [][]byte, err error, pli bool) {
	for len(d.pending) > 0 {
		packet := d.pending[d.sequence+1].packet
		if packet == nil {
			// 每个缺口按后继缓存包的最早到达时刻计时，不能逐个重新等待或借用更老缺口的时长。
			d.gapSince = d.oldestPendingArrival()
			if !expire || d.now().Sub(d.gapSince) < reorderWait {
				break
			}
			packet = d.nearestPending()
			d.sequence = packet.SequenceNumber - 1
			pli = d.skipGap(packet) || pli
		}
		delete(d.pending, packet.SequenceNumber)
		d.pendingBytes -= len(packet.Payload)
		d.sequence = packet.SequenceNumber
		d.gapSince = time.Time{}
		units, unitErr, requested := d.consume(packet)
		frames = append(frames, units...)
		err = errors.Join(err, unitErr)
		pli = requested || pli
	}
	return
}

// oldestPendingArrival 只遍历至多六十四项，保留新缺口所需的完整快速重传窗口。
func (d *H264Depacketizer) oldestPendingArrival() time.Time {
	var oldest time.Time
	for _, pending := range d.pending {
		if oldest.IsZero() || pending.receivedAt.Before(oldest) {
			oldest = pending.receivedAt
		}
	}
	return oldest
}

// nearestPending 在最多六十四项中查找最早可恢复位置，兼容序列号自然回绕。
func (d *H264Depacketizer) nearestPending() *rtp.Packet {
	var nearest *rtp.Packet
	for _, pending := range d.pending {
		packet := pending.packet
		if nearest == nil || uint16(packet.SequenceNumber-d.sequence) < uint16(nearest.SequenceNumber-d.sequence) {
			nearest = packet
		}
	}
	return nearest
}

// skipGap 只允许新时间戳从完整 SPS 起重新组帧，其余缺口恢复位置所在整帧均丢弃。
func (d *H264Depacketizer) skipGap(packet *rtp.Packet) bool {
	// 参数集在访问单元的图像切片之前；从新时间戳的完整 SPS 起连续收齐可恢复后继 IDR。
	recoveryHead := packet.Timestamp != d.timestamp && startsCompleteSPS(packet.Payload)
	d.resetFrame()
	if !recoveryHead {
		d.started, d.timestamp, d.damaged = true, packet.Timestamp, true
	}
	d.gapSince = time.Time{}
	return d.markLoss()
}

// startsCompleteSPS 仅接受完整单 NAL 或 STAP-A 首项中的 SPS，FU 首片不能证明参数集已完整。
func startsCompleteSPS(payload []byte) bool {
	if len(payload) < 2 || payload[0]&0x80 != 0 {
		return false
	}
	if payload[0]&31 == 7 {
		return true
	}
	if payload[0]&31 != 24 || len(payload) < 4 {
		return false
	}
	length := int(binary.BigEndian.Uint16(payload[1:3]))
	return length >= 2 && length <= len(payload)-3 && payload[3]&0x80 == 0 && payload[3]&31 == 7
}

// consume 只处理有连续序号保证的包，Marker 是完整访问单元的提交边界。
func (d *H264Depacketizer) consume(packet *rtp.Packet) (frames [][]byte, err error, pli bool) {
	if d.started && packet.Timestamp != d.timestamp {
		// 未见尾包便切换时间戳属于异常访问单元，不能猜测其切片是否完整。
		pli = d.markLoss()
		d.resetFrame()
	}
	if !d.started {
		d.started, d.timestamp = true, packet.Timestamp
	}
	if !d.damaged {
		d.frameBytes += len(packet.Payload)
		if d.frameBytes > maxAccessUnitBytes {
			err = errors.New("H.264 访问单元超过大小限制")
		} else {
			err = d.validatePayload(packet.Payload)
		}
		if err == nil {
			var annexB []byte
			annexB, err = d.packet.Unmarshal(packet.Payload)
			if len(d.buffer)+len(annexB) > maxAccessUnitBytes {
				err = errors.New("H.264 访问单元超过大小限制")
			}
			if err == nil {
				d.buffer = append(d.buffer, annexB...)
			}
		}
		if err != nil {
			d.damageFrame()
			pli = d.markLoss() || pli
		}
	}
	if packet.Marker {
		if d.fragment {
			d.damaged = true
			pli = d.markLoss() || pli
			if err == nil {
				err = errors.New("H.264 FU-A 尚未结束")
			}
		}
		if !d.damaged && len(d.buffer) > 0 {
			if d.awaitingKeyframe && !completeIDR(d.buffer) {
				pli = d.markLoss() || pli
			} else {
				d.awaitingKeyframe = false
				frames = append(frames, append([]byte(nil), d.buffer...))
			}
		}
		d.resetFrame()
	}
	return
}

// completeIDR 确认带参数集的 IDR，使起流时漏掉访问单元前部的分片不能冒充完整关键帧。
func completeIDR(data []byte) bool {
	var idr, sps, pps bool
	for offset := 0; offset < len(data); {
		start, prefix := findStartCode(data, offset)
		if start < 0 || start+prefix >= len(data) {
			break
		}
		switch data[start+prefix] & 31 {
		case 5:
			idr = true
		case 7:
			sps = true
		case 8:
			pps = true
		}
		offset = start + prefix + 1
	}
	return idr && sps && pps
}

// damageFrame 立即释放残缺帧及 FU 缓冲，保留时间戳直到该帧尾包被消费。
func (d *H264Depacketizer) damageFrame() {
	d.damaged = true
	d.buffer = nil
	d.packet = codecs.H264Packet{}
	d.fragment = false
}

// validatePayload 补足 Pion 对 FU 起止与 STAP 尾部长度的严格校验，防止缺片拼成伪完整 NAL。
func (d *H264Depacketizer) validatePayload(payload []byte) error {
	if len(payload) == 0 || payload[0]&0x80 != 0 {
		return errors.New("H.264 RTP 载荷为空")
	}
	typeID := payload[0] & 31
	if typeID == 28 {
		if len(payload) < 3 || payload[1]&0x20 != 0 || payload[1]&31 == 0 || payload[1]&31 >= 24 {
			return errors.New("H.264 FU-A 头无效")
		}
		start, end := payload[1]&0x80 != 0, payload[1]&0x40 != 0
		if start && end || start == d.fragment {
			return errors.New("H.264 FU-A 起止顺序无效")
		}
		nal := payload[0]&0xe0 | payload[1]&31
		if !start && nal != d.fragmentNAL {
			return errors.New("H.264 FU-A 分片 NAL 类型不一致")
		}
		if start {
			d.fragment = true
			d.fragmentNAL = nal
		}
		if end {
			d.fragment = false
		}
		return nil
	}
	if d.fragment {
		return errors.New("H.264 FU-A 缺少结束片")
	}
	if typeID == 24 {
		for offset := 1; ; {
			if offset == len(payload) {
				if offset == 1 {
					return errors.New("H.264 STAP-A 为空")
				}
				return nil
			}
			if offset+2 > len(payload) {
				return errors.New("H.264 STAP-A 长度不完整")
			}
			length := int(binary.BigEndian.Uint16(payload[offset:]))
			offset += 2
			if length == 0 || offset+length > len(payload) {
				return errors.New("H.264 STAP-A NAL 长度无效")
			}
			if nested := payload[offset] & 31; nested == 0 || nested >= 24 || payload[offset]&0x80 != 0 {
				return errors.New("H.264 STAP-A 包含非法 NAL")
			}
			offset += length
		}
	}
	if typeID == 0 || typeID >= 24 {
		return errors.New("H.264 RTP NAL 类型不支持")
	}
	return nil
}

// markLoss 无论是否命中节流都关闭关键帧门禁，真正请求在释放锁后完成。
func (d *H264Depacketizer) markLoss() bool {
	d.awaitingKeyframe = true
	now := d.now()
	if !d.lastPLI.IsZero() && now.Sub(d.lastPLI) < d.pliInterval {
		return false
	}
	d.lastPLI = now
	return true
}

// resetFrame 不清空全局序列号及 PLI 节流，跨帧丢包仍可以被识别。
func (d *H264Depacketizer) resetFrame() {
	d.packet = codecs.H264Packet{}
	d.buffer = nil
	d.frameBytes = 0
	d.fragmentNAL = 0
	d.started, d.damaged, d.fragment = false, false, false
}

// Flush 丢弃没有 Marker 的末帧和待重排包，正常完整帧已在 Push 中及时交付。
func (d *H264Depacketizer) Flush() []byte {
	d.mu.Lock()
	pli := false
	if d.started || len(d.pending) > 0 {
		pli = d.markLoss()
	}
	d.resetFrame()
	d.pending = make(map[uint16]bufferedRTPPacket)
	d.pendingBytes = 0
	d.gapSince = time.Time{}
	d.mu.Unlock()
	if pli && d.requestPLI != nil {
		d.requestPLI()
	}
	return nil
}
