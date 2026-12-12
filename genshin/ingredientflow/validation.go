package ingredientflow

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"
)

// 数量及图规模上限同时保护整数运算与自定义加工规则的计算成本。
const (
	maxTarget        int64 = 1_000_000
	maxInventory     int64 = 1_000_000_000
	maxAmount        int64 = 1_000_000
	maxCalculated    int64 = 9_000_000_000_000_000
	maxMaterialNodes       = 2000
)

// ItemKey 使用规范名称和品质构成稳定键，不依赖目录排序。
func ItemKey(kind, name, quality string) string { return kind + ":" + name + ":" + quality }

// MaterialKey 区分材料库存和同名成品库存。
func MaterialKey(name string) string { return "material:" + name }

// recipeQualities 将普通料理展开为三种品质，特色和药剂各保留一种品质。
func recipeQualities(kind string) []string {
	switch kind {
	case "normal":
		return []string{"strange", "normal", "delicious"}
	case "special":
		return []string{"special"}
	case "potion":
		return []string{"potion"}
	default:
		return nil
	}
}

// defaultQualityEnabled 定义空计划的默认开关，只统计最高品质、特色料理和药剂。
// 用户一旦保存过某项开关，Calculate 会优先使用计划中的显式设置。
func defaultQualityEnabled(kind, quality string) bool {
	if kind == "normal" {
		return quality == "delicious"
	}
	return kind == "special" || kind == "potion"
}

// validName 拒绝空名称、控制字符和异常长文本，保留游戏名称中的合法标点。
func validName(name string) bool {
	return name != "" && strings.TrimSpace(name) == name && len([]rune(name)) <= 160 &&
		!strings.ContainsFunc(name, unicode.IsControl)
}

// validateIngredients 验证单次配方，重复原料视为编辑错误而非默默叠加。
func validateIngredients(label string, ingredients []Ingredient) error {
	if len(ingredients) == 0 || len(ingredients) > 32 {
		return fmt.Errorf("%s 必须设置 1 至 32 种原料", label)
	}
	seen := make(map[string]bool)
	for _, ingredient := range ingredients {
		if !validName(ingredient.Name) || ingredient.Amount <= 0 || ingredient.Amount > maxAmount {
			return fmt.Errorf("%s 的原料名称或用量不合法", label)
		}
		if seen[ingredient.Name] {
			return fmt.Errorf("%s 重复设置原料 %s", label, ingredient.Name)
		}
		seen[ingredient.Name] = true
	}
	return nil
}

// validateParameter 区分未配置与显式零值，拒绝 NaN、无穷和负数。
func validateParameter(label string, value *float64) error {
	if value != nil && (math.IsNaN(*value) || math.IsInf(*value, 0) || *value < 0 || *value > 1_000_000_000) {
		return fmt.Errorf("%s 必须是 0 至 1000000000 的有限数字", label)
	}
	return nil
}

