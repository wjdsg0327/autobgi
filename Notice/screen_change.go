package Notice // 提供游戏主体结构变化检测功能。

import ( // 导入纯图片处理所需依赖。
	"fmt"          // 格式化错误和检测指标。
	"image"        // 解码图片并处理像素边界。
	_ "image/jpeg" // 注册 JPEG 图片解码器。
	_ "image/png"  // 注册 PNG 图片解码器。
	"math"         // 计算局部纹理和归一化结构相关性。
	"os"           // 读取待比较的截图文件。

	"golang.org/x/image/draw" // 使用双线性插值统一截图检测尺寸。
) // 结束依赖声明。

const ( // 集中定义游戏主体结构检测参数。
	screenStructureWidth            = 384  // 所有截图统一到 384 像素宽以兼容分辨率变化。
	screenStructureHeight           = 192  // 所有截图统一到 192 像素高以保持相对布局可比。
	screenStructureBlurRadius       = 5    // 减去 11×11 邻域均值，削弱缓慢变化的光照。
	screenSubjectLeft               = 96   // 主体检测从画面宽度的 25% 开始。
	screenSubjectRight              = 288  // 主体检测截至画面宽度的 75%，不包含此列。
	screenSubjectTop                = 32   // 主体检测从画面高度的约 17% 开始。
	screenSubjectBottom             = 160  // 主体检测截至画面高度的约 83%，不包含此行。
	screenCoreLeft                  = 128  // 核心内容区从画面宽度的三分之一开始。
	screenCoreRight                 = 256  // 核心内容区截至画面宽度的三分之二，不包含此列。
	screenCoreTop                   = 64   // 核心内容区从画面高度的三分之一开始。
	screenCoreBottom                = 128  // 核心内容区截至画面高度的三分之二，不包含此行。
	screenLogRight                  = 160  // 左下日志排除区截至画面宽度的约 42%。
	screenLogTop                    = 128  // 左下日志排除区从画面高度的约 67% 开始。
	screenStructureBlockSize        = 32   // 每个主体结构块包含 32×32 个检测像素。
	screenStructureMaxShift         = 3    // 容忍检测图上三个像素以内的界面位置偏移。
	screenStructureMinStd           = 2.0  // 双方局部标准差都小于 2 时认为没有足够纹理。
	screenStructureVarianceEpsilon  = 1e-9 // 方差接近零时避免除零，同时保留弱纹理的相关性。
	screenStructureSimilarity       = 0.65 // 最佳结构相关性低于此值时记为变化块。
	screenStructureChangedRatio     = 0.35 // 至少 35% 的有效主体块变化才判定主体有变化。
	screenCoreChangedRatio          = 0.50 // 核心内容至少半数变化时单独识别菜单切换，避免被稳定的面板边框稀释。
	screenStructureMinChangedBlocks = 3    // 至少三个结构块变化，避免孤立鼠标或小界面动画触发。
) // 结束参数声明。

// ScreenChangeResult 描述中央游戏主体的结构变化，不能据此断言游戏卡死。
type ScreenChangeResult struct { // 保存统一的主体变化判断与诊断指标。
	Changed                 bool    // 是否检测到足够范围的有效主体结构变化。
	SizeChanged             bool    // 原始截图尺寸是否不同，仅用于诊断。
	MeanStructureSimilarity float64 // 有效主体块的平均结构相关性，范围为负一到一。
	ChangedBlockRatio       float64 // 变化主体块占有效主体块的比例，范围为零到一。
	ComparedBlocks          int     // 具有足够纹理而实际参与判断的主体块数。
	ChangedBlocks           int     // 最佳相关性低于阈值的主体块数。
	CoreChangedBlockRatio   float64 // 核心内容变化块占有效核心块的比例，范围为零到一。
	CoreComparedBlocks      int     // 中央核心内容区域实际参与判断的块数。
	CoreChangedBlocks       int     // 中央核心内容区域中发生结构变化的块数。
} // 结束结果结构声明。

// String 返回适合通知和定时任务日志的中文主体检测指标。
func (result ScreenChangeResult) String() string { // 统一检测结果的日志格式。
	return fmt.Sprintf("有效主体变化=%t，平均结构相似度=%.3f，主体变化块=%.2f%%（%d/%d），核心变化块=%.2f%%（%d/%d），截图尺寸变化=%t", result.Changed, result.MeanStructureSimilarity, result.ChangedBlockRatio*100, result.ChangedBlocks, result.ComparedBlocks, result.CoreChangedBlockRatio*100, result.CoreChangedBlocks, result.CoreComparedBlocks, result.SizeChanged) // 同时解释主体场景和中央界面判断，避免把无纹理误读为确定卡死。
} // 结束日志格式化。

