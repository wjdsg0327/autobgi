package CharacterPlanService

import (
	"auto-bgi/Mihoyo"
	"auto-bgi/models"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// calculatorCacheVersion 升级后重新获取旧缓存，补齐官方材料图标字段。
	calculatorCacheVersion = 2
	// calculatorResultLimit 限制异常响应体占用的内存。
	calculatorResultLimit = 4 << 20
)

var (
	// 计算器客户端使用国内米游社接口，并设置请求超时。
	calculatorAPIBaseURL = "https://api-takumi.mihoyo.com/event/e20200928calculate"
	calculatorHTTPClient = &http.Client{Timeout: 12 * time.Second}
	// 同一角色的缓存更新串行执行，避免并发请求覆盖其他培养状态。
	calculatorCacheLocks sync.Map
)

// calculatorAvatar 保存角色列表接口中用于区分元素与技能的返回字段。
type calculatorAvatar struct {
	ID            int               `json:"id"`
	Name          string            `json:"name"`
	ElementAttrID int               `json:"element_attr_id"`
	MaxLevel      int               `json:"max_level"`
	SkillList     []calculatorSkill `json:"skill_list"`
}

// calculatorSkill 保存计算器技能名称、类别和真正用于计算的技能组 ID。
type calculatorSkill struct {
	GroupID  int    `json:"group_id"`
	Name     string `json:"name"`
	MaxLevel int    `json:"max_level"`
	IsProud  bool   `json:"is_proud"`
	PosName  string `json:"pos_name"`
}

// calculatorMaterial 保存米游社返回的材料需求数量与两种官方图标字段。
type calculatorMaterial struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Num     int64  `json:"num"`
	Icon    string `json:"icon,omitempty"`
	IconURL string `json:"icon_url,omitempty"`
}

// calculatorListData 保存角色列表的分页信息。
type calculatorListData struct {
	List  []calculatorAvatar `json:"list"`
	Total int                `json:"total"`
}

// calculatorComputeData 保存角色升级与天赋升级的远程计算结果。
type calculatorComputeData struct {
	AvatarConsume      []calculatorMaterial `json:"avatar_consume"`
	AvatarSkillConsume []calculatorMaterial `json:"avatar_skill_consume"`
}

// calculatorSkillRequest 描述一项技能的当前与目标等级。
type calculatorSkillRequest struct {
	ID           int `json:"id"`
	LevelCurrent int `json:"level_current"`
	LevelTarget  int `json:"level_target"`
}

// calculatorComputeRequest 描述一次角色培养计算的完整输入。
type calculatorComputeRequest struct {
	AvatarID           int                      `json:"avatar_id"`
	AvatarLevelCurrent int                      `json:"avatar_level_current"`
	AvatarLevelTarget  int                      `json:"avatar_level_target"`
	ElementAttrID      int                      `json:"element_attr_id"`
	SkillList          []calculatorSkillRequest `json:"skill_list"`
	Weapon             struct{}                 `json:"weapon"`
	ReliquaryList      []struct{}               `json:"reliquary_list"`
	Lang               string                   `json:"lang"`
}

// calculatorCachedCompute 将远程响应与原请求放在一起，避免等级变化后误用旧需求。
type calculatorCachedCompute struct {
	Request  calculatorComputeRequest `json:"request"`
	Response calculatorComputeData    `json:"response"`
}

// calculatorRemoteCache 仅保存米游社远程资料与远程计算结果。
type calculatorRemoteCache struct {
	Version  int                       `json:"version"`
	Variants []calculatorAvatar        `json:"variants"`
	Computes []calculatorCachedCompute `json:"computes"`
}

// calculatorEnvelope 对米游社 HTTP 响应统一检查 retcode。
type calculatorEnvelope[T any] struct {
	Retcode int    `json:"retcode"`
	Message string `json:"message"`
	Data    *T     `json:"data"`
}

