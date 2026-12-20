package teamrecommend

import (
	"context"
	"encoding/json"
)

// FlexibleString 兼容请求中的字符串和数字标识。
type FlexibleString string

// UnmarshalJSON 统一把字符串或 JSON 数字转换为字符串。
func (value *FlexibleString) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		*value = FlexibleString(text)
		return nil
	}
	var number json.Number
	if err := json.Unmarshal(data, &number); err != nil {
		return err
	}
	*value = FlexibleString(number.String())
	return nil
}

// FlexibleInt64 兼容请求中的 number、数字字符串和 null。
type FlexibleInt64 struct {
	Value int64
	Set   bool
}

// UnmarshalJSON 解析可选的快照编号。
func (value *FlexibleInt64) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		value.Value = 0
		value.Set = false
		return nil
	}
	var number json.Number
	if err := json.Unmarshal(data, &number); err == nil {
		parsed, parseErr := number.Int64()
		if parseErr != nil {
			return parseErr
		}
		value.Value = parsed
		value.Set = true
		return nil
	}
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return err
	}
	parsed, err := json.Number(text).Int64()
	if err != nil {
		return err
	}
	value.Value = parsed
	value.Set = true
	return nil
}

// Request 是队伍推荐接口的统一请求结构。
type Request struct {
	Source      string            `json:"source"`
	Moongazer   *MoongazerRequest `json:"moongazer,omitempty"`
	Mys         *MysRequest       `json:"mys,omitempty"`
	Prompt      string            `json:"prompt"`
	MustInclude []string          `json:"mustInclude"`
	Exclude     []string          `json:"exclude"`
	UnusedOnly  bool              `json:"unusedOnly"`
	TeamCount   int               `json:"teamCount"`
}

// MoongazerRequest 指定望月 UID 和可选快照。
type MoongazerRequest struct {
	UID        FlexibleString `json:"uid"`
	SnapshotID FlexibleInt64  `json:"snapshotId"`
}

// MysRequest 指定米游社账户和角色身份。
type MysRequest struct {
	AccountID FlexibleString `json:"accountId"`
	UID       FlexibleString `json:"uid"`
	Region    string         `json:"region"`
}

// Snapshot 是两个数据源归一化后的角色和装备清单。
type Snapshot struct {
	Source     string      `json:"source"`
	UID        string      `json:"uid"`
	SnapshotID int64       `json:"snapshotId,omitempty"`
	Characters []Character `json:"characters"`
	Weapons    []Weapon    `json:"weapons,omitempty"`
	Artifacts  []Artifact  `json:"artifacts,omitempty"`
	Warnings   []string    `json:"warnings,omitempty"`
}

// Character 保存队伍分析所需的角色信息。
type Character struct {
	Key           string  `json:"key,omitempty"`
	Name          string  `json:"name"`
	Element       string  `json:"element"`
	WeaponType    string  `json:"weaponType,omitempty"`
	MechanicNote  string  `json:"mechanicNote,omitempty"`
	Constellation int     `json:"constellation"`
	Level         int     `json:"level"`
	CurrentWeapon *Weapon `json:"currentWeapon,omitempty"`
}

// Weapon 保存武器实例和装备归属。
type Weapon struct {
	InstanceID   string `json:"instanceId"`
	Key          string `json:"key,omitempty"`
	Name         string `json:"name"`
	Type         string `json:"type,omitempty"`
	MechanicNote string `json:"mechanicNote,omitempty"`
	Level        int    `json:"level"`
	Refinement   int    `json:"refinement"`
	Rarity       int    `json:"rarity,omitempty"`
	Location     string `json:"location,omitempty"`
	Unused       bool   `json:"unused"`
}

// Artifact 保存圣遗物实例及其词条。
type Artifact struct {
	InstanceID string    `json:"instanceId"`
	Key        string    `json:"key,omitempty"`
	Slot       string    `json:"slot"`
	SetName    string    `json:"setName"`
	Rarity     int       `json:"rarity"`
	Level      int       `json:"level"`
	MainStat   string    `json:"mainStat"`
	SubStats   []SubStat `json:"subStats,omitempty"`
	Location   string    `json:"location,omitempty"`
	Unused     bool      `json:"unused"`
}

