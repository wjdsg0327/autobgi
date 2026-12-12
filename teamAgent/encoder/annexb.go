package encoder

import (
	"bytes"
	"encoding/binary"
	"errors"
)

// normalizeAnnexB 兼容系统编码器的 Annex-B 和四字节 AVCC 长度前缀码流。
func normalizeAnnexB(data []byte) ([]byte, error) {
	if bytes.HasPrefix(data, []byte{0, 0, 1}) || bytes.HasPrefix(data, []byte{0, 0, 0, 1}) {
		return append([]byte(nil), data...), nil
	}
	var output []byte
	for len(data) > 0 {
		if len(data) < 4 {
			return nil, errors.New("H.264 NAL 长度前缀不完整")
		}
		length := int(binary.BigEndian.Uint32(data[:4]))
		data = data[4:]
		if length <= 0 || length > len(data) {
			return nil, errors.New("H.264 NAL 长度越界")
		}
		output = append(output, 0, 0, 0, 1)
		output = append(output, data[:length]...)
		data = data[length:]
	}
	return output, nil
}

// normalizeSequenceHeader 提取 AVCDecoderConfigurationRecord 中的 SPS/PPS，不把容器头写入 RTP。
func normalizeSequenceHeader(data []byte) ([]byte, error) {
	if len(data) == 0 || data[0] != 1 {
		return normalizeAnnexB(data)
	}
	if len(data) < 7 {
		return nil, errors.New("H.264 AVC 配置头不完整")
	}
	position, count := 6, int(data[5]&31)
	var output []byte
	for group := 0; group < 2; group++ {
		for index := 0; index < count; index++ {
			if position+2 > len(data) {
				return nil, errors.New("H.264 序列参数长度缺失")
			}
			length := int(binary.BigEndian.Uint16(data[position : position+2]))
			position += 2
			if length <= 0 || position+length > len(data) {
				return nil, errors.New("H.264 序列参数越界")
			}
			output = append(output, 0, 0, 0, 1)
			output = append(output, data[position:position+length]...)
			position += length
		}
		if group == 0 {
			if position >= len(data) {
				return nil, errors.New("H.264 PPS 数量缺失")
			}
			count = int(data[position])
			position++
		}
	}
	return output, nil
}

// inspectNALs 保留关键帧和序列头，以便 PLI 后接收方可独立解码下一张画面。
func inspectNALs(data []byte) (bool, []byte) {
	keyframe := false
	var headers []byte
	for position := 0; position+3 < len(data); {
		start, prefix := findStartCode(data, position)
		if start < 0 || start+prefix >= len(data) {
			break
		}
		end, _ := findStartCode(data, start+prefix)
		if end < 0 {
			end = len(data)
		}
		nalType := data[start+prefix] & 31
		if nalType == 5 {
			keyframe = true
		}
		if nalType == 7 || nalType == 8 {
			headers = append(headers, 0, 0, 0, 1)
			headers = append(headers, data[start+prefix:end]...)
		}
		position = end
	}
	return keyframe, headers
}

// missingParameterSets 保留分开输出的 SPS/PPS，只给当前画面补齐缺失类型，避免 PLI 后解码失败。
func missingParameterSets(data, cached []byte) []byte {
	sps, pps := parameterSetsByType(data)
	cachedSPS, cachedPPS := parameterSetsByType(cached)
	var missing []byte
	if len(sps) == 0 {
		missing = append(missing, cachedSPS...)
	}
	if len(pps) == 0 {
		missing = append(missing, cachedPPS...)
	}
	return missing
}

// mergeParameterSets 将最新参数按 SPS、PPS 顺序缓存，保留本次样本未带出的另一类型。
func mergeParameterSets(data, cached []byte) []byte {
	sps, pps := parameterSetsByType(data)
	cachedSPS, cachedPPS := parameterSetsByType(cached)
	if len(sps) == 0 {
		sps = cachedSPS
	}
	if len(pps) == 0 {
		pps = cachedPPS
	}
	return append(sps, pps...)
}

// parameterSetsByType 不依赖编码器的 NAL 排列顺序，并保留同类型的多个参数集。
func parameterSetsByType(data []byte) (sps, pps []byte) {
	for position := 0; position+3 < len(data); {
		start, prefix := findStartCode(data, position)
		if start < 0 || start+prefix >= len(data) {
			break
		}
		end, _ := findStartCode(data, start+prefix)
		if end < 0 {
			end = len(data)
		}
		switch data[start+prefix] & 31 {
		case 7:
			sps = append(sps, 0, 0, 0, 1)
			sps = append(sps, data[start+prefix:end]...)
		case 8:
			pps = append(pps, 0, 0, 0, 1)
			pps = append(pps, data[start+prefix:end]...)
		}
		position = end
	}
	return sps, pps
}

// findStartCode 同时接受三字节和四字节起始码，不误把 NAL 正文切开。
func findStartCode(data []byte, position int) (int, int) {
	for index := position; index+2 < len(data); index++ {
		if data[index] != 0 || data[index+1] != 0 {
			continue
		}
		if data[index+2] == 1 {
			return index, 3
		}
		if index+3 < len(data) && data[index+2] == 0 && data[index+3] == 1 {
			return index, 4
		}
	}
	return -1, 0
}
