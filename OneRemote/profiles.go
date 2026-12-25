package OneRemote

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	profileStoreVersion      = 5
	maxProfileSessionActions = 16
)

var (
	ErrProfileNotFound = errors.New("RDP 档案不存在")
	ErrProfileConflict = errors.New("RDP 档案名称或账户重复")
	ErrProfileInvalid  = errors.New("RDP 档案无效")
	ErrProfileBusy     = errors.New("档案正在连接，请先停止后再修改 Windows 账户、密码或分辨率")

	errSessionActionBindingRequired = errors.New("请通过预定程序接口验证管理员身份，以绑定预定程序或开启自动运行")
)

type Profile struct {
	ID                            string    `json:"id"`
	Name                          string    `json:"name"`
	Username                      string    `json:"username"`
	Domain                        string    `json:"domain,omitempty"`
	PasswordCiphertext            string    `json:"passwordCiphertext"`
	Width                         int       `json:"width"`
	Height                        int       `json:"height"`
	AutoStart                     bool      `json:"autoStart"`
	HideFromLogin                 bool      `json:"hideFromLogin"`
	DisableMachineStartup         bool      `json:"disableMachineStartup"`
	SessionActionIDs              []string  `json:"sessionActionIds,omitempty"`
	AutoRunSessionActions         bool      `json:"autoRunSessionActions,omitempty"`
	AutoLogoffDisconnectedOnLimit bool      `json:"autoLogoffDisconnectedOnLimit"`
	CreatedAt                     time.Time `json:"createdAt"`
	UpdatedAt                     time.Time `json:"updatedAt"`
}

type ProfileInput struct {
	Name                          string   `json:"name"`
	Username                      string   `json:"username"`
	Domain                        string   `json:"domain"`
	Password                      string   `json:"password"`
	Width                         int      `json:"width"`
	Height                        int      `json:"height"`
	AutoStart                     bool     `json:"autoStart"`
	HideFromLogin                 bool     `json:"hideFromLogin"`
	DisableMachineStartup         bool     `json:"disableMachineStartup"`
	SessionActionIDs              []string `json:"sessionActionIds"`
	AutoRunSessionActions         bool     `json:"autoRunSessionActions"`
	AutoLogoffDisconnectedOnLimit bool     `json:"autoLogoffDisconnectedOnLimit"`
}

type ProfileView struct {
	ID                            string    `json:"id"`
	Name                          string    `json:"name"`
	Username                      string    `json:"username"`
	Domain                        string    `json:"domain,omitempty"`
	Width                         int       `json:"width"`
	Height                        int       `json:"height"`
	AutoStart                     bool      `json:"autoStart"`
	HideFromLogin                 bool      `json:"hideFromLogin"`
	DisableMachineStartup         bool      `json:"disableMachineStartup"`
	SessionActionIDs              []string  `json:"sessionActionIds"`
	AutoRunSessionActions         bool      `json:"autoRunSessionActions,omitempty"`
	AutoLogoffDisconnectedOnLimit bool      `json:"autoLogoffDisconnectedOnLimit"`
	HasPassword                   bool      `json:"hasPassword"`
	CreatedAt                     time.Time `json:"createdAt"`
	UpdatedAt                     time.Time `json:"updatedAt"`
}

// ProfileIdentityView is the password-free Windows identity used by local
// subsystems that must bind work to an exact account rather than a username.
type ProfileIdentityView struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Username         string   `json:"username"`
	Domain           string   `json:"domain,omitempty"`
	SID              string   `json:"sid"`
	SessionActionIDs []string `json:"-"`
}

type profileFile struct {
	Version  int       `json:"version"`
	Profiles []Profile `json:"profiles"`
}

type ProfileStore struct {
	mu   sync.RWMutex
	path string
}

func NewProfileStore(path string) *ProfileStore {
	return &ProfileStore{path: path}
}

func (s *ProfileStore) List() ([]ProfileView, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	profiles, err := s.loadLocked()
	if err != nil {
		return nil, err
	}
	views := make([]ProfileView, 0, len(profiles))
	for _, profile := range profiles {
		views = append(views, profile.View())
	}
	sort.Slice(views, func(i, j int) bool {
		return strings.ToLower(views[i].Name) < strings.ToLower(views[j].Name)
	})
	return views, nil
}

