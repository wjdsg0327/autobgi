package ingredientflow

// RecipeCatalog 将料理目录转换为进度计算引擎使用的统一配方结构。
//
// 料理原始目录和药剂参考目录都在 ingredientflow 内维护，宿主路由无需再依赖
// CDCollectionManagement，后续新增食材功能时只需维护本目录的数据与规则。
func RecipeCatalog() []Recipe {
	recipes := make([]Recipe, 0, len(CookingRecipeList)+16)
	for _, source := range CookingRecipeList {
		kind := "normal"
		if source.Type == CookingRecipeTypeSpecial {
			kind = "special"
		}
		ingredients := make([]Ingredient, 0, len(source.Ingredients))
		for _, ingredient := range source.Ingredients {
			ingredients = append(ingredients, Ingredient{
				Name:   ingredient.Name,
				Amount: int64(ingredient.Amount),
			})
		}
		recipes = append(recipes, Recipe{
			Name:         source.Name,
			Kind:         kind,
			Rarity:       source.Rarity,
			Category:     source.Category,
			Region:       source.Region,
			Version:      source.Version,
			Ingredients:  ingredients,
			BaseRecipe:   source.BaseRecipe,
			Character:    source.Character,
			OutputAmount: 1,
			Source:       CookingRecipeSourceURL,
		})
	}
	return append(recipes, PotionRecipes()...)
}