// CompareSimilarity 比较两张 JPEG 或 PNG 截图的游戏主体，读取或解码失败时返回错误。
func CompareSimilarity(path1, path2 string) (ScreenChangeResult, error) { // 保留调用入口名称并返回结构化检测结果。
	first, err := decodeScreenImage(path1) // 读取第一张截图。
	if err != nil {                        // 首张截图无效时停止检测。
		return ScreenChangeResult{}, err // 将失败交给调用方处理，避免误判为无变化。
	} // 结束首张截图错误处理。
	second, err := decodeScreenImage(path2) // 读取第二张截图。
	if err != nil {                         // 第二张截图无效时停止检测。
		return ScreenChangeResult{}, err // 将失败交给调用方处理，避免触发无变化操作。
	} // 结束第二张截图错误处理。
	return compareScreenImages(first, second) // 比较解码后的主体结构。
} // 结束文件比较入口。

func decodeScreenImage(path string) (image.Image, error) { // 解码截图并保留文件路径错误上下文。
	file, err := os.Open(path) // 打开截图文件。
	if err != nil {            // 文件不存在或无法读取时报告错误。
		return nil, fmt.Errorf("读取截图 %q 失败: %w", path, err) // 保留原始错误供调用方诊断。
	} // 结束文件打开错误处理。
	defer file.Close()                    // 函数返回时释放只读文件句柄。
	decoded, _, err := image.Decode(file) // 通过已注册的 JPEG 和 PNG 解码器读取图片。
	if err != nil {                       // 图片损坏或格式不支持时报告错误。
		return nil, fmt.Errorf("解码截图 %q 失败: %w", path, err) // 明确指出失败的截图文件。
	} // 结束解码错误处理。
	return decoded, nil // 返回原始图片。
} // 结束图片解码。

func compareScreenImages(first, second image.Image) (ScreenChangeResult, error) { // 在不触发通知或命令的情况下比较主体结构。
	result := ScreenChangeResult{MeanStructureSimilarity: 1} // 没有有效纹理时默认未检测到变化，并由有效块数说明。
	if first == nil || second == nil {                       // 拒绝不存在的图片对象。
		return result, fmt.Errorf("截图不能为空") // 返回错误，避免把无效截图判断为无变化。
	} // 结束空图片检查。
	firstBounds, secondBounds := first.Bounds(), second.Bounds() // 读取原始尺寸及可能不为零的边界起点。
	if firstBounds.Empty() || secondBounds.Empty() {             // 空边界无法提供有效像素。
		return result, fmt.Errorf("截图尺寸必须大于零") // 避免缩放和局部统计使用无效图片。
	} // 结束无效尺寸检查。
	result.SizeChanged = firstBounds.Size() != secondBounds.Size()                                 // 分辨率变化仅记录，不能代表游戏主体推进。
	firstStructure, secondStructure := screenStructurePixels(first), screenStructurePixels(second) // 统一尺寸并提取削弱光照后的灰度结构。
	similaritySum := 0.0                                                                           // 累积有效主体块的最佳结构相关性。
	for top := screenSubjectTop; top < screenSubjectBottom; top += screenStructureBlockSize {      // 逐行扫描中央主体区域。
		for left := screenSubjectLeft; left < screenSubjectRight; left += screenStructureBlockSize { // 逐列扫描中央主体区域。
			if left < screenLogRight && top >= screenLogTop { // 排除容易持续滚动的左下 BGI 日志区域。
				continue // 不把日志变化计入游戏主体推进。
			} // 结束日志区域排除。
			similarity, active := screenBlockSimilarity(firstStructure, secondStructure, left, top) // 对齐小幅偏移后比较当前主体块。
			if !active {                                                                            // 两张截图均缺少纹理时无法提供可靠结构证据。
				continue // 跳过无有效结构的背景块。
			} // 结束低纹理块处理。
			result.ComparedBlocks++                     // 累积实际参与判断的主体块数。
			similaritySum += similarity                 // 累积结构相似度供日志解释。
			if similarity < screenStructureSimilarity { // 当前块在允许偏移范围内仍有明显结构差异。
				result.ChangedBlocks++ // 计入有效主体变化块。
			} // 结束单块变化判断。
			if left >= screenCoreLeft && left < screenCoreRight && top >= screenCoreTop && top < screenCoreBottom { // 单独统计中央内容，避免菜单变化被外围稳定区域稀释。
				result.CoreComparedBlocks++                 // 当前核心块有足够纹理，参与核心变化比例计算。
				if similarity < screenStructureSimilarity { // 核心区域沿用同一结构相似门限。
					result.CoreChangedBlocks++ // 记录实际发生变化的核心内容块。
				} // 结束核心变化块统计。
			} // 结束核心区域识别。
		} // 结束当前主体块行扫描。
	} // 结束全部主体区域扫描。
	if result.ComparedBlocks > 0 { // 只有存在有效结构块时才计算变化比例。
		result.MeanStructureSimilarity = similaritySum / float64(result.ComparedBlocks)                                                     // 计算有效块的平均结构相关性。
		result.ChangedBlockRatio = float64(result.ChangedBlocks) / float64(result.ComparedBlocks)                                           // 计算结构变化块在有效主体中的占比。
		result.Changed = result.ChangedBlocks >= screenStructureMinChangedBlocks && result.ChangedBlockRatio >= screenStructureChangedRatio // 同时满足范围和数量要求，忽略孤立小动画。
	} // 结束主体变化汇总。
	if result.CoreComparedBlocks > 0 { // 存在有效核心纹理时补充中央菜单和提示内容的推进判断。
		result.CoreChangedBlockRatio = float64(result.CoreChangedBlocks) / float64(result.CoreComparedBlocks)                                                    // 计算有效核心内容的变化占比。
		result.Changed = result.Changed || result.CoreChangedBlocks >= screenStructureMinChangedBlocks && result.CoreChangedBlockRatio >= screenCoreChangedRatio // 核心至少三个块且半数变化时识别内容切换，保留原有场景判断。
	} // 结束核心内容变化汇总。
	return result, nil // 返回主体判断和完整的诊断指标。
} // 结束纯图片比较。

