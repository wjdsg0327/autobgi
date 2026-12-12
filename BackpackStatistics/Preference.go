package BackpackStatistics

import (
	"auto-bgi/auth"
	"auto-bgi/models"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const defaultBagStatisticsSortMode = "custom"

var validBagStatisticsSortModes = map[string]struct{}{
	"recent": {},
	"change": {},
	"name":   {},
	"custom": {},
}

type bagStatisticsViewPreferenceData struct {
	SortMode             string   `json:"sortMode"`
	MaterialNames        []string `json:"materialNames"`
	FollowedMaterialKeys []string `json:"followedMaterialKeys"`
}

type updateBagStatisticsViewPreferenceRequest struct {
	SortMode             *string   `json:"sortMode"`
	MaterialNames        *[]string `json:"materialNames"`
	FollowedMaterialKeys *[]string `json:"followedMaterialKeys"`
}

// ReadFollowedMaterialKeys 只读指定用户的关注材料，供无页面请求的定时汇报复用。
func ReadFollowedMaterialKeys(userKey string) ([]string, error) {
	if models.DB == nil {
		return nil, errors.New("读取关注材料失败: 数据库尚未初始化")
	}

	// 仅读取关注字段，不让旧排序配置损坏影响汇报，也不创建缺省偏好记录。
	var preference models.BagStatisticsViewPreference
	err := models.DB.Select("followed_material_json").Where("user_key = ?", userKey).Take(&preference).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return []string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取关注材料失败: %w", err)
	}

	// 历史空字段与显式空列表都表示没有关注，清理规则与页面接口保持一致。
	materialKeys := []string{}
	if strings.TrimSpace(preference.FollowedMaterialJSON) != "" {
		if err := json.Unmarshal([]byte(preference.FollowedMaterialJSON), &materialKeys); err != nil {
			return nil, fmt.Errorf("关注材料配置数据无效: %w", err)
		}
	}
	return normalizeBagStatisticsMaterialKeys(materialKeys), nil
}

// GetViewPreferenceService 读取当前用户的背包统计视图偏好。
func GetViewPreferenceService(context *gin.Context) {
	userKey := auth.GetAuthUserKey(context)
	var preference models.BagStatisticsViewPreference
	err := models.DB.Where("user_key = ?", userKey).First(&preference).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		context.JSON(http.StatusOK, gin.H{
			"code": 200,
			"data": defaultBagStatisticsViewPreferenceData(),
		})
		return
	}
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{
			"code":  500,
			"error": "读取背包统计视图偏好失败",
		})
		return
	}

	data, err := buildBagStatisticsViewPreferenceData(preference)
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{
			"code":  500,
			"error": "背包统计视图偏好数据无效",
		})
		return
	}

	context.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": data,
	})
}

// UpdateViewPreferenceService 部分更新当前用户的背包统计视图偏好。
func UpdateViewPreferenceService(context *gin.Context) {
	var request updateBagStatisticsViewPreferenceRequest
	if err := context.ShouldBindJSON(&request); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{
			"code":  400,
			"error": "请求参数无效",
		})
		return
	}
	if request.SortMode == nil && request.MaterialNames == nil && request.FollowedMaterialKeys == nil {
		context.JSON(http.StatusBadRequest, gin.H{
			"code":  400,
			"error": "至少需要提供一种排序或关注偏好",
		})
		return
	}

	updates := make(map[string]interface{}, 3)
	if request.SortMode != nil {
		sortMode := strings.TrimSpace(*request.SortMode)
		if !isValidBagStatisticsSortMode(sortMode) {
			context.JSON(http.StatusBadRequest, gin.H{
				"code":  400,
				"error": "排序方式无效",
			})
			return
		}
		updates["sort_mode"] = sortMode
	}
	if request.MaterialNames != nil {
		materialNames := normalizeBagStatisticsMaterialNames(*request.MaterialNames)
		materialOrderJSON, err := json.Marshal(materialNames)
		if err != nil {
			context.JSON(http.StatusInternalServerError, gin.H{
				"code":  500,
				"error": "保存材料排序失败",
			})
			return
		}
		updates["material_order_json"] = string(materialOrderJSON)
	}
	if request.FollowedMaterialKeys != nil {
		// 关注项按来源和材料名组成的稳定 key 保存，去重后保持用户选择顺序。
		followedMaterialKeys := normalizeBagStatisticsMaterialKeys(*request.FollowedMaterialKeys)
		followedMaterialJSON, err := json.Marshal(followedMaterialKeys)
		if err != nil {
			context.JSON(http.StatusInternalServerError, gin.H{
				"code":  500,
				"error": "保存材料关注失败",
			})
			return
		}
		updates["followed_material_json"] = string(followedMaterialJSON)
	}

	userKey := auth.GetAuthUserKey(context)
	var preference models.BagStatisticsViewPreference
	err := models.DB.Transaction(func(transaction *gorm.DB) error {
		defaults := models.BagStatisticsViewPreference{
			UserKey:              userKey,
			SortMode:             defaultBagStatisticsSortMode,
			MaterialOrderJSON:    "[]",
			FollowedMaterialJSON: "[]",
		}
		if err := transaction.Where("user_key = ?", userKey).
			Attrs(defaults).
			FirstOrCreate(&preference).Error; err != nil {
			return err
		}
		if err := transaction.Model(&models.BagStatisticsViewPreference{}).
			Where("user_key = ?", userKey).
			Updates(updates).Error; err != nil {
			return err
		}
		return transaction.Where("user_key = ?", userKey).First(&preference).Error
	})
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{
			"code":  500,
			"error": "保存背包统计视图偏好失败",
		})
		return
	}

	data, err := buildBagStatisticsViewPreferenceData(preference)
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{
			"code":  500,
			"error": "背包统计视图偏好数据无效",
		})
		return
	}

	context.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": data,
	})
}

