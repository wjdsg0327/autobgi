package task

import (
	"auto-bgi/MysSignIn"
	"auto-bgi/autoLog"
	"auto-bgi/genshin/mysaccount"
	"fmt"
)

// 定时批次对象贯穿宿主生命周期，上一轮未完成时跳过新的整点触发。
var scheduledMoraleBatch mysaccount.DiaryBatch

// updateMoraleAccounts 只适配宿主账户库和现有单角色同步，批次编排由原神模块负责。
func updateMoraleAccounts() {
	manager, err := MysSignIn.DefaultManager()
	if err != nil {
		autoLog.Sugar.Errorf("定时摩拉更新无法读取账户库: %v", err)
		return
	}
	result, err := scheduledMoraleBatch.Run(mysaccount.DiaryBatchAdapter{
		Accounts: manager.DiaryAccounts,
		Roles: func(id string) ([]mysaccount.Role, error) {
			// 每轮串行联网刷新角色，新增账户和新绑定角色无需等待手动建立缓存。
			moraleSyncLock.Lock()
			defer moraleSyncLock.Unlock() // 角色列表联网也与网页旅行札记更新共用串行锁。
			// 等待串行锁期间可关闭此账户，关闭后跳过本账户的角色列表请求。
			if err := manager.CheckDiaryEnabled(id); err != nil {
				return nil, err
			}
			response, err := manager.RefreshRolesForAccount(id)
			if err == nil {
				manager.RecordDiaryAccountStatus(id, "", "")
			}
			return response.Roles, err
		},
		Sync: func(id string, role mysaccount.Role) (string, string) {
			// 角色开始前重新校验账户关系并固定 CK，删除或替换期间不能借用全局凭据。
			cookie, err := manager.ResolveAccountIdentity(mysaccount.Selection{AccountID: id, UID: role.UID, Region: role.Region})
			if err != nil {
				return "failed", err.Error()
			}
			autoLog.Sugar.Infof("定时摩拉更新开始: 账户 %s，角色 %s / %s", id, role.UID, role.Region)
			// 定时任务也登记进度，但必须等待这个角色完成后才能进入下一个。
			job, jobs, err := startMoraleJob(mysaccount.Selection{AccountID: id, UID: role.UID, Region: role.Region}, cookie, "scheduled")
			if err != nil {
				return "failed", err.Error()
			}
			result := waitMoraleJob(jobs, job.ID)
			return result.Status, result.Message
		},
		Report: func(account mysaccount.DiaryAccount, role mysaccount.Role, status, message string) {
			// 角色枚举失败也要在账户卡显示，不能继续误显示上一次角色同步成功。
			if role.UID == "" {
				manager.RecordDiaryAccountStatus(account.ID, status, message)
			}
			autoLog.Sugar.Infof("定时摩拉更新结果: 账户 %s (%s)，角色 %s / %s，状态 %s，%s",
				account.Name, account.ID, role.UID, role.Region, status, message)
		},
	})
	if err != nil {
		autoLog.Sugar.Errorf("定时摩拉更新批次失败: %v", err)
		return
	}
	if result.Busy {
		autoLog.Sugar.Warn("上一轮多账户摩拉更新尚未结束，跳过本次定时触发")
		return
	}
	autoLog.Sugar.Infof("定时摩拉更新完成: 账户 %d，角色 %d，成功 %d，失败 %d，限流 %d，跳过 %d",
		result.Accounts, result.Roles, result.Succeeded, result.Failed, result.Limited, result.Skipped)
}

// moraleAccountCheck 适配账户级开关，显式账户始终固定 ID，旧入口匹配已有米游社身份。
func moraleAccountCheck(accountID, cookie, region string) (func() error, error) {
	manager, err := MysSignIn.DefaultManager()
	if err != nil {
		return nil, err
	}
	if accountID == "" {
		// 旧调用从角色区服定位凭据平台，避免同号的国服与国际服串用开关。
		accountID, err = manager.DiaryAccountForCookie(cookie, region)
		if err != nil {
			return nil, err
		}
		if accountID == "" {
			return nil, fmt.Errorf("凭据不属于米游社账户管理中的账户")
		}
	}
	return func() error { return manager.CheckDiaryEnabled(accountID) }, nil
}
