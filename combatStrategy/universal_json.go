// Package combatStrategy 提供 BetterGI JSON 战斗策略的内置模板和构建能力。
package combatStrategy

import (
	"fmt"
	"sort"
	"strings"
)

const (
	universalStrategyName                 = "万能角色特性战斗策略"
	universalStrategyAuthor               = "ABGI"
	universalCheckActionName              = "分段-结束检测"
	universalRoundActionName              = "整轮-开始下一轮"
	universalCheckPriority                = 9000
	universalCheckActionIndex             = 900000
	universalCharacterCompleteActionIndex = 900010
	universalRoundActionIndex             = 900020
	universalShieldActionIndex            = 900030
	universalShieldPriorityOffset         = 1000
	universalCharacterPriorityOffset      = 10000
	universalCharacterPriorityStride      = 10
)

// JSONDocument 描述 BetterGI JSON 战斗策略的顶层结构。
type JSONDocument struct {
	Info    JSONInfo     `json:"Info"`
	Actions []JSONAction `json:"Actions"`
}

// JSONInfo 描述 BetterGI JSON 战斗策略的元信息。
type JSONInfo struct {
	Name        string         `json:"Name"`
	Author      string         `json:"Author"`
	Description string         `json:"Description,omitempty"` // 保留策略说明，供编辑器和 BetterGI 文档使用。
	Config      map[string]any `json:"Config"`
	PreActions  []string       `json:"PreActions"`
}

// JSONAction 描述一条可按条件执行的角色动作。
type JSONAction struct {
	Name           string             `json:"Name"`
	Character      string             `json:"Character"`
	Action         string             `json:"Action"`
	Condition      JSONCondition      `json:"Condition"`
	Index          int                `json:"Index"`
	EnsureCast     bool               `json:"EnsureCast"`
	RedArrowAim    bool               `json:"redArrowAim,omitempty"` // 保留红箭头瞄准辅助字段。
	MorePriorities []JSONMorePriority `json:"MorePriorities"`
}

// JSONCondition 描述动作的触发条件。
type JSONCondition struct {
	Expression string `json:"Expression"`
}

// JSONMorePriority 描述同一动作的额外触发优先级。
type JSONMorePriority struct {
	Expression string `json:"Expression"`
	Priority   int    `json:"Priority"`
}

