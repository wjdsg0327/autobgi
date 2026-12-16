package CharacterPlanService

import (
	"auto-bgi/bgipath"
	"auto-bgi/characterDevelopment"
	"auto-bgi/config"
	"auto-bgi/models"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"gorm.io/gorm"
)

// workbenchMutex 串行化本模块的预览与提交，提交还会核对预览时的外部文件版本。
var workbenchMutex sync.Mutex

// workbenchWriteRequest 在同一个协议中描述草稿、删除、重试和备份恢复。
type workbenchWriteRequest struct {
	ID             uint                `json:"id"`
	Name           string              `json:"name"`
	CharacterName  string              `json:"characterName"`
	CharacterNames []string            `json:"characterNames"`
	UID            string              `json:"uid"`
	Region         string              `json:"region"`
	BagAccount     *string             `json:"bagAccount"`
	RankedGroup    string              `json:"rankedGroup"`
	OneLong        string              `json:"oneLong"`
	Targets        []cultivationTarget `json:"targets"`
	Paused         bool                `json:"paused"`
	Priority       int                 `json:"priority"`
	IsRanked       *bool               `json:"isRanked"`
	IsTalent       *bool               `json:"isTalent"`
	Action         string              `json:"action"`
	RecordID       uint                `json:"recordId"`
	PreviewToken   string              `json:"previewToken"`
	UpdatedAt      string              `json:"updatedAt"`
}

// groupBackup 同时保存前后内容，恢复和异常退出恢复均以完整文件版本为依据。
type groupBackup struct {
	Group        string `json:"group"`
	Before       []byte `json:"before"`
	After        []byte `json:"after"`
	EditorBefore string `json:"editorBefore,omitempty"` // 可视化填写恢复时同时还原自动填写角色。
	EditorAfter  string `json:"editorAfter,omitempty"`  // 与文件版本一起核对，避免覆盖后续草稿。
}

// settingChange 只向预览公开培养脚本的变化，备份中的完整配置不从列表接口返回。
type settingChange struct {
	Field   string `json:"field"`
	Before  any    `json:"before"`
	After   any    `json:"after"`
	Project string `json:"project,omitempty"` // 同组重复培养脚本的清理也需逐项展示。
}

// groupPreview 显示实际受影响配置组和脚本容量，不允许前端自行推断槽位上限。
type groupPreview struct {
	Name        string          `json:"name"`
	Changed     bool            `json:"changed"`
	Changes     []settingChange `json:"changes"`
	TalentUsed  int             `json:"talentUsed"`
	TalentSlots int             `json:"talentSlots"`
	BossUsed    int             `json:"bossUsed"`
	BossSlots   int             `json:"bossSlots"`
}

// workbenchPreview 与真正提交复用同一计算过程，版本指纹包含计划、面板、脚本容量和文件。
type workbenchPreview struct {
	Token       string                `json:"token"`
	Action      string                `json:"action"`
	Plan        *models.CharacterPlan `json:"plan"`
	Groups      []groupPreview        `json:"groups"`
	Warnings    []string              `json:"warnings"`
	before      *models.CharacterPlan
	files       []groupBackup
	batchBefore []models.CharacterPlan // 旧计划可以整组绑定，避免逐条保存被未绑定同伴阻塞。
	batchAfter  []models.CharacterPlan // 批量操作与单条操作使用相同事务和备份机制。
}

// planHTTPError 统一输出业务错误，前端保留原草稿并显示可操作原因。
func planHTTPError(c *gin.Context, err error) {
	c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
}

// mapGroups 返回计划涉及的配置组集合，排序在实际读写时统一执行。
func mapGroups(plans []models.CharacterPlan) map[string]bool {
	result := map[string]bool{}
	for _, plan := range plans {
		if plan.RankedGroup != "" {
			result[plan.RankedGroup] = true
		}
	}
	return result
}

// checkedGroupPath 限制普通配置文件及真实目录边界，拒绝路径穿越和文件链接。
func checkedGroupPath(group string) (string, error) {
	if group == "" || strings.TrimSpace(group) != group || strings.HasSuffix(group, ".") ||
		strings.ContainsAny(group, `\/:*?"<>|`) || strings.ContainsFunc(group, unicode.IsControl) ||
		group == "." || group == ".." || utf8.RuneCountInString(group) > 120 {
		return "", fmt.Errorf("配置组名称不合法")
	}
	root := filepath.Join(bgipath.UserDirOrDefault(config.Cfg.BetterGIAddress), "ScriptGroup")
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("读取配置组目录失败: %w", err)
	}
	path := filepath.Join(root, group+".json")
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("配置组 %s 不存在或无法读取: %w", group, err)
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("配置组 %s 必须是普通 JSON 文件", group)
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(resolvedRoot, resolved)
	if err != nil || filepath.IsAbs(relative) || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("配置组路径超出允许目录")
	}
	return path, nil
}

