package OneRemote

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"auto-bgi/auth"
	"auto-bgi/autoLog"
	"github.com/nakagami/grdp/protocol/pdu"
	"github.com/nakagami/grdp/protocol/t125"
	"go.uber.org/zap"
	"golang.org/x/sys/windows"
)

func TestMain(m *testing.M) {
	autoLog.Logger = zap.NewNop()
	autoLog.Sugar = autoLog.Logger.Sugar()
	originalRDPEnabled := auth.User.SysConfig.RDPEnabled
	auth.User.SysConfig.RDPEnabled = true
	code := m.Run()
	auth.User.SysConfig.RDPEnabled = originalRDPEnabled
	os.Exit(code)
}

type fakeSessionClient struct {
	mu         sync.Mutex
	login      func() error
	disconnect func(error)
	desktop    *DesktopHub
	inputs     []DesktopInput
	closed     chan struct{}
	closeOnce  sync.Once
}

func newFakeSessionClient(login func() error) *fakeSessionClient {
	return &fakeSessionClient{login: login, closed: make(chan struct{})}
}

func (c *fakeSessionClient) SetDisconnectHandler(handler func(error)) {
	c.mu.Lock()
	c.disconnect = handler
	c.mu.Unlock()
}

func (c *fakeSessionClient) Login(_, _, _ string) error {
	if c.login == nil {
		return nil
	}
	return c.login()
}

func (c *fakeSessionClient) Close() {
	c.closeOnce.Do(func() { close(c.closed) })
}

func (c *fakeSessionClient) AttachDesktop(desktop *DesktopHub) {
	c.mu.Lock()
	c.desktop = desktop
	c.mu.Unlock()
}

func (c *fakeSessionClient) SendDesktopInput(input DesktopInput) error {
	c.mu.Lock()
	c.inputs = append(c.inputs, input)
	c.mu.Unlock()
	return nil
}

func (c *fakeSessionClient) receivedInputs() []DesktopInput {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]DesktopInput(nil), c.inputs...)
}

func (c *fakeSessionClient) triggerDisconnect(err error) {
	c.mu.Lock()
	handler := c.disconnect
	c.mu.Unlock()
	if handler != nil {
		handler(err)
	}
}

type fakeClientFactory struct {
	mu       sync.Mutex
	clients  []*fakeSessionClient
	queue    []*fakeSessionClient
	onCreate func(int)
}

func (f *fakeClientFactory) create(_ Profile, _ int) (sessionClient, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	createNumber := len(f.clients) + 1
	if f.onCreate != nil {
		f.onCreate(createNumber)
	}
	var client *fakeSessionClient
	if len(f.queue) > 0 {
		client = f.queue[0]
		f.queue = f.queue[1:]
	} else {
		client = newFakeSessionClient(nil)
	}
	f.clients = append(f.clients, client)
	return client, nil
}

func (f *fakeClientFactory) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.clients)
}

