package menu

import (
	"auto-bgi/ScriptGroup"
	"auto-bgi/auth"
	"auto-bgi/models"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type scriptGroupPreferenceRequest struct {
	GroupName string `json:"groupName"`
	Favorite  *bool  `json:"favorite"`
	Sort      *int   `json:"sort"`
}

type scriptGroupOrderRequest struct {
	GroupNames []string `json:"groupNames"`
}

type scriptGroupCategoriesRequest struct {
	GroupName   string   `json:"groupName"`
	GroupNames  []string `json:"groupNames"`
	CategoryIDs []uint   `json:"categoryIds"`
	Mode        string   `json:"mode"`
}

type scriptGroupCollectionRequest struct {
	Kind    string          `json:"kind"`
	Name    string          `json:"name"`
	Color   string          `json:"color"`
	Members json.RawMessage `json:"members"`
}

type scriptGroupCollectionOrderRequest struct {
	Kind string `json:"kind"`
	IDs  []uint `json:"ids"`
}

type scriptGroupMigrationRequest struct {
	QuickSets      []scriptGroupMigrationQuickSet `json:"quickSets"`
	LastStartTimes map[string]json.RawMessage     `json:"lastStartTimes"`
}

type scriptGroupMigrationQuickSet struct {
	Name    string   `json:"name"`
	Members []string `json:"members"`
}

type scriptGroupCollectionMemberDTO struct {
	GroupName string `json:"groupName"`
	Sort      int    `json:"sort"`
	Exists    bool   `json:"exists"`
}

type scriptGroupCollectionDTO struct {
	ID        uint                             `json:"id"`
	Kind      string                           `json:"kind"`
	Name      string                           `json:"name"`
	Color     string                           `json:"color"`
	Sort      int                              `json:"sort"`
	Members   []scriptGroupCollectionMemberDTO `json:"members"`
	CreatedAt time.Time                        `json:"createdAt"`
	UpdatedAt time.Time                        `json:"updatedAt"`
}

// RegisterScriptGroupWorkspaceRoutes 注册配置组工作台接口。
func RegisterScriptGroupWorkspaceRoutes(router *gin.RouterGroup) {
	router.GET("/workspace", GetScriptGroupWorkspace)
	router.PUT("/workspace/groupPreference", SaveScriptGroupPreference)
	router.POST("/workspace/groupOrder", SaveScriptGroupOrder)
	router.PUT("/workspace/groupCategories", SaveScriptGroupCategories)
	router.POST("/workspace/collections", CreateScriptGroupCollection)
	router.PUT("/workspace/collections/:id", UpdateScriptGroupCollection)
	router.DELETE("/workspace/collections/:id", DeleteScriptGroupCollection)
	router.POST("/workspace/collections/reorder", ReorderScriptGroupCollections)
	router.PUT("/workspace/settings", SaveScriptGroupWorkspaceSettings)
	router.POST("/workspace/migrate", MigrateScriptGroupWorkspace)
}

func scriptGroupWorkspaceSuccess(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": data})
}

func scriptGroupWorkspaceError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"code": status, "error": message})
}

