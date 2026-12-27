//go:build windows

package childsession

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// logoffOperations 把系统会话操作集中起来，便于验证注销安全边界。
type logoffOperations struct {
	childSessionID func() (uint32, error)
	enumerate      func() (map[uint32]uint32, error)
	sessionUserSID func(uint32) (string, error)
	parentSession  func() (uint32, error)
	consoleSession func() uint32
	currentUserSID func() (string, error)
	logoffSession  func(uint32) error
	pollInterval   time.Duration
}

// Logoff 注销当前用户拥有的 BetterGI 桌面分身子会话。
func Logoff(ctx context.Context) (LogoffResult, error) {
	select {
	case childOperation <- struct{}{}:
		defer func() { <-childOperation }()
	case <-ctx.Done():
		return LogoffResult{}, ctx.Err()
	}
	return logoffChildSession(ctx, productionLogoffOperations())
}

// productionLogoffOperations 提供 Windows 会话 API 的实际实现。
func productionLogoffOperations() logoffOperations {
	return logoffOperations{
		childSessionID: readChildSessionID,
		enumerate:      enumerateWindowsSessions,
		sessionUserSID: sessionUserSID,
		parentSession:  currentProcessSessionID,
		consoleSession: windows.WTSGetActiveConsoleSessionId,
		currentUserSID: currentProcessUserSID,
		logoffSession:  callWTSLogoffSession,
		pollInterval:   200 * time.Millisecond,
	}
}

// logoffChildSession 先固定目标与账号，再双重核验并等待系统确认会话退出。
func logoffChildSession(ctx context.Context, operations logoffOperations) (LogoffResult, error) {
	if err := ctx.Err(); err != nil {
		return LogoffResult{}, err
	}
	childID, err := operations.childSessionID()
	if errors.Is(err, windows.ERROR_NOT_FOUND) || (err == nil && childID == invalidSessionID) {
		return LogoffResult{AlreadyAbsent: true}, nil
	}
	if err != nil {
		return LogoffResult{}, fmt.Errorf("读取桌面分身会话失败: %w", err)
	}
	parentID, err := operations.parentSession()
	if err != nil {
		return LogoffResult{}, fmt.Errorf("读取当前 Windows 会话失败: %w", err)
	}
	consoleID := operations.consoleSession()
	if childID == 0 || childID == parentID || (consoleID != invalidSessionID && childID == consoleID) {
		return LogoffResult{}, errors.New("桌面分身会话与主桌面会话重合，已拒绝注销")
	}
	result := LogoffResult{SessionID: childID}

	sessions, err := operations.enumerate()
	if err != nil {
		return result, err
	}
	if _, exists := sessions[childID]; !exists {
		result.AlreadyAbsent = true
		return result, nil
	}
	childSID, err := operations.sessionUserSID(childID)
	if err != nil {
		return result, fmt.Errorf("读取桌面分身登录账号 SID 失败: %w", err)
	}
	currentSID, err := operations.currentUserSID()
	if err != nil {
		return result, fmt.Errorf("读取 ABGI 当前账号 SID 失败: %w", err)
	}
	if !strings.EqualFold(childSID, currentSID) {
		return result, errors.New("桌面分身账号与 ABGI 当前账号不一致，已拒绝注销")
	}

	if err := ctx.Err(); err != nil {
		return result, err
	}
	currentChildID, err := operations.childSessionID()
	if errors.Is(err, windows.ERROR_NOT_FOUND) {
		sessions, enumErr := operations.enumerate()
		if enumErr != nil {
			return result, enumErr
		}
		if _, exists := sessions[childID]; !exists {
			result.AlreadyAbsent = true
			return result, nil
		}
		return result, errors.New("桌面分身会话关系已变化，已拒绝注销")
	}
	if err != nil {
		return result, fmt.Errorf("再次读取桌面分身会话失败: %w", err)
	}
	if currentChildID == invalidSessionID {
		sessions, enumErr := operations.enumerate()
		if enumErr != nil {
			return result, enumErr
		}
		if _, exists := sessions[childID]; !exists {
			result.AlreadyAbsent = true
			return result, nil
		}
		return result, errors.New("桌面分身会话关系已变化，已拒绝注销")
	}
	if currentChildID != childID {
		return result, errors.New("桌面分身会话 ID 已变化，已拒绝注销")
	}
	sessions, err = operations.enumerate()
	if err != nil {
		return result, err
	}
	if _, exists := sessions[childID]; !exists {
		result.AlreadyAbsent = true
		return result, nil
	}
	recheckedSID, err := operations.sessionUserSID(childID)
	if err != nil {
		return result, fmt.Errorf("注销前再次读取桌面分身账号 SID 失败: %w", err)
	}
	if !strings.EqualFold(recheckedSID, childSID) {
		return result, errors.New("注销前桌面分身账号 SID 已变化，已拒绝注销")
	}

	if err := ctx.Err(); err != nil {
		return result, err
	}
	if err := operations.logoffSession(childID); err != nil {
		if confirmedChildAbsent(childID, operations) {
			result.AlreadyAbsent = true
			return result, nil
		}
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return result, fmt.Errorf("注销桌面分身会话 %d 权限不足，请以管理员身份运行 ABGI: %w", childID, err)
		}
		return result, fmt.Errorf("注销桌面分身会话 %d 失败: %w", childID, err)
	}
	if err := waitForSessionRemoval(ctx, childID, operations); err != nil {
		return result, err
	}
	result.LoggedOff = true
	return result, nil
}

