// abgi-updater 使用独立进程完成重启、健康检查和受控回滚。
package main // 声明独立更新助手入口包。

import ( // 导入更新助手需要的标准库。
	"auto-bgi/genshin/helpercli"
	"context"       // 为健康请求设置总超时。
	"encoding/json" // 解析健康响应和写入就绪信息。
	"errors"        // 创建明确的流程错误。
	"flag"          // 解析结构化命令行参数。
	"fmt"           // 格式化错误和日志。
	"io"            // 限制健康响应大小。
	"net/http"      // 请求本机健康接口。
	"net/url"       // 校验健康接口地址。
	"os"            // 管理文件和程序退出。
	"os/exec"       // 无参数启动主程序。
	"path/filepath" // 规范化含空格的安装路径。
	"strings"       // 清理版本文本。
	"time"          // 控制等待、超时和退避。
) // 结束标准库导入。

var errUnconfirmedCleanup = errors.New("新进程清理未确认，禁止再次启动") // 标记不能安全重试的进程清理错误。

// updaterOptions 保存父进程传入的重启参数。
type updaterOptions struct { // 定义强类型重启参数。
	pid           int             // 等待退出的旧进程标识。
	exe           string          // 主程序的绝对路径。
	workdir       string          // 主程序工作目录。
	version       string          // 更新后期望的版本。
	healthURL     string          // 无认证健康接口地址。
	oldExe        string          // 本次更新的旧程序备份。
	logPath       string          // 用户可查看的故障日志。
	readyFile     string          // 父进程确认助手已就绪的文件。
	allowRollback bool            // 仅在线更新显式允许恢复旧程序。
	wait          time.Duration   // 旧进程自然退出的期限。
	health        time.Duration   // 每次启动的健康检查期限。
	retries       int             // 最大启动尝试次数。
	oldProcess    *trackedProcess // 就绪握手前固定的旧进程对象。
} // 结束重启参数定义。

// main 将退出码统一交给执行函数，确保所有资源先被关闭。
func main() { // 定义命令行入口。
	os.Exit(execute()) // 执行流程并返回对应退出码。
} // 结束命令行入口。

// execute 保证错误返回时也释放日志和互斥句柄。
func execute() int { // 执行独立助手流程。
	if len(os.Args) > 1 && os.Args[1] == "genshin-update" {
		return helpercli.Execute(os.Args[2:])
	}
	opts, err := parseOptions() // 解析并检查所有命令行参数。
	if err != nil {             // 参数无效时禁止通知父进程退出。
		fmt.Fprintln(os.Stderr, err) // 输出具体参数错误。
		return 2                     // 返回参数错误状态。
	} // 结束参数错误处理。
	log, closeLog, err := openLog(opts.logPath) // 打开统一追加日志。
	if err != nil {                             // 日志不可写时安全拒绝重启。
		fmt.Fprintln(os.Stderr, err) // 输出日志错误。
		return 1                     // 返回启动失败状态。
	} // 结束日志错误处理。
	defer closeLog()                             // 在所有退出路径关闭日志。
	release, err := acquireUpdaterLock(opts.exe) // 按主程序路径排他持有更新助手锁。
	if err != nil {                              // 已有助手或互斥访问失败时拒绝重复执行。
		log("拒绝启动助手：%v，旧 PID=%d", err, opts.pid) // 记录重复助手及旧进程标识。
		return 1                                 // 不写就绪文件，保留父进程运行。
	} // 结束互斥获取错误处理。
	defer release()   // 全部重试和回滚结束后才释放锁。
	if opts.pid > 0 { // 在父进程读取就绪标记并退出前固定进程身份。
		opts.oldProcess, err = openTrackedProcess(opts.pid) // 打开原始父进程句柄防止握手后 PID 复用。
		if err != nil {                                     // 无法可靠观察父进程时禁止确认就绪。
			log("打开旧进程失败，保留父进程，旧 PID=%d，原因=%v", opts.pid, err) // 记录无法接管重启的原因。
			return 1                                           // 不发布就绪文件。
		} // 结束父进程句柄检查。
		defer opts.oldProcess.close() // 最终退出前关闭原始父进程句柄。
	} // 结束握手前进程固定。
	log("重启助手已就绪，旧 PID=%d，程序=%s，目标版本=%s，健康地址=%s，允许回滚=%t", opts.pid, opts.exe, opts.version, opts.healthURL, opts.allowRollback) // 记录完整重启上下文。
	if err = writeReadyFile(opts); err != nil {                                                                                 // 将互斥已持有的状态通知父进程。
		log("写入助手就绪文件失败：%v", err) // 记录父进程不能安全退出的原因。
		return 1                  // 保留父进程继续服务。
	} // 结束就绪通知错误处理。
	if err = runUpdate(opts, log); err != nil { // 等待旧进程并执行单一重启流程。
		log("自动重启失败：%v", err) // 记录最终失败及回滚结果。
		return 1              // 返回失败结果。
	} // 结束流程错误处理。
	log("自动重启成功，目标版本=%s", opts.version) // 仅在健康检查通过后记录成功。
	return 0                            // 返回健康恢复成功状态。
} // 结束独立助手执行流程。

