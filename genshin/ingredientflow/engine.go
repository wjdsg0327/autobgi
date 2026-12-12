package ingredientflow

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// 仅允许已经确认的历史名称和标点差异，不使用子串或模糊匹配。
var recipeAliases = map[string]string{
	"堆高高":   "「堆高高」",
	"卡苏菜砂锅": "卡苏莱砂锅",
	"德波小蛋糕": "德波小蛋糕·改良型",
}

// 药剂只兼容已确认的中文引号名称，仍须命中目录中实际存在的药剂。
var potionAliases = map[string]string{
	"「纯洁之水」": "纯洁之水",
	"「强水」":   "强水",
}

// 原料别名只修正明确的历史拼写，不猜测存在争议的新旧物品关系。
var materialAliases = map[string]string{
	"冷鲜肉":   "「冷鲜肉」",
	"发酵果蔬汁": "发酵果实汁",
	"汐澡":    "汐藻",
	"冰雾花":   "冰雾花花朵",
	"烈焰花":   "烈焰花花蕊",
}

// scannedValues 在不同名称命中同一品项且数量冲突时保留未知状态。
type scannedValues struct {
	values    map[string]int64
	conflicts map[string]bool
}

// newScannedValues 初始化彼此独立的扫描库存集合。
func newScannedValues() scannedValues {
	return scannedValues{values: make(map[string]int64), conflicts: make(map[string]bool)}
}

// add 不累加重复 OCR 或别名记录，避免同一物品重复计入。
func (values scannedValues) add(key string, quantity int64) {
	if previous, exists := values.values[key]; exists && previous != quantity {
		values.conflicts[key] = true
	}
	values.values[key] = quantity
}

// pointer 只返回无冲突的扫描库存，显式零库存仍为已知。
func (values scannedValues) pointer(key string) *int64 {
	value, exists := values.values[key]
	if !exists || values.conflicts[key] {
		return nil
	}
	return &value
}

// resolveStock 优先保留扫描值，只在未知且快照匹配时应用手动补录。
func resolveStock(key string, values scannedValues, snapshot Snapshot, plan Plan) (*int64, *int64, string) {
	scanned := values.pointer(key)
	if scanned != nil {
		return scanned, scanned, "scan"
	}
	if snapshot.ID != "" && plan.InventorySnapshot == snapshot.ID {
		if quantity, exists := plan.Inventory[key]; exists {
			return &quantity, nil, "manual"
		}
	}
	return nil, nil, "unknown"
}

// matchInventory 在当前快照内匹配成品和材料，分类不允许把普通材料当成料理。
func matchInventory(recipes []Recipe, materials map[string]bool, records []StockRecord) (scannedValues, scannedValues, []string) {
	products, stocks := newScannedValues(), newScannedValues()
	normal := make(map[string]bool)
	exact := make(map[string]Recipe)
	for _, recipe := range recipes {
		if recipe.Kind == "normal" {
			normal[recipe.Name] = true
		} else {
			exact[recipe.Name] = recipe
		}
	}
	warnings := make([]string, 0)
	for _, record := range records {
		name := strings.TrimSpace(record.Name)
		if record.Quantity < 0 || record.Quantity > maxInventory {
			warnings = append(warnings, fmt.Sprintf("%s 扫描数量不合法，按未知库存处理", name))
			continue
		}
		// 特色料理先按完整名称识别，不能作为原料理或普通品质重复计入。
		exactName := name
		if _, exists := exact[exactName]; !exists && potionAliases[exactName] != "" {
			exactName = potionAliases[exactName]
		}
		if recipe, exists := exact[exactName]; exists {
			allowed := record.Category == "食物" || (recipe.Kind == "potion" && (record.Category == "材料" || record.Category == "养成道具"))
			if allowed {
				products.add(ItemKey(recipe.Kind, recipe.Name, recipe.Kind), record.Quantity)
				continue
			}
		}
		if record.Category == "食物" {
			base, quality := name, "normal"
			if value, found := strings.CutPrefix(name, "奇怪的"); found {
				base, quality = value, "strange"
			} else if value, found := strings.CutPrefix(name, "美味的"); found {
				base, quality = value, "delicious"
			}
			if !normal[base] && recipeAliases[base] != "" {
				base = recipeAliases[base]
			}
			if normal[base] {
				products.add(ItemKey("normal", base, quality), record.Quantity)
				continue
			}
		}
		// 原料可来自不同扫描分类，但只接受配方图或参数表中的明确物品名称。
		if !materials[name] && materialAliases[name] != "" {
			name = materialAliases[name]
		}
		if materials[name] {
			stocks.add(MaterialKey(name), record.Quantity)
		}
	}
	for key := range products.conflicts {
		warnings = append(warnings, "成品重复识别数量冲突，按未知处理："+key)
	}
	for key := range stocks.conflicts {
		warnings = append(warnings, "材料重复识别数量冲突，按未知处理："+key)
	}
	sort.Strings(warnings)
	return products, stocks, warnings
}

