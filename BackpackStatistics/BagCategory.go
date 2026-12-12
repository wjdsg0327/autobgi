package BackpackStatistics

import (
	"auto-bgi/abgiConstant"
	"auto-bgi/config"
)

// GroupBagInfoByMaterialCategory regroups backpack items by the shared material
// category map. Items missing from the map stay in their original category.
func GroupBagInfoByMaterialCategory(bagInfo map[string][]config.ChildNode) map[string][]config.ChildNode {
	grouped := make(map[string][]config.ChildNode, len(bagInfo))

	for originalCategory, items := range bagInfo {
		if len(items) == 0 {
			grouped[originalCategory] = []config.ChildNode{}
			continue
		}

		for _, item := range items {
			category := originalCategory
			if mappedCategory, ok := abgiConstant.MaterialCategoryMap[item.Name]; ok && mappedCategory != "" {
				category = string(mappedCategory)
			}
			grouped[category] = append(grouped[category], item)
		}
	}

	return grouped
}
