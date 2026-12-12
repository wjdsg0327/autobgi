package CharacterPlanService

import (
	"auto-bgi/models"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/gin-gonic/gin"
)

// recalculationGroups 根据现有计划和历史同步涉及的配置组重算，计划已全部删除时仍能清理残留。
func recalculationGroups(plans []models.CharacterPlan) (map[string]bool, error) {
	groups := map[string]bool{}
	for _, plan := range plans {
		group, err := canonicalGroupName(plan.RankedGroup)
		if err != nil {
			return nil, err
		}
		groups[group] = true
	}
	// 逐条读取备份的组名，避免一次把全部文件快照载入内存；不扫描用户未交给计划管理的其他组。
	rows, err := models.DB.Model(&models.CharacterPlanSyncRecord{}).Select("files_json").Rows()
	if err != nil {
		return nil, fmt.Errorf("读取培养配置组记录失败：%w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var files []struct {
			Group string `json:"group"`
		}
		if err := json.Unmarshal([]byte(raw), &files); err != nil {
			return nil, fmt.Errorf("培养配置组备份信息无效，请检查同步记录：%w", err)
		}
		for _, file := range files {
			group, err := canonicalGroupName(file.Group)
			// 用户已主动删除的历史配置组不再重建；现有计划绑定的缺失文件已在前面拒绝。
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			groups[group] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(groups) == 0 {
		return nil, fmt.Errorf("暂无需要重算的培养配置组")
	}
	return groups, nil
}

// Recalculate 使用当前剩余计划重算已有培养配置，仍须经过预览、版本核对与备份。
func Recalculate(c *gin.Context) { applyWorkbench(c, "recalculate") }
