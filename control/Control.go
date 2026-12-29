package control

import (
	"auto-bgi/autoLog"
	"auto-bgi/bgipath"
	"auto-bgi/desktopcapture" // 统一使用物理像素截图，避免系统缩放裁剪桌面。
	"auto-bgi/genshin/maintenance"
	"context"
	"runtime"

	"auto-bgi/config"
	"bytes"
	"errors"
	"fmt"
	"image/jpeg"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/gin-gonic/gin"
	winapi "golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/go-vgo/robotgo"
	"github.com/lxn/win"
	"github.com/tidwall/gjson"
)

var (
	user32                   = syscall.NewLazyDLL("user32.dll")
	procFindWindow           = user32.NewProc("FindWindowW")
	procSetForegroundWnd     = user32.NewProc("SetForegroundWindow")
	procGetForeground        = user32.NewProc("GetForegroundWindow")
	procGetWindowTextW       = user32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
	getLastInputInfo         = user32.NewProc("GetLastInputInfo")
	gdi32                    = syscall.NewLazyDLL("gdi32.dll")
	shell32                  = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteExW      = shell32.NewProc("ShellExecuteExW")
)

// shellExecuteInfo 是 ShellExecuteExW 所需的最小结构，支持通过 UAC 提权运行 taskkill。
type shellExecuteInfo struct {
	cbSize       uint32  // 结构体大小，供 ShellExecuteExW 校验版本。
	fMask        uint32  // 指定返回提权 taskkill 的进程句柄。
	hwnd         uintptr // UAC 对话框的父窗口句柄，后台更新时为空。
	lpVerb       *uint16 // 使用 runas 动词触发管理员权限请求。
	lpFile       *uint16 // 要启动的系统 taskkill.exe 路径。
	lpParameters *uint16 // 传给 taskkill.exe 的进程树和会话过滤参数。
	lpDirectory  *uint16 // 子进程工作目录，保持系统默认目录。
	nShow        int32   // 隐藏 taskkill 控制台窗口。
	hInstApp     uintptr // ShellExecuteExW 返回的实例句柄。
	lpIDList     uintptr // 保留字段，当前调用不使用。
	lpClass      *uint16 // 保留字段，当前调用不使用。
	hkeyClass    uintptr // 保留字段，当前调用不使用。
	dwHotKey     uint32  // 保留字段，当前调用不使用。
	hIcon        uintptr // 保留字段，当前调用不使用。
	hProcess     uintptr // 提权 taskkill 进程句柄，用于等待完成。
}

const seeMaskNoCloseProcess = 0x00000040

// 打开软件
func OpenSoftware(programPath string) {
	// 只保护原神相关目标，打开其他软件不受原神维护状态影响。
	if maintenance.IsLaunchTarget(programPath) {
		release, permitErr := maintenance.Acquire()
		if permitErr != nil {
			autoLog.Sugar.Warnf("维护期间拒绝执行: %v", permitErr)
			return
		}
		defer release()
	}

	// 中文注释：使用绝对可执行路径直接启动，避免 cmd start 按当前工作目录重新解析路径。
	cleanPath := filepath.Clean(programPath)
	if !filepath.IsAbs(cleanPath) {
		// 中文注释：相对启动路径按 ABGI 可执行文件目录解析，避免终端目录影响更新后的启动。
		if executable, executableErr := os.Executable(); executableErr == nil {
			cleanPath = filepath.Join(filepath.Dir(executable), cleanPath)
		}
	}
	absolutePath, err := filepath.Abs(cleanPath)
	if err != nil {
		autoLog.Sugar.Errorf("解析软件路径失败: %v", err)
		return
	}
	if info, statErr := os.Stat(absolutePath); statErr != nil || info.IsDir() {
		if statErr != nil {
			autoLog.Sugar.Errorf("软件路径不存在: %s，原因: %v", absolutePath, statErr)
		} else {
			autoLog.Sugar.Errorf("软件路径不是可执行文件: %s", absolutePath)
		}
		return
	}

	// 中文注释：工作目录固定为程序目录，保证 BetterGI 的相对资源路径正确。
	cmd := exec.Command(absolutePath)
	cmd.Dir = filepath.Dir(absolutePath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	err = cmd.Start()
	if err != nil {
		fmt.Println("无法打开软件:", err)
		autoLog.Sugar.Errorf("无法打开软件: %v", err)
	} else {
		fmt.Println("打开成功:", absolutePath)
		autoLog.Sugar.Infof("打开成功: %s", absolutePath)
	}

}

func GetSysTemUser() string {
	// 优先使用标准库获取
	u, err := user.Current()
	if err == nil {
		// 在 Windows 下，u.Username 会返回 "DOMAIN\User" 格式
		return u.Username
	}

	// 备选方案：环境变量拼接
	domain := os.Getenv("USERDOMAIN")
	user := os.Getenv("USERNAME")
	if domain != "" && user != "" {
		return domain + "\\" + user
	}

	return user // 实在拿不到就只返用户名
}

// 关闭软件
func CloseSoftware() {
	if err := closeSoftware(false); err != nil {
		// 中文注释：普通关闭调用不能弹出 UAC，只记录真实原因供日志排查。
		autoLog.Sugar.Errorf("关闭 BetterGI 失败: %v", err)
	}
}

// CloseSoftwareForUpdate 关闭更新目标 BetterGI 及其自带更新进程，并在权限不足时请求一次 UAC 提权。
func CloseSoftwareForUpdate() error {
	return closeSoftware(true)
}

// CloseBetterGIOnly 仅关闭当前交互会话中的 BetterGI.exe，不结束原神子进程且不弹出 UAC。
func CloseBetterGIOnly(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !CheckProcessRunning("BetterGI.exe") {
		if autoLog.Sugar != nil {
			autoLog.Sugar.Info("未发现 BetterGI.exe 进程，无需关闭")
		}
		return nil
	}
	if err := closeProcess("BetterGI.exe", false, false); err != nil {
		return fmt.Errorf("%w（若 BetterGI 以管理员身份运行，请以管理员身份运行 ABGI）", err)
	}
	return nil
}

// CloseGenshinClientsOnly 尝试关闭当前交互会话中的原神客户端与米哈游启动器，不弹出 UAC。
func CloseGenshinClientsOnly(ctx context.Context) error {
	processNames := []string{"YuanShen.exe", "GenshinImpact.exe", "HYP.exe"}
	var errs []error
	for _, processName := range processNames {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			return errors.Join(errs...)
		}
		if !CheckProcessRunning(processName) {
			if autoLog.Sugar != nil {
				autoLog.Sugar.Infof("未发现 %s 进程，无需关闭", processName)
			}
			continue
		}
		if err := closeProcess(processName, false, true); err != nil {
			errs = append(errs, fmt.Errorf("%w（若 %s 以管理员身份运行，请以管理员身份运行 ABGI）", err, processName))
		}
	}
	return errors.Join(errs...)
}

