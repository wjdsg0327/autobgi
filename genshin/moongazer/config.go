package moongazer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// projectConfig 使用 ABGI 已打开的配置库，与只读的望月数据库分别连接。
type projectConfig struct {
	db *sql.DB
}

const projectDirKey = "moongazer.projectDir"

// load 仅读取 ABGI 配置，首次使用返回空目录，不要求望月客户端在线。
func (cfg *projectConfig) load(ctx context.Context) (string, error) {
	if cfg.db == nil {
		return "", errors.New("ABGI 配置数据库未就绪")
	}
	var dir string
	err := cfg.db.QueryRowContext(ctx, `SELECT auto_bgi_value FROM autoBgi_config
		WHERE auto_bgi_key = ? ORDER BY id LIMIT 1`, projectDirKey).Scan(&dir)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("读取望月项目目录失败：%w", err)
	}
	return dir, nil
}

// configuredDir 取得已保存的项目目录，供读取页面和客户端控制统一处理首次使用的情况。
func (cfg *projectConfig) configuredDir(ctx context.Context) (string, error) {
	dir, err := cfg.load(ctx)
	if err != nil {
		return "", err
	}
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", desktopDirectoryError{errors.New("请先设置望月项目目录")}
	}
	return dir, nil
}

// save 在同一个写事务中先更新再按需插入，无唯一索引时也允许多个页面同时首次保存。
func (cfg *projectConfig) save(ctx context.Context, dir string) error {
	unlock, err := lockDesktop(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	if cfg.db == nil {
		return errors.New("ABGI 配置数据库未就绪")
	}
	tx, err := cfg.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// 第一条语句直接获取 SQLite 写锁；后续事务在取得写锁后会看到已提交的配置。
	result, err := tx.ExecContext(ctx, "UPDATE autoBgi_config SET auto_bgi_value = ? WHERE auto_bgi_key = ?", dir, projectDirKey)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		if _, err := tx.ExecContext(ctx, "INSERT INTO autoBgi_config (auto_bgi_key, auto_bgi_value) VALUES (?, ?)", projectDirKey, dir); err != nil {
			return err
		}
	}
	return tx.Commit()
}