func (s *ProfileStore) Get(id string) (Profile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.getLocked(id)
}

func (s *ProfileStore) Resolve(reference string) (Profile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	reference = strings.TrimSpace(reference)
	profiles, err := s.loadLocked()
	if err != nil {
		return Profile{}, err
	}
	for _, profile := range profiles {
		if profile.ID == reference || strings.EqualFold(profile.Name, reference) || strings.EqualFold(profile.Username, reference) {
			return profile, nil
		}
	}
	return Profile{}, ErrProfileNotFound
}

// GetRDPProfileIdentity reads a stored profile by exact ID and resolves its Windows
// SID without exposing or decrypting its DPAPI-protected password.
func GetRDPProfileIdentity(id string) (ProfileIdentityView, error) {
	profile, err := defaultProfileStore.Get(strings.TrimSpace(id))
	if err != nil {
		return ProfileIdentityView{}, err
	}
	identity, err := defaultIdentityProvider.AccountIdentity(profile.Domain, profile.Username)
	if err != nil {
		return ProfileIdentityView{}, fmt.Errorf("resolve RDP profile identity: %w", err)
	}
	return ProfileIdentityView{
		ID: profile.ID, Name: profile.Name, Username: identity.Username,
		Domain: identity.Domain, SID: identity.SID, SessionActionIDs: append([]string{}, profile.SessionActionIDs...),
	}, nil
}

func (s *ProfileStore) Create(input ProfileInput) (ProfileView, error) {
	return s.create(input, nil)
}

func (s *ProfileStore) create(input ProfileInput, applyVisibility func(Profile) error) (ProfileView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	input, err := normalizeProfileInput(input)
	if err != nil {
		return ProfileView{}, err
	}
	if err := validateProfileInput(input, true, false); err != nil {
		return ProfileView{}, err
	}
	profiles, err := s.loadLocked()
	if err != nil {
		return ProfileView{}, err
	}
	if profileConflicts(profiles, "", input) {
		return ProfileView{}, ErrProfileConflict
	}
	ciphertext, err := protectPassword(input.Password)
	if err != nil {
		return ProfileView{}, err
	}
	now := time.Now()
	profile := Profile{
		ID: uuid.NewString(), Name: input.Name, Username: input.Username, Domain: input.Domain,
		PasswordCiphertext: ciphertext, Width: input.Width, Height: input.Height, AutoStart: input.AutoStart,
		HideFromLogin:                 input.HideFromLogin,
		DisableMachineStartup:         input.DisableMachineStartup,
		SessionActionIDs:              input.SessionActionIDs,
		AutoRunSessionActions:         input.AutoRunSessionActions,
		AutoLogoffDisconnectedOnLimit: input.AutoLogoffDisconnectedOnLimit,
		CreatedAt:                     now, UpdatedAt: now,
	}
	profiles = append(profiles, profile)
	if err := s.saveLocked(profiles); err != nil {
		return ProfileView{}, err
	}
	if applyVisibility != nil {
		if err := applyVisibility(profile); err != nil {
			return ProfileView{}, errors.Join(err, s.saveLocked(profiles[:len(profiles)-1]))
		}
	}
	return profile.View(), nil
}

func (s *ProfileStore) Update(id string, input ProfileInput) (ProfileView, error) {
	return s.update(id, input, nil)
}