func resizeScreenImage(source image.Image) *image.RGBA { // 将不同分辨率和不同起点的截图归一化到共同坐标。
	bounds := source.Bounds() // 保留原图边界以支持非零坐标起点。
	if bounds.Empty() {       // 防止直接调用辅助函数时传入空边界。
		return image.NewRGBA(image.Rectangle{}) // 返回空图片而不执行无效缩放。
	} // 结束空边界保护。
	resized := image.NewRGBA(image.Rect(0, 0, screenStructureWidth, screenStructureHeight)) // 建立固定大小且起点为零的像素缓冲区。
	draw.BiLinear.Scale(resized, resized.Bounds(), source, bounds, draw.Src, nil)           // 按相对位置对齐画面，让分辨率变化不直接触发主体变化。
	return resized                                                                          // 返回适合提取局部结构的图片。
} // 结束图片尺寸归一化。

func screenStructurePixels(source image.Image) []float64 { // 提取去除低频亮度影响的灰度结构。
	pixels := resizeScreenImage(source)                                 // 统一截图检测尺寸。
	gray := make([]float64, screenStructureWidth*screenStructureHeight) // 保存原始灰度值。
	prefixWidth := screenStructureWidth + 1                             // 积分图额外保留一列零值边界。
	prefix := make([]float64, prefixWidth*(screenStructureHeight+1))    // 使用积分图在线性时间计算局部平均亮度。
	for y := 0; y < screenStructureHeight; y++ {                        // 逐行构建灰度和积分图。
		rowSum := 0.0                               // 累积当前行的灰度总和。
		for x := 0; x < screenStructureWidth; x++ { // 逐列提取当前像素亮度。
			offset := y*pixels.Stride + x*4                                                                                        // 获取当前像素的 RGBA 存储偏移。
			value := 0.299*float64(pixels.Pix[offset]) + 0.587*float64(pixels.Pix[offset+1]) + 0.114*float64(pixels.Pix[offset+2]) // 转为亮度结构，颜色变化不直接作为推进证据。
			gray[y*screenStructureWidth+x] = value                                                                                 // 保存当前像素灰度。
			rowSum += value                                                                                                        // 累积当前行亮度。
			prefix[(y+1)*prefixWidth+x+1] = prefix[y*prefixWidth+x+1] + rowSum                                                     // 累积左上矩形内的灰度总和。
		} // 结束当前行灰度提取。
	} // 结束灰度积分图构建。
	structure := make([]float64, len(gray))      // 保存局部高通结构信号。
	for y := 0; y < screenStructureHeight; y++ { // 逐行去除局部平均亮度。
		top, bottom := max(0, y-screenStructureBlurRadius), min(screenStructureHeight, y+screenStructureBlurRadius+1) // 裁剪邻域有效行。
		for x := 0; x < screenStructureWidth; x++ {                                                                   // 逐列计算当前像素的局部细节。
			left, right := max(0, x-screenStructureBlurRadius), min(screenStructureWidth, x+screenStructureBlurRadius+1)                             // 裁剪邻域有效列。
			sum := prefix[bottom*prefixWidth+right] - prefix[top*prefixWidth+right] - prefix[bottom*prefixWidth+left] + prefix[top*prefixWidth+left] // 常数时间读取邻域灰度总和。
			structure[y*screenStructureWidth+x] = gray[y*screenStructureWidth+x] - sum/float64((bottom-top)*(right-left))                            // 保留局部边缘和文字结构，削弱光照渐变。
		} // 结束当前行高通计算。
	} // 结束主体结构提取。
	return structure // 返回统一坐标下的灰度结构信号。
} // 结束局部光照抑制。