// parseOptions 解析路径、时间和明确的回滚授权。
func parseOptions() (updaterOptions, error) { // 定义参数解析函数。
	var opts updaterOptions                                                            // 创建参数结构。
	flag.IntVar(&opts.pid, "pid", 0, "旧进程 PID")                                        // 接收旧进程标识。
	flag.StringVar(&opts.exe, "exe", "", "主程序路径")                                      // 接收主程序路径。
	flag.StringVar(&opts.workdir, "workdir", "", "工作目录")                               // 接收工作目录。
	flag.StringVar(&opts.version, "version", "", "目标版本")                               // 接收目标版本。
	flag.StringVar(&opts.healthURL, "health-url", "", "健康检查地址")                        // 接收健康检查地址。
	flag.StringVar(&opts.oldExe, "old-exe", "", "本次更新的旧版本备份")                          // 接收回滚备份。
	flag.StringVar(&opts.logPath, "log", "", "日志路径")                                   // 接收日志路径。
	flag.StringVar(&opts.readyFile, "ready-file", "", "助手就绪通知文件")                      // 接收每批次唯一的就绪文件。
	flag.BoolVar(&opts.allowRollback, "allow-rollback", false, "仅在线更新允许回滚")            // 默认禁止普通重启恢复陈旧备份。
	waitSeconds := flag.Int("wait-seconds", 35, "等待旧进程秒数")                             // 设置退出等待期限。
	healthSeconds := flag.Int("health-seconds", 90, "健康检查秒数")                          // 设置单次启动健康期限。
	flag.IntVar(&opts.retries, "retries", 4, "启动尝试次数")                                 // 设置有限启动次数。
	flag.Parse()                                                                       // 解析父进程传入的独立参数。
	if opts.exe == "" || opts.pid < 0 || opts.pid == os.Getpid() || flag.NArg() != 0 { // 拒绝缺失路径、危险进程和意外位置参数。
		return opts, errors.New("主程序路径和旧 PID 无效，布尔参数请使用 --allow-rollback=true") // 返回参数诊断。
	} // 结束基础参数检查。
	var err error                          // 保存路径解析错误。
	opts.exe, err = filepath.Abs(opts.exe) // 将主程序路径转为绝对路径。
	if err != nil {                        // 路径不可解析时拒绝启动。
		return opts, fmt.Errorf("解析主程序路径失败：%w", err) // 返回具体路径错误。
	} // 结束主程序路径检查。
	if opts.workdir == "" { // 未传工作目录时使用安装目录。
		opts.workdir = filepath.Dir(opts.exe) // 设置默认工作目录。
	} // 结束工作目录默认设置。
	opts.workdir, err = filepath.Abs(opts.workdir) // 统一工作目录为绝对路径。
	if err != nil {                                // 无效目录不能用于启动。
		return opts, fmt.Errorf("解析工作目录失败：%w", err) // 返回目录错误。
	} // 结束工作目录检查。
	if opts.healthURL == "" { // 未指定接口时保留默认端口行为。
		opts.healthURL = "http://127.0.0.1:14250/api/aBgiUpdate/version" // 设置默认本机接口。
	} // 结束健康接口默认设置。
	address, err := url.Parse(opts.healthURL)                                                        // 校验健康地址格式。
	if err != nil || address.Host == "" || (address.Scheme != "http" && address.Scheme != "https") { // 拒绝无法调用的健康地址。
		return opts, errors.New("健康检查地址必须为完整的 HTTP 地址") // 返回健康地址错误。
	} // 结束健康地址检查。
	if opts.logPath == "" { // 未传日志路径时使用安装目录。
		opts.logPath = filepath.Join(opts.workdir, "restart_auto-bgi.log") // 兼容已有故障日志位置。
	} // 结束日志默认设置。
	if opts.oldExe == "" { // 兼容在线更新留下的隐藏备份名称。
		opts.oldExe = filepath.Join(opts.workdir, "."+filepath.Base(opts.exe)+".old") // 仅推导路径，不默认授权回滚。
	} // 结束备份路径设置。
	if opts.readyFile != "" { // 显式传入就绪文件时校验绝对路径。
		opts.readyFile, err = filepath.Abs(opts.readyFile) // 规范化批次就绪文件路径。
		if err != nil {                                    // 就绪路径无效时保留父进程。
			return opts, fmt.Errorf("解析就绪文件路径失败：%w", err) // 返回握手路径错误。
		} // 结束就绪路径错误处理。
	} // 结束就绪文件检查。
	if *waitSeconds < 1 || *healthSeconds < 1 || opts.retries < 1 { // 拒绝无限重试或无意义的等待配置。
		return opts, errors.New("等待时间、健康检查时间和启动次数必须为正数") // 返回期限配置错误。
	} // 结束等待参数检查。
	opts.wait = time.Duration(*waitSeconds) * time.Second     // 转换旧进程等待期限。
	opts.health = time.Duration(*healthSeconds) * time.Second // 转换服务健康期限。
	return opts, nil                                          // 返回可执行配置。
} // 结束参数解析。

