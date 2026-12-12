package OneRemote

import (
	"errors"
	"fmt"
	"testing"
)

type fakeIdentityProvider struct {
	protected []ProtectedAccountSummary
	accounts  map[string]ProtectedAccountSummary
	sessions  map[uint32]ProtectedAccountSummary
	err       error
}

func (p *fakeIdentityProvider) ProtectedAccounts() ([]ProtectedAccountSummary, error) {
	if p.err != nil {
		return nil, p.err
	}
	return append([]ProtectedAccountSummary(nil), p.protected...), nil
}

func (p *fakeIdentityProvider) AccountIdentity(domain, username string) (ProtectedAccountSummary, error) {
	if identity, ok := p.accounts[domain+`\`+username]; ok {
		return identity, nil
	}
	if identity, ok := p.accounts[username]; ok {
		return identity, nil
	}
	return ProtectedAccountSummary{}, fmt.Errorf("account not found: %s\\%s", domain, username)
}

func (p *fakeIdentityProvider) SessionIdentity(sessionID uint32) (ProtectedAccountSummary, error) {
	if identity, ok := p.sessions[sessionID]; ok {
		return identity, nil
	}
	return ProtectedAccountSummary{}, fmt.Errorf("session not found: %d", sessionID)
}

func withIdentityProvider(t *testing.T, provider windowsIdentityProvider) {
	t.Helper()
	original := defaultIdentityProvider
	defaultIdentityProvider = provider
	t.Cleanup(func() { defaultIdentityProvider = original })
}

func TestProtectedProcessAccountCannotBeHidden(t *testing.T) {
	withIdentityProvider(t, &fakeIdentityProvider{
		protected: []ProtectedAccountSummary{{Source: "process", SID: "S-1-5-21-main", Username: "main", SessionID: 1}},
		accounts: map[string]ProtectedAccountSummary{
			"main": {SID: "S-1-5-21-main", Username: "main"},
		},
	})
	if err := setWindowsUserHidden("", "main", true); !errors.Is(err, ErrProtectedAccount) {
		t.Fatalf("setWindowsUserHidden() error = %v, want ErrProtectedAccount", err)
	}
}

func TestProtectedConsoleSessionCannotBeLoggedOffByID(t *testing.T) {
	withIdentityProvider(t, &fakeIdentityProvider{
		protected: []ProtectedAccountSummary{{Source: "activeConsole", SID: "S-1-5-21-console", Username: "console", SessionID: 7}},
	})
	if err := ForceLogoff("7"); !errors.Is(err, ErrProtectedAccount) {
		t.Fatalf("ForceLogoff() error = %v, want ErrProtectedAccount", err)
	}
}

func TestProtectedAccountCannotBeLoggedOffThroughAnotherSessionID(t *testing.T) {
	withIdentityProvider(t, &fakeIdentityProvider{
		protected: []ProtectedAccountSummary{{Source: "process", SID: "S-1-5-21-main", Username: "main", SessionID: 1}},
		sessions: map[uint32]ProtectedAccountSummary{
			12: {SID: "S-1-5-21-main", Username: "main", SessionID: 12},
		},
	})
	if err := ForceLogoff("12"); !errors.Is(err, ErrProtectedAccount) {
		t.Fatalf("ForceLogoff() error = %v, want ErrProtectedAccount", err)
	}
}

func TestUnresolvedIdentityFailsClosed(t *testing.T) {
	withIdentityProvider(t, &fakeIdentityProvider{err: errors.New("WTS unavailable")})
	if err := checkProtectedAccount("", "unknown"); !errors.Is(err, ErrProtectedAccount) {
		t.Fatalf("checkProtectedAccount() error = %v, want ErrProtectedAccount", err)
	}
	if err := checkProtectedSession("9"); !errors.Is(err, ErrProtectedAccount) {
		t.Fatalf("checkProtectedSession() error = %v, want ErrProtectedAccount", err)
	}
}
