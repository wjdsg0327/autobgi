package Mihoyo

import (
	"auto-bgi/config"
	"auto-bgi/genshin/artifactscore"
	"auto-bgi/genshin/mysaccount"
	"auto-bgi/models"
	"bytes"
	"crypto/md5"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var (
	mihoyoGameRolesURL       = "https://api-takumi.mihoyo.com/binding/api/getUserGameRolesByCookie"
	mihoyoDeviceFPURL        = "https://public-data-api.mihoyo.com/device-fp/api/getFp"
	mihoyoCharacterListURL   = "https://api-takumi-record.mihoyo.com/game_record/app/genshin/api/character/list"
	mihoyoCharacterDetailURL = "https://api-takumi-record.mihoyo.com/game_record/app/genshin/api/character/detail"
)

// GameRole 沿用角色绑定接口的数据结构，供旧面板与多账户服务共同使用。
type GameRole = mysaccount.BindingRole

type gameRolesResponse struct {
	RetCode int    `json:"retcode"`
	Message string `json:"message"`
	Data    struct {
		List []GameRole `json:"list"`
	} `json:"data"`
}

type GenshinAvatar struct {
	ID                      int                          `json:"id"`
	Name                    string                       `json:"name"`
	Element                 string                       `json:"element"`
	Image                   string                       `json:"image"`
	Rarity                  int                          `json:"rarity"`
	Level                   int                          `json:"level"`
	Ascension               *int                         `json:"promote_level,omitempty"` // 保留面板可能提供的突破阶段。
	ActivedConstellationNum int                          `json:"actived_constellation_num"`
	Stats                   map[string]float64           `json:"stats,omitempty"`
	PanelStats              []GenshinPanelStat           `json:"panelStats,omitempty"`
	Skills                  []GenshinAvatarSkill         `json:"skills,omitempty"`
	Constellations          []GenshinAvatarConstellation `json:"constellations,omitempty"` // 保存命座效果供策略分析。
	Weapon                  GenshinWeapon                `json:"weapon,omitempty"`
	ArtisMark               *ArtifactScoreResult         `json:"artisMark,omitempty"`
	DmgCalc                 *GenshinDmgCalc              `json:"dmgCalc,omitempty"`
	Build                   *GenshinAvatarBuild          `json:"build,omitempty"`
}

type GenshinAvatarSkill struct {
	Name           string           `json:"name"`                       // 保存技能名称。
	Level          int              `json:"level"`                      // 保存技能等级。
	Description    string           `json:"desc,omitempty"`             // 保存技能说明。
	EnhancedDesc   string           `json:"enhanced_desc,omitempty"`    // 保存强化技能说明。
	SkillAffixList []map[string]any `json:"skill_affix_list,omitempty"` // 保存技能附加说明原始条目。
}

// GenshinAvatarConstellation 保存角色命座的名称、效果和激活状态。
type GenshinAvatarConstellation struct {
	Pos            int    `json:"pos"`                       // 保存命座位置。
	Name           string `json:"name"`                      // 保存命座名称。
	Effect         string `json:"effect"`                    // 保存命座效果。
	EnhancedEffect string `json:"enhanced_effect,omitempty"` // 保存强化命座效果。
	IsActived      bool   `json:"is_actived"`                // 保存当前是否已激活。
}

type GenshinPanelStat struct {
	Key       string  `json:"key"`
	Name      string  `json:"name"`
	Value     string  `json:"value"`
	Base      string  `json:"base,omitempty"`
	Add       string  `json:"add,omitempty"`
	RawValue  float64 `json:"rawValue,omitempty"`
	RawBase   float64 `json:"rawBase,omitempty"`
	RawAdd    float64 `json:"rawAdd,omitempty"`
	IsPercent bool    `json:"isPercent"`
}

// GenshinWeaponStat 保存武器主属性或副属性的规范化显示字段。
type GenshinWeaponStat struct {
	Key       string  `json:"key,omitempty"`      // 保存内部属性键。
	Name      string  `json:"name,omitempty"`     // 保存属性显示名称。
	Value     string  `json:"value,omitempty"`    // 保存格式化后的属性值。
	RawValue  float64 `json:"rawValue,omitempty"` // 保存未带单位的属性数值。
	IsPercent bool    `json:"isPercent"`          // 标记属性是否按百分比显示。
}

type GenshinDmgCalc struct {
	Rows       []GenshinDmgCalcRow `json:"rows,omitempty"`
	EnemyLevel int                 `json:"enemyLevel"`
	EnemyName  string              `json:"enemyName,omitempty"`
	CreatedBy  string              `json:"createdBy,omitempty"`
	Message    string              `json:"message,omitempty"`
}

type GenshinDmgCalcRow struct {
	Title string `json:"title"`
	Dmg   string `json:"dmg,omitempty"`
	Avg   string `json:"avg"`
	Unit  string `json:"unit,omitempty"`
}

type GenshinWeapon struct {
	ID                          int                `json:"id"`
	Name                        string             `json:"name"`
	Level                       int                `json:"level"`
	PromoteLevel                int                `json:"promote_level"`
	AffixLevel                  int                `json:"affix_level"`
	Rarity                      int                `json:"rarity,omitempty"`
	Icon                        string             `json:"icon,omitempty"`
	TypeName                    string             `json:"type_name,omitempty"`
	Description                 string             `json:"desc,omitempty"` // 保存武器说明。
	WikiURL                     string             `json:"wiki_url,omitempty"`
	MainStat                    *GenshinWeaponStat `json:"mainStat,omitempty"`          // 保存喵喵展开后的基础攻击力。
	SubStat                     *GenshinWeaponStat `json:"subStat,omitempty"`           // 保存喵喵展开后的副属性。
	PassiveTitle                string             `json:"passiveTitle,omitempty"`      // 保存当前武器被动名称。
	PassiveEffect               string             `json:"passiveEffect,omitempty"`     // 保存当前精炼等级被动文本。
	PassiveDescriptionAvailable bool               `json:"passiveDescriptionAvailable"` // 标记被动文本是否真实可用。
}

// genshinWeaponRawProperty 保存米游社武器属性原始字段，仅用于构建规范化字段。
type genshinWeaponRawProperty struct {
	PropertyType int `json:"property_type"` // 保存米游社属性编号。
	Final        any `json:"final"`         // 保存米游社最终显示值。
}

// UnmarshalJSON 在解析武器时同步接入固定喵喵资料和米游社回退字段。
func (weapon *GenshinWeapon) UnmarshalJSON(data []byte) error {
	type weaponAlias GenshinWeapon
	payload := struct {
		*weaponAlias
		MainProperty genshinWeaponRawProperty `json:"main_property"` // 读取米游社主属性。
		SubProperty  genshinWeaponRawProperty `json:"sub_property"`  // 读取米游社副属性。
	}{
		weaponAlias: (*weaponAlias)(weapon),
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return err
	}
	enrichGenshinWeapon(weapon, payload.MainProperty, payload.SubProperty) // 解析后立即补齐页面需要的武器信息。
	return nil
}

// enrichGenshinWeapon 优先使用喵喵精确值，资料缺失时才回退米游社原始值。
func enrichGenshinWeapon(weapon *GenshinWeapon, mainProperty genshinWeaponRawProperty, subProperty genshinWeaponRawProperty) {
	if weapon == nil {
		return
	}

	mainStat, subStat, _ := WeaponStatsByID(weapon.ID, weapon.Level, weapon.PromoteLevel) // 使用等级和突破阶段展开精确数据。
	if weapon.MainStat == nil {
		weapon.MainStat = mainStat
	}
	if weapon.SubStat == nil {
		weapon.SubStat = subStat
	}
	if weapon.MainStat == nil {
		weapon.MainStat = fallbackWeaponStat(mainProperty, true) // 喵喵缺资料时保留米游社基础攻击力。
	}
	if weapon.SubStat == nil {
		weapon.SubStat = fallbackWeaponStat(subProperty, false) // 喵喵缺资料时保留米游社副属性。
	}

	if item, itemFound := miaoWeaponByID(weapon.ID); itemFound && strings.TrimSpace(weapon.PassiveTitle) == "" {
		weapon.PassiveTitle = item.AffixTitle // 即使正文缺失，也保留资料中的被动名称。
	}
	effect, effectFound := WeaponEffectByID(weapon.ID, weapon.AffixLevel) // 被动文本只接受固定资料展开结果。
	if effectFound {
		if strings.TrimSpace(weapon.PassiveTitle) == "" {
			weapon.PassiveTitle = effect.AffixTitle
		}
		weapon.PassiveEffect = effect.Description
		weapon.PassiveDescriptionAvailable = strings.TrimSpace(effect.Description) != ""
	} else {
		weapon.PassiveDescriptionAvailable = false // 缺少资料时明确标记不可用，前端不得编造说明。
	}
}

// fallbackWeaponStat 将米游社原始属性转换成与喵喵字段相同的形状。
func fallbackWeaponStat(property genshinWeaponRawProperty, main bool) *GenshinWeaponStat {
	value := parseArtifactStatAny(property.Final)
	if value == 0 {
		return nil
	}
	if main {
		return &GenshinWeaponStat{Key: "atk", Name: "基础攻击力", Value: formatWeaponFallbackValue(value, false), RawValue: value}
	}
	key, name, percent := weaponRawPropertyDescriptor(property.PropertyType)
	if key == "" {
		return nil
	}
	return &GenshinWeaponStat{Key: key, Name: name, Value: formatWeaponFallbackValue(value, percent), RawValue: value, IsPercent: percent}
}

// weaponRawPropertyDescriptor 映射米游社武器副属性编号，保证回退显示仍然可读。
func weaponRawPropertyDescriptor(propertyType int) (string, string, bool) {
	switch propertyType {
	case rawPropHPPercent, propHPPercent:
		return "hpPct", "生命值", true
	case rawPropAttackPercent, propATKPercent:
		return "atkPct", "攻击力", true
	case rawPropDefensePercent, propDEFPercent:
		return "defPct", "防御力", true
	case rawPropCritRate, propCritRate:
		return "cpct", "暴击率", true
	case rawPropCritDamage, propCritDamage:
		return "cdmg", "暴击伤害", true
	case rawPropEnergyRecharge, propEnergyRecharge:
		return "recharge", "元素充能效率", true
	case rawPropElementalMastery, propElementalMastery:
		return "mastery", "元素精通", false
	default:
		return "", "", false
	}
}

// formatWeaponFallbackValue 格式化米游社缺少喵喵资料时的回退值。
func formatWeaponFallbackValue(value float64, percent bool) string {
	value = roundWeaponValue(value)
	text := strconv.FormatFloat(value, 'f', -1, 64)
	if percent {
		return text + "%"
	}
	return text
}

type GenshinTalentLevel struct {
	Level    int `json:"level"`
	Original int `json:"original"`
}

type GenshinTalentBreakdown struct {
	A GenshinTalentLevel `json:"a"`
	E GenshinTalentLevel `json:"e"`
	Q GenshinTalentLevel `json:"q"`
}

type GenshinBuildWeapon struct {
	Name  string `json:"name,omitempty"`
	Level int    `json:"level,omitempty"`
	Affix int    `json:"affix,omitempty"`
	Star  int    `json:"star,omitempty"`
}

type ArtifactBuildSummary struct {
	Mark      string  `json:"mark"`
	RawMark   float64 `json:"_mark"`
	MarkClass string  `json:"markClass"`
}

type GenshinReliquary struct {
	ID               int                       `json:"id,omitempty"`
	Name             string                    `json:"name,omitempty"`
	Pos              int                       `json:"pos,omitempty"`
	Rarity           int                       `json:"rarity,omitempty"`
	Level            int                       `json:"level,omitempty"`
	Icon             string                    `json:"icon,omitempty"`
	SetName          string                    `json:"set_name,omitempty"`
	MainPropID       int                       `json:"main_prop_id,omitempty"`
	MainValue        float64                   `json:"main_value,omitempty"` // 保留米游社真实主词条值，避免新评分继续依赖估算。
	AppendPropIDList []int                     `json:"append_prop_id_list,omitempty"`
	AppendProps      []GenshinReliquarySubStat `json:"append_props,omitempty"`
	SetAffixes       []GenshinArtifactSetAffix `json:"set_affixes,omitempty"` // 保存套装效果。
}

// GenshinArtifactSetAffix 保存圣遗物套装件数和效果文本。
type GenshinArtifactSetAffix struct {
	ActivationNumber int    `json:"activation_number"` // 保存套装生效件数。
	Effect           string `json:"effect"`            // 保存套装效果文本。
}

type GenshinReliquarySubStat struct {
	PropID int     `json:"prop_id,omitempty"`
	Value  float64 `json:"value,omitempty"`
}

type GenshinAvatarBuild struct {
	AEQ         string                 `json:"aeq,omitempty"`
	Level       int                    `json:"level,omitempty"`
	Cons        int                    `json:"cons,omitempty"`
	Fetter      int                    `json:"fetter,omitempty"`
	Talent      GenshinTalentBreakdown `json:"talent"`
	Weapon      *GenshinBuildWeapon    `json:"weapon,omitempty"`
	ArtisMark   *ArtifactBuildSummary  `json:"artisMark,omitempty"`
	Reliquaries []GenshinReliquary     `json:"reliquaries,omitempty"`
}

type characterDetailResponse struct {
	RetCode int    `json:"retcode"`
	Message string `json:"message"`
	Data    struct {
		List       []characterDetailItem `json:"list"`
		WeaponWiki map[string]string     `json:"weapon_wiki"` // 保存武器百科索引。
	} `json:"data"`
}

type characterListItem struct {
	ID int `json:"id"`
}

type characterListResponse struct {
	RetCode int    `json:"retcode"`
	Message string `json:"message"`
	Data    struct {
		List []characterListItem `json:"list"`
	} `json:"data"`
}

type characterDetailItem struct {
	Base struct {
		ID                      int    `json:"id"`
		Name                    string `json:"name"`
		Element                 string `json:"element"`
		Image                   string `json:"image"`
		Rarity                  int    `json:"rarity"`
		Level                   int    `json:"level"`
		Ascension               *int   `json:"promote_level"` // 缺失时保持未知，临界等级由用户确认。
		ActivedConstellationNum int    `json:"actived_constellation_num"`
	} `json:"base"`
	Skills             []GenshinAvatarSkill         `json:"skills"`
	Constellations     []GenshinAvatarConstellation `json:"constellations"` // 读取命座说明。
	Weapon             GenshinWeapon                `json:"weapon"`
	Fetter             characterFetter              `json:"fetter"`
	Reliquaries        []characterReliquary         `json:"reliquaries"`
	Relics             []characterRelic             `json:"relics"`
	Properties         characterPropertyList        `json:"properties"`
	SelectedProperties characterPropertyList        `json:"selected_properties"`
	BaseProperties     characterPropertyList        `json:"base_properties"`
	ExtraProperties    characterPropertyList        `json:"extra_properties"`
}

type characterPropertyList []characterProperty

type characterProperty struct {
	PropertyType any    `json:"property_type"`
	PropID       any    `json:"prop_id"`
	Type         any    `json:"type"`
	Name         string `json:"name"`
	Value        any    `json:"value"`
	Final        any    `json:"final"`
	Base         any    `json:"base"`
	Add          any    `json:"add"`
}

type characterFetter struct {
	Level            int `json:"level"`
	TotalExp         int `json:"total_exp"`
	TotalFinishCount int `json:"total_finish_count"`
}

type characterReliquary struct {
	ID               int                `json:"id"`
	Name             string             `json:"name"`
	Pos              int                `json:"pos"`
	Rarity           int                `json:"rarity"`
	Level            int                `json:"level"`
	Icon             string             `json:"icon"`
	SetName          string             `json:"set_name"`
	MainPropID       int                `json:"main_prop_id"`
	MainValue        any                `json:"main_value"`      // 兼容旧版面板可能直接提供的主词条数值。
	MainPropValue    any                `json:"main_prop_value"` // 兼容另一种旧版主词条数值字段。
	AppendPropIDList []int              `json:"append_prop_id_list"`
	AppendProps      []characterSubStat `json:"append_props"`
}

// characterRelic 对应米游社新版角色详情里的 relics 字段。
// 旧代码使用 reliquaries/append_props，本结构用于兼容 main_property/sub_property_list。
type characterRelic struct {
	ID              int                      `json:"id"`
	Name            string                   `json:"name"`
	Pos             int                      `json:"pos"`
	Rarity          int                      `json:"rarity"`
	Level           int                      `json:"level"`
	Icon            string                   `json:"icon"`
	Set             characterRelicSet        `json:"set"`
	PosName         string                   `json:"pos_name"`
	MainProperty    characterRelicProperty   `json:"main_property"`
	SubPropertyList []characterRelicProperty `json:"sub_property_list"`
}

type characterRelicSet struct {
	ID      int                       `json:"id"`      // 保存套装编号。
	Name    string                    `json:"name"`    // 保存套装名称。
	Affixes []GenshinArtifactSetAffix `json:"affixes"` // 保存套装效果。
}

type characterRelicProperty struct {
	PropertyType int `json:"property_type"`
	Value        any `json:"value"`
	Times        int `json:"times"`
}

type characterSubStat struct {
	PropID int     `json:"prop_id"`
	Value  float64 `json:"value"`
}

type deviceFPResponse struct {
	RetCode int    `json:"retcode"`
	Message string `json:"message"`
	Data    struct {
		DeviceFP string `json:"device_fp"`
	} `json:"data"`
}

type CharacterInfoResult struct {
	Role      GameRole        `json:"role"`
	Avatars   []GenshinAvatar `json:"avatars"`
	RawData   json.RawMessage `json:"raw_data,omitempty"`
	UpdatedAt time.Time       `json:"updated_at,omitempty"`
}

func formatMihoyoAPIError(action string, statusCode int, retCode int, message string, body []byte) error {
	message = strings.TrimSpace(message)
	if message != "" {
		return fmt.Errorf("%s失败: status=%d retcode=%d message=%s", action, statusCode, retCode, message)
	}

	raw := strings.TrimSpace(string(body))
	if raw == "" {
		return fmt.Errorf("%s失败: status=%d retcode=%d", action, statusCode, retCode)
	}

	return fmt.Errorf("%s失败: status=%d retcode=%d body=%s", action, statusCode, retCode, raw)
}

func createDS2ForRequest(urlStr string, body string) string {
	t := time.Now().Unix()
	r := 100000 + time.Now().Nanosecond()%100000
	b := body
	q := ""

	if reqURL, err := http.NewRequest(http.MethodGet, urlStr, nil); err == nil && reqURL.URL.RawQuery != "" {
		queryParams := strings.Split(reqURL.URL.RawQuery, "&")
		sort.Strings(queryParams)
		q = strings.Join(queryParams, "&")
	}

	data := fmt.Sprintf("salt=%s&t=%d&r=%d&b=%s&q=%s", "xV8v4Qu54lUKrEYFZkJhB8cuOh9Asafs", t, r, b, q)
	sum := md5.Sum([]byte(data))
	return fmt.Sprintf("%d,%d,%x", t, r, sum)
}

func applyMihoyoHeaders(req *http.Request, cookie string, body string, deviceFP string) {
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 12; Yz-Panel) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/99.0.4844.73 Mobile Safari/537.36 miHoYoBBS/2.40.1")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("DS", createDS2ForRequest(req.URL.String(), body))
	req.Header.Set("X-Requested-With", "com.mihoyo.hyperion")
	req.Header.Set("x-rpc-app_version", "2.40.1")
	req.Header.Set("x-rpc-client_type", "5")
	req.Header.Set("Referer", "https://webstatic.mihoyo.com/")
	if deviceFP != "" {
		req.Header.Set("x-rpc-device_fp", deviceFP)
	}
}

