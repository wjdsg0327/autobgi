//go:build windows

package childsession

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// WTS 信息类别使用系统公开枚举，连接态必须是活动状态。
const (
	wtsUserName                 = 5
	wtsDomainName               = 7
	wtsConnectState             = 8
	wtsStateActive              = 0
	invalidSessionID            = ^uint32(0)
	maxWTSStringBytes           = 64 * 1024
	errCtxWinStationNotFound    = syscall.Errno(7022)
)

// activeSessionOperations 集中系统会话查询依赖，便于验证活跃分身快速检测。
type activeSessionOperations struct {
	childSessionID func() (uint32, error)
	parentSession  func() (uint32, error)
	consoleSession func() uint32
	connectState   func(uint32) (uint32, error)
	sessionUserSID func(uint32) (string, error)
	currentUserSID func() (string, error)
}

// HasActiveSession 检查当前用户是否已存在处于活动状态的桌面分身子会话。
func HasActiveSession(ctx context.Context) (uint32, bool, error) {
	return hasActiveChildSession(ctx, productionActiveSessionOperations())
}

// productionActiveSessionOperations 提供 Windows 原生会话状态查询实现。
func productionActiveSessionOperations() activeSessionOperations {
	return activeSessionOperations{
		childSessionID: readChildSessionID,
		parentSession:  currentProcessSessionID,
		consoleSession: windows.WTSGetActiveConsoleSessionId,
		connectState:   querySessionConnectState,
		sessionUserSID: sessionUserSID,
		currentUserSID: currentProcessUserSID,
	}
}

// hasActiveChildSession 仅在子会话与主桌面隔离、处于 Active 且账号一致时返回可复用。
func hasActiveChildSession(ctx context.Context, operations activeSessionOperations) (uint32, bool, error) {
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	childID, err := operations.childSessionID()
	if errors.Is(err, windows.ERROR_NOT_FOUND) || (err == nil && childID == invalidSessionID) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("读取桌面分身会话失败: %w", err)
	}
	parentID, err := operations.parentSession()
	if err != nil {
		return 0, false, fmt.Errorf("读取当前 Windows 会话失败: %w", err)
	}
	consoleID := operations.consoleSession()
	if childID == 0 || childID == parentID || (consoleID != invalidSessionID && childID == consoleID) {
		return 0, false, errors.New("桌面分身会话与主桌面会话重合，已拒绝复用")
	}
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	state, err := operations.connectState(childID)
	if isSessionAbsentError(err) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if state != wtsStateActive {
		return 0, false, nil
	}
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	childSID, err := operations.sessionUserSID(childID)
	if isSessionAbsentError(err) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("读取桌面分身登录账号 SID 失败: %w", err)
	}
	currentSID, err := operations.currentUserSID()
	if err != nil {
		return 0, false, fmt.Errorf("读取 ABGI 当前账号 SID 失败: %w", err)
	}
	if !strings.EqualFold(childSID, currentSID) {
		return 0, false, errors.New("桌面分身账号与 ABGI 当前账号不一致，已拒绝复用")
	}
	return childID, true, nil
}

// querySessionConnectState 读取指定会话的 WTSConnectState 数值。
func querySessionConnectState(sessionID uint32) (uint32, error) {
	stateBytes, err := querySessionInformation(sessionID, wtsConnectState)
	if err != nil {
		return 0, err
	}
	if len(stateBytes) != 4 {
		return 0, errors.New("Windows 返回的桌面分身连接状态无效")
	}
	return *(*uint32)(unsafe.Pointer(&stateBytes[0])), nil
}

// isSessionAbsentError 识别查询过程中目标会话已消失的常见 Windows 错误。
func isSessionAbsentError(err error) bool {
	return errors.Is(err, windows.ERROR_NOT_FOUND) ||
		errors.Is(err, windows.ERROR_FILE_NOT_FOUND) ||
		errors.Is(err, errCtxWinStationNotFound)
}

// 原生调用始终从系统目录加载，避免工作目录中的同名 DLL 被误加载。
var (
	wtsLibrary          = windows.NewLazySystemDLL("wtsapi32.dll")
	wtsGetChildID       = wtsLibrary.NewProc("WTSGetChildSessionId")
	wtsQueryInformation = wtsLibrary.NewProc("WTSQuerySessionInformationW")
)

// sessionIdentity 固定本次请求的父子会话和账号，后续操作不得切换目标。
type sessionIdentity struct {
	parentID uint32
	childID  uint32
	userSID  string
}