// canonicalGroupName 使用磁盘上的真实文件名合并 Windows 大小写别名，避免同一文件被当作两组。
func canonicalGroupName(group string) (string, error) {
	path, err := checkedGroupPath(group)
	if err != nil {
		return "", err
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if strings.EqualFold(entry.Name(), group+".json") {
			return strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())), nil
		}
	}
	return "", fmt.Errorf("配置组 %s 不存在", group)
}

// normalizeWorkbenchPlan 对身份、目标与字段范围进行服务端验证，不信任页面生成的数据。
func normalizeWorkbenchPlan(req workbenchWriteRequest) (models.CharacterPlan, error) {
	plan := models.CharacterPlan{
		ID: req.ID, Name: strings.TrimSpace(req.Name), UID: strings.TrimSpace(req.UID), Region: strings.TrimSpace(req.Region),
		BagAccount: req.BagAccount, RankedGroup: strings.TrimSpace(req.RankedGroup), OneLong: strings.TrimSpace(req.OneLong),
		IsRanked: selectedMaterial(req.IsRanked), IsTalent: selectedMaterial(req.IsTalent), Paused: req.Paused, Priority: req.Priority,
	}
	names, err := normalizeCharacterPlanNames(req.CharacterNames, req.CharacterName)
	if err != nil {
		return plan, err
	}
	plan.CharacterName = strings.Join(names, ",")
	if plan.Name == "" {
		plan.Name = strings.Join(names, "、") + "培养"
	}
	if utf8.RuneCountInString(plan.Name) > 80 || strings.ContainsFunc(plan.Name, unicode.IsControl) {
		return plan, fmt.Errorf("计划名称不能超过 80 个字或包含控制字符")
	}
	if plan.Priority == 0 {
		plan.Priority = 100
	}
	if plan.Priority < 1 || plan.Priority > 9999 {
		return plan, fmt.Errorf("优先级须在 1～9999 之间，数字越小越优先")
	}
	canonicalGroup, err := canonicalGroupName(plan.RankedGroup)
	if err != nil {
		return plan, err
	}
	plan.RankedGroup = canonicalGroup
	cache, err := boundCharacterCache(plan.UID, plan.Region)
	if err != nil {
		return plan, err
	}
	panel, err := panelFromBoundCache(cache)
	if err != nil {
		return plan, err
	}
	if plan.BagAccount == nil {
		return plan, fmt.Errorf("请先绑定背包扫描账户")
	}
	if !plan.Paused {
		// 暂停只撤销库存和脚本占用，扫描文件暂时缺失时也应允许停用已有计划。
		if _, err := readBagSnapshot(plan.BagAccount); err != nil {
			return plan, err
		}
	}
	seen := map[string]bool{}
	targets := make([]cultivationTarget, 0, len(names))
	for _, name := range names {
		target := defaultCultivationTarget(name)
		for _, candidate := range req.Targets {
			if candidate.Name == name {
				if seen[name] {
					return plan, fmt.Errorf("角色 %s 的培养目标重复", name)
				}
				target, seen[name] = candidate, true
			}
		}
		avatar, err := findAvatarByName(panel, name)
		if err != nil {
			return plan, err
		}
		if _, err := effectiveCultivationTarget(avatar, target, plan.IsRanked, plan.IsTalent); err != nil {
			return plan, err
		}
		targets = append(targets, target)
	}
	for _, target := range req.Targets {
		if !seen[target.Name] {
			return plan, fmt.Errorf("培养目标包含未选择的角色 %s", target.Name)
		}
	}
	data, err := json.Marshal(targets)
	plan.TargetsJSON = string(data)
	return plan, err
}

