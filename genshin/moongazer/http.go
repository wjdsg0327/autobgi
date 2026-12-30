package moongazer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// RegisterRoutes 保留独立使用时显式选择数据库或自动查找的读取方式。
func RegisterRoutes(authenticated *gin.RouterGroup) {
	registerDataRoutes(authenticated.Group("/moongazer"), nil)
}

// RegisterRoutesWithConfig 从 ABGI 的同一个数据库读取和保存项目目录，供所有浏览器共用。
func RegisterRoutesWithConfig(authenticated *gin.RouterGroup, db *sql.DB) {
	group := authenticated.Group("/moongazer")
	cfg := &projectConfig{db: db}
	// 最新背包只读取服务端配置的望月目录。
	group.GET("/inventory/latest", cfg.latestInventory())
	group.GET("/accounts", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		accounts, err := ListAccounts(c.Request.Context(), db)
		if err != nil {
			readError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"accounts": accounts})
	})
	group.GET("/config", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		dir, err := cfg.load(c.Request.Context())
		if err != nil {
			readError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"projectDir": dir})
	})
	group.PUT("/config", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var input struct {
			ProjectDir string `json:"projectDir"`
		}
		if err := c.ShouldBindJSON(&input); err != nil || strings.TrimSpace(input.ProjectDir) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请填写望月项目目录"})
			return
		}
		cfg.snapshots(c, input.ProjectDir, true)
	})
	// 客户端控制只挂在有共享配置的鉴权路由上，启动和关闭均要求明确的 POST 操作。
	group.GET("/process", cfg.process("status"))
	group.POST("/process/start", cfg.process("start"))
	group.POST("/process/stop", cfg.process("stop"))
	// 规划写入沿用望月客户端的 planner:<uid> 设置键，必须明确当前页面打开的数据源。
	group.PUT("/planner", cfg.savePlanner())
	group.PUT("/gear", cfg.accountDocumentWrite("gear", 2<<20))
	group.PUT("/materials", cfg.accountDocumentWrite("pinned-materials", 256<<10))
	group.PUT("/wishes/radiance", cfg.markRadiance())
	registerDataRoutes(group, cfg)
}

// process 从服务端保存的项目目录解析程序；页面传回的目录仅用于防止跨设备误操作。
func (cfg *projectConfig) process(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var input struct {
			ProjectDir string `json:"projectDir"`
		}
		if action != "status" && (c.ShouldBindJSON(&input) != nil || input.ProjectDir == "") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请刷新页面后再操作望月"})
			return
		}
		dir, running, err := cfg.controlDesktop(c.Request.Context(), action, input.ProjectDir)
		if err != nil {
			desktopError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"projectDir": dir, "running": running})
	}
}

// registerDataRoutes 使用同一套接口读取已配置的望月库，或用显式文件路径固定本次选择。
func registerDataRoutes(group *gin.RouterGroup, cfg *projectConfig) {
	group.GET("/snapshots", func(c *gin.Context) {
		cfg.snapshots(c, c.Query("path"), false)
	})
	// 负数快照编号对应客户端合并了增量后的最新状态，其他编号均为正整数。
	group.GET("/export", readByID(cfg, "id", true, (*Store).Export))
	group.GET("/batches", readByID(cfg, "session", false, (*Store).Batches))
	group.GET("/wishes", readByID(cfg, "uid", false, (*Store).Wishes))
	group.GET("/planner", readByID(cfg, "uid", false, (*Store).Planner))
	group.GET("/gear", readByID(cfg, "uid", false, (*Store).Gear))
	group.GET("/materials", readByID(cfg, "uid", false, (*Store).Materials))
	group.GET("/public-data/:dataset", publicDataHandler(cfg))
	group.GET("/tasks", readByID(cfg, "uid", false, (*Store).Tasks))
	// 提醒仅供总览展示，规则与客户端一样按账号读取。
	group.GET("/reminders", readByID(cfg, "uid", false, (*Store).Reminders))
	// 活动日历复用望月官方公告缓存，网络失败时继续显示已缓存的同区服公告。
	group.GET("/notices", readByID(cfg, "uid", false, (*Store).Notices))
	// 图片只按公告缓存中的映射读取，页面无法指定任意下载地址或本地文件。
	group.GET("/notice-image", func(c *gin.Context) {
		uid, err := strconv.ParseInt(c.Query("uid"), 10, 64)
		if err != nil || uid <= 0 {
			c.Status(http.StatusBadRequest)
			return
		}
		cfg.withStore(c, c.Query("path"), func(store *Store, _ string) {
			data, kind, err := store.NoticeImage(c.Request.Context(), uid, c.Query("file"))
			if err != nil {
				c.Status(http.StatusNotFound)
				return
			}
			c.Header("Cache-Control", "private, max-age=86400")
			c.Header("X-Content-Type-Options", "nosniff")
			c.Data(http.StatusOK, kind, data)
		})
	})
	// 图标直接使用与当前数据库配对的客户端缓存。
	group.GET("/icon", func(c *gin.Context) {
		cfg.withStore(c, c.Query("path"), func(store *Store, _ string) {
			file, err := store.IconFile(c.Query("name"))
			if err != nil {
				c.Status(http.StatusNotFound)
				return
			}
			c.Header("Cache-Control", "private, max-age=86400")
			c.File(file)
		})
	})
}

