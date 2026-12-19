package OneRemote

import (
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"bytes"
	"errors"
	"fmt"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

// GbkToUtf8 将 GBK 字节流转换为 UTF-8 字符串
func GbkToUtf8(s []byte) (string, error) {
	reader := transform.NewReader(bytes.NewReader(s), simplifiedchinese.GBK.NewDecoder())
	d, err := io.ReadAll(reader)
	if err != nil {
		return "", err
	}
	return string(d), nil
}

type SessionInfo struct {
	SessionName string
	Username    string
	ID          string
	State       string
}

// GetDetailedSessions 获取所有多用户
func GetDetailedSessions() ([]SessionInfo, error) {
	// 使用完整路径调用 qwinsta
	cmd := exec.Command("C:\\Windows\\System32\\qwinsta.exe")
	// 会话列表会被页面定时刷新，禁止创建控制台，避免每次查询都闪出黑窗口。
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}

	// 获取混合输出（包含标准输出和错误输出）
	output, err := cmd.CombinedOutput()

	if len(output) == 0 {
		autoLog.Sugar.Errorf("[GetDetailedSessions] qwinsta 未输出任何内容, err: %v", err)
		if err != nil {
			return nil, fmt.Errorf("未获取到任何输出: %v", err)
		}
		return nil, fmt.Errorf("未获取到任何输出")
	}

	// 【关键步骤】解码 GBK 输出为 UTF-8
	utf8Str, err := GbkToUtf8(output)
	if err != nil {
		autoLog.Sugar.Errorf("[GetDetailedSessions] GBK 解码失败: %v, 原始字节长度: %d", err, len(output))
		return nil, fmt.Errorf("编码转换失败: %v", err)
	}

	autoLog.Sugar.Debugf("[GetDetailedSessions] qwinsta 原始输出:\n%s", utf8Str)

	lines := strings.Split(utf8Str, "\r\n")
	var results []SessionInfo

	// 正则匹配：匹配 2 个及以上的空格
	re := regexp.MustCompile(`\s{2,}`)

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.Contains(line, "会话名") || strings.Contains(line, "SESSIONNAME") {
			continue
		}

		// 处理当前会话标志 '>'
		line = strings.TrimPrefix(line, ">")
		line = strings.TrimSpace(line)

		fields := re.Split(line, -1)

		// 动态解析列
		s := SessionInfo{}
		if len(fields) >= 2 {
			// 如果第一列是数字，说明没有会话名（SessionName 为空）
			if regexp.MustCompile(`^\d+$`).MatchString(fields[0]) {
				s.ID = fields[0]
				if len(fields) >= 2 {
					s.State = fields[1]
				}
			} else {
				s.SessionName = fields[0]
				// 正常包含用户名的行通常有 4 列：会话名 用户名 ID 状态
				if len(fields) >= 4 {
					s.Username = fields[1]
					s.ID = fields[2]
					s.State = fields[3]
				} else if len(fields) == 3 {
					// 只有 会话名 ID 状态
					s.ID = fields[1]
					s.State = fields[2]
				}
			}

			//if !strings.EqualFold(strings.TrimSpace(s.Username), "#") {
			//	continue
			//}

			if s.ID != "" {
				autoLog.Sugar.Debugf("[GetDetailedSessions] 解析会话 -> 会话名:[%s] 用户名:[%s] ID:[%s] 状态:[%s] (列数:%d 原始行:[%s])",
					s.SessionName, s.Username, s.ID, s.State, len(fields), line)
				results = append(results, s)
			}
		}
	}
	autoLog.Sugar.Infof("[GetDetailedSessions] 共解析到 %d 个会话", len(results))
	return results, nil
}

func FindSessionIDByUsername(username string) (string, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return "", fmt.Errorf("username is empty")
	}

	sessions, err := GetDetailedSessions()
	if err != nil {
		autoLog.Sugar.Errorf("[FindSessionIDByUsername] 获取会话列表失败: %v", err)
		return "", err
	}

	var candidates []string
	for _, s := range sessions {
		if s.ID == "" {
			continue
		}
		candidates = append(candidates, fmt.Sprintf("用户名[%s]->ID[%s]", s.Username, s.ID))
		if strings.EqualFold(strings.TrimSpace(s.Username), username) {
			autoLog.Sugar.Infof("[FindSessionIDByUsername] 命中用户 [%s] -> 会话ID [%s]", username, s.ID)
			return s.ID, nil
		}
	}
	autoLog.Sugar.Errorf("[FindSessionIDByUsername] 未找到用户 [%s] 的会话, 当前所有会话: %v", username, candidates)
	return "", fmt.Errorf("未找到用户会话: %s", username)
}