// hashJSON 使用稳定 JSON 编码计算版本，防止旧预览覆盖其他窗口刚修改的数据。
func hashJSON(value any) string {
	data, _ := json.Marshal(value)
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

// scriptSettingsFromBytes 定位新旧角色培养项目，用于逐字段展示迁移前后的差异。
func scriptSettingsFromBytes(data []byte) map[int]map[string]any {
	result := map[int]map[string]any{}
	// 按项目位置区分同组新旧脚本，避免预览只显示首个项目而漏掉重复项目的清理。
	gjson.GetBytes(data, "projects").ForEach(func(index, project gjson.Result) bool {
		name, folder := project.Get("name").String(), project.Get("folderName").String()
		if name == "角色养成一条龙" || folder == "角色养成一条龙" || name == "批量讨伐角色养成材料BOSS" || folder == "批量讨伐角色养成材料BOSS" {
			settings := map[string]any{}
			project.Get("jsScriptSettingsObject").ForEach(func(key, value gjson.Result) bool {
				settings[key.String()] = value.Value()
				return true
			})
			settings["脚本名称"], settings["脚本状态"] = name, project.Get("status").String()
			result[int(index.Int())] = settings
		}
		return true
	})
	return result
}

// describeGroupDiff 使用实际生成的文件内容计算差异与槽位数量。
func describeGroupDiff(file groupBackup) groupPreview {
	before, after := scriptSettingsFromBytes(file.Before), scriptSettingsFromBytes(file.After)
	capacity := readCharacterDevelopmentScriptSlotConfig()
	result := groupPreview{Name: file.Group, Changed: string(file.Before) != string(file.After), Changes: []settingChange{}, TalentSlots: capacity.TalentSlots, BossSlots: capacity.BossSlots}
	projects := map[int]bool{}
	for index := range before {
		projects[index] = true
	}
	for index := range after {
		projects[index] = true
	}
	orderedProjects := make([]int, 0, len(projects))
	for index := range projects {
		orderedProjects = append(orderedProjects, index)
	}
	sort.Ints(orderedProjects)
	for _, index := range orderedProjects {
		keys := map[string]bool{}
		for key := range before[index] {
			keys[key] = true
		}
		for key, value := range after[index] {
			keys[key] = true
			if strings.HasPrefix(key, "talentBookName") && value != "无" && value != "" {
				result.TalentUsed++
			}
			if strings.HasPrefix(key, "bossName") && value != "无" && value != "" {
				result.BossUsed++
			}
		}
		ordered := []string{}
		for key := range keys {
			ordered = append(ordered, key)
		}
		sort.Strings(ordered)
		projectLabel := ""
		if len(projects) > 1 {
			projectLabel = fmt.Sprintf("项目 %d", index+1)
		}
		for _, key := range ordered {
			if !reflect.DeepEqual(before[index][key], after[index][key]) {
				result.Changes = append(result.Changes, settingChange{Field: key, Before: before[index][key], After: after[index][key], Project: projectLabel})
			}
		}
	}
	return result
}

// prepareWorkbench 只读取快照并构造候选，所有写接口在锁内复用这份预览。
func prepareWorkbench(req workbenchWriteRequest) (workbenchPreview, error) {
	result := workbenchPreview{Action: req.Action, Groups: []groupPreview{}, Warnings: []string{}, files: []groupBackup{}}
	if result.Action == "" {
		result.Action = "upsert"
	}
	if result.Action != "upsert" && result.Action != "delete" && result.Action != "sync" && result.Action != "restore" && result.Action != "bind" && result.Action != "recalculate" {
		return result, fmt.Errorf("未知的计划操作")
	}
	// 全量重算不能携带单条 ID，避免把纯配置重算误当作删除计划。
	if result.Action == "recalculate" && req.ID != 0 {
		return result, fmt.Errorf("重算配置不能指定单条计划 ID")
	}
	plans, err := listCharacterPlansAsc()
	if err != nil {
		return result, err
	}
	originalPlansHash := hashJSON(plans)
	for index := range plans {
		if plans[index].ID == req.ID {
			copy := plans[index]
			result.before = &copy
			break
		}
	}
	if result.Action == "restore" {
		return prepareRestore(req, plans)
	}
	if result.Action == "bind" {
		if req.ID != 0 {
			return result, fmt.Errorf("整组绑定不能指定单条计划 ID")
		}
		group, err := canonicalGroupName(req.RankedGroup)
		if err != nil {
			return result, err
		}
		req.RankedGroup = group
	}
	if req.ID != 0 && result.before == nil {
		return result, fmt.Errorf("计划已不存在，请刷新列表")
	}
	if result.Action != "upsert" && result.Action != "bind" && result.Action != "recalculate" && req.ID == 0 {
		return result, fmt.Errorf("请指定已保存的计划")
	}
	if result.before != nil && req.UpdatedAt != "" && result.before.UpdatedAt.Format(time.RFC3339Nano) != req.UpdatedAt {
		return result, fmt.Errorf("计划已被其他窗口修改，请重新加载后预览")
	}
	if result.Action == "upsert" {
		next, err := normalizeWorkbenchPlan(req)
		if err != nil {
			return result, err
		}
		if result.before != nil {
			next.CreatedAt, next.UpdatedAt, next.SyncedAt, next.SyncStatus = result.before.CreatedAt, result.before.UpdatedAt, result.before.SyncedAt, result.before.SyncStatus
		}
		result.Plan = &next
	} else if result.Action == "sync" {
		next := *result.before
		if next.UID == "" || next.Region == "" {
			return result, fmt.Errorf("旧计划需要先绑定账号并保存")
		}
		result.Plan = &next
	}
	nextPlans := make([]models.CharacterPlan, 0, len(plans)+1)
	for _, plan := range plans {
		if req.ID == 0 || plan.ID != req.ID {
			nextPlans = append(nextPlans, plan)
		}
	}
	if result.Plan != nil {
		nextPlans = append(nextPlans, *result.Plan)
	}
	// 旧记录按组一次绑定明确选择的身份，逐个验证角色与目标后再一起提交。
	if result.Action == "bind" {
		if req.UID == "" || req.Region == "" || req.BagAccount == nil {
			return result, fmt.Errorf("请先选择要绑定的面板与扫描账户")
		}
		for index, plan := range nextPlans {
			if !strings.EqualFold(plan.RankedGroup, req.RankedGroup) || plan.UID != "" && plan.Region != "" && plan.BagAccount != nil {
				continue
			}
			targets, err := targetsForPlan(plan)
			if err != nil {
				return result, err
			}
			ranked, talent := plan.IsRanked, plan.IsTalent
			binding := workbenchWriteRequest{ID: plan.ID, Name: plan.Name, CharacterName: plan.CharacterName,
				UID: req.UID, Region: req.Region, BagAccount: req.BagAccount, RankedGroup: plan.RankedGroup, OneLong: plan.OneLong,
				Targets: targets, Priority: plan.Priority, Paused: plan.Paused, IsRanked: &ranked, IsTalent: &talent}
			next, err := normalizeWorkbenchPlan(binding)
			if err != nil {
				return result, err
			}
			next.CreatedAt, next.UpdatedAt, next.SyncedAt, next.SyncStatus = plan.CreatedAt, plan.UpdatedAt, plan.SyncedAt, plan.SyncStatus
			result.batchBefore = append(result.batchBefore, plan)
			result.batchAfter = append(result.batchAfter, next)
			nextPlans[index] = next
			result.Warnings = append(result.Warnings, fmt.Sprintf("绑定「%s」到 %s / %s，扫描账户「%s」", next.Name, req.UID, req.Region, *req.BagAccount))
		}
		if len(result.batchAfter) == 0 {
			return result, fmt.Errorf("该配置组没有需要绑定的旧计划")
		}
	}
	affected := map[string]bool{}
	if result.before != nil {
		group, err := canonicalGroupName(result.before.RankedGroup)
		if err != nil {
			return result, err
		}
		affected[group] = true
	}
	if result.Plan != nil {
		affected[result.Plan.RankedGroup] = true
	}
	if result.Action == "bind" {
		affected[req.RankedGroup] = true
	}
	// 主动重算包含曾经同步过的空组，修复全部计划删除后被外部旧内容覆盖的配置。
	if result.Action == "recalculate" {
		affected, err = recalculationGroups(nextPlans)
		if err != nil {
			return result, err
		}
		result.Warnings = append(result.Warnings, "按剩余活动计划重算；没有活动计划的配置组会清空天赋书和 BOSS 名称、数量。")
	}
	// 同账号的材料目标跨配置组共享，增删改或暂停时一起重算相关组并生成完整备份。
	linkedIdentities := map[string]bool{}
	for _, plan := range []*models.CharacterPlan{result.before, result.Plan} {
		if plan != nil && planInventoryIdentity(*plan) != "" {
			linkedIdentities[planInventoryIdentity(*plan)] = true
		}
	}
	for _, plan := range append(append([]models.CharacterPlan{}, result.batchBefore...), result.batchAfter...) {
		if identity := planInventoryIdentity(plan); identity != "" {
			linkedIdentities[identity] = true
		}
	}
	for _, plan := range nextPlans {
		if !plan.Paused && linkedIdentities[planInventoryIdentity(plan)] {
			group, err := canonicalGroupName(plan.RankedGroup)
			if err != nil {
				return result, err
			}
			affected[group] = true
		}
	}
	if err := validateActiveCharacterConflicts(nextPlans, affected); err != nil {
		return result, err
	}
	ordered := []string{}
	for group := range affected {
		if group != "" {
			ordered = append(ordered, group)
		}
	}
	sort.Strings(ordered)
	panelVersions := map[string]string{}
	for _, group := range ordered {
		path, err := checkedGroupPath(group)
		if err != nil {
			return result, err
		}
		before, err := os.ReadFile(path)
		if err != nil {
			return result, err
		}
		groupPlans := []models.CharacterPlan{}
		for _, plan := range nextPlans {
			if strings.EqualFold(plan.RankedGroup, group) {
				groupPlans = append(groupPlans, plan)
				if !plan.Paused {
					cache, err := boundCharacterCache(plan.UID, plan.Region)
					if err != nil {
						return result, err
					}
					panelVersions[plan.UID+"\x00"+plan.Region] = hashJSON(cache)
				}
			}
		}
		settings, warnings, err := scriptSettingsForBoundPlansInPool(groupPlans, nextPlans)
		if err != nil {
			return result, err
		}
		after, err := characterDevelopment.RenderCharacterPlanScriptSettings(before, settings)
		if err != nil {
			return result, err
		}
		file := groupBackup{Group: group, Before: before, After: after}
		result.files = append(result.files, file)
		result.Groups = append(result.Groups, describeGroupDiff(file))
		result.Warnings = append(result.Warnings, warnings...)
	}
	result.Warnings = append(result.Warnings, "脚本接收完整目标库存量，页面预算单独扣减库存；同步不会启动游戏。")
	// 同一材料池可能影响多个配置组，相同提示仅展示一次并保留首次出现顺序。
	seenWarnings := map[string]bool{}
	uniqueWarnings := []string{}
	for _, warning := range result.Warnings {
		if !seenWarnings[warning] {
			seenWarnings[warning] = true
			uniqueWarnings = append(uniqueWarnings, warning)
		}
	}
	result.Warnings = uniqueWarnings
	// 指纹覆盖实际渲染文件、全部计划和绑定面板，确认后任何关键来源变化都要求重新预览。
	result.Token = hashJSON([]any{result.Action, result.Plan, result.before, result.batchBefore, result.batchAfter, originalPlansHash, result.files, panelVersions, readCharacterDevelopmentScriptSlotConfig()})
	return result, nil
}

// replaceGroupFile 先完整写入同目录临时文件，再替换目标；写入失败不会留下半份 JSON。
func replaceGroupFile(group string, content []byte) error {
	path, err := checkedGroupPath(group)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".abgi-plan-*.tmp")
	if err != nil {
		return err
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	if _, err := temporary.Write(content); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Chmod(info.Mode().Perm()); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	// Windows 的 os.Rename 支持替换普通文件，替换失败由上层用原始快照恢复整个批次。
	return os.Rename(temporaryName, path)
}

// rollbackGroupFiles 只恢复仍属于本批次的文件；外部编辑过的文件保留并明确要求处理。
func rollbackGroupFiles(files []groupBackup) error {
	failures := []error{}
	for index := len(files) - 1; index >= 0; index-- {
		file := files[index]
		path, err := checkedGroupPath(file.Group)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		current, err := os.ReadFile(path)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if string(current) == string(file.Before) {
			continue
		}
		if string(current) != string(file.After) {
			failures = append(failures, fmt.Errorf("%s 已被外部修改，未覆盖外部内容", file.Group))
			continue
		}
		if err := replaceGroupFile(file.Group, file.Before); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// recoverPendingBatches 在上次进程中断后恢复未提交批次；成功日志与数据库提交在同一事务中。
func recoverPendingBatches() error {
	var records []models.CharacterPlanSyncRecord
	if err := models.DB.Where("status = ?", "pending").Order("id asc").Find(&records).Error; err != nil {
		return err
	}
	for _, record := range records {
		var files []groupBackup
		if err := json.Unmarshal([]byte(record.FilesJSON), &files); err != nil {
			return fmt.Errorf("同步备份损坏，请检查记录 %d", record.ID)
		}
		status, message := "rolled_back", "进程中断，已恢复提交前文件"
		if err := rollbackGroupFiles(files); err != nil {
			status, message = "recovery_required", err.Error()
		}
		if err := models.DB.Model(&record).Updates(map[string]any{"status": status, "error": message}).Error; err != nil {
			return err
		}
	}
	return nil
}

// commitWorkbench 将备份先持久化，再在一个数据库事务中写入计划及全部配置。
func commitWorkbench(preview workbenchPreview) (uint, error) {
	beforeJSON, _ := json.Marshal(preview.before)
	afterJSON, _ := json.Marshal(preview.Plan)
	filesJSON, _ := json.Marshal(preview.files)
	beforePlansJSON, _ := json.Marshal(preview.batchBefore)
	afterPlansJSON, _ := json.Marshal(preview.batchAfter)
	name, planID := "", uint(0)
	if preview.before != nil {
		name, planID = preview.before.Name, preview.before.ID
	}
	if preview.Plan != nil {
		name, planID = preview.Plan.Name, preview.Plan.ID
	}
	record := models.CharacterPlanSyncRecord{
		Operation: preview.Action, PlanID: planID, PlanName: name, BeforePlan: string(beforeJSON),
		AfterPlan: string(afterJSON), FilesJSON: string(filesJSON), Status: "pending",
		BeforePlans: string(beforePlansJSON), AfterPlans: string(afterPlansJSON),
	}
	if len(preview.batchAfter) > 0 {
		record.PlanName = fmt.Sprintf("同组计划批量操作（%d 条）", len(preview.batchAfter))
	}
	// 重算只改配置文件，独立记录备份名称，当前计划数据保持原值。
	if preview.Action == "recalculate" {
		record.PlanName = "重新计算培养配置"
	}
	if err := models.DB.Create(&record).Error; err != nil {
		return 0, fmt.Errorf("保存同步备份失败: %w", err)
	}
	err := models.DB.Transaction(func(tx *gorm.DB) error {
		// 批量绑定的时间与同步状态在同一事务中写入，任何一条失败都会全部回滚。
		for index := range preview.batchAfter {
			now := time.Now()
			preview.batchAfter[index].SyncedAt, preview.batchAfter[index].SyncStatus = &now, "synced"
			if err := tx.Save(&preview.batchAfter[index]).Error; err != nil {
				return err
			}
		}
		if len(preview.batchAfter) > 0 {
			data, _ := json.Marshal(preview.batchAfter)
			record.AfterPlans = string(data)
		}
		if preview.Plan == nil && preview.before != nil {
			if err := tx.Delete(&models.CharacterPlan{}, preview.before.ID).Error; err != nil {
				return err
			}
		} else if preview.Plan != nil {
			now := time.Now()
			preview.Plan.SyncedAt, preview.Plan.SyncStatus = &now, "synced"
			if preview.Plan.ID == 0 || preview.before == nil {
				if err := tx.Create(preview.Plan).Error; err != nil {
					return err
				}
			} else if err := tx.Save(preview.Plan).Error; err != nil {
				return err
			}
			record.PlanID = preview.Plan.ID
			data, _ := json.Marshal(preview.Plan)
			record.AfterPlan = string(data)
		}
		for _, file := range preview.files {
			path, err := checkedGroupPath(file.Group)
			if err != nil {
				return err
			}
			current, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if string(current) != string(file.Before) {
				return fmt.Errorf("配置组 %s 在提交时被修改，请重新预览", file.Group)
			}
			if string(file.Before) != string(file.After) {
				if err := replaceGroupFile(file.Group, file.After); err != nil {
					return fmt.Errorf("写入配置组 %s 失败: %w", file.Group, err)
				}
			}
		}
		record.Status = "success"
		return tx.Save(&record).Error
	})
	if err != nil {
		status, message := "rolled_back", err.Error()
		if rollbackErr := rollbackGroupFiles(preview.files); rollbackErr != nil {
			status, message = "recovery_required", message+"；文件恢复失败："+rollbackErr.Error()
		}
		if saveErr := models.DB.Model(&models.CharacterPlanSyncRecord{}).Where("id = ?", record.ID).Updates(map[string]any{"status": status, "error": message}).Error; saveErr != nil {
			message += "；记录状态写入失败：" + saveErr.Error()
		}
		return record.ID, fmt.Errorf("%s（备份记录 #%d，状态 %s）", message, record.ID, status)
	}
	return record.ID, nil
}

// prepareRestore 只恢复当前版本仍与备份后版本一致的记录，防止回滚覆盖后来编辑的计划或文件。
func prepareRestore(req workbenchWriteRequest, plans []models.CharacterPlan) (workbenchPreview, error) {
	result := workbenchPreview{Action: "restore", Groups: []groupPreview{}, Warnings: []string{}, files: []groupBackup{}}
	var record models.CharacterPlanSyncRecord
	if err := models.DB.First(&record, req.RecordID).Error; err != nil {
		return result, fmt.Errorf("同步备份不存在")
	}
	if record.Status != "success" && record.Status != "recovery_required" {
		return result, fmt.Errorf("该记录无需恢复，或已自动回滚")
	}
	var before, after *models.CharacterPlan
	// 批量绑定的备份必须逐条核对，不能只核对其中一个计划。
	var batchBefore, batchAfter []models.CharacterPlan
	if record.BeforePlans != "" {
		if err := json.Unmarshal([]byte(record.BeforePlans), &batchBefore); err != nil {
			return result, err
		}
	}
	if record.AfterPlans != "" {
		if err := json.Unmarshal([]byte(record.AfterPlans), &batchAfter); err != nil {
			return result, err
		}
	}
	if len(batchBefore) > 0 {
		expectedBatch := batchAfter
		if record.Status == "recovery_required" {
			expectedBatch = batchBefore
		}
		for _, expected := range expectedBatch {
			found := false
			for _, current := range plans {
				if current.ID == expected.ID {
					if hashJSON(current) != hashJSON(expected) {
						return result, fmt.Errorf("批量备份中的计划 %s 已被修改，不能覆盖后续操作", current.Name)
					}
					result.batchBefore = append(result.batchBefore, current)
					found = true
					break
				}
			}
			if !found {
				return result, fmt.Errorf("批量备份中的计划已被删除，不能直接恢复")
			}
		}
		result.batchAfter = batchBefore
	}
	if err := json.Unmarshal([]byte(record.BeforePlan), &before); err != nil {
		return result, err
	}
	if err := json.Unmarshal([]byte(record.AfterPlan), &after); err != nil {
		return result, err
	}
	var current *models.CharacterPlan
	for _, plan := range plans {
		if plan.ID == record.PlanID {
			value := plan
			current = &value
		}
	}
	expected := after
	if record.Status == "recovery_required" {
		expected = before
	}
	if hashJSON(expected) != hashJSON(current) {
		return result, fmt.Errorf("该计划在备份后已发生变化，请使用重新同步，不能直接恢复旧版本")
	}
	var files []groupBackup
	if err := json.Unmarshal([]byte(record.FilesJSON), &files); err != nil {
		return result, err
	}
	for _, file := range files {
		path, err := checkedGroupPath(file.Group)
		if err != nil {
			return result, err
		}
		currentData, err := os.ReadFile(path)
		if err != nil {
			return result, err
		}
		if string(currentData) != string(file.After) && !(record.Status == "recovery_required" && string(currentData) == string(file.Before)) {
			return result, fmt.Errorf("配置组 %s 已有后续改动，请先检查差异并重新同步", file.Group)
		}
		restore := groupBackup{Group: file.Group, Before: currentData, After: file.Before}
		result.files = append(result.files, restore)
		result.Groups = append(result.Groups, describeGroupDiff(restore))
	}
	result.before, result.Plan = current, before
	// 纯配置重算没有关联单条计划，恢复时明确说明只还原所列文件。
	if record.Operation == "recalculate" {
		result.Warnings = append(result.Warnings, "恢复只还原列出的配置文件，当前计划数据保持不变。")
	} else {
		result.Warnings = append(result.Warnings, "恢复将同时还原该条计划和列出的配置文件；其他计划保持当前数据。")
	}
	// 恢复旧版本前再次检查活动角色冲突，避免与后来新建的计划重复。
	nextPlans := []models.CharacterPlan{}
	replacements := map[uint]models.CharacterPlan{}
	for _, plan := range result.batchAfter {
		replacements[plan.ID] = plan
	}
	for _, plan := range plans {
		if current != nil && plan.ID == current.ID {
			continue
		}
		if replacement, exists := replacements[plan.ID]; exists {
			nextPlans = append(nextPlans, replacement)
		} else {
			nextPlans = append(nextPlans, plan)
		}
	}
	if before != nil {
		nextPlans = append(nextPlans, *before)
	}
	if err := validateActiveCharacterConflicts(nextPlans, mapGroups(nextPlans)); err != nil {
		return result, err
	}
	result.Token = hashJSON([]any{record.ID, record.Status, plans, result.before, result.Plan, result.batchBefore, result.batchAfter, result.files})
	return result, nil
}

// Preview 在锁内生成可核对的操作结果；只对上次未提交的异常退出批次执行恢复。
func Preview(c *gin.Context) {
	var req workbenchWriteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		planHTTPError(c, fmt.Errorf("预览参数格式错误"))
		return
	}
	workbenchMutex.Lock()
	defer workbenchMutex.Unlock()
	if err := recoverPendingBatches(); err != nil {
		planHTTPError(c, err)
		return
	}
	preview, err := prepareWorkbench(req)
	if err != nil {
		planHTTPError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": preview})
}

// applyWorkbench 提交必须带当前预览指纹，避免手动确认之后关键数据已经变化。
func applyWorkbench(c *gin.Context, action string) {
	var req workbenchWriteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		planHTTPError(c, fmt.Errorf("提交参数格式错误，请先预览"))
		return
	}
	req.Action = action
	// 新建与编辑路由仍保持原有语义，避免错误客户端把编辑请求当作新增。
	if action == "upsert" && (strings.HasSuffix(c.FullPath(), "/add") && req.ID != 0 || strings.HasSuffix(c.FullPath(), "/update") && req.ID == 0) {
		planHTTPError(c, fmt.Errorf("计划 ID 与新建或编辑操作不匹配"))
		return
	}
	if action == "delete" {
		id, err := parseIDQuery(c)
		if err != nil {
			planHTTPError(c, err)
			return
		}
		req.ID = id
	}
	if req.PreviewToken == "" {
		planHTTPError(c, fmt.Errorf("请先查看配置预览，再保存并同步"))
		return
	}
	workbenchMutex.Lock()
	defer workbenchMutex.Unlock()
	if err := recoverPendingBatches(); err != nil {
		planHTTPError(c, err)
		return
	}
	preview, err := prepareWorkbench(req)
	if err != nil {
		planHTTPError(c, err)
		return
	}
	if preview.Token != req.PreviewToken {
		c.JSON(http.StatusConflict, gin.H{"status": "error", "message": "计划、面板或配置文件已变化，请重新预览后提交"})
		return
	}
	recordID, err := commitWorkbench(preview)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"status": "error", "message": err.Error(), "recordId": recordID})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": preview.Plan, "groups": preview.Groups, "recordId": recordID})
}

