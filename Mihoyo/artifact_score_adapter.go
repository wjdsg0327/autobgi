package Mihoyo

import (
	"auto-bgi/genshin/artifactscore"
	"encoding/json"
	"errors"
	"log"
	"sort"
	"strings"
	"sync"
	"time"
)

// artifactScoreWarning 只限制兼容回退日志，避免一批角色失败时重复刷屏。
var artifactScoreWarning struct {
	sync.Mutex
	last time.Time
}

// ScoreAvatarArtifacts 保留旧调用入口，具体规则交给独立的原神评分服务执行。
func ScoreAvatarArtifacts(avatar GenshinAvatar) *ArtifactScoreResult {
	return scoreAvatarArtifactsWithScorer(avatar, artifactscore.Capture())
}

// scoreAvatarArtifactsWithScorer 只适配现有面板字段，评分业务和规则同步都在 genshin 中。
func scoreAvatarArtifactsWithScorer(avatar GenshinAvatar, scorer *artifactscore.Scorer) *ArtifactScoreResult {
	if avatar.Build == nil || len(avatar.Build.Reliquaries) == 0 {
		return nil
	}
	data, metadata, err := scorer.Score(buildMiaoScoreInput(avatar))
	var result ArtifactScoreResult
	if err == nil {
		err = json.Unmarshal(data, &result)
	}
	if err == nil && len(result.Artis) > 0 {
		// 返回实际执行的快照信息，前端可以明确说明分数的规则来源。
		result.Version = metadata.Version
		result.Source = metadata.Source
		result.UpdatedAt = metadata.UpdatedAt
		return &result
	}
	if err == nil {
		// 合法 JSON 缺少评分明细同样属于异常，日志保留明确原因供排查。
		err = errors.New("评分结果缺少圣遗物明细")
	}
	// 上游格式变化只影响当前角色评分，继续显示原始面板和现有兼容结果。
	artifactScoreWarning.Lock()
	if time.Since(artifactScoreWarning.last) >= 5*time.Minute {
		log.Printf("[圣遗物评分] 喵喵同步规则执行失败，已使用内置兼容规则：%v", err)
		artifactScoreWarning.last = time.Now()
	}
	artifactScoreWarning.Unlock()
	legacy := scoreAvatarArtifactsLegacy(avatar)
	if legacy != nil {
		legacy.Source = "legacy"
		legacy.Version = "legacy-go"
	}
	return legacy
}

// buildMiaoScoreInput 将面板对象变为评分引擎需要的纯数据，不传递账户或凭据。
func buildMiaoScoreInput(avatar GenshinAvatar) map[string]any {
	ctx := buildArtifactRuleContext(avatar)
	weaponName := ctx.WeaponName
	if weaponName == "" && avatar.Build.Weapon != nil {
		// 兼容只在配装摘要中保存武器名称的旧面板缓存。
		weaponName = strings.TrimSpace(avatar.Build.Weapon.Name)
	}
	bonusKey := ""
	if avatar.Weapon.SubStat != nil {
		// 使用面板解析出的真实武器副属性，供爱可菲等动态充能规则判断。
		bonusKey = strings.TrimSpace(avatar.Weapon.SubStat.Key)
	}
	if bonusKey == "" {
		// 旧缓存没有规范化副属性时复用已有武器快照，无需新增网络请求。
		if weapon, ok := miaoWeaponByID(avatar.Weapon.ID); ok {
			bonusKey = weapon.Attr.BonusKey
		}
	}
	reliquaries := append([]GenshinReliquary(nil), avatar.Build.Reliquaries...)
	sort.SliceStable(reliquaries, func(i, j int) bool { return reliquaries[i].Pos < reliquaries[j].Pos })
	artis := make([]map[string]any, 0, len(reliquaries))
	for _, piece := range reliquaries {
		attrs := make([]map[string]any, 0, len(piece.AppendProps))
		for _, attr := range piece.AppendProps {
			attrs = append(attrs, map[string]any{"key": artifactScoreKeyForSubStat(attr.PropID), "value": attr.Value})
		}
		mainKey := artifactScoreKeyForMain(piece)
		if elementKey := artifactElementDamageKeyForProp(piece.MainPropID); elementKey != "" {
			// 保留真实元素属性，由上游公式处理同元素伤害杯及角色特殊规则。
			mainKey = strings.TrimSuffix(elementKey, "Dmg")
		}
		artis = append(artis, map[string]any{
			"pos": piece.Pos, "id": piece.ID, "name": piece.Name,
			"set": strings.TrimSpace(piece.SetName), "setName": strings.TrimSpace(piece.SetName),
			"level": piece.Level, "img": piece.Icon,
			"main":  map[string]any{"key": mainKey, "value": artifactMainValue(piece)},
			"attrs": attrs,
		})
	}
	return map[string]any{
		"id": avatar.ID, "name": avatar.Name, "elem": ctx.Element,
		"cons": ctx.Cons, "attr": ctx.Attrs,
		"weapon": map[string]any{"name": weaponName, "affix": ctx.WeaponAffix, "bonusKey": bonusKey},
		"artis":  artis,
	}
}

// firstArtifactMainValue 兼容两种旧接口字段；没有可靠真值时保留零值触发等级估算。
func firstArtifactMainValue(values ...any) float64 {
	for _, value := range values {
		if parsed := parseArtifactStatAny(value); parsed > 0 {
			return parsed
		}
	}
	return 0
}
