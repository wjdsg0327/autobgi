package AutoFightStrategyService

import (
	"auto-bgi/bgipath"
	"auto-bgi/characterDevelopment"
	"auto-bgi/config"
	"auto-bgi/genshin/combatstrategy"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// RegisterTXT 仅适配宿主配置和已有角色资料，业务实现集中在 genshin 模块。
func RegisterTXT(group *gin.RouterGroup) {
	service := &combatstrategy.Service{
		Roots: func() (string, string) {
			return config.Cfg.BetterGIAddress, filepath.Join(bgipath.UserDirOrDefault(config.Cfg.BasePath), "CombatStrategyEditor")
		},
		Characters: func() []combatstrategy.Character {
			result := []combatstrategy.Character{}
			for _, item := range characterDevelopment.DefaultAutoFightCharacterOptions() {
				result = append(result, combatstrategy.Character{Name: item.Name, Aliases: []string{item.Name}})
			}
			return result
		},
		Candidates: func() []combatstrategy.Snippet {
			result := []combatstrategy.Snippet{}
			for _, character := range characterDevelopment.DefaultAutoFightCharacterOptions() {
				items, err := characterDevelopment.DefaultAutoFightCandidates(character.Name)
				if err != nil {
					continue
				}
				for _, item := range items {
					content := strings.Join(item.Actions, ",")
					name := fmt.Sprintf("%s · 已有候选 %d", character.Name, item.Index+1)
					description := "项目已有角色候选；请结合装备、命座、队伍和使用场景调整。"
					if content == "e,q" {
						name = character.Name + " · 基础示例"
						description = "暂无专属资料，这是 E/Q 基础示例，不代表推荐连招。"
					}
					result = append(result, combatstrategy.Snippet{ID: fmt.Sprintf("candidate-%s-%d", character.Name, item.Index), Name: name, Character: character.Name, Content: content, Description: description, Source: "ABGI 内置角色候选", Category: "character"})
				}
			}
			return result
		},
	}
	service.Register(group)
}