// GetScriptGroupWorkspace 返回配置组摘要和当前用户的工作台数据。
func GetScriptGroupWorkspace(c *gin.Context) {
	summaries, err := ScriptGroup.ListGroupSummaries()
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "读取配置组失败: "+err.Error())
		return
	}

	userKey := auth.GetAuthUserKey(c)
	preferences, err := listScriptGroupPreferences(userKey)
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "读取配置组偏好失败")
		return
	}

	collections, err := listScriptGroupCollections(userKey)
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "读取配置组集合失败")
		return
	}

	runtimes, err := listScriptGroupRuntimes()
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "读取配置组运行时间失败")
		return
	}

	settings, err := readScriptGroupWorkspaceSettings(userKey)
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "读取工作台设置失败")
		return
	}

	preferenceMap := make(map[string]models.ScriptGroupPreference, len(preferences))
	for _, preference := range preferences {
		preferenceMap[preference.GroupName] = preference
	}
	runtimeMap := make(map[string]time.Time, len(runtimes))
	for _, runtime := range runtimes {
		runtimeMap[runtime.GroupName] = runtime.LastStartedAt
	}
	categoryMap := make(map[string][]uint)
	for _, collection := range collections {
		if collection.Kind != models.ScriptGroupCollectionKindCategory {
			continue
		}
		for _, member := range collection.Members {
			categoryMap[member.GroupName] = append(categoryMap[member.GroupName], collection.ID)
		}
	}

	existsSet := make(map[string]bool, len(summaries))
	for index := range summaries {
		summary := &summaries[index]
		existsSet[summary.Name] = true
		if preference, ok := preferenceMap[summary.Name]; ok {
			summary.Favorite = preference.Favorite
			summary.Sort = preference.Sort
		}
		if categoryIDs := categoryMap[summary.Name]; len(categoryIDs) > 0 {
			summary.CategoryIDs = append([]uint(nil), categoryIDs...)
		}
		if lastStartedAt, ok := runtimeMap[summary.Name]; ok {
			lastStartedAtCopy := lastStartedAt
			summary.LastStartedAt = &lastStartedAtCopy
		}
	}

	sort.SliceStable(summaries, func(i, j int) bool {
		if summaries[i].Sort != summaries[j].Sort {
			return summaries[i].Sort < summaries[j].Sort
		}
		return strings.ToLower(summaries[i].Name) < strings.ToLower(summaries[j].Name)
	})

	categories := make([]scriptGroupCollectionDTO, 0)
	quickSets := make([]scriptGroupCollectionDTO, 0)
	for _, collection := range collections {
		dto := buildScriptGroupCollectionDTO(collection, existsSet)
		switch collection.Kind {
		case models.ScriptGroupCollectionKindCategory:
			categories = append(categories, dto)
		case models.ScriptGroupCollectionKindQuickSet:
			quickSets = append(quickSets, dto)
		}
	}

	scriptGroupWorkspaceSuccess(c, gin.H{
		"groups":     summaries,
		"categories": categories,
		"quickSets":  quickSets,
		"settings":   settings,
	})
}

func listScriptGroupPreferences(userKey string) ([]models.ScriptGroupPreference, error) {
	var preferences []models.ScriptGroupPreference
	err := models.DB.Where("user_key = ?", userKey).Find(&preferences).Error
	return preferences, err
}

func listScriptGroupCollections(userKey string) ([]models.ScriptGroupCollection, error) {
	var collections []models.ScriptGroupCollection
	err := models.DB.Where("user_key = ?", userKey).
		Order("kind asc").
		Order("sort asc").
		Order("id asc").
		Preload("Members", func(db *gorm.DB) *gorm.DB {
			return db.Order("sort asc").Order("id asc")
		}).
		Find(&collections).Error
	return collections, err
}

func listScriptGroupRuntimes() ([]models.ScriptGroupRuntime, error) {
	var runtimes []models.ScriptGroupRuntime
	err := models.DB.Find(&runtimes).Error
	return runtimes, err
}

func readScriptGroupWorkspaceSettings(userKey string) (map[string]interface{}, error) {
	settings := make(map[string]interface{})
	var record models.ScriptGroupWorkspaceSetting
	err := models.DB.Where("user_key = ?", userKey).First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return settings, nil
	}
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(record.SettingsJSON) == "" {
		return settings, nil
	}
	if err := json.Unmarshal([]byte(record.SettingsJSON), &settings); err != nil {
		return nil, err
	}
	return settings, nil
}

func buildScriptGroupCollectionDTO(collection models.ScriptGroupCollection, existsSet map[string]bool) scriptGroupCollectionDTO {
	members := make([]scriptGroupCollectionMemberDTO, 0, len(collection.Members))
	for _, member := range collection.Members {
		members = append(members, scriptGroupCollectionMemberDTO{
			GroupName: member.GroupName,
			Sort:      member.Sort,
			Exists:    existsSet[member.GroupName],
		})
	}
	return scriptGroupCollectionDTO{
		ID:        collection.ID,
		Kind:      collection.Kind,
		Name:      collection.Name,
		Color:     collection.Color,
		Sort:      collection.Sort,
		Members:   members,
		CreatedAt: collection.CreatedAt,
		UpdatedAt: collection.UpdatedAt,
	}
}