// closeSoftware 按当前配置关闭 BetterGI；设置为不关闭原神时保留 BetterGI 启动的原神子进程。
func closeSoftware(allowElevation bool) error {
	//关闭软件之前，停止当前脚本/独立任务
	CancelTaskHotkey()
	time.Sleep(5 * time.Second)

	// 中文注释：普通关闭保持原行为，只处理 BetterGI.exe；更新关闭还要处理 BetterGI.update.exe，
	// 中文注释：避免自带更新器继续占用安装目录中的文件。
	processNames := []string{"BetterGI.exe"}
	if allowElevation {
		processNames = append(processNames, "BetterGI.update.exe")
	}
	// 中文注释：taskkill 的 /T 会递归结束子进程；当设置要求保留原神时必须去掉 /T，
	// 中文注释：否则 BetterGI 启动的 YuanShen.exe 会随父进程一起被强制关闭。
	terminateChildren := allowElevation || config.Cfg.Control.IsCloseYuanShen
	if !terminateChildren {
		autoLog.Sugar.Info("关闭 BetterGI 时保留原神子进程（IsCloseYuanShen=false）")
	}
	for _, processName := range processNames {
		// 中文注释：只按进程名和当前会话检查，不能附加 USERNAME 过滤；
		// 中文注释：提权进程、域用户和 tasklist 的权限查询都可能让 USERNAME 过滤漏报。
		if !CheckProcessRunning(processName) {
			autoLog.Sugar.Infof("未发现 %s 进程", processName)
			continue
		}
		if err := closeProcess(processName, allowElevation, terminateChildren); err != nil {
			// 中文注释：错误中明确保留具体进程名，前端才能区分 BetterGI 主进程和自带更新器。
			return err
		}
	}
	return nil
}

// closeProcess 按指定范围关闭 BetterGI，并在需要时通过 UAC 重试。
func closeProcess(processName string, allowElevation bool, terminateChildren bool) error {
	// 中文注释：更新流程需要递归关闭进程树；保留原神时只关闭 BetterGI 自身，避免误杀游戏客户端。
	// 中文注释：直接调用 taskkill.exe，避免经过 cmd /c 后路径和过滤参数再次被 shell 拆分。
	// 中文注释：设置超时，避免受保护子进程让更新事务永久阻塞。
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "taskkill.exe", taskkillProcessArgsWithChildren(processName, terminateChildren)...)

	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

	// 中文注释：保留 taskkill 的真实输出，便于诊断进程树未完全退出的情况。
	output, err := cmd.CombinedOutput()
	detail := strings.TrimSpace(string(output))
	if ctx.Err() != nil {
		err = fmt.Errorf("taskkill 超时: %w", ctx.Err())
	}
	if err == nil {
		autoLog.Sugar.Infof("%s进程树关闭命令执行成功，输出: %s", processName, detail)
		// 中文注释：taskkill 命令返回成功后仍给进程一小段退出时间，确认目录句柄已经释放。
		if waitForProcessExit(processName, 5*time.Second) {
			return nil
		}
		err = fmt.Errorf("taskkill 执行成功但 %s 仍在运行", processName)
	} else {
		autoLog.Sugar.Errorf("关闭 %s 执行命令出错: %v，输出: %s", processName, err, detail)
	}

	// 中文注释：taskkill 与目标进程退出存在竞态，命令失败但进程已消失时仍可继续更新。
	if !CheckProcessRunning(processName) {
		return nil
	}

	// 中文注释：BetterGI 以管理员身份运行时，普通 ABGI 进程无法打开其终止权限；
	// 中文注释：更新场景通过 ShellExecuteEx 请求一次管理员 taskkill，用户拒绝时返回明确错误。
	if allowElevation {
		if elevatedErr := runElevatedTaskkillForProcess(processName, terminateChildren); elevatedErr == nil {
			// 中文注释：管理员 taskkill 返回后再次确认进程退出，避免过早进入覆盖阶段。
			if waitForProcessExit(processName, 5*time.Second) {
				return nil
			}
			elevatedErr = fmt.Errorf("%s 仍在运行", processName)
			autoLog.Sugar.Errorf("管理员权限关闭 %s 失败: %v", processName, elevatedErr)
			return fmt.Errorf("关闭 %s 失败: %w；管理员兜底也失败: %v", processName, err, elevatedErr)
		} else {
			autoLog.Sugar.Errorf("管理员权限关闭 %s 失败: %v", processName, elevatedErr)
			return fmt.Errorf("关闭 %s 失败: %w；管理员兜底也失败: %v", processName, err, elevatedErr)
		}
	}
	return fmt.Errorf("关闭 %s 失败: %w", processName, err)
}

// closeProcessTree 保留旧的内部调用约定，按进程树关闭指定进程。
func closeProcessTree(processName string, allowElevation bool) error {
	return closeProcess(processName, allowElevation, true)
}