func (s *ProfileStore) update(id string, input ProfileInput, applyVisibility func(Profile, Profile) error) (ProfileView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	profiles, err := s.loadLocked()
	if err != nil {
		return ProfileView{}, err
	}
	found := false
	var previous Profile
	for _, profile := range profiles {
		if profile.ID == id {
			found = true
			previous = profile
			break
		}
	}
	if !found {
		return ProfileView{}, ErrProfileNotFound
	}
	input, err = normalizeProfileInput(input)
	if err != nil {
		return ProfileView{}, err
	}
	if input.SessionActionIDs == nil && sameProfileAccount(previous, input) {
		if input.AutoRunSessionActions && !previous.AutoRunSessionActions {
			return ProfileView{}, errSessionActionBindingRequired
		}
		input.SessionActionIDs = previous.SessionActionIDs
	}
	allowLegacyResolution := (previous.Width > maxDesktopWidth || previous.Height > maxDesktopHeight) &&
		input.Width <= previous.Width && input.Height <= previous.Height
	if err := validateProfileInput(input, false, allowLegacyResolution); err != nil {
		return ProfileView{}, err
	}
	if profileConflicts(profiles, id, input) {
		return ProfileView{}, ErrProfileConflict
	}
	for i := range profiles {
		if profiles[i].ID != id {
			continue
		}
		profiles[i].Name = input.Name
		profiles[i].Username = input.Username
		profiles[i].Domain = input.Domain
		profiles[i].Width = input.Width
		profiles[i].Height = input.Height
		profiles[i].AutoStart = input.AutoStart
		profiles[i].HideFromLogin = input.HideFromLogin
		profiles[i].DisableMachineStartup = input.DisableMachineStartup
		profiles[i].SessionActionIDs = input.SessionActionIDs
		profiles[i].AutoRunSessionActions = input.AutoRunSessionActions
		profiles[i].AutoLogoffDisconnectedOnLimit = input.AutoLogoffDisconnectedOnLimit
		profiles[i].UpdatedAt = time.Now()
		if input.Password != "" {
			ciphertext, err := protectPassword(input.Password)
			if err != nil {
				return ProfileView{}, err
			}
			profiles[i].PasswordCiphertext = ciphertext
		}
		if err := s.saveLocked(profiles); err != nil {
			return ProfileView{}, err
		}
		if applyVisibility != nil {
			if err := applyVisibility(previous, profiles[i]); err != nil {
				profiles[i] = previous
				return ProfileView{}, errors.Join(err, s.saveLocked(profiles))
			}
		}
		return profiles[i].View(), nil
	}
	return ProfileView{}, ErrProfileNotFound
}

func (s *ProfileStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	profiles, err := s.loadLocked()
	if err != nil {
		return err
	}
	for i := range profiles {
		if profiles[i].ID == id {
			profiles = append(profiles[:i], profiles[i+1:]...)
			return s.saveLocked(profiles)
		}
	}
	return ErrProfileNotFound
}

func (s *ProfileStore) Password(profile Profile) (string, error) {
	return unprotectPassword(profile.PasswordCiphertext)
}