// SaveScriptGroupPreference 保存单个配置组的收藏或排序偏好。
func SaveScriptGroupPreference(c *gin.Context) {
	var req scriptGroupPreferenceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		scriptGroupWorkspaceError(c, http.StatusBadRequest, "请求参数无效")
		return
	}
	req.GroupName = strings.TrimSpace(req.GroupName)
	if req.GroupName == "" || (req.Favorite == nil && req.Sort == nil) {
		scriptGroupWorkspaceError(c, http.StatusBadRequest, "配置组名称和待更新字段不能为空")
		return
	}

	defaultSort, exists, err := currentScriptGroupSort(req.GroupName)
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "读取配置组失败")
		return
	}
	if !exists {
		scriptGroupWorkspaceError(c, http.StatusNotFound, "配置组不存在")
		return
	}

	userKey := auth.GetAuthUserKey(c)
	preference := models.ScriptGroupPreference{
		UserKey:   userKey,
		GroupName: req.GroupName,
		Sort:      defaultSort,
	}
	updates := make(map[string]interface{}, 3)
	if req.Favorite != nil {
		preference.Favorite = *req.Favorite
		updates["favorite"] = *req.Favorite
	}
	if req.Sort != nil {
		preference.Sort = *req.Sort
		updates["sort"] = *req.Sort
	}
	updates["updated_at"] = time.Now()
	err = models.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_key"}, {Name: "group_name"}},
		DoUpdates: clause.Assignments(updates),
	}).Create(&preference).Error
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "保存配置组偏好失败")
		return
	}
	if err := models.DB.Where("user_key = ? AND group_name = ?", userKey, req.GroupName).First(&preference).Error; err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "读取配置组偏好失败")
		return
	}

	scriptGroupWorkspaceSuccess(c, preference)
}

func currentScriptGroupSort(groupName string) (int, bool, error) {
	summaries, err := ScriptGroup.ListGroupSummaries()
	if err != nil {
		return 0, false, err
	}
	for _, summary := range summaries {
		if summary.Name == groupName {
			return summary.Sort, true, nil
		}
	}
	return 0, false, nil
}

// SaveScriptGroupOrder 保存配置组完整显示顺序，未提交的配置组追加在末尾。
func SaveScriptGroupOrder(c *gin.Context) {
	var req scriptGroupOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		scriptGroupWorkspaceError(c, http.StatusBadRequest, "请求参数无效")
		return
	}

	summaries, err := ScriptGroup.ListGroupSummaries()
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "读取配置组失败")
		return
	}
	currentSet := make(map[string]bool, len(summaries))
	for _, summary := range summaries {
		currentSet[summary.Name] = true
	}

	userKey := auth.GetAuthUserKey(c)
	preferences, err := listScriptGroupPreferences(userKey)
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "读取配置组偏好失败")
		return
	}
	preferenceMap := make(map[string]models.ScriptGroupPreference, len(preferences))
	for _, preference := range preferences {
		preferenceMap[preference.GroupName] = preference
	}
	sort.SliceStable(summaries, func(i, j int) bool {
		leftSort := summaries[i].Sort
		if preference, ok := preferenceMap[summaries[i].Name]; ok {
			leftSort = preference.Sort
		}
		rightSort := summaries[j].Sort
		if preference, ok := preferenceMap[summaries[j].Name]; ok {
			rightSort = preference.Sort
		}
		if leftSort != rightSort {
			return leftSort < rightSort
		}
		return strings.ToLower(summaries[i].Name) < strings.ToLower(summaries[j].Name)
	})

	finalOrder := make([]string, 0, len(summaries))
	seen := make(map[string]bool, len(summaries))
	for _, groupName := range req.GroupNames {
		groupName = strings.TrimSpace(groupName)
		if groupName == "" || seen[groupName] {
			continue
		}
		if !currentSet[groupName] {
			scriptGroupWorkspaceError(c, http.StatusBadRequest, "排序中包含不存在的配置组: "+groupName)
			return
		}
		seen[groupName] = true
		finalOrder = append(finalOrder, groupName)
	}
	for _, summary := range summaries {
		if !seen[summary.Name] {
			finalOrder = append(finalOrder, summary.Name)
		}
	}

	err = models.DB.Transaction(func(tx *gorm.DB) error {
		for index, groupName := range finalOrder {
			preference := models.ScriptGroupPreference{
				UserKey:   userKey,
				GroupName: groupName,
				Sort:      index,
			}
			if err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "user_key"}, {Name: "group_name"}},
				DoUpdates: clause.Assignments(map[string]interface{}{
					"sort":       index,
					"updated_at": time.Now(),
				}),
			}).Create(&preference).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "保存配置组排序失败")
		return
	}

	scriptGroupWorkspaceSuccess(c, gin.H{"groupNames": finalOrder})
}

