package zzz // 定义官方运行日志的安全增量读取能力。

import ( // 引入日志分帧及路径检查工具。
	"bytes"         // 按换行切分日志字节并检查读取锚点。
	"io"            // 读取固定大小日志数据。
	"os"            // 访问官方日志文件及文件身份。
	"path/filepath" // 构造并规范化日志相对路径。
	"regexp"        // 严格识别官方顶层一条龙结束日志。
	"sort"          // 保持轮转日志读取顺序稳定。
	"strings"       // 清理日志行末与无效字符。
	"unicode/utf8"  // 将最终日志行规范化为合法文本。
) // 结束日志依赖声明。

const maximumLogLine = 64 * 1024        // 限制单行缓存为六十四千字节。
const maximumLogPollBytes = 1024 * 1024 // 每次每文件最多读取一兆字节以避免阻塞状态接口。
const logAnchorSize = 64                // 保留最后读取位置前的少量字节以发现原文件截断重写。

var completionLogPattern = regexp.MustCompile(`指令\[\s*一条龙\s*\]\s*执行成功\s+返回状态\s+全部结束(\s|$)`) // 仅认可顶层完整结束状态。
var failureLogPattern = regexp.MustCompile(`指令\[\s*一条龙\s*\]\s*执行失败(\s|$)`)                  // 仅认可顶层一条龙失败记录。

type logFileState struct { // 保存单个日志文件的增量读取状态。
	position        int64       // 下一次读取的物理字节位置。
	committed       int64       // 最后一条完整处理行的持久化位置。
	pending         []byte      // 暂存跨轮询拆开的完整行前缀。
	discarding      bool        // 标记当前超长行或启动前残缺行需要丢弃。
	identity        os.FileInfo // 通过系统文件身份识别日志轮转。
	anchor          []byte      // 保存读取位置之前的字节以检测截断后快速增长。
	fileID          string      // 保存跨服务重启可核对的 Windows 文件身份。
	committedAnchor []byte      // 保存完整行边界前的内容以识别停机期间的日志重写。
} // 结束单文件读取状态。

type LogCheckpoint struct { // 定义跨服务重启持久化的日志读取证据。
	FileID     string `json:"fileId"`     // 卷号、文件编号和创建时间组成的稳定身份。
	Offset     int64  `json:"offset"`     // 已消费的完整行字节位置。
	Anchor     []byte `json:"anchor"`     // 读取边界之前的短内容指纹。
	Discarding bool   `json:"discarding"` // 是否应继续跳过启动前的历史半行。
} // 结束持久化日志检查点定义。

type officialLogReader struct { // 串行读取固定的官方日志及其轮转备份。
	installDir string                   // 记录已验证的一条龙安装目录。
	files      map[string]*logFileState // 按安装目录内的相对日志路径保存读取位置。
	closed     bool                     // 关闭后不再读取外部文件。
} // 结束官方日志读取器。

type logReader = officialLogReader // 为服务监控提供简洁的日志读取器类型名。

func snapshotLogOffsets(installDir string) (map[string]int64, error) { // 在拉起官方进程之前保存已有日志的末尾。
	reader, err := initializeLogReader(installDir, nil) // 使用首次快照模式隔离全部历史日志。
	if err != nil {                                     // 无法安全限定本轮日志时阻止启动。
		return nil, err // 返回日志目录检测错误。
	} // 结束快照创建检查。
	defer reader.Close()         // 快照完成后释放读取器职责。
	return reader.Offsets(), nil // 返回可随运行记录保存的初始位置。
} // 结束官方日志启动前快照。

func newLogReader(installDir string, offsets map[string]int64, checkpoints ...map[string]LogCheckpoint) *logReader { // 从已保存快照建立服务监控所需读取器。
	reader, err := initializeLogReader(installDir, offsets, checkpoints...) // 尝试立即读取当前文件身份及截断状态。
	if err == nil {                                                         // 环境正常时直接使用已建立的读取状态。
		return reader // 将初始化完成的读取器交给监控。
	} // 结束即时初始化判断。
	reader = &officialLogReader{installDir: installDir, files: make(map[string]*logFileState)} // 目录暂不可读时保留偏移并在下一轮报告错误。
	for relative, offset := range offsets {                                                    // 复制恢复所需偏移而不读取不可用目录。
		if offset >= 0 { // 忽略无效的负数读取位置。
			reader.files[relative] = &logFileState{position: offset, committed: offset} // 等待文件恢复后继续读取完整行。
		} // 结束恢复偏移有效性检查。
	} // 结束恢复位置保留。
	if len(checkpoints) > 0 { // 目录暂不可访问时也保留真实文件身份。
		for relative, checkpoint := range checkpoints[0] { // 后续轮询可在新文件名下继续寻找原日志。
			reader.files[relative] = checkpointState(checkpoint) // 等待官方目录恢复后按身份继续读取。
		} // 结束持久化文件身份恢复。
	} // 结束恢复检查点保留。
	return reader // 后续轮询会重试并返回真实目录访问错误。
} // 结束服务日志读取器创建。

