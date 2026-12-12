package AutoFishingTeyvat // 为 Windows 配置保存提供系统级文件替换。

import ( // 引入调用 Windows 原子替换接口所需的标准库。
	"fmt"     // 包装系统替换错误。
	"syscall" // 调用 Windows 文件系统接口。
	"unsafe"  // 将 UTF-16 路径指针传给系统调用。
) // 完成依赖声明。

var settingsWindowsReplace = syscall.NewLazyDLL("kernel32.dll").NewProc("ReplaceFileW") // 使用 Windows 原生已有文件替换接口。

func init() { // 在 Windows 上替换通用重命名实现。
	settingsReplaceFile = settingsAtomicReplaceWindows // 确保目标不存在时不会创建新配置。
} // 完成 Windows 替换实现注册。

func settingsAtomicReplaceWindows(source, destination string) error { // 在同目录以单次系统操作替换现有配置文件。
	destinationPointer, err := syscall.UTF16PtrFromString(destination) // 编码需要被替换的现有配置路径。
	if err != nil {                                                    // 检查路径是否含非法零字符。
		return err // 返回路径编码错误。
	} // 完成目标路径编码检查。
	sourcePointer, err := syscall.UTF16PtrFromString(source) // 编码已写入完整内容的临时路径。
	if err != nil {                                          // 检查临时路径编码结果。
		return err // 返回路径编码错误。
	} // 完成源路径编码检查。
	result, _, callError := settingsWindowsReplace.Call(uintptr(unsafe.Pointer(destinationPointer)), uintptr(unsafe.Pointer(sourcePointer)), 0, 0, 0, 0) // 原子替换已有文件并保留原文件的安全属性。
	if result == 0 {                                                                                                                                     // 零结果表示系统替换失败。
		return fmt.Errorf("Windows 替换配置失败：%w", callError) // 返回文件占用、权限等具体系统错误。
	} // 完成系统调用结果检查。
	return nil // 配置已由 Windows 文件系统完成替换。
} // 完成 Windows 原子替换实现。
