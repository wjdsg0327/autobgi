package OneRemote

import (
	"errors"
	"testing"

	"auto-bgi/auth"
	"auto-bgi/config"
)

func TestLegacyLogFilePathUsesExternalStarter(t *testing.T) {
	originalConfig := config.Cfg.OneRemote
	originalStarter := externalUserStarter
	defer func() {
		config.Cfg.OneRemote = originalConfig
		externalUserStarter = originalStarter
	}()

	config.Cfg.OneRemote.Mode = ""
	config.Cfg.OneRemote.LogFilePath = `C:\legacy\1Remote.exe`
	calledWith := ""
	externalUserStarter = func(reference string) error {
		calledWith = reference
		return nil
	}
	if err := StartOneRemoteUser("legacy-profile"); err != nil {
		t.Fatalf("StartOneRemoteUser() error = %v", err)
	}
	if calledWith != "legacy-profile" {
		t.Fatalf("external starter called with %q", calledWith)
	}
}

func TestNewConfigurationDefaultsToEmbeddedMode(t *testing.T) {
	original := config.Cfg.OneRemote
	defer func() { config.Cfg.OneRemote = original }()
	config.Cfg.OneRemote.Mode = ""
	config.Cfg.OneRemote.LogFilePath = ""
	if got := EffectiveMode(); got != "embedded" {
		t.Fatalf("EffectiveMode() = %q, want embedded", got)
	}
}

func TestLegacyExternalLauncherIgnoresEmbeddedModeAndRDPFeatureSwitch(t *testing.T) {
	originalConfig := config.Cfg.OneRemote
	originalEnabled := auth.User.SysConfig.RDPEnabled
	originalStarter := externalUserStarter
	defer func() {
		config.Cfg.OneRemote = originalConfig
		auth.User.SysConfig.RDPEnabled = originalEnabled
		externalUserStarter = originalStarter
	}()

	config.Cfg.OneRemote.Mode = "embedded"
	auth.User.SysConfig.RDPEnabled = false
	called := false
	externalUserStarter = func(string) error {
		called = true
		return nil
	}

	if err := StartOneRemoteUser("profile"); err != nil {
		t.Fatalf("StartOneRemoteUser() error = %v", err)
	}
	if !called {
		t.Fatal("legacy external launcher was not called")
	}
}

func TestDisabledRDPFeatureStillBlocksEmbeddedProfile(t *testing.T) {
	originalEnabled := auth.User.SysConfig.RDPEnabled
	auth.User.SysConfig.RDPEnabled = false
	t.Cleanup(func() { auth.User.SysConfig.RDPEnabled = originalEnabled })

	if err := StartRDPProfile("profile"); !errors.Is(err, ErrRDPFeatureDisabled) {
		t.Fatalf("StartRDPProfile() error = %v, want ErrRDPFeatureDisabled", err)
	}
}
