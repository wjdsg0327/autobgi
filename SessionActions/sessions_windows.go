//go:build windows

package SessionActions

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wtsCurrentServerHandle           = 0
	wtsUserName                      = 5
	wtsDomainName                    = 7
	wtsConnectState                  = 8
	wtsClientProtocolType            = 16
	noActiveConsoleSession    uint32 = ^uint32(0)
	wtsProtocolConsole        uint16 = 0
	wtsProtocolICA            uint16 = 1
	wtsProtocolRDP            uint16 = 2
	childSessionRetryWindow          = 60 * time.Second
	childSessionRetryInterval        = 250 * time.Millisecond
)

var (
	wtsAPI32                       = windows.NewLazySystemDLL("wtsapi32.dll")
	procWTSQuerySessionInformation = wtsAPI32.NewProc("WTSQuerySessionInformationW")
	procWTSGetChildSessionID       = wtsAPI32.NewProc("WTSGetChildSessionId")
)

type wtsSessionRecord struct {
	id    uint32
	state uint32
}

type wtsSessionReader interface {
	list() ([]wtsSessionRecord, error)
	stringValue(sessionID uint32, infoClass uintptr) (string, error)
	protocol(sessionID uint32) (SessionProtocol, error)
	resolveSID(domain, username string) (string, error)
}

type nativeWTSReader struct{}

func (NativeSessionProvider) ListSessions(ctx context.Context) ([]SessionInfo, error) {
	return listWTSSessions(ctx, nativeWTSReader{})
}

func listWTSSessions(ctx context.Context, reader wtsSessionReader) ([]SessionInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	records, err := reader.list()
	if err != nil {
		return nil, fmt.Errorf("enumerate WTS sessions: %w", err)
	}

	sessions := make([]SessionInfo, 0, len(records))
	for _, record := range records {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		username, err := reader.stringValue(record.id, wtsUserName)
		if err != nil {
			return nil, fmt.Errorf("query username for session %d: %w", record.id, err)
		}
		if strings.TrimSpace(username) == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		domain, err := reader.stringValue(record.id, wtsDomainName)
		if err != nil {
			return nil, fmt.Errorf("query domain for session %d: %w", record.id, err)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		protocol, err := reader.protocol(record.id)
		if err != nil {
			return nil, fmt.Errorf("query protocol for session %d: %w", record.id, err)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		sid, err := reader.resolveSID(domain, username)
		if err != nil {
			return nil, fmt.Errorf("resolve account for session %d: %w", record.id, err)
		}
		sessions = append(sessions, SessionInfo{
			ID: record.id, Username: username, Domain: domain,
			SID: sid, State: sessionState(record.state), Protocol: protocol,
		})
	}
	return sessions, nil
}

func (nativeWTSReader) list() ([]wtsSessionRecord, error) {
	var buffer *windows.WTS_SESSION_INFO
	var count uint32
	if err := windows.WTSEnumerateSessions(windows.Handle(wtsCurrentServerHandle), 0, 1, &buffer, &count); err != nil {
		return nil, err
	}
	if buffer != nil {
		defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(buffer)))
	}
	if buffer == nil || count == 0 {
		return []wtsSessionRecord{}, nil
	}
	nativeSessions := unsafe.Slice(buffer, count)
	records := make([]wtsSessionRecord, len(nativeSessions))
	for index, session := range nativeSessions {
		records[index] = wtsSessionRecord{id: session.SessionID, state: session.State}
	}
	return records, nil
}

func (nativeWTSReader) stringValue(sessionID uint32, infoClass uintptr) (string, error) {
	return queryWTSString(sessionID, infoClass)
}

func (nativeWTSReader) protocol(sessionID uint32) (SessionProtocol, error) {
	return queryWTSProtocol(sessionID)
}

func (nativeWTSReader) resolveSID(domain, username string) (string, error) {
	return ResolveAccountSID(domain, username)
}