func screenBlockSimilarity(first, second []float64, left, top int) (float64, bool) { // 搜索小幅位置偏移下最相似的主体结构。
	bestSimilarity, bestActive := -2.0, false                                             // 使用低于合法相关系数的初值保证首次候选被采纳。
	for shiftY := -screenStructureMaxShift; shiftY <= screenStructureMaxShift; shiftY++ { // 搜索允许的垂直位置偏移。
		for shiftX := -screenStructureMaxShift; shiftX <= screenStructureMaxShift; shiftX++ { // 搜索允许的水平位置偏移。
			similarity, firstStd, secondStd := screenBlockCorrelation(first, second, left, top, shiftX, shiftY) // 计算当前对齐位置的相关性及纹理强度。
			active := firstStd >= screenStructureMinStd || secondStd >= screenStructureMinStd                   // 至少一张截图有纹理时保留该块的变化证据。
			if !active {                                                                                        // 两张截图均缺乏纹理时不使用随机噪声相关性。
				similarity = 1 // 两侧平坦区域视为未检测到结构变化。
			} // 结束双侧低纹理处理，单侧弱纹理仍比较相关性以容忍光照增益。
			if similarity > bestSimilarity { // 保留允许位置误差范围内的最佳结构匹配。
				bestSimilarity, bestActive = similarity, active // 同时记录该最佳匹配是否具有有效纹理。
			} // 结束最佳对齐更新。
		} // 结束水平偏移搜索。
	} // 结束垂直偏移搜索。
	return bestSimilarity, bestActive // 返回最佳结构相关性及有效性。
} // 结束主体块对齐。

func screenBlockCorrelation(first, second []float64, left, top, shiftX, shiftY int) (float64, float64, float64) { // 计算固定主体块的零均值归一化相关系数。
	firstSum, secondSum, firstSquared, secondSquared, productSum := 0.0, 0.0, 0.0, 0.0, 0.0 // 初始化局部亮度与乘积统计。
	for y := top; y < top+screenStructureBlockSize; y++ {                                   // 遍历当前主体块的全部行。
		for x := left; x < left+screenStructureBlockSize; x++ { // 遍历当前主体块的全部列。
			firstValue, secondValue := first[y*screenStructureWidth+x], second[(y+shiftY)*screenStructureWidth+x+shiftX] // 主体区域保留足够边距，允许偏移不会越过图片边界。
			firstSum, secondSum = firstSum+firstValue, secondSum+secondValue                                             // 累积两张截图的局部亮度。
			firstSquared, secondSquared = firstSquared+firstValue*firstValue, secondSquared+secondValue*secondValue      // 累积局部亮度平方。
			productSum += firstValue * secondValue                                                                       // 累积对应结构像素的乘积。
		} // 结束当前行相关性统计。
	} // 结束主体块相关性统计。
	pixelCount := float64(screenStructureBlockSize * screenStructureBlockSize)                               // 使用固定块面积归一化统计量。
	firstVariance := max(0, firstSquared-firstSum*firstSum/pixelCount)                                       // 扣除局部均值并消除浮点舍入产生的负方差。
	secondVariance := max(0, secondSquared-secondSum*secondSum/pixelCount)                                   // 计算第二张截图的局部结构方差。
	firstStd, secondStd := math.Sqrt(firstVariance/pixelCount), math.Sqrt(secondVariance/pixelCount)         // 用标准差判断纹理是否足够。
	if firstVariance <= screenStructureVarianceEpsilon || secondVariance <= screenStructureVarianceEpsilon { // 平坦区域无法计算可靠的归一化相关系数。
		return 0, firstStd, secondStd // 保留双方纹理强度，由上层区分同时平坦和纹理消失。
	} // 结束接近零方差的保护。
	similarity := (productSum - firstSum*secondSum/pixelCount) / math.Sqrt(firstVariance*secondVariance) // 使用归一化相关性削弱亮度和对比度变化。
	return max(-1, min(1, similarity)), firstStd, secondStd                                              // 限制浮点误差后的合法相关系数范围。
} // 结束结构相关性计算。