// runElevatedTaskkillForProcess 通过 UAC 提权执行指定进程的 taskkill，并等待命令结束。
func runElevatedTaskkillForProcess(processName string, terminateChildren bool) error {
	verb, err := winapi.UTF16PtrFromString("runas")
	if err != nil {
		return fmt.Errorf("准备 UAC 动词失败: %w", err)
	}
	file, err := winapi.UTF16PtrFromString("taskkill.exe")
	if err != nil {
		return fmt.Errorf("准备 taskkill 路径失败: %w", err)
	}
	parameters, err := winapi.UTF16PtrFromString(taskkillProcessCommandLineWithChildren(processName, terminateChildren))
	if err != nil {
		return fmt.Errorf("准备 taskkill 参数失败: %w", err)
	}

	info := shellExecuteInfo{
		cbSize:       uint32(unsafe.Sizeof(shellExecuteInfo{})),
		fMask:        seeMaskNoCloseProcess,
		lpVerb:       verb,
		lpFile:       file,
		lpParameters: parameters,
		nShow:        0,
	}
	result, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	if result == 0 {
		if callErr != nil {
			return fmt.Errorf("请求 UAC 提权失败: %w", callErr)
		}
		return errors.New("请求 UAC 提权失败")
	}
	if info.hProcess == 0 {
		return errors.New("UAC taskkill 未返回进程句柄")
	}

	processHandle := winapi.Handle(info.hProcess)
	defer winapi.CloseHandle(processHandle)
	waitResult, waitErr := winapi.WaitForSingleObject(processHandle, 30*1000)
	if waitErr != nil {
		return fmt.Errorf("等待管理员 taskkill 失败: %w", waitErr)
	}
	if waitResult != winapi.WAIT_OBJECT_0 {
		return errors.New("管理员 taskkill 超时")
	}
	var exitCode uint32
	if err := winapi.GetExitCodeProcess(processHandle, &exitCode); err != nil {
		return fmt.Errorf("读取管理员 taskkill 结果失败: %w", err)
	}
	if exitCode != 0 {
		return fmt.Errorf("管理员 taskkill 返回退出码 %d", exitCode)
	}
	return nil
}

// runElevatedTaskkill 保留旧的内部调用约定，默认关闭 BetterGI 主进程。
func runElevatedTaskkill() error {
	return runElevatedTaskkillForProcess("BetterGI.exe", true)
}