// calculatorListRequest 构造带角色名称的官方角色列表请求。
type calculatorListRequest struct {
	Page           int    `json:"page"`
	Size           int    `json:"size"`
	Keywords       string `json:"keywords"`
	ElementAttrIDs []int  `json:"element_attr_ids"`
	WeaponCatIDs   []int  `json:"weapon_cat_ids"`
	IsAll          bool   `json:"is_all"`
	Lang           string `json:"lang"`
}

// loadOrFetchCalculatorMaterials 先查数据库；仅缺少当前状态的远程响应时访问米游社。
func loadOrFetchCalculatorMaterials(ctx context.Context, avatar Mihoyo.GenshinAvatar) ([]calculatorMaterial, error) {
	return loadCalculatorMaterialsForTarget(ctx, avatar, defaultCultivationTarget(avatar.Name))
}

// loadCalculatorMaterialsForTarget 缓存键包含独立目标等级与天赋，并校正临界等级的突破需求。
func loadCalculatorMaterialsForTarget(ctx context.Context, avatar Mihoyo.GenshinAvatar, target cultivationTarget) ([]calculatorMaterial, error) {
	if avatar.ID <= 0 || avatar.Level <= 0 || len(avatar.Skills) < 3 {
		return nil, fmt.Errorf("角色面板缺少 ID、等级或三项天赋: %s", avatar.Name)
	}
	if models.DB == nil {
		return nil, fmt.Errorf("数据库未初始化")
	}

	// 单角色串行读取和写入，保证切换账号或元素时不会丢失缓存中的其他计算结果。
	lock, _ := calculatorCacheLocks.LoadOrStore(avatar.ID, &sync.Mutex{})
	characterLock := lock.(*sync.Mutex)
	characterLock.Lock()
	defer characterLock.Unlock()

	cache, err := readCalculatorRemoteCache(avatar.ID)
	if err != nil {
		return nil, err
	}
	variant, found := selectCalculatorVariant(cache.Variants, avatar)
	if !found {
		// 首次查询角色或当前元素未缓存时，只拉取该角色的列表资料。
		variants, err := fetchCalculatorVariants(ctx, avatar)
		if err != nil {
			return nil, err
		}
		cache.Variants = mergeCalculatorVariants(cache.Variants, variants)
		variant, found = selectCalculatorVariant(cache.Variants, avatar)
		if !found {
			return nil, fmt.Errorf("米游社角色列表无法确定 %s 的元素和技能", avatar.Name)
		}
		if err := saveCalculatorRemoteCache(avatar, cache); err != nil {
			return nil, err
		}
	}

	request, err := buildCalculatorComputeRequest(variant, avatar)
	if err != nil {
		return nil, err
	}
	// 已超过目标的角色维持当前状态，不向远程计算器请求负向升级。
	request.AvatarLevelTarget = max(request.AvatarLevelCurrent, min(target.Level, request.AvatarLevelTarget))
	for index := range request.SkillList {
		request.SkillList[index].LevelTarget = max(request.SkillList[index].LevelCurrent, min(target.Talents[index], request.SkillList[index].LevelTarget))
	}
	// 同一锁内复用计算结果，突破校正请求也采用相同校验和缓存策略。
	compute := func(query calculatorComputeRequest) (calculatorComputeData, error) {
		for _, cached := range cache.Computes {
			if sameCalculatorRequest(cached.Request, query) && validateCalculatorComputeResponse(cached.Response, query) == nil {
				return cached.Response, nil
			}
		}
		response, err := postCalculator[calculatorComputeData](ctx, "/v2/compute", query)
		if err != nil {
			return response, err
		}
		normalizeCalculatorMaterialIcons(&response)
		if err := validateCalculatorComputeResponse(response, query); err != nil {
			return response, err
		}
		cache.Computes = append(cache.Computes, calculatorCachedCompute{Request: query, Response: response})
		// 每个角色只保留最近的 128 种目标，防止任意目标组合无限增大缓存。
		if len(cache.Computes) > 128 {
			cache.Computes = cache.Computes[len(cache.Computes)-128:]
		}
		return response, saveCalculatorRemoteCache(avatar, cache)
	}
	response, err := compute(request)
	if err != nil {
		return nil, err
	}
	response.AvatarConsume = append([]calculatorMaterial(nil), response.AvatarConsume...) // 校正只修改返回副本，保护缓存切片。
	currentStage, err := currentAscensionForTarget(avatar, target)
	if err != nil {
		return nil, err
	}
	// 官方计算器用等级表示突破边界；单独提取一次突破材料后增减，经验材料不参与校正。
	currentMinimum, _ := ascensionBounds(request.AvatarLevelCurrent)
	targetMinimum, _ := ascensionBounds(request.AvatarLevelTarget)
	adjustments := []struct{ stage, sign int }{}
	if currentStage > currentMinimum && target.Ascension > currentMinimum && request.AvatarLevelTarget > request.AvatarLevelCurrent {
		adjustments = append(adjustments, struct{ stage, sign int }{currentStage, -1})
	}
	if target.Ascension > targetMinimum && target.Level >= avatar.Level && target.Ascension > currentStage {
		adjustments = append(adjustments, struct{ stage, sign int }{target.Ascension, 1})
	}
	for _, adjustment := range adjustments {
		boundary := []int{0, 20, 40, 50, 60, 70, 80}[adjustment.stage]
		query := request
		query.AvatarLevelCurrent, query.AvatarLevelTarget = boundary, boundary+1
		query.SkillList = append([]calculatorSkillRequest(nil), request.SkillList...)
		for index := range query.SkillList {
			query.SkillList[index].LevelTarget = query.SkillList[index].LevelCurrent
		}
		stageData, err := compute(query)
		if err != nil {
			return nil, err
		}
		for _, material := range stageData.AvatarConsume {
			if material.ID == 104001 || material.ID == 104002 || material.ID == 104003 {
				continue
			}
			if material.ID == 202 {
				material.Num = int64(adjustment.stage * 20000)
			}
			material.Num *= int64(adjustment.sign)
			response.AvatarConsume = append(response.AvatarConsume, material)
		}
	}
	return mergeCalculatorConsumes(response), nil
}