func (p Profile) View() ProfileView {
	return ProfileView{
		ID: p.ID, Name: p.Name, Username: p.Username, Domain: p.Domain,
		Width: p.Width, Height: p.Height, AutoStart: p.AutoStart,
		HideFromLogin:                 p.HideFromLogin,
		DisableMachineStartup:         p.DisableMachineStartup,
		SessionActionIDs:              append([]string{}, p.SessionActionIDs...),
		AutoRunSessionActions:         p.AutoRunSessionActions,
		AutoLogoffDisconnectedOnLimit: p.AutoLogoffDisconnectedOnLimit,
		HasPassword:                   p.PasswordCiphertext != "", CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

func (s *ProfileStore) restore(profile Profile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	profiles, err := s.loadLocked()
	if err != nil {
		return err
	}
	for i := range profiles {
		if profiles[i].ID == profile.ID {
			profiles[i] = profile
			return s.saveLocked(profiles)
		}
	}
	return ErrProfileNotFound
}

func normalizeProfileInput(input ProfileInput) (ProfileInput, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Username = strings.TrimSpace(input.Username)
	input.Domain = strings.TrimSpace(input.Domain)
	if input.Width == 0 {
		input.Width = 1920
	}
	if input.Height == 0 {
		input.Height = 1080
	}
	ids, err := NormalizeSessionActionIDs(input.SessionActionIDs)
	input.SessionActionIDs = ids
	return input, err
}

func NormalizeSessionActionIDs(ids []string) ([]string, error) {
	if ids == nil {
		return nil, nil
	}
	normalized := make([]string, 0, min(len(ids), maxProfileSessionActions))
	seen := make(map[uuid.UUID]struct{}, cap(normalized))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		parsed, err := uuid.Parse(id)
		if err != nil || parsed == uuid.Nil || len(id) != 36 {
			return nil, fmt.Errorf("%w: 预定程序 ID 必须是有效的模板 UUID", ErrProfileInvalid)
		}
		if _, exists := seen[parsed]; exists {
			continue
		}
		if len(normalized) >= maxProfileSessionActions {
			return nil, fmt.Errorf("%w: 每个档案最多绑定 %d 个预定程序", ErrProfileInvalid, maxProfileSessionActions)
		}
		seen[parsed] = struct{}{}
		normalized = append(normalized, parsed.String())
	}
	return normalized, nil
}

func sameProfileAccount(profile Profile, input ProfileInput) bool {
	return strings.EqualFold(strings.TrimSpace(profile.Username), input.Username) &&
		(strings.EqualFold(strings.TrimSpace(profile.Domain), input.Domain) ||
			isLocalWindowsDomain(profile.Domain) && isLocalWindowsDomain(input.Domain))
}

func validateProfileInput(input ProfileInput, creating, allowLegacyResolution bool) error {
	if input.Name == "" {
		return fmt.Errorf("%w: 档案名称不能为空", ErrProfileInvalid)
	}
	if input.Username == "" {
		return fmt.Errorf("%w: Windows 用户名不能为空", ErrProfileInvalid)
	}
	if creating && input.Password == "" {
		return fmt.Errorf("%w: Windows 密码不能为空", ErrProfileInvalid)
	}
	if input.HideFromLogin && !isLocalWindowsDomain(input.Domain) {
		return fmt.Errorf("%w: 只能隐藏本机 Windows 账户", ErrProfileInvalid)
	}
	if input.Width < 320 || input.Height < 200 ||
		(!allowLegacyResolution && (input.Width > maxDesktopWidth || input.Height > maxDesktopHeight)) ||
		input.Width > 8192 || input.Height > 4320 {
		return fmt.Errorf("%w: 分辨率超出允许范围", ErrProfileInvalid)
	}
	if input.AutoRunSessionActions && len(input.SessionActionIDs) == 0 {
		return fmt.Errorf("%w: 请先绑定需要自动运行的预定程序", ErrProfileInvalid)
	}
	return nil
}

func profileConflicts(profiles []Profile, currentID string, input ProfileInput) bool {
	for _, profile := range profiles {
		if profile.ID == currentID {
			continue
		}
		if strings.EqualFold(profile.Name, input.Name) ||
			(strings.EqualFold(profile.Username, input.Username) && strings.EqualFold(profile.Domain, input.Domain)) {
			return true
		}
	}
	return false
}

func (s *ProfileStore) getLocked(id string) (Profile, error) {
	profiles, err := s.loadLocked()
	if err != nil {
		return Profile{}, err
	}
	for _, profile := range profiles {
		if profile.ID == id {
			return profile, nil
		}
	}
	return Profile{}, ErrProfileNotFound
}

func (s *ProfileStore) loadLocked() ([]Profile, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return []Profile{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取 RDP 档案失败: %w", err)
	}
	var file profileFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("解析 RDP 档案失败: %w", err)
	}
	// Transitional builds wrote version 2 with remote-target fields, and version
	// <= 4 wrote a launchPlan/bgiShortcut object. Both are intentionally ignored:
	// embedded RDP is loopback-only, and launchPlan/bgiShortcut no longer exist.
	if file.Version < 0 || file.Version > profileStoreVersion {
		return nil, fmt.Errorf("不支持的 RDP 档案版本: %d", file.Version)
	}
	if file.Profiles == nil {
		file.Profiles = []Profile{}
	}
	return file.Profiles, nil
}

func (s *ProfileStore) saveLocked(profiles []Profile) error {
	file := profileFile{Version: profileStoreVersion, Profiles: profiles}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 RDP 档案失败: %w", err)
	}
	dir := filepath.Dir(s.path)
	if dir != "." {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return fmt.Errorf("创建 RDP 档案目录失败: %w", err)
		}
	}
	temporary, err := os.CreateTemp(dir, ".one_remote_profiles-*.tmp")
	if err != nil {
		return fmt.Errorf("创建 RDP 档案临时文件失败: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0600); err != nil {
		temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return fmt.Errorf("写入 RDP 档案失败: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return fmt.Errorf("同步 RDP 档案失败: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, s.path); err != nil {
		return fmt.Errorf("替换 RDP 档案失败: %w", err)
	}
	return nil
}
