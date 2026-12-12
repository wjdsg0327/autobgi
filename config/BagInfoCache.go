package config

import (
	"auto-bgi/autoLog"
	"auto-bgi/genshin/mysaccount"
	"time"
)

// ChildNode 沿用旧页面协议，实际业务实现在原神模块。
type ChildNode = mysaccount.ChildNode

// RegisterBagInfoCacheStore 仅适配数据库和日志，避免原神模块反向依赖宿主。
func RegisterBagInfoCacheStore(load func(string) (string, error), save func(string, string) error) {
	mysaccount.RegisterBagInfoCacheStore(load, save)
	mysaccount.RegisterBagInfoWarning(func(format string, args ...interface{}) {
		if autoLog.Sugar != nil {
			autoLog.Sugar.Warnf(format, args...)
		}
	})
}

// GetBagInfoForIdentity 为记录任务固定缓存与联网身份，避免写库时重新读取默认设置。
func GetBagInfoForIdentity(identity mysaccount.Identity) (map[string][]ChildNode, map[string]int64, error) {
	return mysaccount.GetBagInfoWithCache(identity, func() (map[string][]ChildNode, map[string]int64, error) { return mysaccount.FetchBackpack(identity) }, time.Now)
}

// GetReportedBagInfoForIdentity 为自动化保留接口已报告的数量，材料目录中的缺项作未知处理。
func GetReportedBagInfoForIdentity(identity mysaccount.Identity, forceRefresh bool) (map[string][]ChildNode, map[string]int64, error) {
	return mysaccount.GetReportedBagInfo(identity, forceRefresh)
}

// GetBagInfo 保留旧调用协议，失败返回未知数据，绝不读取无身份的公共缓存。
func GetBagInfo() (map[string][]ChildNode, map[string]int64) {
	_, groups, counts, err := DefaultBagInfo()
	if err != nil && autoLog.Sugar != nil {
		autoLog.Sugar.Warnf("读取默认账户背包失败: %v", err)
	}
	return groups, counts
}

// DefaultBagInfo 同时返回数据所属角色，调用方写库时必须使用该角色。
func DefaultBagInfo() (GameRoleInfo, map[string][]ChildNode, map[string]int64, error) {
	identity, err := mysaccount.DefaultIdentity(true)
	if err != nil {
		return GameRoleInfo{}, nil, nil, err
	}
	groups, counts, err := GetBagInfoForIdentity(identity)
	return GameRoleFromIdentity(identity), groups, counts, err
}
