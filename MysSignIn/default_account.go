package MysSignIn

import (
	"auto-bgi/autoLog"
	"auto-bgi/genshin/mysaccount"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// defaultStore 适配账户库路径，默认标识不写进各账户 YAML。
func (m *Manager) defaultStore() mysaccount.DefaultStore {
	return mysaccount.DefaultStore{Path: filepath.Join(m.accountsDir, "default.json")}
}

// defaultCandidatesLocked 只适配本地账户和角色缓存，仅 CK 账户同样可以承担后台身份。
func (m *Manager) defaultCandidatesLocked() ([]mysaccount.DefaultCandidate, error) {
	records, err := m.listRecords()
	if err != nil {
		return nil, err
	}
	candidates := make([]mysaccount.DefaultCandidate, 0, len(records))
	for _, record := range records {
		if _, err := credentialsForRecord(record); err != nil {
			continue
		}
		cache, err := m.readRoleCache(record.ID)
		if err != nil {
			continue
		}
		// 排除身份不完整或平台错配的派生缓存，避免把国服凭据用于国际服。
		roles := make([]mysaccount.Role, 0, len(cache.Roles))
		for _, role := range cache.Roles {
			selection := mysaccount.Selection{AccountID: record.ID, UID: role.UID, Region: role.Region}
			if mysaccount.ValidateSelection(selection) == nil && (record.Platform == mysaccount.PlatformOS) == mysaccount.IsOverseasRegion(role.Region) {
				roles = append(roles, role)
			}
		}
		candidates = append(candidates, mysaccount.DefaultCandidate{AccountID: record.ID, Roles: roles})
	}
	return candidates, nil
}

// ensureDefaultAccountLocked 在账户写锁内补齐后台身份，删除后清理失败仅重试本进程已确认删除的引用。
func (m *Manager) ensureDefaultAccountLocked() (mysaccount.Selection, error) {
	store := m.defaultStore()
	if m.deletedDefaultAccount != "" {
		selection, err := store.Read()
		if err != nil && !errors.Is(err, mysaccount.ErrDefaultNotConfigured) {
			return selection, err
		}
		if selection.AccountID == m.deletedDefaultAccount {
			if err := store.Clear(); err != nil {
				return selection, fmt.Errorf("账户已删除，后台账户引用清理失败，请稍后刷新重试：%w", err)
			}
		}
		m.deletedDefaultAccount = ""
	}
	return store.EnsureAutomatic(m.defaultCandidatesLocked)
}

// prepareDefaultAccountLocked 将自动设置失败作为独立状态，避免已保存账户或角色被误报为失败。
func (m *Manager) prepareDefaultAccountLocked() {
	if _, err := m.ensureDefaultAccountLocked(); err != nil && !errors.Is(err, mysaccount.ErrDefaultNotConfigured) && autoLog.Sugar != nil {
		autoLog.Sugar.Warnf("自动准备米游社后台账户失败，保留既有身份：%v", err)
	}
}

// identityLocked 在同一账户锁内读取角色与凭据，调用方负责持有读锁或写锁。
func (m *Manager) identityLocked(selection mysaccount.Selection, credentials bool) (mysaccount.Identity, error) {
	if err := mysaccount.ValidateSelection(selection); err != nil {
		return mysaccount.Identity{}, err
	}
	record, _, _, err := m.readAccount(selection.AccountID)
	if err != nil {
		return mysaccount.Identity{}, err
	}
	// 历史或损坏的角色缓存不能把凭据路由到另一个平台。
	if (record.Platform == mysaccount.PlatformOS) != mysaccount.IsOverseasRegion(selection.Region) {
		return mysaccount.Identity{}, errors.New("角色区服与账户平台不一致，请刷新该账户的角色列表")
	}
	cache, err := m.readRoleCache(selection.AccountID)
	if err != nil {
		return mysaccount.Identity{}, err
	}
	// 身份快照使用账户库保存的平台，避免通过请求参数切换凭据所属服务。
	identity := mysaccount.Identity{Selection: selection, Name: record.Name, Platform: record.Platform}
	matched := false
	for _, role := range cache.Roles {
		if role.UID == selection.UID && role.Region == selection.Region {
			// 沿用首条匹配的角色资料，同时继续检查同账户是否还有其他角色。
			if !matched {
				identity.Role = role
			}
			matched = true
		} else if role.UID != "" && role.Region != "" {
			// 多角色共用账户 CK，背包接口省略身份时不能把同一份库存写给多个角色。
			identity.HasMultipleRoles = true
		}
	}
	if !matched {
		return mysaccount.Identity{}, mysaccount.SelectionError(selection.UID, selection.Region)
	}
	if credentials {
		value, err := credentialsForRecord(record)
		if err != nil {
			return mysaccount.Identity{}, err
		}
		identity.Cookie = value.Cookie
	}
	return identity, nil
}

// ResolveDefaultIdentity 每次读取最新设置，但调用方持有的结果不会随默认切换变化。
func (m *Manager) ResolveDefaultIdentity(credentials bool) (mysaccount.Identity, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	selection, err := m.defaultStore().Read()
	if err != nil {
		return mysaccount.Identity{}, err
	}
	return m.identityLocked(selection, credentials)
}

// ResolveRequestIdentity 兼容无参数旧调用，明确指定的身份永远不会回退。
func (m *Manager) ResolveRequestIdentity(query url.Values, credentials bool) (mysaccount.Identity, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	selection, err := mysaccount.RequestSelection(query, m.defaultStore().Read)
	if err != nil {
		return mysaccount.Identity{}, err
	}
	return m.identityLocked(selection, credentials)
}

// ResolveAccountIdentityByID 为旧定时任务提供账户级选择，角色使用账户缓存中的已选角色或首个角色。
func (m *Manager) ResolveAccountIdentityByID(accountID string, credentials bool) (mysaccount.Identity, error) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return mysaccount.Identity{}, errors.New("米游社账户不能为空")
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	cache, err := m.readRoleCache(accountID)
	if err != nil {
		return mysaccount.Identity{}, err
	}
	if len(cache.Roles) == 0 {
		return mysaccount.Identity{}, errors.New("指定米游社账户没有原神角色，请先刷新角色列表")
	}
	role := cache.Roles[0]
	for _, candidate := range cache.Roles {
		if candidate.IsChosen {
			role = candidate
			break
		}
	}
	return m.identityLocked(mysaccount.Selection{AccountID: accountID, UID: role.UID, Region: role.Region}, credentials)
}