func newTestManager(t *testing.T, factory *fakeClientFactory) (*SessionManager, string) {
	t.Helper()
	store := NewProfileStore(filepath.Join(t.TempDir(), "profiles.json"))
	profile, err := store.Create(ProfileInput{Name: "Test", Username: "rdp-user", Password: "pw"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	manager := NewSessionManager(store, func() int { return 3389 }, factory.create)
	manager.loginTimeout = 200 * time.Millisecond
	manager.reconnectDelay = func(int) time.Duration { return time.Millisecond }
	t.Cleanup(func() { _ = manager.RemoveProfile(profile.ID) })
	return manager, profile.ID
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("condition was not met before timeout")
}

func sessionState(manager *SessionManager, profileID string) ManagedSessionStatus {
	for _, status := range manager.Statuses() {
		if status.ProfileID == profileID {
			return status
		}
	}
	return ManagedSessionStatus{}
}

func TestSessionManagerStartIsIdempotent(t *testing.T) {
	release := make(chan struct{})
	client := newFakeSessionClient(func() error { <-release; return nil })
	factory := &fakeClientFactory{queue: []*fakeSessionClient{client}}
	manager, profileID := newTestManager(t, factory)

	first := make(chan error, 1)
	second := make(chan error, 1)
	go func() { first <- manager.StartProfile(profileID) }()
	waitFor(t, func() bool { return factory.count() == 1 })
	go func() { second <- manager.StartProfile(profileID) }()
	select {
	case err := <-second:
		t.Fatalf("duplicate start returned before login completed: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatalf("first StartProfile() error = %v", err)
	}
	if err := <-second; err != nil {
		t.Fatalf("second StartProfile() error = %v", err)
	}
	if factory.count() != 1 {
		t.Fatalf("factory count = %d, want 1", factory.count())
	}
	if got := sessionState(manager, profileID).State; got != SessionConnected {
		t.Fatalf("state = %q, want %q", got, SessionConnected)
	}
}

func TestSessionManagerAuthenticationFailure(t *testing.T) {
	factory := &fakeClientFactory{queue: []*fakeSessionClient{
		newFakeSessionClient(func() error { return errors.New("authentication rejected") }),
	}}
	manager, profileID := newTestManager(t, factory)
	err := manager.StartProfile(profileID)
	if !errors.Is(err, ErrRDPConnect) {
		t.Fatalf("StartProfile() error = %v, want ErrRDPConnect", err)
	}
	status := sessionState(manager, profileID)
	if status.State != SessionFailed || status.Desired {
		t.Fatalf("status = %+v, want failed and not desired", status)
	}
}

func TestSessionManagerRDPReadinessFailurePreventsClientAndReleasesReservation(t *testing.T) {
	factory := &fakeClientFactory{}
	manager, profileID := newTestManager(t, factory)
	manager.ensureRDPReady = func() error { return ErrRDPUnavailable }
	if err := manager.StartProfile(profileID); !errors.Is(err, ErrRDPUnavailable) {
		t.Fatalf("StartProfile() error = %v, want ErrRDPUnavailable", err)
	}
	if factory.count() != 0 {
		t.Fatalf("client factory count = %d, want 0", factory.count())
	}
	resources := manager.ResourceStatus()
	if resources.ActiveSessions != 0 || resources.ReservedBytes != 0 {
		t.Fatalf("resources after readiness failure = %+v", resources)
	}
}

func TestSessionManagerFeatureDisabledPreventsClientAndResourceReservation(t *testing.T) {
	factory := &fakeClientFactory{}
	manager, profileID := newTestManager(t, factory)
	manager.ensureFeatureEnabled = func() error { return ErrRDPFeatureDisabled }

	if err := manager.StartProfile(profileID); !errors.Is(err, ErrRDPFeatureDisabled) {
		t.Fatalf("StartProfile() error = %v, want ErrRDPFeatureDisabled", err)
	}
	if factory.count() != 0 {
		t.Fatalf("client factory count = %d, want 0", factory.count())
	}
	resources := manager.ResourceStatus()
	if resources.ActiveSessions != 0 || resources.ReservedBytes != 0 {
		t.Fatalf("resources after disabled feature = %+v", resources)
	}
}

func TestSessionManagerConcurrentSessionFailurePreventsLoginAndResourceReservation(t *testing.T) {
	factory := &fakeClientFactory{}
	manager, profileID := newTestManager(t, factory)
	credentialChecks := 0
	manager.ensureConcurrentSessions = func() error { return ErrRDPConcurrentSessionsUnavailable }
	manager.credentialValidator = func(Profile, string) error {
		credentialChecks++
		return nil
	}

	if err := manager.StartProfile(profileID); !errors.Is(err, ErrRDPConcurrentSessionsUnavailable) {
		t.Fatalf("StartProfile() error = %v, want ErrRDPConcurrentSessionsUnavailable", err)
	}
	if factory.count() != 0 {
		t.Fatalf("client factory count = %d, want 0", factory.count())
	}
	if credentialChecks != 0 {
		t.Fatalf("credential checks = %d, want 0", credentialChecks)
	}
	resources := manager.ResourceStatus()
	if resources.ActiveSessions != 0 || resources.ReservedBytes != 0 {
		t.Fatalf("resources after capability failure = %+v", resources)
	}
}

func TestDefaultSessionManagerUsesCompatibilityFirstEnvironmentGuards(t *testing.T) {
	manager := newDefaultSessionManager()
	if err := manager.ensureFirewall(); err != nil {
		t.Fatalf("default firewall guard error = %v", err)
	}
	if err := manager.ensureConcurrentSessions(); err != nil {
		t.Fatalf("default concurrent-session guard error = %v", err)
	}
	if embeddedRDPHost != "127.0.0.2" {
		t.Fatalf("embedded RDP host = %q, want alternate loopback", embeddedRDPHost)
	}
}

func TestSessionManagerReconnectStopsWhenConcurrentSessionsBecomeUnavailable(t *testing.T) {
	first := newFakeSessionClient(nil)
	factory := &fakeClientFactory{queue: []*fakeSessionClient{first}}
	manager, profileID := newTestManager(t, factory)
	checks := 0
	manager.ensureConcurrentSessions = func() error {
		checks++
		if checks >= 3 {
			return ErrRDPConcurrentSessionsUnavailable
		}
		return nil
	}

	if err := manager.StartProfile(profileID); err != nil {
		t.Fatalf("StartProfile() error = %v", err)
	}
	first.triggerDisconnect(errors.New("network lost"))
	waitFor(t, func() bool {
		status := sessionState(manager, profileID)
		return status.State == SessionFailed && !status.Desired
	})
	if factory.count() != 1 {
		t.Fatalf("client factory count after blocked reconnect = %d, want 1", factory.count())
	}
	resources := manager.ResourceStatus()
	if resources.ActiveSessions != 0 || resources.ReservedBytes != 0 {
		t.Fatalf("resources after blocked reconnect = %+v", resources)
	}
}

func TestSessionManagerLoginTimeout(t *testing.T) {
	client := newFakeSessionClient(nil)
	client.login = func() error { <-client.closed; return nil }
	factory := &fakeClientFactory{queue: []*fakeSessionClient{client}}
	manager, profileID := newTestManager(t, factory)
	manager.loginTimeout = 20 * time.Millisecond
	err := manager.StartProfile(profileID)
	if !errors.Is(err, ErrRDPStartTimeout) {
		t.Fatalf("StartProfile() error = %v, want ErrRDPStartTimeout", err)
	}
	if got := sessionState(manager, profileID).State; got != SessionFailed {
		t.Fatalf("state = %q, want %q", got, SessionFailed)
	}
}

func TestSessionManagerStopCancelsInFlightStart(t *testing.T) {
	client := newFakeSessionClient(nil)
	client.login = func() error { <-client.closed; return errors.New("connection closed") }
	factory := &fakeClientFactory{queue: []*fakeSessionClient{client}}
	manager, profileID := newTestManager(t, factory)
	result := make(chan error, 1)
	go func() { result <- manager.StartProfile(profileID) }()
	waitFor(t, func() bool { return factory.count() == 1 })
	if err := manager.StopProfile(profileID); err != nil {
		t.Fatalf("StopProfile() error = %v", err)
	}
	if err := <-result; !errors.Is(err, ErrRDPStartCanceled) {
		t.Fatalf("StartProfile() error = %v, want ErrRDPStartCanceled", err)
	}
}

func TestSessionManagerReconnectsAndManualStopCancelsRetries(t *testing.T) {
	first := newFakeSessionClient(nil)
	failedReconnect := newFakeSessionClient(func() error { return errors.New("temporary failure") })
	connectedAgain := newFakeSessionClient(nil)
	factory := &fakeClientFactory{queue: []*fakeSessionClient{first, failedReconnect, connectedAgain}}
	manager, profileID := newTestManager(t, factory)
	if err := manager.StartProfile(profileID); err != nil {
		t.Fatalf("StartProfile() error = %v", err)
	}

	first.triggerDisconnect(errors.New("network lost"))
	waitFor(t, func() bool {
		return factory.count() == 3 && sessionState(manager, profileID).State == SessionConnected
	})
	if err := manager.StopProfile(profileID); err != nil {
		t.Fatalf("StopProfile() error = %v", err)
	}
	connectedAgain.triggerDisconnect(errors.New("closed by stop"))
	time.Sleep(20 * time.Millisecond)
	if factory.count() != 3 {
		t.Fatalf("factory count after manual stop = %d, want 3", factory.count())
	}
	status := sessionState(manager, profileID)
	if status.State != SessionStopped || status.Desired {
		t.Fatalf("status = %+v, want stopped and not desired", status)
	}
}

func TestSessionManagerConfirmedSessionLogoffStopsWithoutReconnect(t *testing.T) {
	tests := []struct {
		name string
		code uint32
	}{
		{name: "RPC initiated", code: pdu.ERRINFO_RPC_INITIATED_LOGOFF},
		{name: "user initiated", code: pdu.ERRINFO_LOGOFF_BY_USER},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			first := newFakeSessionClient(nil)
			factory := &fakeClientFactory{queue: []*fakeSessionClient{first}}
			manager, profileID := newTestManager(t, factory)
			if err := manager.StartProfile(profileID); err != nil {
				t.Fatalf("StartProfile() error = %v", err)
			}
			desktop, err := manager.Desktop(profileID)
			if err != nil {
				t.Fatalf("Desktop() error = %v", err)
			}

			first.triggerDisconnect(fmt.Errorf("wrapped logoff: %w", &pdu.ErrorInfoError{Code: test.code}))
			waitFor(t, func() bool {
				status := sessionState(manager, profileID)
				return status.State == SessionStopped && !status.Desired
			})

			status := sessionState(manager, profileID)
			if status.CircuitOpen || status.ReconnectAttempts != 0 || status.ReservedBytes != 0 {
				t.Fatalf("status after logoff = %+v", status)
			}
			if got := factory.count(); got != 1 {
				t.Fatalf("client factory count after logoff = %d, want 1", got)
			}
			select {
			case <-first.closed:
			case <-time.After(time.Second):
				t.Fatal("logged-off client was not closed before timeout")
			}
			waitFor(t, func() bool {
				width, height := desktop.Dimensions()
				return width == 0 && height == 0
			})
			resources := manager.ResourceStatus()
			if resources.ActiveSessions != 0 || resources.ReservedBytes != 0 {
				t.Fatalf("resources after logoff = %+v", resources)
			}
			if _, err := manager.Desktop(profileID); !errors.Is(err, ErrDesktopUnavailable) {
				t.Fatalf("Desktop() after logoff error = %v, want ErrDesktopUnavailable", err)
			}
		})
	}
}

func TestSessionManagerStaleSessionLogoffDoesNotStopNewGeneration(t *testing.T) {
	first := newFakeSessionClient(nil)
	second := newFakeSessionClient(nil)
	factory := &fakeClientFactory{queue: []*fakeSessionClient{first, second}}
	manager, profileID := newTestManager(t, factory)
	if err := manager.StartProfile(profileID); err != nil {
		t.Fatalf("first StartProfile() error = %v", err)
	}
	manager.mu.Lock()
	staleGeneration := manager.sessions[profileID].generation
	manager.mu.Unlock()
	if err := manager.StopProfile(profileID); err != nil {
		t.Fatalf("StopProfile() error = %v", err)
	}
	if err := manager.StartProfile(profileID); err != nil {
		t.Fatalf("second StartProfile() error = %v", err)
	}

	staleEvents := make(chan error, 1)
	staleEvents <- &pdu.ErrorInfoError{Code: pdu.ERRINFO_LOGOFF_BY_USER}
	manager.waitForDisconnect(profileID, staleGeneration, nil, staleEvents)

	status := sessionState(manager, profileID)
	if status.State != SessionConnected || !status.Desired {
		t.Fatalf("new generation status after stale logoff = %+v", status)
	}
	if got := factory.count(); got != 2 {
		t.Fatalf("client factory count = %d, want 2", got)
	}
	select {
	case <-second.closed:
		t.Fatal("stale logoff closed the new generation client")
	default:
	}
}

func TestSessionManagerClosesDisconnectedClientBeforeCreatingReconnectClient(t *testing.T) {
	first := newFakeSessionClient(nil)
	connectedAgain := newFakeSessionClient(nil)
	closedBeforeCreate := make(chan bool, 1)
	factory := &fakeClientFactory{queue: []*fakeSessionClient{first, connectedAgain}}
	factory.onCreate = func(createNumber int) {
		if createNumber != 2 {
			return
		}
		select {
		case <-first.closed:
			closedBeforeCreate <- true
		default:
			closedBeforeCreate <- false
		}
	}
	manager, profileID := newTestManager(t, factory)
	if err := manager.StartProfile(profileID); err != nil {
		t.Fatalf("StartProfile() error = %v", err)
	}

	first.triggerDisconnect(errors.New("network lost"))
	select {
	case closed := <-closedBeforeCreate:
		if !closed {
			t.Fatal("reconnect client was created before disconnected client was closed")
		}
	case <-time.After(time.Second):
		t.Fatal("reconnect client was not created before timeout")
	}
	waitFor(t, func() bool {
		return factory.count() == 2 && sessionState(manager, profileID).State == SessionConnected
	})
}

func TestSessionManagerReconnectIgnoresTransientActiveUserSession(t *testing.T) {
	first := newFakeSessionClient(nil)
	connectedAgain := newFakeSessionClient(nil)
	factory := &fakeClientFactory{queue: []*fakeSessionClient{first, connectedAgain}}
	manager, profileID := newTestManager(t, factory)
	manager.externalSessionConfirmDelay = 250 * time.Millisecond
	manager.externalSessionPollDelay = 5 * time.Second

	var checksMu sync.Mutex
	var checkTimes []time.Time
	manager.isUserSessionActive = func(Profile) (bool, error) {
		checksMu.Lock()
		defer checksMu.Unlock()
		checkTimes = append(checkTimes, time.Now())
		return len(checkTimes) == 2, nil
	}
	if err := manager.StartProfile(profileID); err != nil {
		t.Fatalf("StartProfile() error = %v", err)
	}

	started := time.Now()
	first.triggerDisconnect(errors.New("network lost"))
	waitFor(t, func() bool {
		return factory.count() == 2 && sessionState(manager, profileID).State == SessionConnected
	})
	elapsed := time.Since(started)
	if elapsed >= manager.externalSessionPollDelay {
		t.Fatalf("reconnect elapsed = %s, entered external-session poll delay %s", elapsed, manager.externalSessionPollDelay)
	}

	checksMu.Lock()
	times := append([]time.Time(nil), checkTimes...)
	checksMu.Unlock()
	if len(times) != 3 {
		t.Fatalf("active-session checks = %d, want 3", len(times))
	}
	if confirmDelay := times[2].Sub(times[1]); confirmDelay < 200*time.Millisecond {
		t.Fatalf("active-session confirmation delay = %s, want about 250ms", confirmDelay)
	}
}

func TestSessionManagerUserRequestedDisconnectWaitsForSessionArbitration(t *testing.T) {
	first := newFakeSessionClient(nil)
	connectedAgain := newFakeSessionClient(nil)
	createdAt := make(chan time.Time, 1)
	factory := &fakeClientFactory{queue: []*fakeSessionClient{first, connectedAgain}}
	factory.onCreate = func(createNumber int) {
		if createNumber == 2 {
			createdAt <- time.Now()
		}
	}
	manager, profileID := newTestManager(t, factory)
	manager.sessionArbitrationDelay = 80 * time.Millisecond
	if err := manager.StartProfile(profileID); err != nil {
		t.Fatalf("StartProfile() error = %v", err)
	}

	started := time.Now()
	first.triggerDisconnect(&t125.DisconnectProviderUltimatumError{
		Reason: t125.DisconnectReasonUserRequested,
	})
	select {
	case <-createdAt:
		t.Fatal("user-requested disconnect reconnected before session arbitration settled")
	case <-time.After(30 * time.Millisecond):
	}

	select {
	case created := <-createdAt:
		if elapsed := created.Sub(started); elapsed < 70*time.Millisecond {
			t.Fatalf("reconnect elapsed = %s, want session arbitration delay", elapsed)
		}
	case <-time.After(time.Second):
		t.Fatal("reconnect client was not created after session arbitration delay")
	}
}

func TestSessionManagerUserRequestedDisconnectDoesNotRaceConnectingSession(t *testing.T) {
	first := newFakeSessionClient(nil)
	connectedAgain := newFakeSessionClient(nil)
	factory := &fakeClientFactory{queue: []*fakeSessionClient{first, connectedAgain}}
	manager, profileID := newTestManager(t, factory)
	manager.sessionArbitrationDelay = 10 * time.Millisecond
	manager.externalSessionConfirmDelay = 10 * time.Millisecond
	manager.externalSessionPollDelay = 20 * time.Millisecond

	var stateMu sync.Mutex
	checks := 0
	released := false
	manager.isUserSessionActive = func(Profile) (bool, error) {
		stateMu.Lock()
		defer stateMu.Unlock()
		checks++
		switch checks {
		case 1:
			return false, nil // 初次启动。
		case 2:
			return false, errors.New("WTS query temporarily unavailable")
		case 3:
			return false, nil // 外部客户端仍处于尚未可见的连接早期。
		case 4, 5:
			return true, nil // 外部客户端进入 WTS 过渡态并完成确认。
		default:
			return !released, nil
		}
	}
	if err := manager.StartProfile(profileID); err != nil {
		t.Fatalf("StartProfile() error = %v", err)
	}

	first.triggerDisconnect(&t125.DisconnectProviderUltimatumError{
		Reason: t125.DisconnectReasonUserRequested,
	})
	waitFor(t, func() bool {
		stateMu.Lock()
		defer stateMu.Unlock()
		return checks >= 5
	})
	if got := factory.count(); got != 1 {
		t.Fatalf("client factory count while external session is connecting = %d, want 1", got)
	}

	stateMu.Lock()
	released = true
	stateMu.Unlock()
	waitFor(t, func() bool {
		return factory.count() == 2 && sessionState(manager, profileID).State == SessionConnected
	})
}

func TestSessionManagerOtherConnectionErrorInfoDoesNotRaceTakeoverSession(t *testing.T) {
	first := newFakeSessionClient(nil)
	connectedAgain := newFakeSessionClient(nil)
	factory := &fakeClientFactory{queue: []*fakeSessionClient{first, connectedAgain}}
	manager, profileID := newTestManager(t, factory)
	manager.sessionArbitrationDelay = 10 * time.Millisecond
	manager.externalSessionConfirmDelay = 10 * time.Millisecond
	manager.externalSessionPollDelay = 20 * time.Millisecond

	var stateMu sync.Mutex
	checks := 0
	released := false
	manager.isUserSessionActive = func(Profile) (bool, error) {
		stateMu.Lock()
		defer stateMu.Unlock()
		checks++
		if checks == 1 {
			return false, nil
		}
		return !released, nil
	}
	if err := manager.StartProfile(profileID); err != nil {
		t.Fatalf("StartProfile() error = %v", err)
	}

	first.triggerDisconnect(&pdu.ErrorInfoError{Code: pdu.ERRINFO_DISCONNECTED_BY_OTHER_CONNECTION})
	waitFor(t, func() bool {
		stateMu.Lock()
		defer stateMu.Unlock()
		return checks >= 3
	})
	if got := factory.count(); got != 1 {
		t.Fatalf("client factory count during external takeover = %d, want 1", got)
	}

	stateMu.Lock()
	released = true
	stateMu.Unlock()
	waitFor(t, func() bool {
		return factory.count() == 2 && sessionState(manager, profileID).State == SessionConnected
	})
}

func TestWindowsUserSessionOccupiedIncludesConnectionTransitions(t *testing.T) {
	tests := []struct {
		state uint32
		want  bool
	}{
		{state: windows.WTSActive, want: true},
		{state: windows.WTSConnected, want: true},
		{state: windows.WTSConnectQuery, want: true},
		{state: windows.WTSShadow, want: true},
		{state: windows.WTSInit, want: true},
		{state: windows.WTSDisconnected, want: false},
		{state: windows.WTSIdle, want: false},
		{state: windows.WTSListen, want: false},
	}
	for _, test := range tests {
		if got := isWindowsUserSessionOccupied(test.state); got != test.want {
			t.Fatalf("state %d occupied = %v, want %v", test.state, got, test.want)
		}
	}
}

func TestReconnectDelayForDisconnectCause(t *testing.T) {
	manager := &SessionManager{
		reconnectDelay:          func(int) time.Duration { return 250 * time.Millisecond },
		sessionArbitrationDelay: 2 * time.Second,
	}
	userRequested := &t125.DisconnectProviderUltimatumError{Reason: t125.DisconnectReasonUserRequested}
	if got := manager.reconnectDelayForCause(userRequested, 1); got != 2*time.Second {
		t.Fatalf("user-requested first delay = %s, want 2s", got)
	}
	providerInitiated := &t125.DisconnectProviderUltimatumError{Reason: t125.DisconnectReasonProviderInitiated}
	if got := manager.reconnectDelayForCause(providerInitiated, 1); got != 250*time.Millisecond {
		t.Fatalf("provider-initiated first delay = %s, want 250ms", got)
	}
	if got := manager.reconnectDelayForCause(userRequested, 2); got != 250*time.Millisecond {
		t.Fatalf("user-requested retry delay = %s, want configured delay", got)
	}
	otherConnection := &pdu.ErrorInfoError{Code: pdu.ERRINFO_DISCONNECTED_BY_OTHER_CONNECTION}
	if got := manager.reconnectDelayForCause(otherConnection, 1); got != 2*time.Second {
		t.Fatalf("other-connection first delay = %s, want 2s", got)
	}
}

func TestDefaultReconnectDelayUsesFastFirstRetryAndCapsAtSixtySeconds(t *testing.T) {
	tests := []struct {
		attempt int
		want    time.Duration
	}{
		{attempt: 1, want: 250 * time.Millisecond},
		{attempt: 2, want: time.Second},
		{attempt: 3, want: 2 * time.Second},
		{attempt: 4, want: 4 * time.Second},
		{attempt: 30, want: 60 * time.Second},
		{attempt: 100, want: 60 * time.Second},
	}
	for _, test := range tests {
		if got := defaultReconnectDelay(test.attempt); got != test.want {
			t.Fatalf("attempt %d delay = %s, want %s", test.attempt, got, test.want)
		}
	}
}

func TestSessionManagerForwardsDesktopInputOnlyWhileConnected(t *testing.T) {
	client := newFakeSessionClient(nil)
	factory := &fakeClientFactory{queue: []*fakeSessionClient{client}}
	manager, profileID := newTestManager(t, factory)
	if err := manager.StartProfile(profileID); err != nil {
		t.Fatalf("StartProfile() error = %v", err)
	}
	desktop, err := manager.Desktop(profileID)
	if err != nil {
		t.Fatalf("Desktop() error = %v", err)
	}
	client.mu.Lock()
	attachedDesktop := client.desktop
	client.mu.Unlock()
	if attachedDesktop != desktop {
		t.Fatal("RDP client was not attached to the managed desktop hub")
	}
	status, ok := manager.Status(profileID)
	if !ok || status.State != SessionConnected {
		t.Fatalf("Status() = %+v, %v, want connected status", status, ok)
	}

	input := DesktopInput{Type: "mouseDown", Button: 0, X: 42, Y: 24}
	if err := manager.SendDesktopInput(profileID, input); err != nil {
		t.Fatalf("SendDesktopInput() error = %v", err)
	}
	inputs := client.receivedInputs()
	if len(inputs) != 1 || inputs[0] != input {
		t.Fatalf("received inputs = %+v, want %+v", inputs, input)
	}
	shortcut := DesktopInput{Type: "shortcut", Shortcut: desktopShortcutShowDesktop}
	if err := manager.SendDesktopInput(profileID, shortcut); err != nil {
		t.Fatalf("SendDesktopInput(shortcut) error = %v", err)
	}
	inputs = client.receivedInputs()
	if len(inputs) != 2 || inputs[1] != shortcut {
		t.Fatalf("received inputs = %+v, want shortcut %+v", inputs, shortcut)
	}
	invalidShortcut := DesktopInput{Type: "shortcut", Shortcut: "unknown"}
	if err := manager.SendDesktopInput(profileID, invalidShortcut); err == nil {
		t.Fatal("SendDesktopInput(unknown shortcut) error = nil")
	}
	if inputs = client.receivedInputs(); len(inputs) != 2 {
		t.Fatalf("unknown shortcut was forwarded: %+v", inputs)
	}

	if err := manager.StopProfile(profileID); err != nil {
		t.Fatalf("StopProfile() error = %v", err)
	}
	status, ok = manager.Status(profileID)
	if !ok || status.State != SessionStopped || status.Desired {
		t.Fatalf("Status() after stop = %+v, %v", status, ok)
	}
	if err := manager.SendDesktopInput(profileID, input); !errors.Is(err, ErrDesktopUnavailable) {
		t.Fatalf("SendDesktopInput() after stop error = %v, want ErrDesktopUnavailable", err)
	}
	if err := manager.SendDesktopInput(profileID, shortcut); !errors.Is(err, ErrDesktopUnavailable) {
		t.Fatalf("SendDesktopInput(shortcut) after stop error = %v, want ErrDesktopUnavailable", err)
	}
}

func TestDesktopShortcutKeyActions(t *testing.T) {
	tests := []struct {
		name     string
		shortcut string
		keys     []int
	}{
		{name: "alt tab", shortcut: desktopShortcutAltTab, keys: []int{scanCodeLeftAlt, scanCodeTab}},
		{name: "alt shift tab", shortcut: desktopShortcutAltShiftTab, keys: []int{scanCodeLeftAlt, scanCodeLeftShift, scanCodeTab}},
		{name: "alt f4", shortcut: desktopShortcutAltF4, keys: []int{scanCodeLeftAlt, scanCodeF4}},
		{name: "task manager", shortcut: desktopShortcutTaskManager, keys: []int{scanCodeLeftCtrl, scanCodeLeftShift, scanCodeEscape}},
		{name: "show desktop", shortcut: desktopShortcutShowDesktop, keys: []int{scanCodeLeftWindows, scanCodeD}},
		{name: "task view", shortcut: desktopShortcutTaskView, keys: []int{scanCodeLeftWindows, scanCodeTab}},
		{name: "start menu", shortcut: desktopShortcutStartMenu, keys: []int{scanCodeLeftWindows}},
		{name: "run dialog", shortcut: desktopShortcutRunDialog, keys: []int{scanCodeLeftWindows, scanCodeR}},
		{name: "file explorer", shortcut: desktopShortcutFileExplorer, keys: []int{scanCodeLeftWindows, scanCodeE}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actions, err := desktopShortcutKeyActions(test.shortcut)
			if err != nil {
				t.Fatalf("desktopShortcutKeyActions() error = %v", err)
			}
			want := buildShortcutKeyActions(test.keys...)
			if !reflect.DeepEqual(actions, want) {
				t.Fatalf("desktopShortcutKeyActions() = %+v, want %+v", actions, want)
			}
		})
	}
	if _, err := desktopShortcutKeyActions("unknown"); err == nil {
		t.Fatal("desktopShortcutKeyActions(unknown) error = nil")
	}
}

