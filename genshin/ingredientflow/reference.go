package ingredientflow

import (
	_ "embed"
	"encoding/json"
)

// ReferenceVersion 标记随程序交付的参考参数与药剂目录版本。
const ReferenceVersion = "2026-11-09.1"

// referenceJSON 内嵌整理后的基础数据，运行时不依赖原工作簿或下载目录。
//
//go:embed reference.json
var referenceJSON []byte

// referenceData 只承载配方、参数及其来源，不包含任何账户库存。
type referenceData struct {
	Materials  map[string]MaterialParameter `json:"materials"`
	Processing map[string]ProcessingRule    `json:"processing"`
	Potions    []Recipe                     `json:"potions"`
}

// readReference 每次解码独立副本，避免不同用户编辑同一底层映射。
func readReference() referenceData {
	var data referenceData
	if err := json.Unmarshal(referenceJSON, &data); err != nil {
		// 内嵌文件损坏属于发布错误，不用空目录掩盖错误配置。
		panic("料理参考数据不合法: " + err.Error())
	}
	return data
}

// DefaultPlan 为每个账户提供相同默认目标，所有品项按需继承而非逐行复制。
func DefaultPlan() Plan {
	data := readReference()
	return Plan{
		DefaultTarget: 2000,
		Targets:       map[string]TargetSetting{},
		Inventory:     map[string]int64{},
		Materials:     data.Materials,
		Processing:    data.Processing,
	}
}

// MergePlan 补充后续版本新增的参考项，已有设置（含显式空参数）整项优先。
func MergePlan(plan Plan) Plan {
	defaults := DefaultPlan()
	// 空映射初始化不改变数量合法性；非法目标仍交由统一校验拒绝。
	if plan.Targets == nil {
		plan.Targets = map[string]TargetSetting{}
	}
	if plan.Inventory == nil {
		plan.Inventory = map[string]int64{}
	}
	if plan.Materials == nil {
		plan.Materials = map[string]MaterialParameter{}
	}
	if plan.Processing == nil {
		plan.Processing = map[string]ProcessingRule{}
	}
	for name, value := range defaults.Materials {
		if _, exists := plan.Materials[name]; !exists {
			plan.Materials[name] = value
		}
	}
	for name, value := range defaults.Processing {
		if _, exists := plan.Processing[name]; !exists {
			plan.Processing[name] = value
		}
	}
	return plan
}

// CompletePlan 为目录新增原料提供可编辑的空参数，不让缺失参考数据阻止用户配置。
func CompletePlan(recipes []Recipe, plan Plan) Plan {
	plan = MergePlan(plan)
	addMaterial := func(name string) {
		if _, exists := plan.Materials[name]; !exists {
			plan.Materials[name] = MaterialParameter{Source: "用户填写（暂无参考参数）"}
		}
	}
	// 配方及加工图中的节点都加入设置列表，不推断价格、日获取量或区域。
	for _, recipe := range recipes {
		for _, ingredient := range recipe.Ingredients {
			addMaterial(ingredient.Name)
		}
	}
	for name, rule := range plan.Processing {
		addMaterial(name)
		for _, ingredient := range rule.Ingredients {
			addMaterial(ingredient.Name)
		}
	}
	return plan
}

// PotionRecipes 返回独立药剂目录副本，供主程序与现有料理目录一起适配。
func PotionRecipes() []Recipe { return readReference().Potions }

