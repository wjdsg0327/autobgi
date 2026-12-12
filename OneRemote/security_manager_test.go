package OneRemote

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/nakagami/grdp/protocol/pdu"
)

func TestSessionManagerRejectsNinthActiveSession(t *testing.T) {
	store := NewProfileStore(filepath.Join(t.TempDir(), "profiles.json"))
	factory := &fakeClientFactory{}
	manager := NewSessionManager(store, func() int { return 3389 }, factory.create)
	manager.maxActiveSessions = func() int { return 8 }
	manager.maxDesktopBytes = func() uint64 { return 1024 * 1024 * 1024 }
	t.Cleanup(manager.Shutdown)

	profileIDs := make([]string, 0, 9)
	for index := 0; index < 9; index++ {
		profile, err := store.Create(ProfileInput{
			Name: fmt.Sprintf("User %d", index), Username: fmt.Sprintf("rdp-%d", index), Password: "pw",
			Width: 320, Height: 200,
		})
		if err != nil {
			t.Fatalf("Create(%d) error = %v", index, err)
		}
		profileIDs = append(profileIDs, profile.ID)
	}
	for _, profileID := range profileIDs[:8] {
		if err := manager.StartProfile(profileID); err != nil {
			t.Fatalf("StartProfile(%s) error = %v", profileID, err)
		}
	}
	if err := manager.StartProfile(profileIDs[8]); !errors.Is(err, ErrRDPResourceLimit) {
		t.Fatalf("ninth StartProfile() error = %v, want ErrRDPResourceLimit", err)
	}
	resources := manager.ResourceStatus()
	if resources.ActiveSessions != 8 {
		t.Fatalf("active sessions = %d, want 8", resources.ActiveSessions)
	}
}

func TestSessionManagerEightConfirmedLogoffsDoNotCreateReplacementClients(t *testing.T) {
	store := NewProfileStore(filepath.Join(t.TempDir(), "profiles.json"))
	clients := make([]*fakeSessionClient, 8)
	for index := range clients {
		clients[index] = newFakeSessionClient(nil)
	}
	factory := &fakeClientFactory{queue: clients}
	manager := NewSessionManager(store, func() int { return 3389 }, factory.create)
	manager.reconnectDelay = func(int) time.Duration { return time.Millisecond }
	manager.maxDesktopBytes = func() uint64 { return 1024 * 1024 * 1024 }
	t.Cleanup(manager.Shutdown)

	profileIDs := make([]string, 0, len(clients))
	for index := range clients {
		profile, err := store.Create(ProfileInput{
			Name: fmt.Sprintf("User %d", index), Username: fmt.Sprintf("rdp-%d", index), Password: "pw",
			Width: 320, Height: 200,
		})
		if err != nil {
			t.Fatalf("Create(%d) error = %v", index, err)
		}
		profileIDs = append(profileIDs, profile.ID)
		if err := manager.StartProfile(profile.ID); err != nil {
			t.Fatalf("StartProfile(%d) error = %v", index, err)
		}
	}

	for _, client := range clients {
		client.triggerDisconnect(&pdu.ErrorInfoError{Code: pdu.ERRINFO_LOGOFF_BY_USER})
	}
	waitFor(t, func() bool {
		for _, profileID := range profileIDs {
			status := sessionState(manager, profileID)
			if status.State != SessionStopped || status.Desired {
				return false
			}
		}
		return true
	})

	if got := factory.count(); got != len(clients) {
		t.Fatalf("client factory count after eight logoffs = %d, want %d", got, len(clients))
	}
	resources := manager.ResourceStatus()
	if resources.ActiveSessions != 0 || resources.ReservedBytes != 0 {
		t.Fatalf("resources after eight logoffs = %+v", resources)
	}
}

func TestSessionManagerEnforcesDesktopMemoryBudget(t *testing.T) {
	store := NewProfileStore(filepath.Join(t.TempDir(), "profiles.json"))
	factory := &fakeClientFactory{}
	manager := NewSessionManager(store, func() int { return 3389 }, factory.create)
	manager.maxDesktopBytes = func() uint64 { return 16 * 1024 * 1024 }
	t.Cleanup(manager.Shutdown)

	first, _ := store.Create(ProfileInput{Name: "First", Username: "first", Password: "pw", Width: 1920, Height: 1080})
	second, _ := store.Create(ProfileInput{Name: "Second", Username: "second", Password: "pw", Width: 1920, Height: 1080})
	if err := manager.StartProfile(first.ID); err != nil {
		t.Fatalf("first StartProfile() error = %v", err)
	}
	if err := manager.StartProfile(second.ID); !errors.Is(err, ErrRDPResourceLimit) {
		t.Fatalf("second StartProfile() error = %v, want ErrRDPResourceLimit", err)
	}
}

