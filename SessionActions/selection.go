package SessionActions

import (
	"fmt"
	"strings"
)

var (
	ErrNoRDPSession           = ErrNoSession
	ErrAmbiguousRDPSession    = ErrAmbiguousSession
	ErrConsoleSessionOccupied = ErrConsoleSession
)

type SessionSelection struct {
	Candidates   []SessionInfo
	ConsoleMatch *SessionInfo
}

type NativeSessionProvider struct{}

var _ SessionProvider = NativeSessionProvider{}

func SelectSessionBySID(sessions []SessionInfo, targetSID string, consoleSessionID uint32) SessionSelection {
	targetSID = strings.TrimSpace(targetSID)
	selection := SessionSelection{}
	for _, session := range sessions {
		if targetSID == "" || !strings.EqualFold(strings.TrimSpace(session.SID), targetSID) {
			continue
		}
		if session.ID == consoleSessionID || session.Protocol == ProtocolConsole {
			copy := session
			selection.ConsoleMatch = &copy
		}
		if session.ID > 0 && session.Protocol == ProtocolRDP &&
			(session.State == SessionActive || session.State == SessionDisconnected) {
			selection.Candidates = append(selection.Candidates, session)
		}
	}
	return selection
}

func (s SessionSelection) Unique() (SessionInfo, error) {
	switch len(s.Candidates) {
	case 1:
		return s.Candidates[0], nil
	case 0:
		if s.ConsoleMatch != nil {
			return SessionInfo{}, fmt.Errorf("%w: session %d", ErrConsoleSession, s.ConsoleMatch.ID)
		}
		return SessionInfo{}, ErrNoSession
	default:
		return SessionInfo{}, fmt.Errorf("%w: found %d", ErrAmbiguousSession, len(s.Candidates))
	}
}
