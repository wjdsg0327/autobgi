package MysSignIn

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"auto-bgi/Mihoyo"
	"auto-bgi/genshin/mysaccount"
	"auto-bgi/models"
	"time"

	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

// defaultCaptchaEndpoint 通过编译期 -ldflags -X 注入，未注入时在 init() 中回退读取环境变量。
var defaultCaptchaEndpoint = ""

func init() {
	defaultCaptchaEndpoint = strings.TrimSpace(defaultCaptchaEndpoint)
	if defaultCaptchaEndpoint == "" {
		defaultCaptchaEndpoint = strings.TrimSpace(os.Getenv("ABGI_CAPTCHA_ENDPOINT"))
	}
}

const cleanAccountTemplate = `enable: true
version: 15
push: ''
abgi:
  id: ''
  name: ''
  morale_enabled: true
account:
  cookie: ''
  stuid: ''
  stoken: ''
  CAPTCHA_ENDPOINT: ''
  mid: ''
device:
  name: Xiaomi MI 6
  model: Mi 6
  id: ''
  fp: ''
mihoyobbs:
  enable: true
  checkin: true
  checkin_list: [5, 2]
  read: true
  like: true
  cancel_like: true
  share: true
games:
  cn:
    enable: true
    useragent: Mozilla/5.0 (Linux; Android 12; Unspecified Device) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/103.0.5060.129 Mobile Safari/537.36
    retries: 3
    genshin: {checkin: true, black_list: []}
    honkai2: {checkin: false, black_list: []}
    honkai3rd: {checkin: false, black_list: []}
    tears_of_themis: {checkin: false, black_list: []}
    honkai_sr: {checkin: false, black_list: []}
    zzz: {checkin: false, black_list: []}
  os:
    enable: false
    cookie: ''
    lang: zh-cn
    genshin: {checkin: false, black_list: []}
    honkai3rd: {checkin: false, black_list: []}
    tears_of_themis: {checkin: false, black_list: []}
    honkai_sr: {checkin: false, black_list: []}
    zzz: {checkin: false, black_list: []}
cloud_games:
  cn:
    enable: false
    genshin: {enable: false, token: ''}
    zzz: {enable: false, token: ''}
  os:
    lang: zh-cn
    enable: false
    genshin: {enable: false, token: ''}
competition:
  enable: false
  genius_invokation:
    enable: false
    account: []
    checkin: false
    weekly: false
web_activity:
  enable: false
  activities: []
`

// HoYoLAB 凭据仅由 Go 服务消费。顶层关闭旧签到工具，ABGI 的批量参与开关存于自身元数据。
const hoYoLABAccountTemplate = `enable: false
version: 15
`

var accountIDPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

type accountRecord struct {
	Account
	UID        string
	Cookie     string
	SToken     string
	MID        string
	ConfigPath string
}

// roleCacheFile 保存指定账户最近一次成功读取的原神角色列表。
type roleCacheFile struct {
	AccountID string            `json:"accountId"`
	Roles     []mysaccount.Role `json:"roles"`
	UpdatedAt time.Time         `json:"updatedAt"`
}

func resolveToolDirectory() (string, error) {
	candidates := []string{"MihoyoBBSTools"}
	if executable, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(executable), "MihoyoBBSTools"))
	}
	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err == nil && info.IsDir() {
			absolute, absErr := filepath.Abs(candidate)
			if absErr != nil {
				return "", fmt.Errorf("解析米游社工具目录失败: %w", absErr)
			}
			return absolute, nil
		}
	}
	// 工具目录缺失时仍创建兼容配置根目录，让账户管理、角色缓存和摩拉页面继续可用。
	absolute, err := filepath.Abs("MihoyoBBSTools")
	if err != nil {
		return "", fmt.Errorf("解析米游社账户目录失败: %w", err)
	}
	return absolute, nil
}

