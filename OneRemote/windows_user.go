package OneRemote

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"auto-bgi/autoLog"
	"github.com/google/uuid"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	windowsUserListRegistryPath     = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon\SpecialAccounts\UserList`
	explorerPoliciesSubKey          = `Software\Microsoft\Windows\CurrentVersion\Policies\Explorer`
	disableLocalMachineRunValue     = "DisableLocalMachineRun"
	disableLocalMachineRunOnceValue = "DisableLocalMachineRunOnce"
	profileListRegistryPath         = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList`
)

var (
	// setWindowsUserMachineStartupFunc 允许测试隔离真实注册表，同时保持生产默认实现。
	setWindowsUserMachineStartupFunc = setWindowsUserMachineStartupDisabled
	// setWindowsUserHiddenFunc 允许组合设置测试注入隐藏账户操作。
	setWindowsUserHiddenFunc = setWindowsUserHidden
	procRegLoadKeyW          = windows.NewLazySystemDLL("advapi32.dll").NewProc("RegLoadKeyW")
	procRegUnLoadKeyW        = windows.NewLazySystemDLL("advapi32.dll").NewProc("RegUnLoadKeyW")
)

func isWindowsUserSessionActive(profile Profile) (bool, error) {
	var sessions *windows.WTS_SESSION_INFO
	var count uint32
	if err := windows.WTSEnumerateSessions(0, 0, 1, &sessions, &count); err != nil {
		return false, fmt.Errorf("枚举 Windows 会话失败: %w", err)
	}
	if sessions == nil {
		return false, nil
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(sessions)))
	if count == 0 {
		return false, nil
	}

	requestedDomain := strings.TrimSpace(profile.Domain)
	for _, session := range unsafe.Slice(sessions, int(count)) {
		if !isWindowsUserSessionOccupied(session.State) {
			continue
		}
		username, err := queryWTSString(session.SessionID, wtsUserName)
		if err != nil || !strings.EqualFold(strings.TrimSpace(username), strings.TrimSpace(profile.Username)) {
			continue
		}
		if requestedDomain == "" || isLocalWindowsDomain(requestedDomain) {
			return true, nil
		}
		domain, err := queryWTSString(session.SessionID, wtsDomainName)
		if err == nil && strings.EqualFold(strings.TrimSpace(domain), requestedDomain) {
			return true, nil
		}
	}
	return false, nil
}

// findUserDisconnectedSessions 只返回与档案账户匹配的断开会话 ID。
func findUserDisconnectedSessions(profile Profile) ([]uint32, error) {
	var sessions *windows.WTS_SESSION_INFO
	var count uint32
	if err := windows.WTSEnumerateSessions(0, 0, 1, &sessions, &count); err != nil {
		return nil, fmt.Errorf("枚举 Windows 会话失败: %w", err)
	}
	if sessions == nil || count == 0 {
		return nil, nil
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(sessions)))

	target, targetErr := defaultIdentityProvider.AccountIdentity(profile.Domain, profile.Username)
	result := make([]uint32, 0)
	for _, session := range unsafe.Slice(sessions, int(count)) {
		if session.State != windows.WTSDisconnected {
			continue
		}
		identity, err := defaultIdentityProvider.SessionIdentity(session.SessionID)
		if err == nil && targetErr == nil && target.SID != "" && strings.EqualFold(identity.SID, target.SID) {
			result = append(result, session.SessionID)
			continue
		}
		username, userErr := queryWTSString(session.SessionID, wtsUserName)
		if userErr != nil || !strings.EqualFold(strings.TrimSpace(username), strings.TrimSpace(profile.Username)) {
			continue
		}
		domain, domainErr := queryWTSString(session.SessionID, wtsDomainName)
		// SID 已经解析成功却不匹配时不能回退到同名账户。
		if err == nil && targetErr == nil && identity.SID != "" && target.SID != "" {
			continue
		}
		if domainErr == nil && ((isLocalWindowsDomain(profile.Domain) && isLocalWindowsDomain(domain)) || strings.EqualFold(strings.TrimSpace(domain), strings.TrimSpace(profile.Domain))) {
			result = append(result, session.SessionID)
		}
	}
	return result, nil
}