func initializeLogReader(installDir string, offsets map[string]int64, checkpoints ...map[string]LogCheckpoint) (*officialLogReader, error) { // 创建读取器并在启动前快照或从已保存位置恢复。
	reader := &officialLogReader{installDir: installDir, files: make(map[string]*logFileState)} // 初始化不长期持有文件句柄的读取器。
	paths, err := reader.paths()                                                                // 只发现安装目录中的官方日志与轮转文件。
	if err != nil {                                                                             // 拒绝越界或不可读的日志目录。
		return nil, err // 将无法安全读取日志的原因交给调用方。
	} // 结束日志目录检查。
	for _, relative := range paths { // 为每个现存官方日志建立开始位置。
		path, pathErr := containedPath(installDir, filepath.Join(installDir, filepath.FromSlash(relative))) // 再次约束实际日志文件位置。
		if pathErr != nil {                                                                                 // 忽略扫描后被移除或越界的文件。
			continue // 继续建立其他日志快照。
		} // 结束单文件路径检查。
		info, statErr := os.Stat(path)                  // 查询日志大小及真实文件身份。
		if statErr != nil || !info.Mode().IsRegular() { // 仅接受普通日志文件。
			continue // 忽略不能读取的候选文件。
		} // 结束文件类型检查。
		position := info.Size() // 新运行从当前文件尾开始，避免历史日志参与判定。
		if offsets != nil {     // 服务恢复时沿用上一轮保存的完整行位置。
			position = offsets[relative]                // 新出现的日志从文件头读取。
			if position < 0 || position > info.Size() { // 日志被截断时从头读取当前文件。
				position = 0 // 丢弃已失效的历史偏移。
			} // 结束恢复偏移校验。
		} // 结束恢复位置选择。
		state := &logFileState{position: position, committed: position, identity: info} // 初始化本文件的读取与持久化位置。
		if file, openErr := os.Open(path); openErr == nil {                             // 读取少量末尾字节作为截断识别锚点。
			if openedInfo, openedErr := file.Stat(); openedErr == nil { // 在文件仍打开时立即解析 Windows 文件身份。
				state.identity = openedInfo // 避免路径统计延迟解析身份导致轮转后误认新文件。
			} // 结束打开句柄身份读取。
			identity, identityErr := logFileID(file) // 从正在打开的真实文件读取稳定身份。
			if identityErr != nil {                  // 检查当前条件并执行对应的处理分支。
				file.Close()            // 完成当前步骤的数据处理。
				return nil, identityErr // 返回当前操作的结果或错误。
			} // 无法建立日志身份时不生成不可靠的快照。
			state.fileID = identity                            // 在内存中保留跨重命名的文件身份。
			restoredCheckpoint := false                        // 区分恢复检查点与启动前的普通末尾快照。
			if len(checkpoints) > 0 && checkpoints[0] != nil { // 新记录使用身份恢复，避免轮转后按旧文件名读取错误位置。
				position = 0                                // 未匹配到原文件身份的新日志从开头读取。
				for _, checkpoint := range checkpoints[0] { // 在全部已保存文件中查找此日志的旧身份。
					if checkpoint.FileID == identity { // 文件改名后仍能使用同一读取位置。
						if checkpoint.Offset <= info.Size() && checkpoint.Offset >= 0 && bytes.Equal(checkpoint.Anchor, readLogAnchor(file, checkpoint.Offset)) { // 检查当前条件并执行对应的处理分支。
							position = checkpoint.Offset             // 完成当前步骤的数据处理。
							state.discarding = checkpoint.Discarding // 恢复停机前的历史半行或超长行状态。
							restoredCheckpoint = true                // 后续不能用锚点末字节覆盖已保存状态。
						} // 同时验证停机期间没有截断重写。
						break // 同一个真实文件只对应一个持久化检查点。
					} // 结束真实文件身份比对。
				} // 结束跨路径检查点搜索。
				state.position, state.committed = position, position // 将恢复位置统一到已验证的完整行边界。
			} // 结束持久化文件身份恢复。
			state.anchor = readLogAnchor(file, position)                      // 不保留整个历史日志内容。
			state.committedAnchor = append([]byte{}, state.anchor...)         // 保存完整行边界的初始内容证据。
			if !restoredCheckpoint && position > 0 && len(state.anchor) > 0 { // 隔离快照末尾此前尚未结束的历史半行。
				state.discarding = state.anchor[len(state.anchor)-1] != '\n' // 历史半行补齐后仍不会影响本轮结果。
			} // 结束历史半行检测。
			file.Close() // 立即关闭文件以兼容官方午夜重命名轮转。
		} // 结束文件锚点读取。
		reader.files[relative] = state // 保存官方日志的启动快照。
	} // 结束现存日志初始化。
	return reader, nil // 返回可轮询并持久化偏移的读取器。
} // 结束官方日志读取器创建。

