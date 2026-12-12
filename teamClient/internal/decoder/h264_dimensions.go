package decoder

import "errors"

// videoDimensions 同时保留 SPS 编码尺寸和裁剪后显示尺寸，1080p 的编码高度通常为 1088。
type videoDimensions struct{ width, height, codedWidth, codedHeight, cropX, cropY int }

// readDimensions 只解析 Annex-B 中的 SPS，不依赖分辨率固定或初始 SDP。
func readDimensions(annexB []byte) (videoDimensions, bool) {
	for offset := 0; offset < len(annexB); {
		start, prefix := findStartCode(annexB, offset)
		if start < 0 {
			break
		}
		end, _ := findStartCode(annexB, start+prefix)
		if end < 0 {
			end = len(annexB)
		}
		nal := annexB[start+prefix : end]
		if len(nal) > 1 && nal[0]&31 == 7 {
			if value, err := parseSPS(nal[1:]); err == nil {
				return value, true
			}
		}
		offset = end
	}
	return videoDimensions{}, false
}

// findStartCode 同时接受三字节与四字节 Annex-B 前缀。
func findStartCode(data []byte, offset int) (int, int) {
	for i := offset; i+2 < len(data); i++ {
		if data[i] != 0 || data[i+1] != 0 {
			continue
		}
		if data[i+2] == 1 {
			return i, 3
		}
		if i+3 < len(data) && data[i+2] == 0 && data[i+3] == 1 {
			return i, 4
		}
	}
	return -1, 0
}

// bitReader 将截断参数集转换为普通错误，所有 Exp-Golomb 循环均有上限。
type bitReader struct {
	data []byte
	bit  int
	err  error
}

// bits 以网络位序读取固定宽度字段。
func (b *bitReader) bits(count int) uint32 {
	if count < 0 || count > 32 || b.bit+count > len(b.data)*8 {
		b.err = errors.New("H.264 SPS 不完整")
		return 0
	}
	var value uint32
	for i := 0; i < count; i++ {
		value = value<<1 | uint32(b.data[b.bit/8]>>(7-b.bit%8)&1)
		b.bit++
	}
	return value
}

// ue 读取无符号 Exp-Golomb 码，并拒绝异常长度。
func (b *bitReader) ue() uint32 {
	zeros := 0
	for b.err == nil && b.bits(1) == 0 {
		zeros++
		if zeros > 30 {
			b.err = errors.New("H.264 SPS 数值过大")
			break
		}
	}
	if b.err != nil {
		return 0
	}
	return (uint32(1) << zeros) - 1 + b.bits(zeros)
}

// se 按 H.264 约定将 Exp-Golomb 映射为有符号值。
func (b *bitReader) se() int32 {
	value := b.ue()
	if value&1 != 0 {
		return int32((value + 1) / 2)
	}
	return -int32(value / 2)
}

// parseSPS 提取 4:2:0、4:2:2 和 4:4:4 的实际裁剪单位，并去掉防竞争字节。
func parseSPS(data []byte) (videoDimensions, error) {
	rbsp := make([]byte, 0, len(data))
	zeros := 0
	for _, value := range data {
		if zeros >= 2 && value == 3 {
			zeros = 0
			continue
		}
		rbsp = append(rbsp, value)
		if value == 0 {
			zeros++
		} else {
			zeros = 0
		}
	}
	b := &bitReader{data: rbsp}
	profile := b.bits(8)
	b.bits(16)
	b.ue()
	chroma, separate := uint32(1), uint32(0)
	switch profile {
	case 100, 110, 122, 244, 44, 83, 86, 118, 128, 138, 139, 134, 135:
		chroma = b.ue()
		if chroma > 3 {
			return videoDimensions{}, errors.New("H.264 SPS 色度格式无效")
		}
		if chroma == 3 {
			separate = b.bits(1)
		}
		b.ue()
		b.ue()
		b.bits(1)
		if b.bits(1) != 0 {
			count := 8
			if chroma == 3 {
				count = 12
			}
			for index := 0; index < count; index++ {
				if b.bits(1) != 0 {
					size := 16
					if index >= 6 {
						size = 64
					}
					skipScalingList(b, size)
				}
			}
		}
	}
	b.ue()
	switch order := b.ue(); order {
	case 0:
		b.ue()
	case 1:
		b.bits(1)
		b.se()
		b.se()
		count := b.ue()
		if count > 256 {
			return videoDimensions{}, errors.New("H.264 SPS 参考帧数量无效")
		}
		for i := uint32(0); i < count; i++ {
			b.se()
		}
	case 2:
	default:
		return videoDimensions{}, errors.New("H.264 SPS 图像顺序无效")
	}
	b.ue()
	b.bits(1)
	columns, rows := b.ue()+1, b.ue()+1
	frameOnly := b.bits(1)
	if frameOnly == 0 {
		b.bits(1)
	}
	b.bits(1)
	left, right, top, bottom := uint32(0), uint32(0), uint32(0), uint32(0)
	if b.bits(1) != 0 {
		left, right, top, bottom = b.ue(), b.ue(), b.ue(), b.ue()
	}
	if b.err != nil || columns > 1024 || rows > 1024 {
		return videoDimensions{}, errors.New("H.264 SPS 尺寸无效")
	}
	unitX, unitY := 1, 2-int(frameOnly)
	if separate == 0 && chroma != 0 {
		if chroma == 1 || chroma == 2 {
			unitX = 2
		}
		if chroma == 1 {
			unitY *= 2
		}
	}
	codedWidth, codedHeight := int(columns)*16, int(rows)*16*(2-int(frameOnly))
	width, height := codedWidth-(int(left)+int(right))*unitX, codedHeight-(int(top)+int(bottom))*unitY
	if width <= 0 || height <= 0 || width > 16384 || height > 16384 {
		return videoDimensions{}, errors.New("H.264 SPS 裁剪尺寸无效")
	}
	return videoDimensions{width: width, height: height, codedWidth: codedWidth, codedHeight: codedHeight, cropX: int(left) * unitX, cropY: int(top) * unitY}, nil
}

// skipScalingList 按增量重建规则跳过量化矩阵，不分配矩阵内存。
func skipScalingList(b *bitReader, size int) {
	last, next := int32(8), int32(8)
	for i := 0; i < size && b.err == nil; i++ {
		if next != 0 {
			next = (last + b.se() + 256) % 256
		}
		if next != 0 {
			last = next
		}
	}
}
