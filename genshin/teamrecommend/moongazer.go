package teamrecommend

import "auto-bgi/genshin/moongazer"

// SnapshotFromMoongazer 将望月模块的只读快照转换成推荐服务内部模型。
func SnapshotFromMoongazer(snapshot moongazer.RecommendationSnapshot) Snapshot {
	result := Snapshot{Source: "moongazer", UID: snapshot.UID, SnapshotID: snapshot.SnapshotID, Warnings: append([]string{}, snapshot.Warnings...)}
	result.Characters = make([]Character, 0, len(snapshot.Characters))
	for _, character := range snapshot.Characters {
		item := Character{Key: character.Key, Name: character.Name, Element: character.Element, WeaponType: character.WeaponType, MechanicNote: characterMechanicNote(Character{Key: character.Key, Name: character.Name}), Constellation: character.Constellation, Level: character.Level}
		if character.Weapon != nil {
			weapon := convertRecommendationWeapon(*character.Weapon)
			item.CurrentWeapon = &weapon
		}
		result.Characters = append(result.Characters, item)
	}
	result.Weapons = make([]Weapon, 0, len(snapshot.Weapons))
	for _, weapon := range snapshot.Weapons {
		result.Weapons = append(result.Weapons, convertRecommendationWeapon(weapon))
	}
	result.Artifacts = make([]Artifact, 0, len(snapshot.Artifacts))
	for _, artifact := range snapshot.Artifacts {
		item := Artifact{InstanceID: artifact.InstanceID, Key: artifact.Key, Slot: artifact.Slot, SetName: artifact.SetName, Rarity: artifact.Rarity, Level: artifact.Level, MainStat: artifact.MainStat, Location: artifact.Location, Unused: artifact.Unused}
		for _, sub := range artifact.SubStats {
			item.SubStats = append(item.SubStats, SubStat{Key: sub.Key, Value: sub.Value})
		}
		result.Artifacts = append(result.Artifacts, item)
	}
	return result
}

// convertRecommendationWeapon 保留望月生成的稳定实例编号和装备归属。
func convertRecommendationWeapon(weapon moongazer.RecommendationWeapon) Weapon {
	item := Weapon{InstanceID: weapon.InstanceID, Key: weapon.Key, Name: weapon.Name, Type: weapon.Type, Level: weapon.Level, Refinement: weapon.Refinement, Rarity: weapon.Rarity, Location: weapon.Location, Unused: weapon.Unused}
	item.MechanicNote = weaponMechanicNote(item)
	return item
}