// writeReadyFile 仅在助手已持有互斥并打开日志后发布就绪状态。
func writeReadyFile(opts updaterOptions) error { // 定义父子进程握手。
	if opts.readyFile == "" { // 兼容旧调用者未提供握手文件。
		return nil // 保留命令行兼容行为。
	} // 结束旧调用兼容处理。
	payload, err := json.Marshal(map[string]int{"pid": os.Getpid(), "parentPid": opts.pid}) // 记录助手和父进程标识。
	if err != nil {                                                                         // 序列化失败时不发布就绪状态。
		return err // 返回序列化错误。
	} // 结束就绪内容编码。
	file, err := os.OpenFile(opts.readyFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600) // 拒绝复用旧批次就绪文件。
	if err != nil {                                                                   // 文件创建失败时拒绝重启。
		return err // 返回文件创建错误。
	} // 结束就绪文件创建。
	_, writeErr := file.Write(payload) // 写入助手身份信息。
	if writeErr == nil {               // 写入完成后刷盘确认内容完整。
		writeErr = file.Sync() // 避免父进程读取未完成数据。
	} // 结束就绪文件刷盘。
	closeErr := file.Close() // 关闭就绪文件句柄。
	if writeErr != nil {     // 写入失败时移除不完整标记。
		_ = os.Remove(opts.readyFile) // 清理当前助手创建的残缺文件。
		return writeErr               // 返回写入错误。
	} // 结束写入错误处理。
	return closeErr // 返回最终文件关闭状态。
} // 结束就绪握手。

// openLog 以追加模式记录每个助手的独立进程身份。
func openLog(path string) (func(string, ...any), func(), error) { // 定义统一日志创建器。
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil { // 确保日志目录存在。
		return nil, func() {}, fmt.Errorf("创建日志目录失败：%w", err) // 返回目录创建错误。
	} // 结束目录准备。
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644) // 打开可追加日志。
	if err != nil {                                                           // 日志不可写时停止重启。
		return nil, func() {}, fmt.Errorf("打开日志失败：%w", err) // 返回日志访问错误。
	} // 结束日志打开。
	logger := func(format string, args ...any) { // 为各阶段日志统一加上助手身份。
		_, _ = fmt.Fprintf(file, "[%s] [助手 PID=%d] %s\n", time.Now().Format("2006-01-02 15:04:05.000"), os.Getpid(), fmt.Sprintf(format, args...)) // 一次写入时间、进程和阶段信息。
	} // 结束日志写入函数。
	return logger, func() { _ = file.Close() }, nil // 返回写入与清理函数。
} // 结束日志创建器。

