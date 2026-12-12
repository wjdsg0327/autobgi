package tools // 提供主程序重启与助手握手流程。

import ( // 导入进程控制、配置和日志依赖。
	"auto-bgi/autoLog"              // 记录主程序退出前的操作。
	"auto-bgi/config"               // 获取当前实际监听端口。
	"auto-bgi/updaterpayload"       // 从主程序资源释放匹配的重启助手。
	"encoding/json"                 // 解析助手就绪确认。
	"errors"                        // 标识已有更新或重启任务。
	"fmt"                           // 包装诊断错误。
	"github.com/getlantern/systray" // 请求托盘完成正常清理。
	"os"                            // 获取进程与文件信息。
	"os/exec"                       // 启动独立助手。
	"path/filepath"                 // 规范化安装路径。
	"strconv"                       // 转换进程标识。
	"strings"                       // 处理备份文件名称。
	"sync"                          // 确保退出动作只执行一次。
	"sync/atomic"                   // 阻止并发创建助手。
	"syscall"                       // 配置独立进程窗口。
	"time"                          // 限制握手与退出时间。
) // 结束依赖声明。

var restartPending atomic.Bool // 同一主进程最多安排一个重启助手。

// ABGI 与 BGI 共用维护锁，避免更新文件期间其他入口安排主程序退出。
var programMaintenance sync.Mutex

// ErrProgramMaintenanceBusy 提示已有更新或重启占用维护锁。
var ErrProgramMaintenanceBusy = errors.New("已有更新或重启任务正在执行")

// TryBeginProgramMaintenance 返回本次操作的释放函数；已安排退出时由旧进程一直持锁。
func TryBeginProgramMaintenance() (release func(), acquired bool) {
	if !programMaintenance.TryLock() {
		return nil, false
	}
	return programMaintenance.Unlock, true
}

// RestartHealthURL 使用当前实际端口，避免非默认端口被误判为启动失败。
func RestartHealthURL() string { // 构造本机健康地址。
	port := strings.TrimSpace(config.Cfg.Post) // 读取运行中的端口。
	if port == "" || port == ":" {             // 兼容尚未配置端口的安装。
		port = ":8082" // 使用服务默认端口。
	} // 结束默认值处理。
	return "http://127.0.0.1:" + strings.TrimPrefix(port, ":") + "/api/aBgiUpdate/version" // 返回无需认证的地址。
} // 结束地址构造。

// PrepareRestart 使用兼容旧调用的默认备份路径准备重启助手。
func PrepareRestart(targetVersion, healthURL string, allowRollback bool) (func(), error) { // 保持现有调用方接口。
	return PrepareRestartWithBackup(targetVersion, healthURL, allowRollback, "") // 未指定备份时沿用旧路径规则。
} // 结束兼容入口。