func checkpointState(checkpoint LogCheckpoint) *logFileState { // 从持久化证据建立可重试的文件状态。
	return &logFileState{position: checkpoint.Offset, committed: checkpoint.Offset, discarding: checkpoint.Discarding, fileID: checkpoint.FileID, anchor: append([]byte{}, checkpoint.Anchor...), committedAnchor: append([]byte{}, checkpoint.Anchor...)} // 复制内容指纹避免引用外部切片。
} // 结束检查点内存恢复。

func (reader *officialLogReader) paths() ([]string, error) { // 仅枚举官方日志目录第一层的两类文件及备份。
	paths := []string{}                                                                          // 默认允许官方首次运行尚未创建日志目录。
	directory, err := containedPath(reader.installDir, filepath.Join(reader.installDir, ".log")) // 阻止日志目录符号链接指向安装目录外。
	if os.IsNotExist(err) {                                                                      // 首次启动前日志目录可能不存在。
		return paths, nil // 等待官方运行时创建目录即可。
	} // 结束不存在目录处理。
	if err != nil { // 其他目录错误需要向调用者明确报告。
		return nil, err // 防止静默读取越界目录。
	} // 结束日志目录校验。
	entries, err := os.ReadDir(directory) // 只扫描官方日志目录的一层。
	if err != nil {                       // 检查文件枚举错误。
		return nil, err // 返回日志目录读取原因。
	} // 结束日志目录枚举检查。
	for _, entry := range entries { // 过滤出官方日志及轮转备份。
		name := entry.Name()                                                                                                                                                        // 保存用于限定范围的日志文件名。
		allowed := name == "log.txt" || name == "python_launcher_framework.log" || strings.HasPrefix(name, "log.txt.") || strings.HasPrefix(name, "python_launcher_framework.log.") // 仅接入两个已知官方日志系列。
		if entry.IsDir() || !allowed {                                                                                                                                              // 不进入其他目录或读取任意日志文件。
			continue // 跳过不属于本模块的文件。
		} // 结束日志文件名过滤。
		if _, pathErr := containedPath(reader.installDir, filepath.Join(directory, name)); pathErr != nil { // 排除单个日志文件的越界符号链接。
			continue // 继续读取合法的其他日志文件。
		} // 结束单文件边界检查。
		paths = append(paths, filepath.ToSlash(filepath.Join(".log", name))) // 使用稳定的跨平台相对路径作为持久化键。
		if len(paths) >= 64 {                                                // 官方仅保留少量备份，额外限制异常目录的工作量。
			break // 防止无界枚举大量伪造日志文件。
		} // 结束日志文件数量限制。
	} // 结束官方日志筛选。
	sort.Slice(paths, func(left, right int) bool { // 先读取备份中的上一文件尾部，再读取新日志。
		leftBackup := isRotatedLog(paths[left])   // 检查左侧文件是否为轮转备份。
		rightBackup := isRotatedLog(paths[right]) // 检查右侧文件是否为轮转备份。
		if leftBackup != rightBackup {            // 两类文件之间优先处理轮转文件。
			return leftBackup // 保持午夜前后日志的自然顺序。
		} // 结束轮转优先级比较。
		return paths[left] < paths[right] // 同类文件采用稳定的文件名顺序。
	}) // 结束日志文件排序。
	return paths, nil // 返回本轮可安全读取的日志路径。
} // 结束官方日志文件发现。

