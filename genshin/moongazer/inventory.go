package moongazer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// 背包容量与原粹树脂自然恢复规则，每八分钟恢复一点。
const (
	artifactInventoryLimit  int64 = 2700
	originalResinCap        int64 = 200
	resinRecoveryIntervalMs int64 = 480000
)

// 空库和仅有匿名快照的库都没有可供展示的背包。
var errInventoryNotFound = errors.New("望月暂无可用背包快照")

// LatestInventory 展示同一次采集的背包数据，未采集的余额保留为 null。
type LatestInventory struct {
	UID             string             `json:"uid"`
	Nickname        string             `json:"nickname"`
	SnapshotID      int64              `json:"snapshotId"`
	TakenAt         int64              `json:"takenAt"`
	Mora            *int64             `json:"mora"`
	Primogems       *int64             `json:"primogems"`
	IntertwinedFate *int64             `json:"intertwinedFate"`
	AcquaintFate    *int64             `json:"acquaintFate"`
	OriginalResin   *InventoryResin    `json:"originalResin"`
	Artifacts       InventoryArtifacts `json:"artifacts"`
}

// InventoryResin 同时保留采集值和当前值，下一点恢复时间为 Unix 毫秒。
type InventoryResin struct {
	Value         int64  `json:"value"`
	SnapshotValue int64  `json:"snapshotValue"`
	Max           int64  `json:"max"`
	Estimated     bool   `json:"estimated"`
	NextAt        *int64 `json:"nextAt"`
}

// InventoryArtifacts 使用快照摘要中的圣遗物总数。
type InventoryArtifacts struct {
	Count int64  `json:"count"`
	Limit int64  `json:"limit"`
	Text  string `json:"text"`
}

// LatestInventory 沿用快照列表的增量合并、旧版补算和排序，取首个有效账号。
func (s *Store) LatestInventory(ctx context.Context, now int64) (*LatestInventory, error) {
	snapshots, err := s.Snapshots(ctx)
	if err != nil {
		return nil, err
	}
	var snap *Snapshot
	for i := range snapshots {
		if uid := snapshots[i].UID; uid != nil && *uid > 0 {
			snap = &snapshots[i]
			break
		}
	}
	if snap == nil {
		return nil, errInventoryNotFound
	}

	// 摘要独立于原文保留，原文已清理时不从更早的快照补值。
	result := &LatestInventory{
		UID:        strconv.FormatInt(*snap.UID, 10),
		SnapshotID: snap.ID,
		TakenAt:    snap.TakenAt,
		Mora:       snap.Summary.Mora,
		Primogems:  snap.Summary.Primogems,
		Artifacts: InventoryArtifacts{
			Count: snap.Summary.Artifacts,
			Limit: artifactInventoryLimit,
			Text:  fmt.Sprintf("%d/%d", snap.Summary.Artifacts, artifactInventoryLimit),
		},
	}
	if !snap.HasRaw {
		return result, nil
	}

	// 导出时可能刚好清理了原文；增量重放或校验失败则原样返回错误。
	raw, err := s.Export(ctx, snap.ID)
	if err != nil {
		return nil, err
	}
	if raw == nil {
		return result, nil
	}
	var parsed botSnapshot
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("解析望月快照失败：%w", err)
	}
	result.Nickname = strings.TrimSpace(parsed.Player.text("nickname"))
	result.IntertwinedFate = parsed.materialBalance("IntertwinedFate", "intertwinedFate")
	result.AcquaintFate = parsed.materialBalance("AcquaintFate", "acquaintFate")
	result.OriginalResin = parsed.originalResin(now)
	return result, nil
}

