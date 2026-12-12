package MysSignIn

import (
	"auto-bgi/genshin/mysaccount"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func writeManagerError(c *gin.Context, err error, fallbackStatus int) {
	status := fallbackStatus
	payload := gin.H{"status": "error", "message": err.Error()}
	var busy *BusyError
	var conflict *ConflictError
	switch {
	case errors.As(err, &busy):
		status = http.StatusConflict
		payload["activeBatchId"] = busy.BatchID
	case errors.As(err, &conflict):
		status = http.StatusConflict
	case errors.Is(err, gorm.ErrRecordNotFound):
		status = http.StatusNotFound
	}
	c.JSON(status, payload)
}

func managerForRequest(c *gin.Context) (*Manager, bool) {
	manager, err := DefaultManager()
	if err != nil {
		writeManagerError(c, err, http.StatusServiceUnavailable)
		return nil, false
	}
	return manager, true
}

func ListAccountsHandler(c *gin.Context) {
	manager, ok := managerForRequest(c)
	if !ok {
		return
	}
	accounts, err := manager.ListAccounts()
	if err != nil {
		writeManagerError(c, err, http.StatusInternalServerError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "accounts": accounts})
}

// DiaryStatusesHandler 只查询公开任务状态，不联网也不要求角色缓存完整。
func DiaryStatusesHandler(c *gin.Context) {
	manager, ok := managerForRequest(c)
	if !ok {
		return
	}
	manager.mu.RLock()
	records, err := manager.listRecords()
	manager.mu.RUnlock()
	if err != nil {
		writeManagerError(c, err, http.StatusInternalServerError)
		return
	}
	statuses := gin.H{}
	for _, record := range records {
		statuses[record.ID] = manager.diaryJobs.Statuses(record.ID)
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "accounts": statuses})
}

func CreateAccountHandler(c *gin.Context) {
	manager, ok := managerForRequest(c)
	if !ok {
		return
	}
	var request CreateAccountRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeManagerError(c, errors.New("参数格式错误"), http.StatusBadRequest)
		return
	}
	// 同时传入两种凭据来源时拒绝，避免保存与用户意图不一致。
	if request.LoginTicket != "" && request.LoginResult != "" {
		writeManagerError(c, errors.New("只能选择一种凭据来源"), http.StatusBadRequest)
		return
	}
	var account Account
	var err error
	if request.LoginTicket != "" {
		err = mysaccount.WithLoginTicket(request.LoginTicket, func(result string) error {
			request.LoginResult = result
			var saveErr error
			account, saveErr = manager.CreateAccount(request)
			return saveErr
		})
	} else {
		account, err = manager.CreateAccount(request)
	}
	if err != nil {
		writeManagerError(c, err, http.StatusBadRequest)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"status": "success", "account": account})
}

func UpdateAccountHandler(c *gin.Context) {
	manager, ok := managerForRequest(c)
	if !ok {
		return
	}
	var request UpdateAccountRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeManagerError(c, errors.New("参数格式错误"), http.StatusBadRequest)
		return
	}
	account, err := manager.UpdateAccount(c.Param("id"), request)
	if err != nil {
		writeManagerError(c, err, http.StatusBadRequest)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "account": account})
}

func UpdateCredentialsHandler(c *gin.Context) {
	manager, ok := managerForRequest(c)
	if !ok {
		return
	}
	var request UpdateCredentialsRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeManagerError(c, errors.New("参数格式错误"), http.StatusBadRequest)
		return
	}
	// 兑换成功才消费票据，账户校验失败仍可修正后重试。
	if request.LoginTicket != "" && request.LoginResult != "" {
		writeManagerError(c, errors.New("只能选择一种凭据来源"), http.StatusBadRequest)
		return
	}
	var account Account
	var err error
	if request.LoginTicket != "" {
		err = mysaccount.WithLoginTicket(request.LoginTicket, func(result string) error {
			var saveErr error
			// 标记国服扫码来源，交由账户服务在同一把锁内校验平台。
			account, saveErr = manager.updateCredentials(c.Param("id"), result, true)
			return saveErr
		})
	} else {
		account, err = manager.UpdateCredentials(c.Param("id"), request.LoginResult)
	}
	if err != nil {
		writeManagerError(c, err, http.StatusBadRequest)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "account": account})
}

func DeleteAccountHandler(c *gin.Context) {
	manager, ok := managerForRequest(c)
	if !ok {
		return
	}
	if err := manager.DeleteAccount(c.Param("id")); err != nil {
		writeManagerError(c, err, http.StatusInternalServerError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "账号已删除"})
}

func StartRunHandler(c *gin.Context) {
	manager, ok := managerForRequest(c)
	if !ok {
		return
	}
	var request StartRunRequest
	if err := c.ShouldBindJSON(&request); err != nil && !errors.Is(err, io.EOF) {
		writeManagerError(c, errors.New("参数格式错误"), http.StatusBadRequest)
		return
	}
	batchID, err := manager.StartAccounts(request.AccountIDs, "manual")
	if err != nil {
		writeManagerError(c, err, http.StatusBadRequest)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"status": StatusQueued, "batchId": batchID})
}