// BuildUniversalJSONCombatStrategy 先建立护盾，再按角色执行专属轮转或通用技能、爆发、治疗和必要攻击。
// 每个实际动作段都会立即检测战斗是否结束，所有可识别在队角色完成后才开始下一轮。
func BuildUniversalJSONCombatStrategy() JSONDocument {
	profiles := UniversalCombatProfiles()
	// 按人工策略手册的职责层级稳定排序：后台技能先手，治疗随后，最后才进入主输出和攻击兜底。
	sort.SliceStable(profiles, func(left, right int) bool {
		leftPriority := universalProfileRolePriority(profiles[left])
		rightPriority := universalProfileRolePriority(profiles[right])
		return leftPriority < rightPriority
	})
	actions := make([]JSONAction, 0, len(profiles)*5+len(universalShieldAbilities)+3)

	for order, profile := range profiles {
		if profile.Shield == nil {
			continue
		}
		actionName := profile.Name + "-开场护盾"
		action := newUniversalJSONAction(
			actionName,
			profile.Name,
			universalCheckedCommand(universalAbilityCommand(profile, *profile.Shield)),
			"false",
			universalShieldActionIndex,
		)
		action.EnsureCast = profile.Shield.EnsureCast
		action.MorePriorities = []JSONMorePriority{{
			Expression: universalFirstShieldPerRoundCondition(
				universalAbilityTrigger(*profile.Shield, actionName, "true"),
				actionName,
				universalRoundActionName,
			),
			Priority: universalShieldPriorityOffset + order,
		}}
		actions = append(actions, action)
	}

	for order, profile := range profiles {
		priority := universalCharacterPriorityOffset + order*universalCharacterPriorityStride
		if profile.Rotation != nil {
			branchNames := make([]string, 0, len(profile.Rotation.Branches))
			for branchOffset, branch := range profile.Rotation.Branches {
				actionName := profile.Name + "-" + branch.Name
				actions = append(actions, newUniversalJSONAction(
					actionName,
					profile.Name,
					universalCheckedCommand(branch.Command),
					universalRotationBranchCondition(branch.Trigger, actionName, universalRoundActionName, branchNames),
					priority+branchOffset,
				))
				branchNames = append(branchNames, actionName)
			}

			completeName := profile.Name + "-轮次完成"
			completeAction := newUniversalJSONAction(
				completeName,
				profile.Name,
				"wait(0.05)",
				"false",
				universalCharacterCompleteActionIndex,
			)
			completeAction.MorePriorities = []JSONMorePriority{{
				Expression: universalOncePerRoundCondition("true", completeName, universalRoundActionName),
				Priority:   priority + len(profile.Rotation.Branches),
			}}
			actions = append(actions, completeAction)
			continue
		}

		roundAbilityActionNames := make([]string, 0, 4)
		if profile.Shield != nil {
			roundAbilityActionNames = append(roundAbilityActionNames, profile.Name+"-开场护盾")
		}

		if !universalShieldReservesTrigger(profile, "e-ready()") {
			actionName := profile.Name + "-常规-E"
			command := universalSkillCommand(profile)
			action := newUniversalJSONAction(
				actionName,
				profile.Name,
				universalCheckedCommand(command),
				universalOncePerRoundCondition(universalSkillTrigger(profile, actionName), actionName, universalRoundActionName),
				priority,
			)
			if profile.Skill != nil {
				action.EnsureCast = profile.Skill.EnsureCast
			}
			actions = append(actions, action)
			roundAbilityActionNames = append(roundAbilityActionNames, actionName)
		}

		if !universalShieldReservesTrigger(profile, "q-ready()") {
			burstCommand := "q,wait(0.1),ready"
			if profile.Attack != nil {
				burstCommand = universalCommandWithAttack(burstCommand, profile.Attack.AfterBurst)
			}
			burstName := profile.Name + "-直接-Q"
			actions = append(actions, newUniversalJSONAction(
				burstName,
				profile.Name,
				universalCheckedCommand(burstCommand),
				universalOncePerRoundCondition("q-ready()", burstName, universalRoundActionName),
				priority+1,
			))
			roundAbilityActionNames = append(roundAbilityActionNames, burstName)
		}

		if profile.Healing != nil {
			actionName := profile.Name + "-收尾治疗"
			action := newUniversalJSONAction(
				actionName,
				profile.Name,
				universalCheckedCommand(universalAbilityCommand(profile, *profile.Healing)),
				universalOncePerRoundCondition(universalAbilityTrigger(*profile.Healing, actionName, "true"), actionName, universalRoundActionName),
				priority+2,
			)
			action.EnsureCast = profile.Healing.EnsureCast
			actions = append(actions, action)
			roundAbilityActionNames = append(roundAbilityActionNames, actionName)
		}

		fallbackCommand := universalFallbackCommand(profile)
		if fallbackCommand != "" {
			actionName := profile.Name + "-空闲攻击"
			actions = append(actions, newUniversalJSONAction(
				actionName,
				profile.Name,
				universalCheckedCommand(fallbackCommand),
				universalRotationBranchCondition("true", actionName, universalRoundActionName, roundAbilityActionNames),
				priority+3,
			))
		}

		completeName := profile.Name + "-轮次完成"
		completeAction := newUniversalJSONAction(
			completeName,
			profile.Name,
			"wait(0.05)",
			"false",
			universalCharacterCompleteActionIndex,
		)
		completeAction.MorePriorities = []JSONMorePriority{{
			Expression: universalOncePerRoundCondition("true", completeName, universalRoundActionName),
			Priority:   priority + 4,
		}}
		actions = append(actions, completeAction)
	}

	// 角色动作内部已经分段检测，这里在每名角色完成后再补一次检测；低优先级轮次动作会等待其余在队角色。
	checkAction := newUniversalJSONAction(
		universalCheckActionName,
		"",
		"check",
		"false",
		universalCheckActionIndex,
	)
	checkAction.MorePriorities = []JSONMorePriority{{
		Expression: fmt.Sprintf(
			"count(%d) > 0 && (count(%d) = 0 || since(%d) > since(%d))",
			universalCharacterCompleteActionIndex,
			universalCheckActionIndex,
			universalCheckActionIndex,
			universalCharacterCompleteActionIndex,
		),
		Priority: universalCheckPriority,
	}}
	actions = append(actions, checkAction)
	actions = append(actions, newUniversalJSONAction(
		universalRoundActionName,
		"",
		"wait(0.05)",
		fmt.Sprintf(
			"count(%d) > 0 && count(%d) > 0 && (count(%s) = 0 || since(%d) < since(%s)) && since(%d) < since(%d)",
			universalCharacterCompleteActionIndex,
			universalCheckActionIndex,
			universalRoundActionName,
			universalCharacterCompleteActionIndex,
			universalRoundActionName,
			universalCheckActionIndex,
			universalCharacterCompleteActionIndex,
		),
		universalRoundActionIndex,
	))

	return JSONDocument{
		Info: JSONInfo{
			Name:   universalStrategyName,
			Author: universalStrategyAuthor,
			// 说明万能策略的适用边界和调度原则，便于 BetterGI 用户在导入后判断是否适合当前场景。
			Description: "适用于日常锄地、副本和非高压战斗：优先护盾与关键后台技能，再执行角色专属长轴或 E/Q 轮转；每个完整动作段在按键释放后进行结束检测，技能未就绪时使用短攻击兜底。高压首领、特殊命座或需要精确充能的队伍请优先使用按面板生成的专属策略。",
			Config:      nil,
			PreActions:  []string{},
		},
		Actions: actions,
	}
}