// Sync 显式重试已有计划，仍经过预览、版本核对和备份流程。
func Sync(c *gin.Context) { applyWorkbench(c, "sync") }

// Bind 将同组未绑定旧计划一并迁移，保留默认目标并同步到明确选择的账号。
func Bind(c *gin.Context) { applyWorkbench(c, "bind") }

// Restore 恢复已预览的备份，同时记录本次恢复操作，允许继续追踪。
func Restore(c *gin.Context) { applyWorkbench(c, "restore") }

// History 公开最近同步结果与配置组名称，不返回含完整文件内容的备份字段。
func History(c *gin.Context) {
	workbenchMutex.Lock()
	defer workbenchMutex.Unlock()
	if err := recoverPendingBatches(); err != nil {
		planHTTPError(c, err)
		return
	}
	var records []models.CharacterPlanSyncRecord
	if err := models.DB.Order("id desc").Limit(30).Find(&records).Error; err != nil {
		planHTTPError(c, err)
		return
	}
	rows := []gin.H{}
	for _, record := range records {
		var files []groupBackup
		_ = json.Unmarshal([]byte(record.FilesJSON), &files)
		groups := []string{}
		for _, file := range files {
			groups = append(groups, file.Group)
		}
		rows = append(rows, gin.H{"id": record.ID, "operation": record.Operation, "planId": record.PlanID, "planName": record.PlanName, "status": record.Status, "error": record.Error, "groups": groups, "createdAt": record.CreatedAt})
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": rows})
}

// DeleteHistory 只删除指定同步记录及其备份，不触发文件恢复，也不修改培养计划或脚本配置。
func DeleteHistory(c *gin.Context) {
	if len(c.QueryArray("id")) != 1 {
		planHTTPError(c, fmt.Errorf("请指定唯一的同步记录 ID"))
		return
	}
	id, err := parseIDQuery(c)
	if err != nil {
		planHTTPError(c, err)
		return
	}
	confirmRecoveryLoss := c.Query("confirmRecoveryLoss")
	if len(c.QueryArray("confirmRecoveryLoss")) > 1 || confirmRecoveryLoss != "" && confirmRecoveryLoss != "true" && confirmRecoveryLoss != "false" {
		planHTTPError(c, fmt.Errorf("恢复备份删除确认参数无效"))
		return
	}
	// 与同步、恢复共用锁，避免正在提交时删除用于异常回滚的记录。
	workbenchMutex.Lock()
	defer workbenchMutex.Unlock()
	status := http.StatusInternalServerError
	err = models.DB.Transaction(func(tx *gorm.DB) error {
		var record models.CharacterPlanSyncRecord
		if err := tx.First(&record, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				status = http.StatusNotFound
				return fmt.Errorf("同步与备份记录不存在，可能已被删除")
			}
			return fmt.Errorf("读取同步与备份记录失败：%w", err)
		}
		if record.Status == "pending" {
			status = http.StatusConflict
			return fmt.Errorf("同步中的记录暂不能删除，请等待同步结束或先处理异常恢复")
		}
		// 异常恢复记录必须在前端明确提示后确认删除，防止用户失去唯一恢复副本。
		if record.Status == "recovery_required" && confirmRecoveryLoss != "true" {
			status = http.StatusConflict
			return fmt.Errorf("该记录仍需恢复，删除会永久移除恢复备份，请确认后再删除")
		}
		result := tx.Where("id = ? AND status <> ?", id, "pending").Delete(&models.CharacterPlanSyncRecord{})
		if result.Error != nil {
			return fmt.Errorf("删除同步与备份记录失败：%w", result.Error)
		}
		if result.RowsAffected != 1 {
			status = http.StatusConflict
			return fmt.Errorf("记录状态已变化，请刷新后重试")
		}
		return nil
	})
	if err != nil {
		c.JSON(status, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "deletedId": id})
}