// waitForProcessExit 等待指定进程消失，避免进程刚收到关闭信号时仍持有安装目录句柄。
func waitForProcessExit(processName string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if !CheckProcessRunning(processName) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// CheckProcessRunning 检查指定进程名的进程是否在运行
func CheckProcessRunning(processName string) bool {
	// 中文注释：不能使用 USERNAME 过滤判断更新占用，提权进程、域用户和 tasklist 的权限查询都可能让过滤结果漏报。
	// 中文注释：CSV 输出不受系统语言影响，只解析第一列镜像名称。
	filter := fmt.Sprintf("IMAGENAME eq %s", processName)
	args := []string{"/FI", filter}
	if session, ok := currentWindowsSessionID(); ok {
		// 中文注释：按当前交互会话限定进程，避免误判其他登录用户的同名程序。
		args = append(args, "/FI", fmt.Sprintf("SESSION eq %d", session))
	}
	args = append(args, "/FO", "CSV", "/NH")
	cmd := exec.Command("tasklist.exe", args...)
	// 隐藏窗口
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	output, err := cmd.CombinedOutput()
	if err != nil {
		autoLog.Sugar.Errorf("检查进程失败: %v", err)
		return false
	}
	target := strings.ToLower(strings.TrimSpace(processName))
	for _, line := range strings.Split(string(output), "\n") {
		// 中文注释：tasklist /FO CSV /NH 的第一列是带引号的镜像名称，避免用 Contains 误匹配相似进程名。
		fields := strings.Split(line, ",")
		if len(fields) == 0 {
			continue
		}
		imageName := strings.Trim(strings.TrimSpace(fields[0]), `"`)
		if strings.EqualFold(strings.TrimSpace(imageName), target) {
			return true
		}
	}
	return false
}

// taskkillProcessArgs 构造只作用于当前交互会话的指定进程树关闭参数。
func taskkillProcessArgs(processName string) []string {
	return taskkillProcessArgsWithChildren(processName, true)
}

// taskkillProcessArgsWithChildren 构造指定进程的关闭参数，可选择是否递归结束子进程。
func taskkillProcessArgsWithChildren(processName string, terminateChildren bool) []string {
	args := []string{"/F", "/IM", processName}
	if terminateChildren {
		// 中文注释：/T 会递归结束子进程；保留原神时调用方会关闭该选项。
		args = append([]string{"/T"}, args...)
	}
	if session, ok := currentWindowsSessionID(); ok {
		// 中文注释：SESSION 过滤比 USERNAME 稳定，不会因为域名或提权令牌导致漏报。
		args = append(args, "/FI", fmt.Sprintf("SESSION eq %d", session))
	}
	return args
}

// taskkillProcessCommandLine 将参数转换成 ShellExecuteExW 可正确解析的命令行。
func taskkillProcessCommandLine(processName string) string {
	return taskkillProcessCommandLineWithChildren(processName, true)
}

// taskkillProcessCommandLineWithChildren 将指定关闭范围的参数转换成 ShellExecuteExW 命令行。
func taskkillProcessCommandLineWithChildren(processName string, terminateChildren bool) string {
	args := taskkillProcessArgsWithChildren(processName, terminateChildren)
	for index, arg := range args {
		if strings.ContainsAny(arg, " \t") {
			// 中文注释：SESSION 过滤表达式包含空格，必须整体加引号才能传给 taskkill。
			args[index] = `"` + strings.ReplaceAll(arg, `"`, `\"`) + `"`
		}
	}
	return strings.Join(args, " ")
}

// taskkillBetterGIArgs 保留旧的内部调用约定，默认构造 BetterGI.exe 参数。
func taskkillBetterGIArgs() []string {
	return taskkillProcessArgs("BetterGI.exe")
}

// taskkillBetterGICommandLine 保留旧的内部调用约定，默认构造 BetterGI.exe 命令行。
func taskkillBetterGICommandLine() string {
	return taskkillProcessCommandLine("BetterGI.exe")
}

// currentWindowsSessionID 获取 ABGI 当前所在的交互会话编号。
func currentWindowsSessionID() (uint32, bool) {
	var session uint32
	if err := winapi.ProcessIdToSessionId(uint32(os.Getpid()), &session); err != nil {
		// 中文注释：日志组件尚未初始化时仍返回失败状态，不能因诊断日志再次触发空指针。
		if autoLog.Sugar != nil {
			autoLog.Sugar.Warnf("获取当前 Windows 会话失败: %v", err)
		}
		return 0, false
	}
	return session, true
}

// CloseYuanShen 关闭软件
// CloseYuanShen 函数用于关闭原神游戏及其启动器
var CloseYuanShenWg sync.WaitGroup

func CloseYuanShen() {
	CloseYuanShenWg.Add(3)

	username := GetSysTemUser()
	autoLog.Sugar.Infof("当前window用户是：%s", username)

	go func() {
		defer CloseYuanShenWg.Done()
		// 创建命令用于强制关闭原神进程
		//cmd := exec.Command("taskkill", "/F", "/IM", "YuanShen.exe")
		cmd := exec.Command("cmd", "/c", "taskkill", "/F", "/IM", "YuanShen.exe", "/FI", fmt.Sprintf("USERNAME eq %s", username))
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

		// 执行命令并获取输出
		_, err := cmd.CombinedOutput()

		// 判断原神关闭结果
		if err != nil {
			autoLog.Sugar.Infof("原神已关闭")
		} else {
			autoLog.Sugar.Infof("原神关闭成功")
		}
	}()

	go func() {
		defer CloseYuanShenWg.Done()
		// 创建命令用于强制关闭原神启动器进程
		//cmd3 := exec.Command("taskkill", "/F", "/IM", "GenshinImpact.exe")
		cmd3 := exec.Command("cmd", "/c", "taskkill", "/F", "/IM", "GenshinImpact.exe", "/FI", fmt.Sprintf("USERNAME eq %s", username))
		// 执行命令并获取输出
		_, err3 := cmd3.CombinedOutput()

		// 判断启动器关闭结果
		if err3 != nil {
			autoLog.Sugar.Infof("原神国际已关闭")
		} else {
			autoLog.Sugar.Infof("原神国际关闭成功")
		}
	}()

	go func() {
		defer CloseYuanShenWg.Done()
		// 创建命令用于强制关闭原神启动器进程
		//cmd2 := exec.Command("taskkill", "/F", "/IM", "HYP.exe")
		cmd2 := exec.Command("cmd", "/c", "taskkill", "/F", "/IM", "HYP.exe", "/FI", fmt.Sprintf("USERNAME eq %s", username))

		// 执行命令并获取输出
		_, err2 := cmd2.CombinedOutput()

		// 判断启动器关闭结果
		if err2 != nil {
			autoLog.Sugar.Infof("原神启动器已关闭")
		} else {
			autoLog.Sugar.Infof("原神启动器关闭成功")
		}
	}()

	CloseYuanShenWg.Wait()

	// 等待3秒，确保原神完全关闭
	time.Sleep(2000 * time.Millisecond)

}

// 鼠标连续操作: type:类型 x:坐标  y   key:  DoubleClick time
func MouseAndKeyboardClicks(dataS string) {
	split := strings.Split(dataS, "*")
	for _, v := range split {
		data := strings.Split(v, "-")
		if data[0] == "Mouse" {
			autoLog.Sugar.Infof("电脑鼠标键盘操作---鼠标指令:%s", data)
			x, _ := strconv.Atoi(data[1])
			y, _ := strconv.Atoi(data[2])
			key := data[3]
			DoubleClick, _ := strconv.ParseBool(data[4])
			MouseClick(x, y, key, DoubleClick)
			d, _ := strconv.Atoi(data[5])
			time.Sleep(time.Duration(d) * time.Millisecond)
		} else if data[0] == "Keyboard" {
			autoLog.Sugar.Infof("电脑鼠标键盘操作---键盘指令:%s", data)
			pressKey(data[1])
			d, _ := strconv.Atoi(data[2])
			time.Sleep(time.Duration(d) * time.Millisecond)
		} else {
			autoLog.Sugar.Infof("电脑鼠标键盘操作---未知指令:%s", data)
		}

	}
}

func MouseClick(x, y int, key string, DoubleClick bool) {

	// 移动鼠标到指定位置
	robotgo.Move(x, y, 300)

	// 等待一小会儿，确保鼠标移动完成
	// 使用500毫秒的延迟，给系统足够时间完成鼠标移动
	time.Sleep(500 * time.Millisecond)

	// 模拟鼠标左键点击
	robotgo.Click(key, DoubleClick) // 第二个参数为 true 表示双击，false 表示单击
}

// CaptureScreenJPEG 以物理像素截取完整主屏并返回内存中的 JPEG。
func CaptureScreenJPEG() ([]byte, error) { // 保持桌面接口和通知截图的公共签名一致。
	img, err := desktopcapture.CapturePrimary() // 在局部 DPI 上下文中读取主屏真实尺寸并截图。
	if err != nil {                             // 截图失败时不继续编码，避免返回不完整桌面。
		return nil, fmt.Errorf("截图失败: %w", err) // 保留截图层提供的具体错误原因。
	} // 结束主屏截图错误判断。
	var encoded bytes.Buffer                                                       // 在内存中编码，避免新增临时文件。
	if err := jpeg.Encode(&encoded, img, &jpeg.Options{Quality: 70}); err != nil { // 保持现有 JPEG 质量和接口格式。
		return nil, err // 将编码错误交给原有调用方处理。
	} // 结束 JPEG 编码错误判断。
	return encoded.Bytes(), nil // 返回完整主屏的 JPEG 内容。
} // 结束桌面 JPEG 截图入口。

// ScreenShot captures the primary display and writes it to imgName.
func ScreenShot(imgName string) error {
	data, err := CaptureScreenJPEG()
	if err != nil {
		return err
	}

	dir := filepath.Dir(imgName)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("创建目录失败: %v", err)
	}
	return os.WriteFile(imgName, data, 0644)
}