// TestReconnectPermanentFailure 验证协议与业务不可恢复错误立即熔断。
func TestReconnectPermanentFailure(t *testing.T) {
	for _, cause := range []error{
		ErrRDPMaxConnections, ErrRDPCredentialsRejected, ErrRDPConcurrentSessionsUnavailable,
		errors.New("exceeded the maximum number of connections"),
		&pdu.ErrorInfoError{Code: 0x00000007},
	} {
		t.Run(cause.Error(), func(t *testing.T) {
			first := newFakeSessionClient(nil)
			factory := &fakeClientFactory{queue: []*fakeSessionClient{first}}
			manager, id := newTestManager(t, factory)
			manager.disconnectedSessionFinder = func(Profile) ([]uint32, error) { return []uint32{42}, nil }
			if err := manager.StartProfile(id); err != nil {
				t.Fatal(err)
			}
			first.triggerDisconnect(cause)
			waitFor(t, func() bool { return sessionState(manager, id).CircuitOpen })
			status := sessionState(manager, id)
			class, _, action := classifyRDPError(cause)
			if factory.count() != 1 || status.Desired || status.Retryable || status.FailureClass != class || status.ActionRequired != action {
				t.Fatalf("不可恢复错误未立即熔断: %+v, clients=%d", status, factory.count())
			}
		})
	}
}

