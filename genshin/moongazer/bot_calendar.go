package moongazer

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// 和网页游戏日一致，按北京时间凌晨四点刷新。
var botZone = time.FixedZone("UTC+8", 8*3600)

// 月商店和剧诗每月一日刷新，深境螺旋每月十六日刷新。
func botMonth(now int64, day int) (int64, int64) {
	t := time.UnixMilli(now).In(botZone)
	start := time.Date(t.Year(), t.Month(), day, 4, 0, 0, 0, botZone)
	if start.After(t) {
		start = start.AddDate(0, -1, 0)
	}
	return start.UnixMilli(), start.AddDate(0, 1, 0).UnixMilli()
}

// 以网页 calendar.js 的维护时间为锚点，每六周进入下一版本。
func botVersionEnd(now int64) int64 {
	anchor := time.Date(2026, 11, 4, 6, 0, 0, 0, botZone).UnixMilli()
	const interval = 42 * botDay
	return now + interval - ((now-anchor)%interval+interval)%interval
}

// 公告和快照的活动名可能使用不同引号或空格。
func botEventKey(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || strings.ContainsRune("\"'「」『』“”‘’", r) {
			return -1
		}
		return unicode.ToLower(r)
	}, name)
}

// 用当期快照覆盖默认月周期，过期快照和仅有祈愿的账号使用游戏日历。
func (d *botCatalog) calendar(raw botSnapshot, notices []Notice, now int64) []string {
	type item struct {
		name     string
		at       int64
		upcoming bool
	}
	var items []item
	versionEnd := botVersionEnd(now)
	add := func(name string, start, end int64) {
		if end <= now || start >= end || start >= versionEnd {
			return
		}
		if start > now {
			items = append(items, item{name, start, true})
		} else {
			items = append(items, item{name, end, false})
		}
	}
	abyss := raw.Tasks.obj("abyss")
	start, end := botMonth(now, 16)
	if a, ok := abyss.ms("start"); ok && a <= now {
		if b, ok := abyss.ms("end"); ok && b > now {
			start, end = a, b
		}
	}
	add("深境螺旋", start, end)
	start, end = botMonth(now, 1)
	if at := d.Theater[raw.Endgame.obj("theater").count("season")] * 1000; at > now && at <= end {
		end = at
	}
	add("幻想真境剧诗", start, end)

	// 由每期的原始边界推导实战截止与下一期开启，空档期展示下一期。
	var begin, finish, opens int64
	var next botStygianSeason
	for _, season := range d.Stygian {
		start := season.Begin * 1000
		end := (season.End+1)*1000 - (8*24+6)*botHour - 1000
		nextStart := (season.End + 1) * 1000
		if start <= now && now < end && start > begin {
			begin, finish = start, end
		}
		if nextStart > now && (opens == 0 || nextStart < opens) {
			opens, next = nextStart, season
		}
	}
	for key, value := range raw.Events {
		id, err := strconv.ParseInt(key, 10, 64)
		event := botRecord(value)
		a, hasStart := event.ms("start")
		b, hasEnd := event.ms("end")
		if err != nil || !hasStart || !hasEnd || a >= b || b <= now || a >= versionEnd {
			continue
		}
		name := d.Events[id]
		if name == "-" {
			if a <= now && now < b {
				begin, finish = a, b
			}
			if finish == 0 && opens == 0 || (finish == 0 && a < opens) {
				begin, finish = a, b
			}
			continue
		}
		if name == "" {
			name = "活动 " + key
		}
		add(name, a, b)
	}
	// 爆发期持续十个游戏日，到第十一天凌晨四点结束。
	if finish > now {
		add("幽境危战", begin, finish)
		if begin <= now {
			add("幽境危战·爆发期", begin, min(finish, botDayStart(botGameDay(begin)+10)))
		}
	} else if opens > now {
		items = append(items, item{"幽境危战·" + next.Name, opens, true})
	}

	// 公告只补充未收录的活动，已有活动的起止时间以快照和图鉴为准。
	for _, n := range notices {
		name := strings.Join(strings.Fields(n.Name), " ")
		if n.Wish || name == "" || n.End <= now || n.Start >= versionEnd {
			continue
		}
		key := botEventKey(name)
		if slices.ContainsFunc(items, func(i item) bool {
			other := botEventKey(i.name)
			return key == other || (min(utf8.RuneCountInString(key), utf8.RuneCountInString(other)) >= 4 && (strings.Contains(key, other) || strings.Contains(other, key)))
		}) {
			continue
		}
		add(name, n.Start, n.End)
	}
	// 先展示最早结束的活动，再列出即将开始的活动，同一时间按名称稳定排序。
	slices.SortFunc(items, func(a, b item) int {
		if a.upcoming != b.upcoming {
			if a.upcoming {
				return 1
			}
			return -1
		}
		return cmp.Or(cmp.Compare(a.at, b.at), cmp.Compare(a.name, b.name))
	})
	lines := make([]string, 0, len(items))
	for _, i := range items {
		action := "结束"
		if i.upcoming {
			action = "开始"
		}
		lines = append(lines, i.name+"："+time.UnixMilli(i.at).In(botZone).Format("01-02 15:04")+" "+action)
	}
	return lines
}
