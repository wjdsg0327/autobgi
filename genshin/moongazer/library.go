package moongazer

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
)

// 望月 v0.5.4 的简体中文、繁体中文、英语、日语和韩语物品名称表。同类重名取最低编号，角色仅收录可玩编号段。
//
//go:embed wish_item_ids.json
var wishItemIDs []byte

// 角色和武器分开索引，类型明确的记录只查对应的名称表。
type wishNames struct {
	Characters map[string]int64 `json:"Character"`
	Weapons    map[string]int64 `json:"Weapon"`
}

// 只在遇到没有编号的历史记录时解析内嵌词表。
var loadWishIDs = sync.OnceValues(func() (wishNames, error) {
	var items wishNames
	err := json.Unmarshal(wishItemIDs, &items)
	return items, err
})

// itemID 按望月的规则精确匹配原文。类型缺失或使用其他语言时，只采用类别唯一的名称。
func (items wishNames) itemID(kind, name string) int64 {
	switch kind {
	case "Character", "角色":
		return items.Characters[name]
	case "Weapon", "武器":
		return items.Weapons[name]
	}
	character, weapon := items.Characters[name], items.Weapons[name]
	if character == 0 {
		return weapon
	}
	if weapon == 0 {
		return character
	}
	return 0
}

// WishRecords 每行依次为祈愿 ID 字符串、卡池、物品编号、旧库星级、时间和原始名称。
type WishRecords struct {
	Records  [][]any  `json:"records"`
	Live     [][]any  `json:"live"`
	Radiance []string `json:"radiance"`
	// 千星奇域记录沿用望月的六元组格式，与普通祈愿分开统计保底。
	UGC      [][]any `json:"ugc"`
	ReadAt   *int64  `json:"readAt"`
	AutoRead bool    `json:"autoRead"`
}

// Wishes 按客户端的顺序读取指定 UID 的所有祈愿；旧数据库尚无祈愿表时返回空列表。
func (s *Store) Wishes(ctx context.Context, uid int64) (WishRecords, error) {
	result := WishRecords{Records: make([][]any, 0), Live: make([][]any, 0), Radiance: make([]string, 0), UGC: make([][]any, 0)}
	// 同一只读事务内取得祈愿明细和最后同步时间，避免客户端同步中途读到不同版本。
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	result.Records, err = s.wishRows(ctx, tx, uid)
	if err != nil {
		return result, err
	}
	result.UGC, err = s.ugcWishRows(ctx, tx, uid)
	if err != nil {
		return result, err
	}
	result.Radiance, err = s.radianceWishIDs(ctx, tx, uid)
	if err != nil {
		return result, err
	}
	result.Live, err = s.liveWishRows(ctx, tx, uid)
	if err != nil {
		return result, err
	}
	// 缺少设置表时仍可读取祈愿记录，自动读取开关和时间使用首次打开时的默认值。
	settings := s.tables["settings"]
	if settings == nil {
		return result, tx.Commit()
	}
	if err := settings.require("settings", "key", "value"); err != nil {
		return result, err
	}
	// 首次读取前和上游无法解析日期时，客户端都显示无上次同步时间。
	var saved string
	err = tx.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = ?", fmt.Sprintf("wishes.readAt:%d", uid)).Scan(&saved)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return result, err
	}
	if at, err := strconv.ParseInt(saved, 10, 64); err == nil {
		result.ReadAt = &at
	}
	// 祈愿页只展示客户端保存的全局自动读取开关，未配置时与望月一样关闭。
	err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM settings WHERE key='wishes.autoRead' AND value='true')").Scan(&result.AutoRead)
	if err != nil {
		return result, err
	}
	return result, tx.Commit()
}

// wishRows 读取普通祈愿，保留旧库星级和历史物品名称的兼容规则。
func (s *Store) wishRows(ctx context.Context, tx *sql.Tx, uid int64) ([][]any, error) {
	result := make([][]any, 0)
	wishes := s.tables["wishes"]
	if wishes == nil {
		return result, nil
	}
	if err := wishes.require("wishes", "uid", "id", "gacha_type", "time"); err != nil {
		return result, err
	}
	// 旧库没有物品编号列时，可以用名称查找，物品类型为可选提示。
	if !wishes["item_id"] && !wishes["name"] {
		return result, errors.New("望月数据库的 wishes 表缺少物品标识，需要 item_id 或 name 字段")
	}
	// 新版客户端由图鉴确定星级。保留六元组中的位置，用 JSON null 交给页面按物品编号匹配。
	query := fmt.Sprintf(`SELECT CAST(id AS TEXT), gacha_type, coalesce(%s,0), %s, time, coalesce(%s,''), coalesce(%s,'')
		FROM wishes WHERE uid = ? ORDER BY time, id`, wishes.columnOr("", "item_id", "NULL"), wishes.columnOr("", "rank", "NULL"),
		wishes.columnOr("", "name", "NULL"), wishes.columnOr("", "item_type", "NULL"))
	rows, err := tx.QueryContext(ctx, query, uid)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, kind string
		var pool, item, at int64
		// SQLite 的 INTEGER 或 NULL 原样放入结果，旧调用方仍可直接取整数星级。
		var rank any
		if err := rows.Scan(&id, &pool, &item, &rank, &at, &name, &kind); err != nil {
			return result, err
		}
		// 对历史祈愿只在返回时补全编号，保留原始名称供页面处理图鉴未知的物品。
		if item == 0 && name != "" {
			ids, err := loadWishIDs()
			if err != nil {
				return result, err
			}
			item = ids.itemID(kind, name)
		}
		result = append(result, []any{id, pool, item, rank, at, name})
	}
	if err := rows.Err(); err != nil {
		return result, err
	}
	return result, nil
}

