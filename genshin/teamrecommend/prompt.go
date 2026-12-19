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
	prompt := fmt.Sprintf(`你是原神配队分析器。只使用提供的角色，不能编造角色或跨账号数据。
请生成恰好 %d 支队伍。mustInclude 中的角色至少出现在一支队伍中，exclude 中的角色不得出现。
每支队伍最多 4 人，同一支队伍内不得重复角色。根据角色元素、命座、等级和当前武器给出可执行的配队理由与循环。
只返回一个 JSON 对象，禁止 Markdown 代码围栏，格式必须是：
{"teams":[{"name":"队伍名称","summary":"核心思路","rotation":["步骤"],"members":[{"name":"角色原名","role":"定位","reason":"入队理由"}]}]}
数据源：%s
用户要求：%s
mustInclude：%s
exclude：%s
角色清单：%s`, request.TeamCount, snapshot.Source, strings.TrimSpace(request.Prompt), string(must), string(exclude), string(characters))
	return prompt, nil
}

// buildEquipmentPrompt 生成第二阶段的严格装备输出指令。
func buildEquipmentPrompt(request Request, snapshot Snapshot, teams []Team, prescreen Prescreen) (string, error) {
	teamJSON, err := json.Marshal(teams)
	if err != nil {
		return "", err
	}
	if request.Source == "mys" {
		return fmt.Sprintf(`你是原神队伍复核器。只分析队伍中已有角色、命座和当前武器，不输出任何 weaponRecommendation 或 artifactRecommendation。
只返回 JSON：{"members":[]}。队伍：%s`, string(teamJSON)), nil
	}
	candidateJSON, err := json.Marshal(prescreen)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`你是原神装备分配器。只能从候选清单中选择真实 instanceId，严禁编造、重复分配或跨角色复用同一件装备。
每个成员可以给出一把 weaponRecommendation 和一个 artifactRecommendation。weaponRecommendation 的 action 只能是 keep 或 recommend。
artifactRecommendation 必须给出 targetSets、mainStats 和最多 5 个 candidates；candidates 的 instanceId 必须来自候选清单。
只返回 JSON，禁止 Markdown 代码围栏，格式：{"members":[{"teamId":"team-1","name":"角色原名","weaponRecommendation":{"action":"recommend","instanceId":"真实编号","name":"真实名称","level":90,"refinement":1,"fromCharacter":null,"unused":true,"reason":"理由"},"artifactRecommendation":{"targetSets":["套装"],"mainStats":{"sands":"主词条","goblet":"主词条","circlet":"主词条"},"reason":"理由","candidates":[]}}]}
队伍：%s
后端预筛候选：%s`, string(teamJSON), string(candidateJSON)), nil
}
