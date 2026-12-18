package moongazer

import (
	"bytes"
	"compress/flate"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
)

// Snapshot 对应客户端历史选择器中的一行，时间均为 Unix 毫秒。
type Snapshot struct {
	ID          int64   `json:"id"`
	TakenAt     int64   `json:"takenAt"`
	ImportedAt  int64   `json:"importedAt"`
	ContentHash string  `json:"contentHash"`
	Source      string  `json:"source"`
	UID         *int64  `json:"uid"`
	Summary     Summary `json:"summary"`
	HasRaw      bool    `json:"hasRaw"`
	Review      bool    `json:"review"`
	Session     *int64  `json:"session"`
	Live        bool    `json:"live"`
}

// Summary 使用客户端存储的统计口径。旧快照里未知的货币与星级数量保留为 null。
type Summary struct {
	Characters int64  `json:"characters"`
	Weapons    int64  `json:"weapons"`
	Artifacts  int64  `json:"artifacts"`
	Artifacts4 *int64 `json:"artifacts4"`
	Artifacts3 *int64 `json:"artifacts3"`
	Materials  int64  `json:"materials"`
	Mora       *int64 `json:"mora"`
	Primogems  *int64 `json:"primogems"`
	Essence    *int64 `json:"essence"`
}

// Batch 是一次自动同步保存的变化清单，使用原始路径和字段值。
type Batch struct {
	ID      int64           `json:"id"`
	At      int64           `json:"at"`
	Changes json.RawMessage `json:"changes"`
}

// optionalCounts 让快照与批次使用相同的列顺序，缺少的星级计数或精华用 NULL 表示。
func (c tableColumns) optionalCounts(prefix string) string {
	return c.columnOr(prefix, "artifacts_4", "NULL") + "," + c.columnOr(prefix, "artifacts_3", "NULL") + "," + c.columnOr(prefix, "essence", "NULL")
}

// snapshotQuery 按实际表结构选择字段，仅在需要从旧版快照补算统计时读取压缩原文。
func (s *Store) snapshotQuery() (string, error) {
	snapshots := s.tables["snapshots"]
	legacyRaw := "NULL"
	if !snapshots["artifacts_4"] || !snapshots["artifacts_3"] || !snapshots["essence"] {
		legacyRaw = "raw"
	}
	// 直接使用库中保存的摘要作为变更标识；SQLite 的 hex(NULL) 是空字符串。
	query := fmt.Sprintf(`SELECT id,taken_at,imported_at,source,uid,characters,weapons,artifacts,
		materials,mora,primogems,%s,raw IS NOT NULL,%s,%s,hex(%s),%s FROM snapshots`,
		snapshots.optionalCounts(""), snapshots.columnOr("", "review", "0"), snapshots.columnOr("", "session", "NULL"),
		snapshots.columnOr("", "content_hash", "NULL"), legacyRaw)
	batches := s.tables["batches"]
	if !snapshots["session"] || batches == nil {
		return query, nil
	}
	if err := batches.require("batches", "id", "at", "session", "characters", "weapons", "artifacts", "materials", "mora", "primogems"); err != nil {
		return "", err
	}
	// 批次比同一会话的全部快照都新时才列出负 ID；只有可重放、可校验且基线仍在的批次才提供明细。
	hasRaw := "0"
	if batches["changes"] && batches["content_hash"] {
		hasRaw = `b.content_hash IS NOT NULL AND EXISTS(SELECT 1 FROM snapshots k
			WHERE k.session=b.session AND k.raw IS NOT NULL AND k.taken_at<=b.at)`
	}
	query += fmt.Sprintf(` UNION ALL SELECT -b.id,b.at,b.at,s.source,s.uid,b.characters,b.weapons,b.artifacts,
		b.materials,b.mora,b.primogems,%s,%s,0,b.session,hex(%s),NULL
		FROM (SELECT MAX(id) id FROM batches GROUP BY session) last
		JOIN batches b ON b.id=last.id JOIN snapshots s ON s.id=b.session
		JOIN (SELECT session,MAX(taken_at) taken_at FROM snapshots WHERE session IS NOT NULL GROUP BY session) n
		ON n.session=b.session WHERE b.at>n.taken_at`, batches.optionalCounts("b."), hasRaw, batches.columnOr("b.", "content_hash", "NULL"))
	return query, nil
}