// readCalculatorRemoteCache 按游戏角色 ID 查找三字段缓存；旧版或损坏的 JSON 按未命中处理。
func readCalculatorRemoteCache(characterID int) (calculatorRemoteCache, error) {
	empty := calculatorRemoteCache{Version: calculatorCacheVersion}
	var record models.CharacterCultivationRemoteCache
	err := models.DB.Where("character_id = ?", characterID).First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return empty, nil
	}
	if err != nil {
		return empty, fmt.Errorf("读取角色培养远程缓存失败: %w", err)
	}
	var cache calculatorRemoteCache
	if err := json.Unmarshal([]byte(record.ResponseInfo), &cache); err != nil || cache.Version != calculatorCacheVersion {
		return empty, nil
	}
	return cache, nil
}

// saveCalculatorRemoteCache 用一次 upsert 保存角色名称和远程响应，不存背包数量。
func saveCalculatorRemoteCache(avatar Mihoyo.GenshinAvatar, cache calculatorRemoteCache) error {
	data, err := json.Marshal(cache)
	if err != nil {
		return fmt.Errorf("序列化角色培养远程缓存失败: %w", err)
	}
	record := models.CharacterCultivationRemoteCache{
		CharacterID: int64(avatar.ID), Name: avatar.Name, ResponseInfo: string(data),
	}
	err = models.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "character_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"name", "response_info"}),
	}).Create(&record).Error
	if err != nil {
		return fmt.Errorf("保存角色培养远程缓存失败: %w", err)
	}
	return nil
}