// snapshots 先读取选定库中的快照；只有设置操作校验成功时才更新 ABGI 的项目目录。
func (cfg *projectConfig) snapshots(c *gin.Context, path string, save bool) {
	c.Header("Cache-Control", "no-store")
	location, ok := cfg.location(c, path)
	if !ok {
		return
	}
	store, err := Open(c.Request.Context(), location)
	var result gin.H
	var dir string
	if err == nil {
		defer store.Close()
		ctx := c.Request.Context()
		data, err := store.Snapshots(ctx)
		if err != nil {
			readError(c, err)
			return
		}
		// 默认读取时返回原样保存的目录，旧配置中的 app-data 或数据库路径也能通过启停校验。
		dir = location
		if save || cfg == nil || path != "" {
			dir = store.projectDirectory(location)
		}
		// 只有导入祈愿的数据库也能打开祈愿页，祈愿表的局部错误不影响快照或目录设置。
		wishUID, err := store.fallbackWishUID(ctx, data)
		result = gin.H{"data": data, "path": store.Path, "projectDir": dir, "version": store.Version, "fallbackWishUid": wishUID}
		if err != nil {
			result["fallbackWishError"] = err.Error()
		}
	} else {
		// 首次启动前只有程序。已存在的损坏库、显式数据库读取和独立模式照常报告错误。
		if !errors.Is(err, errDatabaseMissing) || cfg == nil || (!save && path != "") {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		exe, exeErr := desktopExecutable(location)
		if exeErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": exeErr.Error()})
			return
		}
		dir = filepath.Dir(exe)
		// 轮询沿用已保存目录的拼写，避免目录联接或大小写变化误触发切库。
		if !save {
			dir = location
		}
		result = gin.H{"data": []Snapshot{}, "path": "", "projectDir": dir, "awaitingDatabase": true}
	}
	if save {
		// 无法安全转回目录的旧库仍可显式读取，避免保存后重新打开另一个同名库。
		if dir == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无法从项目目录重新定位同一数据库，请选择望月项目目录"})
			return
		}
		if err := cfg.save(c.Request.Context(), dir); err != nil {
			readError(c, fmt.Errorf("保存望月项目目录失败：%w", err))
			return
		}
	}
	c.JSON(http.StatusOK, result)
}

// withStore 优先使用指定路径；ABGI 的无路径请求必须已有共享目录，独立调用延续自动查找。
func (cfg *projectConfig) withStore(c *gin.Context, path string, read func(*Store, string)) {
	c.Header("Cache-Control", "no-store")
	path, ok := cfg.location(c, path)
	if !ok {
		return
	}
	store, err := Open(c.Request.Context(), path)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	defer store.Close()
	read(store, path)
}

// location 在请求没有显式选择时读取共享配置，将未配置与读取失败分别反馈给页面。
func (cfg *projectConfig) location(c *gin.Context, path string) (string, bool) {
	path = strings.TrimSpace(path)
	if path != "" || cfg == nil {
		return path, true
	}
	path, err := cfg.configuredDir(c.Request.Context())
	if err != nil {
		desktopError(c, err)
		return "", false
	}
	return path, true
}

// desktopError 保留目录错误、页面配置冲突及服务运行错误各自的 HTTP 状态和提示。
func desktopError(c *gin.Context, err error) {
	var invalidDir desktopDirectoryError
	switch {
	case errors.As(err, &invalidDir):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, errDesktopDirectoryChanged):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		readError(c, err)
	}
}

// readByID 先校验标识，再在请求的只读连接上获取对应账号、会话或快照。
func readByID[T any](cfg *projectConfig, key string, signed bool, read func(*Store, context.Context, int64) (T, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Query(key), 10, 64)
		if err != nil || id == 0 || (!signed && id < 0) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的望月查询参数 " + key})
			return
		}
		cfg.withStore(c, c.Query("path"), func(store *Store, _ string) {
			data, err := read(store, c.Request.Context(), id)
			if err != nil {
				readError(c, err)
				return
			}
			c.JSON(http.StatusOK, gin.H{"data": data})
		})
	}
}

// readError 保留具体读取错误，页面可区分读取失败与当前账号暂无记录。
func readError(c *gin.Context, err error) {
	c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
}
