package MysSignIn

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"auto-bgi/genshin/mysaccount"
	"gorm.io/gorm"
)

// GachaSyncTarget 是抽卡记录同步流程可安全展示的账户角色信息。
type GachaSyncTarget struct {
	AccountID   string `json:"account_id"`
	AccountName string `json:"account_name"`
	UID         string `json:"uid"`
	Nickname    string `json:"nickname"`
	Region      string `json:"region"`
	RegionName  string `json:"region_name"`
}

// ResolveGachaWishURL 验证账户和缓存角色归属后签发该角色的祈愿查询 URL。
func (m *Manager) ResolveGachaWishURL(ctx context.Context, accountID, uid, region string) (string, error) {
	if ctx == nil {
		return "", errors.New("抽卡记录授权缺少请求上下文")
	}
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("抽卡记录授权已取消：%w", err)
	}
	accountID, uid, region = strings.TrimSpace(accountID), strings.TrimSpace(uid), strings.TrimSpace(region)
	if accountID == "" || uid == "" {
		return "", errors.New("米游社账户 ID 和原神角色 UID 不能为空")
	}

	// 读锁保护账户快照、设备信息和角色缓存的一致性，网络请求在释放锁后执行。
	m.mu.RLock()
	record, _, mapping, err := m.readAccount(accountID)
	if err != nil {
		m.mu.RUnlock()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", errors.New("指定的米游社账户不存在")
		}
		return "", fmt.Errorf("读取米游社账户失败：%w", err)
	}
	if record.Platform == mysaccount.PlatformOS {
		m.mu.RUnlock()
		return "", errors.New("国际服账户暂不支持抽卡记录直连授权")
	}
	if strings.TrimSpace(record.SToken) == "" || strings.TrimSpace(record.SToken) == "StokenError" {
		m.mu.RUnlock()
		return "", errors.New("该米游社账户没有可用的 SToken，请重新登录")
	}
	cache, err := m.readRoleCache(accountID)
	if err != nil {
		m.mu.RUnlock()
		return "", fmt.Errorf("读取账户原神角色缓存失败：%w", err)
	}
	var matched *mysaccount.Role
	for index := range cache.Roles {
		role := &cache.Roles[index]
		if role.UID != uid || role.Region == "" || mysaccount.IsOverseasRegion(role.Region) || (role.GameBiz != "" && role.GameBiz != "hk4e_cn") {
			continue
		}
		if region != "" && role.Region != region {
			continue
		}
		if matched != nil && region == "" && matched.Region != role.Region {
			m.mu.RUnlock()
			return "", errors.New("该 UID 在账户角色缓存中对应多个区服，请明确指定 region")
		}
		matched = role
	}
	if matched == nil {
		m.mu.RUnlock()
		if region == "" {
			return "", mysaccount.SelectionError(uid, "")
		}
		return "", mysaccount.SelectionError(uid, region)
	}
	device := mapValue(mapping, "device")
	request := mysaccount.GenAuthKeyRequest{
		SToken:   record.SToken,
		MID:      record.MID,
		UID:      record.UID,
		DeviceID: stringValue(device, "id"),
		DeviceFP: stringValue(device, "fp"),
		GameUID:  matched.UID,
		Region:   matched.Region,
	}
	m.mu.RUnlock()

	return mysaccount.GenAuthKey(ctx, request)
}

// ListValidGachaRoles 返回具有有效 SToken 的国服账户下全部非国际服原神角色。
func (m *Manager) ListValidGachaRoles(ctx context.Context) ([]GachaSyncTarget, error) {
	if ctx == nil {
		return nil, errors.New("查询抽卡记录同步角色缺少请求上下文")
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("查询抽卡记录同步角色已取消：%w", err)
	}

	// 读锁覆盖账户记录和各角色缓存读取，整个结果不包含任何 Cookie 或 SToken。
	m.mu.RLock()
	defer m.mu.RUnlock()
	records, err := m.listRecords()
	if err != nil {
		return nil, fmt.Errorf("读取米游社账户列表失败：%w", err)
	}
	targets := make([]GachaSyncTarget, 0)
	for _, record := range records {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("查询抽卡记录同步角色已取消：%w", err)
		}
		if record.Platform == mysaccount.PlatformOS || strings.TrimSpace(record.SToken) == "" || strings.TrimSpace(record.SToken) == "StokenError" {
			continue
		}
		cache, err := m.readRoleCache(record.ID)
		if err != nil {
			// 单个角色缓存损坏不影响其他账户的有效同步目标。
			continue
		}
		for _, role := range cache.Roles {
			if strings.TrimSpace(role.UID) == "" || strings.TrimSpace(role.Region) == "" || mysaccount.IsOverseasRegion(role.Region) || (role.GameBiz != "" && role.GameBiz != "hk4e_cn") {
				continue
			}
			targets = append(targets, GachaSyncTarget{
				AccountID: record.ID, AccountName: record.Name, UID: role.UID,
				Nickname: role.Nickname, Region: role.Region, RegionName: role.RegionName,
			})
		}
	}
	return targets, nil
}