func ResolveAccountSID(domain, username string) (string, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return "", errors.New("Windows username is empty")
	}
	domain = strings.TrimSpace(domain)
	lookupName := username
	if domain == "." || strings.EqualFold(domain, "localhost") {
		hostname, err := os.Hostname()
		if err != nil {
			return "", fmt.Errorf("resolve local hostname: %w", err)
		}
		lookupName = hostname + `\` + username
	} else if domain != "" {
		lookupName = domain + `\` + username
	}
	sid, _, _, err := windows.LookupSID("", lookupName)
	if err != nil {
		return "", fmt.Errorf("lookup SID for %q: %w", lookupName, err)
	}
	return sid.String(), nil
}

func (NativeSessionProvider) ResolveAccountSID(ctx context.Context, domain, username string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return ResolveAccountSID(domain, username)
}

func FindRDPSessionBySID(ctx context.Context, targetSID string) (SessionInfo, error) {
	return FindRDPSession(ctx, NativeSessionProvider{}, targetSID, activeConsoleSessionID())
}

func FindRDPSession(ctx context.Context, provider SessionProvider, targetSID string, consoleSessionID uint32) (SessionInfo, error) {
	targetSID = strings.TrimSpace(targetSID)
	if targetSID == "" {
		return SessionInfo{}, errors.New("target SID is empty")
	}
	sessions, err := provider.ListSessions(ctx)
	if err != nil {
		return SessionInfo{}, err
	}
	return SelectSessionBySID(sessions, targetSID, consoleSessionID).Unique()
}

// ValidateRDPSessionBySID re-enumerates WTS and confirms the exact session is
// still an Active/Disconnected RDP session owned by the expected SID.
func ValidateRDPSessionBySID(ctx context.Context, sessionID uint32, targetSID string) (SessionInfo, error) {
	sessions, err := (NativeSessionProvider{}).ListSessions(ctx)
	if err != nil {
		return SessionInfo{}, err
	}
	for _, session := range sessions {
		if session.ID == sessionID && session.ID > 0 && session.Protocol == ProtocolRDP &&
			(session.State == SessionActive || session.State == SessionDisconnected) &&
			strings.EqualFold(strings.TrimSpace(session.SID), strings.TrimSpace(targetSID)) {
			return session, nil
		}
	}
	return SessionInfo{}, fmt.Errorf("%w: session %d", ErrSessionChanged, sessionID)
}

// ResolveChildSession 从当前父会话解析桌面分身，不通过进程名称猜测目标会话。
// 首次解析等待会话进入 Active 并核对当前登录用户 SID；后续核验不等待。
func ResolveChildSession(ctx context.Context) (SessionInfo, error) {
	return resolveChildSession(ctx, true)
}

// resolveChildSession 可仅为 DLL 连接完成后的首次 WTS 发布竞态提供有界重试。
func resolveChildSession(ctx context.Context, waitForAvailability bool) (SessionInfo, error) {
	if err := ctx.Err(); err != nil {
		return SessionInfo{}, err
	}
	lookupChildSession := func() (uint32, error) {
		if err := procWTSGetChildSessionID.Find(); err != nil {
			return 0, fmt.Errorf("locate WTSGetChildSessionId: %w", err)
		}
		childID := ^uint32(0)
		result, _, callErr := procWTSGetChildSessionID.Call(uintptr(unsafe.Pointer(&childID)))
		if result == 0 {
			return 0, callErr
		}
		if childID == ^uint32(0) {
			return 0, windows.ERROR_NOT_FOUND
		}
		return childID, nil
	}
	var parentSessionID uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &parentSessionID); err != nil {
		return SessionInfo{}, fmt.Errorf("resolve parent session ID: %w", err)
	}

	// 使用当前进程令牌而非用户名字符串比较，避免同名本地与域账号混淆。
	currentUser, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return SessionInfo{}, fmt.Errorf("resolve current user SID: %w", err)
	}
	// 只查询 WTSGetChildSessionId 返回的会话，避免无关会话的 SID 解析失败阻塞有效分身。
	return waitForReadyChildSession(ctx, waitForAvailability, func() (childSessionObservation, error) {
		childSessionID, err := lookupChildSession()
		if err != nil {
			return childSessionObservation{}, err
		}
		if childSessionID == 0 || childSessionID == ^uint32(0) {
			return childSessionObservation{}, errors.New("Windows did not return a child session")
		}
		if childSessionID == parentSessionID {
			return childSessionObservation{}, errors.New("child session ID matches the parent session")
		}
		snapshot := childSessionObservation{id: childSessionID}
		state, err := queryWTSConnectState(childSessionID)
		if err != nil {
			return snapshot, fmt.Errorf("query child session %d connection state: %w", childSessionID, err)
		}
		snapshot.state = state
		if state != SessionActive {
			return snapshot, nil
		}
		snapshot.username, err = queryWTSString(childSessionID, wtsUserName)
		if err != nil {
			return snapshot, fmt.Errorf("query child session %d username: %w", childSessionID, err)
		}
		if strings.TrimSpace(snapshot.username) == "" {
			return snapshot, nil
		}
		snapshot.domain, err = queryWTSString(childSessionID, wtsDomainName)
		if err != nil {
			return snapshot, fmt.Errorf("query child session %d domain: %w", childSessionID, err)
		}
		return snapshot, nil
	}, ResolveAccountSID, currentUser.User.Sid.String())
}

// childSessionObservation 保存同一次 WTS 查询得到的子会话状态与账号字段。
type childSessionObservation struct {
	id       uint32
	state    SessionState
	username string
	domain   string
}

// waitForReadyChildSession 首次解析时等待同一子会话进入 Active 并发布账号信息。
func waitForReadyChildSession(ctx context.Context, wait bool, probe func() (childSessionObservation, error), resolveSID func(string, string) (string, error), currentSID string) (SessionInfo, error) {
	return waitForReadyChildSessionWithTiming(ctx, wait, probe, resolveSID, currentSID, childSessionRetryWindow, childSessionRetryInterval)
}

// waitForReadyChildSessionWithTiming 允许验证程序使用短等待时长核对就绪竞态。
func waitForReadyChildSessionWithTiming(ctx context.Context, wait bool, probe func() (childSessionObservation, error), resolveSID func(string, string) (string, error), currentSID string, timeoutDuration, pollInterval time.Duration) (SessionInfo, error) {
	var absoluteDeadline time.Time
	var ticker *time.Ticker
	if wait {
		if timeoutDuration <= 0 || pollInterval <= 0 {
			return SessionInfo{}, errors.New("child session readiness timing must be positive")
		}
		absoluteDeadline = time.Now().Add(timeoutDuration)
		ticker = time.NewTicker(pollInterval)
		defer ticker.Stop()
	}
	var pinnedID uint32
	var last childSessionObservation
	for {
		if err := ctx.Err(); err != nil {
			return SessionInfo{}, fmt.Errorf("等待桌面分身子会话就绪被取消: %w", err)
		}
		if wait && !time.Now().Before(absoluteDeadline) {
			return childSessionReadinessTimeout(pinnedID, last, timeoutDuration)
		}
		observation, err := probe()
		if observation.id != 0 && observation.id != ^uint32(0) {
			if pinnedID == 0 {
				pinnedID = observation.id
			} else if pinnedID != observation.id {
				return SessionInfo{}, fmt.Errorf("%w: child session changed from %d to %d while waiting for readiness", ErrSessionChanged, pinnedID, observation.id)
			}
			last = observation
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return SessionInfo{}, fmt.Errorf("等待桌面分身子会话就绪被取消: %w", ctxErr)
		}
		if wait && !time.Now().Before(absoluteDeadline) {
			return childSessionReadinessTimeout(pinnedID, last, timeoutDuration)
		}
		if err != nil {
			if pinnedID != 0 {
				if errors.Is(err, windows.ERROR_NOT_FOUND) {
					return SessionInfo{}, fmt.Errorf("%w: child session %d could not be verified: %w", ErrSessionChanged, pinnedID, err)
				}
				return SessionInfo{}, fmt.Errorf("query child session %d failed: %w", pinnedID, err)
			}
			if !wait || !errors.Is(err, windows.ERROR_NOT_FOUND) {
				return SessionInfo{}, fmt.Errorf("resolve child session ID: %w", err)
			}
		} else {
			if observation.id == 0 || observation.id == ^uint32(0) {
				return SessionInfo{}, errors.New("Windows did not return a child session")
			}
			if observation.state == SessionActive && strings.TrimSpace(observation.username) != "" {
				sid, err := resolveSID(observation.domain, observation.username)
				if ctxErr := ctx.Err(); ctxErr != nil {
					return SessionInfo{}, fmt.Errorf("等待桌面分身子会话就绪被取消: %w", ctxErr)
				}
				if wait && !time.Now().Before(absoluteDeadline) {
					return childSessionReadinessTimeout(pinnedID, last, timeoutDuration)
				}
				if err != nil {
					return SessionInfo{}, fmt.Errorf("resolve child session %d account: %w", pinnedID, err)
				}
				if !strings.EqualFold(strings.TrimSpace(sid), strings.TrimSpace(currentSID)) {
					return SessionInfo{}, fmt.Errorf("%w: child session %d belongs to another account", ErrSessionChanged, pinnedID)
				}
				return SessionInfo{ID: pinnedID, Username: observation.username, Domain: observation.domain, SID: sid, State: SessionActive}, nil
			}
			if observation.state != SessionActive && observation.state != SessionState("connected") && observation.state != SessionState("connect_query") && observation.state != SessionState("init") {
				return SessionInfo{}, fmt.Errorf("%w: child session %d entered non-ready state %s", ErrSessionChanged, pinnedID, observation.state)
			}
		}
		if !wait {
			return SessionInfo{}, fmt.Errorf("%w: child session %d is %s or has no username", ErrSessionChanged, pinnedID, last.state)
		}
		remaining := time.Until(absoluteDeadline)
		if remaining <= 0 {
			return childSessionReadinessTimeout(pinnedID, last, timeoutDuration)
		}
		if remaining < pollInterval {
			ticker.Reset(remaining)
		} else {
			ticker.Reset(pollInterval)
		}
		select {
		case <-ctx.Done():
			return SessionInfo{}, fmt.Errorf("等待桌面分身子会话就绪被取消: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}

// childSessionReadinessTimeout 在总等待窗口耗尽时报告最后一次 WTS 观测。
func childSessionReadinessTimeout(pinnedID uint32, last childSessionObservation, timeoutDuration time.Duration) (SessionInfo, error) {
	if pinnedID != 0 {
		return SessionInfo{}, fmt.Errorf("等待桌面分身子会话就绪超时: ID=%d, 最后状态=%s, username_published=%t", pinnedID, last.state, strings.TrimSpace(last.username) != "")
	}
	return SessionInfo{}, fmt.Errorf("Windows 在 %s 内仍未提供桌面分身子会话（仅重试 ERROR_NOT_FOUND）", timeoutDuration)
}

// ValidateChildSessionBySID 在每次投递前重新解析系统分身，阻止已断开或被替换的会话继续启动任务。
func ValidateChildSessionBySID(ctx context.Context, sessionID uint32, targetSID string) (SessionInfo, error) {
	session, err := resolveChildSession(ctx, false)
	if err != nil {
		return SessionInfo{}, err
	}
	if session.ID != sessionID || !strings.EqualFold(strings.TrimSpace(session.SID), strings.TrimSpace(targetSID)) {
		return SessionInfo{}, fmt.Errorf("%w: child session %d", ErrSessionChanged, sessionID)
	}
	return session, nil
}

func activeConsoleSessionID() uint32 {
	return windows.WTSGetActiveConsoleSessionId()
}

func queryWTSString(sessionID uint32, infoClass uintptr) (string, error) {
	var buffer *uint16
	var size uint32
	result, _, callErr := procWTSQuerySessionInformation.Call(
		wtsCurrentServerHandle,
		uintptr(sessionID),
		infoClass,
		uintptr(unsafe.Pointer(&buffer)),
		uintptr(unsafe.Pointer(&size)),
	)
	if result == 0 {
		return "", callErr
	}
	if buffer == nil {
		return "", nil
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(buffer)))
	return windows.UTF16PtrToString(buffer), nil
}

// queryWTSConnectState 读取指定会话的 WTSConnectState，并转换为统一会话状态。
func queryWTSConnectState(sessionID uint32) (SessionState, error) {
	var buffer *uint32
	var size uint32
	result, _, callErr := procWTSQuerySessionInformation.Call(
		wtsCurrentServerHandle,
		uintptr(sessionID),
		wtsConnectState,
		uintptr(unsafe.Pointer(&buffer)),
		uintptr(unsafe.Pointer(&size)),
	)
	if result == 0 {
		return "", callErr
	}
	if buffer == nil {
		return "", errors.New("WTS returned an empty connection state")
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(buffer)))
	if size < uint32(unsafe.Sizeof(*buffer)) {
		return "", errors.New("WTS returned a truncated connection state")
	}
	return sessionState(*buffer), nil
}

func queryWTSProtocol(sessionID uint32) (SessionProtocol, error) {
	var buffer *uint16
	var size uint32
	result, _, callErr := procWTSQuerySessionInformation.Call(
		wtsCurrentServerHandle,
		uintptr(sessionID),
		wtsClientProtocolType,
		uintptr(unsafe.Pointer(&buffer)),
		uintptr(unsafe.Pointer(&size)),
	)
	if result == 0 {
		return "", callErr
	}
	if buffer != nil {
		defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(buffer)))
	}
	if buffer == nil || size < uint32(unsafe.Sizeof(*buffer)) {
		return "", errors.New("WTS returned an empty protocol value")
	}
	switch *buffer {
	case wtsProtocolConsole:
		return ProtocolConsole, nil
	case wtsProtocolRDP:
		return ProtocolRDP, nil
	case wtsProtocolICA:
		return SessionProtocol("ica"), nil
	default:
		return SessionProtocol(fmt.Sprintf("unknown-%d", *buffer)), nil
	}
}

func sessionState(state uint32) SessionState {
	switch state {
	case windows.WTSActive:
		return SessionActive
	case windows.WTSDisconnected:
		return SessionDisconnected
	case windows.WTSConnected:
		return SessionState("connected")
	case windows.WTSConnectQuery:
		return SessionState("connect_query")
	case windows.WTSShadow:
		return SessionState("shadow")
	case windows.WTSIdle:
		return SessionState("idle")
	case windows.WTSListen:
		return SessionState("listen")
	case windows.WTSReset:
		return SessionState("reset")
	case windows.WTSDown:
		return SessionState("down")
	case windows.WTSInit:
		return SessionState("init")
	default:
		return SessionState(fmt.Sprintf("unknown-%d", state))
	}
}
