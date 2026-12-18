package combatstrategy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const maxCombatAvatarCatalogBytes = 2 * 1024 * 1024 // 限制 BetterGI 角色资产的最大读取大小。

// combatAvatarCharacter 对应 BetterGI combat_avatar.json 中可用于目录展示的角色字段。
type combatAvatarCharacter struct {
	ID             string   `json:"id"`             // 读取 BetterGI 使用的角色编号。
	Name           string   `json:"name"`           // 读取 BetterGI 使用的官方中文名。
	NameEn         string   `json:"nameEn"`         // 读取 BetterGI 使用的英文名。
	Aliases        []string `json:"alias"`          // 读取 BetterGI 可识别的别名。
	ElementalType  string   `json:"elementalType"`  // 读取 BetterGI 角色元素类型。
	Weapon         string   `json:"weapon"`         // 读取 BetterGI 武器类型编号。
	SkillCD        float64  `json:"skillCD"`        // 读取 BetterGI 点按战技冷却。
	SkillHoldCD    float64  `json:"skillHoldCD"`    // 读取 BetterGI 长按战技冷却。
	BurstCD        float64  `json:"burstCD"`        // 读取 BetterGI 元素爆发冷却。
	NormalAttack   *bool    `json:"normalAttack"`   // 读取 BetterGI 普通攻击能力标记。
	ElementalSkill *bool    `json:"elementalSkill"` // 读取 BetterGI 元素战技能力标记。
}

// LoadCharacterCatalog 优先使用安装目录中的最新角色资产，并合并静态回退资料。
func LoadCharacterCatalog(betterGIRoot string, fallback []Character) []Character {
	staticByName := make(map[string]Character, len(fallback))
	for _, character := range fallback {
		name := strings.TrimSpace(character.Name)
		if name != "" {
			character.Name = name
			staticByName[name] = character
		}
	}

	if strings.TrimSpace(betterGIRoot) == "" {
		return cloneCharacterCatalog(fallback)
	}
	path := filepath.Join(betterGIRoot, "GameTask", "AutoFight", "Assets", "combat_avatar.json")
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 || len(data) > maxCombatAvatarCatalogBytes {
		return cloneCharacterCatalog(fallback)
	}
	var installed []combatAvatarCharacter
	if err := json.Unmarshal(data, &installed); err != nil || len(installed) == 0 {
		return cloneCharacterCatalog(fallback)
	}

	characters := make([]Character, 0, len(installed))
	seen := make(map[string]struct{}, len(installed))
	for _, item := range installed {
		name := strings.TrimSpace(item.Name)
		if name == "" || name == "未知角色" {
			continue
		}
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}

		character := Character{
			Name: name, Aliases: normalizeCharacterAliases(item.Aliases),
			ID: strings.TrimSpace(item.ID), NameEn: strings.TrimSpace(item.NameEn),
			ElementalType: strings.TrimSpace(item.ElementalType), Weapon: strings.TrimSpace(item.Weapon),
			SkillCD: item.SkillCD, SkillHoldCD: item.SkillHoldCD, BurstCD: item.BurstCD,
			NormalAttack: item.NormalAttack, ElementalSkill: item.ElementalSkill,
		}
		if fallbackCharacter, exists := staticByName[name]; exists {
			character.Aliases = mergeCharacterAliases(character.Aliases, fallbackCharacter.Aliases)
			character.StrategyCount = fallbackCharacter.StrategyCount
			if character.ElementalType == "" {
				character.ElementalType = fallbackCharacter.ElementalType
			}
			if character.Weapon == "" {
				character.Weapon = fallbackCharacter.Weapon
			}
		}
		characters = append(characters, character)
	}
	if len(characters) == 0 {
		return cloneCharacterCatalog(fallback)
	}
	// 安装资产若因版本裁剪遗漏静态角色，继续补上静态目录以保持向后兼容。
	for _, character := range fallback {
		name := strings.TrimSpace(character.Name)
		if name == "" {
			continue
		}
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		characters = append(characters, character)
	}
	return characters
}

// cloneCharacterCatalog 深拷贝回退目录，避免调用方修改共享别名切片。
func cloneCharacterCatalog(characters []Character) []Character {
	result := make([]Character, len(characters))
	for index, character := range characters {
		result[index] = character
		result[index].Aliases = append([]string(nil), character.Aliases...)
	}
	return result
}

// normalizeCharacterAliases 清理空别名并保持 BetterGI 资产原有顺序。
func normalizeCharacterAliases(aliases []string) []string {
	return mergeCharacterAliases(nil, aliases)
}

// mergeCharacterAliases 合并别名并按原有顺序去重。
func mergeCharacterAliases(existing []string, additions []string) []string {
	result := make([]string, 0, len(existing)+len(additions))
	seen := make(map[string]struct{}, len(existing)+len(additions))
	for _, alias := range append(append([]string(nil), existing...), additions...) {
		alias = strings.TrimSpace(alias)
		if alias == "" {
			continue
		}
		if _, exists := seen[alias]; exists {
			continue
		}
		seen[alias] = struct{}{}
		result = append(result, alias)
	}
	return result
}