func isRotatedLog(path string) bool { // 判断已限定的官方日志是否属于轮转备份。
	name := filepath.Base(path)                                                                             // 仅按文件名区分当前文件与备份。
	return strings.HasPrefix(name, "log.txt.") || strings.HasPrefix(name, "python_launcher_framework.log.") // 官方轮转文件以原文件名加点开头。
} // 结束日志备份判断。

func readLogAnchor(file *os.File, position int64) []byte { // 读取当前位置之前的小段数据以识别原文件重写。
	length := int64(logAnchorSize) // 设置最大锚点字节数。
	if position < length {         // 文件开头不足固定长度时读取已有内容。
		length = position // 将读取位置保持在文件有效范围内。
	} // 结束锚点大小调整。
	if length <= 0 { // 空日志没有可供比较的历史字节。
		return nil // 返回空锚点等待后续数据。
	} // 结束空日志处理。
	anchor := make([]byte, length)                   // 只分配固定上限的比较缓冲。
	count, _ := file.ReadAt(anchor, position-length) // 只读取已经消费过的末尾字节。
	return anchor[:count]                            // 保留实际读取到的字节。
} // 结束日志锚点读取。

func (reader *officialLogReader) Poll(emit func(source, text string)) error { // 增量读取完整行并交给服务统一分配日志游标。
	if reader == nil || reader.closed { // 关闭后的读取器不再访问任何日志文件。
		return nil // 允许清理流程重复调用轮询。
	} // 结束读取器状态检查。
	paths, err := reader.paths() // 每轮重新发现官方新建日志和午夜轮转备份。
	if err != nil {              // 将读取异常返回给服务展示。
		return err // 保留现有偏移以供下一轮继续。
	} // 结束日志发现检查。
	present := make(map[string]bool, len(paths)) // 用于清理已经被官方删除的历史备份。
	for _, relative := range paths {             // 按备份优先的顺序增量消费日志。
		present[relative] = true                                                                                          // 记录本轮仍存在的日志文件。
		path, pathErr := containedPath(reader.installDir, filepath.Join(reader.installDir, filepath.FromSlash(relative))) // 每次打开前重新确认路径边界。
		if pathErr != nil {                                                                                               // 官方轮转可能使刚枚举的文件立即消失。
			continue // 下一次轮询重新发现可用文件。
		} // 结束读取前边界校验。
		file, openErr := os.Open(path) // 短暂打开日志避免长期占用官方轮转句柄。
		if openErr != nil {            // 允许官方轮转时出现短暂文件锁定。
			continue // 稍后继续尝试读取而不跳过已保存偏移。
		} // 结束文件打开结果检查。
		info, statErr := file.Stat()                    // 从真实打开的文件获取大小及身份。
		if statErr != nil || !info.Mode().IsRegular() { // 仅消费实际普通文件。
			file.Close() // 关闭不符合预期的文件句柄。
			continue     // 跳过本次不可读取的文件。
		} // 结束已打开文件检查。
		identity, identityErr := logFileID(file) // 每次从已打开句柄读取实际文件身份。
		if identityErr != nil {                  // 检查当前条件并执行对应的处理分支。
			file.Close()       // 完成当前步骤的数据处理。
			return identityErr // 返回当前操作的结果或错误。
		} // 无法核对文件身份时不消费可能属于旧运行的内容。
		state := reader.files[relative]                                       // 取回本文件原有增量状态。
		if state == nil || (state.fileID != "" && state.fileID != identity) { // 文件名已被新日志复用时重新按身份匹配。
			state = nil                                        // 不继承同名但不同文件的读取偏移。
			for previousPath, previous := range reader.files { // 尝试按系统文件身份跟随官方重命名轮转。
				if previous.fileID == identity || (previous.fileID == "" && previous.identity != nil && os.SameFile(previous.identity, info)) { // 跨重启时也可在新的备份路径识别原文件。
					state = previous                   // 沿用已经读取的位置及尚未完成的行。
					delete(reader.files, previousPath) // 原路径稍后出现新文件时会从头读取。
					break                              // 同一个文件身份只对应一份读取状态。
				} // 结束轮转文件身份匹配。
			} // 结束已有文件身份搜索。
			if state == nil { // 没有旧身份的新文件属于本轮新增日志。
				state = &logFileState{} // 从文件开头读取新增日志。
			} // 结束新文件读取状态创建。
			reader.files[relative] = state // 保存文件当前名称与读取状态的对应关系。
		} // 结束新文件或改名文件处理。
		identityChanged := state.identity != nil && !os.SameFile(state.identity, info)                            // 检查原路径是否已被新文件替换。
		anchorChanged := len(state.anchor) > 0 && !bytes.Equal(state.anchor, readLogAnchor(file, state.position)) // 检测原文件截断后在轮询间快速重新增长。
		if identityChanged || info.Size() < state.position || anchorChanged {                                     // 截断或替换后旧偏移与半行都失效。
			state = &logFileState{}        // 从新文件开头重新读取本轮日志。
			reader.files[relative] = state // 用全新状态替换失效的旧状态。
		} // 结束日志截断及替换恢复。
		state.identity = info                                                      // 保存这次实际读取的文件身份。
		state.fileID = identity                                                    // 保存持久化恢复需要的稳定文件编号。
		if _, seekErr := file.Seek(state.position, io.SeekStart); seekErr == nil { // 从尚未消费的字节位置继续。
			buffer := make([]byte, 32*1024)  // 固定每次读取缓冲区避免大文件分配。
			remaining := maximumLogPollBytes // 限制本文件本轮轮询的读取工作量。
			for remaining > 0 {              // 分块读取直到到达当前文件尾或预算耗尽。
				count, readErr := file.Read(buffer) // 读取官方刚追加的日志字节。
				if count > 0 {                      // 消费实际到达的数据并保留跨块半行。
					state.consume(relative, buffer[:count], emit) // 只向页面与状态机发送完整合法文本行。
					remaining -= count                            // 累计本轮读取工作量。
				} // 结束日志数据处理。
				if readErr != nil || count == 0 { // 文件当前末尾或读取错误结束本轮。
					break // 让下一次轮询继续消费新增内容。
				} // 结束单块读取结果检查。
			} // 结束当前文件分块读取。
		} // 结束日志读取位置跳转检查。
		state.anchor = readLogAnchor(file, state.position)           // 更新用于识别后续截断的短字节锚点。
		state.committedAnchor = readLogAnchor(file, state.committed) // 保存最后一个完整行边界的恢复指纹。
		file.Close()                                                 // 本轮读完立即释放句柄以允许午夜轮转。
	} // 结束本轮官方日志读取。
	for relative := range reader.files { // 删除官方已经清理的历史备份状态。
		if !present[relative] { // 只保留本轮仍存在的日志文件。
			delete(reader.files, relative) // 防止长期运行时偏移映射无界增长。
		} // 结束已删除备份判断。
	} // 结束日志状态清理。
	return nil // 本轮完整日志已全部交给调用方。
} // 结束官方日志增量轮询。