func FindUsernameBySessionID(sessionID string) (string, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return "", fmt.Errorf("session ID is empty")
	}
	sessions, err := GetDetailedSessions()
	if err != nil {
		return "", err
	}
	for _, session := range sessions {
		if strings.TrimSpace(session.ID) == sessionID && strings.TrimSpace(session.Username) != "" {
			return strings.TrimSpace(session.Username), nil
		}
	}
	return "", fmt.Errorf("未找到会话 ID 对应的用户: %s", sessionID)
}

var externalUserStarter = startExternalOneRemoteUser

var ErrProfileSessionMismatch = errors.New("目标 Windows 会话与 RDP 档案账户不匹配")

type sessionLogoffDependencies struct {
	findSessionID    func(string) (string, error)
	sessionIdentity  func(string) (ProtectedAccountSummary, error)
	listProfiles     func() ([]ProfileView, error)
	stopProfile      func(string) error
	forceLogoff      func(string) error
	targetProfileID  string
	expectedIdentity *ProtectedAccountSummary
}

func currentSessionLogoffDependencies() sessionLogoffDependencies {
	return sessionLogoffDependencies{
		findSessionID:   logoutFindSessionID,
		sessionIdentity: validatedSessionIdentity,
		listProfiles:    defaultProfileStore.List,
		stopProfile:     defaultManager.StopProfile,
		forceLogoff:     logoutForce,
	}
}

// 启动1Remote用户
func StartOneRemoteUser(sessionName string) error {
	sessionName = strings.TrimSpace(sessionName)
	if sessionName == "" {
		autoLog.Sugar.Errorf("[StartOneRemoteUser] 会话名为空, 跳过启动")
		return fmt.Errorf("会话名为空")
	}

	return externalUserStarter(sessionName)
}

// StartRDPProfile connects an embedded RDP profile and applies its configured on-connect tasks.
func StartRDPProfile(reference string) error {
	if err := checkEmbeddedProfileMode(); err != nil {
		return err
	}
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return fmt.Errorf("RDP 档案不能为空")
	}
	return defaultManager.StartReference(reference)
}

// RunRDPProfileActions queues the programs explicitly bound to a connected
// RDP profile. It is used by the native RDP window shortcut.
func RunRDPProfileActions(profileID string) error {
	if err := checkEmbeddedProfileMode(); err != nil {
		return err
	}
	return defaultManager.RunBoundActions(strings.TrimSpace(profileID))
}

func EnsureRDPProfileForSessionAction(profileID string) error {
	if err := checkEmbeddedProfileMode(); err != nil {
		return err
	}
	// 此次连接仅为点名的程序准备会话，不额外投递整组自动任务。
	return defaultManager.connectProfile(strings.TrimSpace(profileID), false, false)
}

func checkEmbeddedProfileMode() error {
	if err := ensureRDPFeatureEnabled(); err != nil {
		return err
	}
	if EffectiveMode() != "embedded" {
		return fmt.Errorf("内置 RDP 当前未启用，请将 OneRemote.Mode 设置为 embedded")
	}
	return nil
}

// LogoffOneRemoteUser stops managed reconnects and logs off the referenced Windows session.
func LogoffOneRemoteUser(reference string) error {
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return fmt.Errorf("1Remote 用户名为空")
	}

	autoLog.Sugar.Infof("[LogoffOneRemoteUser] 准备注销:[%s]", reference)
	username := reference
	profile, resolveErr := defaultProfileStore.Resolve(reference)
	if resolveErr == nil {
		username = strings.TrimSpace(profile.Username)
	} else if !errors.Is(resolveErr, ErrProfileNotFound) {
		return fmt.Errorf("读取RDP档案失败: %w", resolveErr)
	}

	err := logoffSessionAndStopManagedProfile("", username, currentSessionLogoffDependencies())
	if err != nil {
		autoLog.Sugar.Errorf("[LogoffOneRemoteUser] 注销[%s]失败: %v", reference, err)
		return err
	}
	autoLog.Sugar.Infof("[LogoffOneRemoteUser] 注销[%s]完成", reference)
	return nil
}

