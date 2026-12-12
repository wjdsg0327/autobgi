package config

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// ErrInvalidBGIUpdateConfig 用于区分用户输入错误与配置文件写入错误。
var ErrInvalidBGIUpdateConfig = errors.New("BGI 更新仓库配置无效")

// ErrInvalidBGIUpdateRepository 与配置校验错误共用标识，便于仓库路由区分参数错误。
var ErrInvalidBGIUpdateRepository = ErrInvalidBGIUpdateConfig

// ErrBGIUpdateConfigConflict 表示其他页面已经修改仓库，旧快照不能覆盖新配置。
var ErrBGIUpdateConfigConflict = errors.New("更新仓库已被其他页面修改，请刷新后重试")

// BGIUpdateRepository 描述更新仓库；来源类型和内置标记仅由服务端生成。
type BGIUpdateRepository struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Provider string `json:"provider,omitempty"`
	BuiltIn  bool   `json:"builtIn,omitempty"`
}

// BGIUpdateConfig 仅持久化当前选择和用户自定义仓库。
type BGIUpdateConfig struct {
	SelectedID         string                `json:"selectedId"`
	CustomRepositories []BGIUpdateRepository `json:"customRepositories"`
}

// BGIUpdateRepositories 将只读内置仓库和自定义仓库合并提供给更新页面。
type BGIUpdateRepositories struct {
	SelectedID   string                `json:"selectedId"`
	Repositories []BGIUpdateRepository `json:"repositories"`
	Revision     string                `json:"revision"`
}

// 仓库保存锁同时保护独立仓库设置与全局配置保存，避免旧页面覆盖新选择。
var bgiUpdateConfigMu sync.Mutex

// 自定义 ID 可由前端生成，但不能包含路径字符或不可见字符。
var bgiUpdateRepositoryID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// LockBGIUpdateConfig 供全局配置保存复用；返回的解锁函数允许提前及延迟重复调用。
func LockBGIUpdateConfig() func() {
	bgiUpdateConfigMu.Lock()
	return sync.OnceFunc(bgiUpdateConfigMu.Unlock)
}

// PreserveBGIUpdateConfig 忽略全局页面提交的旧仓库快照；调用方应先持有配置保存锁。
func PreserveBGIUpdateConfig(destination *BGIUpdateConfig, current BGIUpdateConfig) {
	*destination = current
	// 深拷贝自定义列表，避免新配置与当前配置共享可修改的切片。
	destination.CustomRepositories = append(make([]BGIUpdateRepository, 0, len(current.CustomRepositories)), current.CustomRepositories...)
}

// builtInBGIUpdateRepositories 每次返回独立切片，避免调用方修改内置仓库。
func builtInBGIUpdateRepositories() []BGIUpdateRepository {
	return []BGIUpdateRepository{
		{ID: "public", Name: "公版", URL: "https://cnb.cool/bettergi/better-genshin-impact", Provider: "cnb", BuiltIn: true},
		{ID: "tea", Name: "茶包版", URL: "https://cnb.cool/asdbr/BetterGI_LCB", Provider: "cnb", BuiltIn: true},
	}
}

// NormalizeBGIUpdateRepositoryURL 将 HTTPS 仓库首页、发布列表及 .git 地址统一为仓库首页。
func NormalizeBGIUpdateRepositoryURL(raw string) (string, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 2048 {
		return "", "", fmt.Errorf("%w: 请填写有效的仓库地址", ErrInvalidBGIUpdateConfig)
	}
	parsed, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.User != nil || parsed.Opaque != "" || parsed.Port() != "" {
		return "", "", fmt.Errorf("%w: 仓库地址必须是 HTTPS 的 CNB 或 GitHub 地址", ErrInvalidBGIUpdateConfig)
	}

	// 仅允许已实现发布接口的平台，统一域名后再校验仓库路径。
	host := strings.ToLower(parsed.Host)
	provider := ""
	switch host {
	case "cnb.cool":
		provider = "cnb"
	case "github.com":
		provider = "github"
	default:
		return "", "", fmt.Errorf("%w: 目前仅支持 cnb.cool 和 github.com 仓库", ErrInvalidBGIUpdateConfig)
	}
	path := strings.TrimSuffix(parsed.Path, "/")
	if provider == "cnb" {
		path = strings.TrimSuffix(path, "/-/releases")
	} else {
		path = strings.TrimSuffix(path, "/releases")
	}
	if strings.HasSuffix(strings.ToLower(path), ".git") {
		path = path[:len(path)-4]
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) < 2 || (provider == "github" && len(parts) != 2) {
		return "", "", fmt.Errorf("%w: 请填写仓库首页或发布列表地址", ErrInvalidBGIUpdateConfig)
	}

	// 禁止路径跳转、编码分隔符和空白；CNB 保留多级命名空间及原有大小写。
	if strings.Contains(strings.ToLower(parsed.EscapedPath()), "%2f") || strings.Contains(strings.ToLower(parsed.EscapedPath()), "%5c") {
		return "", "", fmt.Errorf("%w: 仓库路径不能包含编码的路径分隔符", ErrInvalidBGIUpdateConfig)
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, `\?#%`) || strings.IndexFunc(part, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
			return "", "", fmt.Errorf("%w: 仓库路径包含无效字符", ErrInvalidBGIUpdateConfig)
		}
	}
	if provider == "cnb" {
		for _, part := range parts {
			if part == "-" {
				return "", "", fmt.Errorf("%w: 请填写 CNB 仓库首页或发布列表地址", ErrInvalidBGIUpdateConfig)
			}
		}
	}

	// 查询参数和锚点不属于仓库身份，规范化结果只保留仓库首页。
	canonical := url.URL{Scheme: "https", Host: host, Path: "/" + strings.Join(parts, "/")}
	return canonical.String(), provider, nil
}

