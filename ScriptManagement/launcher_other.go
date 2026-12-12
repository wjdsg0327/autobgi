//go:build !windows

// 为非 Windows 编译提供兼容实现。

package ScriptManagement // 提供非 Windows 脚本启动配置。

import ( // 引入非 Windows 启动兼容实现所需的标准库。
	"errors"  // 返回不支持提权进程跟踪的明确错误。
	"os/exec" // 使用 exec.Cmd 类型。
)

func configureHiddenCommand(command *exec.Cmd) { // 非 Windows 不需要隐藏窗口配置。
} // 结束非 Windows 进程配置。

func snapshotRelaunchProcesses(path string) map[uint32]struct{} { // 非 Windows 不支持 Windows UAC 重启进程快照。
	return nil // 由等待入口返回明确的不支持错误。
} // 结束非 Windows 快照兼容方法。

func waitForRelaunch(path string, before map[uint32]struct{}, cancel <-chan struct{}) (uint32, error) { // 非 Windows 不支持 Windows UAC 进程跟踪。
	return 0, errors.New("仅 Windows 支持脚本提权后继续等待新进程退出") // 返回平台限制说明。
} // 结束非 Windows 等待兼容方法。