// LogoffRDPProfile stops reconnecting and logs off an embedded RDP profile.
func LogoffRDPProfile(reference string) error {
	if err := ensureRDPFeatureEnabled(); err != nil {
		return err
	}
	if EffectiveMode() != "embedded" {
		return fmt.Errorf("内置 RDP 当前未启用，请将 OneRemote.Mode 设置为 embedded")
	}
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return fmt.Errorf("RDP 档案不能为空")
	}
	profile, err := defaultProfileStore.Resolve(reference)
	if err != nil {
		return err
	}
	return logoffManagedRDPProfile(profile, currentSessionLogoffDependencies())
}

func logoffManagedRDPProfile(profile Profile, dependencies sessionLogoffDependencies) error {
	if err := checkProtectedAccount(profile.Domain, profile.Username); err != nil {
		return err
	}
	identity, err := defaultIdentityProvider.AccountIdentity(profile.Domain, profile.Username)
	if err != nil {
		return fmt.Errorf("%w: 无法解析档案账户: %v", ErrProfileSessionMismatch, err)
	}
	if strings.TrimSpace(identity.SID) == "" {
		return fmt.Errorf("%w: 缺少可验证的账户 SID", ErrProfileSessionMismatch)
	}
	dependencies.targetProfileID = profile.ID
	dependencies.expectedIdentity = &identity
	return logoffSessionAndStopManagedProfile("", profile.Username, dependencies)
}

func (dependencies sessionLogoffDependencies) validateTargetSession(sessionID string) (ProtectedAccountSummary, error) {
	identity, err := dependencies.sessionIdentity(sessionID)
	if err != nil {
		return ProtectedAccountSummary{}, err
	}
	if expected := dependencies.expectedIdentity; expected != nil &&
		(strings.TrimSpace(identity.SID) == "" || !strings.EqualFold(strings.TrimSpace(expected.SID), strings.TrimSpace(identity.SID))) {
		return ProtectedAccountSummary{}, fmt.Errorf("%w: 会话 %s 不是档案 %s 的账户", ErrProfileSessionMismatch, sessionID, dependencies.targetProfileID)
	}
	return identity, nil
}

// logoffSessionAndStopManagedProfile 先完成安全校验，再停止同一 Windows 账户的托管重连并注销会话。
func logoffSessionAndStopManagedProfile(sessionID, username string, dependencies sessionLogoffDependencies) error {
	sessionID = strings.TrimSpace(sessionID)
	username = strings.TrimSpace(username)
	if sessionID == "" {
		if username == "" {
			return fmt.Errorf("会话 ID 和 Windows 用户名不能同时为空")
		}
		resolvedID, err := dependencies.findSessionID(username)
		if err != nil {
			return fmt.Errorf("查询用户[%s]会话失败: %w", username, err)
		}
		sessionID = strings.TrimSpace(resolvedID)
	}

	identity, err := dependencies.validateTargetSession(sessionID)
	if err != nil {
		return err
	}
	identity.Username = strings.TrimSpace(identity.Username)
	if identity.Username == "" {
		return fmt.Errorf("会话 %s 没有可解析的 Windows 用户", sessionID)
	}

	profiles, err := dependencies.listProfiles()
	if err != nil {
		return fmt.Errorf("读取RDP档案失败: %w", err)
	}
	for _, profile := range profiles {
		if !profileMatchesSessionIdentity(profile, identity) {
			continue
		}
		if err := dependencies.stopProfile(profile.ID); err != nil {
			return fmt.Errorf("停止RDP档案[%s]连接失败: %w", profile.Name, err)
		}
	}

	if dependencies.expectedIdentity != nil {
		if _, err := dependencies.validateTargetSession(sessionID); err != nil {
			return err
		}
	}
	if err := dependencies.forceLogoff(sessionID); err != nil {
		return fmt.Errorf("注销用户[%s]失败: %w", identity.Username, err)
	}
	return nil
}