// PrepareRestartWithBackup 必须取得助手就绪确认后才允许调用方发送成功响应并退出。
func PrepareRestartWithBackup(targetVersion, healthURL string, allowRollback bool, oldExecutablePath string) (func(), error) { // 返回响应完成后调用的退出函数。
	if !restartPending.CompareAndSwap(false, true) { // 拦截重复请求和定时任务竞争。
		return nil, fmt.Errorf("已有重启任务正在执行，请等待服务恢复") // 不创建第二个助手。
	} // 结束并发检查。
	prepared := false // 标记助手是否已真正接管。
	defer func() {    // 失败后允许用户修复问题再试。
		if !prepared { // 仅失败时释放任务占用。
			restartPending.Store(false) // 恢复请求资格。
		} // 结束失败处理。
	}() // 注册清理动作。
	executablePath, err := os.Executable() // 定位当前主程序。
	if err != nil {                        // 路径查询失败时保留服务。
		return nil, fmt.Errorf("获取程序路径失败: %w", err) // 返回诊断信息。
	} // 结束路径检查。
	executablePath = normalizeRestartExecutablePath(executablePath) // 兼容更新后进程仍返回隐藏旧镜像路径。
	directory := filepath.Dir(executablePath)                       // 助手和日志放在安装目录。
	if _, err = os.Stat(executablePath); err != nil {               // 确认目标程序存在。
		return nil, fmt.Errorf("待启动程序不存在: %w", err) // 保留当前服务。
	} // 结束目标检查。
	updaterPath, err := updaterpayload.Ensure(executablePath) // 每次重启校验内嵌助手，客户不需要单独更新附件。
	if err != nil {                                           // 无法安全释放助手时不退出当前服务。
		return nil, fmt.Errorf("准备内嵌重启助手失败: %w", err) // 返回实际文件或资源错误。
	} // 结束内嵌助手检查。
	workdir, err := os.Getwd() // 保持原工作目录，避免加载另一份配置。
	if err != nil {            // 无法获取工作目录时停止准备。
		return nil, fmt.Errorf("获取工作目录失败: %w", err) // 返回路径错误。
	} // 结束工作目录检查。
	if healthURL == "" { // 调用方未提供地址时使用实际端口。
		healthURL = RestartHealthURL() // 避免固定端口导致反复重试。
	} // 结束地址处理。
	oldExePath := oldExecutablePath // 保存更新替换时产生的独立旧程序备份。
	if oldExePath == "" {           // 兼容普通重启和旧版本更新调用。
		oldExePath = filepath.Join(directory, "."+filepath.Base(executablePath)+".old") // 沿用 go-update 默认备份名称。
	} else {
		oldExePath, err = filepath.Abs(oldExePath) // 将调用方提供的备份路径统一为绝对路径。
		if err != nil {                            // 备份路径无效时保留当前服务。
			return nil, fmt.Errorf("解析旧程序备份路径失败: %w", err) // 返回路径错误。
		} // 结束路径解析。
	} // 结束备份路径选择。
	ready, err := os.CreateTemp(directory, ".abgi-restart-ready-*.json") // 分配独立握手文件名。
	if err != nil {                                                      // 无法写入安装目录时保留服务。
		return nil, fmt.Errorf("创建重启握手文件失败: %w", err) // 返回权限错误。
	} // 结束握手文件检查。
	readyPath := ready.Name()                                                       // 保存握手路径。
	_ = ready.Close()                                                               // 释放文件以供助手写入。
	_ = os.Remove(readyPath)                                                        // 由助手在就绪后创建文件。
	defer os.Remove(readyPath)                                                      // 清理握手文件。
	logPath := filepath.Join(directory, "restart_auto-bgi.log")                     // 统一用户可查日志路径。
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644) // 接收参数错误和助手退出信息。
	if err != nil {                                                                 // 日志不可写时不关闭主服务。
		return nil, fmt.Errorf("打开重启日志失败: %w", err) // 返回日志错误。
	} // 结束日志检查。
	defer logFile.Close()            // 父进程只保留握手期间的日志句柄。
	cmd := exec.Command(updaterPath, // 启动内容已校验的内嵌助手，保留带空格路径。
		"--pid", strconv.Itoa(os.Getpid()), // 只等待当前主进程。
		"--exe", executablePath, // 明确主程序绝对路径。
		"--workdir", workdir, // 保持配置加载目录。
		"--version", targetVersion, // 指定期望版本。
		"--health-url", healthURL, // 指定当前服务地址。
		"--old-exe", oldExePath, // 指定本次更新生成的旧程序备份。
		"--allow-rollback="+strconv.FormatBool(allowRollback), // 普通重启禁止使用历史备份回滚。
		"--ready-file", readyPath, // 要求助手确认互斥与进程监控已经就绪。
		"--log", logPath, // 汇总所有阶段的日志。
	) // 结束结构化参数。
	cmd.Dir = workdir                                                                   // 沿用原工作目录。
	setRestartWebPortEnv(cmd)                                                           // 给新实例交接固定端口，不重放一次性启动命令。
	cmd.Stdout, cmd.Stderr = logFile, logFile                                           // 保留助手启动失败的具体原因。
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // 助手独立运行且不弹窗。
	if err = cmd.Start(); err != nil {                                                  // 仅启动命令成功尚不等于助手就绪。
		return nil, fmt.Errorf("启动重启助手失败: %w", err) // 保留主进程。
	} // 结束启动调用检查。
	waitDone := make(chan error, 1)                  // 监听助手提前退出。
	go func() { waitDone <- cmd.Wait() }()           // 回收助手进程句柄。
	deadline := time.NewTimer(15 * time.Second)      // 防止旧助手不支持协议时无限等待。
	defer deadline.Stop()                            // 释放超时计时器。
	ticker := time.NewTicker(100 * time.Millisecond) // 短间隔读取就绪确认。
	defer ticker.Stop()                              // 释放轮询计时器。
	for !prepared {                                  // 直到助手确认接管或报告失败。
		select { // 同时监控退出、超时与确认文件。
		case err = <-waitDone: // 拒绝重复助手或旧协议时保留当前服务。
			return nil, fmt.Errorf("内嵌重启助手未就绪即退出: %v；请查看 %s", err, logPath) // 主程序自动管理助手，不再要求客户配套更新。
		case <-deadline.C: // 握手超时后取消本次助手。
			_ = cmd.Process.Kill()                               // 仅结束本次启动的助手。
			return nil, fmt.Errorf("重启助手就绪确认超时，请查看 %s", logPath) // 不退出仍可用的主进程。
		case <-ticker.C: // 读取助手已接管的证据。
			var ack struct { // 定义握手内容。
				PID    int `json:"pid"`       // 助手进程标识。
				OldPID int `json:"parentPid"` // 被接管的主进程标识，与助手就绪协议一致。
			} // 结束握手结构。
			body, readErr := os.ReadFile(readyPath)                                                                                   // 允许写入尚未完成时继续等待。
			prepared = readErr == nil && json.Unmarshal(body, &ack) == nil && ack.PID == cmd.Process.Pid && ack.OldPID == os.Getpid() // 校验确认属于本次任务。
		} // 结束握手事件处理。
	} // 结束就绪等待。
	autoLog.Sugar.Infof("内嵌重启助手已就绪，旧 PID=%d，助手 PID=%d，助手路径=%s，健康地址=%s，允许回滚=%t", os.Getpid(), cmd.Process.Pid, updaterPath, healthURL, allowRollback) // 记录实际内容版本与接管信息。
	var exitOnce sync.Once                                                                                                                           // 防止重复安排退出。
	return func() {                                                                                                                                  // HTTP 调用方必须先写入并刷新响应。
		exitOnce.Do(func() { // 同一助手只安排一次退出。
			go func() { // 异步让出时间发送完整 HTTP 响应。
				time.Sleep(1500 * time.Millisecond) // 等待响应写入网络。
				autoLog.Sync()                      // 刷新主程序日志。
				systray.Quit()                      // 通过正常退出回调完成资源清理。
			}() // 执行响应完成后的退出流程。
		}) // 结束一次性退出调度。
	}, nil // 返回就绪后的退出动作。
} // 结束助手准备。