// addQuantity 在安全整数范围内累加，深层自定义配方不能造成溢出或精度丢失。
func addQuantity(left, right int64) (int64, error) {
	if right < 0 || left < 0 || left > maxCalculated-right {
		return 0, fmt.Errorf("材料需求超过可安全计算的数量，请降低目标或加工倍率")
	}
	return left + right, nil
}

// multiplyQuantity 验证单次用量与批次数乘积的安全范围。
func multiplyQuantity(left, right int64) (int64, error) {
	if left < 0 || right < 0 || (right > 0 && left > maxCalculated/right) {
		return 0, fmt.Errorf("材料需求超过可安全计算的数量，请降低目标或加工倍率")
	}
	return left * right, nil
}

// batchCount 按每批产量向上取整，避免整数相加溢出。
func batchCount(quantity, output int64) int64 {
	count := quantity / output
	if quantity%output != 0 {
		count++
	}
	return count
}

// qualityLabel 为需求来源提供可读名称，避免相同料理不同品质混淆。
func qualityLabel(quality string) string {
	switch quality {
	case "strange":
		return "奇怪"
	case "normal":
		return "普通"
	case "delicious":
		return "美味"
	case "special":
		return "特色"
	default:
		return "药剂"
	}
}

// addSummary 逐项封顶完成量，超额库存不能抵消其他品质缺口。
func addSummary(summary *Summary, item ProgressItem) {
	if !item.Enabled {
		return
	}
	summary.Enabled++
	summary.Target += item.Target
	if item.Inventory == nil {
		summary.Unknown++
		return
	}
	summary.Known++
	summary.Completed += *item.Completed
	summary.Remaining += *item.Remaining
	if *item.Remaining == 0 {
		summary.Achieved++
	}
}

// finishSummary 完整库存提供整体百分比，存在未知库存时仍提供已知项目百分比。
func finishSummary(summary *Summary) {
	knownTarget := summary.Completed + summary.Remaining
	if knownTarget > 0 {
		progress := float64(summary.Completed) / float64(knownTarget)
		summary.KnownProgress = &progress
		if summary.Target > 0 && summary.Unknown == 0 {
			summary.Progress = &progress
		}
	}
}

// markIncomplete 合并具体原因，并限制文本规模以适应大量未知料理。
func markIncomplete(node *MaterialNeed, reason string) {
	node.Complete = false
	for _, previous := range node.Reasons {
		if previous == reason {
			return
		}
	}
	if len(node.Reasons) < 12 {
		node.Reasons = append(node.Reasons, reason)
	} else if len(node.Reasons) == 12 {
		node.Reasons = append(node.Reasons, "另有其他未知来源，请补齐相关库存")
	}
}