func profileMatchesSessionIdentity(profile ProfileView, identity ProtectedAccountSummary) bool {
	if !strings.EqualFold(strings.TrimSpace(profile.Username), strings.TrimSpace(identity.Username)) {
		return false
	}
	if isLocalWindowsDomain(profile.Domain) {
		return isLocalWindowsDomain(identity.Domain)
	}
	return strings.EqualFold(strings.TrimSpace(profile.Domain), strings.TrimSpace(identity.Domain))
}

func startExternalOneRemoteUser(sessionName string) error {
	// 1Remote.exe 的路径，如果在环境变量中可直接写名
	// 注意：根据你的安装路径修改
	appPath := config.Cfg.OneRemote.LogFilePath
	autoLog.Sugar.Infof("[StartOneRemoteUser] 准备启动, 会话名:[%s] 程序路径:[%s]", sessionName, appPath)

	if _, err := os.Stat(appPath); err != nil {
		autoLog.Sugar.Errorf("[StartOneRemoteUser] 1Remote.exe 不存在或不可访问: %s, 错误: %v", appPath, err)
		return fmt.Errorf("1Remote.exe 不存在或不可访问: %s", appPath)
	}

	// 构造命令：1Remote.exe --launcher "MyWindowsServer"
	cmd := exec.Command(appPath, "--launcher", sessionName)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}

	// 运行命令
	err := cmd.Start()
	if err != nil {
		autoLog.Sugar.Errorf("[StartOneRemoteUser] 无法启动 1Remote: %v", err)
		return fmt.Errorf("无法启动 1Remote: %v", err)
	}

	autoLog.Sugar.Infof("[StartOneRemoteUser] 已成功触发 1Remote 连接: %s (PID:%d)", sessionName, cmd.Process.Pid)
	return nil
}

// RestartOneRemoteUser 注销并重新启动指定的 1Remote 用户。
func RestartOneRemoteUser(username string) error {
	username = strings.TrimSpace(username)
	autoLog.Sugar.Infof("[RestartOneRemoteUser] 准备重启用户:[%s]", username)

	err := restartOneRemoteUser(
		username,
		FindSessionIDByUsername,
		ForceLogoff,
		StartOneRemoteUser,
		time.Sleep,
	)
	if err != nil {
		autoLog.Sugar.Errorf("[RestartOneRemoteUser] 用户[%s]重启失败: %v", username, err)
		return err
	}

	autoLog.Sugar.Infof("[RestartOneRemoteUser] 用户[%s]重启完成", username)
	return nil
}

func restartOneRemoteUser(
	username string,
	findSessionID func(string) (string, error),
	forceLogoff func(string) error,
	startUser func(string) error,
	sleep func(time.Duration),
) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return fmt.Errorf("用户名为空")
	}

	sessionID, err := findSessionID(username)
	if err != nil {
		return fmt.Errorf("查询用户[%s]会话失败: %w", username, err)
	}
	if err := forceLogoff(sessionID); err != nil {
		return fmt.Errorf("注销用户[%s]失败: %w", username, err)
	}

	sleep(2 * time.Second)
	if err := startUser(username); err != nil {
		return fmt.Errorf("重新启动用户[%s]失败: %w", username, err)
	}

	return nil
}

// ForceLogoff 注销1Remote用户
// ForceLogoff 函数用于强制注销指定的远程会话
// 参数:
//
//	sessionID: 要注销的会话ID字符串
func ForceLogoff(sessionID string) error {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		autoLog.Sugar.Errorf("[ForceLogoff] 会话ID为空, 跳过注销")
		return fmt.Errorf("会话ID为空")
	}
	if err := checkProtectedSession(sessionID); err != nil {
		autoLog.Sugar.Warnf("[ForceLogoff] 拒绝注销受保护会话ID:[%s]: %v", sessionID, err)
		return err
	}

	autoLog.Sugar.Infof("[ForceLogoff] 准备注销会话ID:[%s]", sessionID)

	// 格式: logoff [ID] /server:[IP]
	cmd := exec.Command("logoff", sessionID)
	// 注销命令只需返回执行结果，使用 CREATE_NO_WINDOW 避免弹出控制台。
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	output, err := cmd.CombinedOutput()

	// logoff 在中文系统下输出为 GBK, 先解码避免日志乱码
	msg := strings.TrimSpace(string(output))
	if decoded, derr := GbkToUtf8(output); derr == nil {
		msg = strings.TrimSpace(decoded)
	}

	if err != nil {
		autoLog.Sugar.Errorf("[ForceLogoff] 强制注销会话ID[%s]失败: %v, output: %s", sessionID, err, msg)
		return fmt.Errorf("强制注销远程会话失败: %v, output: %s", err, msg)
	}

	autoLog.Sugar.Infof("[ForceLogoff] 已成功注销会话ID:[%s]", sessionID)
	return nil
}