// normalizeRestartExecutablePath 将隐藏旧镜像名称还原为真正的主程序路径。
func normalizeRestartExecutablePath(path string) string { // 兼容默认和带时间戳的备份名称。
	name := filepath.Base(path)                                            // 读取进程文件名。
	if !strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".old") { // 普通主程序路径无需转换。
		return path // 保留当前路径。
	} // 结束普通路径判断。
	stem := strings.TrimSuffix(strings.TrimPrefix(name, "."), ".old") // 去除隐藏和备份后缀。
	parts := strings.Split(stem, ".")                                 // 分离可能追加的时间戳。
	if len(parts) > 1 {                                               // 仅尝试识别带时间戳的自定义备份。
		if _, parseErr := strconv.ParseInt(parts[len(parts)-1], 10, 64); parseErr == nil { // 最后一段为数字时移除时间戳。
			stem = strings.Join(parts[:len(parts)-1], ".") // 恢复原始程序文件名。
		} // 结束时间戳判断。
	} // 结束备份名称解析。
	return filepath.Join(filepath.Dir(path), stem) // 返回主程序绝对或原有路径。
} // 结束路径规范化。

// RestartProgram 安排普通重启且禁止回滚历史版本。
func RestartProgram() error { // 保持原有无参调用入口。
	return RestartProgramWithOptions("", "") // 使用当前服务端口。
} // 结束普通重启入口。

// RestartProgramWithVersion 安排在线更新后的重启。
func RestartProgramWithVersion(targetVersion string) error { // 保持版本调用入口。
	return RestartProgramWithOptions(targetVersion, "") // 使用实际健康地址。
} // 结束版本入口。

// RestartProgramWithOptions 供无 HTTP 响应的定时任务安排退出。
func RestartProgramWithOptions(targetVersion, healthURL string) error { // 保持现有定时调用兼容。
	return RestartProgramWithOptionsAndBackup(targetVersion, healthURL, "") // 兼容旧调用并使用默认备份路径。
} // 结束兼容入口。

// RestartProgramWithOptionsAndBackup 供更新任务传递本次唯一旧程序备份。
func RestartProgramWithOptionsAndBackup(targetVersion, healthURL, oldExecutablePath string) error { // 供无 HTTP 响应的定时任务安排退出。
	// 日志、脚本等独立发起的重启也要等当前更新完成，避免退出时打断安装。
	release, acquired := TryBeginProgramMaintenance()
	if !acquired {
		return ErrProgramMaintenanceBusy
	}
	exit, err := PrepareRestartWithBackup(targetVersion, healthURL, targetVersion != "", oldExecutablePath) // 更新有目标版本时才允许回滚。
	if err != nil {                                                                                         // 助手未就绪时不关闭服务。
		release()
		return err // 报告准确错误。
	} // 结束准备错误处理。
	exit()     // 安排主进程清理与退出。
	return nil // 表示助手已经接管。
} // 结束定时重启入口。
