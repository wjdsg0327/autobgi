//go:build windows

package childsession

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// WTS 信息类别使用系统公开枚举，连接态必须是活动状态。
const (
	wtsUserName       = 5
	wtsDomainName     = 7
	wtsConnectState   = 8
	wtsStateActive    = 0
	invalidSessionID  = ^uint32(0)
	maxWTSStringBytes = 64 * 1024
)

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
