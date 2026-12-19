package updaterpayload // 内嵌并按内容版本释放独立重启助手。

import ( // 导入内嵌资源与完整性校验依赖。
	"bytes"           // 从内存读取内嵌可执行文件。
	"crypto/sha256"   // 校验资源与落盘文件完整性。
	"debug/pe"        // 检查 Windows 可执行文件结构。
	_ "embed"         // 启用编译期文件嵌入。
	"encoding/binary" // 读取 PE 头中的小端字段。
	"fmt"             // 返回可诊断的文件错误。
	"io"              // 流式计算缓存文件摘要。
	"os"              // 创建目录、临时文件与原子替换。
	"path/filepath"   // 处理含空格的安装路径。
	"sync"            // 串行化同进程的缓存复用与过期清理。
	"time"            // 为短暂文件占用提供有限重试。
) // 结束依赖声明。

// 助手由构建脚本先行编译，随后嵌入主程序，客户无需单独安装。
//
//go:embed abgi-updater.exe
var executable []byte // 保存与主程序一同发布的助手内容。

var cacheMutex sync.Mutex // 避免并发请求在记录最近使用时间之前清理另一份缓存。

// Ensure 返回与内嵌资源匹配的助手路径，完全不依赖网络或同目录旧附件。
func Ensure(executablePath string) (string, error) { // 接收主程序位置以定位安装目录。
	cacheMutex.Lock()                                      // 将释放、续期与清理作为同一个缓存操作。
	defer cacheMutex.Unlock()                              // 无论准备结果如何都释放进程内互斥。
	path, err := ensurePayload(executablePath, executable) // 统一执行内容校验与释放。
	if err != nil {                                        // 当前助手不可用时不清理任何旧版本。
		return "", err // 保留已有缓存并报告准备错误。
	} // 结束当前资源检查。
	now := time.Now()                                 // 记录这次重启准备使用助手的时间。
	if err = os.Chtimes(path, now, now); err == nil { // 缓存有效期跟随实际使用时间续期。
		cleanupCache(path, now) // 仅在当前资源已经安全就绪后尽力清理旧缓存。
	} // 结束缓存续期与清理。
	return path, nil // 清理或续期失败不能阻断已准备好的正常重启。
} // 结束内嵌助手入口。

// validatePEExecutable 只校验 PE 与 COFF 必要字段，避免解析压缩文件残留的符号表指针。
func validatePEExecutable(payload []byte) error { // 检查内嵌助手是否为可执行 PE 文件。
	if len(payload) < 64 { // DOS 头至少需要包含 e_lfanew 字段。
		return fmt.Errorf("内嵌重启助手 PE 校验失败: 文件长度不足") // 返回损坏资源诊断。
	} // 结束 DOS 头长度检查。
	if payload[0] != 'M' || payload[1] != 'Z' { // DOS 头必须以 MZ 标记开始。
		return fmt.Errorf("内嵌重启助手 PE 校验失败: DOS 头无效") // 返回非 PE 资源诊断。
	} // 结束 DOS 头标记检查。
	peOffset := binary.LittleEndian.Uint32(payload[0x3c:]) // 读取 PE 头在文件中的偏移。
	if uint64(peOffset)+24 > uint64(len(payload)) {        // 确保签名和 COFF 头完整且避免偏移溢出。
		return fmt.Errorf("内嵌重启助手 PE 校验失败: PE 头偏移越界") // 返回损坏资源诊断。
	} // 结束 PE 头范围检查。
	if string(payload[peOffset:peOffset+4]) != "PE\x00\x00" { // PE 头必须包含标准签名。
		return fmt.Errorf("内嵌重启助手 PE 校验失败: PE 签名无效") // 返回非 PE 资源诊断。
	} // 结束 PE 签名检查。
	characteristics := binary.LittleEndian.Uint16(payload[peOffset+22 : peOffset+24]) // 读取 COFF 头的 Characteristics 字段。
	if characteristics&pe.IMAGE_FILE_EXECUTABLE_IMAGE == 0 {                          // 文件必须声明为可执行映像。
		return fmt.Errorf("内嵌重启助手不是可执行程序") // 不尝试启动无效资源。
	} // 结束可执行属性检查。
	return nil // PE 头完整且声明为可执行映像。
} // 结束内嵌助手 PE 校验。