// materialBalance 供两种缘复用，按来源优先级读取余额，显式零值也直接返回。
func (raw botSnapshot) materialBalance(key, playerKey string) *int64 {
	for _, source := range []botObject{raw.GIMaterials, raw.Materials, raw.Player} {
		if v, ok := source.integer(key); ok {
			v = max(0, v)
			return &v
		}
	}
	if v, ok := raw.Player.integer(playerKey); ok {
		v = max(0, v)
		return &v
	}
	// 仅非空材料表中的缺项视为零；没有材料数据时保留 nil，表示余额未知。
	if len(raw.GIMaterials) > 0 || len(raw.Materials) > 0 {
		return new(int64)
	}
	return nil
}

// originalResin 仅任务中的有效树脂数量能配合恢复时间推算，其他来源只展示采集值。
func (raw botSnapshot) originalResin(now int64) *InventoryResin {
	r := raw.Tasks.obj("resin")
	v, fromTask := r.integer("value")
	ok := fromTask
	if !ok {
		v, ok = raw.GIMaterials.integer("OriginalResin")
	}
	if !ok {
		v, ok = raw.Materials.integer("OriginalResin")
	}
	if !ok {
		v, ok = raw.Player.integer("resin")
	}
	if !ok {
		return nil
	}

	// 已满或溢出的树脂保留原值，只有自然恢复的结果受上限约束。
	v = max(0, v)
	resin := &InventoryResin{Value: v, SnapshotValue: v, Max: originalResinCap}
	if !fromTask || v >= originalResinCap {
		return resin
	}
	nextAt, ok := r.ms("nextAt")
	if !ok {
		return resin
	}
	if nextAt <= now {
		// 到期即恢复一点；先短路排除时间差溢出，再判断剩余周期是否足够回满。
		remaining := originalResinCap - v
		if (nextAt < 0 && now > math.MaxInt64+nextAt) || (now-nextAt)/resinRecoveryIntervalMs >= remaining-1 {
			resin.Value = originalResinCap
			resin.Estimated = true
			return resin
		}
		elapsedSteps := (now - nextAt) / resinRecoveryIntervalMs
		resin.Value = v + 1 + elapsedSteps
		resin.Estimated = true
		nextAt += (elapsedSteps + 1) * resinRecoveryIntervalMs
	}
	resin.NextAt = &nextAt
	return resin
}

// latestInventory 只允许读取共享配置中的望月目录，避免客户端指定数据源。
func (cfg *projectConfig) latestInventory() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		// 逐个检查重复参数，防止首个空值掩盖后续路径。
		for _, p := range c.QueryArray("path") {
			if strings.TrimSpace(p) != "" {
				c.JSON(http.StatusBadRequest, gin.H{"code": "INVALID_QUERY", "error": "该接口不支持指定 path 参数"})
				return
			}
		}

		// 配置库和望月只读库共用请求上下文，读取结束后释放连接。
		ctx := c.Request.Context()
		dir, err := cfg.configuredDir(ctx)
		if err != nil {
			inventoryError(c, err)
			return
		}
		store, err := Open(ctx, dir)
		if err != nil {
			inventoryError(c, err)
			return
		}
		defer store.Close()
		result, err := store.LatestInventory(ctx, time.Now().UnixMilli())
		if err != nil {
			inventoryError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": result})
	}
}

// inventoryError 区分无快照和望月未就绪，其他读取错误的详情只写入服务端日志。
func inventoryError(c *gin.Context, err error) {
	var invalidDir desktopDirectoryError
	switch {
	case errors.Is(err, errInventoryNotFound):
		c.JSON(http.StatusNotFound, gin.H{"code": "SNAPSHOT_NOT_FOUND", "error": errInventoryNotFound.Error()})
	case errors.As(err, &invalidDir), errors.Is(err, errDatabaseMissing):
		c.JSON(http.StatusServiceUnavailable, gin.H{"code": "MOONGAZER_NOT_READY", "error": err.Error()})
	default:
		log.Printf("读取望月最新背包数据失败：%v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"code": "MOONGAZER_READ_FAILED", "error": "读取望月最新背包数据失败"})
	}
}