func fetchGameRolesByCookie(cookie string) ([]GameRole, error) {
	req, err := http.NewRequest(http.MethodGet, mihoyoGameRolesURL+"?game_biz=hk4e_cn", nil)
	if err != nil {
		return nil, err
	}
	applyMihoyoHeaders(req, cookie, "", "")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result gameRolesResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result.RetCode != 0 {
		return nil, formatMihoyoAPIError("获取游戏账号", resp.StatusCode, result.RetCode, result.Message, body)
	}
	// 未绑定原神是有效的账户状态，面板选择器会给出单独的引导。
	return result.Data.List, nil
}

// FetchGameRolesByCookie 暴露账户角色查询给统一账户服务，调用方仍只能得到角色公开信息。
func FetchGameRolesByCookie(cookie string) ([]GameRole, error) {
	return fetchGameRolesByCookie(cookie)
}

func selectGameRole(roles []GameRole, uid string, region string) (GameRole, error) {
	if len(roles) == 0 {
		return GameRole{}, fmt.Errorf("没有可用的游戏角色")
	}

	uid = strings.TrimSpace(uid)
	region = strings.TrimSpace(region)
	if uid == "" && region == "" {
		for _, role := range roles {
			if role.IsChosen {
				return role, nil
			}
		}
		return roles[0], nil
	}

	for _, role := range roles {
		if uid != "" && role.GameUID != uid {
			continue
		}
		if region != "" && role.Region != region {
			continue
		}
		return role, nil
	}

	return GameRole{}, fmt.Errorf("未找到匹配的角色，uid=%s region=%s", uid, region)
}