type SystemPerformance struct {
	CPUUsage    string // CPU 使用率百分比
	MemoryUsage string // 内存使用率百分比
	GPUUsage    string // GPU 使用情况描述
}

// systemPerformanceState 保存性能采样缓存，并保证同一时间只有一个采样任务。
var systemPerformanceState = struct {
	sync.Mutex
	performance    SystemPerformance
	err            error
	sampledAt      time.Time
	inFlight       chan struct{}
	cpuInitialized bool
}{}

const (
	// systemPerformanceCacheTTL 限制性能采样的频率，适配前端较短的轮询周期。
	systemPerformanceCacheTTL = 5 * time.Second
	// gpuUnavailableCooldown 避免缺少 NVIDIA 工具时反复创建失败的子进程。
	gpuUnavailableCooldown = 5 * time.Minute
)

// gpuUsageState 缓存 nvidia-smi 路径和不可用状态，状态变更由互斥锁保护。
var gpuUsageState = struct {
	sync.Mutex
	path            string
	pathChecked     bool
	unavailableTill time.Time
}{}

// 电脑性能查询
func GetSystemPerformance() (SystemPerformance, error) {
	for {
		systemPerformanceState.Lock()
		// 先返回短期缓存，避免页面轮询重复读取系统指标和 GPU 信息。
		if !systemPerformanceState.sampledAt.IsZero() && time.Since(systemPerformanceState.sampledAt) < systemPerformanceCacheTTL {
			performance := systemPerformanceState.performance
			err := systemPerformanceState.err
			systemPerformanceState.Unlock()
			return performance, err
		}

		// 已有请求正在采样时等待其结果，避免并发请求重复执行采样逻辑。
		if systemPerformanceState.inFlight != nil {
			wait := systemPerformanceState.inFlight
			systemPerformanceState.Unlock()
			<-wait
			continue
		}

		// 使用关闭通道通知所有等待者，采样期间不持有缓存锁。
		systemPerformanceState.inFlight = make(chan struct{})
		systemPerformanceState.Unlock()
		break
	}

	performance, err := sampleSystemPerformance()

	systemPerformanceState.Lock()
	systemPerformanceState.performance = performance
	systemPerformanceState.err = err
	systemPerformanceState.sampledAt = time.Now()
	close(systemPerformanceState.inFlight)
	systemPerformanceState.inFlight = nil
	systemPerformanceState.Unlock()
	return performance, err
}

// sampleSystemPerformance 执行一次实际的系统性能采样。
func sampleSystemPerformance() (SystemPerformance, error) {
	var performance SystemPerformance

	// 1. 获取 CPU
	cpuPercent, err := getCPUPercent()
	if err != nil || len(cpuPercent) == 0 {
		autoLog.Sugar.Errorf("[GetSystemPerformance] 获取 CPU 使用率失败: %v, 返回值: %v", err, cpuPercent)
		performance.CPUUsage = "CPU 使用率: 获取失败"
	} else {
		performance.CPUUsage = fmt.Sprintf("CPU 使用率: %.2f%%", cpuPercent[0])
	}

	// 2. 获取内存信息
	v, err := mem.VirtualMemory()
	if err != nil || v == nil {
		autoLog.Sugar.Errorf("[GetSystemPerformance] 获取内存信息失败: %v", err)
		performance.MemoryUsage = "内存信息: 获取失败"
	} else {
		performance.MemoryUsage = fmt.Sprintf("总内存: %v MB, 已用比例: %.2f%%", v.Total/1024/1024, v.UsedPercent)
	}

	// 3. 获取 GPU 使用情况
	performance.GPUUsage = getGpuUsage()

	autoLog.Sugar.Debugf("[GetSystemPerformance] CPU:[%s] 内存:[%s] GPU:[%s]", performance.CPUUsage, performance.MemoryUsage, performance.GPUUsage)
	return performance, nil
}

