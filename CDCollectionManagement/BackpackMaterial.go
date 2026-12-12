package CDCollectionManagement

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"auto-bgi/config"
)

var (
	ErrBackpackUnavailable = errors.New("背包信息获取失败")
	ErrMaterialNotFound    = errors.New("无法从文件夹名称识别材料")
	ErrMaterialAmbiguous   = errors.New("文件夹名称包含多个材料")
)

type BackpackMaterialResult struct {
	FolderName   string `json:"folderName"`
	MaterialName string `json:"materialName"`
	Count        int64  `json:"count"`
}

// QueryBackpackMaterialCount 使用默认角色背包，身份或接口失败时保留明确错误。
func QueryBackpackMaterialCount(folderName string) (BackpackMaterialResult, error) {
	_, _, materialCounts, err := config.DefaultBagInfo()
	if err != nil {
		return BackpackMaterialResult{}, fmt.Errorf("%w: %v", ErrBackpackUnavailable, err)
	}
	return backpackMaterialCountFromMap(folderName, materialCounts)
}

func backpackMaterialCountFromMap(folderName string, materialCounts map[string]int64) (BackpackMaterialResult, error) {
	folderName = strings.TrimSpace(folderName)
	if len(materialCounts) == 0 {
		return BackpackMaterialResult{}, ErrBackpackUnavailable
	}

	materialName, err := resolveFolderMaterialName(folderName, materialCounts)
	if err != nil {
		return BackpackMaterialResult{}, err
	}

	return BackpackMaterialResult{
		FolderName:   folderName,
		MaterialName: materialName,
		Count:        materialCounts[materialName],
	}, nil
}

func resolveFolderMaterialName(folderName string, materialCounts map[string]int64) (string, error) {
	folderName = strings.TrimSpace(folderName)
	if folderName == "" {
		return "", ErrMaterialNotFound
	}

	materialNames := make(map[string]struct{}, len(materialCounts))
	for materialName := range materialCounts {
		materialName = strings.TrimSpace(materialName)
		if materialName != "" {
			materialNames[materialName] = struct{}{}
		}
	}

	if _, ok := materialNames[folderName]; ok {
		return folderName, nil
	}
	if materialName, ok := exactMaterialAfterPrefix(folderName, materialNames); ok {
		return materialName, nil
	}

	segments := strings.FieldsFunc(folderName, isFolderMaterialSeparator)
	for i := len(segments) - 1; i >= 0; i-- {
		segment := strings.TrimSpace(segments[i])
		if _, ok := materialNames[segment]; ok {
			return segment, nil
		}
		if materialName, ok := exactMaterialAfterPrefix(segment, materialNames); ok {
			return materialName, nil
		}
	}

	matches := make([]string, 0)
	for materialName := range materialNames {
		if strings.Contains(folderName, materialName) {
			matches = append(matches, materialName)
		}
	}
	sort.Strings(matches)

	switch len(matches) {
	case 0:
		return "", fmt.Errorf("%w：%s", ErrMaterialNotFound, folderName)
	case 1:
		return matches[0], nil
	default:
		return "", fmt.Errorf("%w：%s", ErrMaterialAmbiguous, strings.Join(matches, "、"))
	}
}

func exactMaterialAfterPrefix(value string, materialNames map[string]struct{}) (string, bool) {
	if !strings.HasPrefix(value, "材料") {
		return "", false
	}
	candidate := strings.TrimLeftFunc(strings.TrimPrefix(value, "材料"), isFolderMaterialSeparator)
	candidate = strings.TrimSpace(candidate)
	_, ok := materialNames[candidate]
	return candidate, ok
}

func isFolderMaterialSeparator(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune("-_—–·/\\|:：()（）[]【】", r)
}