// fetchCalculatorVariants 按名称分页查询，并只保留与面板角色 ID 一致的条目。
func fetchCalculatorVariants(ctx context.Context, avatar Mihoyo.GenshinAvatar) ([]calculatorAvatar, error) {
	keyword := strings.TrimSpace(avatar.Name)
	// 男女旅行者在面板中可能显示“空”或“荧”，计算器列表统一使用“旅行者”。
	if avatar.ID == 10000005 || avatar.ID == 10000007 || strings.HasPrefix(keyword, "旅行者") {
		keyword = "旅行者"
	}
	const pageSize = 50
	result := make([]calculatorAvatar, 0, 7)
	for page := 1; page <= 10; page++ {
		request := calculatorListRequest{
			Page: page, Size: pageSize, Keywords: keyword,
			ElementAttrIDs: []int{}, WeaponCatIDs: []int{}, IsAll: true, Lang: "zh-cn",
		}
		data, err := postCalculator[calculatorListData](ctx, "/v1/avatar/list", request)
		if err != nil {
			return nil, err
		}
		for _, item := range data.List {
			if item.ID == avatar.ID && item.ElementAttrID > 0 {
				result = append(result, item)
			}
		}
		if len(result) > 0 || len(data.List) < pageSize || page*pageSize >= data.Total {
			break
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("米游社角色列表未找到角色: %s (ID %d)", avatar.Name, avatar.ID)
	}
	return result, nil
}

// mergeCalculatorVariants 保留旧元素的资料，并用新返回值覆盖同元素条目。
func mergeCalculatorVariants(existing []calculatorAvatar, incoming []calculatorAvatar) []calculatorAvatar {
	merged := append([]calculatorAvatar(nil), existing...)
	for _, item := range incoming {
		replaced := false
		for index := range merged {
			if merged[index].ID == item.ID && merged[index].ElementAttrID == item.ElementAttrID {
				merged[index] = item
				replaced = true
				break
			}
		}
		if !replaced {
			merged = append(merged, item)
		}
	}
	return merged
}

// selectCalculatorVariant 用角色 ID 和元素优先定位，元素缺失时使用技能名称判定。
func selectCalculatorVariant(variants []calculatorAvatar, avatar Mihoyo.GenshinAvatar) (calculatorAvatar, bool) {
	matched := make([]calculatorAvatar, 0, 2)
	for _, candidate := range variants {
		if candidate.ID == avatar.ID && calculatorVariantUsable(candidate) {
			matched = append(matched, candidate)
		}
	}
	if len(matched) == 0 {
		return calculatorAvatar{}, false
	}

	// 即使只有一个缓存变体，也先核对元素，避免旅行者切换元素后误用旧技能。
	elementIDs := map[string]int{"Pyro": 1, "Anemo": 2, "Geo": 3, "Dendro": 4, "Electro": 5, "Hydro": 6, "Cryo": 7}
	if elementID := elementIDs[avatar.Element]; elementID > 0 {
		for _, candidate := range matched {
			if candidate.ElementAttrID == elementID {
				return candidate, true
			}
		}
		return calculatorAvatar{}, false
	}
	bestIndex, bestScore, tied := -1, 0, false
	for index, candidate := range matched {
		score := calculatorSkillNameScore(candidate, avatar.Skills)
		if score > bestScore {
			bestIndex, bestScore, tied = index, score, false
		} else if score == bestScore && score > 0 {
			tied = true
		}
	}
	if bestIndex >= 0 && bestScore >= 2 && !tied {
		return matched[bestIndex], true
	}
	return calculatorAvatar{}, false
}

// calculatorVariantUsable 检查缓存的角色资料是否包含三项可用于计算的技能组。
func calculatorVariantUsable(candidate calculatorAvatar) bool {
	if candidate.ElementAttrID <= 0 {
		return false
	}
	for _, posName := range []string{"普通攻击", "元素战技", "元素爆发"} {
		found := false
		for _, skill := range candidate.SkillList {
			if skill.PosName == posName && !skill.IsProud && skill.MaxLevel > 1 && skill.GroupID > 0 {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// calculatorSkillNameScore 统计候选元素的可升级技能与当前面板技能的同名数量。
func calculatorSkillNameScore(candidate calculatorAvatar, skills []Mihoyo.GenshinAvatarSkill) int {
	score := 0
	for _, local := range skills {
		for _, remote := range candidate.SkillList {
			if !remote.IsProud && remote.MaxLevel > 1 && normalizeMaterialName(local.Name) == normalizeMaterialName(remote.Name) {
				score++
				break
			}
		}
	}
	return score
}

// buildCalculatorComputeRequest 用官方技能组 ID 构造等级和三项天赋需求。
func buildCalculatorComputeRequest(variant calculatorAvatar, avatar Mihoyo.GenshinAvatar) (calculatorComputeRequest, error) {
	targetLevel := 90
	if variant.MaxLevel > 0 && variant.MaxLevel < targetLevel {
		targetLevel = variant.MaxLevel
	}
	// 面板等级超过计算器上限时按上限请求，返回结果仍保留面板的实际等级。
	currentLevel := avatar.Level
	if currentLevel > targetLevel {
		currentLevel = targetLevel
	}
	request := calculatorComputeRequest{
		AvatarID: avatar.ID, AvatarLevelCurrent: currentLevel, AvatarLevelTarget: targetLevel,
		ElementAttrID: variant.ElementAttrID, SkillList: make([]calculatorSkillRequest, 0, 3),
		ReliquaryList: []struct{}{}, Lang: "zh-cn",
	}
	for index, posName := range []string{"普通攻击", "元素战技", "元素爆发"} {
		// 被动天赋不消耗升级材料；有多个同类技能时优先匹配面板技能名。
		var chosen *calculatorSkill
		for skillIndex := range variant.SkillList {
			skill := &variant.SkillList[skillIndex]
			if skill.IsProud || skill.MaxLevel <= 1 || skill.PosName != posName {
				continue
			}
			if chosen == nil || normalizeMaterialName(skill.Name) == normalizeMaterialName(avatar.Skills[index].Name) {
				chosen = skill
			}
		}
		if chosen == nil || chosen.GroupID <= 0 {
			return calculatorComputeRequest{}, fmt.Errorf("角色 %s 缺少%s的技能组 ID", avatar.Name, posName)
		}
		current := avatar.Skills[index].Level
		if current < 1 {
			current = 1
		}
		target := 10
		if chosen.MaxLevel < target {
			target = chosen.MaxLevel
		}
		if current > target {
			current = target
		}
		request.SkillList = append(request.SkillList, calculatorSkillRequest{
			ID: chosen.GroupID, LevelCurrent: current, LevelTarget: target,
		})
	}
	return request, nil
}

// sameCalculatorRequest 比较会影响材料需求的全部请求字段。
func sameCalculatorRequest(left, right calculatorComputeRequest) bool {
	if left.AvatarID != right.AvatarID || left.AvatarLevelCurrent != right.AvatarLevelCurrent ||
		left.AvatarLevelTarget != right.AvatarLevelTarget || left.ElementAttrID != right.ElementAttrID ||
		left.Lang != right.Lang || len(left.SkillList) != len(right.SkillList) {
		return false
	}
	for index := range left.SkillList {
		if left.SkillList[index] != right.SkillList[index] {
			return false
		}
	}
	return true
}

// validateCalculatorMaterials 拒绝远程接口返回的异常材料条目，避免写入错误缓存。
func validateCalculatorMaterials(data calculatorComputeData) error {
	for _, item := range mergeCalculatorConsumes(data) {
		if item.ID <= 0 || strings.TrimSpace(item.Name) == "" || item.Num < 0 {
			return fmt.Errorf("米游社培养材料包含无效条目")
		}
	}
	return nil
}

// validateCalculatorComputeResponse 分别校验等级和天赋材料，避免部分空结果长期命中缓存。
func validateCalculatorComputeResponse(data calculatorComputeData, request calculatorComputeRequest) error {
	if err := validateCalculatorMaterials(data); err != nil {
		return err
	}
	if request.AvatarLevelCurrent < request.AvatarLevelTarget && !calculatorHasPositiveMaterial(data.AvatarConsume) {
		return fmt.Errorf("米游社培养接口未返回角色升级材料")
	}
	needsSkillUpgrade := false
	for _, skill := range request.SkillList {
		needsSkillUpgrade = needsSkillUpgrade || skill.LevelCurrent < skill.LevelTarget
	}
	if needsSkillUpgrade && !calculatorHasPositiveMaterial(data.AvatarSkillConsume) {
		return fmt.Errorf("米游社培养接口未返回天赋升级材料")
	}
	return nil
}

// calculatorHasPositiveMaterial 判断某类远程材料结果是否含有实际需求。
func calculatorHasPositiveMaterial(materials []calculatorMaterial) bool {
	for _, material := range materials {
		if material.Num > 0 {
			return true
		}
	}
	return false
}

// mergeCalculatorConsumes 拼接角色与天赋材料；最终按材料 ID 汇总在调用方完成。
func mergeCalculatorConsumes(data calculatorComputeData) []calculatorMaterial {
	materials := make([]calculatorMaterial, 0, len(data.AvatarConsume)+len(data.AvatarSkillConsume))
	materials = append(materials, data.AvatarConsume...)
	materials = append(materials, data.AvatarSkillConsume...)
	// 只在返回的副本中统一图标地址，避免修改调用方保存的远程响应。
	normalizeCalculatorMaterialIconsInSlice(materials)
	return materials
}

// normalizeCalculatorMaterialIcons 将远程返回的两种图标字段统一为前端使用的 icon。
func normalizeCalculatorMaterialIcons(data *calculatorComputeData) {
	if data == nil {
		return
	}
	normalizeCalculatorMaterialIconsInSlice(data.AvatarConsume)
	normalizeCalculatorMaterialIconsInSlice(data.AvatarSkillConsume)
}

// normalizeCalculatorMaterialIconsInSlice 在同一条记录内优先使用 icon，再回退到 icon_url。
func normalizeCalculatorMaterialIconsInSlice(materials []calculatorMaterial) {
	for index := range materials {
		materials[index].Icon = strings.TrimSpace(materials[index].Icon)
		materials[index].IconURL = strings.TrimSpace(materials[index].IconURL)
		if materials[index].Icon == "" {
			materials[index].Icon = materials[index].IconURL
		}
	}
}

// postCalculator 向米游社计算器发送带必要请求头的 JSON 请求并检查 HTTP 与 retcode。
func postCalculator[T any](ctx context.Context, path string, payload any) (T, error) {
	var zero T
	requestBody, err := json.Marshal(payload)
	if err != nil {
		return zero, fmt.Errorf("构造米游社培养请求失败: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, calculatorAPIBaseURL+path, bytes.NewReader(requestBody))
	if err != nil {
		return zero, fmt.Errorf("创建米游社培养请求失败: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://act.mihoyo.com")
	request.Header.Set("Referer", "https://act.mihoyo.com/ys/event/calculator/index.html")
	request.Header.Set("User-Agent", "Mozilla/5.0")

	response, err := calculatorHTTPClient.Do(request)
	if err != nil {
		return zero, fmt.Errorf("请求米游社培养接口失败: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, calculatorResultLimit+1))
	if err != nil {
		return zero, fmt.Errorf("读取米游社培养接口失败: %w", err)
	}
	if len(body) > calculatorResultLimit {
		return zero, fmt.Errorf("米游社培养接口响应超过大小限制")
	}
	if response.StatusCode != http.StatusOK {
		return zero, fmt.Errorf("米游社培养接口返回 HTTP %d", response.StatusCode)
	}
	var result calculatorEnvelope[T]
	if err := json.Unmarshal(body, &result); err != nil {
		return zero, fmt.Errorf("解析米游社培养接口失败: %w", err)
	}
	if result.Retcode != 0 {
		return zero, fmt.Errorf("米游社培养接口返回 %d: %s", result.Retcode, result.Message)
	}
	if result.Data == nil {
		return zero, fmt.Errorf("米游社培养接口没有返回数据")
	}
	return *result.Data, nil
}
