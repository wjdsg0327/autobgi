package moongazer

import "strings"

// RecommendationCharacterInfo 保存推荐模块需要的角色图鉴信息。
type RecommendationCharacterInfo struct {
	Key        string
	Name       string
	Element    string
	WeaponType string
}

// RecommendationWeaponInfo 保存推荐模块需要的武器图鉴信息。
type RecommendationWeaponInfo struct {
	Key  string
	Name string
	Type string
}

// RecommendationArtifactInfo 保存推荐模块需要的圣遗物图鉴信息。
type RecommendationArtifactInfo struct {
	Key  string
	Name string
}

// RecommendationCharacterByKey 按 GOOD key 查找角色的稳定中文资料。
func RecommendationCharacterByKey(key string) RecommendationCharacterInfo {
	data, _ := gameCharacterDataForKey(strings.TrimSpace(key))
	return RecommendationCharacterInfo{Key: key, Name: data.Name, Element: data.Element, WeaponType: data.Weapon}
}

// RecommendationWeaponByKey 按 GOOD key 查找武器名称和武器类型。
func RecommendationWeaponByKey(key string) RecommendationWeaponInfo {
	data := moongazerWeaponData[strings.TrimSpace(key)]
	if data.Name == "" {
		data.Name = key
	}
	return RecommendationWeaponInfo{Key: key, Name: data.Name, Type: data.Type}
}

// RecommendationArtifactByKey 按 GOOD key 查找圣遗物套装名称。
func RecommendationArtifactByKey(key string) RecommendationArtifactInfo {
	data := moongazerArtifactSetData[strings.TrimSpace(key)]
	if data.Name == "" {
		data.Name = key
	}
	return RecommendationArtifactInfo{Key: key, Name: data.Name}
}