// logoffDisconnectedSessionsForProfile 受保护账户校验后注销目标档案的断开会话。
func logoffDisconnectedSessionsForProfile(profile Profile, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	deadline := time.Now().Add(timeout)
	if err := checkProtectedAccount(profile.Domain, profile.Username); err != nil {
		return err
	}
	target, err := defaultIdentityProvider.AccountIdentity(profile.Domain, profile.Username)
	if err != nil || target.SID == "" {
		return fmt.Errorf("无法可靠解析清理目标账户 SID: %w", ErrProtectedAccount)
	}
	ids, err := findUserDisconnectedSessions(profile)
	if err != nil {
		return err
	}
	for _, id := range ids {
		identity, err := validatedSessionIdentity(strconv.FormatUint(uint64(id), 10))
		if err != nil {
			return err
		}
		if !strings.EqualFold(identity.SID, target.SID) {
			return fmt.Errorf("%w: 会话 %d 的账户已改变", ErrProfileSessionMismatch, id)
		}
		// 临近注销再核对状态，拒绝清理已重新连接的会话。
		state, exists, err := queryWindowsSessionState(id)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		if state != windows.WTSDisconnected {
			return fmt.Errorf("%w: 会话 %d 已重新连接", ErrRDPExternalSessionActive, id)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("清理断开会话超时（限时 %s）", timeout)
		}
		// 异步 WTS 注销调用由后面的枚举轮询确认完成，避免阻塞命令进程。
		result, _, callErr := wtsapi32DLL.NewProc("WTSLogoffSession").Call(0, uintptr(id), 0)
		if result == 0 {
			return fmt.Errorf("注销断开会话 %d 失败: %w", id, callErr)
		}
	}
	for {
		remaining := make([]uint32, 0)
		for _, id := range ids {
			_, exists, err := queryWindowsSessionState(id)
			if err != nil {
				return err
			}
			if exists {
				remaining = append(remaining, id)
			}
		}
		if len(remaining) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("等待断开会话注销超时（会话 %v，限时 %s）", remaining, timeout)
		}
		time.Sleep(min(200*time.Millisecond, max(0, time.Until(deadline))))
	}
}

// queryWindowsSessionState 通过重新枚举确认会话是否仍存在，而非仅确认断开状态。
func queryWindowsSessionState(id uint32) (uint32, bool, error) {
	var sessions *windows.WTS_SESSION_INFO
	var count uint32
	if err := windows.WTSEnumerateSessions(0, 0, 1, &sessions, &count); err != nil {
		return 0, false, fmt.Errorf("枚举 Windows 会话失败: %w", err)
	}
	if sessions == nil {
		return 0, false, nil
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(sessions)))
	for _, session := range unsafe.Slice(sessions, int(count)) {
		if session.SessionID == id {
			return session.State, true, nil
		}
	}
	return 0, false, nil
}

// isWindowsUserSessionOccupied 把远程连接握手和接管过渡态也视为占用。
func isWindowsUserSessionOccupied(state uint32) bool {
	switch state {
	case windows.WTSActive, windows.WTSConnected, windows.WTSConnectQuery, windows.WTSShadow, windows.WTSInit:
		return true
	default:
		return false
	}
}

func setWindowsUserHidden(domain, username string, hidden bool) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return fmt.Errorf("%w: Windows 用户名不能为空", ErrProfileInvalid)
	}
	if hidden && !isLocalWindowsDomain(domain) {
		return fmt.Errorf("%w: 只能隐藏本机 Windows 账户", ErrProfileInvalid)
	}
	if hidden {
		if err := checkProtectedAccount(domain, username); err != nil {
			return err
		}
	}

	key, _, err := registry.CreateKey(
		registry.LOCAL_MACHINE,
		windowsUserListRegistryPath,
		registry.QUERY_VALUE|registry.SET_VALUE,
	)
	if err != nil {
		return fmt.Errorf("打开 Windows 用户隐藏配置失败: %w", err)
	}
	defer key.Close()
	if hidden {
		if err := key.SetDWordValue(username, 0); err != nil {
			return fmt.Errorf("隐藏 Windows 用户失败: %w", err)
		}
		return nil
	}
	if err := key.DeleteValue(username); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("恢复 Windows 用户显示失败: %w", err)
	}
	return nil
}