func fetchCharacterDetail(cookie string, role GameRole) (*CharacterInfoResult, error) {
	deviceFP, err := fetchDeviceFP(cookie, role.GameUID)
	if err != nil {
		return nil, err
	}

	characterIDs, err := fetchCharacterIDs(cookie, role, deviceFP)
	if err != nil {
		return nil, err
	}

	payload := map[string]any{
		"role_id":       role.GameUID,
		"server":        role.Region,
		"character_ids": characterIDs,
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, mihoyoCharacterDetailURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	applyMihoyoHeaders(req, cookie, string(bodyBytes), deviceFP)

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	return buildCharacterInfoResultFromRaw(role, body, time.Now(), resp.StatusCode)
}

func buildCharacterInfoResultFromRaw(role GameRole, body []byte, updatedAt time.Time, statusCode int) (*CharacterInfoResult, error) {
	var result characterDetailResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result.RetCode != 0 {
		if statusCode == 0 {
			statusCode = http.StatusOK
		}
		return nil, formatMihoyoAPIError("获取角色详情", statusCode, result.RetCode, result.Message, body)
	}

	// 同一批角色固定使用同一份规则快照，后台同步不会造成面板内版本混用。
	artifactScorer := artifactscore.Capture()
	avatars := make([]GenshinAvatar, 0, len(result.Data.List))
	for _, item := range result.Data.List {
		avatar := GenshinAvatar{
			ID:                      item.Base.ID,
			Name:                    item.Base.Name,
			Element:                 item.Base.Element,
			Image:                   item.Base.Image,
			Rarity:                  item.Base.Rarity,
			Level:                   item.Base.Level,
			Ascension:               item.Base.Ascension, // 将可用的突破阶段传给培养目标计算。
			ActivedConstellationNum: item.Base.ActivedConstellationNum,
			Stats:                   buildAvatarStats(item),
			PanelStats:              buildAvatarPanelStats(item),
			Skills:                  item.Skills,
			Constellations:          item.Constellations, // 将命座说明传入角色缓存结果。
			Weapon:                  item.Weapon,
			Build:                   buildAvatarBuild(item),
		}
		if wikiURL := result.Data.WeaponWiki[fmt.Sprintf("%d", item.Weapon.ID)]; wikiURL != "" { // 将武器百科索引绑定到角色武器。
			avatar.Weapon.WikiURL = wikiURL // 保留可追溯的公开资料链接。
		}
		avatar.ArtisMark = scoreAvatarArtifactsWithScorer(avatar, artifactScorer)
		avatar.DmgCalc = CalculateAvatarDamage(avatar)
		if avatar.Build != nil {
			avatar.Build.ArtisMark = buildArtifactSummary(avatar.ArtisMark)
		}

		avatars = append(avatars, avatar)
	}

	return &CharacterInfoResult{
		Role:      role,
		Avatars:   avatars,
		RawData:   json.RawMessage(body),
		UpdatedAt: updatedAt,
	}, nil
}

func resolveRoleQuery(uid string, region string) (string, string) {
	uid = strings.TrimSpace(uid)
	region = strings.TrimSpace(region)
	role, ok := config.CurrentGameRole()

	if uid == "" && ok {
		uid = role.GameId
	}
	if region == "" && ok {
		region = role.Region
	}

	return uid, region
}

func loadCharacterInfoFromCache(uid string, region string) (*CharacterInfoResult, error) {
	if models.DB == nil {
		return nil, fmt.Errorf("数据库未初始化")
	}

	// 显式身份必须成对提供，不把另一个账号的配置区服补到当前 UID 上。
	if (strings.TrimSpace(uid) == "") != (strings.TrimSpace(region) == "") {
		return nil, fmt.Errorf("角色面板 UID 和区服必须同时提供")
	}
	uid, region = resolveRoleQuery(uid, region)

	var cache models.MysCharacterPanelCache
	query := models.DB
	if uid != "" && region != "" {
		query = query.Where("uid = ? AND region = ?", uid, region)
	} else {
		return nil, fmt.Errorf("请先在米游社账户管理设置默认账户及原神角色")
	}

	if err := query.First(&cache).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("暂无本地面板数据，请先更新面板")
		}
		return nil, fmt.Errorf("读取角色缓存失败: %w", err)
	}

	var role GameRole
	if strings.TrimSpace(cache.RoleJSON) != "" {
		if err := json.Unmarshal([]byte(cache.RoleJSON), &role); err != nil {
			return nil, fmt.Errorf("解析角色缓存失败: %w", err)
		}
	}
	if strings.TrimSpace(role.GameUID) == "" {
		role.GameUID = cache.UID
	}
	if strings.TrimSpace(role.Region) == "" {
		role.Region = cache.Region
	}

	return buildCharacterInfoResultFromRaw(role, []byte(cache.RawData), cache.UpdatedAt, http.StatusOK)
}