// SubStat 保存圣遗物副词条原始数值。
type SubStat struct {
	Key   string  `json:"key"`
	Value float64 `json:"value"`
}

// MoongazerReader 是根模块对望月读取器的适配边界。
type MoongazerReader interface {
	ReadMoongazer(context.Context, string, *int64) (Snapshot, error)
}

// MysReader 是根模块对米游社面板读取器的适配边界。
type MysReader interface {
	ReadMys(context.Context, MysRequest) (Snapshot, error)
}

// AIClient 是无历史、无工具调用的结构化 AI 边界。
type AIClient interface {
	GenerateStructured(context.Context, string, string) (string, error)
}

// Dependencies 是队伍推荐服务所需的外部适配器。
type Dependencies struct {
	AI        AIClient
	Moongazer MoongazerReader
	Mys       MysReader
}

// Result 是接口最终返回的结构化结果。
type Result struct {
	Source     string   `json:"source"`
	UID        string   `json:"uid"`
	SnapshotID *int64   `json:"snapshotId"`
	Warnings   []string `json:"warnings"`
	Teams      []Team   `json:"teams"`
}

// Team 是一支 AI 生成并经过后端校验的队伍。
type Team struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Summary  string       `json:"summary"`
	Rotation []string     `json:"rotation"`
	Members  []TeamMember `json:"members"`
}

// TeamMember 是队伍成员和装备推荐的公开结构。
type TeamMember struct {
	Name                   string                  `json:"name"`
	Element                string                  `json:"element"`
	Constellation          int                     `json:"constellation"`
	Level                  int                     `json:"level"`
	Role                   string                  `json:"role"`
	Reason                 string                  `json:"reason"`
	CurrentWeapon          *CurrentWeapon          `json:"currentWeapon,omitempty"`
	WeaponRecommendation   *WeaponRecommendation   `json:"weaponRecommendation,omitempty"`
	ArtifactRecommendation *ArtifactRecommendation `json:"artifactRecommendation,omitempty"`
}

// CurrentWeapon 是当前装备的展示字段，不暴露内部实例编号。
type CurrentWeapon struct {
	Name       string `json:"name"`
	Level      int    `json:"level"`
	Refinement int    `json:"refinement"`
}

// WeaponRecommendation 是单把真实武器实例的推荐结果。
type WeaponRecommendation struct {
	Action        string  `json:"action"`
	InstanceID    string  `json:"instanceId"`
	Name          string  `json:"name"`
	Level         int     `json:"level"`
	Refinement    int     `json:"refinement"`
	FromCharacter *string `json:"fromCharacter"`
	Unused        bool    `json:"unused"`
	Reason        string  `json:"reason"`
}

// ArtifactRecommendation 是套装主词条和真实单件候选。
type ArtifactRecommendation struct {
	TargetSets []string            `json:"targetSets"`
	MainStats  map[string]string   `json:"mainStats"`
	Reason     string              `json:"reason"`
	Candidates []ArtifactCandidate `json:"candidates"`
}

// ArtifactCandidate 是一件真实圣遗物候选。
type ArtifactCandidate struct {
	InstanceID    string   `json:"instanceId"`
	Slot          string   `json:"slot"`
	SetName       string   `json:"setName"`
	Rarity        int      `json:"rarity"`
	Level         int      `json:"level"`
	MainStat      string   `json:"mainStat"`
	SubStats      []string `json:"subStats"`
	Score         float64  `json:"score"`
	FromCharacter *string  `json:"fromCharacter"`
	Unused        bool     `json:"unused"`
	Reason        string   `json:"reason"`
}

// Progress 是 SSE 进度事件的数据。
type Progress struct {
	Stage   string `json:"stage"`
	Message string `json:"message"`
}

// ErrorEvent 是 SSE 和 JSON 入口共用的错误编码。
type ErrorEvent struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
