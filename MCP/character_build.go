package MCP

import (
	"auto-bgi/Mihoyo"
	"fmt"
	"sort"
	"strings"
	"time"
)

type CharacterBuildResult struct {
	Markdown  string                `json:"markdown"`
	Character CharacterBuildSummary `json:"character"`
	Role      Mihoyo.GameRole       `json:"role"`
	UpdatedAt string                `json:"updatedAt,omitempty"`
}

type CharacterBuildSummary struct {
	Name          string `json:"name"`
	Level         int    `json:"level"`
	Element       string `json:"element"`
	Weapon        string `json:"weapon"`
	Refinement    string `json:"refinement"`
	AEQ           string `json:"aeq"`
	ArtifactScore string `json:"artifactScore"`
	ArtifactClass string `json:"artifactClass"`
}

var refreshMysCharacterInfo = Mihoyo.RefreshCharacterInfoByCookie

func QueryCharacterBuild(characterName string, uid string, region string, cookie string) (CharacterBuildResult, error) {
	characterName = strings.TrimSpace(characterName)
	if characterName == "" {
		return CharacterBuildResult{}, fmt.Errorf("角色名称不能为空")
	}

	info, err := refreshMysCharacterInfo(cookie, uid, region)
	if err != nil {
		return CharacterBuildResult{}, err
	}

	avatar, err := findCharacterAvatar(info.Avatars, characterName)
	if err != nil {
		return CharacterBuildResult{}, err
	}

	summary := buildCharacterSummary(avatar)
	return CharacterBuildResult{
		Markdown:  buildCharacterMarkdown(info.Role, avatar, summary),
		Character: summary,
		Role:      info.Role,
		UpdatedAt: formatMCPTime(info.UpdatedAt),
	}, nil
}

func findCharacterAvatar(avatars []Mihoyo.GenshinAvatar, query string) (Mihoyo.GenshinAvatar, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return Mihoyo.GenshinAvatar{}, fmt.Errorf("角色名称不能为空")
	}

	for _, avatar := range avatars {
		if strings.EqualFold(strings.TrimSpace(avatar.Name), query) {
			return avatar, nil
		}
	}
	for _, avatar := range avatars {
		name := strings.TrimSpace(avatar.Name)
		if name != "" && (strings.Contains(name, query) || strings.Contains(query, name)) {
			return avatar, nil
		}
	}

	names := make([]string, 0, len(avatars))
	for _, avatar := range avatars {
		if strings.TrimSpace(avatar.Name) != "" {
			names = append(names, avatar.Name)
		}
	}
	if len(names) > 12 {
		names = names[:12]
	}
	return Mihoyo.GenshinAvatar{}, fmt.Errorf("未找到角色「%s」，可用角色示例：%s", query, strings.Join(names, "、"))
}

func buildCharacterMarkdown(role Mihoyo.GameRole, avatar Mihoyo.GenshinAvatar, summary CharacterBuildSummary) string {
	lines := []string{
		fmt.Sprintf("## %s 练度", firstNonEmpty(summary.Name, "未知角色")),
		"",
		fmt.Sprintf("- UID：%s", firstNonEmpty(role.GameUID, "-")),
		fmt.Sprintf("- 等级：Lv.%d", summary.Level),
		fmt.Sprintf("- 元素：%s", summary.Element),
		fmt.Sprintf("- 命座：%d", avatar.ActivedConstellationNum),
		fmt.Sprintf("- 武器：%s（%s）", summary.Weapon, summary.Refinement),
		fmt.Sprintf("- AEQ：%s", summary.AEQ),
		fmt.Sprintf("- 圣遗物总分：%s（%s）", summary.ArtifactScore, summary.ArtifactClass),
	}

	if avatar.ArtisMark != nil {
		lines = append(lines, fmt.Sprintf("- 评分规则：%s", firstNonEmpty(avatar.ArtisMark.ClassTitle, "Yunzai/喵喵版")))
		if len(avatar.ArtisMark.Sets) > 0 {
			lines = append(lines, fmt.Sprintf("- 圣遗物套装：%s", strings.Join(avatar.ArtisMark.Sets, " / ")))
		}
	}

	reliquaries := avatarReliquaries(avatar)
	if len(reliquaries) == 0 {
		lines = append(lines, "", "### 圣遗物", "", "当前角色暂无原始圣遗物数据")
		return strings.Join(lines, "\n")
	}

	lines = append(lines, "", "### 圣遗物", "")
	for index, reliquary := range reliquaries {
		score := artifactPieceScore(avatar, index)
		lines = append(lines, artifactMarkdownBlock(reliquary, score)...)
	}

	return strings.Join(lines, "\n")
}