// runUpdate 保证失败进程退出后才重试，普通重启永不回滚旧备份。
func runUpdate(opts updaterOptions, log func(string, ...any)) error { // 定义可靠重启流程。
	if opts.pid > 0 { // 存在旧进程时先固定它的系统句柄。
		old := opts.oldProcess // 优先使用就绪握手前固定的父进程对象。
		var err error          // 保存独立调用时的进程打开错误。
		if old == nil {        // 测试和内部直接调用时自行固定进程身份。
			old, err = openTrackedProcess(opts.pid) // 打开旧进程句柄避免进程标识复用。
		} // 结束旧进程对象获取。
		if err != nil { // 无法观察旧进程时不能擅自判断已退出。
			return fmt.Errorf("无法确认旧 PID=%d 的状态：%w", opts.pid, err) // 安全返回访问错误。
		} // 结束旧进程句柄打开。
		defer old.close()                                  // 流程结束时关闭旧进程句柄。
		log("等待旧进程退出，旧 PID=%d，期限=%s", opts.pid, opts.wait) // 记录等待目标和期限。
		exited, err := old.waitExit(opts.wait)             // 等待同一个进程对象退出。
		if err != nil {                                    // 系统查询错误不能作为退出成功。
			return fmt.Errorf("等待旧 PID=%d 退出失败：%w", opts.pid, err) // 返回等待错误。
		} // 结束等待状态检查。
		if !exited { // 自然退出超时后仅强制结束目标进程。
			log("旧进程退出超时，强制结束旧 PID=%d", opts.pid)           // 记录强杀阶段。
			if err = stopAndConfirm(old, log); err != nil { // 确认进程对象真正退出。
				return fmt.Errorf("旧进程未释放，禁止启动新实例：%w", err) // 阻止两个主程序同时运行。
			} // 结束旧进程清理检查。
		} // 结束自然退出超时处理。
		log("旧 PID=%d 已退出", opts.pid) // 记录旧实例退出成功。
	} // 结束旧进程处理。
	// 主进程退出后按旧备份路径和主程序路径清理子进程，兼容 Windows 仍报告原始映像路径的情况。
	for _, imagePath := range []string{opts.oldExe, opts.exe} {
		if err := terminateProcessesByImagePath(imagePath, os.Getpid(), log); err != nil {
			return fmt.Errorf("清理旧程序映像进程失败：%w", err)
		}
	}
	var lastErr error                                      // 保留最后一次启动失败原因。
	for attempt := 1; attempt <= opts.retries; attempt++ { // 在明确上限内执行重试。
		log("启动尝试=%d/%d，目标版本=%s", attempt, opts.retries, opts.version) // 记录尝试次数。
		process, err := launchProgram(opts)                            // 启动一个无额外参数的新实例。
		if err == nil {                                                // 只有进程句柄已固定才开始检查健康。
			log("新进程已启动，PID=%d，尝试=%d/%d", process.pid, attempt, opts.retries) // 记录实际新进程身份。
			err = waitHealth(opts, process, log)                              // 检查对应进程的版本接口。
			if err == nil {                                                   // 健康确认后保留主程序运行。
				process.close()                                                        // 关闭助手持有的进程句柄。
				if cleanupErr := removeFileWithRetry(opts.oldExe); cleanupErr != nil { // 新进程健康后再清理旧程序备份。
					log("旧程序备份清理失败，后续启动将继续重试，路径=%s，原因=%v", opts.oldExe, cleanupErr) // 清理失败不影响已健康的新进程。
				} else {
					log("旧程序备份已清理，路径=%s", opts.oldExe) // 记录备份生命周期结束。
				} // 结束旧备份清理。
				return nil // 返回重启成功。
			} // 结束启动成功处理。
			log("健康检查失败，PID=%d，尝试=%d/%d，原因=%v", process.pid, attempt, opts.retries, err) // 记录具体健康失败原因。
			cleanupErr := stopAndConfirm(process, log)                                   // 结束本次失败进程并确认已退出。
			process.close()                                                              // 无论清理成败都释放进程句柄。
			if cleanupErr != nil {                                                       // 未确认失败进程退出时禁止再启动。
				return fmt.Errorf("健康失败：%v；清理失败，停止重试：%w", err, cleanupErr) // 记录不能安全继续的原因。
			} // 结束失败进程清理检查。
		} else { // 启动调用失败时记录操作系统错误。
			log("启动失败，尝试=%d/%d，原因=%v", attempt, opts.retries, err) // 记录启动失败详情。
			if errors.Is(err, errUnconfirmedCleanup) {             // 无法确认刚创建的进程退出时停止整个重启流程。
				return err // 禁止重试或回滚再创建实例。
			} // 结束启动清理失败保护。
		} // 结束本次尝试处理。
		lastErr = err               // 保留失败原因用于最终诊断。
		if attempt < opts.retries { // 还有尝试机会时使用递增退避。
			delay := time.Duration(attempt) * 2 * time.Second // 给端口和文件占用释放时间。
			log("等待 %s 后重试", delay)                           // 记录退避间隔。
			time.Sleep(delay)                                 // 等待下一次启动。
		} // 结束退避处理。
	} // 结束有限启动尝试。
	if !opts.allowRollback { // 普通重启和 BGI 更新不允许恢复 ABGI 陈旧版本。
		return fmt.Errorf("启动尝试已耗尽，未授权回滚，主程序和备份保持原状：%w", lastErr) // 明确报告失败而非误报成功。
	} // 结束普通重启保护。
	log("本次在线更新允许回滚，备份=%s，启动失败原因=%v", opts.oldExe, lastErr) // 记录显式授权的回滚阶段。
	if err := rollbackExecutable(opts, log); err != nil {   // 仅在线更新恢复本次旧程序。
		return fmt.Errorf("新版启动失败：%v；回滚失败：%w", lastErr, err) // 返回组合失败原因。
	} // 结束回滚文件检查。
	rollbackOpts := opts                        // 复制健康检查配置。
	rollbackOpts.version = ""                   // 回滚旧程序时不要求新版本号。
	process, err := launchProgram(rollbackOpts) // 无参数启动恢复后的程序。
	if err != nil {                             // 旧程序创建进程失败时明确报告。
		return fmt.Errorf("旧程序已恢复但启动失败：%w", err) // 返回回滚启动错误。
	} // 结束回滚启动检查。
	defer process.close()                                         // 回滚流程完成后关闭句柄。
	log("回滚进程已启动，PID=%d", process.pid)                            // 记录回滚进程身份。
	if err = waitHealth(rollbackOpts, process, log); err != nil { // 确认回滚程序实际提供健康接口。
		cleanupErr := stopAndConfirm(process, log)                   // 清理无法健康启动的旧程序。
		return fmt.Errorf("回滚后健康检查失败：%v；进程清理结果：%v", err, cleanupErr) // 明确区分文件恢复和服务恢复。
	} // 结束回滚健康检查。
	return fmt.Errorf("新版启动失败：%v；已回滚且旧程序健康，PID=%d", lastErr, process.pid) // 回滚成功仍保留更新失败状态。
} // 结束可靠重启流程。

