package morale

// FontHYW 返回嵌入的汉仪文黑字体字节，供后端其他模块复用同一份资源。
func FontHYW() []byte {
	data, err := reportAssets.ReadFile("assets/HYW.ttf")
	if err != nil {
		return nil
	}
	return data
}