// getCPUPercent 首次调用用短采样建立基准，后续使用非阻塞差值读取 CPU 区间平均值。
func getCPUPercent() ([]float64, error) {
	systemPerformanceState.Lock()
	initialized := systemPerformanceState.cpuInitialized
	systemPerformanceState.Unlock()

	cpuPercent, err := cpu.Percent(0, false)
	if initialized && err == nil && len(cpuPercent) > 0 {
		return cpuPercent, nil
	}

	// gopsutil 首次调用可能没有前一组 CPU 时间，短暂采样用于建立可靠基准。
	fallbackPercent, fallbackErr := cpu.Percent(200*time.Millisecond, false)
	systemPerformanceState.Lock()
	systemPerformanceState.cpuInitialized = true
	systemPerformanceState.Unlock()
	if fallbackErr == nil && len(fallbackPercent) > 0 {
		return fallbackPercent, nil
	}
	if err != nil {
		return cpuPercent, err
	}
	return fallbackPercent, fallbackErr
}

func getGpuUsage() string {
	gpuUsageState.Lock()
	now := time.Now()
	if gpuUsageState.unavailableTill.After(now) {
		gpuUsageState.Unlock()
		return "无法获取 GPU 信息"
	}

	// 只在首次需要时查找 nvidia-smi，缺失时进入冷却期，避免重复启动失败进程。
	if !gpuUsageState.pathChecked {
		gpuUsageState.path, _ = exec.LookPath("nvidia-smi")
		gpuUsageState.pathChecked = true
	}
	gpuPath := gpuUsageState.path
	if gpuPath == "" {
		gpuUsageState.unavailableTill = now.Add(gpuUnavailableCooldown)
		gpuUsageState.Unlock()
		autoLog.Sugar.Warnf("[getGpuUsage] 未找到 nvidia-smi，暂时跳过 GPU 查询")
		return "无法获取 GPU 信息"
	}
	gpuUsageState.Unlock()

	cmd := exec.Command(gpuPath, "--query-gpu=utilization.gpu,memory.used,memory.total", "--format=csv,noheader,nounits")
	// GPU 指标随页面轮询采集，以无控制台方式启动，避免周期性黑窗口闪烁。
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := cmd.Output()
	if err != nil {
		gpuUsageState.Lock()
		gpuUsageState.unavailableTill = time.Now().Add(gpuUnavailableCooldown)
		gpuUsageState.Unlock()
		autoLog.Sugar.Warnf("[getGpuUsage] 无法获取 GPU 信息(可能未安装 nvidia-smi): %v", err)
		return "无法获取 GPU 信息"
	}
	result := strings.TrimSpace(string(out))
	parts := strings.Split(result, ",")
	if len(parts) >= 3 {
		return fmt.Sprintf("负载: %s%%, 显存: %sMB / %sMB",
			strings.TrimSpace(parts[0]),
			strings.TrimSpace(parts[1]),
			strings.TrimSpace(parts[2]))
	}
	return result
}

func getWindowsGpuUsage() string {
	// 获取所有 GPU Engine 的 3D/Video 渲染利用率（包含核显）
	psCmd := `(Get-Counter '\GPU Engine(*3D*)\Utilization Percentage' -ErrorAction SilentlyContinue).CounterSamples | Measure-Object -Property CookedValue -Sum | Select-Object -ExpandProperty Sum`
	cmd := exec.Command("powershell", "-Command", psCmd)
	// 备用 GPU 采集同样禁止创建控制台，保持后台查询不打扰桌面。
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := cmd.Output()
	if err != nil {
		return "无法获取 GPU 信息"
	}

	usage := strings.TrimSpace(string(out))
	if usage == "" {
		usage = "0"
	}
	return fmt.Sprintf("核显 3D 负载: %.1f%%", parseFl(usage))
}

func parseFl(s string) float64 {
	var f float64
	fmt.Sscanf(s, "%f", &f)
	return f
}
