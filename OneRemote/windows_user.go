package OneRemote

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const windowsUserListRegistryPath = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon\SpecialAccounts\UserList`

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
	return setWindowsUserHidden(profile.Domain, profile.Username, true)
}

func applyUpdatedProfileVisibility(previous, current Profile) error {
	if current.HideFromLogin {
		if err := checkProtectedAccount(current.Domain, current.Username); err != nil {
			return err
		}
	}
	sameAccount := strings.EqualFold(strings.TrimSpace(previous.Domain), strings.TrimSpace(current.Domain)) &&
		strings.EqualFold(strings.TrimSpace(previous.Username), strings.TrimSpace(current.Username))
	if sameAccount {
		if previous.HideFromLogin == current.HideFromLogin {
			return nil
		}
		return setWindowsUserHidden(current.Domain, current.Username, current.HideFromLogin)
	}

	if current.HideFromLogin {
		if err := setWindowsUserHidden(current.Domain, current.Username, true); err != nil {
			return err
		}
	}
	if previous.HideFromLogin {
		if err := setWindowsUserHidden(previous.Domain, previous.Username, false); err != nil {
			if current.HideFromLogin {
				_ = setWindowsUserHidden(current.Domain, current.Username, false)
			}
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