// ResolveAccountIdentityBySelection 固定解析指定账户的 UID 和区服，供自动化规则保存稳定身份。
func (m *Manager) ResolveAccountIdentityBySelection(accountID, uid, region string, credentials bool) (mysaccount.Identity, error) {
	accountID, uid, region = strings.TrimSpace(accountID), strings.TrimSpace(uid), strings.TrimSpace(region)
	if accountID == "" || uid == "" || region == "" {
		return mysaccount.Identity{}, errors.New("米游社账户、UID 和区服不能为空")
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.identityLocked(mysaccount.Selection{AccountID: accountID, UID: uid, Region: region}, credentials)
}

// DefaultAccountHandler 公开默认身份与修复提示，不返回任何凭据。
func DefaultAccountHandler(c *gin.Context) {
	m, ok := managerForRequest(c)
	if !ok {
		return
	}
	// 状态查询只用本地缓存重试首次设置，不联网，也不会替换任何既有选择。
	m.mu.Lock()
	defer m.mu.Unlock()
	selection, err := m.ensureDefaultAccountLocked()
	identity := mysaccount.Identity{Selection: selection}
	if err == nil {
		identity, err = m.identityLocked(selection, false)
	}
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "success", "selection": selection, "valid": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "selection": selection, "identity": identity, "valid": true})
}

// SetDefaultAccountHandler 校验角色归属和凭据后原子保存，不触发联网或 BetterGI 同步。
func SetDefaultAccountHandler(c *gin.Context) {
	m, ok := managerForRequest(c)
	if !ok {
		return
	}
	var selection mysaccount.Selection
	if err := c.ShouldBindJSON(&selection); err != nil {
		writeManagerError(c, err, http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := m.identityLocked(selection, true); err != nil {
		writeManagerError(c, err, http.StatusBadRequest)
		return
	}
	if err := m.defaultStore().Save(selection); err != nil {
		writeManagerError(c, err, http.StatusInternalServerError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success"})
}

// ClearDefaultAccountHandler 保留旧客户端清除接口，下次自动准备时重新从本地缓存选定。
func ClearDefaultAccountHandler(c *gin.Context) {
	m, ok := managerForRequest(c)
	if !ok {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.defaultStore().Clear(); err != nil {
		writeManagerError(c, err, http.StatusInternalServerError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success"})
}