// setWindowsUserMachineStartupDisabled 为指定本机账户写入禁止机器级启动项策略。
func setWindowsUserMachineStartupDisabled(domain, username string, disabled bool) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return fmt.Errorf("%w: Windows 用户名不能为空", ErrProfileInvalid)
	}
	if disabled && !isLocalWindowsDomain(domain) {
		return fmt.Errorf("%w: 只能配置本机 Windows 账户的开机自启策略", ErrProfileInvalid)
	}
	// 开启和关闭都必须先保护账户，避免清理操作误改 ABGI 或控制台主用户。
	if err := checkProtectedAccount(domain, username); err != nil {
		return err
	}
	identity, err := defaultIdentityProvider.AccountIdentity(domain, username)
	if err != nil {
		return fmt.Errorf("解析开机自启策略目标账户失败: %w", err)
	}
	sid := strings.TrimSpace(identity.SID)
	if sid == "" {
		return errors.New("解析开机自启策略目标账户失败: SID 为空")
	}

	root, err := registry.OpenKey(registry.USERS, sid, registry.QUERY_VALUE)
	if err == nil {
		_ = root.Close()
		return writeMachineStartupPolicyUnderUsersRoot(sid, disabled)
	}
	if !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("探测用户配置单元失败: %w", err)
	}
	return writeMachineStartupPolicyToOfflineHive(sid, disabled)
}