// normalizeBGIUpdateConfig 校验完整快照，且丢弃客户端提交的来源类型和内置标记。
func normalizeBGIUpdateConfig(value BGIUpdateConfig) (BGIUpdateConfig, error) {
	normalized := BGIUpdateConfig{SelectedID: strings.TrimSpace(value.SelectedID), CustomRepositories: make([]BGIUpdateRepository, 0, len(value.CustomRepositories))}
	ids, names, addresses := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, repository := range builtInBGIUpdateRepositories() {
		ids[strings.ToLower(repository.ID)] = true
		names[strings.ToLower(repository.Name)] = true
		addresses[strings.ToLower(repository.URL)] = true
	}

	// 先验证每个自定义项，再验证当前选择是否仍存在，阻止删除后留下悬空选择。
	selectedExists := normalized.SelectedID == "public" || normalized.SelectedID == "tea"
	for _, repository := range value.CustomRepositories {
		id, name := strings.TrimSpace(repository.ID), strings.TrimSpace(repository.Name)
		if !bgiUpdateRepositoryID.MatchString(id) || ids[strings.ToLower(id)] {
			return BGIUpdateConfig{}, fmt.Errorf("%w: 自定义仓库 ID 无效或重复", ErrInvalidBGIUpdateConfig)
		}
		if name == "" || utf8.RuneCountInString(name) > 80 || strings.IndexFunc(name, unicode.IsControl) >= 0 || names[strings.ToLower(name)] {
			return BGIUpdateConfig{}, fmt.Errorf("%w: 仓库名称不能为空、超过 80 字或重复", ErrInvalidBGIUpdateConfig)
		}
		address, _, err := NormalizeBGIUpdateRepositoryURL(repository.URL)
		if err != nil {
			return BGIUpdateConfig{}, err
		}
		if addresses[strings.ToLower(address)] {
			return BGIUpdateConfig{}, fmt.Errorf("%w: 仓库地址已存在", ErrInvalidBGIUpdateConfig)
		}
		ids[strings.ToLower(id)], names[strings.ToLower(name)], addresses[strings.ToLower(address)] = true, true, true
		normalized.CustomRepositories = append(normalized.CustomRepositories, BGIUpdateRepository{ID: id, Name: name, URL: address})
		selectedExists = selectedExists || normalized.SelectedID == id
	}
	if !selectedExists {
		return BGIUpdateConfig{}, fmt.Errorf("%w: 当前选择的仓库不存在", ErrInvalidBGIUpdateConfig)
	}
	return normalized, nil
}

// ensureBGIUpdateConfigLocked 首次按本地版本识别仓库，后续始终保留用户已保存的选择。
func ensureBGIUpdateConfigLocked() error {
	value := Cfg.BGIUpdate
	if strings.TrimSpace(value.SelectedID) == "" {
		value.SelectedID = "public"
		if strings.Contains(strings.ToLower(BgiCfg.RunForVersion), "lcb") {
			value.SelectedID = "tea"
		}
	}
	normalized, err := normalizeBGIUpdateConfig(value)
	if err != nil {
		return err
	}
	if reflect.DeepEqual(Cfg.BGIUpdate, normalized) {
		return nil
	}

	// 只有规范化或首次选择发生变化才落盘，失败时恢复此前的内存快照。
	previous := Cfg.BGIUpdate
	Cfg.BGIUpdate = normalized
	if err := WriteConfig(); err != nil {
		Cfg.BGIUpdate = previous
		return err
	}
	return nil
}