func randomID() (string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

func maskIdentity(value string) string {
	value = strings.TrimSpace(value)
	if len(value) <= 4 {
		return strings.Repeat("*", len(value))
	}
	return strings.Repeat("*", len(value)-4) + value[len(value)-4:]
}

func credentialStatus(cookie, stoken string) string {
	switch {
	case strings.TrimSpace(cookie) == "CookieError":
		return "cookie_error"
	case strings.TrimSpace(stoken) == "StokenError":
		return "stoken_error"
	case strings.TrimSpace(cookie) == "" || strings.TrimSpace(stoken) == "":
		return "incomplete"
	default:
		return "ready"
	}
}

func parseDocument(raw []byte) (*yaml.Node, *yaml.Node, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return nil, nil, err
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil, nil, errors.New("账号配置根节点不是对象")
	}
	return &root, root.Content[0], nil
}

func mapValue(mapping *yaml.Node, key string) *yaml.Node {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return nil
	}
	for index := 0; index+1 < len(mapping.Content); index += 2 {
		if mapping.Content[index].Value == key {
			return mapping.Content[index+1]
		}
	}
	return nil
}

func ensureMap(mapping *yaml.Node, key string) *yaml.Node {
	if value := mapValue(mapping, key); value != nil {
		if value.Kind != yaml.MappingNode {
			*value = yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		}
		return value
	}
	value := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	mapping.Content = append(mapping.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, value)
	return value
}

func setString(mapping *yaml.Node, key, value string) {
	target := mapValue(mapping, key)
	if target == nil {
		mapping.Content = append(mapping.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value})
		return
	}
	target.Kind, target.Tag, target.Value = yaml.ScalarNode, "!!str", value
}

func setBool(mapping *yaml.Node, key string, value bool) {
	text := "false"
	if value {
		text = "true"
	}
	target := mapValue(mapping, key)
	if target == nil {
		mapping.Content = append(mapping.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: text})
		return
	}
	target.Kind, target.Tag, target.Value = yaml.ScalarNode, "!!bool", text
}

func setInts(mapping *yaml.Node, key string, values []int) {
	sequence := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, value := range values {
		sequence.Content = append(sequence.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: fmt.Sprint(value)})
	}
	if target := mapValue(mapping, key); target != nil {
		*target = *sequence
		return
	}
	mapping.Content = append(mapping.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, sequence)
}

func stringValue(mapping *yaml.Node, key string) string {
	if value := mapValue(mapping, key); value != nil {
		return strings.TrimSpace(value.Value)
	}
	return ""
}

func boolValue(mapping *yaml.Node, key string) bool {
	if value := mapValue(mapping, key); value != nil {
		return strings.EqualFold(value.Value, "true")
	}
	return false
}

func intValues(mapping *yaml.Node, key string) []int {
	value := mapValue(mapping, key)
	if value == nil || value.Kind != yaml.SequenceNode {
		return []int{}
	}
	result := make([]int, 0, len(value.Content))
	for _, item := range value.Content {
		var parsed int
		if _, err := fmt.Sscan(item.Value, &parsed); err == nil {
			result = append(result, parsed)
		}
	}
	return result
}

func settingsFromDocument(mapping *yaml.Node) AccountSettings {
	bbs := mapValue(mapping, "mihoyobbs")
	games := mapValue(mapValue(mapping, "games"), "cn")
	gameCheckin := func(key string) bool { return boolValue(mapValue(games, key), "checkin") }
	return AccountSettings{
		Community: CommunitySettings{
			Enabled: boolValue(bbs, "enable"), Checkin: boolValue(bbs, "checkin"),
			ForumIDs: intValues(bbs, "checkin_list"), Read: boolValue(bbs, "read"),
			Like: boolValue(bbs, "like"), CancelLike: boolValue(bbs, "cancel_like"), Share: boolValue(bbs, "share"),
		},
		Games: GameSettings{
			CNEnabled: boolValue(games, "enable"), Genshin: gameCheckin("genshin"),
			Honkai2: gameCheckin("honkai2"), Honkai3rd: gameCheckin("honkai3rd"),
			TearsOfThemis: gameCheckin("tears_of_themis"), HonkaiStarRail: gameCheckin("honkai_sr"),
			ZenlessZoneZero: gameCheckin("zzz"),
		},
	}
}

