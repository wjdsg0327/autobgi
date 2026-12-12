package Automation

import (
	"auto-bgi/CDCollectionManagement"
	"auto-bgi/JsScript/BagScan"
	"auto-bgi/JsScript/TeyvatNotebook"
	"auto-bgi/MysSignIn"
	"auto-bgi/Notice"
	"auto-bgi/ScriptGroup"
	"auto-bgi/ScriptManagement"
	"auto-bgi/TaskCron"
	"auto-bgi/bgiStatus"
	"auto-bgi/config"
	"auto-bgi/task"
	"auto-bgi/warehouse"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// oneDragonMutationMu 串行保护自动化并行分支对同一类一条龙 JSON 的读改写。
var oneDragonMutationMu sync.Mutex

// CatalogOption 是自动化编辑器可选择的条件或动作定义。
type CatalogOption struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Operators   []string `json:"operators,omitempty"`
}

// AccountOption 是自动化页面使用的账号公开信息，不包含任何凭据。
type AccountOption struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Platform string       `json:"platform"`
	Roles    []RoleOption `json:"roles,omitempty"`
}

// RoleOption 是原神背包条件可固定选择的 UID 和区服。
type RoleOption struct {
	UID        string `json:"uid"`
	Region     string `json:"region"`
	RegionName string `json:"regionName"`
}

// WorkshopScriptOption 是凯瑟琳工坊脚本的安全目录项，只暴露稳定编号和显示名称。
type WorkshopScriptOption struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

// WorkshopQueueOption 是凯瑟琳工坊队列的安全目录项，不暴露脚本路径或启动参数。
type WorkshopQueueOption struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	ScriptCount int    `json:"scriptCount"`
}

// Catalog 汇总自动化编辑器所需的服务端目录和数据源名称。
type Catalog struct {
	Conditions          []CatalogOption                             `json:"conditions"`
	Actions             []CatalogOption                             `json:"actions"`
	LogicalOperators    []string                                    `json:"logicalOperators"`
	BagScanAccounts     []BagScan.Account                           `json:"bagScanAccounts"`
	BagScanMaterials    []string                                    `json:"bagScanMaterials"`
	NotebookMaterials   []string                                    `json:"notebookMaterials"`
	NotebookSources     []string                                    `json:"notebookSources"`
	GenshinBagMaterials []string                                    `json:"genshinBagMaterials"`
	OneDragonConfigs    []bgiStatus.OneDragonConfigSummary          `json:"oneDragonConfigs"`
	OneDragonGroups     map[string][]bgiStatus.OneDragonTask        `json:"oneDragonGroups"`
	ScriptGroups        []ScriptGroup.GroupSummary                  `json:"scriptGroups"`
	WorkshopScripts     []WorkshopScriptOption                      `json:"workshopScripts"`
	WorkshopQueues      []WorkshopQueueOption                       `json:"workshopQueues"`
	RouteFolders        []CDCollectionManagement.RouteFolderCatalog `json:"routeFolders"`
	// 以下兼容字段让现有前端下拉组件无需理解领域目录的分层结构。
	Groups            []string        `json:"groups"`
	Materials         []string        `json:"materials"`
	OneLongs          []string        `json:"oneLongs"`
	CollectionFolders []string        `json:"collectionFolders"`
	NoticeChannels    []string        `json:"noticeChannels"`
	GenshinAccounts   []AccountOption `json:"genshinAccounts"`
	SourceErrors      []string        `json:"sourceErrors,omitempty"`
}

// MaterialValue 是条件求值使用的统一材料数量快照。
type MaterialValue struct {
	Source     string    `json:"source"`
	Account    string    `json:"account,omitempty"`
	Material   string    `json:"material"`
	Count      int64     `json:"count"`
	RecordedAt time.Time `json:"recordedAt,omitempty"`
	Stale      bool      `json:"stale"`
}

// OneDragonGroupValue 是一条龙配置组状态条件的统一结果。
type OneDragonGroupValue struct {
	ConfigName string `json:"configName"`
	GroupName  string `json:"groupName"`
	Enabled    bool   `json:"enabled"`
}