func findWindow(className, windowName *uint16) (hwnd uintptr, err error) {
	ret, _, err := procFindWindow.Call(
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(windowName)),
	)
	if ret == 0 {
		return 0, err
	}
	return ret, nil
}

func setForegroundWindow(hwnd uintptr) bool {
	ret, _, _ := procSetForegroundWnd.Call(hwnd)
	return ret != 0
}

// 切换屏幕
func SwitchingScreens(name string) {
	windowTitle, _ := syscall.UTF16PtrFromString(name)

	hwnd, err := findWindow(nil, windowTitle)
	if err != nil || hwnd == 0 {

		autoLog.Sugar.Infof("找不到指定窗口:", err)
		return
	}

	success := setForegroundWindow(hwnd)
	if success {

		autoLog.Sugar.Infof("成功切换到窗口: %s", name)
	} else {
		autoLog.Sugar.Errorf("切换窗口失败")
	}
}

func getForegroundWindow() (hwnd uintptr) {
	ret, _, _ := procGetForeground.Call()
	return ret
}

func getWindowText(hwnd uintptr) string {
	length, _, _ := procGetWindowTextLengthW.Call(hwnd)
	if length == 0 {
		return ""
	}

	buf := make([]uint16, length+1)
	ret, _, _ := procGetWindowTextW.Call(
		hwnd,
		uintptr(unsafe.Pointer(&buf[0])),
		length+1,
	)
	if ret == 0 {
		return ""
	}

	// 转换UTF-16到Go字符串
	return syscall.UTF16ToString(buf)
}

// 获取当前窗口标题
func GetWindows() string {
	hwnd := getForegroundWindow()
	if hwnd == 0 {
		autoLog.Sugar.Infof("无法获取活动窗口句柄")
		return ""
	}

	title := getWindowText(hwnd)
	if title == "" {
		autoLog.Sugar.Infof("无法获取窗口标题或窗口标题为空")
		return ""
	}

	autoLog.Sugar.Infof("当前活动窗口标题: %s", title)
	return title
}

func HttpGet(url string) error {
	// 目标 URL
	//url := "http://localhost:8888"
	// 发送 GET 请求
	resp, err := http.Get(url)
	if err != nil {
		autoLog.Sugar.Infof("发送请求失败: %v", err)
		return err
	}
	defer resp.Body.Close() // 延迟关闭响应体
	// 检查响应状态码
	autoLog.Sugar.Infof("状态码: %d", resp.StatusCode)
	if resp.StatusCode == 200 {
		return nil
	}
	autoLog.Sugar.Errorf("状态码: %d", resp.StatusCode)
	return fmt.Errorf("状态码: %d", resp.StatusCode)
}

func mapHotkey(key string) string {
	key = strings.TrimSpace(key)
	switch key {
	// --- 重点补充：小键盘 (Robotgo 专用映射) ---
	case "NumPad0":
		return "numpad_0"
	case "NumPad1":
		return "numpad_1"
	case "NumPad2":
		return "numpad_2"
	case "NumPad3":
		return "numpad_3"
	case "NumPad4":
		return "numpad_4"
	case "NumPad5":
		return "numpad_5"
	case "NumPad6":
		return "numpad_6"
	case "NumPad7":
		return "numpad_7"
	case "NumPad8":
		return "numpad_8"
	case "NumPad9":
		return "numpad_9"
	case "Decimal":
		return "numpad_dot"
	case "Add":
		return "+"
	case "Subtract":
		return "-"
	case "Multiply":
		return "*"
	case "Divide":
		return "/"

	// --- OEM 符号键 ---
	case "OemOpenBrackets":
		return "["
	case "OemCloseBrackets":
		return "]"
	case "OemComma":
		return ","
	case "OemPeriod":
		return "."
	case "OemMinus":
		return "-"
	case "OemPlus":
		return "="
	case "Oem1":
		return ";"
	case "OemQuotes":
		return "'"
	case "Oem5":
		return "\\"
	case "OemQuestion":
		return "/"
	case "Oem3":
		return "`"

	// --- 顶部数字键 ---
	case "D1":
		return "1"
	case "D2":
		return "2"
	case "D3":
		return "3"
	case "D4":
		return "4"
	case "D5":
		return "5"
	case "D6":
		return "6"
	case "D7":
		return "7"
	case "D8":
		return "8"
	case "D9":
		return "9"
	case "D0":
		return "0"

	// --- 特殊控制键 ---
	case "Return":
		return "enter"
	case "Enter":
		return "enter"
	case "Escape":
		return "esc"
	case "Esc":
		return "esc"
	case "ESC":
		return "esc"
	case "escape":
		return "esc"
	case "Back":
		return "backspace"
	case "Space":
		return "space"
	case "Tab":
		return "tab"
	case "Capital":
		return "capslock"

	default:
		return strings.ToLower(key)
	}
}

func pressKey(key string) {
	hotkey := mapHotkey(key)
	err := robotgo.KeyTap(hotkey)
	if err != nil {
		autoLog.Sugar.Errorf("按键失败: %v", err)
	}
}

func PressKeyWeb(context *gin.Context) {
	value := context.Query("key")
	PressKey(value)
	autoLog.Sugar.Infof("PressKeyWeb按键成功: %s", value)
	context.JSON(200, "按键成功")
}

func PressKey(key string) {
	if err := PressKeyWithError(key); err != nil {
		autoLog.Sugar.Errorf("按键失败: %v", err)
	}
}

// PressKeyWithError 发送单个按键并把底层错误返回给需要确认输入结果的调用方。
func PressKeyWithError(key string) error {
	hotkey := mapHotkey(key)
	return robotgo.KeyTap(hotkey)
}

