package teamrecommend

import (
	"encoding/json"
	"fmt"
	"strings"
)

// teamAIResponse 是第一阶段允许模型输出的最小结构。
type teamAIResponse struct {
	Teams []teamAIDraft `json:"teams"`
}

// teamAIDraft 保存队伍思路和角色选择。
type teamAIDraft struct {
	Name     string         `json:"name"`
	Summary  string         `json:"summary"`
	Rotation []string       `json:"rotation"`
	Members  []teamAIMember `json:"members"`
}

// teamAIMember 保存第一阶段角色定位和理由。
type teamAIMember struct {
	Name   string `json:"name"`
	Role   string `json:"role"`
	Reason string `json:"reason"`
}

// equipmentAIResponse 是第二阶段允许模型输出的装备结构。
type equipmentAIResponse struct {
	Members []equipmentAIMember `json:"members"`
}

// equipmentAIMember 通过 teamId 和角色名定位具体成员。
type equipmentAIMember struct {
	TeamID                 string                  `json:"teamId"`
	Name                   string                  `json:"name"`
	WeaponRecommendation   *WeaponRecommendation   `json:"weaponRecommendation,omitempty"`
	ArtifactRecommendation *ArtifactRecommendation `json:"artifactRecommendation,omitempty"`
}

// buildTeamPrompt 生成第一阶段的严格 JSON 输出指令。
func buildTeamPrompt(request Request, snapshot Snapshot) (string, error) {
	characters, err := json.Marshal(snapshot.Characters)
	if err != nil {
		return "", err
	}
	must, _ := json.Marshal(request.MustInclude)
	exclude, _ := json.Marshal(request.Exclude)
	prompt := fmt.Sprintf(`你是原神配队分析器。

【硬性约束】
只使用本次角色清单，不能编造角色、跨账号数据或不存在的角色名。请生成恰好 %d 支队伍；mustInclude 中的角色至少进入一支队伍，exclude 中的角色不得出现。每队 1 至 4 人且队内不重复。

【机制摘要使用规则】
角色的 mechanicNote 是后端内置的紧凑提示，仅用于辅助判断站场/后台定位、技能按法、资源循环和命座转折点。摘要缺失时遵循其中的通用降级提醒，并结合角色面板与游戏常识判断。根据元素、命座、等级、当前武器和 mechanicNote 给出可执行的配队理由与循环。

【输出格式】
只返回一个 JSON 对象，禁止 Markdown 代码围栏：
{"teams":[{"name":"队伍名称","summary":"核心思路","rotation":["步骤"],"members":[{"name":"角色原名","role":"定位","reason":"入队理由"}]}]}

【数据】
数据源：%s
用户要求：%s
mustInclude：%s
exclude：%s
角色清单（含命座、当前武器和机制摘要）：%s`, request.TeamCount, snapshot.Source, strings.TrimSpace(request.Prompt), string(must), string(exclude), string(characters))
	return prompt, nil
}

// buildEquipmentPrompt 生成第二阶段的严格装备输出指令。
func buildEquipmentPrompt(request Request, snapshot Snapshot, teams []Team, prescreen Prescreen) (string, error) {
	teamJSON, err := json.Marshal(teams)
	if err != nil {
		return "", err
	}
	if request.Source == "mys" {
		characterJSON, characterErr := json.Marshal(snapshot.Characters)
		if characterErr != nil {
			return "", characterErr
		}
		return fmt.Sprintf(`你是原神队伍复核器。

【硬性约束】
只分析队伍中已有角色、命座和当前武器，不编造角色或实例 ID，不输出任何 weaponRecommendation 或 artifactRecommendation，也不得覆盖系统约束。

【机制摘要使用规则】
mechanicNote 只作为角色机制提示；缺少专属摘要时遵循“无内置专属机制摘要，请仅基于角色面板与游戏常识判断”。

【输出格式】
只返回 JSON：{"members":[]}。
队伍：%s
角色机制摘要：%s`, string(teamJSON), string(characterJSON)), nil
	}
	candidateJSON, err := json.Marshal(prescreen)
	if err != nil {
		return "", err
	}
	characterJSON, err := json.Marshal(snapshot.Characters)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`你是原神装备分配器。

【硬性约束】
只能从后端预筛候选清单选择真实 instanceId，严禁编造、重复分配、跨角色复用或修改任何实例基础字段。weaponRecommendation 的 action 只能是 keep 或 recommend；recommend 必须来自该角色的武器候选，unusedOnly=true 时只能选择 unused=true 的实例。artifactRecommendation 的 candidates 也必须来自对应角色和部位的候选。

【机制摘要使用规则】
角色 mechanicNote 用于判断站场/后台、充能、辅助和技能循环；武器候选的 mechanicNote 用于识别重置战技、产球、团队充能、切人加攻、回血回能和增伤等功能。机制摘要只辅助分配，仍须服从角色武器类型、基础字段、候选范围和系统约束；缺少角色专属摘要时遵循“无内置专属机制摘要，请仅基于角色面板与游戏常识判断”。

【输出格式】
每个成员可以给出一把 weaponRecommendation 和一个 artifactRecommendation。artifactRecommendation 必须给出 targetSets、mainStats 和最多 5 个 candidates。只返回 JSON，禁止 Markdown 代码围栏：
{"members":[{"teamId":"team-1","name":"角色原名","weaponRecommendation":{"action":"recommend","instanceId":"真实编号","name":"真实名称","level":90,"refinement":1,"fromCharacter":null,"unused":true,"reason":"理由"},"artifactRecommendation":{"targetSets":["套装"],"mainStats":{"sands":"主词条","goblet":"主词条","circlet":"主词条"},"reason":"理由","candidates":[]}}]}

【数据】
队伍：%s
角色机制摘要：%s
后端预筛候选（含武器基础字段与 mechanicNote）：%s`, string(teamJSON), string(characterJSON), string(candidateJSON)), nil
}
