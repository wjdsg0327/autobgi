package moongazer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// RecommendationSnapshot 是望月队伍推荐使用的完整、只读快照。
type RecommendationSnapshot struct {
	Source     string                    `json:"source"`
	UID        string                    `json:"uid"`
	SnapshotID int64                     `json:"snapshotId"`
	Characters []RecommendationCharacter `json:"characters"`
	Weapons    []RecommendationWeapon    `json:"weapons"`
	Artifacts  []RecommendationArtifact  `json:"artifacts"`
	Warnings   []string                  `json:"warnings,omitempty"`
}

// RecommendationCharacter 保存角色、当前武器和 GOOD key。
type RecommendationCharacter struct {
	Key           string                `json:"key"`
	Name          string                `json:"name"`
	Element       string                `json:"element"`
	WeaponType    string                `json:"weaponType"`
	Constellation int                   `json:"constellation"`
	Level         int                   `json:"level"`
	Weapon        *RecommendationWeapon `json:"weapon,omitempty"`
}

// RecommendationWeapon 保存一把可校验的武器实例。
type RecommendationWeapon struct {
	InstanceID string `json:"instanceId"`
	Key        string `json:"key,omitempty"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	Level      int    `json:"level"`
	Refinement int    `json:"refinement"`
	Rarity     int    `json:"rarity,omitempty"`
	Location   string `json:"location,omitempty"`
	Unused     bool   `json:"unused"`
}

// RecommendationArtifact 保存一件可校验的圣遗物实例。
type RecommendationArtifact struct {
	InstanceID string                          `json:"instanceId"`
	Key        string                          `json:"key,omitempty"`
	Slot       string                          `json:"slot"`
	SetName    string                          `json:"setName"`
	Rarity     int                             `json:"rarity"`
	Level      int                             `json:"level"`
	MainStat   string                          `json:"mainStat"`
	SubStats   []RecommendationArtifactSubStat `json:"subStats,omitempty"`
	Location   string                          `json:"location,omitempty"`
	Unused     bool                            `json:"unused"`
}

// RecommendationArtifactSubStat 保存圣遗物副词条原始值，便于预筛选计算。
type RecommendationArtifactSubStat struct {
	Key   string  `json:"key"`
	Value float64 `json:"value"`
}

// recommendationGoodExport 是 GOOD 快照中推荐模块需要的最小字段集。
type recommendationGoodExport struct {
	Format     string `json:"format"`
	Version    int    `json:"version"`
	Characters []struct {
		Key           string `json:"key"`
		Level         int    `json:"level"`
		Constellation int    `json:"constellation"`
	} `json:"characters"`
	Weapons []struct {
		GIGUID     string `json:"gi_guid"`
		Key        string `json:"key"`
		Level      int    `json:"level"`
		Refinement int    `json:"refinement"`
		Location   string `json:"location"`
		Rarity     int    `json:"rarity"`
	} `json:"weapons"`
	Artifacts []struct {
		GIGUID      string                          `json:"gi_guid"`
		SetKey      string                          `json:"setKey"`
		SlotKey     string                          `json:"slotKey"`
		Level       int                             `json:"level"`
		Rarity      int                             `json:"rarity"`
		MainStatKey string                          `json:"mainStatKey"`
		Location    string                          `json:"location"`
		SubStats    []RecommendationArtifactSubStat `json:"substats"`
		// 新版 GOOD 可选字段；旧快照不提供时自然为空。
		UnactivatedSubstats []RecommendationArtifactSubStat `json:"unactivatedSubstats"`
		AstralMark          bool                            `json:"astralMark"`
		ElixirCrafted       bool                            `json:"elixirCrafted"`
		LegacyElixerCrafted bool                            `json:"elixerCrafted"`
	} `json:"artifacts"`
}

// ReadRecommendationSnapshot 从共享配置定位望月数据库并读取指定或最新有效快照。
func ReadRecommendationSnapshot(ctx context.Context, configDB *sql.DB, uid string, snapshotID *int64) (RecommendationSnapshot, error) {
	result := RecommendationSnapshot{Source: "moongazer", Characters: []RecommendationCharacter{}, Weapons: []RecommendationWeapon{}, Artifacts: []RecommendationArtifact{}, Warnings: []string{}}
	if configDB == nil {
		return result, errors.New("望月共享配置数据库不可用")
	}
	dir, err := (&projectConfig{db: configDB}).load(ctx)
	if err != nil {
		return result, err
	}
	store, err := Open(ctx, dir)
	if err != nil {
		return result, err
	}
	defer store.Close()
	snapshots, err := store.Snapshots(ctx)
	if err != nil {
		return result, err
	}
	requestedUID := strings.TrimSpace(uid)
	var selected *Snapshot
	var export recommendationGoodExport
	var lastExportErr error
	for index := range snapshots {
		candidate := &snapshots[index]
		if candidate.UID == nil || candidate.Summary.Characters <= 0 {
			continue
		}
		if requestedUID != "" && strconv.FormatInt(*candidate.UID, 10) != requestedUID {
			continue
		}
		if snapshotID != nil && candidate.ID != *snapshotID {
			continue
		}
		candidateRaw, exportErr := store.Export(ctx, candidate.ID)
		if exportErr != nil {
			lastExportErr = exportErr
			continue
		}
		if len(candidateRaw) == 0 {
			lastExportErr = errors.New("选中的望月快照没有完整导出数据")
			continue
		}
		var candidateExport recommendationGoodExport
		if exportErr := json.Unmarshal(candidateRaw, &candidateExport); exportErr != nil {
			lastExportErr = fmt.Errorf("解析望月 GOOD 快照失败：%w", exportErr)
			continue
		}
		if candidateExport.Format != "GOOD" || candidateExport.Version < 1 || candidateExport.Version > 3 {
			lastExportErr = errors.New("望月快照格式不是受支持的 GOOD 数据")
			continue
		}
		selected = candidate
		export = candidateExport
		break
	}
	if selected == nil {
		if lastExportErr != nil && snapshotID != nil {
			return result, lastExportErr
		}
		if snapshotID != nil {
			return result, fmt.Errorf("没有找到 UID %s 的望月快照 %d", requestedUID, *snapshotID)
		}
		return result, fmt.Errorf("没有找到 UID %s 的有效望月角色快照", requestedUID)
	}
	if selected.UID == nil {
		return result, errors.New("望月快照缺少 UID")
	}
	result.UID = strconv.FormatInt(*selected.UID, 10)
	result.SnapshotID = selected.ID
	for _, item := range export.Characters {
		catalog := RecommendationCharacterByKey(item.Key)
		name := catalog.Name
		if name == "" {
			name = item.Key
		}
		result.Characters = append(result.Characters, RecommendationCharacter{Key: item.Key, Name: name, Element: catalog.Element, WeaponType: catalog.WeaponType, Constellation: item.Constellation, Level: item.Level})
	}
	seenWeaponIDs := make(map[string]bool, len(export.Weapons))
	for index, item := range export.Weapons {
		catalog := RecommendationWeaponByKey(item.Key)
		instanceID := strings.TrimSpace(item.GIGUID)
		if instanceID == "" || seenWeaponIDs[instanceID] {
			instanceID = fmt.Sprintf("snapshot-%d-weapon-%d", selected.ID, index)
			result.Warnings = append(result.Warnings, fmt.Sprintf("快照中的武器 %s 缺少或重复 gi_guid，已使用稳定实例编号 %s", catalog.Name, instanceID))
		}
		seenWeaponIDs[instanceID] = true
		result.Weapons = append(result.Weapons, RecommendationWeapon{InstanceID: instanceID, Key: item.Key, Name: catalog.Name, Type: catalog.Type, Level: item.Level, Refinement: item.Refinement, Rarity: item.Rarity, Location: strings.TrimSpace(item.Location), Unused: strings.TrimSpace(item.Location) == ""})
	}
	seenArtifactIDs := make(map[string]bool, len(export.Artifacts))
	for index, item := range export.Artifacts {
		catalog := RecommendationArtifactByKey(item.SetKey)
		instanceID := strings.TrimSpace(item.GIGUID)
		if instanceID == "" || seenArtifactIDs[instanceID] {
			instanceID = fmt.Sprintf("snapshot-%d-artifact-%d", selected.ID, index)
			result.Warnings = append(result.Warnings, fmt.Sprintf("快照中的圣遗物 %s 缺少或重复 gi_guid，已使用稳定实例编号 %s", catalog.Name, instanceID))
		}
		seenArtifactIDs[instanceID] = true
		stats := append([]RecommendationArtifactSubStat(nil), item.SubStats...)
		stats = append(stats, item.UnactivatedSubstats...)
		result.Artifacts = append(result.Artifacts, RecommendationArtifact{InstanceID: instanceID, Key: item.SetKey, Slot: item.SlotKey, SetName: catalog.Name, Rarity: item.Rarity, Level: item.Level, MainStat: combatPanelStatName(item.MainStatKey), SubStats: stats, Location: strings.TrimSpace(item.Location), Unused: strings.TrimSpace(item.Location) == ""})
	}
	weapons := make(map[string]*RecommendationWeapon, len(result.Weapons))
	for index := range result.Weapons {
		weapons[result.Weapons[index].Location] = &result.Weapons[index]
	}
	for index := range result.Characters {
		if weapon := weapons[result.Characters[index].Key]; weapon != nil {
			copyWeapon := *weapon
			result.Characters[index].Weapon = &copyWeapon
		}
	}
	return result, nil
}
