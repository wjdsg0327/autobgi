package moongazer

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
)

// 望月快照的可选字段按类型读取，避免把未读取的时间当成已经就绪。
type botObject map[string]any

func botRecord(v any) botObject            { m, _ := v.(map[string]any); return m }
func (o botObject) obj(k string) botObject { return botRecord(o[k]) }
func (o botObject) text(k string) string   { s, _ := o[k].(string); return s }
func (o botObject) list(k string) []any    { a, _ := o[k].([]any); return a }
func (o botObject) integer(k string) (int64, bool) {
	n, ok := o[k].(float64)
	return int64(n), ok && n == float64(int64(n))
}
func (o botObject) count(k string) int64 { n, _ := o.integer(k); return n }

// 原文和图鉴以秒计，快照采集时间、任务勾选有效期和报告统一以毫秒计。
func (o botObject) ms(k string) (int64, bool) { n, ok := o[k].(float64); return int64(n * 1000), ok }

const (
	botHour int64 = 3600000
	botDay        = 24 * botHour
	botWeek       = 7 * botDay
)

// 周本减半奖励的游戏固定上限。
const weeklyDiscounts int64 = 3

// 北京时间凌晨四点对应 UTC 前一天二十点。平移后可直接用 UTC 日历求游戏日和月初。
func botGameDay(at int64) int64   { return (at + 4*botHour) / botDay }
func botDayStart(day int64) int64 { return day*botDay - 4*botHour }

// 每次查询独立保存开关、推算基准及结果，不修改共享图鉴。
type botPending struct {
	*botCatalog
	settings              botObject
	now, taken, day, week int64
	lines                 []string
}

// 老版本仅保存部分开关，字段无效时逐项回退到网页端默认值。
func (p *botPending) enabled(key string) bool {
	if on, ok := p.settings.obj(key)["on"].(bool); ok {
		return on
	}
	switch key {
	case "resin", "commissions", "bosses", "transformer", "welkin", "abyss", "theater", "stygian":
		return true
	}
	return false
}

// 阈值包含到达时刻，截止时刻已经过期。
func (p *botPending) due(key string, end, lead int64) bool {
	if !p.enabled(key) || end <= p.now {
		return false
	}
	saved := p.settings.obj(key).obj("lead")
	if n := saved.count("n"); n >= 1 && n <= 99 {
		switch saved.text("unit") {
		case "hours":
			lead = n * botHour
		case "days":
			lead = n * botDay
		}
	}
	return end-p.now <= lead
}

// 数量上限按设置页校验，洞天宝钱另受当前账号容量限制。
func (p *botPending) amount(key string, fallback, limit int64) int64 {
	if n := p.settings.obj(key).count("amount"); n >= 1 && n <= limit {
		return n
	}
	return fallback
}

// 按提醒卡片顺序收集，空列表不放占位文字。
func (d *botCatalog) pending(raw botSnapshot, settings, tasks json.RawMessage, taken, now int64) []string {
	today := botGameDay(now)
	p := botPending{botCatalog: d, now: now, taken: taken, day: botDayStart(today), week: botDayStart(today - (today+3)%7), lines: []string{}}
	_ = json.Unmarshal(settings, &p.settings)
	p.daily(raw)
	p.challenges(raw)
	p.todo(raw, tasks)
	return p.lines
}

// 树脂从下一点恢复时间起每八分钟增加一点，缺少计时器时只采用已知数量。
func (p *botPending) daily(raw botSnapshot) {
	t := raw.Tasks
	if t == nil {
		return
	}
	if p.enabled("resin") {
		r := t.obj("resin")
		value := r.count("value")
		if r == nil && raw.Player.count("resin") >= 200 {
			value = raw.Player.count("resin")
		}
		if next, ok := r.ms("nextAt"); ok && value < 200 && next <= p.now {
			value = min(200, value+1+(p.now-next)/480000)
		}
		if value >= p.amount("resin", 160, 200) {
			p.lines = append(p.lines, fmt.Sprintf("原粹树脂 %d/200", value))
		}
	}
	// 跨日重置委托和领取状态，跨周重置周本次数。
	if c := t.obj("commissions"); c != nil && p.due("commissions", p.day+botDay, 4*botHour) {
		finished, total, claimed := c.count("finished"), c.count("total"), c["claimed"] == true
		if p.taken < p.day {
			finished, claimed = 0, false
		}
		if finished < total {
			p.lines = append(p.lines, fmt.Sprintf("每日委托 %d/%d", finished, total))
		} else if !claimed {
			p.lines = append(p.lines, "每日委托奖励未领取")
		}
	}
	if realm := t.obj("realm"); realm != nil && p.enabled("realm") {
		p.realm(realm, raw.Teapot.obj("comfort"))
	}
	if b := t.obj("weeklyBosses"); b != nil && p.due("bosses", p.week+botWeek, botDay) {
		left, limit := b.count("left"), b.count("limit")
		_, hasUsed := b.integer("used")
		if hasUsed {
			// 已有 used 字段的快照中，超出减半次数的 limit 表示已打第四个及以上周本。
			if limit > weeklyDiscounts {
				left, limit = 0, weeklyDiscounts
			}
		} else {
			// 旧快照缺少 used 时，先限制上限，且 left 字段实际保存已用次数。
			if limit > weeklyDiscounts {
				limit = weeklyDiscounts
			}
			left = limit - left
		}
		if p.taken < p.week {
			left = limit
		}
		left = max(0, left)
		if left > 0 {
			p.lines = append(p.lines, fmt.Sprintf("周本减半奖励剩余 %d 次", left))
		}
	}
	// 逐个提醒模式只计已完成的派遣，全部模式须等最后一队归来。
	if p.enabled("expeditions") {
		done, total := 0, 0
		for _, item := range t.list("expeditions") {
			if at, ok := botRecord(item).ms("doneAt"); ok {
				total++
				if at <= p.now {
					done++
				}
			}
		}
		if done > 0 && (done == total || p.settings.obj("expeditions")["each"] == true) {
			p.lines = append(p.lines, fmt.Sprintf("探索派遣可领取 %d/%d", done, total))
		}
	}
	// 质变仪需要完整冷却记录，月卡天数从采集当天的重置点起算。
	tr := t.obj("transformer")
	_, used := tr.ms("usedAt")
	if ready, ok := tr.ms("readyAt"); used && ok && ready <= p.now && p.enabled("transformer") {
		p.lines = append(p.lines, "参量质变仪已就绪")
	}
	days := t.obj("welkin").count("days")
	end := botDayStart(botGameDay(p.taken) + days)
	if days > 0 && p.due("welkin", end, 3*botDay) {
		p.lines = append(p.lines, fmt.Sprintf("空月祝福剩余 %d 天", (end-p.day)/botDay))
	}
}

