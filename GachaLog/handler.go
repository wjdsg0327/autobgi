package GachaLog

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"auto-bgi/MysSignIn"
	"auto-bgi/autoLog"
	"auto-bgi/models"

	"github.com/gin-gonic/gin"
)

func Sync(c *gin.Context) {
	var request SyncRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		respondError(c, http.StatusBadRequest, "INVALID_REQUEST", "请求参数无效")
		return
	}
	request.Source = strings.ToLower(strings.TrimSpace(request.Source))
	var wishURL string
	var err error
	switch request.Source {
	case "local":
		installPath, resolveErr := ResolveInstallPath()
		if resolveErr != nil {
			err = resolveErr
			break
		}
		wishURL, err = ExtractWishURL(installPath)
	case "url":
		// 小黑盒导出链接不含 authkey，保留其原始地址交给 UIGF 下载客户端处理。
		rawURL := strings.TrimSpace(request.URL)
		if isHeyboxExportURL(rawURL) {
			wishURL = rawURL
		} else {
			wishURL, err = cleanWishURL(rawURL)
		}
	case "mys":
		// 米游社来源通过账号和角色身份换取短期祈愿链接。
		request.AccountID = strings.TrimSpace(request.AccountID)
		request.UID = strings.TrimSpace(request.UID)
		if request.AccountID == "" || request.UID == "" {
			respondError(c, http.StatusBadRequest, "MYS_ACCOUNT_AND_UID_REQUIRED", "account_id 和 uid 不能为空")
			return
		}
		manager, managerErr := MysSignIn.DefaultManager()
		if managerErr != nil {
			respondError(c, http.StatusServiceUnavailable, "MYS_MANAGER_UNAVAILABLE", "米游社账户管理模块尚未就绪")
			return
		}
		wishURL, err = manager.ResolveGachaWishURL(c.Request.Context(), request.AccountID, request.UID, strings.TrimSpace(request.Region))
	default:
		respondError(c, http.StatusBadRequest, "INVALID_SOURCE", "source 仅支持 local、url 或 mys")
		return
	}
	request.URL = ""
	if err != nil {
		logKnownSyncError(request.Source, "read_source", err)
		respondKnownError(c, err)
		return
	}
	var client gachaClient
	if request.Source == "mys" {
		// 米游社管理器返回官方祈愿链接，直接使用分页客户端同步。
		client, err = NewHTTPClient(wishURL)
	} else if isHeyboxExportURL(wishURL) {
		// 小黑盒链接直接下载 UIGF JSON，转换为与官方接口相同的客户端。
		client, err = NewHeyboxClient(c.Request.Context(), wishURL)
	} else {
		// 官方祈愿链接继续走米游社分页接口。
		client, err = NewHTTPClient(wishURL)
	}
	wishURL = ""
	if err != nil {
		logKnownSyncError(request.Source, "create_client", err)
		respondKnownError(c, err)
		return
	}
	service := NewService(models.DB)
	result, err := service.Sync(c.Request.Context(), client)
	if err != nil {
		logGachaError("sync", 0, err)
		respondKnownError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": result})
}

