package moongazer

import (
	"context"
	"fmt"
)

// tableColumns 记录当前数据库实际存在的列，小写键名与 SQLite 的字段名匹配规则一致。
type tableColumns map[string]bool

// readSchema 一次查出读取功能涉及的表和列，只要求每份望月库都使用的快照基础字段。
func (s *Store) readSchema(ctx context.Context) error {
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&s.Version); err != nil {
		return fmt.Errorf("无法读取望月数据库信息：%w", err)
	}
	// 从元数据中只取列名，包含可由 SQLite 计算的生成列。
	rows, err := s.db.QueryContext(ctx, `SELECT lower(t.name), lower(c.name) FROM sqlite_master t
		CROSS JOIN pragma_table_xinfo(t.name) c
		WHERE t.type='table' AND lower(t.name) IN ('snapshots','batches','wishes','ugc_wishes','live_wishes','settings')`)
	if err != nil {
		return fmt.Errorf("无法读取望月数据库表结构：%w", err)
	}
	defer rows.Close()
	s.tables = make(map[string]tableColumns)
	for rows.Next() {
		var table, column string
		if err := rows.Scan(&table, &column); err != nil {
			return err
		}
		if s.tables[table] == nil {
			s.tables[table] = make(tableColumns)
		}
		s.tables[table][column] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return s.tables["snapshots"].require("snapshots", "id", "taken_at", "imported_at", "source", "uid",
		"characters", "weapons", "artifacts", "materials", "mora", "primogems", "raw")
}

// require 指出查询缺少的具体表或字段，可选功能在实际使用时才检查其依赖。
func (c tableColumns) require(table string, names ...string) error {
	if c == nil {
		return fmt.Errorf("望月数据库缺少 %s 表", table)
	}
	for _, name := range names {
		if !c[name] {
			return fmt.Errorf("望月数据库的 %s 表缺少必需字段 %s", table, name)
		}
	}
	return nil
}

// columnOr 只拼接程序指定的列名、别名和缺省 SQL 表达式，供新旧结构共用同一结果格式。
func (c tableColumns) columnOr(prefix, name, fallback string) string {
	if c[name] {
		return prefix + name
	}
	return fallback
}
