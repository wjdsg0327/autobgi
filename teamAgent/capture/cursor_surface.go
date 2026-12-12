package capture

import "errors"

// copyCursorSurface 在帧与光标临时 DIB 间复制裁剪区域，避免读写越界。
func copyCursorSurface(frame *Frame, pixels []byte, left, top, width, height int, toFrame bool) error {
	if frame == nil || width <= 0 || height <= 0 || width > 2048 || height > 2048 || len(pixels) < width*height*4 {
		return errors.New("光标表面尺寸或缓冲区无效")
	}
	if err := frame.Validate(); err != nil {
		return err
	}
	for y := 0; y < height; y++ {
		targetY := top + y
		if targetY < 0 || targetY >= frame.Height {
			continue
		}
		x0, x1 := 0, width
		if left < 0 {
			x0 = -left
		}
		if left+x1 > frame.Width {
			x1 = frame.Width - left
		}
		if x0 >= x1 {
			continue
		}
		for x := x0; x < x1; x++ {
			frameOffset := targetY*frame.Stride + (left+x)*4
			pixelsOffset := (y*width + x) * 4
			if toFrame {
				copy(frame.BGRA[frameOffset:frameOffset+4], pixels[pixelsOffset:pixelsOffset+4])
			} else {
				copy(pixels[pixelsOffset:pixelsOffset+4], frame.BGRA[frameOffset:frameOffset+4])
			}
		}
	}
	return nil
}
