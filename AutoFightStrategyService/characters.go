package AutoFightStrategyService

import (
	"auto-bgi/characterDevelopment"
	"auto-bgi/config"
	"auto-bgi/genshin/combatstrategy"
	"strings"
)

// autoFightCharacterCatalog 统一构造带内置策略数量和 BetterGI 资产字段的角色目录。
func autoFightCharacterCatalog() []combatstrategy.Character {
	options := characterDevelopment.DefaultAutoFightCharacterOptions()
	fallback := make([]combatstrategy.Character, 0, len(options))
	for _, option := range options {
		fallback = append(fallback, combatstrategy.Character{Name: option.Name, Aliases: []string{option.Name}, StrategyCount: option.StrategyCount})
	}
	return combatstrategy.LoadCharacterCatalog(config.Cfg.BetterGIAddress, fallback)
}

// findAutoFightCharacter 判断角色是否来自静态目录或当前 BetterGI 动态目录。
func findAutoFightCharacter(name string) (combatstrategy.Character, bool) {
	target := strings.TrimSpace(name)
	if target == "" {
		return combatstrategy.Character{}, false
	}
	for _, character := range autoFightCharacterCatalog() {
		if character.Name == target {
			return character, true
		}
	}
	return combatstrategy.Character{}, false
}
