package moongazer

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// errAccountDocumentInvalid 区分可由请求方修正的 JSON 校验错误。
var errAccountDocumentInvalid = errors.New("账号文档格式无效")

// saveAccountDocument 沿用规划文档的目录锁与实际文件核验，防止写入切换前的数据库。
func (cfg *projectConfig) saveAccountDocument(ctx context.Context, expectedPath string, uid int64, prefix string, maxBytes int, data json.RawMessage) (string, error) {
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
	if err := writeAccountDocument(ctx, configuredPath, uid, prefix, maxBytes, data); err != nil {
		return "", err
	}
	return configuredPath, nil
}

// writeAccountDocument 仅写入对象 JSON，并在事务中确认目标库已有兼容的 settings 表。
func writeAccountDocument(ctx context.Context, path string, uid int64, prefix string, maxBytes int, data []byte) error {
	data = bytes.TrimSpace(data)
	if uid <= 0 || len(data) == 0 || len(data) > maxBytes || data[0] != '{' || !json.Valid(data) {
		return errAccountDocumentInvalid
	}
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
		return errors.New("望月数据库缺少 settings 表")
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO settings (key,value) VALUES (?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, fmt.Sprintf("%s:%d", prefix, uid), string(data)); err != nil {
		return err
	}
	return tx.Commit()
}

// accountDocumentWrite 生成 gear、materials 等账号文档接口并保持统一响应。
func (cfg *projectConfig) accountDocumentWrite(prefix string, maxBytes int) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var input struct {
			UID  int64           `json:"uid"`
			Path string          `json:"path"`
			Data json.RawMessage `json:"data"`
		}
		if c.ShouldBindJSON(&input) != nil || input.UID <= 0 || strings.TrimSpace(input.Path) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "账号或数据源无效，请刷新页面后再试"})
			return
		}
		path, err := cfg.saveAccountDocument(c.Request.Context(), input.Path, input.UID, prefix, maxBytes, input.Data)
		if err != nil {
			if errors.Is(err, plannerSourceChanged) {
				c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
				return
			}
			var invalid desktopDirectoryError
			if errors.As(err, &invalid) {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			if errors.Is(err, errAccountDocumentInvalid) {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			readError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"uid": input.UID, "path": path})
	}
}

// markRadiance 成功响应返回 uid、id 和 changed；按上游 1/2/3 枚举写入并保护游戏确认值 1。
func (cfg *projectConfig) markRadiance() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var input struct {
			UID     int64  `json:"uid"`
			ID      string `json:"id"`
			Radiant *bool  `json:"radiant"`
			Path    string `json:"path"`
		}
		if c.ShouldBindJSON(&input) != nil || input.UID <= 0 || strings.TrimSpace(input.Path) == "" || input.ID == "" || (input.Radiant != nil && !*input.Radiant && input.ID == "0") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "捕获明光标记参数无效"})
			return
		}
		var id int64
		if _, err := fmt.Sscan(input.ID, &id); err != nil || id <= 0 || id == math.MaxInt64 || fmt.Sprint(id) != input.ID {
			c.JSON(http.StatusBadRequest, gin.H{"error": "祈愿记录 ID 无效"})
			return
		}
		value := 0
		if input.Radiant != nil {
			if *input.Radiant {
				value = 2
			} else {
				value = 3
			}
		}
		unlock, err := lockDesktop(c.Request.Context())
		if err != nil {
			readError(c, err)
			return
		}
		defer unlock()
		dir, err := cfg.configuredDir(c.Request.Context())
		if err != nil {
			desktopError(c, err)
			return
		}
		configured, err := databasePath(dir)
		expected, expectedErr := databasePath(input.Path)
		if err != nil || expectedErr != nil || !sameLocalFile(configured, expected) {
			c.JSON(http.StatusConflict, gin.H{"error": plannerSourceChanged.Error()})
			return
		}
		changed, err := writeRadianceMark(c.Request.Context(), configured, input.UID, id, value)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"uid": input.UID, "id": input.ID, "changed": changed})
	}
}

// writeRadianceMark 在即时事务中核对真实列并保留 radiance=1 的游戏确认值。
func writeRadianceMark(ctx context.Context, path string, uid, id int64, value int) (bool, error) {
	db, err := sql.Open("sqlite3", writableSQLiteDSN(path))
	if err != nil {
		return false, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx, "SELECT 1 FROM sqlite_master WHERE type='table' AND name='wishes'").Scan(&exists); err != nil {
		return false, errors.New("望月数据库缺少 wishes 表")
	}
	var radiance bool
	rows, err := tx.QueryContext(ctx, "PRAGMA table_info(wishes)")
	if err != nil {
		return false, err
	}
	for rows.Next() {
		var cid int
		var name, kind string
		var notnull, pk int
		var def any
		if err := rows.Scan(&cid, &name, &kind, &notnull, &def, &pk); err != nil {
			rows.Close()
			return false, err
		}
		if strings.EqualFold(name, "radiance") {
			radiance = true
		}
	}
	rows.Close()
	if !radiance {
		return false, errors.New("当前望月数据库版本缺少 wishes.radiance 字段，请使用望月 v0.8.4 或更新版本")
	}
	result, err := tx.ExecContext(ctx, "UPDATE wishes SET radiance=? WHERE uid=? AND id=? AND radiance != 1", value, uid, id)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return count > 0, nil
}