// EnsureBGIUpdateConfig 必须在本地 BGI 配置读取后调用，确保首次选择能够识别茶包版本。
func EnsureBGIUpdateConfig() error {
	unlock := LockBGIUpdateConfig()
	defer unlock()
	return ensureBGIUpdateConfigLocked()
}

// bgiUpdateConfigRevision 根据规范化配置生成版本摘要，不增加需要持久化的业务字段。
func bgiUpdateConfigRevision(value BGIUpdateConfig) string {
	// 配置只含字符串和仓库切片，JSON 编码不会失败；忽略只读平台标记以稳定配置身份。
	canonical := BGIUpdateConfig{SelectedID: value.SelectedID, CustomRepositories: make([]BGIUpdateRepository, 0, len(value.CustomRepositories))}
	for _, repository := range value.CustomRepositories {
		canonical.CustomRepositories = append(canonical.CustomRepositories, BGIUpdateRepository{ID: repository.ID, Name: repository.Name, URL: repository.URL})
	}
	serialized, _ := json.Marshal(canonical)
	return fmt.Sprintf("%x", sha256.Sum256(serialized))
}

// bgiUpdateRepositoriesLocked 基于持久化快照生成只读列表，不暴露内部切片。
func bgiUpdateRepositoriesLocked() BGIUpdateRepositories {
	result := BGIUpdateRepositories{SelectedID: Cfg.BGIUpdate.SelectedID, Repositories: builtInBGIUpdateRepositories(), Revision: bgiUpdateConfigRevision(Cfg.BGIUpdate)}
	for _, repository := range Cfg.BGIUpdate.CustomRepositories {
		_, repository.Provider, _ = NormalizeBGIUpdateRepositoryURL(repository.URL)
		repository.BuiltIn = false
		result.Repositories = append(result.Repositories, repository)
	}
	return result
}

// GetBGIUpdateRepositories 返回持久化的当前选择和完整仓库列表。
func GetBGIUpdateRepositories() (BGIUpdateRepositories, error) {
	unlock := LockBGIUpdateConfig()
	defer unlock()
	if err := ensureBGIUpdateConfigLocked(); err != nil {
		return BGIUpdateRepositories{}, err
	}
	return bgiUpdateRepositoriesLocked(), nil
}

// SelectedBGIUpdateRepository 让手动、定时及机器人更新入口读取同一个仓库选择。
func SelectedBGIUpdateRepository() (BGIUpdateRepository, error) {
	value, err := GetBGIUpdateRepositories()
	if err != nil {
		return BGIUpdateRepository{}, err
	}
	for _, repository := range value.Repositories {
		if repository.ID == value.SelectedID {
			return repository, nil
		}
	}
	return BGIUpdateRepository{}, fmt.Errorf("%w: 当前选择的仓库不存在", ErrInvalidBGIUpdateConfig)
}

// SaveBGIUpdateRepositories 独立保存仓库快照；调用方负责在进入本函数前取得维护锁。
func SaveBGIUpdateRepositories(value BGIUpdateConfig) (BGIUpdateRepositories, error) {
	return SaveBGIUpdateRepositoriesIfCurrent(value, "")
}

// SaveBGIUpdateRepositoriesIfCurrent 原子校验列表版本，并允许切换请求只更新当前选择。
func SaveBGIUpdateRepositoriesIfCurrent(value BGIUpdateConfig, expectedRevision string) (BGIUpdateRepositories, error) {
	unlock := LockBGIUpdateConfig()
	defer unlock()

	// 管理操作携带版本摘要时拒绝过期快照，兼容未提交摘要的既有调用方。
	if expectedRevision != "" && expectedRevision != bgiUpdateConfigRevision(Cfg.BGIUpdate) {
		return BGIUpdateRepositories{}, ErrBGIUpdateConfigConflict
	}
	// 未提交列表表示仅切换仓库，在同一锁内保留服务端最新列表；显式空数组仍可删除全部自定义项。
	if value.CustomRepositories == nil {
		value.CustomRepositories = append(make([]BGIUpdateRepository, 0, len(Cfg.BGIUpdate.CustomRepositories)), Cfg.BGIUpdate.CustomRepositories...)
	}
	normalized, err := normalizeBGIUpdateConfig(value)
	if err != nil {
		return BGIUpdateRepositories{}, err
	}

	// 保存失败时恢复内存，避免页面显示成功但重启后却丢失选择。
	previous := Cfg.BGIUpdate
	Cfg.BGIUpdate = normalized
	if err := WriteConfig(); err != nil {
		Cfg.BGIUpdate = previous
		return BGIUpdateRepositories{}, err
	}
	return bgiUpdateRepositoriesLocked(), nil
}
