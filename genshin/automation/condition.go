package automation

import (
	"fmt"
	"strings"
	"time"
)

// ValidateConditionGroup 检查条件树结构和叶子字段，供保存与运行入口共用。
func ValidateConditionGroup(group ConditionGroup) error {
	operator := group.Operator
	if operator == "" {
		operator = OperatorAnd
	}
	if operator != OperatorAnd && operator != OperatorOr {
		return fmt.Errorf("不支持的条件组合方式: %s", operator)
	}
	if len(group.Conditions) == 0 && len(group.Groups) == 0 {
		return fmt.Errorf("条件组不能为空")
	}
	for index, condition := range group.Conditions {
		if err := validateCondition(condition); err != nil {
			return fmt.Errorf("第 %d 个条件无效: %w", index+1, err)
		}
	}
	for index, child := range group.Groups {
		if err := ValidateConditionGroup(child); err != nil {
			return fmt.Errorf("第 %d 个子条件组无效: %w", index+1, err)
		}
	}
	return nil
}

// validateCondition 检查条件叶子的类型和必要参数。
func validateCondition(condition Condition) error {
	switch condition.Type {
	case ConditionAlways:
		return nil
	case ConditionWeekday:
		if len(condition.Weekdays) != 1 {
			return fmt.Errorf("星期条件必须指定一个星期")
		}
		for _, weekday := range condition.Weekdays {
			if weekday < 1 || weekday > 7 {
				return fmt.Errorf("星期值必须位于 1 到 7")
			}
		}
		return nil
	case ConditionInventory:
		if condition.Source == "" {
			return fmt.Errorf("库存来源不能为空")
		}
		if condition.Source != InventoryBagScan && condition.Source != InventoryTeyvatNotebook && condition.Source != InventoryGameBag {
			return fmt.Errorf("不支持的库存来源: %s", condition.Source)
		}
		if strings.TrimSpace(condition.Material) == "" {
			return fmt.Errorf("材料名称不能为空")
		}
		if (strings.TrimSpace(condition.AccountUID) == "") != (strings.TrimSpace(condition.AccountRegion) == "") {
			return fmt.Errorf("原神背包 UID 和区服必须同时填写")
		}
		if !validComparator(condition.Comparator) {
			return fmt.Errorf("不支持的比较方式: %s", condition.Comparator)
		}
		if condition.Comparator == ComparatorBetween && condition.Value > condition.MaxValue {
			return fmt.Errorf("区间下限不能大于上限")
		}
		return nil
	case ConditionOneDragonGroup:
		if strings.TrimSpace(condition.ConfigName) == "" || strings.TrimSpace(condition.GroupName) == "" {
			return fmt.Errorf("一条龙名称和配置组名称不能为空")
		}
		return nil
	case ConditionDogFoodBLineToday:
		// 狗粮批发条件由当天记录决定，不需要额外的账号或阈值参数。
		return nil
	default:
		return fmt.Errorf("不支持的条件类型: %s", condition.Type)
	}
}

// EvaluateConditionGroup 按且、或组合各项结果，缺少数据的子条件按不满足参与判断。
func EvaluateConditionGroup(group ConditionGroup, snapshot Snapshot) ConditionEvaluation {
	if group.Operator == "" {
		group.Operator = OperatorAnd
	}
	values := make([]ConditionEvaluation, 0, len(group.Conditions)+len(group.Groups))
	for _, condition := range group.Conditions {
		values = append(values, EvaluateCondition(condition, snapshot))
	}
	for _, child := range group.Groups {
		values = append(values, EvaluateConditionGroup(child, snapshot))
	}
	if len(values) == 0 {
		return ConditionEvaluation{State: Unknown, Reason: "条件组为空"}
	}
	if group.Operator == OperatorOr {
		return combineOr(values)
	}
	return combineAnd(values)
}

// EvaluateConditions 是条件求值的简短公开入口，供预览接口直接复用。
func EvaluateConditions(group ConditionGroup, snapshot Snapshot) ConditionEvaluation {
	return EvaluateConditionGroup(group, snapshot)
}

// EvaluateCondition 对单个条件叶子返回成立、失败或未知。
func EvaluateCondition(condition Condition, snapshot Snapshot) ConditionEvaluation {
	switch condition.Type {
	case ConditionAlways:
		return ConditionEvaluation{State: True, Reason: "始终成立"}
	case ConditionWeekday:
		weekday := int(snapshot.Now.In(time.Local).Weekday())
		if weekday == 0 {
			weekday = 7
		}
		for _, expected := range condition.Weekdays {
			if expected == weekday {
				return ConditionEvaluation{State: True, Reason: "当前星期命中"}
			}
		}
		return ConditionEvaluation{State: False, Reason: "当前星期未命中"}
	case ConditionInventory:
		return evaluateInventory(condition, snapshot)
	case ConditionOneDragonGroup:
		return evaluateGroupState(condition, snapshot)
	case ConditionDogFoodBLineToday:
		return evaluateDogFoodBLineToday(snapshot)
	default:
		return ConditionEvaluation{State: Unknown, Reason: "未知条件类型"}
	}
}

