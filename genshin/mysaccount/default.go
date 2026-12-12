package mysaccount

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync"
)

// Identity 是单次业务调用的不可变身份快照，凭据禁止序列化到前端。
type Identity struct {
	Selection
	// 平台来自已保存账户，供联网功能选择对应服务。
	Platform string `json:"platform"`
	Role     Role   `json:"role"`
	Name     string `json:"name"`
	Cookie   string `json:"-"`
	// 批量同步用此标志识别共用同一凭据的多个角色。
	HasMultipleRoles bool `json:"-"`
}

// DefaultStore 只保存默认身份标识；宿主账户锁负责与替换、删除操作互斥。
type DefaultStore struct{ Path string }

// ErrDefaultNotConfigured 仅表示默认文件尚不存在，损坏或暂不可用的既有身份不能触发换号。
var ErrDefaultNotConfigured = errors.New("后台账户尚未准备好，添加账户并刷新原神角色后将自动选定")

// DefaultCandidate 由宿主按稳定顺序提供，凭据可用性和账户角色归属在宿主锁内校验。
type DefaultCandidate struct {
	AccountID string
	Roles     []Role
}

// AutomaticDefaultSelection 优先使用首个有角色账户的官方已选角色，没有已选标记时沿用缓存顺序。
func AutomaticDefaultSelection(candidates []DefaultCandidate) (Selection, bool) {
	for _, candidate := range candidates {
		var first Selection
		for _, role := range candidate.Roles {
			selection := Selection{AccountID: candidate.AccountID, UID: role.UID, Region: role.Region}
			if ValidateSelection(selection) != nil {
				continue
			}
			if first.AccountID == "" {
				first = selection
			}
			if role.IsChosen {
				return selection, true
			}
		}
		if first.AccountID != "" {
			return first, true
		}
	}
	return Selection{}, false
}

// EnsureAutomatic 只在确实未配置时持久化首次选择，候选暂空或已有配置异常均不会覆盖身份。
func (s DefaultStore) EnsureAutomatic(candidates func() ([]DefaultCandidate, error)) (Selection, error) {
	selection, err := s.Read()
	if !errors.Is(err, ErrDefaultNotConfigured) {
		return selection, err
	}
	values, err := candidates()
	if err != nil {
		return Selection{}, err
	}
	selection, ok := AutomaticDefaultSelection(values)
	if !ok {
		return Selection{}, ErrDefaultNotConfigured
	}
	if err := s.Save(selection); err != nil {
		return Selection{}, fmt.Errorf("自动设置后台账户失败，请稍后刷新重试：%w", err)
	}
	return selection, nil
}

// Read 区分尚未配置与已有配置异常，调用方不得因角色或凭据暂时失效而切换账户。
func (s DefaultStore) Read() (Selection, error) {
	var value Selection
	data, err := os.ReadFile(s.Path)
	if os.IsNotExist(err) {
		return value, ErrDefaultNotConfigured
	}
	if err != nil {
		return value, err
	}
	if err = json.Unmarshal(data, &value); err != nil {
		return value, errors.New("后台账户配置损坏，请检查账户配置文件；系统已保留原配置")
	}
	return value, ValidateSelection(value)
}

// Save 使用同目录临时文件原子替换，磁盘写入失败时保留原配置。
func (s DefaultStore) Save(value Selection) error {
	if err := ValidateSelection(value); err != nil {
		return err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(s.Path), ".default-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), s.Path)
}

// Clear 幂等清除默认设置，不修改任何角色历史。
func (s DefaultStore) Clear() error {
	err := os.Remove(s.Path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// 默认服务通过宿主注入，原神模块不反向导入配置、数据库或账户管理包。
var defaultProvider struct {
	sync.RWMutex
	resolve func(bool) (Identity, error)
}

// RegisterDefaultProvider 在后台任务启动前注册线程安全的快照适配器。
func RegisterDefaultProvider(resolve func(bool) (Identity, error)) {
	defaultProvider.Lock()
	defer defaultProvider.Unlock()
	defaultProvider.resolve = resolve
}

// DefaultIdentity 历史查询只验证账户角色，联网操作额外要求有效格式的凭据。
func DefaultIdentity(credentials bool) (Identity, error) {
	defaultProvider.RLock()
	resolve := defaultProvider.resolve
	defaultProvider.RUnlock()
	if resolve == nil {
		return Identity{}, errors.New("米游社账户服务未就绪，请检查账户管理")
	}
	return resolve(credentials)
}

// RequestSelection 无账户参数的旧调用使用默认账户；不完整或重复参数一律拒绝。
func RequestSelection(query url.Values, fallback func() (Selection, error)) (Selection, error) {
	selection, explicit, err := ParseSelection(query)
	if explicit || err != nil {
		return selection, err
	}
	selection, err = fallback()
	if err != nil {
		return Selection{}, err
	}
	_, hasUID := query["uid"]
	_, hasRegion := query["region"]
	if hasUID || hasRegion {
		if len(query["uid"]) != 1 || len(query["region"]) != 1 || query.Get("uid") == "" || query.Get("region") == "" {
			return Selection{}, errors.New("角色 UID 和区服必须各提供一次且不能为空")
		}
		selection.UID, selection.Region = query.Get("uid"), query.Get("region")
	}
	return selection, ValidateSelection(selection)
}
