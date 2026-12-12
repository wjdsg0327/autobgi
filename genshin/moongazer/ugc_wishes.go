package moongazer

import (
	"context"
	"database/sql"
	"strconv"
)

// ugcWishRows 按望月 v0.6.1 的顺序读取千星奇域颂愿；旧库尚未建表时返回空列表。
func (s *Store) ugcWishRows(ctx context.Context, tx *sql.Tx, uid int64) ([][]any, error) {
	result := make([][]any, 0)
	columns := s.tables["ugc_wishes"]
	if columns == nil {
		return result, nil
	}
	if err := columns.require("ugc_wishes", "uid", "id", "op_gacha_type", "item_id", "item_name", "rank", "time"); err != nil {
		return result, err
	}
	// 记录 ID 超出 JavaScript 安全整数范围，按字符串返回；物品编号与上游一样只接受 u32。
	rows, err := tx.QueryContext(ctx, `SELECT CAST(id AS TEXT),op_gacha_type,item_id,time,rank,item_name
		FROM ugc_wishes WHERE uid=? ORDER BY id`, uid)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, item, name string
		var op, at, rank int64
		if err := rows.Scan(&id, &op, &item, &at, &rank, &name); err != nil {
			return result, err
		}
		// 无法识别的物品保留原名并交给前端显示，避免库中新条目阻断整页读取。
		itemID, err := strconv.ParseUint(item, 10, 32)
		if err != nil {
			itemID = 0
		}
		result = append(result, []any{id, op, itemID, at, rank, name})
	}
	return result, rows.Err()
}