// 这些特殊轮转主要负责后台召唤、标记或队伍增益，应在主 C 长轴之前建立状态。
// 未列出的特殊轮转默认按站场输出处理，避免新角色因缺少攻击画像而抢在辅助之前。
var universalSpecialSupportNames = map[string]struct{}{
	"菲谢尔":  {},
	"八重神子": {},
	"纳西妲":  {},
}

// universalProfileRolePriority 将角色画像映射到稳定的全局轮转阶段。
// 优先级只描述队伍职责，不把角色目录顺序误当成实际轮转顺序。
func universalProfileRolePriority(profile CombatProfile) int {
	switch {
	case profile.Rotation != nil:
		if _, support := universalSpecialSupportNames[profile.Name]; support {
			return 10
		}
		return 30
	case profile.Skill != nil:
		return 10
	case profile.Healing != nil:
		return 20
	case profile.Attack != nil:
		return 30
	case profile.Shield != nil:
		// 护盾动作已在独立阶段生成；这里把同一角色的其他动作放到队伍辅助之后。
		return 40
	default:
		return 40
	}
}

// UniversalCombatCooldowns 返回冷却数据副本，供接口展示和覆盖审计使用。
// 实际动作不以静态 CD 计时，避免命座、武器、冷却缩减和特殊形态造成误判。
func UniversalCombatCooldowns() []CombatCooldown {
	return append([]CombatCooldown(nil), universalCombatCooldowns...)
}

// UniversalCharacterNames 返回万能预设覆盖的 BetterGI 标准角色名副本。
func UniversalCharacterNames() []string {
	names := make([]string, 0, len(universalCombatCooldowns))
	for _, character := range universalCombatCooldowns {
		name := strings.TrimSpace(character.Name)
		if name != "" {
			names = append(names, name)
		}
	}
	return names
}

// universalOncePerRoundCondition 限制角色动作在一个轮次内至多执行一次。
func universalOncePerRoundCondition(trigger string, actionName string, roundActionName string) string {
	return fmt.Sprintf(
		"(%s) && (count(%s) = 0 || since(%s) > since(%s))",
		trigger,
		actionName,
		actionName,
		roundActionName,
	)
}

// universalFirstShieldPerRoundCondition 只调度本轮第一个可用护盾，避免多盾队连续确认施法阻塞后续角色。
func universalFirstShieldPerRoundCondition(trigger string, actionName string, roundActionName string) string {
	return fmt.Sprintf(
		"%s && (count(%d) = 0 || since(%d) > since(%s))",
		universalOncePerRoundCondition(trigger, actionName, roundActionName),
		universalShieldActionIndex,
		universalShieldActionIndex,
		roundActionName,
	)
}

