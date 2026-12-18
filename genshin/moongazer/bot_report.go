package moongazer

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// BotAccount 是可供机器人切换的账号，只有祈愿时昵称可能为空。
type BotAccount struct {
	UID      int64
	Nickname string
}

// BotReport 保存查询时的统计结果，时间戳使用 Unix 毫秒，快照缺失时 Snapshot 为空。
type BotReport struct {
	BotAccount
	Snapshot      *Snapshot
	Budget        *BotBudget
	Reminders     []string
	Calendar      []string
	OtherAccounts []BotAccount
}

// 仅有祈愿记录的账号可能缺少昵称，标题下方仍显示实际 UID。
func (a BotAccount) displayName() string {
	if name := strings.TrimSpace(a.Nickname); name != "" {
		return name
	}
	return "未记录昵称"
}

// 两种消息共用资产列表，旧快照缺失的货币与实际余额为零分开展示。
func (r BotReport) assetOverview() string {
	if r.Snapshot == nil {
		return "暂无快照\n"
	}
	currency := func(value *int64) string {
		if value == nil {
			return "-"
		}
		return strconv.FormatInt(*value, 10)
	}
	// 快照时间以毫秒保存，按机器人所在时区显示。
	at := time.UnixMilli(r.Snapshot.TakenAt).Local().Format("2006-01-02 15:04")
	s := r.Snapshot.Summary
	return fmt.Sprintf("- 最近同步：%s\n- 原石：%s，摩拉：%s\n- 角色：%d，武器：%d，圣遗物：%d，材料：%d\n",
		at, currency(s.Primogems), currency(s.Mora), s.Characters, s.Weapons, s.Artifacts, s.Materials)
}

// 多账号时按查询顺序列出可切换的昵称与 UID。
func (r BotReport) otherAccountLabels() string {
	labels := make([]string, 0, len(r.OtherAccounts))
	for _, account := range r.OtherAccounts {
		labels = append(labels, account.label())
	}
	return strings.Join(labels, "、")
}

// FormatBotReportText 生成适合普通文本消息的简短报告。
func (r BotReport) FormatBotReportText() string {
	var b strings.Builder
	fmt.Fprintf(&b, "望月报告｜%s\nUID：%d\n资产概览：\n%s", r.displayName(), r.UID, r.assetOverview())
	if len(r.Reminders) == 0 {
		b.WriteString("提醒：暂无待办提醒\n")
	} else {
		b.WriteString("提醒：\n")
		for _, reminder := range r.Reminders {
			fmt.Fprintf(&b, "- %s\n", reminder)
		}
	}
	r.writeBudgetCalendar(&b, "", func(s string) string { return s })
	if len(r.OtherAccounts) > 0 {
		fmt.Fprintf(&b, "其他账号：%s\n发送“望月 <UID/昵称>”切换查询", r.otherAccountLabels())
	}
	return strings.TrimRight(b.String(), "\n")
}

// FormatBotReportMarkdown 生成 QQ Markdown，动态内容统一转义避免破坏消息结构。
func (r BotReport) FormatBotReportMarkdown() string {
	escape := func(s string) string { return strings.NewReplacer("\\", "\\\\", "|", "\\|", "`", "\\`").Replace(s) }
	var b strings.Builder
	fmt.Fprintf(&b, "# 望月报告\n\n**账号**：%s（`%d`）\n\n## 资产概览\n%s\n## 待办提醒\n", escape(r.displayName()), r.UID, r.assetOverview())
	if len(r.Reminders) == 0 {
		b.WriteString("暂无待办提醒\n")
	} else {
		for _, reminder := range r.Reminders {
			fmt.Fprintf(&b, "- %s\n", escape(reminder))
		}
	}
	r.writeBudgetCalendar(&b, "\n## ", escape)
	// 多账号时在日历下方显示切换提示。
	if len(r.OtherAccounts) > 0 {
		fmt.Fprintf(&b, "\n**其他账号**：%s\n\n发送 `望月 <UID/昵称>` 切换查询", escape(r.otherAccountLabels()))
	}
	return strings.TrimRight(b.String(), "\n")
}

// BuildBotReportText 是构建并格式化纯文本报告的便捷入口。
func BuildBotReportText(ctx context.Context, configDB *sql.DB, target string) (string, error) {
	report, err := BuildBotReport(ctx, configDB, target)
	if err != nil {
		return "", err
	}
	return report.FormatBotReportText(), nil
}

// BuildBotReportMarkdown 是构建并格式化 QQ Markdown 报告的便捷入口。
func BuildBotReportMarkdown(ctx context.Context, configDB *sql.DB, target string) (string, error) {
	report, err := BuildBotReport(ctx, configDB, target)
	if err != nil {
		return "", err
	}
	return report.FormatBotReportMarkdown(), nil
}

// 只嵌入网页端图鉴中日历和提醒需要的字段。
//
//go:generate go run bot_generate.go
//go:embed bot_data.json
var botDataJSON []byte

type botCatalog struct {
	RealmRates []struct{ Comfort, PerHour int64 }
	Theater    map[int64]int64
	Stygian    map[int64]botStygianSeason
	Events     map[int64]string
}

// botStygianSeason 对应新版 overview.json 中单期幽境危战数据。
type botStygianSeason struct {
	Begin   int64             `json:"begin"`
	End     int64             `json:"end"`
	Name    string            `json:"name"`
	Enemies []botStygianEnemy `json:"enemies"`
}

// botStygianEnemy 保存日历所需的敌人名称和图标。
type botStygianEnemy struct {
	Name string `json:"name"`
	Icon string `json:"icon"`
}

// 多次查询共享只读图鉴。
var loadBotCatalog = sync.OnceValues(func() (*botCatalog, error) {
	var data botCatalog
	err := json.Unmarshal(botDataJSON, &data)
	return &data, err
})

