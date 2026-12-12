package zzz // 保存跨服务重启仍可核对的 Windows 日志文件身份。

import ( // 引入只读文件句柄及格式化工具。
	"fmt"                      // 生成稳定的卷和文件编号字符串。
	"golang.org/x/sys/windows" // 从同一文件句柄获取 Windows 文件编号。
	"os"                       // 访问已经打开的日志文件句柄。
) // 结束文件身份依赖。

func logFileID(file *os.File) (string, error) { // 读取不随文件重命名而变化的磁盘文件身份。
	var information windows.ByHandleFileInformation                                                     // 接收磁盘卷号、文件编号与创建时间。
	if err := windows.GetFileInformationByHandle(windows.Handle(file.Fd()), &information); err != nil { // 检查当前条件并执行对应的处理分支。
		return "", err // 返回当前操作的结果或错误。
	} // 无法核对文件身份时保留真实错误。
	return fmt.Sprintf("%08x:%08x%08x:%08x%08x", information.VolumeSerialNumber, information.FileIndexHigh, information.FileIndexLow, information.CreationTime.HighDateTime, information.CreationTime.LowDateTime), nil // 同时保留创建时间以降低文件编号复用风险。
} // 结束持久化日志文件身份读取。
