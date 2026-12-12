package menu

import (
	"auto-bgi/JsScript/BagScan"
	"auto-bgi/auth"
	"auto-bgi/config"
	ingredientflow "auto-bgi/genshin/ingredientflow"
	"auto-bgi/models"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// cookingProgressResponse 在纯计算结果外提供账户、快照与持久化版本。
type cookingProgressResponse struct {
	Account        *string                 `json:"account"`
	Snapshot       ingredientflow.Snapshot `json:"snapshot"`
	Revision       int64                   `json:"revision"`
	CatalogVersion string                  `json:"catalogVersion"`
	Plan           ingredientflow.Plan     `json:"plan"`
	ingredientflow.Result
}

// cookingProgressSaveRequest 同时校验配置版本和扫描快照，避免覆盖并发编辑或新扫描。
type cookingProgressSaveRequest struct {
	Revision   int64               `json:"revision"`
	SnapshotID string              `json:"snapshotId"`
	Plan       ingredientflow.Plan `json:"plan"`
}

// 版本冲突与数据服务不可用分别映射为明确的 HTTP 状态。
var (
	errCookingPlanConflict  = errors.New("料理计划已发生变化，请刷新后重新修改")
	errCookingDBUnavailable = errors.New("料理计划数据库尚未初始化")
)

// registerCookingProgressRoutes 挂接受登录保护的料理计划接口。
func registerCookingProgressRoutes(group *gin.RouterGroup) {
	group.GET("/cookingProgress", getCookingProgress)
	group.PUT("/cookingProgress/plan", saveCookingProgress)
}

// cookingCatalog 调用食材一条龙目录，不在宿主路由重复维护料理数据。
func cookingCatalog() []ingredientflow.Recipe {
	return ingredientflow.RecipeCatalog()
}

// resolveCookingAccount 区分未传账户、显式根账户和无账户，不允许悄悄切换丢失的账户。
func resolveCookingAccount(request *http.Request) (*string, error) {
	query, err := url.ParseQuery(request.URL.RawQuery)
	if err != nil {
		return nil, BagScan.ErrInvalidAccount
	}
	if values, exists := query["bagAccount"]; exists {
		if len(values) != 1 {
			return nil, BagScan.ErrInvalidAccount
		}
		return &values[0], nil
	}
	accounts, err := BagScan.Accounts(config.Cfg.BetterGIAddress)
	if err != nil {
		return nil, err
	}
	return BagScan.DefaultAccount(accounts), nil
}

// readCookingSnapshot 仅适配所选账户的最新扫描，数量解析失败保持未知。
func readCookingSnapshot(account *string) (ingredientflow.Snapshot, []ingredientflow.StockRecord, error) {
	if account == nil {
		return ingredientflow.Snapshot{}, []ingredientflow.StockRecord{}, nil
	}
	scanned, err := BagScan.LatestSnapshotAccount(config.Cfg.BetterGIAddress, *account)
	if err != nil {
		return ingredientflow.Snapshot{}, nil, err
	}
	stocks := make([]ingredientflow.StockRecord, 0, len(scanned.Records))
	for _, record := range scanned.Records {
		quantity, parseErr := strconv.ParseInt(record.Num, 10, 64)
		if parseErr != nil || quantity < 0 {
			continue
		}
		stocks = append(stocks, ingredientflow.StockRecord{Name: record.Cl, Category: record.Category, Quantity: quantity})
	}
	return ingredientflow.Snapshot{ID: scanned.ID, Time: scanned.Time}, stocks, nil
}

// readCookingPlan 读取现有计划，无记录时返回默认值而不产生数据库写入。
func readCookingPlan(userKey string, account *string, snapshot ingredientflow.Snapshot) (ingredientflow.Plan, int64, error) {
	plan := ingredientflow.DefaultPlan()
	if account == nil {
		return plan, 0, nil
	}
	if models.DB == nil {
		return ingredientflow.Plan{}, 0, errCookingDBUnavailable
	}
	var stored models.CookingProgressPlan
	err := models.DB.Where("user_key = ? AND account = ?", userKey, *account).Take(&stored).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		plan.InventorySnapshot = snapshot.ID
		return plan, 0, nil
	}
	if err != nil {
		return ingredientflow.Plan{}, 0, fmt.Errorf("读取料理计划失败: %w", err)
	}
	if err := json.Unmarshal([]byte(stored.PlanJSON), &plan); err != nil {
		return ingredientflow.Plan{}, 0, fmt.Errorf("料理计划内容无效: %w", err)
	}
	plan = ingredientflow.MergePlan(plan)
	// 新扫描只使人工库存失效，长期目标和参考参数继续保留。
	if plan.InventorySnapshot != snapshot.ID {
		plan.Inventory = map[string]int64{}
		plan.InventorySnapshot = snapshot.ID
	}
	return plan, stored.Revision, nil
}