// SaveScriptGroupCategories 按 replace、add 或 remove 模式修改分类成员关系。
func SaveScriptGroupCategories(c *gin.Context) {
	var req scriptGroupCategoriesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		scriptGroupWorkspaceError(c, http.StatusBadRequest, "请求参数无效")
		return
	}
	req.GroupName = strings.TrimSpace(req.GroupName)
	req.Mode = strings.ToLower(strings.TrimSpace(req.Mode))
	if req.Mode == "" {
		req.Mode = "replace"
	}
	groupNames := normalizeScriptGroupNames(req.GroupNames)
	if req.GroupName != "" {
		groupNames = normalizeScriptGroupNames(append(groupNames, req.GroupName))
	}
	if len(groupNames) == 0 {
		scriptGroupWorkspaceError(c, http.StatusBadRequest, "配置组名称不能为空")
		return
	}
	if req.Mode != "replace" && req.Mode != "add" && req.Mode != "remove" {
		scriptGroupWorkspaceError(c, http.StatusBadRequest, "分类修改模式无效")
		return
	}
	currentGroups, err := ScriptGroup.ListGroupSummaries()
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "读取配置组失败")
		return
	}
	currentSet := make(map[string]bool, len(currentGroups))
	for _, group := range currentGroups {
		currentSet[group.Name] = true
	}
	for _, groupName := range groupNames {
		if !currentSet[groupName] {
			scriptGroupWorkspaceError(c, http.StatusNotFound, "配置组不存在: "+groupName)
			return
		}
	}

	userKey := auth.GetAuthUserKey(c)
	categoryIDs := uniqueUintValues(req.CategoryIDs)
	var categories []models.ScriptGroupCollection
	if len(categoryIDs) > 0 {
		if err := models.DB.Where("user_key = ? AND kind = ? AND id IN ?", userKey, models.ScriptGroupCollectionKindCategory, categoryIDs).
			Find(&categories).Error; err != nil {
			scriptGroupWorkspaceError(c, http.StatusInternalServerError, "读取分类失败")
			return
		}
		if len(categories) != len(categoryIDs) {
			scriptGroupWorkspaceError(c, http.StatusBadRequest, "分类不存在或不属于当前用户")
			return
		}
	}

	err = models.DB.Transaction(func(tx *gorm.DB) error {
		var allCategoryIDs []uint
		if err := tx.Model(&models.ScriptGroupCollection{}).
			Where("user_key = ? AND kind = ?", userKey, models.ScriptGroupCollectionKindCategory).
			Pluck("id", &allCategoryIDs).Error; err != nil {
			return err
		}

		if req.Mode == "replace" && len(allCategoryIDs) > 0 {
			if err := tx.Where("collection_id IN ? AND group_name IN ?", allCategoryIDs, groupNames).
				Delete(&models.ScriptGroupCollectionMember{}).Error; err != nil {
				return err
			}
		}
		if req.Mode == "remove" {
			if len(categoryIDs) == 0 {
				return nil
			}
			return tx.Where("collection_id IN ? AND group_name IN ?", categoryIDs, groupNames).
				Delete(&models.ScriptGroupCollectionMember{}).Error
		}
		for _, categoryID := range categoryIDs {
			for _, groupName := range groupNames {
				if err := appendScriptGroupCollectionMember(tx, categoryID, groupName); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "保存配置组分类失败")
		return
	}

	result := make([]gin.H, 0, len(groupNames))
	for _, groupName := range groupNames {
		finalCategoryIDs, err := findScriptGroupCategoryIDs(userKey, groupName)
		if err != nil {
			scriptGroupWorkspaceError(c, http.StatusInternalServerError, "读取配置组分类失败")
			return
		}
		result = append(result, gin.H{
			"groupName":   groupName,
			"categoryIds": finalCategoryIDs,
		})
	}
	scriptGroupWorkspaceSuccess(c, gin.H{"groups": result})
}

func uniqueUintValues(values []uint) []uint {
	result := make([]uint, 0, len(values))
	seen := make(map[uint]bool, len(values))
	for _, value := range values {
		if value == 0 || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func appendScriptGroupCollectionMember(tx *gorm.DB, collectionID uint, groupName string) error {
	var maxSort int
	if err := tx.Model(&models.ScriptGroupCollectionMember{}).
		Where("collection_id = ?", collectionID).
		Select("COALESCE(MAX(sort), -1)").
		Scan(&maxSort).Error; err != nil {
		return err
	}
	member := models.ScriptGroupCollectionMember{
		CollectionID: collectionID,
		GroupName:    groupName,
		Sort:         maxSort + 1,
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&member).Error
}

func findScriptGroupCategoryIDs(userKey, groupName string) ([]uint, error) {
	var categoryIDs []uint
	err := models.DB.Table("script_group_collection AS collection").
		Select("collection.id").
		Joins("JOIN script_group_collection_member AS member ON member.collection_id = collection.id").
		Where("collection.user_key = ? AND collection.kind = ? AND member.group_name = ?", userKey, models.ScriptGroupCollectionKindCategory, groupName).
		Order("collection.sort asc").
		Order("collection.id asc").
		Pluck("collection.id", &categoryIDs).Error
	return categoryIDs, err
}

// CreateScriptGroupCollection 创建分类或快捷组合。
func CreateScriptGroupCollection(c *gin.Context) {
	var req scriptGroupCollectionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		scriptGroupWorkspaceError(c, http.StatusBadRequest, "请求参数无效")
		return
	}
	memberNames, _, err := parseScriptGroupMemberNames(req.Members)
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusBadRequest, err.Error())
		return
	}
	collection, err := saveScriptGroupCollection(auth.GetAuthUserKey(c), 0, req.Kind, req.Name, req.Color, memberNames, true)
	if err != nil {
		writeScriptGroupCollectionError(c, err)
		return
	}
	scriptGroupWorkspaceSuccess(c, buildScriptGroupCollectionDTO(collection, currentScriptGroupExistsSet()))
}