// retryFileOperation 对杀毒软件或文件索引造成的短暂占用执行有限重试。
func retryFileOperation(operation func() error) error { // 统一文件删除和重命名的退避策略。
	var lastErr error                           // 保存最后一次系统错误。
	for attempt := 1; attempt <= 6; attempt++ { // 将总等待控制在几秒内，避免助手无限阻塞。
		if err := operation(); err == nil { // 文件操作成功时立即返回。
			return nil // 结束有限重试。
		} else {
			lastErr = err // 记录本次占用或权限错误。
		} // 结束本次操作检查。
		if attempt < 6 { // 尚有机会时等待占用释放。
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond) // 使用递增退避减少竞争。
		} // 结束退避等待。
	} // 结束有限重试。
	return lastErr // 返回最终系统错误。
} // 结束文件操作重试。

// removeFileWithRetry 删除旧程序备份，并兼容文件本来已被清理的情况。
func removeFileWithRetry(path string) error { // 供成功重启后的清理复用。
	return retryFileOperation(func() error { // 将删除操作交给统一退避流程。
		err := os.Remove(path)  // 尝试释放隐藏或唯一备份文件。
		if os.IsNotExist(err) { // 文件已不存在时视为清理成功。
			return nil // 结束幂等删除。
		} // 结束不存在判断。
		return err // 保留 Windows 访问被拒绝等原始错误。
	}) // 结束删除操作。
} // 结束删除重试。

