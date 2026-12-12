// Package domainsettings 提供 BetterGI 自动秘境的材料目标与校验。
package domainsettings

import (
	"fmt"
	"math"
	"slices"
)

// TrainingGuideDomain 是 BetterGI 用于跟随培养计划的秘境名。
const TrainingGuideDomain = "根据提升指南选择秘境"

// TargetItem 表示达到指定材料数量后提前结束刷取的条件。
type TargetItem struct {
	ItemName    string `json:"itemName"`
	TargetCount int    `json:"targetCount"`
}

// TargetDrops 返回秘境各档材料的独立副本，未收录或没有目标材料的秘境返回空列表。
func TargetDrops(domainName string) []string {
	return append([]string{}, domainDrops[domainName]...)
}

// ValidateTargets 按 BetterGI 的掉落目录和正整数范围校验目标，空列表表示关闭。
func ValidateTargets(domainName string, targets []TargetItem) error {
	drops := domainDrops[domainName]
	seen := make(map[string]bool, len(targets))
	for _, target := range targets {
		// 名称须与掉落表精确匹配，以便 BetterGI 正确累计识别到的奖励。
		if !slices.Contains(drops, target.ItemName) {
			return fmt.Errorf("秘境「%s」不支持材料目标「%s」", domainName, target.ItemName)
		}
		if seen[target.ItemName] {
			return fmt.Errorf("秘境材料目标「%s」重复", target.ItemName)
		}
		// BetterGI 将数量反序列化为 C# int，超过范围会导致读取整个配置失败。
		if target.TargetCount < 1 || target.TargetCount > math.MaxInt32 {
			return fmt.Errorf("材料「%s」的目标数量必须是 1 到 %d 的整数", target.ItemName, math.MaxInt32)
		}
		seen[target.ItemName] = true
	}
	return nil
}