// UpdateScriptGroupCollection 更新集合名称，并在提交 members 时替换全部成员及顺序。
func UpdateScriptGroupCollection(c *gin.Context) {
	id, ok := scriptGroupCollectionID(c)
	if !ok {
		return
	}
	var req scriptGroupCollectionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		scriptGroupWorkspaceError(c, http.StatusBadRequest, "请求参数无效")
		return
	}
	memberNames, membersProvided, err := parseScriptGroupMemberNames(req.Members)
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusBadRequest, err.Error())
		return
	}
	collection, err := saveScriptGroupCollection(auth.GetAuthUserKey(c), id, req.Kind, req.Name, req.Color, memberNames, membersProvided)
	if err != nil {
		writeScriptGroupCollectionError(c, err)
		return
	}
	scriptGroupWorkspaceSuccess(c, buildScriptGroupCollectionDTO(collection, currentScriptGroupExistsSet()))
}

var (
	errScriptGroupCollectionNotFound = errors.New("配置组集合不存在")
	errScriptGroupCollectionConflict = errors.New("同类型集合名称已存在")
	scriptGroupColorPattern          = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

func saveScriptGroupCollection(userKey string, id uint, kind, name, color string, memberNames []string, replaceMembers bool) (models.ScriptGroupCollection, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	name = strings.TrimSpace(name)
	color = strings.TrimSpace(color)
	var collection models.ScriptGroupCollection

	err := models.DB.Transaction(func(tx *gorm.DB) error {
		if id > 0 {
			if err := tx.Where("user_key = ? AND id = ?", userKey, id).First(&collection).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return errScriptGroupCollectionNotFound
				}
				return err
			}
			if kind == "" {
				kind = collection.Kind
			}
			if name == "" {
				name = collection.Name
			}
			if color == "" {
				color = collection.Color
			}
		}
		if kind != models.ScriptGroupCollectionKindCategory && kind != models.ScriptGroupCollectionKindQuickSet {
			return errors.New("集合类型无效")
		}
		if name == "" {
			return errors.New("集合名称不能为空")
		}
		if kind == models.ScriptGroupCollectionKindQuickSet {
			color = ""
		} else if color == "" && id == 0 {
			color = "#d94c8c"
		}
		if color != "" && !scriptGroupColorPattern.MatchString(color) {
			return errors.New("集合颜色无效")
		}

		var duplicateCount int64
		duplicateQuery := tx.Model(&models.ScriptGroupCollection{}).
			Where("user_key = ? AND kind = ? AND name = ?", userKey, kind, name)
		if id > 0 {
			duplicateQuery = duplicateQuery.Where("id <> ?", id)
		}
		if err := duplicateQuery.Count(&duplicateCount).Error; err != nil {
			return err
		}
		if duplicateCount > 0 {
			return errScriptGroupCollectionConflict
		}

		if id == 0 {
			var maxSort int
			if err := tx.Model(&models.ScriptGroupCollection{}).
				Where("user_key = ? AND kind = ?", userKey, kind).
				Select("COALESCE(MAX(sort), -1)").
				Scan(&maxSort).Error; err != nil {
				return err
			}
			collection = models.ScriptGroupCollection{
				UserKey: userKey,
				Kind:    kind,
				Name:    name,
				Color:   color,
				Sort:    maxSort + 1,
			}
			if err := tx.Create(&collection).Error; err != nil {
				return err
			}
		} else {
			collection.Kind = kind
			collection.Name = name
			collection.Color = color
			if err := tx.Model(&collection).Updates(map[string]interface{}{
				"kind":  kind,
				"name":  name,
				"color": color,
			}).Error; err != nil {
				return err
			}
		}

		if replaceMembers {
			if err := tx.Where("collection_id = ?", collection.ID).
				Delete(&models.ScriptGroupCollectionMember{}).Error; err != nil {
				return err
			}
			members := make([]models.ScriptGroupCollectionMember, 0, len(memberNames))
			for index, groupName := range normalizeScriptGroupNames(memberNames) {
				members = append(members, models.ScriptGroupCollectionMember{
					CollectionID: collection.ID,
					GroupName:    groupName,
					Sort:         index,
				})
			}
			if len(members) > 0 {
				if err := tx.Create(&members).Error; err != nil {
					return err
				}
			}
		}
		return tx.Preload("Members", func(db *gorm.DB) *gorm.DB {
			return db.Order("sort asc").Order("id asc")
		}).First(&collection, collection.ID).Error
	})
	return collection, err
}