func GetRunHandler(c *gin.Context) {
	manager, ok := managerForRequest(c)
	if !ok {
		return
	}
	batch, err := manager.GetBatch(c.Param("batchId"))
	if err != nil {
		writeManagerError(c, err, http.StatusInternalServerError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "batch": batch})
}

func AccountLogsHandler(c *gin.Context) {
	manager, ok := managerForRequest(c)
	if !ok {
		return
	}
	logs, err := manager.AccountLogs(c.Param("id"))
	if err != nil {
		writeManagerError(c, err, http.StatusInternalServerError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "logs": logs})
}

// AccountRolesHandler 读取指定账户的角色缓存，不访问米游社。
func AccountRolesHandler(c *gin.Context) {
	manager, ok := managerForRequest(c)
	if !ok {
		return
	}
	roles, err := manager.RolesForAccount(c.Param("id"))
	if err != nil {
		writeManagerError(c, err, http.StatusInternalServerError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "accountId": roles.AccountID, "roles": roles.Roles, "updatedAt": roles.UpdatedAt})
}

// RefreshAccountRolesHandler 明确执行账户角色联网刷新。
func RefreshAccountRolesHandler(c *gin.Context) {
	manager, ok := managerForRequest(c)
	if !ok {
		return
	}
	roles, err := manager.RefreshRolesForAccount(c.Param("id"))
	if err != nil {
		writeManagerError(c, err, http.StatusBadRequest)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "accountId": roles.AccountID, "roles": roles.Roles, "updatedAt": roles.UpdatedAt})
}

// SyncBetterGIHandler 只在账户管理页点击时写入 BetterGI CK。
func SyncBetterGIHandler(c *gin.Context) {
	manager, ok := managerForRequest(c)
	if !ok {
		return
	}
	if err := manager.SyncBetterGI(c.Param("id")); err != nil {
		writeManagerError(c, err, http.StatusBadRequest)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "已同步该账户 CK 到 BetterGI"})
}

// LegacyImportPreviewHandler 展示旧配置来源的脱敏导入预览。
func LegacyImportPreviewHandler(c *gin.Context) {
	manager, ok := managerForRequest(c)
	if !ok {
		return
	}
	sources, err := manager.PreviewLegacyImport()
	if err != nil {
		writeManagerError(c, err, http.StatusInternalServerError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "sources": sources})
}

// LegacyImportHandler 执行前端明确选中的固定来源导入。
func LegacyImportHandler(c *gin.Context) {
	manager, ok := managerForRequest(c)
	if !ok {
		return
	}
	var request LegacyImportRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeManagerError(c, errors.New("参数格式错误"), http.StatusBadRequest)
		return
	}
	accounts, skipped, err := manager.ImportLegacySources(request.Sources)
	if err != nil {
		writeManagerError(c, err, http.StatusBadRequest)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "accounts": accounts, "skipped": skipped})
}

func LegacyStartHandler(c *gin.Context) {
	batchID, err := StartAll("legacy-http")
	if err != nil {
		writeManagerError(c, err, http.StatusBadRequest)
		return
	}
	// Keep HTTP 200 for callers of the historical endpoint, but make the new
	// asynchronous semantics explicit in the payload.
	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "米游社签到任务已启动", "batchId": batchID})
}

func RegisterRoutes(group *gin.RouterGroup) {
	registerRoutes(group.Group("/mys-sign"))
}

// RegisterAccountRoutes 注册新的统一账户地址，旧签到地址由 RegisterRoutes 保持兼容。
func RegisterAccountRoutes(group *gin.RouterGroup) {
	registerRoutes(group.Group("/mys"))
}

// registerRoutes 让新旧路径共享同一账户库和签到批次协议。
func registerRoutes(routes *gin.RouterGroup) {
	// 新旧账户路由共用唯一默认配置。
	routes.GET("/default-account", DefaultAccountHandler)
	routes.PUT("/default-account", SetDefaultAccountHandler)
	routes.DELETE("/default-account", ClearDefaultAccountHandler)
	routes.GET("/morale-status", DiaryStatusesHandler)
	routes.GET("/accounts", ListAccountsHandler)
	routes.POST("/accounts", CreateAccountHandler)
	routes.PATCH("/accounts/:id", UpdateAccountHandler)
	routes.PUT("/accounts/:id/credentials", UpdateCredentialsHandler)
	routes.DELETE("/accounts/:id", DeleteAccountHandler)
	routes.GET("/accounts/:id/logs", AccountLogsHandler)
	routes.GET("/accounts/:id/roles", AccountRolesHandler)
	routes.POST("/accounts/:id/roles", RefreshAccountRolesHandler)
	routes.POST("/accounts/:id/sync-bettergi", SyncBetterGIHandler)
	routes.GET("/legacy-import", LegacyImportPreviewHandler)
	routes.POST("/legacy-import", LegacyImportHandler)
	routes.POST("/runs", StartRunHandler)
	routes.GET("/runs/:batchId", GetRunHandler)
}