// 选取所有布局中最高的仙力，按图鉴产速只累计完整小时。
func (p *botPending) realm(r, layouts botObject) {
	value, limit := r.count("value"), r.count("limit")
	if limit <= 0 {
		return
	}
	best := int64(-1)
	for _, entry := range layouts {
		layout := botRecord(entry)
		if layout == nil {
			continue
		}
		total := layout.count("mansion")
		for _, block := range layout.list("blocks") {
			n, _ := block.(float64)
			total += int64(n)
		}
		best = max(best, total)
	}
	for _, rate := range slices.Backward(p.RealmRates) {
		if best >= rate.Comfort {
			value = min(limit, value+max(0, p.now-p.taken)/botHour*rate.PerHour)
			break
		}
	}
	if value >= min(limit, p.amount("realm", 1600, 2400)) {
		p.lines = append(p.lines, fmt.Sprintf("洞天宝钱 %d/%d", value, limit))
	}
}

// 深境螺旋使用快照周期，幻想真境剧诗按记录的赛季查图鉴。
func (p *botPending) challenges(raw botSnapshot) {
	stars := func(key, name string, row botObject, end int64) {
		n, total := row.count("stars"), row.count("maxStars")
		if p.due(key, end, 2*botDay) && (total <= 0 || n < total) {
			p.lines = append(p.lines, name+"未满星")
		}
	}
	abyss := raw.Tasks.obj("abyss")
	start, hasStart := abyss.ms("start")
	if end, ok := abyss.ms("end"); ok && hasStart && start <= p.now {
		stars("abyss", "深境螺旋", abyss, end)
	}
	theater := raw.Endgame.obj("theater")
	if season, ok := theater.integer("season"); ok {
		endSeconds, known := p.Theater[season]
		if known && endSeconds*1000 > p.now {
			stars("theater", "幻想真境剧诗", theater, endSeconds*1000)
		}
	}
	// 按采集时刻锁定幽境赛季，避免旧快照跨期后误报新一期。空数组表示尚未挑战。
	records := raw.Endgame.obj("stygian").list("records")
	if records == nil {
		return
	}
	var season, end int64
	for id, period := range p.Stygian {
		at := (period.End+1)*1000 - (8*24+6)*botHour - 1000
		if at > p.taken && (end == 0 || at < end) {
			season, end = id, at
		}
	}
	if end == 0 {
		return
	}
	period := p.Stygian[season]
	begin := period.Begin * 1000
	// 活动原文提供有效期间时，以游戏实际活动时间决定提醒窗口。
	for key, value := range raw.Events {
		id, err := strconv.ParseInt(key, 10, 64)
		event := botRecord(value)
		a, hasA := event.ms("start")
		b, hasB := event.ms("end")
		if err == nil && p.Events[id] == "-" && hasA && hasB && a < b && a <= p.now && p.now < b {
			begin, end = a, b
			break
		}
	}
	// 间歇期不沿用上一期未完成记录。
	if begin > p.now || end <= p.now || !p.due("stygian", end, 2*botDay) {
		return
	}
	for _, entry := range records {
		r := botRecord(entry)
		fights := r.list("fights")
		if _, ok := r.ms("at"); !ok || r.count("season") != season || r.count("difficulty") < 5 || len(fights) == 0 {
			continue
		}
		if !slices.ContainsFunc(fights, func(v any) bool { return botRecord(v)["done"] != true }) {
			return
		}
	}
	p.lines = append(p.lines, "幽境危战尚未全部通过难度 5 或以上")
}