func (state *logFileState) consume(source string, data []byte, emit func(source, text string)) { // 按完整换行消费字节并严格限制半行缓存。
	for len(data) > 0 { // 一块数据可能包含多行与下一行的前缀。
		boundary := bytes.IndexByte(data, '\n') // 查找本块中的下一条完整日志边界。
		length := len(data)                     // 没有换行时先消费本块全部内容。
		if boundary >= 0 {                      // 把换行字符也计入物理读取位置。
			length = boundary + 1 // 每次只处理一行的当前字节片段。
		} // 结束行边界位置计算。
		part := data[:length]           // 取出本条日志在当前块中的片段。
		state.position += int64(length) // 始终记录已读物理字节位置。
		if !state.discarding {          // 历史半行或超长行仅推进偏移而不缓存原文。
			if len(state.pending)+len(part) > maximumLogLine { // 拒绝无界增长的异常日志行。
				state.pending = nil     // 立即释放已缓存的超长行内容。
				state.discarding = true // 一直跳过直到本条异常行结束。
				if emit != nil {        // 允许调用者在界面看到日志行被限制的原因。
					emit(source, "[日志行超过 64 KiB，已跳过该行]") // 不展示可误触发完成判定的截断片段。
				} // 结束超长行提示发送。
			} else { // 正常大小的日志行可以继续累积。
				state.pending = append(state.pending, part...) // 保留跨块及跨轮询的完整字节顺序。
			} // 结束单行缓存大小处理。
		} // 结束可缓存日志片段处理。
		if boundary >= 0 { // 完整换行到达后才允许交给运行状态机。
			if !state.discarding { // 不发送启动前历史半行和被限制的异常日志。
				line := strings.TrimSuffix(strings.TrimSuffix(string(state.pending), "\n"), "\r") // 同时兼容 Windows 与普通换行。
				line = strings.TrimPrefix(line, "\ufeff")                                         // 去掉日志开头可能存在的 UTF-8 标记。
				if !utf8.ValidString(line) {                                                      // 防止外部程序输出损坏字节破坏 JSON 编码。
					line = strings.ToValidUTF8(line, "�") // 只替换实际无效片段并保留正常中文。
				} // 结束文本编码修复。
				if emit != nil && line != "" { // 忽略空行并保护可选回调。
					emit(source, line) // 返回已经完整拼接的 UTF-8 日志行。
				} // 结束完整日志行发送。
			} // 结束可发送日志判断。
			state.pending = nil              // 释放当前已完成行的缓冲内容。
			state.discarding = false         // 下一行重新开始正常读取。
			state.committed = state.position // 仅持久化完整行边界以支持重启恢复。
		} // 结束完整行收尾处理。
		data = data[length:] // 继续处理本块剩余的日志字节。
	} // 结束整块日志分帧。
} // 结束有界日志行消费。

