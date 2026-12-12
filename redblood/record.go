package redblood

import (
	"auto-bgi/autoLog"
	"auto-bgi/models"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	RedBloodEventHeal  = "heal"
	RedBloodEventDeath = "death"
	RedBloodSourceABGI = "abgi"
	RedBloodSourceBGI  = "bgi"

	defaultRedBloodStatsDays = 7
	unknownGroupName         = "未知配置组"
	unknownRouteName         = "未知路线"
)

type RuntimeStatus struct {
	Group string
	Route string
}

type RedBloodStatsSummary struct {
	TodayHeal   int `json:"today_heal"`
	TodayDeath  int `json:"today_death"`
	TotalHeal   int `json:"total_heal"`
	TotalDeath  int `json:"total_death"`
	RecordCount int `json:"record_count"`
}

type RedBloodDailyStats struct {
	Date       string `json:"date"`
	HealCount  int    `json:"heal_count"`
	DeathCount int    `json:"death_count"`
}

type RedBloodRouteStats struct {
	GroupName  string    `json:"group_name"`
	RouteName  string    `json:"route_name"`
	HealCount  int       `json:"heal_count"`
	DeathCount int       `json:"death_count"`
	LastTime   time.Time `json:"last_time"`
}

type RedBloodStats struct {
	Summary RedBloodStatsSummary    `json:"summary"`
	Daily   []RedBloodDailyStats    `json:"daily"`
	Routes  []RedBloodRouteStats    `json:"routes"`
	Records []models.RedBloodRecord `json:"records"`
}

func RecordHeal() error {
	return RecordHealFrom(RedBloodSourceABGI)
}

func RecordDeath() error {
	return RecordDeathFrom(RedBloodSourceABGI)
}

func RecordHealFrom(source string) error {
	return recordEvent(RedBloodEventHeal, 1, 0, source)
}

func RecordDeathFrom(source string) error {
	return recordEvent(RedBloodEventDeath, 0, 1, source)
}

func recordEvent(eventType string, healCount, deathCount int, source string) error {
	if models.DB == nil {
		err := fmt.Errorf("数据库未初始化")
		autoLog.Sugar.Warnf("红血记录失败: %v", err)
		return err
	}

	status := currentRuntimeStatus()
	record := models.RedBloodRecord{
		EventTime:  time.Now(),
		GroupName:  normalizeGroupName(status.Group),
		RouteName:  normalizeRouteName(status.Route),
		EventType:  eventType,
		Source:     normalizeSource(source),
		HealCount:  healCount,
		DeathCount: deathCount,
	}

	if err := models.DB.Create(&record).Error; err != nil {
		autoLog.Sugar.Warnf("红血记录写入失败: %v", err)
		return err
	}

	if err := cleanupExpiredRedBloodRecords(time.Now()); err != nil {
		autoLog.Sugar.Warnf("红血历史清理失败: %v", err)
	}
	return nil
}

func cleanupExpiredRedBloodRecords(now time.Time) error {
	if models.DB == nil {
		return fmt.Errorf("数据库未初始化")
	}

	cutoff := startOfLocalDay(now).AddDate(0, 0, -(defaultRedBloodStatsDays - 1))
	return models.DB.Where("event_time < ?", cutoff).Delete(&models.RedBloodRecord{}).Error
}

func RedBloodStatsHandler(c *gin.Context) {
	days := defaultRedBloodStatsDays
	if raw := strings.TrimSpace(c.Query("days")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "days 必须是数字"})
			return
		}
		days = parsed
	}
	source := normalizeSource(c.Query("source"))
	if source != "" && source != RedBloodSourceABGI && source != RedBloodSourceBGI {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "source 必须是 abgi 或 bgi"})
		return
	}

	stats, err := BuildRedBloodStatsForSource(days, time.Now(), source)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": stats})
}

func BuildRedBloodStats(days int, now time.Time) (RedBloodStats, error) {
	return BuildRedBloodStatsForSource(days, now, "")
}

