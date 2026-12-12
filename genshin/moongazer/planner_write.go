package moongazer

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/gin-gonic/gin"
)

const maxPlannerDocumentBytes = 512 << 10

// plannerSourceChanged 表示页面打开的数据库已经被其他设备切换。
var plannerSourceChanged = errors.New("望月数据库已变更，请刷新规划后再保存")

// savePlanner 接收与望月客户端相同的规划文档，并按 UID 写入 settings 表。
func (cfg *projectConfig) savePlanner() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var input struct {
			UID  int64           `json:"uid"`
			Path string          `json:"path"`
			Data json.RawMessage `json:"data"`
		}
		if err := c.ShouldBindJSON(&input); err != nil || input.UID <= 0 || strings.TrimSpace(input.Path) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "规划账号或数据源无效，请刷新页面后再试"})
			return
		}
		input.Data = bytes.TrimSpace(input.Data)
		if len(input.Data) == 0 || len(input.Data) > maxPlannerDocumentBytes || input.Data[0] != '{' || !json.Valid(input.Data) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "规划数据格式无效"})
			return
		}
		path, err := cfg.savePlannerDocument(c.Request.Context(), input.Path, input.UID, input.Data)
		if err != nil {
			switch {
			case errors.Is(err, plannerSourceChanged):
				c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			default:
				var invalid desktopDirectoryError
				if errors.As(err, &invalid) {
					c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
					return
				}
				readError(c, err)
			}
			return
		}
		c.JSON(http.StatusOK, gin.H{"uid": input.UID, "path": path})
	}
}

// savePlannerDocument 在同一把共享锁内核对目录并写入，防止切换数据源期间落到旧数据库。
func (cfg *projectConfig) savePlannerDocument(ctx context.Context, expectedPath string, uid int64, data json.RawMessage) (string, error) {
	unlock, err := lockDesktop(ctx)
	if err != nil {
		return "", err
	}
	defer unlock()
	configured, err := cfg.configuredDir(ctx)
	if err != nil {
		return "", err
	}
	configuredPath, err := databasePath(configured)
	if err != nil {
		return "", desktopDirectoryError{err}
	}
	expected, err := databasePath(expectedPath)
	if err != nil || !sameLocalFile(configuredPath, expected) {
		return "", plannerSourceChanged
	}
	if err := writePlanner(ctx, configuredPath, uid, data); err != nil {
		return "", fmt.Errorf("保存望月规划失败：%w", err)
	}
	return configuredPath, nil
}

// sameLocalFile 比较数据库的实际文件，兼容大小写、短路径和项目目录写法。
func sameLocalFile(left, right string) bool {
	if left == right {
		return true
	}
	a, aErr := filepath.Abs(left)
	b, bErr := filepath.Abs(right)
	if aErr != nil || bErr != nil {
		return false
	}
	if strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) {
		return true
	}
	leftInfo, leftErr := os.Stat(a)
	rightInfo, rightErr := os.Stat(b)
	return leftErr == nil && rightErr == nil && os.SameFile(leftInfo, rightInfo)
}

// writePlanner 使用可写连接执行单条 upsert，不触碰望月的快照和祈愿数据。
func writePlanner(ctx context.Context, path string, uid int64, data []byte) error {
	db, err := sql.Open("sqlite3", writableSQLiteDSN(path))
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx, "SELECT 1 FROM sqlite_master WHERE type='table' AND lower(name)='settings' LIMIT 1").Scan(&exists); err != nil {
		return fmt.Errorf("望月数据库缺少 settings 表：%w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, fmt.Sprintf("planner:%d", uid), string(data)); err != nil {
		return err
	}
	return tx.Commit()
}

// writableSQLiteDSN 只打开已经定位到的数据库，禁止误创建新库。
func writableSQLiteDSN(path string) string {
	name := filepath.ToSlash(path)
	if runtime.GOOS == "windows" {
		name = "/" + name
	}
	query := url.Values{}
	query.Set("mode", "rw")
	query.Set("_query_only", "0")
	query.Set("_busy_timeout", "5000")
	return (&url.URL{Scheme: "file", Path: name, RawQuery: query.Encode()}).String()
}
