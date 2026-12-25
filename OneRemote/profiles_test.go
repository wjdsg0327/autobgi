package OneRemote

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDPAPIRoundTrip(t *testing.T) {
	plaintext := "rdp-password-123!"
	ciphertext, err := protectPassword(plaintext)
	if err != nil {
		t.Fatalf("protectPassword() error = %v", err)
	}
	if ciphertext == "" || ciphertext == plaintext || strings.Contains(ciphertext, plaintext) {
		t.Fatalf("ciphertext did not hide plaintext")
	}
	decoded, err := unprotectPassword(ciphertext)
	if err != nil {
		t.Fatalf("unprotectPassword() error = %v", err)
	}
	if decoded != plaintext {
		t.Fatalf("round trip = %q, want %q", decoded, plaintext)
	}
}

func TestGetRDPProfileIdentityRequiresExactProfileID(t *testing.T) {
	originalStore := defaultProfileStore
	t.Cleanup(func() { defaultProfileStore = originalStore })
	store := NewProfileStore(filepath.Join(t.TempDir(), "profiles.json"))
	profile, err := store.Create(ProfileInput{Name: "Friendly Name", Username: "session-user", Password: "password"})
	if err != nil {
		t.Fatal(err)
	}
	defaultProfileStore = store
	withIdentityProvider(t, &fakeIdentityProvider{accounts: map[string]ProtectedAccountSummary{
		"session-user": {SID: "S-1-5-21-session", Username: "session-user"},
	}})

	identity, err := GetRDPProfileIdentity(profile.ID)
	if err != nil || identity.ID != profile.ID || identity.SID != "S-1-5-21-session" {
		t.Fatalf("identity = %#v, err = %v", identity, err)
	}
	for _, alias := range []string{"Friendly Name", "session-user"} {
		if _, err := GetRDPProfileIdentity(alias); !errors.Is(err, ErrProfileNotFound) {
			t.Fatalf("GetRDPProfileIdentity(%q) error = %v, want ErrProfileNotFound", alias, err)
		}
	}
}