func BuildRedBloodStatsForSource(days int, now time.Time, source string) (RedBloodStats, error) {
	if models.DB == nil {
		return RedBloodStats{}, fmt.Errorf("数据库未初始化")
	}

	if days <= 0 || days > defaultRedBloodStatsDays {
		days = defaultRedBloodStatsDays
	}

	rangeStart := startOfLocalDay(now).AddDate(0, 0, -(days - 1))
	todayStart := startOfLocalDay(now)

	if err := cleanupExpiredRedBloodRecords(now); err != nil {
		return RedBloodStats{}, err
	}

	var records []models.RedBloodRecord
	query := models.DB.Where("event_time >= ?", rangeStart)
	source = normalizeSource(source)
	if source != "" {
		query = query.Where("source = ?", source)
	}
	if err := query.
		Order("event_time ASC, id ASC").
		Find(&records).Error; err != nil {
		return RedBloodStats{}, err
	}

	stats := RedBloodStats{
		Daily: make([]RedBloodDailyStats, 0, days),
	}

	dailyByDate := make(map[string]*RedBloodDailyStats, days)
	for i := 0; i < days; i++ {
		day := rangeStart.AddDate(0, 0, i)
		key := day.Format("2006-01-02")
		stats.Daily = append(stats.Daily, RedBloodDailyStats{Date: key})
		dailyByDate[key] = &stats.Daily[len(stats.Daily)-1]
	}

	for _, record := range records {
		stats.Summary.TotalHeal += record.HealCount
		stats.Summary.TotalDeath += record.DeathCount
		stats.Summary.RecordCount++

		if !record.EventTime.Before(todayStart) {
			stats.Summary.TodayHeal += record.HealCount
			stats.Summary.TodayDeath += record.DeathCount
		}

		key := record.EventTime.In(time.Local).Format("2006-01-02")
		if daily := dailyByDate[key]; daily != nil {
			daily.HealCount += record.HealCount
			daily.DeathCount += record.DeathCount
		}
	}

	stats.Routes = buildRouteStats(records)

	recordQuery := models.DB.Where("event_time >= ?", rangeStart)
	if source != "" {
		recordQuery = recordQuery.Where("source = ?", source)
	}
	if err := recordQuery.
		Order("event_time DESC, id DESC").
		Find(&stats.Records).Error; err != nil {
		return RedBloodStats{}, err
	}

	return stats, nil
}

func buildRouteStats(records []models.RedBloodRecord) []RedBloodRouteStats {
	routeByKey := make(map[string]*RedBloodRouteStats)
	for _, record := range records {
		groupName := normalizeGroupName(record.GroupName)
		routeName := normalizeRouteName(record.RouteName)
		key := groupName + "\x00" + routeName
		route := routeByKey[key]
		if route == nil {
			route = &RedBloodRouteStats{
				GroupName: groupName,
				RouteName: routeName,
			}
			routeByKey[key] = route
		}
		route.HealCount += record.HealCount
		route.DeathCount += record.DeathCount
		if record.EventTime.After(route.LastTime) {
			route.LastTime = record.EventTime
		}
	}

	routes := make([]RedBloodRouteStats, 0, len(routeByKey))
	for _, route := range routeByKey {
		routes = append(routes, *route)
	}
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].DeathCount != routes[j].DeathCount {
			return routes[i].DeathCount > routes[j].DeathCount
		}
		if routes[i].HealCount != routes[j].HealCount {
			return routes[i].HealCount > routes[j].HealCount
		}
		return routes[i].LastTime.After(routes[j].LastTime)
	})
	return routes
}

func startOfLocalDay(t time.Time) time.Time {
	local := t.In(time.Local)
	y, m, d := local.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

func normalizeGroupName(group string) string {
	group = strings.TrimSpace(group)
	group = strings.TrimSuffix(group, "==(已经结束)")
	group = strings.TrimSpace(group)
	if group == "" || group == "未找到配置组" || group == "已经结束" {
		return unknownGroupName
	}
	return group
}

func normalizeRouteName(route string) string {
	route = strings.TrimSpace(route)
	if route == "" || route == "未找到地图追踪路线" || route == "已经结束" {
		return unknownRouteName
	}
	return route
}

func normalizeSource(source string) string {
	return strings.ToLower(strings.TrimSpace(source))
}