func applySettings(mapping *yaml.Node, settings AccountSettings) error {
	allowedForums := map[int]bool{1: true, 2: true, 3: true, 4: true, 5: true, 6: true, 8: true}
	if settings.Community.Enabled && settings.Community.Checkin && len(settings.Community.ForumIDs) == 0 {
		return errors.New("启用社区签到时请至少选择一个讨论区")
	}
	seen := make(map[int]bool)
	forums := make([]int, 0, len(settings.Community.ForumIDs))
	for _, id := range settings.Community.ForumIDs {
		if !allowedForums[id] {
			return fmt.Errorf("不支持的讨论区 ID: %d", id)
		}
		if !seen[id] {
			seen[id] = true
			forums = append(forums, id)
		}
	}
	bbs := ensureMap(mapping, "mihoyobbs")
	setBool(bbs, "enable", settings.Community.Enabled)
	setBool(bbs, "checkin", settings.Community.Checkin)
	setInts(bbs, "checkin_list", forums)
	setBool(bbs, "read", settings.Community.Read)
	setBool(bbs, "like", settings.Community.Like)
	setBool(bbs, "cancel_like", settings.Community.CancelLike)
	setBool(bbs, "share", settings.Community.Share)

	cn := ensureMap(ensureMap(mapping, "games"), "cn")
	setBool(cn, "enable", settings.Games.CNEnabled)
	gameValues := map[string]bool{
		"genshin": settings.Games.Genshin, "honkai2": settings.Games.Honkai2,
		"honkai3rd": settings.Games.Honkai3rd, "tears_of_themis": settings.Games.TearsOfThemis,
		"honkai_sr": settings.Games.HonkaiStarRail, "zzz": settings.Games.ZenlessZoneZero,
	}
	for key, enabled := range gameValues {
		setBool(ensureMap(cn, key), "checkin", enabled)
	}
	return nil
}

func applyCredentials(mapping *yaml.Node, credentials Mihoyo.MysLoginCredentials) {
	account := ensureMap(mapping, "account")
	setString(account, "cookie", credentials.Cookie)
	setString(account, "stuid", credentials.UID)
	setString(account, "mid", credentials.MID)
	// 仅国服模板保存 SK，国际服不生成空的 SK 和设备配置。
	if credentials.SToken != "" || mapValue(account, "stoken") != nil {
		setString(account, "stoken", credentials.SToken)
	}
	if credentials.DeviceID != "" {
		setString(ensureMap(mapping, "device"), "id", credentials.DeviceID)
	}
	if credentials.DeviceFP != "" {
		setString(ensureMap(mapping, "device"), "fp", credentials.DeviceFP)
	}
}

func (m *Manager) accountPath(id string) (string, error) {
	if !accountIDPattern.MatchString(id) {
		return "", errors.New("账号 ID 无效")
	}
	path := filepath.Join(m.accountsDir, id+".yaml")
	cleanRoot := filepath.Clean(m.accountsDir) + string(os.PathSeparator)
	if !strings.HasPrefix(filepath.Clean(path), cleanRoot) {
		return "", errors.New("账号路径无效")
	}
	return path, nil
}

func (m *Manager) readAccountFile(path string) (accountRecord, *yaml.Node, *yaml.Node, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return accountRecord{}, nil, nil, err
	}
	root, mapping, err := parseDocument(raw)
	if err != nil {
		return accountRecord{}, nil, nil, err
	}
	metadata := mapValue(mapping, "abgi")
	// 没有平台字段的旧 YAML 仍按国服读取。
	platform, err := mysaccount.AccountPlatform(stringValue(metadata, "platform"))
	if err != nil {
		return accountRecord{}, nil, nil, err
	}
	accountNode := mapValue(mapping, "account")
	id := stringValue(metadata, "id")
	if !accountIDPattern.MatchString(id) {
		return accountRecord{}, nil, nil, errors.New("账号配置缺少有效的 ABGI ID")
	}
	cookie := stringValue(accountNode, "cookie")
	stoken := stringValue(accountNode, "stoken")
	uid := stringValue(accountNode, "stuid")
	name := stringValue(metadata, "name")
	if name == "" {
		name = defaultAccountName(platform, uid)
	}
	// 国服签到依赖 CK 和 SK，国际服签到与札记都使用 HoYoLAB 的 CK。
	status := credentialStatus(cookie, stoken)
	enabled := boolValue(mapping, "enable")
	if platform == mysaccount.PlatformOS {
		enabled = boolValue(metadata, "sign_enabled")
		ckUID, _, parseErr := mysaccount.ParseHoYoLABCookie(cookie)
		if parseErr == nil && ckUID == uid {
			status = "ready"
		} else {
			status = "cookie_error"
		}
	}
	record := accountRecord{
		Account: Account{
			// 公开账户只提供能力状态，真实凭据保留在下方服务端内部记录中。
			ID: id, Name: name, Platform: platform, UIDMasked: maskIdentity(uid), CredentialStatus: status,
			Enabled: enabled, Settings: settingsFromDocument(mapping),
			// 历史 YAML 缺少开关时沿用开启，显式 false 只影响当前账户。
			MoraleEnabled: mapValue(metadata, "morale_enabled") == nil || boolValue(metadata, "morale_enabled"),
		},
		UID: uid, Cookie: cookie, SToken: stoken, MID: stringValue(accountNode, "mid"), ConfigPath: path,
	}
	return record, root, mapping, nil
}