func defaultBagStatisticsViewPreferenceData() bagStatisticsViewPreferenceData {
	return bagStatisticsViewPreferenceData{
		SortMode:             defaultBagStatisticsSortMode,
		MaterialNames:        []string{},
		FollowedMaterialKeys: []string{},
	}
}

func buildBagStatisticsViewPreferenceData(preference models.BagStatisticsViewPreference) (bagStatisticsViewPreferenceData, error) {
	sortMode := strings.TrimSpace(preference.SortMode)
	if !isValidBagStatisticsSortMode(sortMode) {
		return bagStatisticsViewPreferenceData{}, errors.New("排序方式无效")
	}

	materialNames := []string{}
	if strings.TrimSpace(preference.MaterialOrderJSON) != "" {
		if err := json.Unmarshal([]byte(preference.MaterialOrderJSON), &materialNames); err != nil {
			return bagStatisticsViewPreferenceData{}, err
		}
	}
	followedMaterialKeys := []string{}
	if strings.TrimSpace(preference.FollowedMaterialJSON) != "" {
		if err := json.Unmarshal([]byte(preference.FollowedMaterialJSON), &followedMaterialKeys); err != nil {
			return bagStatisticsViewPreferenceData{}, err
		}
	}
	return bagStatisticsViewPreferenceData{
		SortMode:             sortMode,
		MaterialNames:        normalizeBagStatisticsMaterialNames(materialNames),
		FollowedMaterialKeys: normalizeBagStatisticsMaterialKeys(followedMaterialKeys),
	}, nil
}

func isValidBagStatisticsSortMode(sortMode string) bool {
	_, ok := validBagStatisticsSortModes[sortMode]
	return ok
}

func normalizeBagStatisticsMaterialNames(materialNames []string) []string {
	normalized := make([]string, 0, len(materialNames))
	seen := make(map[string]struct{}, len(materialNames))
	for _, materialName := range materialNames {
		materialName = strings.TrimSpace(materialName)
		if materialName == "" {
			continue
		}
		if _, ok := seen[materialName]; ok {
			continue
		}
		seen[materialName] = struct{}{}
		normalized = append(normalized, materialName)
	}
	return normalized
}

// normalizeBagStatisticsMaterialKeys 清理并去重关注材料 key，避免空值和重复值污染用户偏好。
func normalizeBagStatisticsMaterialKeys(materialKeys []string) []string {
	normalized := make([]string, 0, len(materialKeys))
	seen := make(map[string]struct{}, len(materialKeys))
	for _, materialKey := range materialKeys {
		materialKey = strings.TrimSpace(materialKey)
		if materialKey == "" {
			continue
		}
		if _, ok := seen[materialKey]; ok {
			continue
		}
		seen[materialKey] = struct{}{}
		normalized = append(normalized, materialKey)
	}
	return normalized
}
