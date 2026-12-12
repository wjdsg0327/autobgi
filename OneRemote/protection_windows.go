package OneRemote

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var ErrProtectedAccount = errors.New("受保护的 Windows 主用户")

const (
	wtsUserName   = 5
	wtsDomainName = 7
	noWTSSession  = ^uint32(0)
)

type ProtectedAccountSummary struct {
	Source    string `json:"source"`
	Username  string `json:"username"`
	Domain    string `json:"domain,omitempty"`
	SID       string `json:"sid"`
	SessionID uint32 `json:"sessionId"`
}

type windowsIdentityProvider interface {
	ProtectedAccounts() ([]ProtectedAccountSummary, error)
	AccountIdentity(domain, username string) (ProtectedAccountSummary, error)
	SessionIdentity(sessionID uint32) (ProtectedAccountSummary, error)
}

type nativeWindowsIdentityProvider struct{}

var (
	kernel32DLL                                              = windows.NewLazySystemDLL("kernel32.dll")
	wtsapi32DLL                                              = windows.NewLazySystemDLL("wtsapi32.dll")
	procWTSGetActiveConsoleSessionID                         = kernel32DLL.NewProc("WTSGetActiveConsoleSessionId")
	procWTSQuerySessionInformationW                          = wtsapi32DLL.NewProc("WTSQuerySessionInformationW")
	procWTSFreeMemory                                        = wtsapi32DLL.NewProc("WTSFreeMemory")
	defaultIdentityProvider          windowsIdentityProvider = nativeWindowsIdentityProvider{}
)

func (nativeWindowsIdentityProvider) ProtectedAccounts() ([]ProtectedAccountSummary, error) {
	process, err := processIdentity()
	if err != nil {
		return nil, fmt.Errorf("解析 ABGI 进程账户失败: %w", err)
	}
	result := []ProtectedAccountSummary{process}

	consoleID, _, _ := procWTSGetActiveConsoleSessionID.Call()
	if uint32(consoleID) == noWTSSession {
		return result, nil
	}
	console, err := (nativeWindowsIdentityProvider{}).SessionIdentity(uint32(consoleID))
	if err != nil {
		return nil, fmt.Errorf("解析活动控制台账户失败: %w", err)
	}
	console.Source = "activeConsole"
	result = append(result, console)
	return result, nil
}

func processIdentity() (ProtectedAccountSummary, error) {
	token := windows.GetCurrentProcessToken()
	user, err := token.GetTokenUser()
	if err != nil {
		return ProtectedAccountSummary{}, err
	}
	username, domain, _, err := user.User.Sid.LookupAccount("")
	if err != nil {
		return ProtectedAccountSummary{}, err
	}
	var sessionID uint32
	if err := windows.ProcessIdToSessionId(uint32(os.Getpid()), &sessionID); err != nil {
		return ProtectedAccountSummary{}, err
	}
	return ProtectedAccountSummary{
		Source: "process", Username: username, Domain: domain,
		SID: user.User.Sid.String(), SessionID: sessionID,
	}, nil
}