const botSetupHint = "请前往 ABGI 网页端“望月”页面配置项目目录并完成首次同步"

// BuildBotReport 使用 ABGI 配置库定位望月只读库，target 可为 UID、昵称或昵称片段。
func BuildBotReport(ctx context.Context, configDB *sql.DB, target string) (BotReport, error) {
	dir, err := (&projectConfig{db: configDB}).configuredDir(ctx)
	if err != nil {
		return BotReport{}, fmt.Errorf("%w，%s", err, botSetupHint)
	}
	store, err := Open(ctx, dir)
	if err != nil {
		return BotReport{}, fmt.Errorf("%w，%s", err, botSetupHint)
	}
	defer store.Close()
	accounts, err := store.botAccounts(ctx)
	if err != nil {
		return BotReport{}, err
	}
	if len(accounts) == 0 {
		return BotReport{}, errors.New("望月暂无账号数据，" + botSetupHint)
	}
	selected, err := selectBotAccount(accounts, strings.TrimSpace(target))
	if err != nil {
		return BotReport{}, err
	}
	r := BotReport{BotAccount: selected.BotAccount, Snapshot: selected.snapshot}
	for _, a := range accounts {
		if a.UID != r.UID {
			r.OtherAccounts = append(r.OtherAccounts, a.BotAccount)
		}
	}
	data, err := loadBotCatalog()
	if err != nil {
		return BotReport{}, fmt.Errorf("读取望月图鉴失败：%w", err)
	}
	// 公告优先复用缓存，刷新超时或失败时仍可根据图鉴生成日历。
	noticeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	notices, _ := store.Notices(noticeCtx, r.UID)
	cancel()
	now := time.Now().UnixMilli()
	r.Calendar = data.calendar(selected.raw, notices.Notices, now)
	// 只有最新快照的原文能用于推算当前日常状态。
	if r.Snapshot != nil && r.Snapshot.HasRaw {
		settings, err := store.Reminders(ctx, r.UID)
		if err != nil {
			return BotReport{}, err
		}
		tasks, err := store.Tasks(ctx, r.UID)
		if err != nil {
			return BotReport{}, err
		}
		r.Budget = selected.raw.budget(now)
		r.Reminders = data.pending(selected.raw, settings, tasks, r.Snapshot.TakenAt, now)
	}
	return r, nil
}

// 兼容 GOOD 背包和扩展材料字段，跳过角色、圣遗物等大数组。
type botSnapshot struct {
	Materials   botObject `json:"materials"`
	GIMaterials botObject `json:"gi_materials"`
	Player      botObject `json:"gi_player"`
	Tasks       botObject `json:"gi_tasks"`
	Teapot      botObject `json:"gi_teapot"`
	Endgame     botObject `json:"gi_endgame"`
	Events      botObject `json:"gi_events"`
}
type botCandidate struct {
	BotAccount
	snapshot *Snapshot
	raw      botSnapshot
}

// 快照按采集时间降序去重，只有祈愿的账号追加在末尾。无快照时首个 UID 与 fallbackWishUID 共用排序。
func (s *Store) botAccounts(ctx context.Context) ([]botCandidate, error) {
	snapshots, err := s.Snapshots(ctx)
	if err != nil {
		return nil, err
	}
	var accounts []botCandidate
	seen := map[int64]bool{}
	for i := range snapshots {
		snap := &snapshots[i]
		if snap.UID == nil || seen[*snap.UID] {
			continue
		}
		a := botCandidate{BotAccount: BotAccount{UID: *snap.UID}, snapshot: snap}
		if snap.HasRaw {
			raw, err := s.Export(ctx, snap.ID)
			if err != nil {
				return nil, err
			}
			// 列表查询后原文可能已被清理，避免误报零抽。
			if raw == nil {
				snap.HasRaw = false
			} else {
				if err = json.Unmarshal(raw, &a.raw); err != nil {
					return nil, fmt.Errorf("解析望月快照失败：%w", err)
				}
			}
			a.Nickname = strings.TrimSpace(a.raw.Player.text("nickname"))
		}
		accounts = append(accounts, a)
		seen[a.UID] = true
	}
	uids, err := s.wishUIDs(ctx, false)
	if err != nil {
		return nil, err
	}
	for _, uid := range uids {
		if !seen[uid] {
			accounts = append(accounts, botCandidate{BotAccount: BotAccount{UID: uid}})
		}
	}
	return accounts, nil
}

// UID 优先于昵称，昵称优先精确命中，同级多条结果请用户按 UID 消歧。
func selectBotAccount(accounts []botCandidate, target string) (botCandidate, error) {
	if target == "" {
		return accounts[0], nil
	}
	var exact, partial []botCandidate
	var labels []string
	for _, a := range accounts {
		if strconv.FormatInt(a.UID, 10) == target {
			return a, nil
		}
		labels = append(labels, a.label())
		if strings.EqualFold(a.Nickname, target) {
			exact = append(exact, a)
		} else if strings.Contains(strings.ToLower(a.Nickname), strings.ToLower(target)) {
			partial = append(partial, a)
		}
	}
	if len(exact) > 0 {
		partial = exact
	}
	if len(partial) == 1 {
		return partial[0], nil
	}
	reason := "未找到匹配的望月账号"
	if len(partial) > 1 {
		reason = "匹配到多个望月账号，请按 UID 查询"
	}
	return botCandidate{}, fmt.Errorf("%s，可用账号：%s", reason, strings.Join(labels, "、"))
}

// 账号列表对仅有 UID 的记录省略昵称。
func (a BotAccount) label() string { return strings.TrimSpace(fmt.Sprintf("%s %d", a.Nickname, a.UID)) }