// BuildCatalog 枚举自动化编辑器的安全选择项。
// includeLive 为 true 时读取默认角色米游社背包名称，失败信息保留在 SourceErrors 中。
func BuildCatalog(includeLive bool) Catalog {
	return buildCatalog(includeLive, true)
}

// buildCatalog 可仅枚举账号及记录文件；材料选择器会在确定来源后单独读取最新数量。
func buildCatalog(includeLive, includeMaterials bool) Catalog {
	catalog := Catalog{
		Conditions: []CatalogOption{
			{ID: "weekday", Label: "星期", Description: "使用本机当前时区判断当前星期是否等于指定星期", Operators: []string{"eq"}},
			{ID: "bag_scan_material", Label: "背包扫描数量", Description: "读取背包扫描脚本的最新快照", Operators: []string{"eq", "neq", "gt", "gte", "lt", "lte"}},
			{ID: "teyvat_notebook_material", Label: "提瓦特记事本数量", Description: "读取提瓦特记事本的最新材料记录", Operators: []string{"eq", "neq", "gt", "gte", "lt", "lte"}},
			{ID: "genshin_bag_material", Label: "原神背包数量", Description: "读取所选米游社账号、UID 和区服的最新背包数量", Operators: []string{"eq", "neq", "gt", "gte", "lt", "lte"}},
			{ID: "one_dragon_group_enabled", Label: "一条龙配置组是否开启", Description: "读取一条龙配置文件中的配置组状态", Operators: []string{"eq", "neq"}},
			{ID: "dog_food_b_line_today", Label: "狗粮批发今天是否跑 B 线", Description: "读取当前账户狗粮批发记录中今天的计划线路"},
		},
		Actions: []CatalogOption{
			{ID: "start_groups", Label: "启动配置组", Description: "按顺序启动一个或多个 BetterGI 配置组"},
			{ID: "start_one_dragon", Label: "启动一条龙", Description: "启动指定名称的一条龙配置"},
			{ID: "set_group_enabled", Label: "开启或关闭一条龙配置组", Description: "修改指定一条龙中的配置组启用状态"},
			{ID: "set_all_groups_enabled", Label: "开启或关闭一条龙全部配置组", Description: "修改指定一条龙中的全部配置组启用状态"},
			{ID: "set_collection_folder_enabled", Label: "启用或禁用采集文件夹路线", Description: "递归切换文件夹中的 JSON 路线"},
			// 脚本可多选，留空时使用值班表的批量更新逻辑。
			{ID: updateScriptsAction, Label: "更新脚本", Description: "更新选中的本地脚本，未选择时检查全部已安装脚本"},
			{ID: "run_workshop", Label: "执行凯瑟琳工坊脚本或队列", Description: "启动已保存的凯瑟琳工坊脚本或队列"},
			{ID: "send_notice", Label: "发送通知", Description: "使用当前通知渠道发送文本"},
		},
		LogicalOperators:    []string{"all", "any"},
		BagScanAccounts:     []BagScan.Account{},
		BagScanMaterials:    []string{},
		NotebookMaterials:   []string{},
		NotebookSources:     []string{},
		GenshinBagMaterials: []string{},
		OneDragonConfigs:    []bgiStatus.OneDragonConfigSummary{},
		OneDragonGroups:     map[string][]bgiStatus.OneDragonTask{},
		ScriptGroups:        []ScriptGroup.GroupSummary{},
		WorkshopScripts:     []WorkshopScriptOption{},
		WorkshopQueues:      []WorkshopQueueOption{},
		RouteFolders:        []CDCollectionManagement.RouteFolderCatalog{},
		Groups:              []string{},
		Materials:           []string{},
		OneLongs:            []string{},
		CollectionFolders:   []string{},
		NoticeChannels:      []string{"current", "qq", "wechat", "telegram", "feishu"},
		GenshinAccounts:     []AccountOption{},
	}

	betterGIAddress := config.Cfg.BetterGIAddress
	if accounts, err := BagScan.Accounts(betterGIAddress); err != nil {
		catalog.SourceErrors = append(catalog.SourceErrors, "背包扫描账户："+err.Error())
	} else {
		for _, account := range accounts {
			account.Account = bagScanAccountID(account.Account)
			catalog.BagScanAccounts = append(catalog.BagScanAccounts, account)
		}
		if includeMaterials {
			catalog.BagScanMaterials = bagScanMaterials(betterGIAddress, accounts, &catalog.SourceErrors)
		}
	}
	if TeyvatNotebook.IsInstalled(betterGIAddress) {
		if sources, err := TeyvatNotebook.Sources(betterGIAddress); err != nil {
			catalog.SourceErrors = append(catalog.SourceErrors, "提瓦特记事本："+err.Error())
		} else {
			catalog.NotebookSources = sources
		}
		if includeMaterials {
			if records, err := TeyvatNotebook.List(betterGIAddress); err != nil {
				catalog.SourceErrors = append(catalog.SourceErrors, "提瓦特记事本材料："+err.Error())
			} else {
				catalog.NotebookMaterials = notebookMaterials(records)
			}
		}
	}
	if configs, err := bgiStatus.ListOneDragonConfigCatalog(); err != nil {
		catalog.SourceErrors = append(catalog.SourceErrors, "一条龙配置："+err.Error())
	} else {
		catalog.OneDragonConfigs = configs
		for _, configItem := range configs {
			catalog.OneLongs = append(catalog.OneLongs, configItem.Name)
		}
		for _, configItem := range configs {
			groups, groupErr := bgiStatus.ListOneDragonGroupCatalog(configItem.Name)
			if groupErr != nil {
				catalog.SourceErrors = append(catalog.SourceErrors, fmt.Sprintf("一条龙配置 %s：%v", configItem.Name, groupErr))
				continue
			}
			catalog.OneDragonGroups[configItem.Name] = groups
		}
	}
	if groups, err := ScriptGroup.ListGroupSummaries(); err != nil {
		catalog.SourceErrors = append(catalog.SourceErrors, "配置组："+err.Error())
	} else {
		catalog.ScriptGroups = groups
		for _, group := range groups {
			catalog.Groups = append(catalog.Groups, group.Name)
		}
	}
	// 凯瑟琳工坊目录只返回编号、名称和脚本数量，避免前端接触本机路径及启动参数。
	if scripts, err := ScriptManagement.List(); err != nil {
		catalog.SourceErrors = append(catalog.SourceErrors, "凯瑟琳工坊脚本："+err.Error())
	} else {
		for _, script := range scripts {
			catalog.WorkshopScripts = append(catalog.WorkshopScripts, WorkshopScriptOption{ID: script.ID, Name: script.Nickname})
		}
	}
	if queues, err := ScriptManagement.ListQueues(); err != nil {
		catalog.SourceErrors = append(catalog.SourceErrors, "凯瑟琳工坊队列："+err.Error())
	} else {
		for _, queue := range queues {
			catalog.WorkshopQueues = append(catalog.WorkshopQueues, WorkshopQueueOption{ID: queue.ID, Name: queue.Name, ScriptCount: len(queue.Scripts)})
		}
	}
	if folders, err := CDCollectionManagement.ListRouteFolderCatalog(); err != nil {
		catalog.SourceErrors = append(catalog.SourceErrors, "采集路线文件夹："+err.Error())
	} else {
		catalog.RouteFolders = folders
		for _, folder := range folders {
			catalog.CollectionFolders = append(catalog.CollectionFolders, folder.ID)
		}
	}
	// 身份目录来自本地账户库，列举 UID 和区服时不需要联网读背包。
	if manager, managerErr := MysSignIn.DefaultManager(); managerErr == nil {
		if accounts, accountErr := manager.ListAccounts(); accountErr == nil {
			for _, account := range accounts {
				roles := make([]RoleOption, 0, len(account.Roles))
				for _, role := range account.Roles {
					roles = append(roles, RoleOption{UID: role.UID, Region: role.Region, RegionName: role.RegionName})
				}
				catalog.GenshinAccounts = append(catalog.GenshinAccounts, AccountOption{ID: account.ID, Name: account.Name, Platform: account.Platform, Roles: roles})
			}
		} else {
			catalog.SourceErrors = append(catalog.SourceErrors, "原神账号："+accountErr.Error())
		}
	} else {
		catalog.SourceErrors = append(catalog.SourceErrors, "原神账号："+managerErr.Error())
	}
	if includeLive && includeMaterials {
		_, _, counts, err := config.DefaultBagInfo()
		if err != nil && counts == nil {
			catalog.SourceErrors = append(catalog.SourceErrors, "原神背包："+err.Error())
		} else {
			catalog.GenshinBagMaterials = sortedMaterialNames(counts)
			if err != nil {
				catalog.SourceErrors = append(catalog.SourceErrors, "原神背包（使用过期缓存）："+err.Error())
			}
		}
	}
	// 合并三类来源的材料名称，页面仍可按来源字段进一步筛选。
	catalog.Materials = sortedSetFromLists(catalog.BagScanMaterials, catalog.NotebookMaterials, catalog.GenshinBagMaterials)
	return catalog
}