// ensurePayload 按完整摘要隔离版本，避免升级时覆盖仍在运行的助手。
func ensurePayload(executablePath string, payload []byte) (string, error) { // 处理当前主程序携带的资源。
	if err := validatePEExecutable(payload); err != nil { // 资源损坏或不可执行时禁止安排退出。
		return "", err // 返回内嵌资源校验诊断。
	} // 结束可执行属性检查。
	mainPath, err := filepath.Abs(executablePath) // 将安装路径规范化为绝对路径。
	if err != nil {                               // 路径解析失败时保留原服务。
		return "", fmt.Errorf("解析重启助手安装目录失败: %w", err) // 返回路径错误。
	} // 结束安装目录检查。
	digest := sha256.Sum256(payload)                                                               // 同一次构建的助手始终使用固定内容版本。
	directory := filepath.Join(filepath.Dir(mainPath), ".abgi-updater", fmt.Sprintf("%x", digest)) // 新旧资源分别存放，互不覆盖。
	path := filepath.Join(directory, "abgi-updater.exe")                                           // 不使用客户目录中单独发布的旧助手。
	if matches(path, digest, int64(len(payload))) {                                                // 只复用逐字节摘要匹配的缓存。
		return path, nil // 无需重复写入或联网。
	} // 结束缓存复用检查。
	if err = os.MkdirAll(directory, 0700); err != nil { // 创建当前内容版本的缓存目录。
		return "", fmt.Errorf("创建内嵌助手缓存目录失败: %w", err) // 保留主程序并提示权限错误。
	} // 结束目录创建检查。
	var lastErr error                          // 保存有限重试的具体失败原因。
	for attempt := 0; attempt < 4; attempt++ { // 覆盖杀毒软件短暂占用文件的情况。
		if attempt > 0 { // 首次写入不增加等待。
			time.Sleep(time.Duration(attempt) * 200 * time.Millisecond) // 使用有界退避等待文件释放。
		} // 结束重试退避。
		if matches(path, digest, int64(len(payload))) { // 兼容其他进程刚完成同内容释放。
			return path, nil // 直接使用已经校验的完整文件。
		} // 结束并发释放检查。
		lastErr = writePayload(path, payload, digest) // 完整落盘后再原子安装。
		if lastErr == nil {                           // 只有安装并校验成功才能启动。
			return path, nil // 返回可执行文件的真实路径。
		} // 结束写入成功处理。
	} // 结束有限重试。
	return "", fmt.Errorf("释放内嵌重启助手失败: %w", lastErr) // 不回退使用版本未知的外部助手。
} // 结束内嵌资源释放。

// matches 同时校验长度和 SHA256，识别被截断或同长度篡改的缓存文件。
func matches(path string, expected [sha256.Size]byte, size int64) bool { // 定义缓存完整性验证。
	file, err := os.Open(path) // 打开当前缓存文件。
	if err != nil {            // 文件不存在或不可读时不能复用。
		return false // 交由释放流程处理。
	} // 结束缓存打开检查。
	defer file.Close()                                                 // 完成校验后释放共享读取句柄。
	info, err := file.Stat()                                           // 检查缓存是否为完整普通文件。
	if err != nil || !info.Mode().IsRegular() || info.Size() != size { // 拒绝目录与长度异常文件。
		return false // 不能当作匹配资源。
	} // 结束缓存类型和长度检查。
	hasher := sha256.New()                          // 创建流式摘要计算器。
	if _, err = io.Copy(hasher, file); err != nil { // 读取完整缓存内容。
		return false // 读取失败时禁止启动。
	} // 结束摘要计算检查。
	return bytes.Equal(hasher.Sum(nil), expected[:]) // 只有内容一致才能复用。
} // 结束缓存完整性验证。

// writePayload 只发布已落盘和验证的完整文件，失败不删除客户的已有助手。
func writePayload(path string, payload []byte, digest [sha256.Size]byte) error { // 定义原子释放流程。
	file, err := os.CreateTemp(filepath.Dir(path), ".extract-*.tmp") // 在同一磁盘创建唯一临时文件。
	if err != nil {                                                  // 文件创建失败时交给外层有限重试。
		return err // 保留具体系统错误。
	} // 结束临时文件创建。
	temporaryPath := file.Name()       // 保存清理目标。
	defer os.Remove(temporaryPath)     // 无论成功或失败均清理本次临时文件。
	_, writeErr := file.Write(payload) // 写入主程序携带的完整助手。
	if writeErr == nil {               // 写入成功后确保内容已经落盘。
		writeErr = file.Sync() // 在替换前确认落盘结果。
	} // 结束文件落盘。
	closeErr := file.Close() // Windows 重命名前关闭写入句柄。
	if writeErr != nil {     // 未完整落盘的文件不能安装。
		return writeErr // 返回写入错误。
	} // 结束写入检查。
	if closeErr != nil { // 关闭阶段也可能报告写盘失败。
		return closeErr // 保留关闭错误。
	} // 结束关闭检查。
	if !matches(temporaryPath, digest, int64(len(payload))) { // 发布前重新读取磁盘内容验证完整性。
		return fmt.Errorf("内嵌助手临时文件完整性校验失败") // 禁止使用半截文件。
	} // 结束临时文件验证。
	if matches(path, digest, int64(len(payload))) { // 已有进程先完成了同内容释放。
		return nil // 保留已有完整缓存，清理本次临时文件。
	} // 结束并发安装检查。
	if err = os.Rename(temporaryPath, path); err != nil { // 原子发布完整助手或修复损坏缓存。
		if matches(path, digest, int64(len(payload))) { // 处理另一个进程刚好赢得安装的竞争。
			return nil // 目标已完整时无需覆盖。
		} // 结束竞争结果检查。
		return err // 占用时有限重试，不删除运行中的文件。
	} // 结束原子安装。
	if !matches(path, digest, int64(len(payload))) { // 启动前再次确认实际缓存内容。
		return fmt.Errorf("内嵌助手安装后完整性校验失败") // 防止启动损坏缓存。
	} // 结束安装后验证。
	return nil // 完整且匹配的助手已经就位。
} // 结束原子释放流程。