// confirmedChildAbsent 要求会话枚举与子会话关系同时确认旧目标已消失。
func confirmedChildAbsent(childID uint32, operations logoffOperations) bool {
	sessions, err := operations.enumerate()
	if err != nil {
		return false
	}
	if _, exists := sessions[childID]; exists {
		return false
	}
	currentChildID, err := operations.childSessionID()
	return errors.Is(err, windows.ERROR_NOT_FOUND) || (err == nil && currentChildID != childID)
}

// waitForSessionRemoval 在上下文限制内轮询 Windows 会话表。
func waitForSessionRemoval(ctx context.Context, childID uint32, operations logoffOperations) error {
	interval := operations.pollInterval
	if interval <= 0 {
		interval = 200 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		sessions, err := operations.enumerate()
		if err != nil {
			return err
		}
		if _, exists := sessions[childID]; !exists {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("等待桌面分身会话 %d 注销超时或已取消: %w", childID, ctx.Err())
		case <-ticker.C:
		}
	}
}

// readChildSessionID 只通过 WTSGetChildSessionId 获取系统指定的子会话。
func readChildSessionID() (uint32, error) {
	if err := wtsGetChildID.Find(); err != nil {
		return invalidSessionID, fmt.Errorf("当前 Windows 不支持桌面子会话: %w", err)
	}
	childID := invalidSessionID
	if success, _, callErr := wtsGetChildID.Call(uintptr(unsafe.Pointer(&childID))); success == 0 {
		return invalidSessionID, callErr
	}
	return childID, nil
}

// enumerateWindowsSessions 枚举当前存在的 WTS 会话及其连接状态。
func enumerateWindowsSessions() (map[uint32]uint32, error) {
	var sessions *windows.WTS_SESSION_INFO
	var count uint32
	if err := windows.WTSEnumerateSessions(0, 0, 1, &sessions, &count); err != nil {
		return nil, fmt.Errorf("枚举 Windows 会话失败: %w", err)
	}
	if sessions == nil {
		if count != 0 {
			return nil, errors.New("Windows 返回的会话列表不完整")
		}
		return map[uint32]uint32{}, nil
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(sessions)))
	result := make(map[uint32]uint32, count)
	for _, session := range unsafe.Slice(sessions, int(count)) {
		result[session.SessionID] = uint32(session.State)
	}
	return result, nil
}

// sessionUserSID 解析 WTS 会话账号，并兼容本地账户的常见域名写法。
func sessionUserSID(sessionID uint32) (string, error) {
	username, err := querySessionString(sessionID, wtsUserName)
	if err != nil {
		return "", err
	}
	username = strings.TrimSpace(username)
	if username == "" {
		return "", errors.New("Windows 会话没有可核验的登录用户名")
	}
	domain, err := querySessionString(sessionID, wtsDomainName)
	if err != nil {
		return "", err
	}
	hostname, _ := windows.ComputerName()
	return resolveSessionAccountSID(username, domain, hostname, func(account string) (string, error) {
		sid, _, _, lookupErr := windows.LookupSID("", account)
		if lookupErr != nil {
			return "", lookupErr
		}
		if sid == nil {
			return "", errors.New("Windows 返回空 SID")
		}
		return sid.String(), nil
	})
}

// resolveSessionAccountSID 按 Windows 本机账户的等价域名形式解析完整 SID。
func resolveSessionAccountSID(username, domain, hostname string, lookup func(string) (string, error)) (string, error) {
	username = strings.TrimSpace(username)
	domain = strings.TrimSpace(domain)
	if username == "" {
		return "", errors.New("Windows 会话没有可核验的登录用户名")
	}
	accounts := make([]string, 0, 5)
	if domain != "" {
		accounts = append(accounts, domain+`\`+username)
	}
	if isLocalAccountDomain(domain) {
		accounts = append(accounts, username)
		accounts = append(accounts, `.\`+username, `localhost\`+username)
		if strings.TrimSpace(hostname) != "" {
			accounts = append(accounts, hostname+`\`+username)
		}
	} else if domain == "" {
		accounts = append(accounts, username)
	}
	var lastErr error
	for _, account := range accounts {
		sid, lookupErr := lookup(account)
		if lookupErr == nil && strings.TrimSpace(sid) != "" {
			return sid, nil
		}
		lastErr = lookupErr
	}
	if lastErr == nil {
		lastErr = errors.New("没有可解析的账号格式")
	}
	return "", fmt.Errorf("解析 Windows 会话账号 %q 的 SID 失败: %w", username, lastErr)
}

// isLocalAccountDomain 识别 Windows 常见的本机账户域名表示。
func isLocalAccountDomain(domain string) bool {
	domain = strings.TrimSpace(domain)
	if domain == "" || domain == "." || strings.EqualFold(domain, "localhost") {
		return true
	}
	hostname, err := windows.ComputerName()
	return err == nil && strings.EqualFold(domain, hostname)
}

// currentProcessSessionID 读取 ABGI 当前进程所在的父会话 ID。
func currentProcessSessionID() (uint32, error) {
	var sessionID uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &sessionID); err != nil {
		return 0, err
	}
	return sessionID, nil
}

// currentProcessUserSID 读取 ABGI 进程令牌的用户 SID。
func currentProcessUserSID() (string, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String(), nil
}

// callWTSLogoffSession 通过系统目录中的 WTS API 异步提交会话注销。
func callWTSLogoffSession(sessionID uint32) error {
	procedure := wtsLibrary.NewProc("WTSLogoffSession")
	if err := procedure.Find(); err != nil {
		return fmt.Errorf("加载 Windows 会话注销接口失败: %w", err)
	}
	success, _, callErr := procedure.Call(0, uintptr(sessionID), 0)
	if success == 0 {
		return callErr
	}
	return nil
}