// renameFileWithRetry 为回滚阶段的 Windows 重命名提供短暂占用重试。
func renameFileWithRetry(source, destination string) error { // 避免旧备份刚释放时立即重命名失败。
	return retryFileOperation(func() error { // 将重命名操作交给统一退避流程。
		return os.Rename(source, destination) // 保留系统返回的具体错误。
	}) // 结束重命名操作。
} // 结束重命名重试。

// launchProgram 固定实际启动的进程句柄，禁止后续通过重用的 PID 清理其他进程。
func launchProgram(opts updaterOptions) (*trackedProcess, error) { // 定义无参数进程启动。
	command := exec.Command(opts.exe)       // 使用独立可执行路径避免命令拼接。
	command.Dir = opts.workdir              // 使用安装目录作为工作目录。
	if err := command.Start(); err != nil { // 创建主程序进程。
		return nil, err // 返回创建进程错误。
	} // 结束进程创建检查。
	process, err := openTrackedProcess(command.Process.Pid) // 在标准库仍持有句柄时固定进程对象。
	if err != nil {                                         // 无法跟踪新进程时用原始句柄清理。
		killErr := command.Process.Kill()        // 只结束当前创建的进程对象。
		state, waitErr := command.Process.Wait() // 确认本次创建的进程已经退出。
		if waitErr != nil || state == nil {      // 等待没有返回真实退出状态时不能继续重试。
			return nil, fmt.Errorf("%w：跟踪错误=%v；终止结果=%v；等待结果=%v", errUnconfirmedCleanup, err, killErr, waitErr) // 明确标记进程清理不确定。
		} // 结束新进程清理确认。
		return nil, fmt.Errorf("跟踪新进程失败：%v；结束结果=%v；等待结果=%v", err, killErr, waitErr) // 返回清理诊断。
	} // 结束进程跟踪检查。
	_ = command.Process.Release() // 仅保留助手自己的固定进程句柄。
	return process, nil           // 返回可安全查询及结束的进程对象。
} // 结束主程序启动。

// stopAndConfirm 只结束被句柄固定的进程，任何查询错误都阻止后续启动。
func stopAndConfirm(process *trackedProcess, log func(string, ...any)) error { // 定义安全失败清理。
	running, err := process.running() // 先查询目标进程对象当前状态。
	if err != nil {                   // 查询失败时不能假设进程已经结束。
		return fmt.Errorf("查询 PID=%d 失败：%w", process.pid, err) // 返回明确查询错误。
	} // 结束清理状态查询。
	if !running { // 已结束的对象无需再次发送终止操作。
		log("进程已退出，无需强杀，PID=%d", process.pid) // 记录安全跳过清理。
		return nil                            // 返回已确认退出。
	} // 结束已退出处理。
	if err = process.terminate(); err != nil { // 终止目标对象但不递归终止助手自身。
		exited, waitErr := process.waitExit(0) // 处理进程刚好自然退出的竞争。
		if waitErr != nil || !exited {         // 无法确认退出时中止重试。
			return fmt.Errorf("结束 PID=%d 失败：%v；退出确认=%v", process.pid, err, waitErr) // 返回终止和查询诊断。
		} // 结束终止竞争检查。
	} // 结束终止错误处理。
	exited, err := process.waitExit(10 * time.Second) // 等待操作系统确认目标进程退出。
	if err != nil || !exited {                        // 清理未完成时不能创建另一个实例。
		return fmt.Errorf("PID=%d 清理后仍未确认退出，已退出=%t，原因=%v", process.pid, exited, err) // 明确阻止后续重试。
	} // 结束清理完成检查。
	log("已结束并确认进程退出，PID=%d", process.pid) // 记录清理结果。
	return nil                            // 返回可以安全重试。
} // 结束安全失败清理。

