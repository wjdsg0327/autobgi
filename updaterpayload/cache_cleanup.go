package updaterpayload // 清理过期缓存并保留当前及仍在使用的助手。

import ( // 导入目录边界和缓存期限检查依赖。
	"encoding/hex"  // 校验内容版本目录名称。
	"os"            // 使用非递归删除保护其他文件。
	"path/filepath" // 规范化并限制删除目标。
	"strings"       // 对 Windows 路径执行大小写无关比较。
	"time"          // 保留最近使用的助手版本。
) // 结束清理依赖声明。

const cacheRetention = 24 * time.Hour // 为已释放但尚未启动的助手保留一天宽限期。

// cleanupCache 只清理约定结构中的过期助手，失败会在后续准备时再次尝试。
func cleanupCache(currentPath string, now time.Time) { // 当前助手必须已校验并续期。
	currentDirectory, err := filepath.Abs(filepath.Dir(currentPath)) // 固定当前助手所在的绝对目录。
	if err != nil {                                                  // 无法确认边界时不执行删除。
		return // 保留现有缓存。
	} // 结束当前目录解析。
	root := filepath.Dir(currentDirectory)                               // 只检查当前助手的同级缓存目录。
	if filepath.Base(root) != ".abgi-updater" || !plainDirectory(root) { // 拒绝其他目录及链接根目录。
		return // 不跨越安装缓存边界。
	} // 结束缓存根目录检查。
	entries, err := os.ReadDir(root) // 枚举单层内容版本目录。
	if err != nil {                  // 无法读取缓存时不影响正常重启。
		return // 等待下次准备时重试。
	} // 结束缓存枚举检查。
	for _, entry := range entries { // 逐个检查可能过期的内容版本。
		name := entry.Name()                        // 获取不含路径分隔符的直接子项名称。
		digest, decodeErr := hex.DecodeString(name) // 只识别完整的 SHA256 目录。
		if decodeErr != nil || len(digest) != 32 {  // 跳过用户文件和未知目录。
			continue // 不清理不符合缓存约定的条目。
		} // 结束目录名称校验。
		directory := filepath.Join(root, name)                                            // 构造位于已确认根目录内的直接子目录。
		if strings.EqualFold(directory, currentDirectory) || !plainDirectory(directory) { // 当前版本及目录链接必须保留。
			continue // 不触碰当前或重定向到其他位置的目录。
		} // 结束当前版本与链接检查。
		files, readErr := os.ReadDir(directory)                                         // 确认目录只包含程序管理的助手文件。
		if readErr != nil || len(files) != 1 || files[0].Name() != "abgi-updater.exe" { // 留下有未知文件或未完成释放的目录。
			continue // 不递归清理，避免误删用户内容和并发临时文件。
		} // 结束目录内容校验。
		candidate := filepath.Join(directory, "abgi-updater.exe")                                   // 仅允许删除确定名称的旧助手。
		info, statErr := os.Lstat(candidate)                                                        // 不跟随助手文件的符号链接。
		if statErr != nil || !info.Mode().IsRegular() || now.Sub(info.ModTime()) < cacheRetention { // 跳过链接、最近使用和仍在释放的缓存。
			continue // 为正在准备启动的助手保留宽限期。
		} // 结束助手文件与期限检查。
		if err = os.Remove(candidate); err != nil { // Windows 拒绝删除运行中或被占用的可执行文件。
			continue // 不强杀进程、不强制删除，下次准备时再试。
		} // 结束单文件删除检查。
		_ = os.Remove(directory) // 仅删除已空的目录，出现新文件时系统会安全拒绝。
	} // 结束过期缓存处理。
} // 结束尽力清理。

// plainDirectory 拒绝符号链接、目录联接以及其他非普通目录条目。
func plainDirectory(path string) bool { // 检查清理路径的实际目录类型。
	info, err := os.Lstat(path)                                // 查询条目本身，避免跟随目录链接。
	return err == nil && info.Mode()&os.ModeType == os.ModeDir // 拒绝包含链接或异常重解析类型的目录。
} // 结束普通目录检查。
