package ScriptGroup // 为 Windows 配置组保存提供原生文件替换。

import ( // 引入 Windows 原子替换调用依赖。
	"fmt"     // 包装系统错误。
	"syscall" // 调用系统文件替换接口。
	"unsafe"  // 传递 Windows 字符串指针。
) // 完成依赖声明。

var groupSettingsWindowsReplace = syscall.NewLazyDLL("kernel32.dll").NewProc("ReplaceFileW") // 使用已有目标的原子替换接口。

func init() { // 为 Windows 注册可靠的配置文件替换方式。
	groupSettingsReplaceFile = replaceGroupSettingsWindows // 保持目标不存在时不会误创建配置。
} // 完成平台实现注册。

func replaceGroupSettingsWindows(source, destination string) error { // 一次系统调用替换已存在的完整配置。
	targetPointer, err := syscall.UTF16PtrFromString(destination) // 编码原配置文件路径。
	if err != nil {                                               // 检查目标路径编码。
		return err // 返回非法路径错误。
	} // 完成目标路径编码检查。
	sourcePointer, err := syscall.UTF16PtrFromString(source) // 编码待替换临时文件路径。
	if err != nil {                                          // 检查源路径编码。
		return err // 返回非法临时路径错误。
	} // 完成源路径编码检查。
	result, _, callError := groupSettingsWindowsReplace.Call(uintptr(unsafe.Pointer(targetPointer)), uintptr(unsafe.Pointer(sourcePointer)), 0, 0, 0, 0) // 原子替换并保留原目标安全属性。
	if result == 0 {                                                                                                                                     // Windows 用零表示文件替换失败。
		return fmt.Errorf("Windows 替换配置组失败：%w", callError) // 保留文件占用或权限错误原因。
	} // 完成原子替换结果检查。
	return nil // 原文件已由完整的新内容替换。
} // 完成 Windows 保存适配。