func (m *Manager) readAccount(id string) (accountRecord, *yaml.Node, *yaml.Node, error) {
	path, err := m.accountPath(id)
	if err != nil {
		return accountRecord{}, nil, nil, err
	}
	record, root, mapping, err := m.readAccountFile(path)
	if os.IsNotExist(err) {
		return accountRecord{}, nil, nil, gorm.ErrRecordNotFound
	}
	if err == nil && record.ID != id {
		return accountRecord{}, nil, nil, errors.New("账号配置 ID 与文件名不一致")
	}
	return record, root, mapping, err
}

func (m *Manager) writeAccount(path string, root *yaml.Node) error {
	data, err := yaml.Marshal(root)
	if err != nil {
		return fmt.Errorf("序列化账号配置失败: %w", err)
	}
	temporary, err := os.CreateTemp(m.accountsDir, ".account-*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if _, err = temporary.Write(data); err != nil {
		temporary.Close()
		return err
	}
	if err = temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err = temporary.Close(); err != nil {
		return err
	}
	if err = os.Rename(temporaryPath, path); err == nil {
		return nil
	}
	// Windows may refuse replacing an existing file with Rename. The fallback
	// still writes a complete marshalled document in one call.
	return os.WriteFile(path, data, 0600)
}

func (m *Manager) listRecords() ([]accountRecord, error) {
	entries, err := os.ReadDir(m.accountsDir)
	if err != nil {
		return nil, err
	}
	records := make([]accountRecord, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || strings.ToLower(filepath.Ext(entry.Name())) != ".yaml" {
			continue
		}
		record, _, _, readErr := m.readAccountFile(filepath.Join(m.accountsDir, entry.Name()))
		if readErr != nil {
			continue
		}
		if entry.Name() != record.ID+".yaml" {
			continue
		}
		records = append(records, record)
	}
	sort.Slice(records, func(i, j int) bool {
		// 同名账户以固定 ID 排序，首次后台身份选择不受目录枚举或排序平局影响。
		left, right := strings.ToLower(records[i].Name), strings.ToLower(records[j].Name)
		if left == right {
			return records[i].ID < records[j].ID
		}
		return left < right
	})
	return records, nil
}

// roleCachePath 生成受账户 ID 约束的角色缓存路径，防止路径穿越。
func (m *Manager) roleCachePath(id string) (string, error) {
	if !accountIDPattern.MatchString(id) {
		return "", errors.New("账号 ID 无效")
	}
	root := filepath.Join(m.accountsDir, "roles")
	// 读取只计算路径，不在缺少角色缓存时创建目录，写入时再准备存储位置。
	return filepath.Join(root, id+".json"), nil
}

// readRoleCache 读取角色缓存；没有缓存时返回空角色列表而不是误发起联网请求。
func (m *Manager) readRoleCache(id string) (AccountRoleResponse, error) {
	path, err := m.roleCachePath(id)
	if err != nil {
		return AccountRoleResponse{}, err
	}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return AccountRoleResponse{AccountID: id, Roles: []mysaccount.Role{}}, nil
	}
	if err != nil {
		return AccountRoleResponse{}, err
	}
	var cache roleCacheFile
	if err := json.Unmarshal(raw, &cache); err != nil {
		return AccountRoleResponse{}, fmt.Errorf("解析角色缓存失败: %w", err)
	}
	if cache.AccountID != "" && cache.AccountID != id {
		return AccountRoleResponse{}, errors.New("角色缓存账户 ID 不一致")
	}
	if cache.Roles == nil {
		cache.Roles = []mysaccount.Role{}
	}
	var updatedAt *time.Time
	if !cache.UpdatedAt.IsZero() {
		value := cache.UpdatedAt
		updatedAt = &value
	}
	return AccountRoleResponse{AccountID: id, Roles: cache.Roles, UpdatedAt: updatedAt}, nil
}