// resolveChildSession 同时核对系统子会话关系、活动状态和当前进程账号。
func resolveChildSession(ctx context.Context) (sessionIdentity, error) {
	if err := ctx.Err(); err != nil {
		return sessionIdentity{}, err
	}
	var parentID uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &parentID); err != nil {
		return sessionIdentity{}, fmt.Errorf("读取当前 Windows 会话失败: %w", err)
	}
	if err := wtsGetChildID.Find(); err != nil {
		return sessionIdentity{}, fmt.Errorf("当前 Windows 不支持桌面子会话: %w", err)
	}
	childID := invalidSessionID
	if success, _, callErr := wtsGetChildID.Call(uintptr(unsafe.Pointer(&childID))); success == 0 {
		return sessionIdentity{}, fmt.Errorf("读取桌面分身会话失败，请先启动并连接分身: %w", callErr)
	}
	if childID == 0 || childID == invalidSessionID || childID == parentID {
		return sessionIdentity{}, errors.New("未找到与主会话隔离的桌面分身会话")
	}
	stateBytes, err := querySessionInformation(childID, wtsConnectState)
	if err != nil {
		return sessionIdentity{}, err
	}
	if len(stateBytes) != 4 || *(*uint32)(unsafe.Pointer(&stateBytes[0])) != wtsStateActive {
		return sessionIdentity{}, errors.New("桌面分身会话尚未连接或已断开")
	}
	username, err := querySessionString(childID, wtsUserName)
	if err != nil {
		return sessionIdentity{}, err
	}
	domain, err := querySessionString(childID, wtsDomainName)
	if err != nil {
		return sessionIdentity{}, err
	}
	if strings.TrimSpace(username) == "" {
		return sessionIdentity{}, errors.New("桌面分身会话没有可核验的登录账号")
	}
	account := username
	if strings.TrimSpace(domain) != "" {
		account = domain + `\` + username
	}
	owner, _, _, err := windows.LookupSID("", account)
	if err != nil {
		return sessionIdentity{}, fmt.Errorf("读取桌面分身账号 SID 失败: %w", err)
	}
	current, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return sessionIdentity{}, fmt.Errorf("读取 ABGI 账号 SID 失败: %w", err)
	}
	if !owner.Equals(current.User.Sid) {
		return sessionIdentity{}, errors.New("桌面分身账号与 ABGI 当前账号不一致，已拒绝操作")
	}
	return sessionIdentity{parentID: parentID, childID: childID, userSID: owner.String()}, nil
}

// validateChildSession 在停止进程和 RunEx 前重新读取关系，防止会话复用或账号切换。
func validateChildSession(ctx context.Context, expected sessionIdentity) error {
	actual, err := resolveChildSession(ctx)
	if err != nil {
		return err
	}
	if actual != expected {
		return errors.New("桌面分身会话或账号已变化，请重新启动任务")
	}
	return nil
}

// querySessionInformation 复制 WTS 返回值后立即释放系统内存。
func querySessionInformation(sessionID uint32, information uintptr) ([]byte, error) {
	var buffer *byte
	var size uint32
	success, _, callErr := wtsQueryInformation.Call(0, uintptr(sessionID), information, uintptr(unsafe.Pointer(&buffer)), uintptr(unsafe.Pointer(&size)))
	if buffer != nil {
		defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(buffer)))
	}
	if success == 0 {
		return nil, fmt.Errorf("查询桌面分身会话 %d 失败: %w", sessionID, callErr)
	}
	if buffer == nil || size == 0 || size > maxWTSStringBytes {
		return nil, errors.New("Windows 返回的桌面分身信息不完整")
	}
	return append([]byte(nil), unsafe.Slice(buffer, size)...), nil
}

// querySessionString 只接受完整的 UTF-16 文本，避免截断账号后解析出错误 SID。
func querySessionString(sessionID uint32, information uintptr) (string, error) {
	data, err := querySessionInformation(sessionID, information)
	if err != nil {
		return "", err
	}
	if len(data)%2 != 0 || len(data) < 2 {
		return "", errors.New("Windows 返回的桌面分身账号信息无效")
	}
	text := unsafe.Slice((*uint16)(unsafe.Pointer(&data[0])), len(data)/2)
	if text[len(text)-1] != 0 {
		return "", errors.New("Windows 返回的桌面分身账号信息没有结束符")
	}
	return windows.UTF16ToString(text), nil
}
