package CharacterPlanService

import (
	"auto-bgi/Mihoyo"
	"auto-bgi/models"
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
)

// budgetRequest 固定一组面板与库存；勾选计划和未保存草稿都在同一预算里计算。
type budgetRequest struct {
	UID        string                 `json:"uid"`
	Region     string                 `json:"region"`
	BagAccount *string                `json:"bagAccount"`
	PlanIDs    []uint                 `json:"planIds"`
	Draft      *workbenchWriteRequest `json:"draft,omitempty"`
}

// budgetMaterial 将独立满足与按优先级分配后的缺口分别返回，防止重复占用库存。
type budgetMaterial struct {
	ID        int              `json:"id"`
	Name      string           `json:"name"`
	Icon      string           `json:"icon,omitempty"`
	Category  string           `json:"category"`
	Required  int64            `json:"required"`
	Owned     int64            `json:"owned"`
	Allocated int64            `json:"allocated"`
	Missing   int64            `json:"missing"`
	Consumers []budgetConsumer `json:"consumers"`
}

// budgetConsumer 解释每份共享库存被哪个计划、哪个角色使用。
type budgetConsumer struct {
	PlanID    uint   `json:"planId"`
	PlanName  string `json:"planName"`
	Character string `json:"character"`
	Required  int64  `json:"required"`
	Allocated int64  `json:"allocated"`
	Missing   int64  `json:"missing"`
}

// budgetCharacter 同时公开原始库存与分配数量，材料齐备只依据有效需求判断。
type budgetCharacter struct {
	Name            string            `json:"name"`
	Level           int               `json:"level"`
	Talents         [3]int            `json:"talents"`
	Target          cultivationTarget `json:"target"`
	Materials       []budgetMaterial  `json:"materials"`
	StandaloneReady bool              `json:"standaloneReady"`
	AllocatedReady  bool              `json:"allocatedReady"`
	Reached         bool              `json:"reached"`
}

// budgetPlan 汇总计划的全部角色，不用摩拉数量加权计算材料完成率。
type budgetPlan struct {
	ID             uint              `json:"id"`
	Name           string            `json:"name"`
	Priority       int               `json:"priority"`
	RankedGroup    string            `json:"rankedGroup"`
	Characters     []budgetCharacter `json:"characters"`
	AllocatedReady bool              `json:"allocatedReady"`
}

// budgetResponse 记录计算快照和部分失败；不完整结果不能被解释为全部材料已齐。
type budgetResponse struct {
	UID                 string           `json:"uid"`
	Region              string           `json:"region"`
	BagAccount          string           `json:"bagAccount"`
	PanelUpdatedAt      any              `json:"panelUpdatedAt"`
	BagUpdatedAt        string           `json:"bagUpdatedAt"`
	Plans               []budgetPlan     `json:"plans"`
	Materials           []budgetMaterial `json:"materials"`
	Errors              []string         `json:"errors"`
	Complete            bool             `json:"complete"`
	SimultaneouslyReady bool             `json:"simultaneouslyReady"`
}

// materialCategory 让通用资源独立显示，避免百万摩拉掩盖其他材料的缺口。
func materialCategory(id int, name string) string {
	if id == 202 || name == "摩拉" {
		return "摩拉"
	}
	if id >= 104001 && id <= 104003 {
		return "经验"
	}
	if strings.Contains(name, "教导") || strings.Contains(name, "指引") || strings.Contains(name, "哲学") || strings.Contains(name, "智识之冕") {
		return "天赋"
	}
	return "突破与其他"
}