func writeScriptGroupCollectionError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, errScriptGroupCollectionNotFound):
		scriptGroupWorkspaceError(c, http.StatusNotFound, err.Error())
	case errors.Is(err, errScriptGroupCollectionConflict):
		scriptGroupWorkspaceError(c, http.StatusConflict, err.Error())
	case err != nil && (err.Error() == "集合类型无效" || err.Error() == "集合名称不能为空" || err.Error() == "集合颜色无效"):
		scriptGroupWorkspaceError(c, http.StatusBadRequest, err.Error())
	default:
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "保存配置组集合失败")
	}
}

func parseScriptGroupMemberNames(raw json.RawMessage) ([]string, bool, error) {
	if len(raw) == 0 {
		return nil, false, nil
	}
	if strings.TrimSpace(string(raw)) == "null" {
		return []string{}, true, nil
	}
	var stringMembers []string
	if err := json.Unmarshal(raw, &stringMembers); err == nil {
		return normalizeScriptGroupNames(stringMembers), true, nil
	}
	var objectMembers []struct {
		GroupName string `json:"groupName"`
	}
	if err := json.Unmarshal(raw, &objectMembers); err != nil {
		return nil, true, errors.New("members 必须是配置组名称数组")
	}
	memberNames := make([]string, 0, len(objectMembers))
	for _, member := range objectMembers {
		memberNames = append(memberNames, member.GroupName)
	}
	return normalizeScriptGroupNames(memberNames), true, nil
}

func normalizeScriptGroupNames(groupNames []string) []string {
	result := make([]string, 0, len(groupNames))
	seen := make(map[string]bool, len(groupNames))
	for _, groupName := range groupNames {
		groupName = strings.TrimSpace(groupName)
		if groupName == "" || seen[groupName] {
			continue
		}
		seen[groupName] = true
		result = append(result, groupName)
	}
	return result
}

func currentScriptGroupExistsSet() map[string]bool {
	existsSet := make(map[string]bool)
	summaries, err := ScriptGroup.ListGroupSummaries()
	if err != nil {
		return existsSet
	}
	for _, summary := range summaries {
		existsSet[summary.Name] = true
	}
	return existsSet
}