// LoadCharacterInfoFromCache 只读取指定身份或账户中心默认身份，不发起网络请求。
func LoadCharacterInfoFromCache(uid string, region string) (*CharacterInfoResult, error) {
	// 复用内部缓存读取逻辑，禁止默认缺失时借用其他角色缓存。
	return loadCharacterInfoFromCache(uid, region)
}

func saveCharacterInfoToCache(info *CharacterInfoResult) error {
	if info == nil {
		return fmt.Errorf("角色信息不能为空")
	}
	if models.DB == nil {
		return fmt.Errorf("数据库未初始化")
	}
	if strings.TrimSpace(info.Role.GameUID) == "" || strings.TrimSpace(info.Role.Region) == "" {
		return fmt.Errorf("角色缓存缺少 uid 或 region")
	}
	if len(info.RawData) == 0 {
		return fmt.Errorf("角色缓存缺少原始数据")
	}

	roleBytes, err := json.Marshal(info.Role)
	if err != nil {
		return fmt.Errorf("序列化角色信息失败: %w", err)
	}
	if info.UpdatedAt.IsZero() {
		info.UpdatedAt = time.Now()
	}

	var cache models.MysCharacterPanelCache
	err = models.DB.Where("uid = ? AND region = ?", info.Role.GameUID, info.Role.Region).First(&cache).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			cache = models.MysCharacterPanelCache{
				UID:       info.Role.GameUID,
				Region:    info.Role.Region,
				RoleJSON:  string(roleBytes),
				RawData:   string(info.RawData),
				UpdatedAt: info.UpdatedAt,
			}
			return models.DB.Create(&cache).Error
		}
		return fmt.Errorf("查询角色缓存失败: %w", err)
	}

	cache.RoleJSON = string(roleBytes)
	cache.RawData = string(info.RawData)
	cache.UpdatedAt = info.UpdatedAt
	return models.DB.Save(&cache).Error
}