// waitHealth 同时验证存活进程、目标版本和健康接口返回的进程身份。
func waitHealth(opts updaterOptions, process *trackedProcess, log func(string, ...any)) error { // 定义进程健康检查。
	ctx, cancel := context.WithTimeout(context.Background(), opts.health)  // 限定本次检查总时长。
	defer cancel()                                                         // 退出检查时释放计时器。
	transport := &http.Transport{Proxy: nil}                               // 本机健康请求直接连接避免代理返回其他服务。
	defer transport.CloseIdleConnections()                                 // 完成后释放空闲连接。
	client := &http.Client{Timeout: 3 * time.Second, Transport: transport} // 限定单次网络等待。
	var lastErr error                                                      // 保存最后一次失败诊断。
	for ctx.Err() == nil {                                                 // 在总期限内继续检查。
		running, err := process.running() // 查询固定进程对象是否存活。
		if err != nil {                   // 访问失败时停止本次健康检查。
			return fmt.Errorf("查询新进程 PID=%d 失败：%w", process.pid, err) // 返回状态查询错误。
		} // 结束存活查询错误处理。
		if !running { // 主程序提前退出时立即反馈。
			return fmt.Errorf("新进程 PID=%d 已退出，退出码=%d", process.pid, process.exitCode) // 返回真实退出信息。
		} // 结束提前退出处理。
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, opts.healthURL, nil) // 创建绑定总超时的健康请求。
		if err != nil {                                                                      // 请求参数不可解析时无需重试。
			return fmt.Errorf("创建健康请求失败：%w", err) // 返回请求构建错误。
		} // 结束请求创建检查。
		request.Header.Set("Cache-Control", "no-cache") // 避免中间缓存返回旧实例状态。
		response, err := client.Do(request)             // 请求父进程指定的服务地址。
		if err == nil {                                 // 网络恢复后进一步校验响应内容。
			body, readErr := io.ReadAll(io.LimitReader(response.Body, 4097)) // 限制响应体大小并识别超限。
			_ = response.Body.Close()                                        // 关闭响应体释放连接。
			switch {                                                         // 区分不同健康检查失败阶段。
			case readErr != nil: // 响应读取失败时保留错误。
				err = fmt.Errorf("读取健康响应失败：%w", readErr) // 记录读取错误。
			case response.StatusCode != http.StatusOK: // 非成功响应不能证明服务健康。
				err = fmt.Errorf("健康响应状态=%d，内容=%q", response.StatusCode, string(body)) // 记录状态码和有限响应内容。
			case len(body) > 4096: // 超大响应说明目标接口异常。
				err = errors.New("健康响应超过 4096 字节") // 记录响应大小错误。
			default: // 状态正确且响应完整时检查服务身份。
				err = matchHealth(body, opts.version, process.pid) // 同时验证版本和可选进程标识。
			} // 结束健康响应分类。
		} // 结束网络响应处理。
		if err == nil { // 接口内容匹配后再次排除进程已退出。
			running, err = process.running() // 重查返回响应时的实际存活状态。
			if err == nil && running {       // 进程存活且身份正确才算启动成功。
				log("健康检查成功，PID=%d，目标版本=%s", process.pid, opts.version) // 记录确认的实例身份。
				return nil                                              // 返回服务实际恢复。
			} // 结束健康成功检查。
			return fmt.Errorf("健康响应后进程未确认存活，PID=%d，原因=%v", process.pid, err) // 返回进程竞争错误。
		} // 结束健康内容成功处理。
		lastErr = err                                                       // 保存最近一次检查失败原因。
		log("健康检查未通过，PID=%d，地址=%s，原因=%v", process.pid, opts.healthURL, err) // 记录可诊断的检查结果。
		select {                                                            // 等待下次轮询或总超时。
		case <-ctx.Done(): // 超时后立即结束等待。
		case <-time.After(2 * time.Second): // 正常轮询间隔为两秒。
		} // 结束轮询等待。
	} // 结束健康检查循环。
	return fmt.Errorf("健康检查超时，PID=%d，期限=%s，最后原因=%v", process.pid, opts.health, lastErr) // 返回完整超时诊断。
} // 结束进程健康检查。