func artifactMarkdownBlock(reliquary Mihoyo.GenshinReliquary, score *Mihoyo.ArtifactPieceScoreResult) []string {
	scoreText := "-"
	scoreClass := "未评分"
	mainText := fmt.Sprintf("%s %s", artifactPropName(reliquary.MainPropID), formatArtifactStatValue(reliquary.MainPropID, artifactMainValue(reliquary)))
	attrs := make([]string, 0, len(reliquary.AppendProps))

	if score != nil {
		scoreText = score.Mark
		scoreClass = score.MarkClass
		if strings.TrimSpace(score.Main.Key) != "" || strings.TrimSpace(score.Main.Value) != "" {
			mainText = strings.TrimSpace(score.Main.Key + " " + score.Main.Value)
		}
		for _, attr := range score.Attrs {
			attrs = append(attrs, fmt.Sprintf("  - %s：%s", firstNonEmpty(attr.Key, "-"), firstNonEmpty(attr.Value, "-")))
		}
	}
	if len(attrs) == 0 {
		for _, attr := range reliquary.AppendProps {
			attrs = append(attrs, fmt.Sprintf("  - %s：%s", artifactPropName(attr.PropID), formatArtifactStatValue(attr.PropID, attr.Value)))
		}
	}

	lines := []string{
		fmt.Sprintf("#### %s｜%s", posName(reliquary.Pos), firstNonEmpty(reliquary.Name, "未知圣遗物")),
		fmt.Sprintf("- 套装：%s", firstNonEmpty(reliquary.SetName, "未知套装")),
		fmt.Sprintf("- 等级：+%d", reliquary.Level),
		fmt.Sprintf("- 分数：%s（%s）", scoreText, scoreClass),
		fmt.Sprintf("- 主词条：%s", firstNonEmpty(mainText, "-")),
	}
	if len(attrs) > 0 {
		lines = append(lines, "- 副词条：")
		lines = append(lines, attrs...)
	}
	lines = append(lines, "")
	return lines
}

func buildCharacterSummary(avatar Mihoyo.GenshinAvatar) CharacterBuildSummary {
	score := "-"
	scoreClass := "未评分"
	if avatar.ArtisMark != nil {
		score = avatar.ArtisMark.Mark
		scoreClass = avatar.ArtisMark.MarkClass
	}
	return CharacterBuildSummary{
		Name:          avatar.Name,
		Level:         avatar.Level,
		Element:       elementText(avatar.Element),
		Weapon:        weaponName(avatar),
		Refinement:    weaponRefinement(avatar),
		AEQ:           aeqText(avatar),
		ArtifactScore: score,
		ArtifactClass: scoreClass,
	}
}

func avatarReliquaries(avatar Mihoyo.GenshinAvatar) []Mihoyo.GenshinReliquary {
	if avatar.Build == nil {
		return nil
	}
	reliquaries := append([]Mihoyo.GenshinReliquary(nil), avatar.Build.Reliquaries...)
	sort.Slice(reliquaries, func(i, j int) bool {
		if reliquaries[i].Pos == reliquaries[j].Pos {
			return reliquaries[i].ID < reliquaries[j].ID
		}
		return reliquaries[i].Pos < reliquaries[j].Pos
	})
	return reliquaries
}

func artifactPieceScore(avatar Mihoyo.GenshinAvatar, index int) *Mihoyo.ArtifactPieceScoreResult {
	if avatar.ArtisMark == nil || index < 0 || index >= len(avatar.ArtisMark.Artis) {
		return nil
	}
	return &avatar.ArtisMark.Artis[index]
}

func weaponName(avatar Mihoyo.GenshinAvatar) string {
	if strings.TrimSpace(avatar.Weapon.Name) != "" {
		return avatar.Weapon.Name
	}
	if avatar.Build != nil && avatar.Build.Weapon != nil && strings.TrimSpace(avatar.Build.Weapon.Name) != "" {
		return avatar.Build.Weapon.Name
	}
	return "-"
}