// radianceWishIDs 读取被游戏标记为捕获辉光的正式祈愿 ID。
func (s *Store) radianceWishIDs(ctx context.Context, tx *sql.Tx, uid int64) ([]string, error) {
	result := make([]string, 0)
	columns := s.tables["wishes"]
	if columns == nil || !columns["radiance"] {
		return result, nil
	}
	if err := columns.require("wishes", "uid", "id", "time"); err != nil {
		return result, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT CAST(id AS TEXT) FROM wishes WHERE uid=? AND radiance != 0 ORDER BY time, id`, uid)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return result, err
		}
		result = append(result, id)
	}
	return result, rows.Err()
}

// liveWishRows 读取新库尚未对应正式记录的实时祈愿；旧库没有此表时返回空列表。
func (s *Store) liveWishRows(ctx context.Context, tx *sql.Tx, uid int64) ([][]any, error) {
	result := make([][]any, 0)
	columns := s.tables["live_wishes"]
	if columns == nil {
		return result, nil
	}
	if err := columns.require("live_wishes", "uid", "time", "gacha_type", "place", "item_id", "radiance"); err != nil {
		return result, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT gacha_type, item_id, time, place, radiance FROM live_wishes WHERE uid=? ORDER BY time, gacha_type, place`, uid)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var pool, item, at, place int64
		var radiance bool
		if err := rows.Scan(&pool, &item, &at, &place, &radiance); err != nil {
			return result, err
		}
		result = append(result, []any{pool, item, at, place, radiance})
	}
	return result, rows.Err()
}

// Planner 读取该账号已保存的养成计划，未设置时将空计划表示为 JSON null。
func (s *Store) Planner(ctx context.Context, uid int64) (json.RawMessage, error) {
	return s.accountDocument(ctx, "planner", uid)
}

// Tasks 读取总览里按账号保存的自定义事项和手动勾选记录。
func (s *Store) Tasks(ctx context.Context, uid int64) (json.RawMessage, error) {
	return s.accountDocument(ctx, "tasks", uid)
}

// Reminders 读取账号的提醒阈值与开关。
func (s *Store) Reminders(ctx context.Context, uid int64) (json.RawMessage, error) {
	return s.accountDocument(ctx, "reminders", uid)
}

// accountDocument 仅用于模块已知的账号键；旧版数据库与尚未保存过的账号均返回空。
func (s *Store) accountDocument(ctx context.Context, kind string, uid int64) (json.RawMessage, error) {
	settings := s.tables["settings"]
	if settings == nil {
		return nil, nil
	}
	if err := settings.require("settings", "key", "value"); err != nil {
		return nil, err
	}
	var saved []byte
	err := s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = ?", fmt.Sprintf("%s:%d", kind, uid)).Scan(&saved)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err == nil && !json.Valid(saved) {
		// 望月读取不到合法的提醒 JSON 时使用内置默认设置。
		if kind == "reminders" {
			return nil, nil
		}
		return nil, fmt.Errorf("该账号的望月配置 %s 数据格式有误", kind)
	}
	return saved, err
}

// 与望月一致，图标主名允许 1 至 128 个字母、数字或下划线；技能图标也使用这套命名。
var iconName = regexp.MustCompile(`^[A-Za-z0-9_]{1,128}$`)

// IconFile 返回望月已缓存的 PNG；缓存目录及文件解析链接后必须仍位于此数据库的预期位置。
func (s *Store) IconFile(name string) (string, error) {
	if !iconName.MatchString(name) || !filepath.IsLocal(name+".png") {
		return "", os.ErrNotExist
	}
	root, err := filepath.EvalSymlinks(filepath.Dir(s.Path))
	if err != nil {
		return "", err
	}
	expected := filepath.Join("cache", "icons", name+".png")
	resolved, err := filepath.EvalSymlinks(filepath.Join(root, expected))
	if err != nil {
		return "", err
	}
	// 排除跳转到缓存以外文件的符号链接和 Windows 目录联接。
	relative, err := filepath.Rel(root, resolved)
	if err != nil || relative != expected {
		return "", os.ErrNotExist
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		return "", os.ErrNotExist
	}
	return resolved, nil
}