// TestReconnectLoginPermanentFailure 验证登录错误链及仅一次自动清理后的重试上限。
func TestReconnectLoginPermanentFailure(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprint(enabled), func(t *testing.T) {
			first := newFakeSessionClient(nil)
			limit := errors.New("maximum number of allowed connections")
			factory := &fakeClientFactory{queue: []*fakeSessionClient{first,
				newFakeSessionClient(func() error { return limit }),
				newFakeSessionClient(func() error { return errors.New("temporary network failure") }),
			}}
			manager, id := newTestManager(t, factory)
			profile, _ := manager.store.Get(id)
			profile.AutoLogoffDisconnectedOnLimit = enabled
			if err := manager.store.restore(profile); err != nil {
				t.Fatal(err)
			}
			manager.disconnectedSessionFinder = func(Profile) ([]uint32, error) { return []uint32{42}, nil }
			cleanups := 0
			manager.disconnectedSessionCleanup = func(Profile, time.Duration) error { cleanups++; return nil }
			if err := manager.StartProfile(id); err != nil {
				t.Fatal(err)
			}
			first.triggerDisconnect(errors.New("network lost"))
			waitFor(t, func() bool { return sessionState(manager, id).CircuitOpen })
			want := 2
			if enabled {
				want = 3
			}
			if factory.count() != want || cleanups != want-2 {
				t.Fatalf("clients=%d cleanups=%d", factory.count(), cleanups)
			}
			err := manager.login(newFakeSessionClient(func() error { return limit }), profile, "pw")
			if !errors.Is(err, limit) || !errors.Is(err, ErrRDPMaxConnections) {
				t.Fatalf("登录错误链丢失: %v", err)
			}
		})
	}
}

