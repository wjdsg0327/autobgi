package CDCollectionManagement

import (
	"auto-bgi/warehouse"
	"fmt"
	"strings"
)

const (
	CookingRouteStatusAdded   = "added"
	CookingRouteStatusExists  = "exists"
	CookingRouteStatusSkipped = "skipped"
	CookingRouteStatusFailed  = "failed"
)

type CookingRecipeCatalog struct {
	DataUpdated string          `json:"dataUpdated"`
	SourceURL   string          `json:"sourceUrl"`
	Recipes     []CookingRecipe `json:"recipes"`
}

type CookingRouteIngredient struct {
	Name           string                    `json:"name"`
	UnitAmount     int                       `json:"unitAmount"`
	RequiredAmount int                       `json:"requiredAmount"`
	RouteEligible  bool                      `json:"routeEligible"`
	SkipReason     string                    `json:"skipReason,omitempty"`
	Status         string                    `json:"status,omitempty"`
	Message        string                    `json:"message,omitempty"`
	Route          *AddMaterialPathingResult `json:"route,omitempty"`
}

type CookingRoutePlan struct {
	Recipe      CookingRecipe            `json:"recipe"`
	Servings    int                      `json:"servings"`
	Ingredients []CookingRouteIngredient `json:"ingredients"`
}

type AddCookingPathingResult struct {
	CookingRoutePlan
	AddedCount    int `json:"addedCount"`
	ExistingCount int `json:"existingCount"`
	SkippedCount  int `json:"skippedCount"`
	FailedCount   int `json:"failedCount"`
}

func GetCookingRecipeCatalog() CookingRecipeCatalog {
	return CookingRecipeCatalog{
		DataUpdated: CookingRecipeDataUpdated,
		SourceURL:   CookingRecipeSourceURL,
		Recipes:     CookingRecipeList,
	}
}

func BuildCookingRoutePlan(recipeName string, servings int) (CookingRoutePlan, error) {
	recipeName = strings.TrimSpace(recipeName)
	if recipeName == "" {
		return CookingRoutePlan{}, fmt.Errorf("料理名称不能为空")
	}
	if servings <= 0 || servings > 999 {
		return CookingRoutePlan{}, fmt.Errorf("料理份数必须在1到999之间")
	}

	recipe, ok := FindCookingRecipeByName(recipeName)
	if !ok {
		return CookingRoutePlan{}, fmt.Errorf("未找到料理: %s", recipeName)
	}

	ingredients := make([]CookingRouteIngredient, 0, len(recipe.Ingredients))
	for _, ingredient := range recipe.Ingredients {
		routeEligible, reason := cookingIngredientRouteEligibility(ingredient.Name)
		ingredients = append(ingredients, CookingRouteIngredient{
			Name:           ingredient.Name,
			UnitAmount:     ingredient.Amount,
			RequiredAmount: ingredient.Amount * servings,
			RouteEligible:  routeEligible,
			SkipReason:     reason,
		})
	}

	return CookingRoutePlan{
		Recipe:      recipe,
		Servings:    servings,
		Ingredients: ingredients,
	}, nil
}

func AddCookingPathingScripts(recipeName string, servings int) (AddCookingPathingResult, error) {
	plan, err := BuildCookingRoutePlan(recipeName, servings)
	if err != nil {
		return AddCookingPathingResult{}, err
	}

	result := AddCookingPathingResult{CookingRoutePlan: plan}
	var archive warehouse.HTTPPathingArchive
	archiveReady := false
	for _, ingredient := range result.Ingredients {
		if ingredient.RouteEligible {
			archiveReady = true
			break
		}
	}
	if archiveReady {
		archive, err = warehouse.OpenCachedHTTPPathingArchive()
		if err != nil {
			archive, err = warehouse.OpenHTTPPathingArchive()
		}
		if err != nil {
			message := fmt.Sprintf("打开路线缓存失败: %v", err)
			for index := range result.Ingredients {
				ingredient := &result.Ingredients[index]
				if !ingredient.RouteEligible {
					ingredient.Status = CookingRouteStatusSkipped
					ingredient.Message = ingredient.SkipReason
					result.SkippedCount++
					continue
				}
				ingredient.Status = CookingRouteStatusFailed
				ingredient.Message = message
				result.FailedCount++
			}
			return result, nil
		}
	}

	for index := range result.Ingredients {
		ingredient := &result.Ingredients[index]
		if !ingredient.RouteEligible {
			ingredient.Status = CookingRouteStatusSkipped
			ingredient.Message = ingredient.SkipReason
			result.SkippedCount++
			continue
		}

		cdItem, ok := FindCDDateItemByName(ingredient.Name)
		if !ok {
			ingredient.Status = CookingRouteStatusFailed
			ingredient.Message = "未找到对应的采集材料配置"
			result.FailedCount++
			continue
		}

		route, routeErr := addMaterialPathingScriptsWithArchive(
			archive,
			ingredient.Name,
			ingredient.RequiredAmount,
			cdItem,
			cookingRouteFolderName(plan.Recipe.Name, ingredient.Name),
		)
		if routeErr != nil {
			ingredient.Status = CookingRouteStatusFailed
			ingredient.Message = routeErr.Error()
			result.FailedCount++
			continue
		}

		ingredient.Route = &route
		if len(route.InstalledFiles) > 0 {
			ingredient.Status = CookingRouteStatusAdded
			ingredient.Message = fmt.Sprintf("新增%d条路线，覆盖%d个", len(route.InstalledFiles), route.SelectedTotal)
			result.AddedCount++
		} else {
			ingredient.Status = CookingRouteStatusExists
			ingredient.Message = fmt.Sprintf("所需路线已存在，覆盖%d个", route.SelectedTotal)
			result.ExistingCount++
		}
	}

	return result, nil
}

func cookingRouteFolderName(recipeName, materialName string) string {
	return strings.TrimSpace(recipeName) + "-" + strings.TrimSpace(materialName)
}

func cookingIngredientRouteEligibility(name string) (bool, string) {
	cdItem, ok := FindCDDateItemByName(name)
	if !ok {
		return false, "暂无采集CD配置，通常为加工食材或料理成品"
	}
	if cdItem.Category == CDCategoryShop {
		return false, "商店购买食材，无需添加采集路线"
	}
	if cdItem.Category == CDCategoryOther {
		return false, "该材料不使用普通采集路线"
	}
	return true, ""
}