// writeRoleCache 把米游社角色转换为统一账户角色并原子写入缓存。
func (m *Manager) writeRoleCache(id string, roles []Mihoyo.GameRole) (AccountRoleResponse, error) {
	path, err := m.roleCachePath(id)
	if err != nil {
		return AccountRoleResponse{}, err
	}
	// 目录准备仅属于写入流程，保持账户汇总和历史缓存读取没有文件写入副作用。
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return AccountRoleResponse{}, fmt.Errorf("创建角色缓存目录失败: %w", err)
	}
	items := make([]mysaccount.Role, 0, len(roles))
	for _, role := range roles {
		items = append(items, gameRoleToAccountRole(role))
	}
	cache := roleCacheFile{AccountID: id, Roles: items, UpdatedAt: time.Now()}
	raw, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return AccountRoleResponse{}, err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".roles-*.tmp")
	if err != nil {
		return AccountRoleResponse{}, err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if _, err := temporary.Write(raw); err != nil {
		_ = temporary.Close()
		return AccountRoleResponse{}, err
	}
	if err := temporary.Close(); err != nil {
		return AccountRoleResponse{}, err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		if err := os.WriteFile(path, raw, 0600); err != nil {
			return AccountRoleResponse{}, err
		}
	}
	updatedAt := cache.UpdatedAt
	return AccountRoleResponse{AccountID: id, Roles: items, UpdatedAt: &updatedAt}, nil
}

// attachRoleCaches 给账户列表附加已缓存角色，列表读取不会访问米游社。
func (m *Manager) attachRoleCaches(records []accountRecord) error {
	for index := range records {
		cache, err := m.readRoleCache(records[index].ID)
		if err != nil {
			// 不让损坏的派生缓存阻断其他账户，也不把文件内容暴露给页面。
			records[index].Roles = []mysaccount.Role{}
			records[index].RolesError = "角色缓存读取失败，请点击刷新角色重建"
			continue
		}
		records[index].Roles = cache.Roles
		records[index].RolesUpdatedAt = cache.UpdatedAt
	}
	return nil
}

