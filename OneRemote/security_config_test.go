package OneRemote

import (
	"testing"

	"auto-bgi/config"
)

func TestValidateOneRemoteConfigAppliesSecureDefaults(t *testing.T) {
	got, err := ValidateOneRemoteConfig(config.OneRemote{})
	if err != nil {
		t.Fatalf("ValidateOneRemoteConfig() error = %v", err)
	}
	if got.Mode != "embedded" || got.LocalPort != 3389 || got.MaxActiveSessions != 8 ||
		got.MaxDesktopMemoryMB != 512 || got.MaxReconnectAttempts != 3 {
		t.Fatalf("defaults = %+v", got)
	}
	if got.AllowedRemoteAddresses == nil || len(got.AllowedRemoteAddresses) != 0 {
		t.Fatalf("allowlist = %#v, want empty non-nil slice", got.AllowedRemoteAddresses)
	}
}

func TestValidateOneRemoteConfigIgnoresRemovedSecuritySettings(t *testing.T) {
	got, err := ValidateOneRemoteConfig(config.OneRemote{
		Mode: "embedded", LocalPort: 3390,
		AllowedRemoteAddresses: []string{"0.0.0.0/0", "::1"},
		MaxActiveSessions:      1, MaxDesktopMemoryMB: 64, MaxReconnectAttempts: 1,
	})
	if err != nil {
		t.Fatalf("ValidateOneRemoteConfig() error = %v", err)
	}
	if got.LocalPort != embeddedRDPPort || len(got.AllowedRemoteAddresses) != 0 ||
		got.MaxActiveSessions != embeddedMaxActiveSessions ||
		got.MaxDesktopMemoryMB != embeddedMaxDesktopMemoryMB ||
		got.MaxReconnectAttempts != embeddedMaxReconnectAttempts {
		t.Fatalf("removed settings were not replaced by fixed defaults: %+v", got)
	}
}