// CancelTaskHotkey 停止当前脚本/独立任务
func CancelTaskHotkey() {
	// 构建配置文件路径，从配置中获取基础路径并拼接配置文件名
	configPath, resolveErr := bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "Config.json")
	if resolveErr != nil {
		autoLog.Sugar.Errorf("解析取消任务配置路径失败: %v", resolveErr)
		return
	}
	if !filepath.IsAbs(configPath) {
		// 中文注释：相对 BetterGIAddress 也必须从 ABGI 程序目录解析。
		if executable, executableErr := os.Executable(); executableErr == nil {
			configPath = filepath.Join(filepath.Dir(executable), configPath)
		}
	}
	// 读取配置文件内容，忽略可能出现的错误
	configData, _ := os.ReadFile(configPath)

	// 从配置文件中获取取消任务的快捷键值
	value := gjson.Get(string(configData), "hotKeyConfig.cancelTaskHotkey")
	// 检查快捷键值是否存在，如果存在则执行按键操作
	if value.Exists() {
		autoLog.Sugar.Infof("取消任务快捷键: %s", value.String())
		pressKey(value.String())
	}
}

// 按ESC
func PressEsc() {
	autoLog.Sugar.Infof("按下ESC")
	pressKey("esc")
}

// 执行系统命令并获取输出
func getWmic(target string, property string) string {
	cmd := exec.Command("wmic", target, "get", property)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	lines := strings.Split(string(out), "\n")
	if len(lines) > 1 {
		return strings.TrimSpace(lines[1])
	}
	return ""
}

type lastInputInfo struct {
	cbSize uint32
	dwTime uint32
}

func GetIdleTime() (time.Duration, error) {
	var inputInfo lastInputInfo
	inputInfo.cbSize = uint32(unsafe.Sizeof(inputInfo))

	// 获取最后一次输入的时间戳（毫秒）
	_, _, err := getLastInputInfo.Call(uintptr(unsafe.Pointer(&inputInfo)))
	if err != nil && err.Error() != "The operation completed successfully." {
		return 0, err
	}

	// 获取系统运行时间
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	getTickCount := kernel32.NewProc("GetTickCount")
	t, _, _ := getTickCount.Call()

	idleMillis := uint32(t) - inputInfo.dwTime
	return time.Duration(idleMillis) * time.Millisecond, nil
}

const (
	autoStartRegistryPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	autoStartAppName      = "auto-bgi"
)

func getAutoStartCommand(autoStartArgs string) (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("获取程序路径失败: %w", err)
	}

	exePath, err = filepath.Abs(exePath)
	if err != nil {
		return "", fmt.Errorf("解析程序绝对路径失败: %w", err)
	}

	exeDir := filepath.Dir(exePath)
	autoStartArgs = strings.TrimSpace(autoStartArgs)
	if autoStartArgs != "" {
		autoStartArgs = " " + strings.ReplaceAll(autoStartArgs, `"`, `""`)
	}
	// Windows 的 Run 注册表不会自动把工作目录切到 exe 所在目录。
	// 这里先 cd 到程序目录，再启动 exe，避免 main.json 等相对路径读错。
	return fmt.Sprintf(`cmd /C "cd /d ""%s"" && start "" ""%s""%s"`, exeDir, exePath, autoStartArgs), nil
}

func IsAutoStartEnabled() (bool, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, autoStartRegistryPath, registry.QUERY_VALUE)
	if err != nil {
		if err == registry.ErrNotExist {
			return false, nil
		}
		return false, fmt.Errorf("打开自启动注册表失败: %w", err)
	}
	defer key.Close()

	value, _, err := key.GetStringValue(autoStartAppName)
	if err != nil {
		if err == registry.ErrNotExist {
			return false, nil
		}
		return false, fmt.Errorf("读取自启动注册表失败: %w", err)
	}

	expectedCommand, err := getAutoStartCommand(config.Cfg.Control.AutoStartArgs)
	if err != nil {
		return false, err
	}

	exePath, err := os.Executable()
	if err != nil {
		return false, err
	}

	exePath, err = filepath.Abs(exePath)
	if err != nil {
		return false, err
	}

	legacyCommand := fmt.Sprintf(`"%s"`, exePath)
	currentValue := strings.TrimSpace(value)

	return strings.EqualFold(currentValue, strings.TrimSpace(expectedCommand)) ||
		strings.EqualFold(currentValue, legacyCommand), nil
}

// 设置开机自启动
func SetAutoStart(enable bool, autoStartArgs string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, autoStartRegistryPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		autoLog.Sugar.Errorf("打开自启动注册表失败: %v", err)
		return fmt.Errorf("打开自启动注册表失败: %w", err)
	}
	defer key.Close()

	if !enable {
		err = key.DeleteValue(autoStartAppName)
		if err != nil && err != registry.ErrNotExist {
			autoLog.Sugar.Errorf("关闭开机自启动失败: %v", err)
			return fmt.Errorf("关闭开机自启动失败: %w", err)
		}
		autoLog.Sugar.Infof("已关闭开机自启动")
		return nil
	}

	command, err := getAutoStartCommand(autoStartArgs)
	if err != nil {
		autoLog.Sugar.Errorf("生成自启动命令失败: %v", err)
		return err
	}

	if err = key.SetStringValue(autoStartAppName, command); err != nil {
		autoLog.Sugar.Errorf("设置开机自启动失败: %v", err)
		return fmt.Errorf("设置开机自启动失败: %w", err)
	}

	autoLog.Sugar.Infof("已开启开机自启动: %s", command)
	return nil
}

const (
	// 通报窗口尺寸
	windowWidth  int32 = 520
	windowHeight int32 = 70

	// 通报距离屏幕顶部的距离
	windowTop int32 = 26

	// 动画定时器编号
	enterTimer uintptr = 1
	holdTimer  uintptr = 2
	exitTimer  uintptr = 3

	// 分层窗口参数
	lwaColorKey = 0x00000001
	lwaAlpha    = 0x00000002

	// 阻止窗口抢占焦点
	maNoActivate = 3

	// 自定义 TTF 文件名，放在项目根目录或 exe 旁边
	fontFile = "YourFont.ttf"

	// 自定义字体的内部名称，不一定等于文件名
	customFontFamily = "Your Font Family"

	// 找不到自定义字体时使用的 Windows 自带字体
	defaultFontFamily = "Microsoft YaHei UI"

	// 仅在当前进程中加载字体
	fontPrivate = 0x10
)

