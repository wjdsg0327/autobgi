package CharacterPlanService

import (
	"auto-bgi/JsScript/BagScan"
	"auto-bgi/Mihoyo"
	"auto-bgi/config"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// CharacterMaterial 描述一种养成材料的官方图标、需求、已有数量和缺口。
type CharacterMaterial struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Icon     string `json:"icon,omitempty"`
	Required int64  `json:"required"`
	Owned    int64  `json:"owned"`
	Missing  int64  `json:"missing"`
	Category string `json:"category"` // 通用资源单独分类，不与其他数量混合成一个百分比。
}

// CharacterInformation 是按角色名称查询得到的当前养成信息。
type CharacterInformation struct {
	Name      string              `json:"name"`
	Level     int                 `json:"level"`
	Talents   [3]int              `json:"talents"`
	Materials []CharacterMaterial `json:"materials"`
	// 来源与目标随材料一起返回，切换账号或重新扫描时可核对数据时效。
	UID              string            `json:"uid"`
	Region           string            `json:"region"`
	PanelUpdatedAt   time.Time         `json:"panelUpdatedAt"`
	BagAccount       string            `json:"bagAccount"`
	BagUpdatedAt     string            `json:"bagUpdatedAt"`
	Target           cultivationTarget `json:"target"`
	CurrentAscension int               `json:"currentAscension"`
	Warnings         []string          `json:"warnings"`
}

// GetCharacterInfo 根据角色名字返回当前等级、天赋和材料缺口。
func GetCharacterInfo(name string) (*CharacterInformation, error) {
	return getCharacterInfo(context.Background(), name)
}

// getCharacterInfo 从面板读取当前状态，从远程数据缓存读取需求，再按最新背包扫描计算缺口。
func getCharacterInfo(ctx context.Context, name string) (*CharacterInformation, error) {
	return getCharacterInfoWithOptions(ctx, name, characterInformationOptions{})
}

// characterInformationOptions 将面板身份与扫描库存分开选择，空指针表示沿用默认背包用户。
type characterInformationOptions struct {
	UID        string
	Region     string
	BagAccount *string
	Target     *cultivationTarget // 单角色弹窗与计划预算使用同一套目标参数。
}

