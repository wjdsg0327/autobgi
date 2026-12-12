package decoder

import (
	"errors"
	"time"
)

// copyNV12 依据完整编码平面定位 UV，再裁剪可见行，避免把 1088 行的末八行当作色度。
func copyNV12(data []byte, stride, sliceHeight int, dimensions videoDimensions) (NV12Frame, error) {
	width, height := dimensions.width, dimensions.height
	if width <= 0 || height <= 0 || width > 16384 || height > 16384 || stride <= 0 || stride > 65536 || sliceHeight < height+dimensions.cropY || sliceHeight > 32768 ||
		dimensions.cropX < 0 || dimensions.cropY < 0 || dimensions.cropX+((width+1)&^1) > stride || dimensions.cropX%2 != 0 || dimensions.cropY%2 != 0 {
		return NV12Frame{}, errors.New("NV12 输出尺寸、步长或裁剪范围无效")
	}
	uvRows := (height + 1) / 2
	uvOffset := stride * sliceHeight
	lastUV := uvOffset + (dimensions.cropY/2+uvRows-1)*stride + dimensions.cropX + ((width + 1) &^ 1)
	lastY := (dimensions.cropY+height-1)*stride + dimensions.cropX + width
	if lastY > len(data) || lastUV > len(data) {
		return NV12Frame{}, errors.New("NV12 输出缓冲小于真实平面尺寸")
	}
	frame := NV12Frame{Width: width, Height: height, YStride: stride, UVStride: stride, CapturedAt: time.Now(), Y: make([]byte, stride*height), UV: make([]byte, stride*uvRows)}
	for row := 0; row < height; row++ {
		source := (dimensions.cropY+row)*stride + dimensions.cropX
		copy(frame.Y[row*stride:row*stride+width], data[source:source+width])
	}
	for row := 0; row < uvRows; row++ {
		source := uvOffset + (dimensions.cropY/2+row)*stride + dimensions.cropX
		copy(frame.UV[row*stride:row*stride+((width+1)&^1)], data[source:source+((width+1)&^1)])
	}
	return frame, nil
}
