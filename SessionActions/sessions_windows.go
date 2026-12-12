//go:build windows

package SessionActions

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wtsCurrentServerHandle        = 0
	wtsUserName                   = 5
	wtsDomainName                 = 7
	wtsClientProtocolType         = 16
	noActiveConsoleSession uint32 = ^uint32(0)
	wtsProtocolConsole     uint16 = 0
	wtsProtocolICA         uint16 = 1
	wtsProtocolRDP         uint16 = 2
)

var (
	wtsAPI32                       = windows.NewLazySystemDLL("wtsapi32.dll")
	procWTSQuerySessionInformation = wtsAPI32.NewProc("WTSQuerySessionInformationW")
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