// TestExternalSessionWaitDeadline 验证活动会话和 WTS 查询失败都受仲裁总时限约束。
func TestExternalSessionWaitDeadline(t *testing.T) {
	for _, queryFails := range []bool{false, true} {
		t.Run(fmt.Sprint(queryFails), func(t *testing.T) {
			first := newFakeSessionClient(nil)
			factory := &fakeClientFactory{queue: []*fakeSessionClient{first}}
			manager, id := newTestManager(t, factory)
			manager.externalSessionWaitTimeout = 25 * time.Millisecond
			manager.externalSessionConfirmDelay = 2 * time.Millisecond
			manager.externalSessionPollDelay = time.Second
			manager.sessionArbitrationDelay = time.Millisecond
			if err := manager.StartProfile(id); err != nil {
				t.Fatal(err)
			}
			manager.isUserSessionActive = func(Profile) (bool, error) {
				if queryFails {
					return false, errors.New("WTS unavailable")
				}
				return true, nil
			}
			started := time.Now()
			first.triggerDisconnect(&pdu.ErrorInfoError{Code: pdu.ERRINFO_DISCONNECTED_BY_OTHER_CONNECTION})
			waitFor(t, func() bool { return sessionState(manager, id).CircuitOpen })
			status := sessionState(manager, id)
			if time.Since(started) > 250*time.Millisecond || status.FailureClass != "timeout" || status.Retryable || factory.count() != 1 {
				t.Fatalf("仲裁未按时熔断: %+v", status)
			}
		})
	}
}

