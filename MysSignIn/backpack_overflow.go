package MysSignIn

import (
	"auto-bgi/genshin/mysaccount"
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// BackpackOverflow 仅适配账户库和角色关系，数量筛选与缓存状态判断由原神业务模块负责。
func (m *Manager) BackpackOverflow() (mysaccount.BackpackOverflowReport, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	// 不查询签到日志，不依赖默认账户、签到开关、摩拉开关或当前 CK 的有效性。
	records, err := m.listRecords()
	if err != nil {
		return mysaccount.BackpackOverflowReport{}, err
	}
	sources := make([]mysaccount.BackpackOverflowSource, 0, len(records))
	for _, record := range records {
		source := mysaccount.BackpackOverflowSource{
			AccountID: record.ID, Name: record.Name, Platform: record.Platform, UIDMasked: record.UIDMasked,
		}
		cache, err := m.readRoleCache(record.ID)
		if err != nil {
			source.RolesError = "角色缓存读取失败，请在米游社账户管理刷新角色"
		} else {
			source.Roles = cache.Roles
		}
		sources = append(sources, source)
	}
	// 校验与读取期间持有同一读锁，删除或替换不能让本次汇总借用其他账户的身份。
	return mysaccount.BuildBackpackOverflow(sources, func(selection mysaccount.Selection) error {
		_, err := m.identityLocked(selection, false)
		return err
	}, time.Now()), nil
}

// RefreshBackpackOverflow 先在读锁内取得全部账户的本地快照，再逐个解析角色凭据并同步库存。
func (m *Manager) RefreshBackpackOverflow(ctx context.Context, force bool) (mysaccount.BackpackOverflowReport, error) {
	report, err := m.BackpackOverflow()
	if err != nil {
		return report, err
	}
	// 凭据解析使用短读锁，耗时的上游请求不会阻塞账户配置的读取或修改。
	err = report.Refresh(ctx, force, func(selection mysaccount.Selection) (mysaccount.Identity, error) {
		return m.ResolveAccountIdentityBySelection(selection.AccountID, selection.UID, selection.Region, true)
	})
	return report, err
}

// BackpackOverflowHandler 返回全部账户的分组快照，单个账户或角色的错误在组内展示。
func BackpackOverflowHandler(c *gin.Context) {
	manager, ok := managerForRequest(c)
	if !ok {
		return
	}
	result, err := manager.BackpackOverflow()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "读取米游社账户失败，请稍后重试"})
		return
	}
	c.JSON(http.StatusOK, result)
}

// RefreshBackpackOverflowHandler 供弹窗自动补齐过期背包或手动刷新所有可同步角色。
func RefreshBackpackOverflowHandler(c *gin.Context) {
	var request struct {
		Force bool `json:"force"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "溢出检查刷新参数格式错误"})
		return
	}
	manager, ok := managerForRequest(c)
	if !ok {
		return
	}
	// 浏览器关闭弹窗时可中止同步；单个角色的失败原因随其快照返回。
	ctx := c.Request.Context()
	result, err := manager.RefreshBackpackOverflow(ctx, request.Force)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "读取米游社账户失败，请稍后重试"})
		return
	}
	c.JSON(http.StatusOK, result)
}
