package mysaccount

import (
	"errors"
	"net/http"
	"slices"
	"time"
)

// DiarySyncPlan 固定本轮可读月份与翻页节奏，国际服以服务器返回的月份为准。
type DiarySyncPlan struct {
	startedAt time.Time
	available []time.Time
	PageDelay time.Duration
}

// NewDiarySyncPlan 国服直接复用历史规则，国际服先查询官方当前月及可用月份。
func NewDiarySyncPlan(client *http.Client, cookie, uid, region string, now time.Time) (DiarySyncPlan, error) {
	plan := DiarySyncPlan{startedAt: now, PageDelay: 3 * time.Second}
	if !IsOverseasRegion(region) {
		return plan, nil
	}
	payload, err := requestDiary(client, osDiaryURL+"month_info", osDiaryQuery(uid, region, 2), cookie, uid, region)
	if err != nil {
		return DiarySyncPlan{}, err
	}
	// 未指定月份时 data_month 就是接口的当前月，跨年时选取离本地日期最近的年份。
	month := payload.Data.DataMonth
	if month < 1 || month > 12 {
		return DiarySyncPlan{}, errors.New("国际服札记月汇总缺少有效的数据月份")
	}
	year := now.Year()
	if month-int(now.Month()) > 6 {
		year--
	} else if int(now.Month())-month > 6 {
		year++
	}
	current := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, now.Location())
	// 按从新到旧的顺序记录官方开放的月份，实际请求范围由角色的同步起点决定。
	for back := 0; back < 3; back++ {
		candidate := current.AddDate(0, -back, 0)
		if slices.Contains(payload.Data.OptionalMonth, int(candidate.Month())) {
			plan.available = append(plan.available, candidate)
		}
	}
	if len(plan.available) == 0 {
		return DiarySyncPlan{}, errors.New("国际服札记月汇总没有可读的月份")
	}
	plan.PageDelay = 150 * time.Millisecond
	return plan, nil
}

// MonthsSince 将水位所在月一起重读，以逐笔身份去重处理同秒收益。
func (p DiarySyncPlan) MonthsSince(floor time.Time) []int {
	start := time.Date(floor.Year(), floor.Month(), 1, 0, 0, 0, 0, floor.Location())
	var months []int
	if len(p.available) != 0 {
		// 国际服月份带有归属年份，跨年后的同名月份不会与历史积压混淆。
		for _, month := range p.available {
			if !month.Before(start) {
				months = append(months, int(month.Month()))
			}
		}
		return months
	}
	// 国服保留从本月向前遍历至原水位的规则。
	cursor := time.Date(p.startedAt.Year(), p.startedAt.Month(), 1, 0, 0, 0, 0, p.startedAt.Location())
	for !cursor.Before(start) {
		months = append(months, int(cursor.Month()))
		cursor = cursor.AddDate(0, -1, 0)
	}
	return months
}

// HasNextPage 国服保留原有五十页上限；国际服短页收尾，截断须报错以保留原水位。
func (p DiarySyncPlan) HasNextPage(page, rows int) (bool, error) {
	if len(p.available) == 0 {
		return rows != 0 && page < 50, nil
	}
	if rows < 20 {
		return false, nil
	}
	if page >= 3000 {
		return false, errors.New("国际服札记单月已达 3000 页，保留原水位以便重试")
	}
	return true, nil
}