func scriptGroupCollectionID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		scriptGroupWorkspaceError(c, http.StatusBadRequest, "集合 ID 无效")
		return 0, false
	}
	return uint(id), true
}

// DeleteScriptGroupCollection 删除当前用户拥有的集合及其成员。
func DeleteScriptGroupCollection(c *gin.Context) {
	id, ok := scriptGroupCollectionID(c)
	if !ok {
		return
	}
	userKey := auth.GetAuthUserKey(c)
	err := models.DB.Transaction(func(tx *gorm.DB) error {
		var collection models.ScriptGroupCollection
		if err := tx.Where("user_key = ? AND id = ?", userKey, id).First(&collection).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errScriptGroupCollectionNotFound
			}
			return err
		}
		if err := tx.Where("collection_id = ?", id).Delete(&models.ScriptGroupCollectionMember{}).Error; err != nil {
			return err
		}
		return tx.Delete(&collection).Error
	})
	if errors.Is(err, errScriptGroupCollectionNotFound) {
		scriptGroupWorkspaceError(c, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "删除配置组集合失败")
		return
	}
	scriptGroupWorkspaceSuccess(c, gin.H{"id": id})
}

// ReorderScriptGroupCollections 保存同类型集合的完整顺序。
func ReorderScriptGroupCollections(c *gin.Context) {
	var req scriptGroupCollectionOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		scriptGroupWorkspaceError(c, http.StatusBadRequest, "请求参数无效")
		return
	}
	req.Kind = strings.ToLower(strings.TrimSpace(req.Kind))
	if req.Kind != models.ScriptGroupCollectionKindCategory && req.Kind != models.ScriptGroupCollectionKindQuickSet {
		scriptGroupWorkspaceError(c, http.StatusBadRequest, "集合类型无效")
		return
	}

	userKey := auth.GetAuthUserKey(c)
	var collections []models.ScriptGroupCollection
	if err := models.DB.Where("user_key = ? AND kind = ?", userKey, req.Kind).
		Order("sort asc").Order("id asc").Find(&collections).Error; err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "读取配置组集合失败")
		return
	}
	exists := make(map[uint]bool, len(collections))
	for _, collection := range collections {
		exists[collection.ID] = true
	}
	finalIDs := make([]uint, 0, len(collections))
	seen := make(map[uint]bool, len(collections))
	for _, id := range req.IDs {
		if id == 0 || seen[id] {
			continue
		}
		if !exists[id] {
			scriptGroupWorkspaceError(c, http.StatusBadRequest, "排序中包含不存在的集合")
			return
		}
		seen[id] = true
		finalIDs = append(finalIDs, id)
	}
	for _, collection := range collections {
		if !seen[collection.ID] {
			finalIDs = append(finalIDs, collection.ID)
		}
	}

	err := models.DB.Transaction(func(tx *gorm.DB) error {
		for index, id := range finalIDs {
			if err := tx.Model(&models.ScriptGroupCollection{}).
				Where("user_key = ? AND kind = ? AND id = ?", userKey, req.Kind, id).
				Update("sort", index).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "保存配置组集合排序失败")
		return
	}
	scriptGroupWorkspaceSuccess(c, gin.H{"kind": req.Kind, "ids": finalIDs})
}

// SaveScriptGroupWorkspaceSettings 合并保存当前用户提交的设置字段。
func SaveScriptGroupWorkspaceSettings(c *gin.Context) {
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusBadRequest, "读取设置失败")
		return
	}
	var incomingSettings map[string]interface{}
	if err := json.Unmarshal(raw, &incomingSettings); err != nil || incomingSettings == nil {
		scriptGroupWorkspaceError(c, http.StatusBadRequest, "设置必须是 JSON 对象")
		return
	}
	if sortMode, ok := incomingSettings["sortMode"]; ok {
		sortModeValue, ok := sortMode.(string)
		if !ok || !validScriptGroupSortMode(sortModeValue) {
			scriptGroupWorkspaceError(c, http.StatusBadRequest, "排序方式无效")
			return
		}
	}

	userKey := auth.GetAuthUserKey(c)
	settings, err := readScriptGroupWorkspaceSettings(userKey)
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "读取工作台设置失败")
		return
	}
	for key, value := range incomingSettings {
		settings[key] = value
	}
	normalized, err := json.Marshal(settings)
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusBadRequest, "设置内容无效")
		return
	}

	record := models.ScriptGroupWorkspaceSetting{
		UserKey:      userKey,
		SettingsJSON: string(normalized),
	}
	err = models.DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_key"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"settings_json": string(normalized),
			"updated_at":    time.Now(),
		}),
	}).Create(&record).Error
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "保存工作台设置失败")
		return
	}
	scriptGroupWorkspaceSuccess(c, settings)
}