func fetchDeviceFP(cookie string, uid string) (string, error) {
	deviceID := strings.ToUpper(buildMihoyoDeviceID(uid))
	payload := map[string]any{
		"seed_id":    fmt.Sprintf("%x", time.Now().UnixNano())[:16],
		"device_id":  deviceID,
		"platform":   "1",
		"seed_time":  fmt.Sprintf("%d", time.Now().UnixMilli()),
		"ext_fields": fmt.Sprintf(`{"proxyStatus":"0","accelerometer":"-0.159515x-0.830887x-0.682495","ramCapacity":"3746","IDFV":"%s","gyroscope":"-0.191951x-0.112927x0.632637","isJailBreak":"0","model":"iPhone12,5","ramRemain":"115","chargeStatus":"1","networkType":"WIFI","vendor":"--","osVersion":"17.0.2","batteryStatus":"50","screenSize":"414×896","cpuCores":"6","appMemory":"55","romCapacity":"488153","romRemain":"157348","cpuType":"CPU_TYPE_ARM64","magnetometer":"-84.426331x-89.708435x-37.117889"}`, deviceID),
		"app_name":   "bbs_cn",
		"device_fp":  "38d7ee834d1e9",
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequest(http.MethodPost, mihoyoDeviceFPURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	applyMihoyoHeaders(req, cookie, string(bodyBytes), "")

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var result deviceFPResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return "", err
	}
	if result.RetCode != 0 {
		return "", formatMihoyoAPIError("获取device_fp", resp.StatusCode, result.RetCode, result.Message, body)
	}
	if strings.TrimSpace(result.Data.DeviceFP) == "" {
		return "", fmt.Errorf("获取device_fp失败: status=%d body=%s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	return result.Data.DeviceFP, nil
}

func fetchCharacterIDs(cookie string, role GameRole, deviceFP string) ([]int, error) {
	payload := map[string]any{
		"role_id": role.GameUID,
		"server":  role.Region,
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodPost, mihoyoCharacterListURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	applyMihoyoHeaders(req, cookie, string(bodyBytes), deviceFP)

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result characterListResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result.RetCode != 0 {
		return nil, formatMihoyoAPIError("获取角色列表", resp.StatusCode, result.RetCode, result.Message, body)
	}

	characterIDs := make([]int, 0, len(result.Data.List))
	for _, item := range result.Data.List {
		if item.ID > 0 {
			characterIDs = append(characterIDs, item.ID)
		}
	}

	return characterIDs, nil
}

func buildMihoyoDeviceID(uid string) string {
	sum := md5.Sum([]byte(uid))
	return fmt.Sprintf("Yz-%x", sum)[:8]
}

func skillLevel(skills []GenshinAvatarSkill, index int) int {
	if index < 0 || index >= len(skills) {
		return 0
	}

	return skills[index].Level
}

func buildTalentBreakdown(skills []GenshinAvatarSkill) GenshinTalentBreakdown {
	aLevel := skillLevel(skills, 0)
	eLevel := skillLevel(skills, 1)
	qLevel := skillLevel(skills, 2)

	return GenshinTalentBreakdown{
		A: GenshinTalentLevel{Level: aLevel, Original: aLevel},
		E: GenshinTalentLevel{Level: eLevel, Original: eLevel},
		Q: GenshinTalentLevel{Level: qLevel, Original: qLevel},
	}
}

func buildWeaponSnapshot(weapon GenshinWeapon) *GenshinBuildWeapon {
	if weapon.ID == 0 && strings.TrimSpace(weapon.Name) == "" {
		return nil
	}

	return &GenshinBuildWeapon{
		Name:  weapon.Name,
		Level: weapon.Level,
		Affix: weapon.AffixLevel,
		Star:  weapon.Rarity,
	}
}

func buildAEQ(level int, skills []GenshinAvatarSkill) string {
	return fmt.Sprintf("%d/%d/%d/%d", level, skillLevel(skills, 0), skillLevel(skills, 1), skillLevel(skills, 2))
}

func buildReliquariesSnapshot(reliquaries []characterReliquary) []GenshinReliquary {
	if len(reliquaries) == 0 {
		return nil
	}

	snapshot := make([]GenshinReliquary, 0, len(reliquaries))
	for _, reliquary := range reliquaries {
		snapshot = append(snapshot, GenshinReliquary{
			ID:               reliquary.ID,
			Name:             reliquary.Name,
			Pos:              reliquary.Pos,
			Rarity:           reliquary.Rarity,
			Level:            reliquary.Level,
			Icon:             reliquary.Icon,
			SetName:          reliquary.SetName,
			MainPropID:       reliquary.MainPropID,
			MainValue:        firstArtifactMainValue(reliquary.MainValue, reliquary.MainPropValue), // 优先保留接口原始数值。
			AppendPropIDList: append([]int(nil), reliquary.AppendPropIDList...),
			AppendProps:      buildReliquarySubStats(reliquary.AppendProps),
		})
	}

	return snapshot
}

func buildRelicsSnapshot(relics []characterRelic) []GenshinReliquary {
	if len(relics) == 0 {
		return nil
	}

	snapshot := make([]GenshinReliquary, 0, len(relics))
	for _, relic := range relics {
		// 转成项目内部统一的 GenshinReliquary，后续评分和前端展示只认这一份结构。
		snapshot = append(snapshot, GenshinReliquary{
			ID:          relic.ID,
			Name:        relic.Name,
			Pos:         relic.Pos,
			Rarity:      relic.Rarity,
			Level:       relic.Level,
			Icon:        relic.Icon,
			SetName:     relic.Set.Name,
			SetAffixes:  append([]GenshinArtifactSetAffix(nil), relic.Set.Affixes...), // 保留套装增益文本。
			MainPropID:  relic.MainProperty.PropertyType,
			MainValue:   parseArtifactStatAny(relic.MainProperty.Value), // 新版详情提供主词条真值，无需按等级反推。
			AppendProps: buildRelicSubStats(relic.SubPropertyList),
		})
	}

	return snapshot
}

func buildAvatarBuild(item characterDetailItem) *GenshinAvatarBuild {
	build := &GenshinAvatarBuild{
		AEQ:         buildAEQ(item.Base.Level, item.Skills),
		Level:       item.Base.Level,
		Cons:        item.Base.ActivedConstellationNum,
		Fetter:      item.Fetter.Level,
		Talent:      buildTalentBreakdown(item.Skills),
		Weapon:      buildWeaponSnapshot(item.Weapon),
		Reliquaries: buildReliquariesSnapshot(item.Reliquaries),
	}
	if len(build.Reliquaries) == 0 {
		build.Reliquaries = buildRelicsSnapshot(item.Relics)
	}

	if build.Level == 0 && build.Cons == 0 && build.Fetter == 0 && build.Weapon == nil && len(build.Reliquaries) == 0 && len(item.Skills) == 0 {
		return nil
	}

	return build
}

func buildArtifactSummary(score *ArtifactScoreResult) *ArtifactBuildSummary {
	if score == nil {
		return nil
	}

	return &ArtifactBuildSummary{
		Mark:      score.Mark,
		RawMark:   score.RawMark,
		MarkClass: score.MarkClass,
	}
}

func buildReliquarySubStats(subStats []characterSubStat) []GenshinReliquarySubStat {
	if len(subStats) == 0 {
		return nil
	}

	result := make([]GenshinReliquarySubStat, 0, len(subStats))
	for _, subStat := range subStats {
		result = append(result, GenshinReliquarySubStat{
			PropID: subStat.PropID,
			Value:  subStat.Value,
		})
	}

	return result
}

func buildRelicSubStats(subStats []characterRelicProperty) []GenshinReliquarySubStat {
	if len(subStats) == 0 {
		return nil
	}

	result := make([]GenshinReliquarySubStat, 0, len(subStats))
	for _, subStat := range subStats {
		result = append(result, GenshinReliquarySubStat{
			PropID: subStat.PropertyType,
			Value:  parseArtifactStatAny(subStat.Value),
		})
	}

	return result
}

func FetchCharacterDetailsByCookie(cookie string, uid string, region string) (*CharacterInfoResult, error) {
	// 国际服通过 HoYoLAB 核验绑定角色并读取战绩，两服共用详情解析与缓存格式。
	region = strings.TrimSpace(region)
	if mysaccount.IsOverseasRegion(region) {
		role, raw, err := mysaccount.FetchHoYoLABCharacterPanel(cookie, strings.TrimSpace(uid), region)
		if err != nil {
			return nil, err
		}
		return buildCharacterInfoResultFromRaw(role, raw, time.Now(), http.StatusOK)
	}
	cookie = strings.TrimSpace(cookie)
	if cookie == "" {
		return nil, fmt.Errorf("米游社 cookie 不能为空")
	}

	roles, err := fetchGameRolesByCookie(cookie)
	if err != nil {
		return nil, err
	}

	role, err := selectGameRole(roles, uid, region)
	if err != nil {
		return nil, err
	}

	return fetchCharacterDetail(cookie, role)
}

func RefreshCharacterInfoByCookie(cookie string, uid string, region string) (*CharacterInfoResult, error) {
	cookie = strings.TrimSpace(cookie)
	// 后端显式凭据缺失时直接失败，不得读取旧文件或选择另一账户。
	if cookie == "" {
		return nil, fmt.Errorf("所选账户登录凭据不可用")
	}
	if uid == "" || region == "" {
		return nil, fmt.Errorf("原神角色 UID 和区服必须同时提供")
	}

	info, err := FetchCharacterDetailsByCookie(cookie, uid, region)
	if err != nil {
		return nil, err
	}
	// 显式身份必须先核验再写入，避免异常远端结果污染其他角色的历史缓存。
	if info == nil || (uid != "" && info.Role.GameUID != uid) || (region != "" && info.Role.Region != region) {
		return nil, errors.New("米游社返回的角色身份与选择不一致，已拒绝写入")
	}
	if err := saveCharacterInfoToCache(info); err != nil {
		return nil, err
	}
	return info, nil
}

func GetCharacterInfo(c *gin.Context) {
	uid := strings.TrimSpace(c.Query("uid"))
	region := strings.TrimSpace(c.Query("region"))

	info, err := loadCharacterInfoFromCache(uid, region)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "获取角色信息成功",
		"data":    info,
	})
}

// RefreshCharacterInfo 兼容内部旧调用，禁止凭据查询参数和身份猜测。
func RefreshCharacterInfo(c *gin.Context) {
	identity, err := mysaccount.DefaultIdentity(true)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	uid, region := c.Query("uid"), c.Query("region")
	if c.Query("cookie") != "" || ((uid != "" || region != "") && (uid != identity.UID || region != identity.Region)) {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "请通过账户管理指定账户和角色"})
		return
	}
	cookie, uid, region := identity.Cookie, identity.UID, identity.Region

	info, err := FetchCharacterDetailsByCookie(cookie, uid, region)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	if err := saveCharacterInfoToCache(info); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "更新角色信息成功",
		"data":    info,
	})
}