// sortedSetFromLists 合并多个材料目录并返回稳定排序结果。
func sortedSetFromLists(lists ...[]string) []string {
	set := make(map[string]struct{})
	for _, list := range lists {
		for _, value := range list {
			if strings.TrimSpace(value) != "" {
				set[strings.TrimSpace(value)] = struct{}{}
			}
		}
	}
	return sortedSet(set)
}

// ReadBagScanMaterial 读取指定账户背包扫描的最新材料数量。
func ReadBagScanMaterial(account, material string) (MaterialValue, error) {
	material = strings.TrimSpace(material)
	if material == "" {
		return MaterialValue{}, errors.New("背包扫描材料名称不能为空")
	}
	account = strings.TrimSpace(account)
	var records []BagScan.Record
	var err error
	if account == "" {
		records, err = BagScan.Latest(config.Cfg.BetterGIAddress)
	} else {
		// 自动化根账号始终绑定记录根目录，不随默认账号切换。
		if account == bagScanRootID {
			account = ""
		}
		records, err = BagScan.LatestAccount(config.Cfg.BetterGIAddress, account)
	}
	if err != nil {
		return MaterialValue{}, err
	}
	var count int64
	found := false
	for _, record := range records {
		if strings.TrimSpace(record.Cl) != material {
			continue
		}
		value, parseErr := strconv.ParseInt(strings.TrimSpace(record.Num), 10, 64)
		if parseErr != nil {
			return MaterialValue{}, fmt.Errorf("背包扫描材料 %s 数量格式错误: %w", material, parseErr)
		}
		count += value
		found = true
	}
	if !found {
		return MaterialValue{}, fmt.Errorf("背包扫描最新快照中没有材料 %s", material)
	}
	return MaterialValue{Source: "bag_scan", Account: account, Material: material, Count: count}, nil
}