func validScriptGroupSortMode(value string) bool {
	switch value {
	case "nameAsc", "recentDesc", "updatedDesc", "projectCountDesc", "custom":
		return true
	default:
		return false
	}
}

// MigrateScriptGroupWorkspace 合并旧版浏览器快捷组合和启动时间。
func MigrateScriptGroupWorkspace(c *gin.Context) {
	var req scriptGroupMigrationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		scriptGroupWorkspaceError(c, http.StatusBadRequest, "请求参数无效")
		return
	}
	userKey := auth.GetAuthUserKey(c)
	createdNames := make([]string, 0)
	skippedNames := make([]string, 0)
	updatedRuntimeCount := 0

	err := models.DB.Transaction(func(tx *gorm.DB) error {
		var existingCollections []models.ScriptGroupCollection
		if err := tx.Where("user_key = ? AND kind = ?", userKey, models.ScriptGroupCollectionKindQuickSet).
			Order("sort asc").Order("id asc").Find(&existingCollections).Error; err != nil {
			return err
		}
		existingNames := make(map[string]bool, len(existingCollections))
		nextSort := len(existingCollections)
		for _, collection := range existingCollections {
			existingNames[collection.Name] = true
			if collection.Sort >= nextSort {
				nextSort = collection.Sort + 1
			}
		}

		for _, quickSet := range req.QuickSets {
			name := strings.TrimSpace(quickSet.Name)
			if name == "" {
				continue
			}
			if existingNames[name] {
				skippedNames = append(skippedNames, name)
				continue
			}
			collection := models.ScriptGroupCollection{
				UserKey: userKey,
				Kind:    models.ScriptGroupCollectionKindQuickSet,
				Name:    name,
				Sort:    nextSort,
			}
			if err := tx.Create(&collection).Error; err != nil {
				return err
			}
			nextSort++
			existingNames[name] = true
			createdNames = append(createdNames, name)

			memberNames := normalizeScriptGroupNames(quickSet.Members)
			members := make([]models.ScriptGroupCollectionMember, 0, len(memberNames))
			for index, groupName := range memberNames {
				members = append(members, models.ScriptGroupCollectionMember{
					CollectionID: collection.ID,
					GroupName:    groupName,
					Sort:         index,
				})
			}
			if len(members) > 0 {
				if err := tx.Create(&members).Error; err != nil {
					return err
				}
			}
		}

		for groupName, rawUnixMillis := range req.LastStartTimes {
			groupName = strings.TrimSpace(groupName)
			var unixMillis int64
			if groupName == "" || json.Unmarshal(rawUnixMillis, &unixMillis) != nil || unixMillis <= 0 {
				continue
			}
			incoming := time.UnixMilli(unixMillis)
			var runtime models.ScriptGroupRuntime
			queryErr := tx.Where("group_name = ?", groupName).First(&runtime).Error
			switch {
			case errors.Is(queryErr, gorm.ErrRecordNotFound):
				runtime = models.ScriptGroupRuntime{GroupName: groupName, LastStartedAt: incoming}
				if err := tx.Create(&runtime).Error; err != nil {
					return err
				}
				updatedRuntimeCount++
			case queryErr != nil:
				return queryErr
			case incoming.After(runtime.LastStartedAt):
				if err := tx.Model(&runtime).Update("last_started_at", incoming).Error; err != nil {
					return err
				}
				updatedRuntimeCount++
			}
		}
		return nil
	})
	if err != nil {
		scriptGroupWorkspaceError(c, http.StatusInternalServerError, "迁移配置组工作台数据失败")
		return
	}

	scriptGroupWorkspaceSuccess(c, gin.H{
		"createdQuickSets":    createdNames,
		"skippedQuickSets":    skippedNames,
		"updatedRuntimeCount": updatedRuntimeCount,
	})
}
