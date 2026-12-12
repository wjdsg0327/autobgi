package CDCollectionManagement

import "auto-bgi/genshin/ingredientflow"

const (
	// 料理目录已集中到 ingredientflow；这些别名保持旧 API 和 JSON 结构不变。
	CookingRecipeSourceURL           = ingredientflow.CookingRecipeSourceURL
	CookingRecipeCorrectionSourceURL = ingredientflow.CookingRecipeCorrectionSourceURL
	CookingRecipeDataUpdated         = ingredientflow.CookingRecipeDataUpdated
	CookingRecipeTypeNormal          = ingredientflow.CookingRecipeTypeNormal
	CookingRecipeTypeSpecial         = ingredientflow.CookingRecipeTypeSpecial
)

// CookingIngredient 是旧包对食材配方类型的兼容别名，避免调用方同时迁移。
type CookingIngredient = ingredientflow.CookingIngredient

// CookingRecipe 是旧包对料理目录类型的兼容别名，真实数据只保留一份。
type CookingRecipe = ingredientflow.CookingRecipe

// CookingRecipeList 兼容旧目录访问，数据源位于 ingredientflow/catalog.go。
var CookingRecipeList = ingredientflow.CookingRecipeList

// FindCookingRecipeByName 保留旧包查询入口，统一委托到食材一条龙目录。
func FindCookingRecipeByName(name string) (CookingRecipe, bool) {
	return ingredientflow.FindCookingRecipeByName(name)
}