// ReadNotebookMaterial 读取提瓦特记事本中某材料的最新记录。
func ReadNotebookMaterial(material string) (MaterialValue, error) {
	material = strings.TrimSpace(material)
	if material == "" {
		return MaterialValue{}, errors.New("提瓦特记事本材料名称不能为空")
	}
	if !TeyvatNotebook.IsInstalled(config.Cfg.BetterGIAddress) {
		return MaterialValue{}, errors.New("提瓦特记事本脚本未安装")
	}
	records, err := TeyvatNotebook.List(config.Cfg.BetterGIAddress)
	if err != nil {
		return MaterialValue{}, err
	}
	var selected TeyvatNotebook.Record
	var selectedTime time.Time
	found := false
	for _, record := range records {
		if notebookMaterialName(record.Cl) != material {
			continue
		}
		recordTime := parseRecordTime(record.Data)
		if !found || recordTime.After(selectedTime) {
			selected, selectedTime, found = record, recordTime, true
		}
	}
	if !found {
		return MaterialValue{}, fmt.Errorf("提瓦特记事本中没有材料 %s", material)
	}
	count, err := strconv.ParseInt(strings.TrimSpace(selected.Num), 10, 64)
	if err != nil {
		return MaterialValue{}, fmt.Errorf("提瓦特记事本材料 %s 数量格式错误: %w", material, err)
	}
	return MaterialValue{Source: "teyvat_notebook", Material: material, Count: count, RecordedAt: selectedTime}, nil
}