func weaponRefinement(avatar Mihoyo.GenshinAvatar) string {
	if avatar.Weapon.AffixLevel > 0 {
		return fmt.Sprintf("R%d", avatar.Weapon.AffixLevel)
	}
	if avatar.Build != nil && avatar.Build.Weapon != nil && avatar.Build.Weapon.Affix > 0 {
		return fmt.Sprintf("R%d", avatar.Build.Weapon.Affix)
	}
	return "R0"
}

func aeqText(avatar Mihoyo.GenshinAvatar) string {
	if len(avatar.Skills) > 0 {
		values := make([]string, 0, 3)
		for index, skill := range avatar.Skills {
			if index >= 3 {
				break
			}
			values = append(values, fmt.Sprintf("%d", skill.Level))
		}
		return strings.Join(values, "/")
	}
	if avatar.Build != nil && strings.TrimSpace(avatar.Build.AEQ) != "" {
		return avatar.Build.AEQ
	}
	return "-"
}

func elementText(element string) string {
	switch element {
	case "Pyro":
		return "火"
	case "Hydro":
		return "水"
	case "Electro":
		return "雷"
	case "Cryo":
		return "冰"
	case "Anemo":
		return "风"
	case "Geo":
		return "岩"
	case "Dendro":
		return "草"
	default:
		return firstNonEmpty(element, "未知")
	}
}

func posName(pos int) string {
	switch pos {
	case 1:
		return "生之花"
	case 2:
		return "死之羽"
	case 3:
		return "时之沙"
	case 4:
		return "空之杯"
	case 5:
		return "理之冠"
	default:
		return fmt.Sprintf("位置%d", pos)
	}
}

func artifactPropName(propID int) string {
	switch propID {
	case 1, 1001, 2000:
		return "生命值"
	case 3, 1002, 2001:
		return "生命值%"
	case 4, 5, 1003, 2002:
		return "攻击力"
	case 6, 1004, 2003:
		return "攻击力%"
	case 7, 8, 1010, 2004:
		return "防御力"
	case 9, 1011, 2005:
		return "防御力%"
	case 20, 1005, 2006:
		return "暴击率"
	case 22, 1006, 2007:
		return "暴击伤害"
	case 23, 1007, 2008:
		return "元素充能效率"
	case 26, 1012, 2009:
		return "治疗加成"
	case 28, 1009, 2010:
		return "元素精通"
	case 30, 1013, 2011:
		return "物理伤害加成"
	case 40, 1008:
		return "火元素伤害加成"
	case 41, 1014:
		return "雷元素伤害加成"
	case 42, 1015:
		return "水元素伤害加成"
	case 43, 1016:
		return "草元素伤害加成"
	case 44, 1017:
		return "风元素伤害加成"
	case 45, 1018:
		return "岩元素伤害加成"
	case 46, 1019:
		return "冰元素伤害加成"
	default:
		return fmt.Sprintf("属性%d", propID)
	}
}

func formatArtifactStatValue(propID int, value float64) string {
	text := formatFloat(value)
	name := artifactPropName(propID)
	if strings.Contains(name, "%") || strings.Contains(name, "率") || strings.Contains(name, "效率") || strings.Contains(name, "伤害") || strings.Contains(name, "加成") {
		return text + "%"
	}
	return text
}

func artifactMainValue(reliquary Mihoyo.GenshinReliquary) float64 {
	if reliquary.Pos == 1 {
		return 4780
	}
	if reliquary.Pos == 2 {
		return 311
	}
	switch reliquary.MainPropID {
	case 3, 1002, 2001, 6, 1004, 2003, 9, 1011, 2005:
		return 46.6
	case 20, 1005, 2006:
		return 31.1
	case 22, 1006, 2007:
		return 62.2
	case 23, 1007, 2008:
		return 51.8
	case 26, 1012, 2009:
		return 35.9
	case 28, 1009, 2010:
		return 187
	case 30, 1013, 2011, 40, 1008, 41, 1014, 42, 1015, 43, 1016, 44, 1017, 45, 1018, 46, 1019:
		return 46.6
	default:
		return 0
	}
}

func formatFloat(value float64) string {
	text := fmt.Sprintf("%.1f", value)
	return strings.TrimSuffix(strings.TrimSuffix(text, "0"), ".")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func formatMCPTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.Format(time.RFC3339)
}