func (m *Manager) attachLastRuns(records []accountRecord) error {
	for index := range records {
		var log models.MysSignRunLog
		err := m.db.Where("account_id = ?", records[index].ID).Order("id DESC").First(&log).Error
		if err == nil {
			records[index].LastRun = &RunSummary{ID: log.ID, BatchID: log.BatchID, Status: log.Status, Summary: log.Summary, CreatedAt: log.CreatedAt, StartedAt: log.StartedAt, FinishedAt: log.FinishedAt}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
	}
	return nil
}

func (m *Manager) ListAccounts() ([]Account, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	records, err := m.listRecords()
	if err != nil {
		return nil, err
	}
	if err := m.attachLastRuns(records); err != nil {
		return nil, err
	}
	if err := m.attachRoleCaches(records); err != nil {
		return nil, err
	}
	accounts := make([]Account, 0, len(records))
	for _, record := range records {
		record.Running = m.activeAccounts[record.ID]
		accounts = append(accounts, record.Account)
	}
	return accounts, nil
}

func (m *Manager) CreateAccount(request CreateAccountRequest) (Account, error) {
	// 扫码票据仅来自国服登录流程，不能用来创建国际服账户。
	platform, err := mysaccount.AccountPlatform(request.Platform)
	if err != nil {
		return Account{}, err
	}
	if platform == mysaccount.PlatformOS && request.LoginTicket != "" {
		return Account{}, errors.New("国际服账户请手动输入 HoYoLAB Cookie")
	}
	if platform == mysaccount.PlatformOS && request.Settings != nil {
		return Account{}, errors.New("国际服只支持原神每日签到")
	}
	credentials, err := parseAccountCredentials(platform, request.LoginResult)
	if err != nil {
		return Account{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	records, err := m.listRecords()
	if err != nil {
		return Account{}, err
	}
	for _, record := range records {
		// 两个平台有各自的账户 ID 空间；只拒绝同平台重复添加。
		if record.Platform == platform && record.UID == credentials.UID {
			return Account{}, &ConflictError{Message: "该平台的账号 UID 已存在"}
		}
	}
	id, err := randomID()
	if err != nil {
		return Account{}, err
	}
	// 国际服账户只保存本服务使用的字段，无需国服社区、游戏或设备配置。
	template := cleanAccountTemplate
	if platform == mysaccount.PlatformOS {
		template = hoYoLABAccountTemplate
	}
	root, mapping, err := parseDocument([]byte(template))
	if err != nil {
		return Account{}, err
	}
	if platform != mysaccount.PlatformOS && defaultCaptchaEndpoint != "" {
		setString(ensureMap(mapping, "account"), "CAPTCHA_ENDPOINT", defaultCaptchaEndpoint)
	}
	name := strings.TrimSpace(request.Name)
	if name == "" {
		name = defaultAccountName(platform, credentials.UID)
	}
	if len([]rune(name)) > 64 {
		return Account{}, errors.New("账号名称不能超过 64 个字符")
	}
	metadata := ensureMap(mapping, "abgi")
	setString(metadata, "id", id)
	setString(metadata, "name", name)
	setString(metadata, "platform", platform)
	// 新账户把摩拉开关保存在 ABGI 元数据中，与签到工具的 enable 分开。
	moraleEnabled := true
	if request.MoraleEnabled != nil {
		moraleEnabled = *request.MoraleEnabled
	}
	setBool(metadata, "morale_enabled", moraleEnabled)
	// 国际服默认只允许单独签到，用户可显式启用批量和定时签到。
	enabled := platform == mysaccount.PlatformCN
	if request.Enabled != nil {
		enabled = *request.Enabled
	}
	setSignEnabled(mapping, platform, enabled)
	if request.Settings != nil {
		if err := applySettings(mapping, *request.Settings); err != nil {
			return Account{}, err
		}
	}
	applyCredentials(mapping, credentials)
	path, _ := m.accountPath(id)
	if err := m.writeAccount(path, root); err != nil {
		return Account{}, err
	}
	record, _, _, err := m.readAccount(id)
	if err != nil {
		return Account{}, err
	}
	return record.Account, nil
}

// defaultAccountName 给未指定名称的账户提供对应平台的脱敏显示名。
func defaultAccountName(platform, uid string) string {
	if platform == mysaccount.PlatformOS {
		return "HoYoLAB 账号 " + maskIdentity(uid)
	}
	return "米游社账号 " + maskIdentity(uid)
}

// setSignEnabled 将国际服参与设置与旧国服工具识别的顶层 enable 隔离。
func setSignEnabled(mapping *yaml.Node, platform string, enabled bool) {
	if platform == mysaccount.PlatformOS {
		setBool(ensureMap(mapping, "abgi"), "sign_enabled", enabled)
		return
	}
	setBool(mapping, "enable", enabled)
}

// parseAccountCredentials 分平台读取手动凭据，国服兼容完整 CK/SK 和仅 CK 输入。
func parseAccountCredentials(platform, loginResult string) (Mihoyo.MysLoginCredentials, error) {
	if platform == mysaccount.PlatformCN {
		return Mihoyo.ParseMysAccountCredentials(loginResult)
	}
	return parsePlatformCookie(platform, loginResult)
}

// parsePlatformCookie 仅解析 CK，供已有账户和按 Cookie 定位账户的旧入口共用。
func parsePlatformCookie(platform, cookie string) (Mihoyo.MysLoginCredentials, error) {
	if platform != mysaccount.PlatformOS {
		return Mihoyo.ParseMysCookieCredentials(cookie)
	}
	credentials, err := mysaccount.ParseHoYoLABCredentials(cookie)
	if err != nil {
		return Mihoyo.MysLoginCredentials{}, err
	}
	// 将浏览器请求头转换为可直接发送的值，创建、替换和历史账户读取共用此格式。
	return Mihoyo.MysLoginCredentials{Cookie: credentials.Header, UID: credentials.UID, MID: credentials.MID}, nil
}

func (m *Manager) UpdateAccount(id string, request UpdateAccountRequest) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// 签到使用独立执行快照，仅摩拉开关可在签到期间修改；其他设置仍受保护。
	moraleOnly := request.MoraleEnabled != nil && request.Name == nil && request.Enabled == nil && request.Community == nil && request.Games == nil
	if m.activeAccounts[id] && !moraleOnly {
		return Account{}, &ConflictError{Message: "账号正在签到，暂时不能修改"}
	}
	record, root, mapping, err := m.readAccount(id)
	if err != nil {
		return Account{}, err
	}
	// 国际服只提供原神每日签到，参与开关、账户名称和摩拉开关可以独立修改。
	if record.Platform == mysaccount.PlatformOS && (request.Games != nil || request.Community != nil) {
		return Account{}, errors.New("国际服只支持原神每日签到")
	}
	if request.Name != nil {
		name := strings.TrimSpace(*request.Name)
		if name == "" || len([]rune(name)) > 64 {
			return Account{}, errors.New("账号名称长度应为 1 到 64 个字符")
		}
		setString(ensureMap(mapping, "abgi"), "name", name)
	}
	if request.Enabled != nil {
		setSignEnabled(mapping, record.Platform, *request.Enabled)
	}
	// PATCH 只修改明确提交的账户开关，重命名和签到设置不会恢复已关闭的采集。
	if request.MoraleEnabled != nil {
		setBool(ensureMap(mapping, "abgi"), "morale_enabled", *request.MoraleEnabled)
	}
	settings := record.Settings
	if request.Community != nil {
		settings.Community = *request.Community
	}
	if request.Games != nil {
		settings.Games = *request.Games
	}
	if request.Community != nil || request.Games != nil {
		if err := applySettings(mapping, settings); err != nil {
			return Account{}, err
		}
	}
	if err := m.writeAccount(record.ConfigPath, root); err != nil {
		return Account{}, err
	}
	updated, _, _, err := m.readAccount(id)
	return updated.Account, err
}

func (m *Manager) UpdateCredentials(id string, loginResult string) (Account, error) {
	return m.updateCredentials(id, loginResult, false)
}

// updateCredentials 使用账户已保存的平台校验新凭据，国服扫码票据不能替换国际服 CK。
func (m *Manager) updateCredentials(id, loginResult string, fromTicket bool) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activeAccounts[id] {
		return Account{}, &ConflictError{Message: "账号正在签到，暂时不能替换凭据"}
	}
	record, root, mapping, err := m.readAccount(id)
	if err != nil {
		return Account{}, err
	}
	if fromTicket && record.Platform == mysaccount.PlatformOS {
		return Account{}, errors.New("国际服账户请手动输入 HoYoLAB Cookie")
	}
	credentials, err := parseAccountCredentials(record.Platform, loginResult)
	if err != nil {
		return Account{}, err
	}
	if record.UID != credentials.UID {
		return Account{}, &ConflictError{Message: "新凭据 UID 与当前账号不一致；换号请删除后重新添加"}
	}
	applyCredentials(mapping, credentials)
	if err := m.writeAccount(record.ConfigPath, root); err != nil {
		return Account{}, err
	}
	updated, _, _, err := m.readAccount(id)
	return updated.Account, err
}

// GetAccountCredentials 读取指定账户的内部凭据，供服务端代理面板、摩拉和 BetterGI 同步。
func (m *Manager) GetAccountCredentials(id string) (Credentials, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	record, _, _, err := m.readAccount(id)
	if err != nil {
		return Credentials{}, err
	}
	return credentialsForRecord(record)
}

// credentialsForRecord 读取历史 YAML 时同样检查 CK，错误标记不得进入任何联网请求。
func credentialsForRecord(record accountRecord) (Credentials, error) {
	// 国服沿用现有 CK 解析，国际服按 v2 字段核验后才允许联网。
	parsed, err := parsePlatformCookie(record.Platform, record.Cookie)
	if err != nil {
		return Credentials{}, fmt.Errorf("该账户 CK 不可用: %w", err)
	}
	if parsed.UID != record.UID {
		return Credentials{}, errors.New("该账户 CK 与账户 UID 不一致，请替换凭据")
	}
	return Credentials{Platform: record.Platform, Cookie: parsed.Cookie, SToken: record.SToken, UID: record.UID, MID: record.MID}, nil
}

// RolesForAccount 读取角色缓存，避免列表请求隐式访问米游社。
func (m *Manager) RolesForAccount(id string) (AccountRoleResponse, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if _, _, _, err := m.readAccount(id); err != nil {
		return AccountRoleResponse{}, err
	}
	return m.readRoleCache(id)
}

// RefreshRolesForAccount 使用指定账户 CK 联网刷新角色，并写入独立角色缓存。
func (m *Manager) RefreshRolesForAccount(id string) (AccountRoleResponse, error) {
	m.mu.RLock()
	record, _, _, err := m.readAccount(id)
	m.mu.RUnlock()
	if err != nil {
		return AccountRoleResponse{}, err
	}
	credentials, err := credentialsForRecord(record)
	if err != nil {
		return AccountRoleResponse{}, err
	}
	// 使用创建账户时选定的平台发现角色，不能把国际服凭据发给国服服务。
	var roles []Mihoyo.GameRole
	if record.Platform == mysaccount.PlatformOS {
		roles, err = mysaccount.FetchHoYoLABRoles(credentials.Cookie)
	} else {
		roles, err = Mihoyo.FetchGameRolesByCookie(credentials.Cookie)
	}
	if err != nil {
		return AccountRoleResponse{}, err
	}
	// 联网期间释放账户锁，回写前检查删除或凭据替换，避免阻塞其他账户和恢复已删除账户。
	m.mu.Lock()
	defer m.mu.Unlock()
	current, _, _, err := m.readAccount(id)
	if err != nil {
		return AccountRoleResponse{}, err
	}
	if current.Cookie != record.Cookie {
		return AccountRoleResponse{}, errors.New("刷新期间账户凭据已变更，请重新刷新角色")
	}
	response, err := m.writeRoleCache(id, roles)
	if err != nil {
		return AccountRoleResponse{}, err
	}
	// 成功刷新后补齐尚未配置的后台身份，已有身份即使本次角色为空也保持不变。
	m.prepareDefaultAccountLocked()
	return response, nil
}

// HasRole 校验账户和原神 UID/区服的归属关系，阻止跨账户串号。
func (m *Manager) HasRole(id, uid, region string) (bool, error) {
	response, err := m.RolesForAccount(id)
	if err != nil {
		return false, err
	}
	return mysaccount.MatchRole(response.Roles, strings.TrimSpace(uid), strings.TrimSpace(region)), nil
}

// SyncBetterGI 将指定账户 CK 写入 BetterGI，只有账户页的显式操作会调用。
func (m *Manager) SyncBetterGI(id string) error {
	credentials, err := m.GetAccountCredentials(id)
	if err != nil {
		return err
	}
	// BetterGI 的米游社配置只接受国服凭据。
	if credentials.Platform == mysaccount.PlatformOS {
		return errors.New("同步 BetterGI CK 仅适用于国服米游社账户")
	}
	return Mihoyo.SyncBetterGICookie(credentials.Cookie)
}

func (m *Manager) DeleteAccount(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activeAccounts[id] {
		return &ConflictError{Message: "账号正在签到，暂时不能删除"}
	}
	path, err := m.accountPath(id)
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return gorm.ErrRecordNotFound
		}
		return err
	}
	// 持有写锁期间先删除账户文件；删除失败时完整保留原默认引用，不会切换其他账户。
	selection, defaultErr := m.defaultStore().Read()
	if err := os.Remove(path); err != nil {
		return err
	}
	if defaultErr == nil && selection.AccountID == id {
		// 仅显式删除成功才允许重选；清理或保存失败由状态查询独立重试。
		m.deletedDefaultAccount = id
		m.prepareDefaultAccountLocked()
	}
	// 删除账户时同步清理角色映射，保留摩拉和面板历史数据供兼容查询。
	_ = os.Remove(filepath.Join(m.accountsDir, "roles", id+".json"))
	m.diaryJobs.Forget(id)
	return m.db.Where("account_id = ?", id).Delete(&models.MysSignRunLog{}).Error
}
