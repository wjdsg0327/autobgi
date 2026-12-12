package CharacterPlanService

import (
	"encoding/json"
	"fmt"

	"auto-bgi/Mihoyo"
	"auto-bgi/models"
)

// cultivationTarget 为每名角色保存独立目标；当前突破可补充面板在临界等级缺失的信息。
type cultivationTarget struct {
	Name             string `json:"name"`
	Level            int    `json:"level"`
	Ascension        int    `json:"ascension"`
	Talents          [3]int `json:"talents"`
	CurrentAscension *int   `json:"currentAscension,omitempty"`
}

// ascensionBounds 返回某等级可能处于的突破阶段，临界等级允许突破前或突破后两种状态。
func ascensionBounds(level int) (int, int) {
	boundaries := []int{20, 40, 50, 60, 70, 80}
	stage := 0
	for _, boundary := range boundaries {
		if level == boundary {
			return stage, stage + 1
		}
		if level > boundary {
			stage++
		}
	}
	return stage, stage
}

// defaultCultivationTarget 保持旧页面满级满天赋的默认行为。
func defaultCultivationTarget(name string) cultivationTarget {
	return cultivationTarget{Name: name, Level: 90, Ascension: 6, Talents: [3]int{10, 10, 10}}
}

// validateCultivationTarget 拒绝目标等级、突破与天赋上限之间互相矛盾的输入。
func validateCultivationTarget(target cultivationTarget) error {
	if target.Level < 1 || target.Level > 90 {
		return fmt.Errorf("%s 目标等级须在 1～90 之间", target.Name)
	}
	minimum, maximum := ascensionBounds(target.Level)
	if target.Ascension < minimum || target.Ascension > maximum {
		return fmt.Errorf("%s 的目标等级与突破阶段不匹配", target.Name)
	}
	talentCaps := []int{1, 1, 2, 4, 6, 8, 10}
	for _, talent := range target.Talents {
		if talent < 1 || talent > talentCaps[target.Ascension] {
			return fmt.Errorf("%s 当前目标突破阶段的天赋上限为 %d", target.Name, talentCaps[target.Ascension])
		}
	}
	return nil
}

// targetsForPlan 兼容旧计划，目标缺失时使用此前的默认值。
func targetsForPlan(plan models.CharacterPlan) ([]cultivationTarget, error) {
	names, err := planCharacterNames(plan)
	if err != nil {
		return nil, err
	}
	var stored []cultivationTarget
	if plan.TargetsJSON != "" {
		if err := json.Unmarshal([]byte(plan.TargetsJSON), &stored); err != nil {
			return nil, fmt.Errorf("解析培养目标失败: %w", err)
		}
	}
	result := make([]cultivationTarget, 0, len(names))
	for _, name := range names {
		target := defaultCultivationTarget(name)
		for _, candidate := range stored {
			if candidate.Name == name {
				target = candidate
				break
			}
		}
		if err := validateCultivationTarget(target); err != nil {
			return nil, err
		}
		result = append(result, target)
	}
	return result, nil
}

// currentAscensionForTarget 明确处理面板缺失突破阶段的边界，禁止把用户已突破状态再次计费。
func currentAscensionForTarget(avatar Mihoyo.GenshinAvatar, target cultivationTarget) (int, error) {
	minimum, maximum := ascensionBounds(avatar.Level)
	current := minimum
	if target.CurrentAscension != nil {
		if *target.CurrentAscension < 0 || *target.CurrentAscension > 6 {
			return 0, fmt.Errorf("%s 当前突破阶段须在 0～6 之间", target.Name)
		}
		// 等级增长已能证明至少完成对应突破，旧计划的手动确认不能把角色降回旧阶段。
		current = max(minimum, *target.CurrentAscension)
	}
	if avatar.Ascension != nil {
		// 新面板的实际突破优先于旧计划保存的确认值，80/90 不再重复计算最后一次突破。
		current = *avatar.Ascension
	}
	if current < minimum || current > maximum {
		return 0, fmt.Errorf("%s 当前突破阶段与面板等级不符，请重新确认", target.Name)
	}
	return current, nil
}

// effectiveCultivationTarget 把已经达到的目标视为无需升级，并应用等级或天赋开关。
func effectiveCultivationTarget(avatar Mihoyo.GenshinAvatar, target cultivationTarget, ranked, talent bool) (cultivationTarget, error) {
	if err := validateCultivationTarget(target); err != nil {
		return target, err
	}
	current, err := currentAscensionForTarget(avatar, target)
	if err != nil {
		return target, err
	}
	if !ranked || target.Level < avatar.Level {
		target.Level, target.Ascension = avatar.Level, current
	} else if target.Level == avatar.Level && target.Ascension < current {
		target.Ascension = current
	}
	if !talent {
		target.Talents = buildCharacterTalents(avatar.Skills)
	}
	return target, nil
}