func TestSessionManagerStopReleasesDesktopAndReservation(t *testing.T) {
	factory := &fakeClientFactory{}
	manager, profileID := newTestManager(t, factory)
	if err := manager.StartProfile(profileID); err != nil {
		t.Fatalf("StartProfile() error = %v", err)
	}
	desktop, err := manager.Desktop(profileID)
	if err != nil {
		t.Fatalf("Desktop() error = %v", err)
	}
	if err := manager.StopProfile(profileID); err != nil {
		t.Fatalf("StopProfile() error = %v", err)
	}
	if width, height := desktop.Dimensions(); width != 0 || height != 0 {
		t.Fatalf("closed desktop dimensions = %dx%d, want 0x0", width, height)
	}
	resources := manager.ResourceStatus()
	if resources.ActiveSessions != 0 || resources.ReservedBytes != 0 {
		t.Fatalf("resources after stop = %+v", resources)
	}
}

func TestTerminalCredentialFailureDoesNotCreateClientOrReconnect(t *testing.T) {
	factory := &fakeClientFactory{}
	manager, profileID := newTestManager(t, factory)
	checks := 0
	manager.credentialValidator = func(Profile, string) error {
		checks++
		return ErrRDPCredentialsRejected
	}
	if err := manager.StartProfile(profileID); !errors.Is(err, ErrRDPCredentialsRejected) {
		t.Fatalf("StartProfile() error = %v, want ErrRDPCredentialsRejected", err)
	}
	time.Sleep(10 * time.Millisecond)
	if checks != 1 {
		t.Fatalf("credential checks = %d, want 1", checks)
	}
	if factory.count() != 0 {
		t.Fatalf("client factory count = %d, want 0", factory.count())
	}
	status := sessionState(manager, profileID)
	if status.Desired || status.State != SessionFailed {
		t.Fatalf("status = %+v, want terminal failure", status)
	}
}

func TestReconnectCircuitBreakerStopsAfterConfiguredAttempts(t *testing.T) {
	initial := newFakeSessionClient(nil)
	factory := &fakeClientFactory{queue: []*fakeSessionClient{
		initial,
		newFakeSessionClient(func() error { return errors.New("network 1") }),
		newFakeSessionClient(func() error { return errors.New("network 2") }),
		newFakeSessionClient(func() error { return errors.New("network 3") }),
	}}
	manager, profileID := newTestManager(t, factory)
	manager.maxReconnectAttempts = func() int { return 3 }
	checks := 0
	manager.credentialValidator = func(Profile, string) error {
		checks++
		return nil
	}
	if err := manager.StartProfile(profileID); err != nil {
		t.Fatalf("StartProfile() error = %v", err)
	}
	initial.triggerDisconnect(errors.New("network lost"))
	waitFor(t, func() bool {
		status := sessionState(manager, profileID)
		return status.State == SessionFailed && status.CircuitOpen
	})
	if factory.count() != 4 {
		t.Fatalf("client factory count = %d, want initial + 3 reconnects", factory.count())
	}
	if checks != 2 {
		t.Fatalf("credential checks = %d, want once for initial generation and once for reconnect generation", checks)
	}
	status := sessionState(manager, profileID)
	if status.Desired || status.ReconnectAttempts != 3 || status.ReservedBytes != 0 {
		t.Fatalf("circuit status = %+v", status)
	}
}

func TestLegacyOversizedProfileCanBeViewedButCannotStart(t *testing.T) {
	store := NewProfileStore(filepath.Join(t.TempDir(), "profiles.json"))
	view, err := store.Create(ProfileInput{Name: "Legacy", Username: "legacy", Password: "pw"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	profile, _ := store.Get(view.ID)
	profile.Width = 4096
	profile.Height = 2160
	if err := store.restore(profile); err != nil {
		t.Fatalf("restore() error = %v", err)
	}
	if _, err := store.List(); err != nil {
		t.Fatalf("List() error = %v", err)
	}
	manager := NewSessionManager(store, func() int { return 3389 }, (&fakeClientFactory{}).create)
	if err := manager.StartProfile(profile.ID); !errors.Is(err, ErrRDPResourceLimit) {
		t.Fatalf("StartProfile() error = %v, want ErrRDPResourceLimit", err)
	}
}

func TestDesktopReservationRejectsOverflowSizedInput(t *testing.T) {
	maximumInt := int(^uint(0) >> 1)
	if _, err := desktopReservationBytes(maximumInt, maximumInt); !errors.Is(err, ErrRDPResourceLimit) {
		t.Fatalf("desktopReservationBytes() error = %v, want ErrRDPResourceLimit", err)
	}
}