var (

	// 设置窗口透明度和透明颜色
	setLayeredWindowAttributes = user32.NewProc(
		"SetLayeredWindowAttributes",
	)

	// 填充窗口背景
	fillRect = user32.NewProc("FillRect")

	// 临时加载字体
	addFontResourceEx = gdi32.NewProc(
		"AddFontResourceExW",
	)

	// 卸载临时字体
	removeFontResourceEx = gdi32.NewProc(
		"RemoveFontResourceExW",
	)

	// 绘制资源
	noticeText      []uint16
	backgroundBrush win.HBRUSH
	noticeFont      win.HFONT

	// 该颜色会被 Windows 处理成完全透明
	transparentColor = rgb(1, 2, 3)

	// 屏幕和窗口位置
	screenWidth int32
	currentX    int32
	targetX     int32

	// 当前窗口透明度，范围为 0 到 255
	alpha int32
)

// rgb 将 RGB 颜色转换成 Windows COLORREF。
func rgb(red, green, blue byte) win.COLORREF {
	return win.COLORREF(
		uint32(red) |
			uint32(green)<<8 |
			uint32(blue)<<16,
	)
}

// findFontPath 查找自定义字体文件。
// 优先查找当前工作目录，然后查找 exe 所在目录。
func findFontPath(fileName string) (string, error) {
	currentPath := filepath.Join(".", fileName)

	if _, err := os.Stat(currentPath); err == nil {
		return filepath.Abs(currentPath)
	}

	exePath, err := os.Executable()
	if err != nil {
		return "", err
	}

	exeFontPath := filepath.Join(
		filepath.Dir(exePath),
		fileName,
	)

	if _, err := os.Stat(exeFontPath); err == nil {
		return exeFontPath, nil
	}

	return "", fmt.Errorf("找不到字体文件: %s", fileName)
}

// setWindowAlpha 设置窗口透明度。
// 0 表示完全透明，255 表示完全不透明。
func setWindowAlpha(hwnd win.HWND, value int32) {
	if value < 0 {
		value = 0
	}

	if value > 255 {
		value = 255
	}

	setLayeredWindowAttributes.Call(
		uintptr(hwnd),
		uintptr(transparentColor),
		uintptr(value),
		lwaColorKey|lwaAlpha,
	)
}

// moveWindow 移动窗口，但不改变窗口尺寸，也不抢占焦点。
func moveWindow(hwnd win.HWND, x int32) {
	win.SetWindowPos(
		hwnd,
		win.HWND_TOPMOST,
		x,
		windowTop,
		0,
		0,
		win.SWP_NOACTIVATE|
			win.SWP_NOSIZE|
			win.SWP_SHOWWINDOW,
	)
}

// paint 绘制透明背景和粉色文字。
func paint(hwnd win.HWND) {
	var paintStruct win.PAINTSTRUCT

	hdc := win.BeginPaint(hwnd, &paintStruct)
	if hdc == 0 {
		return
	}

	defer win.EndPaint(hwnd, &paintStruct)

	// 使用透明键颜色填充整个窗口。
	// SetLayeredWindowAttributes 会让这个颜色完全透明。
	backgroundRect := win.RECT{
		Left:   0,
		Top:    0,
		Right:  windowWidth,
		Bottom: windowHeight,
	}

	fillRect.Call(
		uintptr(hdc),
		uintptr(unsafe.Pointer(&backgroundRect)),
		uintptr(backgroundBrush),
	)

	// 选择自定义字体或系统默认字体。
	oldFont := win.SelectObject(
		hdc,
		win.HGDIOBJ(noticeFont),
	)

	defer win.SelectObject(hdc, oldFont)

	// 设置文字背景透明。
	win.SetBkMode(hdc, win.TRANSPARENT)

	// 设置粉色文字，颜色为 #FF69B4。
	win.SetTextColor(
		hdc,
		rgb(255, 105, 180),
	)

	// 文字绘制区域。
	textRect := win.RECT{
		Left:   10,
		Top:    0,
		Right:  windowWidth - 10,
		Bottom: windowHeight,
	}

	// 水平、垂直居中绘制一行文字。
	win.DrawTextEx(
		hdc,
		&noticeText[0],
		-1,
		&textRect,
		win.DT_CENTER|
			win.DT_VCENTER|
			win.DT_SINGLELINE|
			win.DT_END_ELLIPSIS,
		nil,
	)
}

// windowProc 处理窗口消息和动画。
func windowProc(
	hwnd win.HWND,
	message uint32,
	wParam uintptr,
	lParam uintptr,
) uintptr {
	switch message {
	case win.WM_PAINT:
		// 绘制通报文字。
		paint(hwnd)
		return 0

	case win.WM_ERASEBKGND:
		// 阻止系统擦除背景，减少动画闪烁。
		return 1

	case win.WM_NCHITTEST:
		// 鼠标事件穿透到下面的窗口。
		return ^uintptr(0)

	case win.WM_MOUSEACTIVATE:
		// 不抢占当前窗口焦点。
		return maNoActivate

	case win.WM_TIMER:
		switch wParam {
		case enterTimer:
			// 从屏幕右侧向中央移动。
			currentX -= 28

			// 移动过程中逐渐显示。
			alpha += 18
			if alpha > 255 {
				alpha = 255
			}

			// 到达屏幕顶部中央。
			if currentX <= targetX {
				currentX = targetX

				win.KillTimer(hwnd, enterTimer)

				// 在中央停留约 2.2 秒。
				win.SetTimer(
					hwnd,
					holdTimer,
					2200,
					0,
				)
			}

			moveWindow(hwnd, currentX)
			setWindowAlpha(hwnd, alpha)

		case holdTimer:
			// 停留结束，开始向左退出。
			win.KillTimer(hwnd, holdTimer)

			win.SetTimer(
				hwnd,
				exitTimer,
				16,
				0,
			)

		case exitTimer:
			// 向屏幕左侧移动。
			currentX -= 32

			// 移动过程中逐渐透明。
			alpha -= 18

			moveWindow(hwnd, currentX)
			setWindowAlpha(hwnd, alpha)

			// 完全透明或离开屏幕后销毁窗口。
			if currentX < -windowWidth || alpha <= 0 {
				win.KillTimer(hwnd, exitTimer)
				win.DestroyWindow(hwnd)
			}
		}

		return 0

	case win.WM_DESTROY:
		// 窗口销毁后退出消息循环。
		win.PostQuitMessage(0)
		return 0
	}

	return win.DefWindowProc(
		hwnd,
		message,
		wParam,
		lParam,
	)
}