// targetRequirements 从官方计算结果先合并有符号的突破校正，再移除非正需求。
func targetRequirements(ctx context.Context, avatar Mihoyo.GenshinAvatar, target cultivationTarget) ([]calculatorMaterial, error) {
	// 已完成的目标无需拉取远程计算资料，空需求明确表示目标已达到。
	current, err := currentAscensionForTarget(avatar, target)
	if err != nil {
		return nil, err
	}
	reached := target.Level <= avatar.Level && target.Ascension <= current
	talents := buildCharacterTalents(avatar.Skills)
	for index := range talents {
		reached = reached && target.Talents[index] <= talents[index]
	}
	if reached {
		return []calculatorMaterial{}, nil
	}
	materials, err := loadCalculatorMaterialsForTarget(ctx, avatar, target)
	if err != nil {
		return nil, err
	}
	merged := map[int]calculatorMaterial{}
	for _, material := range materials {
		existing := merged[material.ID]
		existing.ID, existing.Name = material.ID, material.Name
		if material.Icon != "" {
			existing.Icon = material.Icon
		}
		existing.Num += material.Num
		merged[material.ID] = existing
	}
	result := make([]calculatorMaterial, 0, len(merged))
	for _, material := range merged {
		if material.Num > 0 {
			result = append(result, material)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}

// calculateBudget 按优先级稳定分配一次库存，批量结果不会独立重复扣除同一份材料。
func calculateBudget(ctx context.Context, req budgetRequest) (budgetResponse, error) {
	result := budgetResponse{
		UID: req.UID, Region: req.Region, Plans: []budgetPlan{}, Materials: []budgetMaterial{}, Errors: []string{}, Complete: true,
	}
	cache, err := boundCharacterCache(req.UID, req.Region)
	if err != nil {
		return result, err
	}
	panel, err := panelFromBoundCache(cache)
	if err != nil {
		return result, err
	}
	bag, err := readBagSnapshot(req.BagAccount)
	if err != nil {
		return result, err
	}
	result.BagAccount, result.BagUpdatedAt, result.PanelUpdatedAt = bag.Account, bag.UpdatedAt, cache.UpdatedAt
	all, err := listCharacterPlansAsc()
	if err != nil {
		return result, err
	}
	selected := map[uint]bool{}
	for _, id := range req.PlanIDs {
		selected[id] = true
	}
	plans := []models.CharacterPlan{}
	found := map[uint]bool{}
	for _, plan := range all {
		if req.Draft != nil && req.Draft.ID == plan.ID {
			continue
		}
		if len(selected) > 0 && !selected[plan.ID] {
			continue
		}
		if plan.UID != req.UID || plan.Region != req.Region || plan.BagAccount == nil || *plan.BagAccount != bag.Account {
			if selected[plan.ID] {
				return result, fmt.Errorf("所选计划不属于当前面板和扫描账户")
			}
			continue
		}
		found[plan.ID] = true
		if !plan.Paused {
			plans = append(plans, plan)
		}
	}
	if req.Draft != nil {
		draft, err := normalizeWorkbenchPlan(*req.Draft)
		if err != nil {
			return result, err
		}
		if draft.UID != req.UID || draft.Region != req.Region || draft.BagAccount == nil || *draft.BagAccount != bag.Account {
			return result, fmt.Errorf("草稿账号与预算账号不一致")
		}
		found[draft.ID] = true
		if !draft.Paused {
			plans = append(plans, draft)
		}
	}
	for id := range selected {
		if !found[id] {
			return result, fmt.Errorf("所选计划 %d 已不存在，请刷新", id)
		}
	}
	if err := validateActiveCharacterConflicts(plans, mapGroups(plans)); err != nil {
		return result, err
	}
	sort.SliceStable(plans, func(i, j int) bool {
		if plans[i].Priority != plans[j].Priority {
			return plans[i].Priority < plans[j].Priority
		}
		// 未保存草稿在相同优先级中排在已有计划之后，保持创建顺序的含义。
		if plans[i].ID == 0 || plans[j].ID == 0 {
			return plans[j].ID == 0 && plans[i].ID != 0
		}
		return plans[i].ID < plans[j].ID
	})
	remaining := map[string]int64{}
	for name, owned := range bag.Counts {
		remaining[name] = owned
	}
	aggregated := map[int]*budgetMaterial{}
	for _, plan := range plans {
		item := budgetPlan{ID: plan.ID, Name: plan.Name, Priority: plan.Priority, RankedGroup: plan.RankedGroup, Characters: []budgetCharacter{}, AllocatedReady: true}
		targets, err := targetsForPlan(plan)
		if err != nil {
			return result, err
		}
		for _, target := range targets {
			if err := ctx.Err(); err != nil {
				return result, err
			}
			avatar, err := findAvatarByName(panel, target.Name)
			var materials []calculatorMaterial
			if err == nil {
				var effective cultivationTarget
				effective, err = effectiveCultivationTarget(avatar, target, plan.IsRanked, plan.IsTalent)
				if err == nil {
					materials, err = targetRequirements(ctx, avatar, effective)
				}
			}
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("%s / %s：%s", plan.Name, target.Name, err))
				result.Complete, item.AllocatedReady = false, false
				continue
			}
			character := budgetCharacter{
				Name: target.Name, Level: avatar.Level, Talents: buildCharacterTalents(avatar.Skills), Target: target,
				Materials: []budgetMaterial{}, StandaloneReady: len(materials) > 0, AllocatedReady: true, Reached: len(materials) == 0,
			}
			for _, material := range materials {
				key := normalizeMaterialName(material.Name)
				owned := bag.Counts[key]
				allocated := min(remaining[key], material.Num)
				remaining[key] -= allocated
				row := budgetMaterial{
					ID: material.ID, Name: material.Name, Icon: material.Icon, Category: materialCategory(material.ID, material.Name),
					Required: material.Num, Owned: owned, Allocated: allocated, Missing: material.Num - allocated, Consumers: []budgetConsumer{},
				}
				character.Materials = append(character.Materials, row)
				character.StandaloneReady = character.StandaloneReady && owned >= material.Num
				character.AllocatedReady = character.AllocatedReady && row.Missing == 0
				total := aggregated[material.ID]
				if total == nil {
					value := row
					value.Required, value.Allocated, value.Missing = 0, 0, 0
					total = &value
					aggregated[material.ID] = total
				}
				total.Required += material.Num
				total.Allocated += allocated
				total.Missing += row.Missing
				total.Consumers = append(total.Consumers, budgetConsumer{PlanID: plan.ID, PlanName: plan.Name, Character: target.Name, Required: material.Num, Allocated: allocated, Missing: row.Missing})
			}
			item.Characters = append(item.Characters, character)
			item.AllocatedReady = item.AllocatedReady && character.AllocatedReady
		}
		result.Plans = append(result.Plans, item)
	}
	for _, material := range aggregated {
		result.Materials = append(result.Materials, *material)
	}
	sort.Slice(result.Materials, func(i, j int) bool {
		if result.Materials[i].Category != result.Materials[j].Category {
			return result.Materials[i].Category < result.Materials[j].Category
		}
		return result.Materials[i].Name < result.Materials[j].Name
	})
	result.SimultaneouslyReady = result.Complete && len(result.Plans) > 0
	for _, plan := range result.Plans {
		result.SimultaneouslyReady = result.SimultaneouslyReady && plan.AllocatedReady
	}
	return result, nil
}

// Budget 计算共享预算，远程失败以明确的部分结果呈现，调用方可重试。
func Budget(c *gin.Context) {
	var req budgetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		planHTTPError(c, fmt.Errorf("预算参数格式错误"))
		return
	}
	result, err := calculateBudget(c.Request.Context(), req)
	if err != nil {
		planHTTPError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": result})
}