// ValidatePlan 在保存与计算入口共同校验，禁止无效键和环形加工关系进入持久化。
func ValidatePlan(recipes []Recipe, plan Plan) error {
	if plan.DefaultTarget <= 0 || plan.DefaultTarget > maxTarget {
		return fmt.Errorf("默认目标必须是 1 至 %d 的整数", maxTarget)
	}
	if len(recipes) > 5000 || len(plan.Materials) > maxMaterialNodes || len(plan.Processing) > maxMaterialNodes || len(plan.InventorySnapshot) > 256 {
		return fmt.Errorf("计划或配方数据超过允许范围")
	}
	items := make(map[string]bool)
	materials := make(map[string]bool)
	recipeNames := make(map[string]bool)
	for _, recipe := range recipes {
		if !validName(recipe.Name) || len(recipeQualities(recipe.Kind)) == 0 || recipe.OutputAmount < 0 || recipe.OutputAmount > maxAmount {
			return fmt.Errorf("配方 %s 的类型、名称或产量不合法", recipe.Name)
		}
		recipeID := recipe.Kind + ":" + recipe.Name
		if recipeNames[recipeID] {
			return fmt.Errorf("目录存在重复配方 %s", recipe.Name)
		}
		recipeNames[recipeID] = true
		if err := validateIngredients(recipe.Name, recipe.Ingredients); err != nil {
			return err
		}
		for _, quality := range recipeQualities(recipe.Kind) {
			items[ItemKey(recipe.Kind, recipe.Name, quality)] = true
		}
		for _, ingredient := range recipe.Ingredients {
			materials[ingredient.Name] = true
		}
	}
	for name, rule := range plan.Processing {
		if !validName(name) || rule.Name != name || rule.OutputAmount <= 0 || rule.OutputAmount > maxAmount {
			return fmt.Errorf("加工品 %s 的名称或产量不合法", name)
		}
		switch rule.Status {
		case "reference", "verified", "custom", "pending":
		default:
			return fmt.Errorf("加工品 %s 的核验状态不合法", name)
		}
		if err := validateIngredients(name, rule.Ingredients); err != nil {
			return err
		}
		if err := validateParameter(name+"加工分钟", rule.Minutes); err != nil {
			return err
		}
		if len(rule.Source) > 2000 || len(rule.Note) > 4000 {
			return fmt.Errorf("加工品 %s 的来源或说明过长", name)
		}
		materials[name] = true
		for _, ingredient := range rule.Ingredients {
			materials[ingredient.Name] = true
		}
	}
	for name, parameter := range plan.Materials {
		if !validName(name) || len(parameter.Method) > 500 || len(parameter.Region) > 500 || len(parameter.Source) > 2000 {
			return fmt.Errorf("材料 %s 的名称或来源说明不合法", name)
		}
		if err := validateParameter(name+"单价", parameter.Price); err != nil {
			return err
		}
		if err := validateParameter(name+"每日获取量", parameter.Daily); err != nil {
			return err
		}
		if parameter.Daily != nil && *parameter.Daily > 0 && *parameter.Daily < 0.000001 {
			return fmt.Errorf("%s 每日获取量过小，请设置为零或至少 0.000001", name)
		}
	}
	if len(materials) > maxMaterialNodes || len(plan.Targets) > len(items) || len(plan.Inventory) > len(items)+len(materials) {
		return fmt.Errorf("计划品项数量超过允许范围")
	}
	for key, target := range plan.Targets {
		if !items[key] {
			return fmt.Errorf("目标品项不存在：%s", key)
		}
		if target.Target != nil && (*target.Target <= 0 || *target.Target > maxTarget) {
			return fmt.Errorf("目标数量必须是 1 至 %d 的整数", maxTarget)
		}
	}
	for key, quantity := range plan.Inventory {
		materialName, isMaterial := strings.CutPrefix(key, "material:")
		if !items[key] && !(isMaterial && materials[materialName]) {
			return fmt.Errorf("补录品项不存在：%s", key)
		}
		if quantity < 0 || quantity > maxInventory {
			return fmt.Errorf("补录库存必须是 0 至 %d 的整数", maxInventory)
		}
	}
	_, err := processingOrder(materials, plan.Processing)
	return err
}

// processingOrder 按成品加工材料到基础原料排序，确保共享原料在所有上游之后扣库存。
func processingOrder(materials map[string]bool, rules map[string]ProcessingRule) ([]string, error) {
	indegree := make(map[string]int, len(materials))
	for name := range materials {
		indegree[name] = 0
	}
	for _, rule := range rules {
		for _, ingredient := range rule.Ingredients {
			indegree[ingredient.Name]++
		}
	}
	ready := make([]string, 0)
	for name, count := range indegree {
		if count == 0 {
			ready = append(ready, name)
		}
	}
	sort.Strings(ready)
	order := make([]string, 0, len(indegree))
	for len(ready) > 0 {
		name := ready[0]
		ready = ready[1:]
		order = append(order, name)
		if rule, ok := rules[name]; ok {
			for _, ingredient := range rule.Ingredients {
				indegree[ingredient.Name]--
				if indegree[ingredient.Name] == 0 {
					ready = append(ready, ingredient.Name)
				}
			}
			sort.Strings(ready)
		}
	}
	if len(order) != len(indegree) {
		cycle := make([]string, 0)
		for name, count := range indegree {
			if count > 0 {
				cycle = append(cycle, name)
			}
		}
		sort.Strings(cycle)
		return nil, fmt.Errorf("加工规则存在循环引用：%s", strings.Join(cycle, "、"))
	}
	return order, nil
}