func (nativeWindowsIdentityProvider) AccountIdentity(domain, username string) (ProtectedAccountSummary, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return ProtectedAccountSummary{}, errors.New("Windows 用户名为空")
	}
	domain = strings.TrimSpace(domain)
	lookupName := username
	if isLocalWindowsDomain(domain) {
		hostname, err := os.Hostname()
		if err != nil {
			return ProtectedAccountSummary{}, err
		}
		lookupName = hostname + `\` + username
	} else if domain != "" && domain != "." && !strings.EqualFold(domain, "localhost") {
		lookupName = domain + `\` + username
	}
	sid, resolvedDomain, _, err := windows.LookupSID("", lookupName)
	if err != nil {
		return ProtectedAccountSummary{}, err
	}
	resolvedUser, accountDomain, _, err := sid.LookupAccount("")
	if err != nil {
		return ProtectedAccountSummary{}, err
	}
	if accountDomain == "" {
		accountDomain = resolvedDomain
	}
	return ProtectedAccountSummary{Username: resolvedUser, Domain: accountDomain, SID: sid.String()}, nil
}

func (nativeWindowsIdentityProvider) SessionIdentity(sessionID uint32) (ProtectedAccountSummary, error) {
	username, err := queryWTSString(sessionID, wtsUserName)
	if err != nil {
		return ProtectedAccountSummary{}, err
	}
	if strings.TrimSpace(username) == "" {
		return ProtectedAccountSummary{}, fmt.Errorf("会话 %d 没有可解析的用户", sessionID)
	}
	domain, err := queryWTSString(sessionID, wtsDomainName)
	if err != nil {
		return ProtectedAccountSummary{}, err
	}
	identity, err := (nativeWindowsIdentityProvider{}).AccountIdentity(domain, username)
	if err != nil {
		return ProtectedAccountSummary{}, err
	}
	identity.SessionID = sessionID
	return identity, nil
}

func queryWTSString(sessionID uint32, infoClass uintptr) (string, error) {
	var buffer *uint16
	var size uint32
	result, _, callErr := procWTSQuerySessionInformationW.Call(
		0,
		uintptr(sessionID),
		infoClass,
		uintptr(unsafe.Pointer(&buffer)),
		uintptr(unsafe.Pointer(&size)),
	)
	if result == 0 {
		return "", callErr
	}
	if buffer == nil {
		return "", errors.New("WTS 返回了空账户信息")
	}
	defer procWTSFreeMemory.Call(uintptr(unsafe.Pointer(buffer)))
	return windows.UTF16PtrToString(buffer), nil
}

func checkProtectedAccount(domain, username string) error {
	protected, err := defaultIdentityProvider.ProtectedAccounts()
	if err != nil {
		return fmt.Errorf("%w: 无法可靠识别主用户: %v", ErrProtectedAccount, err)
	}
	target, err := defaultIdentityProvider.AccountIdentity(domain, username)
	if err != nil {
		return fmt.Errorf("%w: 无法可靠解析目标账户: %v", ErrProtectedAccount, err)
	}
	for _, account := range protected {
		if account.SID == "" || target.SID == "" {
			return fmt.Errorf("%w: 缺少可验证的账户 SID", ErrProtectedAccount)
		}
		if strings.EqualFold(account.SID, target.SID) {
			return fmt.Errorf("%w: %s\\%s", ErrProtectedAccount, target.Domain, target.Username)
		}
	}
	return nil
}

func checkProtectedSession(sessionID string) error {
	_, err := validatedSessionIdentity(sessionID)
	return err
}

// validatedSessionIdentity 在确认目标不属于受保护账户后，返回同一次校验得到的真实会话身份。
func validatedSessionIdentity(sessionID string) (ProtectedAccountSummary, error) {
	parsed, err := strconv.ParseUint(strings.TrimSpace(sessionID), 10, 32)
	if err != nil {
		return ProtectedAccountSummary{}, fmt.Errorf("%w: 无法可靠解析会话 ID %q", ErrProtectedAccount, sessionID)
	}
	protected, err := defaultIdentityProvider.ProtectedAccounts()
	if err != nil {
		return ProtectedAccountSummary{}, fmt.Errorf("%w: 无法可靠识别主用户: %v", ErrProtectedAccount, err)
	}
	for _, account := range protected {
		if account.SessionID == uint32(parsed) {
			return ProtectedAccountSummary{}, fmt.Errorf("%w: 会话 %d 属于 %s\\%s", ErrProtectedAccount, parsed, account.Domain, account.Username)
		}
	}
	target, err := defaultIdentityProvider.SessionIdentity(uint32(parsed))
	if err != nil {
		return ProtectedAccountSummary{}, fmt.Errorf("%w: 无法可靠解析目标会话: %v", ErrProtectedAccount, err)
	}
	for _, account := range protected {
		if account.SID == "" || target.SID == "" {
			return ProtectedAccountSummary{}, fmt.Errorf("%w: 缺少可验证的账户 SID", ErrProtectedAccount)
		}
		if strings.EqualFold(account.SID, target.SID) {
			return ProtectedAccountSummary{}, fmt.Errorf("%w: 会话 %d 属于 %s\\%s", ErrProtectedAccount, parsed, target.Domain, target.Username)
		}
	}
	return target, nil
}

func protectedAccountStatus() ([]ProtectedAccountSummary, string) {
	accounts, err := defaultIdentityProvider.ProtectedAccounts()
	if err != nil {
		return nil, err.Error()
	}
	return accounts, ""
}