// getCookingProgress 读取目录、最新扫描和当前用户计划后交给独立计算引擎。
func getCookingProgress(context *gin.Context) {
	account, err := resolveCookingAccount(context.Request)
	if err != nil {
		writeCookingError(context, err)
		return
	}
	snapshot, stocks, err := readCookingSnapshot(account)
	if err != nil {
		writeCookingError(context, err)
		return
	}
	plan, revision, err := readCookingPlan(auth.GetAuthUserKey(context), account, snapshot)
	if err != nil {
		writeCookingError(context, err)
		return
	}
	recipes := cookingCatalog()
	plan = ingredientflow.CompletePlan(recipes, plan)
	result, err := ingredientflow.Calculate(recipes, stocks, snapshot, plan)
	if err != nil {
		writeCookingError(context, fmt.Errorf("计算料理计划失败: %w", err))
		return
	}
	context.JSON(http.StatusOK, makeCookingResponse(account, snapshot, revision, plan, result))
}

// saveCookingProgress 先完整校验、计算，再通过版本条件更新一条账户计划。
func saveCookingProgress(context *gin.Context) {
	context.Request.Body = http.MaxBytesReader(context.Writer, context.Request.Body, 2<<20)
	var request cookingProgressSaveRequest
	decoder := json.NewDecoder(context.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"message": "料理计划参数无效", "error": err.Error()})
		return
	}
	// 单次请求只接受一个完整 JSON 对象，不吞掉尾随内容。
	if err := decoder.Decode(&struct{}{}); err != io.EOF || request.Revision < 0 || request.Revision == math.MaxInt64 {
		context.JSON(http.StatusBadRequest, gin.H{"message": "料理计划参数或版本不合法"})
		return
	}
	account, err := resolveCookingAccount(context.Request)
	if err != nil {
		writeCookingError(context, err)
		return
	}
	if account == nil {
		context.JSON(http.StatusBadRequest, gin.H{"message": "请先选择有扫描记录的账户"})
		return
	}
	snapshot, stocks, err := readCookingSnapshot(account)
	if err != nil {
		writeCookingError(context, err)
		return
	}
	if request.SnapshotID != snapshot.ID || (len(request.Plan.Inventory) > 0 && request.Plan.InventorySnapshot != snapshot.ID) {
		context.JSON(http.StatusConflict, gin.H{"message": "扫描记录已更新，请刷新后重新补录库存；原有目标和参数仍已保留"})
		return
	}
	request.Plan.InventorySnapshot = snapshot.ID
	recipes := cookingCatalog()
	// PUT 与 GET 使用相同的参考项补全规则，新增原料也能编辑参数，显式空值仍被保留。
	request.Plan = ingredientflow.CompletePlan(recipes, request.Plan)
	if err := ingredientflow.ValidatePlan(recipes, request.Plan); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"message": "料理计划校验失败", "error": err.Error()})
		return
	}
	result, err := ingredientflow.Calculate(recipes, stocks, snapshot, request.Plan)
	if err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"message": "料理计划计算失败", "error": err.Error()})
		return
	}
	// 已被扫描识别的库存只能只读，不能以人工值覆盖真实扫描。
	for _, item := range result.Items {
		if _, manual := request.Plan.Inventory[item.Key]; manual && item.ScannedInventory != nil {
			context.JSON(http.StatusBadRequest, gin.H{"message": "已识别的料理库存不能手动覆盖：" + item.Name})
			return
		}
	}
	for _, material := range result.Materials {
		if _, manual := request.Plan.Inventory[material.Key]; manual && material.ScannedInventory != nil {
			context.JSON(http.StatusBadRequest, gin.H{"message": "已识别的食材库存不能手动覆盖：" + material.Name})
			return
		}
	}
	// 计算期间若扫描文件已经更新，不将旧快照补录写入当前账户计划。
	latestSnapshot, _, err := readCookingSnapshot(account)
	if err != nil {
		writeCookingError(context, err)
		return
	}
	if latestSnapshot.ID != snapshot.ID {
		context.JSON(http.StatusConflict, gin.H{"message": "扫描记录已更新，请刷新后重新保存"})
		return
	}
	revision, err := persistCookingPlan(auth.GetAuthUserKey(context), *account, request.Revision, request.Plan)
	if err != nil {
		writeCookingError(context, err)
		return
	}
	context.JSON(http.StatusOK, makeCookingResponse(account, snapshot, revision, request.Plan, result))
}