// ReadGenshinBagMaterial 读取默认角色的原神背包数量，并标记是否使用过期缓存。
func ReadGenshinBagMaterial(material string) (MaterialValue, error) {
	material = strings.TrimSpace(material)
	if material == "" {
		return MaterialValue{}, errors.New("原神背包材料名称不能为空")
	}
	role, _, counts, err := config.DefaultBagInfo()
	if err != nil && counts == nil {
		return MaterialValue{}, err
	}
	count, ok := counts[material]
	if !ok {
		return MaterialValue{}, fmt.Errorf("原神背包中没有材料 %s", material)
	}
	return MaterialValue{Source: "genshin_bag", Account: role.GameId, Material: material, Count: count, Stale: err != nil}, err
}

// ReadOneDragonGroupEnabled 读取指定一条龙中配置组当前是否开启。
func ReadOneDragonGroupEnabled(configName, groupName string) (OneDragonGroupValue, error) {
	configName, groupName = strings.TrimSpace(configName), strings.TrimSpace(groupName)
	if configName == "" || groupName == "" {
		return OneDragonGroupValue{}, errors.New("一条龙名称和配置组名称不能为空")
	}
	groups, err := bgiStatus.ListOneDragonGroupCatalog(configName)
	if err != nil {
		return OneDragonGroupValue{}, err
	}
	for _, group := range groups {
		if group.Name == groupName {
			return OneDragonGroupValue{ConfigName: configName, GroupName: groupName, Enabled: group.Enabled}, nil
		}
	}
	return OneDragonGroupValue{}, fmt.Errorf("一条龙 %s 中没有配置组 %s", configName, groupName)
}

// StartGroups 作为自动化动作适配现有配置组启动逻辑。
func StartGroups(groups []string) error {
	cleaned := cleanNames(groups)
	if len(cleaned) == 0 {
		return errors.New("至少需要一个配置组")
	}
	return task.StartGroups(cleaned)
}

// StartOneDragon 作为自动化动作适配现有一条龙启动逻辑。
func StartOneDragon(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("一条龙名称不能为空")
	}
	return task.StartOneDragon(name)
}

// SetOneDragonGroupStatus 作为自动化动作适配现有一条龙配置组状态写入逻辑。
func SetOneDragonGroupStatus(configName string, groups []string, enabled bool) error {
	configName = strings.TrimSpace(configName)
	if configName == "" {
		return errors.New("一条龙名称不能为空")
	}
	oneDragonMutationMu.Lock()
	defer oneDragonMutationMu.Unlock()
	cleaned := cleanNames(groups)
	// 与定时任务保持一致，写入一条龙配置前先创建可恢复备份。
	if err := TaskCron.BackupBeforeOneDragonMutation(); err != nil {
		return fmt.Errorf("修改一条龙配置组前备份失败: %w", err)
	}
	return bgiStatus.SetOneDragonGroupsStatus(configName+".json", cleaned, enabled)
}

// updateScripts 使用值班表相同的脚本屋入口，同步等待更新结束后再继续流程。
func updateScripts(names []string) (string, error) {
	var summary warehouse.NewScriptHouseUpdateSummary
	var err error
	if len(names) == 0 {
		summary, err = warehouse.BatchUpdateNewScriptHouseScripts()
	} else {
		summary, err = warehouse.UpdateSelectedNewScriptHouseScripts(names)
	}
	// 仓库或下载失败时也可能已有部分脚本的处理结果，一起保存在节点记录中。
	message := summary.SummaryText()
	if err != nil {
		if len(summary.Updated)+len(summary.Skipped)+len(summary.Failures) == 0 {
			return "", fmt.Errorf("更新脚本失败: %w", err)
		}
		return message, fmt.Errorf("%s；更新脚本失败: %w", message, err)
	}
	// 两种范围全部无需更新时都通知一次；指定更新还通知本次成功更新的脚本。
	if text := summary.NoticeText(len(names) > 0); text != "" {
		SendNotice(text, "current")
	}
	// 仓库会继续处理其他脚本，单项失败通过摘要返回，供流程记录和重试。
	if len(summary.Failures) > 0 {
		return message, errors.New(message)
	}
	return message, nil
}