func Accounts(c *gin.Context) {
	service := NewService(models.DB)
	accounts, err := service.Accounts()
	if err != nil {
		respondKnownError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": accounts})
}

func GetSummary(c *gin.Context) {
	uid := strings.TrimSpace(c.Query("uid"))
	if uid == "" {
		respondError(c, http.StatusBadRequest, "UID_REQUIRED", "uid 不能为空")
		return
	}
	pool, err := parseIntQuery(c, "pool", PoolAll)
	if err != nil || validatePool(pool) != nil {
		respondError(c, http.StatusBadRequest, "INVALID_POOL", "卡池参数无效")
		return
	}
	service := NewService(models.DB)
	summary, err := service.Summary(uid, pool)
	if err != nil {
		respondKnownError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": summary})
}

func Records(c *gin.Context) {
	query := RecordQuery{UID: strings.TrimSpace(c.Query("uid")), Page: 1, PageSize: 20}
	if query.UID == "" {
		respondError(c, http.StatusBadRequest, "UID_REQUIRED", "uid 不能为空")
		return
	}
	var err error
	if query.Pool, err = parseIntQuery(c, "pool", PoolAll); err != nil || validatePool(query.Pool) != nil {
		respondError(c, http.StatusBadRequest, "INVALID_POOL", "卡池参数无效")
		return
	}
	if query.Rank, err = parseIntQuery(c, "rank", 0); err != nil || (query.Rank != 0 && query.Rank != 3 && query.Rank != 4 && query.Rank != 5) {
		respondError(c, http.StatusBadRequest, "INVALID_RANK", "星级参数无效")
		return
	}
	if query.Page, err = parseIntQuery(c, "page", 1); err != nil || query.Page < 1 {
		respondError(c, http.StatusBadRequest, "INVALID_PAGE", "page 必须大于 0")
		return
	}
	if query.PageSize, err = parseIntQuery(c, "page_size", 20); err != nil || query.PageSize < 1 || query.PageSize > 100 {
		respondError(c, http.StatusBadRequest, "INVALID_PAGE_SIZE", "page_size 必须在 1 到 100 之间")
		return
	}
	query.Keyword = strings.TrimSpace(c.Query("keyword"))
	if len([]rune(query.Keyword)) > 100 {
		respondError(c, http.StatusBadRequest, "INVALID_KEYWORD", "名称关键词过长")
		return
	}
	service := NewService(models.DB)
	page, err := service.Records(query)
	if err != nil {
		respondKnownError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": page})
}

func parseIntQuery(c *gin.Context, name string, fallback int) (int, error) {
	value := strings.TrimSpace(c.Query(name))
	if value == "" {
		return fallback, nil
	}
	return strconv.Atoi(value)
}

func respondKnownError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		respondError(c, http.StatusRequestTimeout, "GACHA_REQUEST_CANCELED", "抽卡同步请求已取消或超时")
	case errors.Is(err, ErrInstallPathMissing):
		respondError(c, http.StatusNotFound, "INSTALL_PATH_MISSING", "BetterGI 未配置原神安装路径，且未检测到正在运行的原神，请修复路径或使用手动链接同步")
	case errors.Is(err, ErrInstallPathInvalid):
		respondError(c, http.StatusNotFound, "INSTALL_PATH_INVALID", "BetterGI 配置的原神安装路径已失效，且未检测到正在运行的原神，请修复路径或使用手动链接同步")
	case errors.Is(err, ErrCacheNotFound):
		respondError(c, http.StatusNotFound, "CACHE_NOT_FOUND", "未找到祈愿缓存，请先在游戏内打开一次祈愿历史并等待加载完成")
	case errors.Is(err, ErrWishURLNotFound):
		respondError(c, http.StatusUnprocessableEntity, "WISH_URL_NOT_FOUND", "缓存中没有有效祈愿链接，请在游戏内重新打开祈愿历史后重试")
	case errors.Is(err, ErrInvalidWishURL):
		respondError(c, http.StatusBadRequest, "INVALID_WISH_URL", "祈愿链接无效或缺少 authkey，请粘贴完整链接")
	case errors.Is(err, ErrNoWishData):
		respondError(c, http.StatusUnprocessableEntity, "NO_WISH_DATA", "当前链接没有可查询的抽卡记录")
	case errors.Is(err, ErrAccountNotFound):
		respondError(c, http.StatusNotFound, "ACCOUNT_NOT_FOUND", "未找到该 UID 的抽卡记录")
	default:
		var typed *gachaError
		if errors.As(err, &typed) {
			switch typed.Kind {
			case errorAuthkeyExpired:
				respondError(c, http.StatusUnprocessableEntity, "GACHA_AUTHKEY_EXPIRED", typed.Error())
			case errorUpstreamHTTP:
				respondError(c, http.StatusBadGateway, "GACHA_UPSTREAM_HTTP", typed.Error())
			case errorUpstreamNet:
				respondError(c, http.StatusBadGateway, "GACHA_NETWORK_ERROR", typed.Error())
			case errorResponse:
				respondError(c, http.StatusBadGateway, "GACHA_RESPONSE_INVALID", typed.Error())
			case errorRemoteAPI:
				respondError(c, http.StatusBadGateway, "GACHA_REMOTE_API", typed.Error())
			case errorUIDMismatch:
				respondError(c, http.StatusConflict, "GACHA_UID_MISMATCH", typed.Error())
			case errorDatabase:
				respondError(c, http.StatusInternalServerError, "DATABASE_ERROR", typed.Error())
			default:
				respondError(c, http.StatusBadGateway, "GACHA_SYNC_FAILED", safeGachaMessage(err))
			}
			return
		}
		respondError(c, http.StatusBadGateway, "GACHA_SYNC_FAILED", safeGachaMessage(err))
	}
}

func logKnownSyncError(source, stage string, err error) {
	if autoLog.Sugar == nil || err == nil {
		return
	}
	category := "unknown"
	switch {
	case errors.Is(err, ErrInstallPathMissing):
		category = "install_path_missing"
	case errors.Is(err, ErrInstallPathInvalid):
		category = "install_path_invalid"
	case errors.Is(err, ErrCacheNotFound):
		category = "cache_not_found"
	case errors.Is(err, ErrWishURLNotFound):
		category = "wish_url_not_found"
	case errors.Is(err, ErrInvalidWishURL):
		category = "invalid_wish_url"
	}
	if source == "local" && (errors.Is(err, ErrInstallPathMissing) || errors.Is(err, ErrInstallPathInvalid) || errors.Is(err, ErrCacheNotFound) || errors.Is(err, ErrWishURLNotFound)) {
		autoLog.Sugar.Infof("gacha sync source unavailable source=%s stage=%s kind=%s", source, stage, category)
		return
	}
	if category == "unknown" {
		// 未归类错误通常包含文件系统的具体原因；仅脱敏后写入日志，避免泄露 authkey 等查询参数。
		autoLog.Sugar.Warnf("gacha sync error source=%s stage=%s kind=%s detail=%s", source, stage, category, sanitizeSyncError(err.Error()))
		return
	}
	autoLog.Sugar.Warnf("gacha sync error source=%s stage=%s kind=%s", source, stage, category)
}

var sensitiveQueryValuePattern = regexp.MustCompile(`(?i)([?&](?:authkey|authkey_ver|sign|token|stoken|ltoken|cookie_token|login_ticket)=)[^&\s]+`)

// sanitizeSyncError 只遮蔽错误文本中的敏感查询参数值，保留文件占用、权限不足等定位信息。
func sanitizeSyncError(message string) string {
	return sensitiveQueryValuePattern.ReplaceAllString(message, `${1}[REDACTED]`)
}

func respondError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"code": status, "error_code": code, "error": message})
}