// persistCookingPlan 使用唯一键和版本号实现原子更新，首次并发保存也不会覆盖他人修改。
func persistCookingPlan(userKey, account string, revision int64, plan ingredientflow.Plan) (int64, error) {
	if models.DB == nil {
		return 0, errCookingDBUnavailable
	}
	encoded, err := json.Marshal(plan)
	if err != nil {
		return 0, fmt.Errorf("编码料理计划失败: %w", err)
	}
	if revision == 0 {
		stored := models.CookingProgressPlan{UserKey: userKey, Account: account, Revision: 1, PlanJSON: string(encoded)}
		created := models.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&stored)
		if created.Error != nil {
			return 0, fmt.Errorf("创建料理计划失败: %w", created.Error)
		}
		if created.RowsAffected != 1 {
			return 0, errCookingPlanConflict
		}
		return 1, nil
	}
	updated := models.DB.Model(&models.CookingProgressPlan{}).
		Where("user_key = ? AND account = ? AND revision = ?", userKey, account, revision).
		Updates(map[string]interface{}{"plan_json": string(encoded), "revision": revision + 1})
	if updated.Error != nil {
		return 0, fmt.Errorf("保存料理计划失败: %w", updated.Error)
	}
	if updated.RowsAffected != 1 {
		return 0, errCookingPlanConflict
	}
	return revision + 1, nil
}

// makeCookingResponse 统一 GET 与 PUT 返回结构，确保保存后页面使用同一份计算结果。
func makeCookingResponse(account *string, snapshot ingredientflow.Snapshot, revision int64, plan ingredientflow.Plan, result ingredientflow.Result) cookingProgressResponse {
	return cookingProgressResponse{
		Account: account, Snapshot: snapshot, Revision: revision,
		CatalogVersion: ingredientflow.CookingRecipeDataUpdated + "/" + ingredientflow.ReferenceVersion,
		Plan:           plan, Result: result,
	}
}

// writeCookingError 保留账户参数错误与版本冲突的 HTTP 语义，不自动切换账户。
func writeCookingError(context *gin.Context, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, BagScan.ErrInvalidAccount):
		status = http.StatusBadRequest
	case errors.Is(err, BagScan.ErrAccountNotFound):
		status = http.StatusNotFound
	case errors.Is(err, errCookingPlanConflict):
		status = http.StatusConflict
	case errors.Is(err, errCookingDBUnavailable):
		status = http.StatusServiceUnavailable
	}
	context.JSON(status, gin.H{"message": err.Error()})
}