// getCharacterInfoWithOptions 锁定页面正在显示的面板，只使用所选扫描用户重算已有数量与缺口。
func getCharacterInfoWithOptions(ctx context.Context, name string, options characterInformationOptions) (*CharacterInformation, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("角色名称不能为空")
	}

	// 显式身份必须完整，避免缓存读取函数将其他账号的默认区服补到所选 UID 上。
	uid, region := strings.TrimSpace(options.UID), strings.TrimSpace(options.Region)
	if (uid == "") != (region == "") {
		return nil, fmt.Errorf("角色面板 UID 和区服必须同时提供")
	}
	if uid == "" {
		if role, ok := config.CurrentGameRole(); ok {
			uid, region = role.GameId, role.Region
		}
		if uid == "" || region == "" {
			cache, err := latestCharacterCache()
			if err != nil {
				return nil, err
			}
			uid, region = cache.UID, cache.Region
		}
	}
	panel, err := Mihoyo.LoadCharacterInfoFromCache(uid, region)
	if err != nil {
		return nil, err
	}
	avatar, err := findAvatarByName(panel, name)
	if err != nil {
		return nil, err
	}

	// 先验证所选库存；无有效扫描时明确报错，不能将整份未知库存显示为零。
	account := options.BagAccount
	if account == nil {
		accounts, err := BagScan.Accounts(config.Cfg.BetterGIAddress)
		if err != nil {
			return nil, err
		}
		account = BagScan.DefaultAccount(accounts)
	}
	bag, err := readBagSnapshot(account)
	if err != nil {
		return nil, err
	}
	// 远程缓存只保存培养需求，切换库存账号时继续复用相同角色参数的计算结果。
	target := defaultCultivationTarget(name)
	if options.Target != nil {
		target = *options.Target
	}
	effective, err := effectiveCultivationTarget(avatar, target, true, true)
	if err != nil {
		return nil, err
	}
	remoteMaterials, err := targetRequirements(ctx, avatar, effective)
	if err != nil {
		return nil, err
	}

	// 同一材料可能同时出现在角色升级和天赋升级结果中，先合并需求再扣库存。
	required := make(map[string]materialRequirement)
	for _, material := range remoteMaterials {
		if material.Num <= 0 || strings.TrimSpace(material.Name) == "" {
			continue
		}
		key := fmt.Sprintf("id:%d", material.ID)
		if material.ID <= 0 {
			key = "name:" + normalizeMaterialName(material.Name)
		}
		item := required[key]
		if item.Name == "" {
			item.ID, item.Name = material.ID, material.Name
		}
		// 同一材料的任意一条记录带有官方图标时保留它，避免无图条目覆盖已有地址。
		if item.Icon == "" {
			item.Icon = material.Icon
		}
		item.Required += material.Num
		required[key] = item
	}
	materials := make([]CharacterMaterial, 0, len(required))
	for _, item := range required {
		inBag := bag.Counts[normalizeMaterialName(item.Name)]
		missing := item.Required - inBag
		if missing < 0 {
			missing = 0
		}
		materials = append(materials, CharacterMaterial{
			ID: item.ID, Name: item.Name, Icon: item.Icon, Required: item.Required, Owned: inBag, Missing: missing, Category: materialCategory(item.ID, item.Name),
		})
	}
	sort.Slice(materials, func(i, j int) bool { return materials[i].Name < materials[j].Name })
	current, err := currentAscensionForTarget(avatar, target)
	if err != nil {
		return nil, err
	}
	warnings := []string{}
	minimum, maximum := ascensionBounds(avatar.Level)
	if minimum != maximum && avatar.Ascension == nil && target.CurrentAscension == nil {
		warnings = append(warnings, fmt.Sprintf("面板未提供当前突破阶段，暂按阶段 %d 计算，请确认当前突破设置", current))
	}
	return &CharacterInformation{
		Name: avatar.Name, Level: avatar.Level, Talents: buildCharacterTalents(avatar.Skills), Materials: materials,
		UID: panel.Role.GameUID, Region: panel.Role.Region, PanelUpdatedAt: panel.UpdatedAt,
		BagAccount: bag.Account, BagUpdatedAt: bag.UpdatedAt, Target: target, CurrentAscension: current, Warnings: warnings,
	}, nil
}

// CharacterInfo 是角色培养信息的 HTTP 接口，供角色面板中的“培养”按钮调用。
func CharacterInfo(c *gin.Context) {
	// 严格解析完整查询串，拒绝非法编码和重复身份参数，避免静默使用默认账户。
	query, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "请求参数编码无效"})
		return
	}
	for _, key := range []string{"bagAccount", "uid", "region", "targetLevel", "targetAscension", "targetA", "targetE", "targetQ", "currentAscension"} {
		if len(query[key]) > 1 {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": fmt.Sprintf("请求参数 %s 不能重复", key)})
			return
		}
	}
	options := characterInformationOptions{UID: query.Get("uid"), Region: query.Get("region")}
	// 目标参数采用严格整数解析，不允许非法值被静默替换为满级目标。
	target := defaultCultivationTarget(query.Get("name"))
	fields := map[string]*int{"targetLevel": &target.Level, "targetAscension": &target.Ascension, "targetA": &target.Talents[0], "targetE": &target.Talents[1], "targetQ": &target.Talents[2]}
	for key, value := range fields {
		if _, exists := query[key]; exists {
			number, err := strconv.Atoi(query.Get(key))
			if err != nil {
				planHTTPError(c, fmt.Errorf("%s 必须是整数", key))
				return
			}
			*value = number
		}
	}
	if _, exists := query["currentAscension"]; exists {
		current, err := strconv.Atoi(query.Get("currentAscension"))
		if err != nil {
			planHTTPError(c, fmt.Errorf("当前突破阶段必须是整数"))
			return
		}
		target.CurrentAscension = &current
	}
	options.Target = &target
	// 保留参数是否存在的区别，bagAccount= 明确选择根目录兼容数据。
	if accounts, exists := query["bagAccount"]; exists {
		account := accounts[0]
		options.BagAccount = &account
	}
	info, err := getCharacterInfoWithOptions(c.Request.Context(), query.Get("name"), options)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": info})
}

// materialRequirement 是汇总远程材料需求时使用的内部结构。
type materialRequirement struct {
	ID       int
	Name     string
	Icon     string
	Required int64
}

