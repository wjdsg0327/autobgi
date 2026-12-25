package OneRemote

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestIsLocalWindowsDomain(t *testing.T) {
	hostname, err := os.Hostname()
	if err != nil {
		t.Fatalf("os.Hostname() error = %v", err)
	}
	for _, domain := range []string{"", ".", "localhost", hostname} {
		if !isLocalWindowsDomain(domain) {
			t.Fatalf("isLocalWindowsDomain(%q) = false, want true", domain)
		}
	}
	if isLocalWindowsDomain("example.test") {
		t.Fatal("remote domain should not be treated as local")
	}
}

func TestInspectStartupFolderAt(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "zeta.lnk"), []byte("z"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Alpha.cmd"), []byte("a"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "DESKTOP.INI"), []byte("ignored"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "nested"), 0700); err != nil {
		t.Fatal(err)
	}

	status := inspectStartupFolderAt(dir)
	if status.Path != dir || !reflect.DeepEqual(status.Items, []string{"Alpha.cmd", "zeta.lnk"}) {
		t.Fatalf("inspectStartupFolderAt() = %+v", status)
	}
	missing := inspectStartupFolderAt(filepath.Join(dir, "missing"))
	if missing.Items == nil || len(missing.Items) != 0 {
		t.Fatalf("missing startup folder items = %#v, want empty slice", missing.Items)
	}
}

func TestSetWindowsUserMachineStartupDisabledRejectsProtectedAndRemoteAccounts(t *testing.T) {
	withIdentityProvider(t, &fakeIdentityProvider{
		protected: []ProtectedAccountSummary{{SID: "S-1-5-21-main", Username: "main"}},
		accounts: map[string]ProtectedAccountSummary{
			"main": {SID: "S-1-5-21-main", Username: "main"},
		},
	})
	if err := setWindowsUserMachineStartupDisabled("", "main", false); !errors.Is(err, ErrProtectedAccount) {
		t.Fatalf("protected account error = %v, want ErrProtectedAccount", err)
	}
	if err := setWindowsUserMachineStartupDisabled("example.test", "remote", true); !errors.Is(err, ErrProfileInvalid) {
		t.Fatalf("remote account error = %v, want ErrProfileInvalid", err)
	}
}

func TestApplyProfileSystemSettings(t *testing.T) {
	originalStartup := setWindowsUserMachineStartupFunc
	originalHidden := setWindowsUserHiddenFunc
	t.Cleanup(func() {
		setWindowsUserMachineStartupFunc = originalStartup
		setWindowsUserHiddenFunc = originalHidden
	})

	type call struct {
		kind    string
		account string
		value   bool
	}
	var calls []call
	startupErr := false
	setWindowsUserHiddenFunc = func(domain, username string, hidden bool) error {
		calls = append(calls, call{kind: "hidden", account: username, value: hidden})
		return nil
	}
	setWindowsUserMachineStartupFunc = func(domain, username string, disabled bool) error {
		calls = append(calls, call{kind: "startup", account: username, value: disabled})
		if startupErr {
			return errors.New("mock startup failure")
		}
		return nil
	}
	withIdentityProvider(t, &fakeIdentityProvider{accounts: map[string]ProtectedAccountSummary{
		"new-user": {SID: "S-1-5-21-new", Username: "new-user"},
	}})

	if err := applyCreatedProfileSystemSettings(Profile{Username: "new-user", HideFromLogin: true, DisableMachineStartup: true}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []call{{"hidden", "new-user", true}, {"startup", "new-user", true}}) {
		t.Fatalf("created calls = %#v", calls)
	}

	calls = nil
	startupErr = false
	if err := applyUpdatedProfileSystemSettings(
		Profile{Username: "new-user", DisableMachineStartup: false},
		Profile{Username: "new-user", DisableMachineStartup: true},
	); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []call{{"startup", "new-user", true}}) {
		t.Fatalf("startup enable calls = %#v", calls)
	}
	calls = nil
	if err := applyUpdatedProfileSystemSettings(
		Profile{Username: "new-user", DisableMachineStartup: true},
		Profile{Username: "new-user", DisableMachineStartup: false},
	); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []call{{"startup", "new-user", false}}) {
		t.Fatalf("startup disable calls = %#v", calls)
	}

	calls = nil
	startupErr = true
	if err := applyCreatedProfileSystemSettings(Profile{Username: "new-user", HideFromLogin: true, DisableMachineStartup: true}); err == nil {
		t.Fatal("created system setting failure was not returned")
	}
	if !reflect.DeepEqual(calls, []call{{"hidden", "new-user", true}, {"startup", "new-user", true}, {"hidden", "new-user", false}}) {
		t.Fatalf("created rollback calls = %#v", calls)
	}

	startupErr = false
	calls = nil
	if err := applyUpdatedProfileSystemSettings(
		Profile{Username: "old-user", HideFromLogin: true, DisableMachineStartup: true},
		Profile{Username: "new-user", HideFromLogin: true, DisableMachineStartup: true},
	); err != nil {
		t.Fatal(err)
	}
	want := []call{
		{"hidden", "new-user", true}, {"startup", "new-user", true},
		{"hidden", "old-user", false}, {"startup", "old-user", false},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("account replacement calls = %#v, want %#v", calls, want)
	}

	calls = nil
	startupErr = true
	if err := applyUpdatedProfileSystemSettings(
		Profile{Username: "old-user", HideFromLogin: true},
		Profile{Username: "new-user", HideFromLogin: true, DisableMachineStartup: true},
	); err == nil {
		t.Fatal("updated system setting failure was not returned")
	}
	if !reflect.DeepEqual(calls, []call{
		{"hidden", "new-user", true}, {"startup", "new-user", true}, {"hidden", "new-user", false},
	}) {
		t.Fatalf("updated rollback calls = %#v", calls)
	}
}