// TestFlappingConnectionsKeepRetryBudget 验证闪断保留重试预算，最终无法无限重连。
func TestFlappingConnectionsKeepRetryBudget(t *testing.T) {
	clients := []*fakeSessionClient{newFakeSessionClient(nil), newFakeSessionClient(nil), newFakeSessionClient(nil)}
	factory := &fakeClientFactory{queue: clients}
	manager, id := newTestManager(t, factory)
	manager.maxReconnectAttempts = func() int { return 2 }
	manager.stableConnectionWindow = time.Second
	if err := manager.StartProfile(id); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		clients[i].triggerDisconnect(errors.New("network lost"))
		waitFor(t, func() bool { return factory.count() == i+2 && sessionState(manager, id).State == SessionConnected })
		if got := sessionState(manager, id).ReconnectAttempts; got != i+1 {
			t.Fatalf("闪断预算重置: got=%d want=%d", got, i+1)
		}
	}
	clients[2].triggerDisconnect(errors.New("network lost"))
	waitFor(t, func() bool { return sessionState(manager, id).CircuitOpen })
	if factory.count() != 3 {
		t.Fatalf("已耗尽预算仍重连: %d", factory.count())
	}
}

// TestStableConnectionResetsRetryBudget 验证持续稳定连接后才清零重试计数。
func TestStableConnectionResetsRetryBudget(t *testing.T) {
	first := newFakeSessionClient(nil)
	factory := &fakeClientFactory{queue: []*fakeSessionClient{first, newFakeSessionClient(nil)}}
	manager, id := newTestManager(t, factory)
	manager.stableConnectionWindow = 40 * time.Millisecond
	if err := manager.StartProfile(id); err != nil {
		t.Fatal(err)
	}
	first.triggerDisconnect(errors.New("network lost"))
	waitFor(t, func() bool { return sessionState(manager, id).State == SessionConnected && factory.count() == 2 })
	if sessionState(manager, id).ReconnectAttempts != 1 {
		t.Fatal("重连成功后过早清零")
	}
	waitFor(t, func() bool { return sessionState(manager, id).ReconnectAttempts == 0 })
}

// TestProfileCleanupOptionPersists 验证档案级自动清理授权默认关闭并能持久化。
func TestProfileCleanupOptionPersists(t *testing.T) {
	manager, id := newTestManager(t, &fakeClientFactory{})
	profile, err := manager.store.Get(id)
	if err != nil || profile.AutoLogoffDisconnectedOnLimit {
		t.Fatalf("清理授权默认状态错误: %+v %v", profile, err)
	}
	input := ProfileInput{Name: profile.Name, Username: profile.Username, AutoLogoffDisconnectedOnLimit: true}
	if _, err := manager.store.Update(id, input); err != nil {
		t.Fatal(err)
	}
	profile, err = manager.store.Get(id)
	if err != nil || !profile.AutoLogoffDisconnectedOnLimit {
		t.Fatalf("清理授权未持久化: %+v %v", profile, err)
	}
}