// findAvatarByName 从面板缓存中查找指定角色，避免固定数组下标取错人。
func findAvatarByName(panel *Mihoyo.CharacterInfoResult, name string) (Mihoyo.GenshinAvatar, error) {
	if panel == nil {
		return Mihoyo.GenshinAvatar{}, fmt.Errorf("角色缓存为空")
	}
	target := normalizeMaterialName(name)
	for _, avatar := range panel.Avatars {
		if normalizeMaterialName(avatar.Name) == target {
			return avatar, nil
		}
	}
	// 面板可能显示“空”或“荧”，按旅行者别名查询时回退到对应角色 ID。
	if strings.HasPrefix(target, "旅行者") {
		for _, avatar := range panel.Avatars {
			if avatar.ID == 10000005 || avatar.ID == 10000007 {
				return avatar, nil
			}
		}
	}
	return Mihoyo.GenshinAvatar{}, fmt.Errorf("当前缓存中未找到角色: %s", name)
}

// buildCharacterTalents 保留面板显示的三个天赋等级，计算接口会单独限制目标等级。
func buildCharacterTalents(skills []Mihoyo.GenshinAvatarSkill) [3]int {
	var talents [3]int
	for index := range talents {
		talents[index] = 1
		if index < len(skills) && skills[index].Level > 0 {
			talents[index] = skills[index].Level
		}
	}
	return talents
}

// latestBagMaterialCounts 只读取最新一次扫描，防止已用完的材料沿用历史数量。
func latestBagMaterialCounts(betterGIAddress string) (map[string]int64, error) {
	return latestBagMaterialCountsForAccount(betterGIAddress, nil)
}

// latestBagMaterialCountsForAccount 只读取所选扫描用户，不在显式选择失败时借用其他用户数据。
func latestBagMaterialCountsForAccount(betterGIAddress string, account *string) (map[string]int64, error) {
	var records []BagScan.Record
	var err error
	if account == nil {
		records, err = BagScan.Latest(betterGIAddress)
	} else {
		records, err = BagScan.LatestAccount(betterGIAddress, *account)
	}
	if err != nil {
		return nil, err
	}
	return latestBagMaterialCountsFromRecords(records)
}

// latestBagMaterialCountsFromRecords 汇总最新扫描中的有效材料，便于独立验证时间与空数据行为。
func latestBagMaterialCountsFromRecords(records []BagScan.Record) (map[string]int64, error) {
	latestTime := time.Time{}
	latestText := ""
	for _, record := range records {
		if latestText == "" && strings.TrimSpace(record.Data) != "" {
			latestText = record.Data
		}
		if parsed := parseBagRecordTime(record.Data); parsed.After(latestTime) {
			latestTime = parsed
		}
	}

	// 时间不可解析时使用历史文件的首个扫描块；同块重复识别保留第一条。
	owned := make(map[string]int64)
	for _, record := range records {
		if !latestTime.IsZero() && !parseBagRecordTime(record.Data).Equal(latestTime) {
			continue
		}
		if latestTime.IsZero() && record.Data != latestText {
			continue
		}
		count, err := strconv.ParseInt(strings.TrimSpace(record.Num), 10, 64)
		if err != nil || count < 0 {
			continue
		}
		key := normalizeMaterialName(record.Cl)
		if key == "" {
			continue
		}
		if _, exists := owned[key]; !exists {
			owned[key] = count
		}
	}
	if len(owned) == 0 {
		return nil, fmt.Errorf("所选背包用户暂无可用扫描数据，请先完成背包扫描")
	}
	return owned, nil
}

// parseBagRecordTime 兼容背包扫描记录中的两种常见时间格式。
func parseBagRecordTime(value string) time.Time {
	for _, layout := range []string{"2006/1/2 15:04:05", "2006-1-2 15:04:05", time.RFC3339} {
		if parsed, err := time.ParseInLocation(layout, strings.TrimSpace(value), time.Local); err == nil {
			return parsed
		}
	}
	return time.Time{}
}

// normalizeMaterialName 统一空白和括号写法，兼容背包扫描与计算器材料名称。
func normalizeMaterialName(name string) string {
	replacer := strings.NewReplacer(" ", "", "\t", "", "　", "", "「", "[", "」", "]", "（", "(", "）", ")")
	return replacer.Replace(strings.TrimSpace(name))
}
