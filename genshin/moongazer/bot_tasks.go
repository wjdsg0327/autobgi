package moongazer

import (
	"cmp"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"
)

// 已读取的活动奖励及商店购买进度优先，关闭自动判断后才以勾选记录为准。
func (doc botObject) done(id string, start, now int64, known, complete bool) bool {
	if known && !slices.Contains(doc.list("manual"), any(id)) {
		return complete
	}
	period := strconv.FormatInt(botGameDay(start), 10)
	for _, entry := range doc.list("checks") {
		c := botRecord(entry)
		done, ok := c["done"].(bool)
		if !ok || c.text("taskId") != id || c.text("period") == "" {
			continue
		}
		until, expires := c.integer("until")
		if (expires && now < until) || (!expires && period == c.text("period")) {
			return done
		}
	}
	return false
}

// 固定任务按游戏周和游戏月重置，冒险等阶奖励没有截止时间。
func (p *botPending) todo(raw botSnapshot, tasks json.RawMessage) {
	var doc botObject
	_ = json.Unmarshal(tasks, &doc)
	for _, task := range []struct{ key, name string }{{"battlePass", "纪行每周任务"}, {"reputation", "声望任务"}} {
		if p.due(task.key, p.week+botWeek, botDay) && !doc.done(task.key, p.week, p.now, false, false) {
			p.lines = append(p.lines, task.name+"未完成")
		}
	}
	// 按平移后的日期求月初，避免月末加一个月跳过短月。
	date := time.UnixMilli(p.now + 4*botHour).UTC()
	first := time.Date(date.Year(), date.Month(), 1, 0, 0, 0, 0, time.UTC)
	if p.due("shop", first.AddDate(0, 1, 0).UnixMilli()-4*botHour, 3*botDay) {
		start := first.UnixMilli() - 4*botHour
		shop := raw.Tasks.obj("bargains")
		at, read := shop.ms("at")
		known, complete := false, true
		for _, entry := range shop.list("fates") {
			f := botRecord(entry)
			limit := f.count("limit")
			if _, ok := f["item"].(string); !read || !ok || limit <= 0 {
				continue
			}
			known = true
			if at < start || f.count("bought") < limit {
				complete = false
			}
		}
		if !doc.done("shop", start, p.now, known, complete) {
			p.lines = append(p.lines, "派蒙的小卖部兑换待确认")
		}
	}
	if p.enabled("events") {
		p.events(raw.Events, doc)
	}
	if p.enabled("custom") {
		p.custom(doc)
	}
}

// 仅统计进行中的短期活动，幽境危战已有独立挑战提醒。
func (p *botPending) events(events, doc botObject) {
	type event struct {
		id, end int64
		name    string
	}
	var pending []event
	for key, entry := range events {
		id, err := strconv.ParseInt(key, 10, 64)
		e := botRecord(entry)
		start, started := e.ms("start")
		end, valid := e.ms("end")
		if err != nil || !started || !valid || start > p.now || end-start > 120*botDay || !p.due("events", end, botDay) {
			continue
		}
		name := p.Events[id]
		if name == "-" {
			continue
		}
		if name == "" {
			name = "活动 " + key
		}
		// 有奖励计数时需要全部领取，无计数时允许手动完成。
		known, claimed := false, true
		for _, counter := range e.obj("progress") {
			if c := botRecord(counter); c != nil {
				known = true
				claimed = claimed && c["claimed"] == true
			}
		}
		if !doc.done("event:"+key, start, p.now, known, claimed) {
			pending = append(pending, event{id, end, name})
		}
	}
	// 同一截止时间按活动编号稳定排序。
	slices.SortFunc(pending, func(a, b event) int {
		if a.end != b.end {
			return cmp.Compare(a.end, b.end)
		}
		return cmp.Compare(a.id, b.id)
	})
	for _, e := range pending {
		p.lines = append(p.lines, e.name+"即将结束")
	}
}

// 按完成日循环的自定义任务在待办时没有截止时间，只提醒按开始日循环的任务。
func (p *botPending) custom(doc botObject) {
	today := botGameDay(p.now)
	seen := map[string]bool{}
	for _, entry := range doc.list("custom") {
		task := botRecord(entry)
		id, name := task.text("id"), strings.TrimSpace(task.text("name"))
		start, ok := task.integer("startDay")
		if !ok || id == "" || name == "" || seen[id] {
			continue
		}
		var every int64
		switch task.text("repeat") {
		case "daily":
			every = 1
		case "weekly":
			every = 7
		case "days":
			every = task.count("days")
			if every < 1 || every > 365 {
				continue
			}
		default:
			continue
		}
		anchor := task.text("anchor")
		if anchor != "start" && anchor != "done" {
			continue
		}
		seen[id] = true
		if anchor != "start" || today < start {
			continue
		}
		from := today - (today-start)%every
		if p.due("custom", botDayStart(from+every), 4*botHour) && !doc.done("custom:"+id, botDayStart(from), p.now, false, false) {
			p.lines = append(p.lines, name+"未完成")
		}
	}
}