// matchHealth 为新服务严格匹配 PID，并兼容旧服务只返回版本的格式。
func matchHealth(body []byte, expected string, pid int) error { // 定义健康响应校验。
	var payload struct { // 定义兼容的新旧健康数据。
		Version    string `json:"version"`    // 读取服务报告的版本。
		PID        *int   `json:"pid"`        // 用指针区分旧接口缺失和无效的零值。
		InstanceID string `json:"instanceId"` // 读取实例身份供日志诊断。
	} // 结束健康响应结构。
	actual := strings.TrimSpace(string(body)) // 默认兼容纯文本版本格式。
	if strings.HasPrefix(actual, "{") {       // JSON 格式必须能够完整解码。
		if err := json.Unmarshal(body, &payload); err != nil { // 拒绝损坏的 JSON 响应。
			return fmt.Errorf("健康响应 JSON 无效：%w", err) // 返回解析错误。
		} // 结束响应解析检查。
		actual = strings.TrimSpace(payload.Version)    // 使用结构化版本字段。
		if payload.PID != nil && *payload.PID != pid { // 新版接口必须来自刚启动的实际进程。
			return fmt.Errorf("健康进程不匹配，期望 PID=%d，实际 PID=%d，实例=%s", pid, *payload.PID, payload.InstanceID) // 拒绝旧实例或竞争实例。
		} // 结束进程身份校验。
	} // 结束结构化健康响应处理。
	if actual == "" || (expected != "" && actual != strings.TrimSpace(expected)) { // 拒绝空版本和错误版本。
		return fmt.Errorf("健康版本不匹配，期望=%q，实际=%q", expected, actual) // 返回明确版本差异。
	} // 结束版本校验。
	return nil // 返回健康响应匹配。
} // 结束健康响应校验。

// rollbackExecutable 仅在显式授权时恢复备份，并保留失败的新程序。
func rollbackExecutable(opts updaterOptions, log func(string, ...any)) error { // 定义更新失败的文件恢复。
	if !opts.allowRollback { // 保护直接调用和普通重启路径。
		return errors.New("本次重启未授权回滚") // 拒绝使用陈旧备份。
	} // 结束回滚授权校验。
	if _, err := os.Stat(opts.oldExe); err != nil { // 确认本次更新备份可访问。
		return fmt.Errorf("旧版本备份不存在：%w", err) // 返回备份访问错误。
	} // 结束备份检查。
	failedPath := opts.exe + ".failed"                      // 生成失败版本保留路径。
	if err := removeFileWithRetry(failedPath); err != nil { // 拒绝覆盖无法安全移除的旧失败文件。
		return fmt.Errorf("清理上次失败文件失败：%w", err) // 返回失败文件错误。
	} // 结束旧失败文件清理。
	if _, statErr := os.Stat(opts.exe); statErr == nil { // 主程序存在时先保存失败版本。
		if err := renameFileWithRetry(opts.exe, failedPath); err != nil { // 将失败版本移出主路径。
			return fmt.Errorf("保存失败的新程序失败：%w", err) // 返回新程序保存错误。
		} // 结束失败版本保存检查。
	} else if !os.IsNotExist(statErr) { // 其他访问错误不能当作文件不存在。
		return fmt.Errorf("检查失败的新程序失败：%w", statErr) // 返回主程序访问错误。
	} // 结束现有程序检查。
	if err := renameFileWithRetry(opts.oldExe, opts.exe); err != nil { // 将旧程序恢复为主程序。
		restoreErr := renameFileWithRetry(failedPath, opts.exe)     // 回滚失败时尝试恢复主路径。
		return fmt.Errorf("恢复旧程序失败：%v；还原新程序结果：%v", err, restoreErr) // 记录两个文件操作结果。
	} // 结束备份恢复检查。
	log("旧程序文件已恢复，失败的新程序保留为=%s", failedPath) // 仅报告文件恢复阶段。
	return nil                               // 返回文件回滚完成。
} // 结束文件回滚。
