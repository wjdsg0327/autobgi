package GachaLog

import (
	"context"
	"errors"
	"net/http"
	"time"

	"auto-bgi/MysSignIn"
	"auto-bgi/models"

	"github.com/gin-gonic/gin"
)

// mysGachaSyncInterval 控制连续角色同步请求之间的最短间隔。
const mysGachaSyncInterval = 600 * time.Millisecond

// SyncMysAll 按顺序同步米游社管理器中全部有效的原神角色。
func SyncMysAll(c *gin.Context) {
	ctx := c.Request.Context()
	manager, err := MysSignIn.DefaultManager()
	if err != nil {
		respondError(c, http.StatusServiceUnavailable, "MYS_MANAGER_UNAVAILABLE", "米游社账户管理模块尚未就绪")
		return
	}
	targets, err := manager.ListValidGachaRoles(ctx)
	if err != nil {
		if ctx.Err() != nil {
			respondKnownError(c, ctx.Err())
			return
		}
		respondError(c, http.StatusInternalServerError, "MYS_GACHA_TARGETS_FAILED", "读取米游社原神角色失败")
		return
	}
	if len(targets) == 0 {
		respondError(c, http.StatusUnprocessableEntity, "NO_VALID_MYS_GACHA_TARGETS", "未找到已配置 SK 且包含原神角色的国服米游社账户")
		return
	}

	// 每次同步共用数据库服务，角色之间按固定间隔串行执行。
	service := NewService(models.DB)
	result := BatchSyncResult{
		TotalTargets: len(targets),
		Items:        make([]BatchSyncItem, 0, len(targets)),
	}
	for index, target := range targets {
		if ctx.Err() != nil {
			respondKnownError(c, ctx.Err())
			return
		}
		item := syncMysGachaTarget(ctx, manager, service, target)
		result.Items = append(result.Items, item)
		result.Added += item.Added
		if item.Success {
			result.SuccessCount++
		} else {
			result.FailedCount++
			if ctx.Err() != nil {
				respondKnownError(c, ctx.Err())
				return
			}
		}
		if index+1 < len(targets) {
			if err := waitMysGachaSync(ctx); err != nil {
				respondKnownError(c, err)
				return
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": result})
}

// syncMysGachaTarget 完成单个角色的链接解析、客户端创建与记录同步。
func syncMysGachaTarget(ctx context.Context, manager *MysSignIn.Manager, service *Service, target MysSignIn.GachaSyncTarget) BatchSyncItem {
	item := BatchSyncItem{
		AccountID:   target.AccountID,
		AccountName: target.AccountName,
		UID:         target.UID,
		Nickname:    target.Nickname,
		Region:      target.Region,
	}
	wishURL, err := manager.ResolveGachaWishURL(ctx, target.AccountID, target.UID, target.Region)
	if err != nil {
		return failedMysGachaItem(item, err, "MYS_GACHA_URL_FAILED", "获取米游社祈愿链接失败")
	}
	client, err := NewHTTPClient(wishURL)
	if err != nil {
		return failedMysGachaItem(item, err, "INVALID_WISH_URL", "米游社返回的祈愿链接无效")
	}
	syncResult, err := service.Sync(ctx, client)
	item.Added = syncResult.Added
	item.Total = syncResult.Total
	item.Partial = syncResult.Partial
	if err != nil {
		return failedMysGachaItem(item, err, "GACHA_SYNC_FAILED", "抽卡记录同步失败")
	}
	item.Success = true
	return item
}

// failedMysGachaItem 将错误转换为面向调用方的稳定错误码和中文提示。
func failedMysGachaItem(item BatchSyncItem, err error, fallbackCode, fallbackMessage string) BatchSyncItem {
	item.Success = false
	item.ErrorCode = fallbackCode
	item.Message = fallbackMessage
	var typed *gachaError
	if errors.As(err, &typed) {
		item.ErrorCode = gachaErrorCode(err)
		item.Message = safeGachaMessage(err)
	}
	return item
}

// waitMysGachaSync 在批量角色间隔中响应请求取消，避免延迟阻塞退出。
func waitMysGachaSync(ctx context.Context) error {
	timer := time.NewTimer(mysGachaSyncInterval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