func (reader *officialLogReader) Offsets() map[string]int64 { // 返回供运行记录持久化的完整行偏移副本。
	offsets := make(map[string]int64, len(reader.files)) // 不把内部可变映射暴露给调用方。
	for relative, state := range reader.files {          // 逐个记录官方日志已经完整消费的位置。
		offsets[relative] = state.committed // 重启后会重新读取尚未结束的半行。
	} // 结束持久化偏移复制。
	return offsets // 返回与当前轮询状态一致的位置快照。
} // 结束日志偏移快照。

func (reader *officialLogReader) Checkpoints() map[string]LogCheckpoint { // 同时保存文件身份与完整行边界，避免重启期间的午夜轮转混入历史日志。
	checkpoints := make(map[string]LogCheckpoint, len(reader.files)) // 构造与当前读取器独立的持久化映射。
	for relative, state := range reader.files {                      // 保存每份官方日志及其备份的读取证据。
		checkpoints[relative] = LogCheckpoint{FileID: state.fileID, Offset: state.committed, Anchor: append([]byte{}, state.committedAnchor...), Discarding: state.discarding} // 保留完整行前的内容而不保存尚未完整的新行。
	} // 结束所有文件检查点复制。
	return checkpoints // 由运行服务与状态记录一起原子持久化。
} // 结束持久化日志检查点生成。

func (reader *officialLogReader) Drain(emit func(source, text string)) error { // 在受管进程已经退出后读取剩余全部日志以免漏掉末尾完成标记。
	for { // 通过有界分块重复读取直到所有日志都已到达当前文件尾。
		before := make(map[string]int64, len(reader.files)) // 记录本次读取前的物理字节位置。
		for relative, state := range reader.files {         // 同时覆盖包含尚未完成半行的日志文件。
			before[relative] = state.position // 物理位置可以识别只有半行增长的读取进度。
		} // 结束当前读取位置快照。
		if err := reader.Poll(emit); err != nil { // 每轮保持单文件读取预算和有限缓冲。
			return err // 将实际日志读取错误交给最终结果处理。
		} // 结束本轮尾部读取检查。
		changed := len(before) != len(reader.files) // 新日志或轮转文件需要再确认一次是否读完。
		for relative, state := range reader.files { // 检查所有现有日志是否还有读取进度。
			if position, exists := before[relative]; !exists || position != state.position { // 任意文件推进意味着还需再次检查末尾。
				changed = true // 标记本次确实消费过数据。
			} // 结束单文件读取进度比较。
		} // 结束所有文件进度检查。
		if !changed { // 一整轮没有任何文件推进说明当前尾部已经全部消费。
			return nil // 可使用已收集的完整日志证据确定最终状态。
		} // 结束尾部读取完成判断。
	} // 结束退出后的日志尾部读取循环。
} // 结束官方日志尾部完整读取。

func (reader *officialLogReader) Close() { // 关闭日志读取器且允许重复清理。
	if reader != nil { // 兼容尚未创建读取器的异常清理路径。
		reader.closed = true // 读取器不长期持有句柄，标记关闭即可释放外部读取职责。
	} // 结束读取器存在性检查。
} // 结束日志读取器关闭。

func classifyLogLine(line string) (complete bool, failed bool) { // 仅根据官方顶层一条龙日志识别流程终态证据。
	return completionLogPattern.MatchString(line), failureLogPattern.MatchString(line) // 子任务报错与普通零退出码均不会被当作顶层结束。
} // 结束官方顶层日志分类。