// SendNotice 作为自动化动作适配当前通知配置。
func SendNotice(message, channel string) {
	message = strings.TrimSpace(message)
	if message == "" {
		message = "自动化规则已触发"
	}
	channel = normalizeNoticeChannel(channel)
	Notice.SentText(message, channel)
}

// normalizeNoticeChannel 将页面短名称映射为通知模块实际支持的渠道名称。
func normalizeNoticeChannel(channel string) string {
	switch strings.ToLower(strings.TrimSpace(channel)) {
	case "", "current":
		return config.Cfg.Notice.Type
	case "qq":
		return "OneBot"
	case "qqbot":
		return "QQBot"
	case "wechat":
		return "Wechat"
	case "telegram", "tg":
		return "TG"
	case "feishu", "fei_shu":
		return "FeiShu"
	default:
		return strings.TrimSpace(channel)
	}
}

// ToggleRouteFolder 作为自动化动作适配采集管理文件夹启停逻辑。
func ToggleRouteFolder(folderID string, disabled bool) (CDCollectionManagement.RouteFolderToggleResult, error) {
	return CDCollectionManagement.ToggleRouteFolder(folderID, disabled)
}

// bagScanMaterials 枚举全部扫描账户最新快照中的材料名称。
func bagScanMaterials(address string, accounts []BagScan.Account, sourceErrors *[]string) []string {
	set := make(map[string]struct{})
	for _, account := range accounts {
		snapshot, err := BagScan.LatestSnapshotAccount(address, account.Account)
		if err != nil {
			*sourceErrors = append(*sourceErrors, fmt.Sprintf("背包扫描账户 %s：%v", account.Label, err))
			continue
		}
		for _, record := range snapshot.Records {
			if name := strings.TrimSpace(record.Cl); name != "" {
				set[name] = struct{}{}
			}
		}
	}
	return sortedSet(set)
}

// notebookMaterials 枚举提瓦特记事本中去重后的原始材料名称。
func notebookMaterials(records []TeyvatNotebook.Record) []string {
	set := make(map[string]struct{})
	for _, record := range records {
		if name := notebookMaterialName(record.Cl); name != "" {
			set[name] = struct{}{}
		}
	}
	return sortedSet(set)
}

// notebookMaterialName 去掉记事本文件名前缀，兼容材料名称自身包含短横线。
func notebookMaterialName(value string) string {
	value = strings.TrimSpace(value)
	separator := strings.Index(value, "-")
	if separator >= 0 && separator < len(value)-1 {
		return strings.TrimSpace(value[separator+1:])
	}
	return value
}

// sortedMaterialNames 返回稳定排序的材料名称。
func sortedMaterialNames(values map[string]int64) []string {
	set := make(map[string]struct{}, len(values))
	for name := range values {
		if strings.TrimSpace(name) != "" {
			set[strings.TrimSpace(name)] = struct{}{}
		}
	}
	return sortedSet(set)
}

// sortedSet 将目录名称按不区分大小写顺序返回。
func sortedSet(values map[string]struct{}) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Slice(result, func(i, j int) bool {
		left, right := strings.ToLower(result[i]), strings.ToLower(result[j])
		if left == right {
			return result[i] < result[j]
		}
		return left < right
	})
	return result
}

// cleanNames 去除动作参数中的空名称并保持用户输入顺序。
func cleanNames(values []string) []string {
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

// parseRecordTime 兼容两个本地脚本使用的常见时间格式。
func parseRecordTime(value string) time.Time {
	for _, layout := range []string{"2006/1/2 15:04:05", "2006-1-2 15:04:05", time.RFC3339} {
		if parsed, err := time.ParseInLocation(layout, strings.TrimSpace(value), time.Local); err == nil {
			return parsed
		}
	}
	return time.Time{}
}