func TestProfileStorePreservesPasswordAndMasksCiphertext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "one_remote_profiles.json")
	store := NewProfileStore(path)
	created, err := store.Create(ProfileInput{
		Name: "User A", Username: "rdp-a", Password: "secret-a", Width: 1280, Height: 720,
		HideFromLogin: true,
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if !created.HasPassword {
		t.Fatal("created profile should report a saved password")
	}
	if !created.HideFromLogin {
		t.Fatal("created profile should preserve the login-list visibility setting")
	}

	before, err := store.Get(created.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	updated, err := store.Update(created.ID, ProfileInput{
		Name: "User A renamed", Username: "rdp-a", Width: 1920, Height: 1080, AutoStart: true,
		HideFromLogin: true,
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	after, err := store.Get(created.ID)
	if err != nil {
		t.Fatalf("Get() after update error = %v", err)
	}
	if after.PasswordCiphertext != before.PasswordCiphertext {
		t.Fatal("blank update password should preserve the existing ciphertext")
	}
	password, err := store.Password(after)
	if err != nil || password != "secret-a" {
		t.Fatalf("Password() = %q, %v", password, err)
	}

	encoded, err := json.Marshal(updated)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	if strings.Contains(string(encoded), "passwordCiphertext") || strings.Contains(string(encoded), "secret-a") {
		t.Fatalf("profile view leaked a sensitive field: %s", encoded)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if strings.Contains(string(raw), "secret-a") {
		t.Fatal("profile file contains the plaintext password")
	}
	if !strings.Contains(string(raw), `"hideFromLogin": true`) {
		t.Fatal("profile file did not persist hideFromLogin")
	}
}

func TestProfileStorePersistsDisableMachineStartup(t *testing.T) {
	store := NewProfileStore(filepath.Join(t.TempDir(), "profiles.json"))
	defaultProfile, err := store.Create(ProfileInput{Name: "Default", Username: "default-user", Password: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	if defaultProfile.DisableMachineStartup {
		t.Fatal("DisableMachineStartup default should be false")
	}

	created, err := store.Create(ProfileInput{
		Name: "Startup", Username: "startup-user", Password: "pw", DisableMachineStartup: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	stored, err := store.Get(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !stored.DisableMachineStartup || !created.DisableMachineStartup {
		t.Fatalf("created DisableMachineStartup was not persisted: stored=%+v view=%+v", stored, created)
	}

	updated, err := store.Update(created.ID, ProfileInput{
		Name: "Startup", Username: "startup-user", Width: 1920, Height: 1080,
		DisableMachineStartup: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.DisableMachineStartup {
		t.Fatal("updated DisableMachineStartup should be false")
	}
	stored, err = store.Get(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.DisableMachineStartup {
		t.Fatal("updated DisableMachineStartup was not persisted")
	}
}

func TestProfileStoreReadsTransitionalVersionTwoAndRewritesCurrentVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "one_remote_profiles.json")
	data := `{
  "version": 2,
  "profiles": [{
    "id": "legacy-v2",
    "name": "Legacy V2",
    "username": "rdp-v2",
    "passwordCiphertext": "protected-value",
    "width": 1920,
    "height": 1080,
    "autoStart": true,
    "host": "192.0.2.10",
    "port": 3389,
    "targetType": "remote"
  }]
}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	store := NewProfileStore(path)
	profiles, err := store.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(profiles) != 1 || profiles[0].ID != "legacy-v2" || !profiles[0].HasPassword {
		t.Fatalf("List() = %+v, want migrated version 2 profile", profiles)
	}
	if _, err := store.Update("legacy-v2", ProfileInput{
		Name: "Legacy V2", Username: "rdp-v2", Width: 1920, Height: 1080, AutoStart: true,
	}); err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	var saved map[string]any
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if saved["version"] != float64(profileStoreVersion) {
		t.Fatalf("saved version = %v, want %d", saved["version"], profileStoreVersion)
	}
	if strings.Contains(string(raw), `"host"`) || strings.Contains(string(raw), `"targetType"`) {
		t.Fatalf("deprecated remote target fields were preserved: %s", raw)
	}
}

func TestProfileStoreRejectsNewProfileAbove4K(t *testing.T) {
	store := NewProfileStore(filepath.Join(t.TempDir(), "one_remote_profiles.json"))
	_, err := store.Create(ProfileInput{
		Name: "Too large", Username: "rdp-large", Password: "secret", Width: 4096, Height: 2160,
	})
	if !errors.Is(err, ErrProfileInvalid) {
		t.Fatalf("Create() error = %v, want ErrProfileInvalid", err)
	}
}

func TestProfileStoreValidationAndConflicts(t *testing.T) {
	store := NewProfileStore(filepath.Join(t.TempDir(), "profiles.json"))
	if _, err := store.Create(ProfileInput{}); !errors.Is(err, ErrProfileInvalid) {
		t.Fatalf("Create(empty) error = %v, want ErrProfileInvalid", err)
	}
	first, err := store.Create(ProfileInput{Name: "Primary", Username: "user", Password: "pw"})
	if err != nil {
		t.Fatalf("Create(first) error = %v", err)
	}
	if _, err := store.Create(ProfileInput{Name: "primary", Username: "other", Password: "pw"}); !errors.Is(err, ErrProfileConflict) {
		t.Fatalf("duplicate name error = %v, want ErrProfileConflict", err)
	}
	if _, err := store.Update("missing", ProfileInput{Name: "Primary", Username: "user"}); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("Update(missing) error = %v, want ErrProfileNotFound", err)
	}
	if _, err := store.Create(ProfileInput{
		Name: "Domain", Username: "domain-user", Domain: "example.test", Password: "pw", HideFromLogin: true,
	}); !errors.Is(err, ErrProfileInvalid) {
		t.Fatalf("Create(hidden domain account) error = %v, want ErrProfileInvalid", err)
	}
	if err := store.Delete(first.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := store.Get(first.ID); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("Get(deleted) error = %v, want ErrProfileNotFound", err)
	}
}