// universalRotationBranchCondition 保证专属轮转只执行首个满足条件的分支。
func universalRotationBranchCondition(trigger string, actionName string, roundActionName string, previousActionNames []string) string {
	condition := universalOncePerRoundCondition(trigger, actionName, roundActionName)
	for _, previousActionName := range previousActionNames {
		condition += fmt.Sprintf(
			" && (count(%s) = 0 || since(%s) > since(%s))",
			previousActionName,
			previousActionName,
			roundActionName,
		)
	}
	return condition
}

// universalAbilityCommand 将角色画像声明的攻击追加到对应 E/Q 动作，避免生成无条件平A。
func universalAbilityCommand(profile CombatProfile, ability CombatAbility) string {
	if profile.Attack == nil {
		return ability.Command
	}
	if ability.Trigger == "e-ready()" {
		return universalCommandWithAttack(ability.Command, profile.Attack.AfterSkill)
	}
	if ability.Trigger == "q-ready()" {
		return universalCommandWithAttack(ability.Command, profile.Attack.AfterBurst)
	}
	return ability.Command
}

// universalAbilityTrigger 为关键技能增加首次和超时重试，避免 OCR 把冷却读错后整场跳过技能。
func universalAbilityTrigger(ability CombatAbility, actionName string, defaultTrigger string) string {
	trigger := strings.TrimSpace(ability.Trigger)
	if trigger == "" {
		trigger = defaultTrigger
	}
	if ability.RetrySeconds <= 0 {
		return trigger
	}
	return fmt.Sprintf(
		"((%s) || count(%s) = 0 || since(%s) > %.1f)",
		trigger,
		actionName,
		actionName,
		ability.RetrySeconds,
	)
}

// universalSkillTrigger 返回普通 E 动作的角色专属触发条件。
func universalSkillTrigger(profile CombatProfile, actionName string) string {
	if profile.Skill == nil {
		return "e-ready()"
	}
	return universalAbilityTrigger(*profile.Skill, actionName, "e-ready()")
}

// universalSkillCommand 让普通角色按 E、平A、Q 的顺序轮转，专属画像可以覆盖 E 或攻击指令。
func universalSkillCommand(profile CombatProfile) string {
	command := "e"
	if profile.Skill != nil && strings.TrimSpace(profile.Skill.Command) != "" {
		command = strings.TrimSpace(profile.Skill.Command)
	}
	if profile.Attack != nil && strings.TrimSpace(profile.Attack.AfterSkill) != "" {
		return universalCommandWithAttack(command, profile.Attack.AfterSkill)
	}
	if profile.Skill != nil && profile.Skill.SkipDefaultAttack {
		return command
	}
	return universalCommandWithAttack(command, "attack")
}

// universalFallbackCommand 防止 E/Q 都未就绪时轮次只执行 wait；特殊画像可以覆盖为重击等站场动作。
func universalFallbackCommand(profile CombatProfile) string {
	if profile.Attack != nil && strings.TrimSpace(profile.Attack.Fallback) != "" {
		return profile.Attack.Fallback
	}
	return "attack,check"
}

// universalCheckedCommand 保证每个完整动作段都在释放按键后立即执行结束检测。
func universalCheckedCommand(command string) string {
	command = strings.Trim(strings.TrimSpace(command), ",")
	if command == "" {
		return "check"
	}
	if strings.HasSuffix(command, "check") {
		return command
	}
	return command + ",check"
}

// universalCommandWithAttack 只在攻击指令非空时追加英文逗号。
func universalCommandWithAttack(command string, attackCommand string) string {
	attackCommand = strings.TrimSpace(attackCommand)
	if attackCommand == "" {
		return command
	}
	return strings.TrimRight(command, ",") + "," + attackCommand
}

// universalShieldReservesTrigger 判断某个 E/Q 是否已由护盾动作或纯治疗动作接管。
func universalShieldReservesTrigger(profile CombatProfile, trigger string) bool {
	if profile.Shield != nil && profile.Shield.Trigger == trigger {
		return true
	}
	return profile.Healing != nil && profile.Healing.UseOnly && profile.Healing.Trigger == trigger
}

func newUniversalJSONAction(name string, character string, action string, expression string, index int) JSONAction {
	return JSONAction{
		Name:           name,
		Character:      character,
		Action:         action,
		Condition:      JSONCondition{Expression: expression},
		Index:          index,
		EnsureCast:     false,
		MorePriorities: []JSONMorePriority{},
	}
}