// evaluateDogFoodBLineToday 仅在当天记录明确为 B 线时满足条件。
func evaluateDogFoodBLineToday(snapshot Snapshot) ConditionEvaluation {
	if !snapshot.DogFoodLine.Known {
		return ConditionEvaluation{State: False, Reason: "今天的狗粮批发线路未知"}
	}
	line := strings.ToUpper(strings.TrimSpace(snapshot.DogFoodLine.Line))
	if line == "B" {
		return ConditionEvaluation{State: True, Reason: "今天的狗粮批发线路是 B"}
	}
	if line == "A" {
		return ConditionEvaluation{State: False, Reason: "今天的狗粮批发线路是 A"}
	}
	return ConditionEvaluation{State: False, Reason: "今天的狗粮批发线路无法识别"}
}

// combineAnd 实现三态 AND，任一确定 false 即整体 false。
func combineAnd(values []ConditionEvaluation) ConditionEvaluation {
	unknown := false
	for _, value := range values {
		if value.State == False {
			return ConditionEvaluation{State: False, Reason: value.Reason}
		}
		if value.State == Unknown {
			unknown = true
		}
	}
	if unknown {
		return ConditionEvaluation{State: Unknown, Reason: "至少一个条件无法确认"}
	}
	return ConditionEvaluation{State: True, Reason: "全部条件成立"}
}

// combineOr 实现三态 OR，任一确定 true 即整体 true。
func combineOr(values []ConditionEvaluation) ConditionEvaluation {
	unknown := false
	for _, value := range values {
		if value.State == True {
			return ConditionEvaluation{State: True, Reason: value.Reason}
		}
		if value.State == Unknown {
			unknown = true
		}
	}
	if unknown {
		return ConditionEvaluation{State: Unknown, Reason: "至少一个条件无法确认"}
	}
	return ConditionEvaluation{State: False, Reason: "所有条件均不成立"}
}

// evaluateInventory 仅比较指定来源实际读到的数量，缺少读数时直接判为不满足。
func evaluateInventory(condition Condition, snapshot Snapshot) ConditionEvaluation {
	var inventory InventorySnapshot
	var ok bool
	if strings.TrimSpace(condition.AccountUID) != "" || strings.TrimSpace(condition.AccountRegion) != "" {
		identity := strings.TrimSpace(condition.Account) + "|" + strings.TrimSpace(condition.AccountUID) + "|" + strings.TrimSpace(condition.AccountRegion)
		if byIdentity, exists := snapshot.InventoryByIdentity[condition.Source]; exists {
			inventory, ok = byIdentity[identity]
		}
	} else if account := strings.TrimSpace(condition.Account); account != "" {
		if byAccount, exists := snapshot.InventoryByAccount[condition.Source]; exists {
			inventory, ok = byAccount[account]
		}
	} else {
		inventory, ok = snapshot.Inventories[condition.Source]
	}
	if !ok || !inventory.Known {
		return ConditionEvaluation{State: False, Reason: "库存来源不可用"}
	}
	quantity, ok := inventory.Values[condition.Material]
	if !ok {
		return ConditionEvaluation{State: False, Reason: "材料数量未知: " + condition.Material}
	}
	matched := compareQuantity(quantity, condition.Comparator, condition.Value, condition.MaxValue)
	return ConditionEvaluation{State: boolState(matched), Reason: fmt.Sprintf("%s 数量为 %d", condition.Material, quantity)}
}

// evaluateGroupState 只比较已读取的开关状态，缺少配置组时即使期望关闭也判为不满足。
func evaluateGroupState(condition Condition, snapshot Snapshot) ConditionEvaluation {
	configGroups, ok := snapshot.OneDragonGroups[condition.ConfigName]
	if !ok {
		return ConditionEvaluation{State: False, Reason: "一条龙状态不可用"}
	}
	state, ok := configGroups[condition.GroupName]
	if !ok || !state.Known {
		return ConditionEvaluation{State: False, Reason: "配置组状态未知"}
	}
	matched := state.Enabled == condition.Expected
	return ConditionEvaluation{State: boolState(matched), Reason: "配置组开关状态已读取"}
}

// compareQuantity 集中处理数值比较，避免不同调用方出现边界差异。
func compareQuantity(quantity int64, comparator Comparator, value, maxValue int64) bool {
	switch comparator {
	case ComparatorEqual:
		return quantity == value
	case ComparatorGreater:
		return quantity > value
	case ComparatorGreaterOrEqual:
		return quantity >= value
	case ComparatorLess:
		return quantity < value
	case ComparatorLessOrEqual:
		return quantity <= value
	case ComparatorNotEqual:
		return quantity != value
	case ComparatorBetween:
		return quantity >= value && quantity <= maxValue
	default:
		return false
	}
}

// validComparator 判断比较器是否属于当前版本支持范围。
func validComparator(comparator Comparator) bool {
	switch comparator {
	case ComparatorEqual, ComparatorNotEqual, ComparatorGreater, ComparatorGreaterOrEqual, ComparatorLess, ComparatorLessOrEqual, ComparatorBetween:
		return true
	default:
		return false
	}
}

// boolState 把普通布尔值转换为三态值。
func boolState(value bool) TriState {
	if value {
		return True
	}
	return False
}
