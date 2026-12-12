package encoder

import "auto-bgi/teamAgent/capture"

// bgraToNV12 按 BT.601 有限范围转换，偶数填充保证 4:2:0 色度块不会越界。
func bgraToNV12(frame capture.Frame, width, height int) []byte {
	pixels := make([]byte, width*height*3/2)
	// 先限定可直接读取的偶数区域；常见 1080p 整帧只走此路径，每个像素仅读一次。
	innerWidth, innerHeight := min(frame.Width, width)&^1, min(frame.Height, height)&^1
	_ = frame.BGRA[(frame.Height-1)*frame.Stride+frame.Width*4-1]
	_ = pixels[len(pixels)-1]
	for y := 0; y < innerHeight; y += 2 {
		row0 := frame.BGRA[y*frame.Stride : y*frame.Stride+innerWidth*4]
		row1 := frame.BGRA[(y+1)*frame.Stride : (y+1)*frame.Stride+innerWidth*4]
		luma0, luma1 := pixels[y*width:(y+1)*width], pixels[(y+1)*width:(y+2)*width]
		chroma := pixels[width*height+y/2*width : width*height+(y/2+1)*width]
		for x := 0; x < innerWidth; x += 2 {
			index := x * 4
			// 前置访问每块末尾，使编译器消除随后固定偏移读取的重复边界检查。
			_ = row0[index+7]
			_ = row1[index+7]
			_ = luma0[x+1]
			_ = luma1[x+1]
			_ = chroma[x+1]
			b0, g0, r0 := int(row0[index]), int(row0[index+1]), int(row0[index+2])
			b1, g1, r1 := int(row0[index+4]), int(row0[index+5]), int(row0[index+6])
			b2, g2, r2 := int(row1[index]), int(row1[index+1]), int(row1[index+2])
			b3, g3, r3 := int(row1[index+4]), int(row1[index+5]), int(row1[index+6])
			// BT.601 有限范围天然落在字节区间，无需逐像素饱和函数调用。
			luma0[x] = byte(((66*r0 + 129*g0 + 25*b0 + 128) >> 8) + 16)
			luma0[x+1] = byte(((66*r1 + 129*g1 + 25*b1 + 128) >> 8) + 16)
			luma1[x] = byte(((66*r2 + 129*g2 + 25*b2 + 128) >> 8) + 16)
			luma1[x+1] = byte(((66*r3 + 129*g3 + 25*b3 + 128) >> 8) + 16)
			red, green, blue := (r0+r1+r2+r3)/4, (g0+g1+g2+g3)/4, (b0+b1+b2+b3)/4
			chroma[x] = byte(((-38*red - 74*green + 112*blue + 128) >> 8) + 128)
			chroma[x+1] = byte(((112*red - 94*green - 18*blue + 128) >> 8) + 128)
		}
	}
	if innerWidth == width && innerHeight == height {
		return pixels
	}
	// 只有奇数尺寸补出的最后一列/行需要复制边缘，不拖慢整幅画面的常规转换。
	for y := 0; y < height; y += 2 {
		start := innerWidth
		if y >= innerHeight {
			start = 0
		}
		for x := start; x < width; x += 2 {
			paddedNV12Block(frame, pixels, width, height, x, y)
		}
	}
	return pixels
}

// paddedNV12Block 仅处理边缘块，保持奇数屏幕与原转换完全一致。
func paddedNV12Block(frame capture.Frame, pixels []byte, width, height, x, y int) {
	var red, green, blue int
	for dy := 0; dy < 2; dy++ {
		for dx := 0; dx < 2; dx++ {
			r, g, b := bgraPixel(frame, x+dx, y+dy)
			pixels[(y+dy)*width+x+dx] = byte(((66*r + 129*g + 25*b + 128) >> 8) + 16)
			red, green, blue = red+r, green+g, blue+b
		}
	}
	red, green, blue = red/4, green/4, blue/4
	index := width*height + y/2*width + x
	pixels[index] = byte(((-38*red - 74*green + 112*blue + 128) >> 8) + 128)
	pixels[index+1] = byte(((112*red - 94*green - 18*blue + 128) >> 8) + 128)
}

// bgraPixel 为奇数屏幕复制边缘像素，避免编码尺寸填充出现黑边或非法读取。
func bgraPixel(frame capture.Frame, x, y int) (int, int, int) {
	index := min(y, frame.Height-1)*frame.Stride + min(x, frame.Width-1)*4
	return int(frame.BGRA[index+2]), int(frame.BGRA[index+1]), int(frame.BGRA[index])
}