func ShowTopNotice(text string) error {
	// Win32 窗口和消息循环必须运行在同一个系统线程。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var err error

	// 将通报文字转换成 Windows UTF-16 格式。
	noticeText, err = syscall.UTF16FromString(text)
	if err != nil {
		return fmt.Errorf("文字转换失败: %w", err)
	}

	// 默认使用 Windows 自带字体。
	selectedFontFamily := defaultFontFamily

	// 尝试查找自定义 TTF 文件。
	fontPath, fontPathErr := findFontPath(fontFile)

	if fontPathErr == nil {
		fontPathPointer, pointerErr := syscall.UTF16PtrFromString(
			fontPath,
		)

		if pointerErr == nil {
			// 尝试将自定义字体加载到当前进程。
			result, _, _ := addFontResourceEx.Call(
				uintptr(unsafe.Pointer(fontPathPointer)),
				fontPrivate,
				0,
			)

			if result != 0 {
				// 自定义字体加载成功。
				selectedFontFamily = customFontFamily

				// 程序结束时卸载自定义字体。
				defer removeFontResourceEx.Call(
					uintptr(unsafe.Pointer(fontPathPointer)),
					fontPrivate,
					0,
				)
			}
		}
	}

	// 如果字体文件不存在或加载失败，
	// selectedFontFamily 会保持为 Microsoft YaHei UI。
	className, err := syscall.UTF16PtrFromString(
		"AnimatedPinkNoticeWindow",
	)
	if err != nil {
		return err
	}

	instance := win.GetModuleHandle(nil)

	// 创建透明背景画刷。
	backgroundBrush = win.CreateBrushIndirect(
		&win.LOGBRUSH{
			LbStyle: win.BS_SOLID,

			LbColor: transparentColor,
		},
	)

	if backgroundBrush == 0 {
		return fmt.Errorf("创建背景画刷失败")
	}

	defer win.DeleteObject(
		win.HGDIOBJ(backgroundBrush),
	)

	// 创建字体。
	font := win.LOGFONT{
		// 负数表示按照字符实际高度设置字体。
		LfHeight: -24,

		// 半粗体。
		LfWeight: win.FW_SEMIBOLD,

		// 使用 Windows 默认字符集。
		LfCharSet: win.DEFAULT_CHARSET,

		// 开启抗锯齿。
		LfQuality: win.ANTIALIASED_QUALITY,
	}

	fontName, _ := syscall.UTF16FromString(
		selectedFontFamily,
	)

	copy(font.LfFaceName[:], fontName)

	noticeFont = win.CreateFontIndirect(&font)
	if noticeFont == 0 {
		return fmt.Errorf(
			"创建字体失败: %s",
			selectedFontFamily,
		)
	}

	defer win.DeleteObject(
		win.HGDIOBJ(noticeFont),
	)

	// 注册 Win32 窗口类。
	windowClass := win.WNDCLASSEX{
		CbSize: uint32(
			unsafe.Sizeof(win.WNDCLASSEX{}),
		),
		Style:         win.CS_HREDRAW | win.CS_VREDRAW,
		LpfnWndProc:   syscall.NewCallback(windowProc),
		HInstance:     instance,
		LpszClassName: className,
	}

	if win.RegisterClassEx(&windowClass) == 0 {
		return fmt.Errorf("注册窗口失败")
	}

	// 获取主显示器宽度。
	screenWidth = win.GetSystemMetrics(win.SM_CXSCREEN)

	// 最终停留位置为屏幕顶部中央。
	targetX = (screenWidth - windowWidth) / 2

	// 初始位置放在屏幕右侧外面。
	currentX = screenWidth

	// 初始状态完全透明。
	alpha = 0

	// 创建无边框、置顶、透明且不抢焦点的窗口。
	hwnd := win.CreateWindowEx(
		win.WS_EX_TOPMOST|
			win.WS_EX_TOOLWINDOW|
			win.WS_EX_NOACTIVATE|
			win.WS_EX_TRANSPARENT|
			win.WS_EX_LAYERED,
		className,
		className,

		// WS_POPUP 表示没有标题栏和边框。
		win.WS_POPUP,

		currentX,
		windowTop,
		windowWidth,
		windowHeight,
		0,
		0,
		instance,
		nil,
	)

	if hwnd == 0 {
		return fmt.Errorf("创建窗口失败")
	}

	moveWindow(hwnd, currentX)
	setWindowAlpha(hwnd, alpha)

	// 显示窗口，但不激活窗口。
	win.ShowWindow(
		hwnd,
		win.SW_SHOWNOACTIVATE,
	)

	win.UpdateWindow(hwnd)

	// 启动右侧进入动画。
	win.SetTimer(
		hwnd,
		enterTimer,
		16,
		0,
	)

	// Windows 消息循环。
	var message win.MSG

	for win.GetMessage(&message, 0, 0, 0) > 0 {
		win.TranslateMessage(&message)
		win.DispatchMessage(&message)
	}

	return nil
}