// writeMachineStartupPolicyUnderUsersRoot 只在调用方确认配置单元已加载后操作注册表。
func writeMachineStartupPolicyUnderUsersRoot(sid string, disabled bool) error {
	keyPath := sid + `\` + explorerPoliciesSubKey
	if disabled {
		key, _, err := registry.CreateKey(registry.USERS, keyPath, registry.QUERY_VALUE|registry.SET_VALUE)
		if err != nil {
			return fmt.Errorf("创建机器级开机自启策略失败: %w", err)
		}
		defer key.Close()
		if err := key.SetDWordValue(disableLocalMachineRunValue, 1); err != nil {
			return fmt.Errorf("设置 DisableLocalMachineRun 失败: %w", err)
		}
		if err := key.SetDWordValue(disableLocalMachineRunOnceValue, 1); err != nil {
			return fmt.Errorf("设置 DisableLocalMachineRunOnce 失败: %w", err)
		}
		return nil
	}

	key, err := registry.OpenKey(registry.USERS, keyPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("打开机器级开机自启策略失败: %w", err)
	}
	defer key.Close()
	if err := key.DeleteValue(disableLocalMachineRunValue); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("删除 DisableLocalMachineRun 失败: %w", err)
	}
	if err := key.DeleteValue(disableLocalMachineRunOnceValue); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("删除 DisableLocalMachineRunOnce 失败: %w", err)
	}
	return nil
}

// enableOfflineRegistryPrivileges 为加载离线用户配置单元启用所需令牌权限。
func enableOfflineRegistryPrivileges() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token); err != nil {
		return fmt.Errorf("需要管理员权限以配置未登录账户的注册表（打开进程令牌失败: %w）", err)
	}
	defer token.Close()

	for _, name := range []string{"SeBackupPrivilege", "SeRestorePrivilege"} {
		privilegeName, err := windows.UTF16PtrFromString(name)
		if err != nil {
			return fmt.Errorf("准备 %s 权限名称失败: %w", name, err)
		}
		var luid windows.LUID
		if err := windows.LookupPrivilegeValue(nil, privilegeName, &luid); err != nil {
			return fmt.Errorf("需要管理员权限以配置未登录账户的注册表（解析 %s 失败: %w）", name, err)
		}
		state := windows.Tokenprivileges{PrivilegeCount: 1}
		state.Privileges[0] = windows.LUIDAndAttributes{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}
		if err := windows.AdjustTokenPrivileges(token, false, &state, 0, nil, nil); err != nil {
			return fmt.Errorf("需要管理员权限以配置未登录账户的注册表（启用 %s 失败: %w）", name, err)
		}
		if windows.GetLastError() == windows.ERROR_NOT_ALL_ASSIGNED {
			return fmt.Errorf("需要管理员权限以配置未登录账户的注册表（令牌未分配 %s）", name)
		}
	}
	return nil
}

// writeMachineStartupPolicyToOfflineHive 在所有注册表句柄关闭后卸载离线配置单元。
func writeMachineStartupPolicyToOfflineHive(sid string, disabled bool) (err error) {
	profileKey, openErr := registry.OpenKey(registry.LOCAL_MACHINE, profileListRegistryPath+`\`+sid, registry.QUERY_VALUE)
	if errors.Is(openErr, registry.ErrNotExist) {
		autoLog.Sugar.Infof("[OneRemote] 账户 %s 尚未初始化配置单元，将在首次 RDP 登录后自动写入策略", sid)
		return nil
	}
	if openErr != nil {
		return fmt.Errorf("读取 Windows 用户配置单元路径失败: %w", openErr)
	}
	profileImagePath, _, valueErr := profileKey.GetStringValue("ProfileImagePath")
	closeErr := profileKey.Close()
	if valueErr != nil {
		return fmt.Errorf("读取 Windows 用户配置单元路径失败: %w", valueErr)
	}
	if closeErr != nil {
		return fmt.Errorf("关闭 Windows 用户配置单元路径句柄失败: %w", closeErr)
	}
	profileDir, err := registry.ExpandString(profileImagePath)
	if err != nil {
		return fmt.Errorf("展开 Windows 用户配置单元路径失败: %w", err)
	}
	ntuserPath := filepath.Join(profileDir, "NTUSER.DAT")
	if _, err := os.Stat(ntuserPath); errors.Is(err, os.ErrNotExist) {
		autoLog.Sugar.Infof("[OneRemote] 账户 %s 尚未初始化配置单元，将在首次 RDP 登录后自动写入策略", sid)
		return nil
	} else if err != nil {
		return fmt.Errorf("检查 Windows 用户配置单元文件失败: %w", err)
	}
	if err := enableOfflineRegistryPrivileges(); err != nil {
		return err
	}

	tempKey := fmt.Sprintf("ABGI_RDP_STARTUP_%s", strings.ReplaceAll(uuid.NewString(), "-", ""))
	tempKeyPtr, err := windows.UTF16PtrFromString(tempKey)
	if err != nil {
		return fmt.Errorf("准备离线配置单元挂载名失败: %w", err)
	}
	ntuserPathPtr, err := windows.UTF16PtrFromString(ntuserPath)
	if err != nil {
		return fmt.Errorf("准备离线配置单元路径失败: %w", err)
	}
	result, _, _ := procRegLoadKeyW.Call(uintptr(registry.USERS), uintptr(unsafe.Pointer(tempKeyPtr)), uintptr(unsafe.Pointer(ntuserPathPtr)))
	if result != 0 {
		return fmt.Errorf("加载离线用户注册表失败（需要管理员权限以配置未登录账户的注册表）: %w", windows.Errno(result))
	}
	defer func() {
		unloadResult, _, unloadErr := procRegUnLoadKeyW.Call(uintptr(registry.USERS), uintptr(unsafe.Pointer(tempKeyPtr)))
		if unloadResult != 0 && err == nil {
			err = fmt.Errorf("卸载离线用户注册表失败: %w", windows.Errno(unloadResult))
		} else if unloadResult != 0 {
			autoLog.Sugar.Warnf("[OneRemote] 卸载离线用户注册表失败: key=%s err=%v apiErr=%v", tempKey, unloadErr, windows.Errno(unloadResult))
		}
	}()
	// 独立函数会在返回前关闭策略键句柄，确保这里的卸载不会因句柄占用而失败。
	err = writeMachineStartupPolicyUnderUsersRoot(tempKey, disabled)
	return err
}

// CommonStartupStatus 是公共启动目录的只读扫描结果。
type CommonStartupStatus struct {
	Path  string   `json:"path"`
	Items []string `json:"items"`
}

// inspectCommonStartupFolder 扫描所有用户共享的 Windows 公共启动目录。
func inspectCommonStartupFolder() CommonStartupStatus {
	programData := os.Getenv("ProgramData")
	if programData == "" {
		programData = `C:\ProgramData`
	}
	return inspectStartupFolderAt(filepath.Join(programData, "Microsoft", "Windows", "Start Menu", "Programs", "Startup"))
}

// inspectStartupFolderAt 只读取普通文件，并按文件名排序返回。
func inspectStartupFolderAt(dir string) CommonStartupStatus {
	status := CommonStartupStatus{Path: dir, Items: []string{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return status
	}
	for _, entry := range entries {
		if strings.EqualFold(entry.Name(), "desktop.ini") || entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		status.Items = append(status.Items, entry.Name())
	}
	sort.Strings(status.Items)
	return status
}

func isLocalWindowsDomain(domain string) bool {
	domain = strings.TrimSpace(domain)
	if domain == "" || domain == "." || strings.EqualFold(domain, "localhost") {
		return true
	}
	hostname, err := os.Hostname()
	return err == nil && strings.EqualFold(domain, hostname)
}

func applyCreatedProfileVisibility(profile Profile) error {
	if !profile.HideFromLogin {
		return nil
	}
	return setWindowsUserHiddenFunc(profile.Domain, profile.Username, true)
}

func applyUpdatedProfileVisibility(previous, current Profile) error {
	if current.HideFromLogin {
		if err := checkProtectedAccount(current.Domain, current.Username); err != nil {
			return err
		}
	}
	sameAccount := sameProfileAccount(previous, ProfileInput{Username: current.Username, Domain: current.Domain})
	if sameAccount {
		if previous.HideFromLogin == current.HideFromLogin {
			return nil
		}
		return setWindowsUserHiddenFunc(current.Domain, current.Username, current.HideFromLogin)
	}

	if current.HideFromLogin {
		if err := setWindowsUserHiddenFunc(current.Domain, current.Username, true); err != nil {
			return err
		}
	}
	if previous.HideFromLogin {
		if err := setWindowsUserHiddenFunc(previous.Domain, previous.Username, false); err != nil {
			if current.HideFromLogin {
				_ = setWindowsUserHiddenFunc(current.Domain, current.Username, false)
			}
			return err
		}
	}
	return nil
}

// applyCreatedProfileSystemSettings 按顺序应用账户隐藏和机器级启动策略。
func applyCreatedProfileSystemSettings(profile Profile) error {
	hiddenApplied := false
	if profile.HideFromLogin {
		if err := setWindowsUserHiddenFunc(profile.Domain, profile.Username, true); err != nil {
			return err
		}
		hiddenApplied = true
	}
	if profile.DisableMachineStartup {
		if err := setWindowsUserMachineStartupFunc(profile.Domain, profile.Username, true); err != nil {
			if hiddenApplied {
				_ = setWindowsUserHiddenFunc(profile.Domain, profile.Username, false)
			}
			return err
		}
	}
	return nil
}

// applyUpdatedProfileSystemSettings 更新账户设置，并在失败时尽力恢复已经完成的修改。
func applyUpdatedProfileSystemSettings(previous, current Profile) error {
	if current.HideFromLogin {
		if err := checkProtectedAccount(current.Domain, current.Username); err != nil {
			return err
		}
	}
	sameAccount := strings.EqualFold(strings.TrimSpace(previous.Domain), strings.TrimSpace(current.Domain)) &&
		strings.EqualFold(strings.TrimSpace(previous.Username), strings.TrimSpace(current.Username))
	if sameAccount {
		hiddenChanged := previous.HideFromLogin != current.HideFromLogin
		startupChanged := previous.DisableMachineStartup != current.DisableMachineStartup
		if hiddenChanged {
			if err := setWindowsUserHiddenFunc(current.Domain, current.Username, current.HideFromLogin); err != nil {
				return err
			}
		}
		if startupChanged {
			if err := setWindowsUserMachineStartupFunc(current.Domain, current.Username, current.DisableMachineStartup); err != nil {
				if hiddenChanged {
					_ = setWindowsUserHiddenFunc(previous.Domain, previous.Username, previous.HideFromLogin)
				}
				return err
			}
		}
		return nil
	}

	type appliedSetting struct {
		apply func() error
		undo  func()
	}
	applied := make([]appliedSetting, 0, 4)
	apply := func(setting appliedSetting) error {
		if err := setting.apply(); err != nil {
			for i := len(applied) - 1; i >= 0; i-- {
				applied[i].undo()
			}
			return err
		}
		applied = append(applied, setting)
		return nil
	}
	if current.HideFromLogin {
		if err := apply(appliedSetting{
			apply: func() error { return setWindowsUserHiddenFunc(current.Domain, current.Username, true) },
			undo:  func() { _ = setWindowsUserHiddenFunc(current.Domain, current.Username, false) },
		}); err != nil {
			return err
		}
	}
	if current.DisableMachineStartup {
		if err := apply(appliedSetting{
			apply: func() error { return setWindowsUserMachineStartupFunc(current.Domain, current.Username, true) },
			undo:  func() { _ = setWindowsUserMachineStartupFunc(current.Domain, current.Username, false) },
		}); err != nil {
			return err
		}
	}
	if previous.HideFromLogin {
		if err := apply(appliedSetting{
			apply: func() error { return setWindowsUserHiddenFunc(previous.Domain, previous.Username, false) },
			undo:  func() { _ = setWindowsUserHiddenFunc(previous.Domain, previous.Username, true) },
		}); err != nil {
			return err
		}
	}
	if previous.DisableMachineStartup {
		if err := apply(appliedSetting{
			apply: func() error { return setWindowsUserMachineStartupFunc(previous.Domain, previous.Username, false) },
			undo:  func() { _ = setWindowsUserMachineStartupFunc(previous.Domain, previous.Username, true) },
		}); err != nil {
			return err
		}
	}
	return nil
}

const ufDontExpirePasswd = 0x10000

type userInfo1 struct {
	Name        *uint16
	Password    *uint16
	PasswordAge uint32
	Priv        uint32
	HomeDir     *uint16
	Comment     *uint16
	Flags       uint32
	ScriptPath  *uint16
}

var procNetUserSetInfo = windows.NewLazySystemDLL("netapi32.dll").NewProc("NetUserSetInfo")

func localPasswordPolicyUsername(domain, username string) (*uint16, error) {
	if !isLocalWindowsDomain(domain) {
		return nil, fmt.Errorf("%w: 仅支持本地 Windows 账户", ErrProfileInvalid)
	}
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, fmt.Errorf("%w: Windows 用户名不能为空", ErrProfileInvalid)
	}
	return windows.UTF16PtrFromString(username)
}

func readWindowsUserFlags(username *uint16) (uint32, error) {
	var buffer *byte
	if err := windows.NetUserGetInfo(nil, username, 1, &buffer); err != nil {
		return 0, fmt.Errorf("NetUserGetInfo 失败: %w", err)
	}
	if buffer == nil {
		return 0, errors.New("NetUserGetInfo 返回空缓冲区")
	}
	defer windows.NetApiBufferFree(buffer)
	return (*userInfo1)(unsafe.Pointer(buffer)).Flags, nil
}

// GetWindowsUserPasswordNeverExpires 读取本地 Windows 账户的密码永不过期标志。
func GetWindowsUserPasswordNeverExpires(domain, username string) (bool, error) {
	name, err := localPasswordPolicyUsername(domain, username)
	if err != nil {
		return false, err
	}
	flags, err := readWindowsUserFlags(name)
	return flags&ufDontExpirePasswd != 0, err
}

// SetWindowsUserPasswordNeverExpires 设置本地非受保护账户的密码永不过期标志。
func SetWindowsUserPasswordNeverExpires(domain, username string, neverExpires bool) error {
	name, err := localPasswordPolicyUsername(domain, username)
	if err != nil {
		return err
	}
	if err := checkProtectedAccount(domain, strings.TrimSpace(username)); err != nil {
		return err
	}
	flags, err := readWindowsUserFlags(name)
	if err != nil {
		return err
	}
	info := struct{ Flags uint32 }{Flags: flags}
	if neverExpires {
		info.Flags |= ufDontExpirePasswd
	} else {
		info.Flags &^= ufDontExpirePasswd
	}
	if info.Flags == flags {
		return nil
	}
	result, _, _ := procNetUserSetInfo.Call(
		0, uintptr(unsafe.Pointer(name)), 1008, uintptr(unsafe.Pointer(&info)), 0,
	)
	if result != 0 {
		return fmt.Errorf("NetUserSetInfo 失败: %w", windows.Errno(result))
	}
	return nil
}