// Calculate 从同一账户快照计算收集进度、共享材料缺口及部分成本估算。
func Calculate(recipes []Recipe, records []StockRecord, snapshot Snapshot, plan Plan) (Result, error) {
	result := Result{Items: []ProgressItem{}, Materials: []MaterialNeed{}, Warnings: []string{}}
	if err := ValidatePlan(recipes, plan); err != nil {
		return result, err
	}
	// 先建立完整材料图，未被任何配方使用的额外参数不会制造虚构需求行。
	names := make(map[string]bool)
	for _, recipe := range recipes {
		for _, ingredient := range recipe.Ingredients {
			names[ingredient.Name] = true
		}
	}
	for name, rule := range plan.Processing {
		names[name] = true
		for _, ingredient := range rule.Ingredients {
			names[ingredient.Name] = true
		}
	}
	productStock, materialStock, warnings := matchInventory(recipes, names, records)
	result.Warnings = warnings
	nodes := make(map[string]*MaterialNeed, len(names))
	for name := range names {
		_, processed := plan.Processing[name]
		nodes[name] = &MaterialNeed{
			Key: MaterialKey(name), Name: name, Complete: true, IsProcessed: processed,
			Reasons: []string{}, Contributions: []Contribution{}, Parameter: plan.Materials[name],
		}
	}
	// 成品品质分别计算，只有启用的普通料理及药剂参与材料需求。
	for _, recipe := range recipes {
		for _, quality := range recipeQualities(recipe.Kind) {
			key := ItemKey(recipe.Kind, recipe.Name, quality)
			setting := plan.Targets[key]
			target, enabled := plan.DefaultTarget, defaultQualityEnabled(recipe.Kind, quality)
			if setting.Target != nil {
				target = *setting.Target
			}
			if setting.Enabled != nil {
				enabled = *setting.Enabled
			} else if _, configured := plan.Targets[key]; configured {
				// 旧计划显式保存过目标但没有开关字段时，保持旧的启用语义。
				enabled = true
			}
			inventory, scanned, source := resolveStock(key, productStock, snapshot, plan)
			item := ProgressItem{
				Key: key, Name: recipe.Name, Kind: recipe.Kind, Quality: quality,
				BaseRecipe: recipe.BaseRecipe, Character: recipe.Character, Rarity: recipe.Rarity,
				Category: recipe.Category, Region: recipe.Region, Ingredients: recipe.Ingredients,
				OutputAmount: recipe.OutputAmount, Enabled: enabled, Target: target,
				Inventory: inventory, ScannedInventory: scanned, InventorySource: source, Note: recipe.Note,
			}
			if inventory != nil {
				completed := min(*inventory, target)
				remaining := target - completed
				progress := float64(completed) / float64(target)
				item.Completed, item.Remaining, item.Progress = &completed, &remaining, &progress
			}
			result.Items = append(result.Items, item)
			if recipe.Kind == "potion" {
				addSummary(&result.Potions, item)
			} else {
				addSummary(&result.Dishes, item)
			}
			if !enabled || recipe.Kind == "special" || (item.Remaining != nil && *item.Remaining == 0) {
				continue
			}
			label := recipe.Name + "（" + qualityLabel(quality) + "）"
			if inventory == nil || recipe.OutputAmount == 0 {
				reason := label + "库存未知"
				if inventory != nil {
					reason = label + "单次产量待核验"
				}
				for _, ingredient := range recipe.Ingredients {
					markIncomplete(nodes[ingredient.Name], reason)
				}
				result.Estimates.Incomplete = true
				continue
			}
			batches := batchCount(*item.Remaining, recipe.OutputAmount)
			for _, ingredient := range recipe.Ingredients {
				amount, err := multiplyQuantity(batches, ingredient.Amount)
				if err != nil {
					return result, err
				}
				node := nodes[ingredient.Name]
				node.Direct, err = addQuantity(node.Direct, amount)
				if err != nil {
					return result, err
				}
				node.Contributions = append(node.Contributions, Contribution{Name: label, Amount: amount})
			}
		}
	}
	finishSummary(&result.Dishes)
	finishSummary(&result.Potions)
	order, err := processingOrder(names, plan.Processing)
	if err != nil {
		return result, err
	}
	// 按拓扑顺序汇总全部上游，再扣一次本层库存，不能按料理各自扣同一份原料。
	for _, name := range order {
		node := nodes[name]
		node.Demand, err = addQuantity(node.Direct, node.Processing)
		if err != nil {
			return result, err
		}
		node.Inventory, node.ScannedInventory, node.InventorySource = resolveStock(node.Key, materialStock, snapshot, plan)
		active := node.Demand > 0 || !node.Complete
		if !active {
			zero := int64(0)
			node.Shortage = &zero
		} else if node.Inventory == nil {
			markIncomplete(node, name+"库存未知")
			result.Estimates.UnknownInventory++
		} else {
			shortage := max(node.Demand-*node.Inventory, int64(0))
			node.Shortage = &shortage
		}
		if rule, processed := plan.Processing[name]; processed {
			needsProcessing := active && (node.Shortage == nil || *node.Shortage > 0 || !node.Complete)
			if needsProcessing && rule.Status == "pending" {
				markIncomplete(node, name+"加工规则待核验，暂不展开")
			}
			// 待核验或缺失库存时停止数量展开，但必须把不完整状态传给下游。
			if needsProcessing && rule.Status != "pending" && node.Shortage != nil {
				batches := batchCount(*node.Shortage, rule.OutputAmount)
				node.Batches = &batches
				for _, ingredient := range rule.Ingredients {
					amount, err := multiplyQuantity(batches, ingredient.Amount)
					if err != nil {
						return result, err
					}
					child := nodes[ingredient.Name]
					child.Processing, err = addQuantity(child.Processing, amount)
					if err != nil {
						return result, err
					}
					if amount > 0 {
						child.Contributions = append(child.Contributions, Contribution{Name: name + "加工", Amount: amount})
					}
				}
			} else if !needsProcessing {
				zero := int64(0)
				node.Batches = &zero
			}
			if !node.Complete {
				for _, ingredient := range rule.Ingredients {
					markIncomplete(nodes[ingredient.Name], name+"上游需求或库存不完整")
				}
			}
			// 加工时间按批次只算一次，多种原料不能重复累加工时。
			if node.Batches != nil && rule.Minutes != nil {
				minutes := float64(*node.Batches) * *rule.Minutes
				node.Minutes = &minutes
				result.Estimates.KnownMinutes += minutes
			} else if needsProcessing && rule.Minutes == nil {
				result.Estimates.MissingMinutes++
			}
		} else if node.Shortage != nil && node.Parameter.Price != nil {
			// 只对最终原料估算采购费用，禁止与展开后的加工品重复计价。
			cost := float64(*node.Shortage) * *node.Parameter.Price
			node.Cost = &cost
			result.Estimates.KnownCost += cost
		} else if active && node.Parameter.Price == nil && (node.Shortage == nil || *node.Shortage > 0) {
			result.Estimates.MissingPrices++
		}
		if node.Shortage != nil {
			if *node.Shortage > 0 {
				result.Estimates.ShortageKinds++
			}
			if node.Parameter.Daily != nil {
				if *node.Parameter.Daily > 0 {
					days := math.Ceil(float64(*node.Shortage) / *node.Parameter.Daily)
					node.Days = &days
				} else if *node.Shortage > 0 {
					node.UnavailableDaily = true
				} else {
					zero := float64(0)
					node.Days = &zero
				}
			}
		}
		if !node.Complete {
			result.Estimates.Incomplete = true
		}
		result.Materials = append(result.Materials, *node)
	}
	if result.Estimates.MissingPrices > 0 || result.Estimates.MissingMinutes > 0 {
		result.Estimates.Incomplete = true
	}
	// 已知缺口降序排列，同值按名称稳定排序，未知项仍保留明确状态。
	sort.Slice(result.Materials, func(i, j int) bool {
		left, right := result.Materials[i], result.Materials[j]
		if left.Shortage != nil && right.Shortage != nil && *left.Shortage != *right.Shortage {
			return *left.Shortage > *right.Shortage
		}
		if (left.Shortage == nil) != (right.Shortage == nil) {
			return left.Shortage != nil
		}
		return left.Name < right.Name
	})
	return result, nil
}
