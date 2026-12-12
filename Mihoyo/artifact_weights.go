package Mihoyo

const (
	propHPFlat           = 1001
	propHPPercent        = 1002
	propATKFlat          = 1003
	propATKPercent       = 1004
	propCritRate         = 1005
	propCritDamage       = 1006
	propEnergyRecharge   = 1007
	propPyroBonus        = 1008
	propElementalMastery = 1009
	propDEFFlat          = 1010
	propDEFPercent       = 1011
	propHealingBonus     = 1012
	propPhysicalBonus    = 1013
	propElectroBonus     = 1014
	propHydroBonus       = 1015
	propDendroBonus      = 1016
	propAnemoBonus       = 1017
	propGeoBonus         = 1018
	propCryoBonus        = 1019
)

const (
	rawPropHP               = 2
	rawPropHPPercent        = 3
	rawPropAttack           = 5
	rawPropAttackPercent    = 6
	rawPropDefense          = 8
	rawPropDefensePercent   = 9
	rawPropCritRate         = 20
	rawPropCritDamage       = 22
	rawPropEnergyRecharge   = 23
	rawPropHealingBonus     = 26
	rawPropElementalMastery = 28
	rawPropPhysicalBonus    = 30
	rawPropPyroBonus        = 40
	rawPropElectroBonus     = 41
	rawPropHydroBonus       = 42
	rawPropDendroBonus      = 43
	rawPropAnemoBonus       = 44
	rawPropGeoBonus         = 45
	rawPropCryoBonus        = 46
)

type ArtifactWeightConfig struct {
	Key            string             `json:"key"`
	Title          string             `json:"title,omitempty"`
	SubStatWeights map[int]float64    `json:"subStatWeights"`
	AttrWeights    map[string]float64 `json:"attrWeights,omitempty"`
	BaseAttr       map[string]float64 `json:"baseAttr,omitempty"`
}

var defaultMiaoAttrWeights = map[string]float64{
	"atk":  75,
	"cpct": 100,
	"cdmg": 100,
	"dmg":  100,
	"phy":  100,
}

func ArtifactWeightsForCharacter(name string) ArtifactWeightConfig {
	weights, ok := miaoUsefulAttrWeights[name]
	if !ok {
		weights = defaultMiaoAttrWeights
	}
	return newArtifactWeightConfig(name, buildMiaoClassTitle(name, "通用"), weights)
}

func artifactWeightsForSupportedCharacter(name string) (ArtifactWeightConfig, bool) {
	return ArtifactWeightsForCharacter(name), true
}

func newArtifactWeightConfig(name string, title string, attrWeights map[string]float64) ArtifactWeightConfig {
	return ArtifactWeightConfig{
		Key:            name,
		Title:          title,
		SubStatWeights: buildSubStatWeightsFromAttrWeights(attrWeights),
		AttrWeights:    cloneFloatMap(attrWeights),
		BaseAttr:       characterBaseAttr(name),
	}
}

func buildSubStatWeightsFromAttrWeights(attrWeights map[string]float64) map[int]float64 {
	return map[int]float64{
		propCritRate:         attrWeights["cpct"] / 100,
		propCritDamage:       attrWeights["cdmg"] / 100,
		propATKPercent:       attrWeights["atk"] / 100,
		propEnergyRecharge:   attrWeights["recharge"] / 100,
		propElementalMastery: attrWeights["mastery"] / 100,
		propHPPercent:        attrWeights["hp"] / 100,
		propDEFPercent:       attrWeights["def"] / 100,
	}
}

func cloneArtifactWeightConfig(config ArtifactWeightConfig) ArtifactWeightConfig {
	weights := make(map[int]float64, len(config.SubStatWeights))
	for propID, value := range config.SubStatWeights {
		weights[propID] = value
	}

	return ArtifactWeightConfig{
		Key:            config.Key,
		Title:          config.Title,
		SubStatWeights: weights,
		AttrWeights:    cloneFloatMap(config.AttrWeights),
		BaseAttr:       cloneFloatMap(config.BaseAttr),
	}
}

func cloneFloatMap(src map[string]float64) map[string]float64 {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]float64, len(src))
	for key, value := range src {
		dst[key] = value
	}
	return dst
}

func characterBaseAttr(name string) map[string]float64 {
	if baseAttr, ok := miaoCharacterBaseAttrs[name]; ok {
		return cloneFloatMap(baseAttr)
	}
	return map[string]float64{
		"hp":  14000,
		"atk": 230,
		"def": 700,
	}
}