// Snapshots 按采集时间和 ID 倒序读取；同一条 SQL 同时取得完整快照和更新的会话批次。
func (s *Store) Snapshots(ctx context.Context) ([]Snapshot, error) {
	query, err := s.snapshotQuery()
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, query+" ORDER BY 2 DESC,1 DESC")
	if err != nil {
		return nil, fmt.Errorf("查询望月快照失败：%w", err)
	}
	defer rows.Close()
	result := []Snapshot{}
	for rows.Next() {
		var r Snapshot
		var legacyRaw []byte
		v := &r.Summary
		if err := rows.Scan(&r.ID, &r.TakenAt, &r.ImportedAt, &r.Source, &r.UID, &v.Characters, &v.Weapons, &v.Artifacts,
			&v.Materials, &v.Mora, &v.Primogems, &v.Artifacts4, &v.Artifacts3, &v.Essence, &r.HasRaw, &r.Review, &r.Session,
			&r.ContentHash, &legacyRaw); err != nil {
			return nil, err
		}
		if legacyRaw != nil {
			v.completeLegacyCounts(legacyRaw, s.tables["snapshots"])
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

// fallbackWishUID 仅在所有快照都未记录账号时，按望月的 UID 升序选取首个有祈愿记录的账号。
func (s *Store) fallbackWishUID(ctx context.Context, snapshots []Snapshot) (*int64, error) {
	for _, snapshot := range snapshots {
		if snapshot.UID != nil {
			return nil, nil
		}
	}
	uids, err := s.wishUIDs(ctx, true)
	if err != nil || len(uids) == 0 {
		return nil, err
	}
	return &uids[0], nil
}

// wishUIDs 合并普通祈愿与千星奇域账号，页面回退只需要首个，机器人允许切换全部账号。
func (s *Store) wishUIDs(ctx context.Context, firstOnly bool) ([]int64, error) {
	var queries []string
	for _, table := range []string{"wishes", "ugc_wishes", "live_wishes"} {
		columns := s.tables[table]
		if columns == nil {
			continue
		}
		if err := columns.require(table, "uid"); err != nil {
			return nil, err
		}
		queries = append(queries, "SELECT DISTINCT uid FROM "+table+" WHERE uid > 0")
	}
	if len(queries) == 0 {
		return nil, nil
	}
	query := strings.Join(queries, " UNION ") + " ORDER BY uid"
	if firstOnly {
		query += " LIMIT 1"
	}
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("查询望月祈愿账号失败：%w", err)
	}
	defer rows.Close()
	var uids []int64
	for rows.Next() {
		var uid int64
		if err := rows.Scan(&uid); err != nil {
			return nil, err
		}
		uids = append(uids, uid)
	}
	return uids, rows.Err()
}

// completeLegacyCounts 复现望月 v2 迁移。有材料但未记录精华即为零，缺少材料或无法解析时保留未知。
func (s *Summary) completeLegacyCounts(compressed []byte, columns tableColumns) {
	raw, err := inflateJSON(compressed)
	if err != nil {
		return
	}
	var export struct {
		Format    string
		Version   int
		Leyline   json.RawMessage
		Player    json.RawMessage `json:"gi_player"`
		Artifacts []struct{ Rarity int }
		Materials map[string]int64
	}
	if json.Unmarshal(raw, &export) != nil || export.Format != "GOOD" || export.Version < 1 || export.Version > 3 ||
		(export.Leyline == nil && export.Player == nil) {
		return
	}
	var three, four int64
	for _, artifact := range export.Artifacts {
		switch artifact.Rarity {
		case 3:
			three++
		case 4:
			four++
		}
	}
	// 新旧字段混存时只补缺列；数据库明确保存的统计值（包括 NULL）优先。
	if !columns["artifacts_3"] {
		s.Artifacts3 = &three
	}
	if !columns["artifacts_4"] {
		s.Artifacts4 = &four
	}
	if !columns["essence"] && len(export.Materials) > 0 {
		essence := export.Materials["SanctifyingEssence"]
		s.Essence = &essence
	}
}

// inflateJSON 读取无 zlib 包头的 DEFLATE JSON，损坏或异常膨胀的数据给出明确错误。
func inflateJSON(compressed []byte) (json.RawMessage, error) {
	reader := flate.NewReader(bytes.NewReader(compressed))
	defer reader.Close()
	const maxSize = 64 << 20
	data, err := io.ReadAll(io.LimitReader(reader, maxSize+1))
	if err != nil {
		return nil, fmt.Errorf("望月数据解压失败：%w", err)
	}
	if len(data) > maxSize {
		return nil, errors.New("望月单条导出超过 64 MiB")
	}
	if !json.Valid(data) {
		return nil, errors.New("望月导出内容不是有效的 JSON")
	}
	return data, nil
}

// Export 读取选中的完整快照；只有统计摘要时返回 nil。负数 ID 代表一串变化后的最新状态。
func (s *Store) Export(ctx context.Context, id int64) (json.RawMessage, error) {
	if id < 0 {
		batches := s.tables["batches"]
		if !s.tables["snapshots"]["session"] || batches == nil || id == math.MinInt64 {
			return nil, nil
		}
		// 重放需要批次原文和目标摘要，缺字段时指出明细无法还原的实际原因。
		if err := batches.require("batches", "id", "session", "at", "changes", "content_hash"); err != nil {
			return nil, err
		}
		return s.rebuild(ctx, -id)
	}
	var raw []byte
	err := s.db.QueryRowContext(ctx, "SELECT raw FROM snapshots WHERE id=?", id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && raw == nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return inflateJSON(raw)
}

// Batches 读取一次登录的变化时间线，保存序号升序与客户端一致。
func (s *Store) Batches(ctx context.Context, session int64) ([]Batch, error) {
	result := []Batch{}
	columns := s.tables["batches"]
	if columns == nil {
		return result, nil
	}
	if err := columns.require("batches", "id", "at", "session", "changes"); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id,at,changes FROM batches WHERE session=? ORDER BY id", session)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var b Batch
		var data []byte
		if err := rows.Scan(&b.ID, &b.At, &data); err != nil {
			return nil, err
		}
		b.Changes, err = inflateJSON(data)
		if err != nil {
			return nil, err
		}
		result = append(result, b)
	}
	return result, rows.Err()
}
