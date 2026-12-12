package task

import (
	"auto-bgi/MysSignIn"
	"auto-bgi/autoLog"
	"auto-bgi/models"
	"errors"
	"github.com/gin-gonic/gin"
	"strings"
	"sync"
	"time"
)

// 摩拉读请求的压缩节流状态，避免同一时间窗口重复扫描全库。
var moraleCompactGate struct {
	sync.Mutex
	lastAttempt time.Time
}

// 自动归档最短触发间隔，失败时会清空时间戳允许立即重试。
const moraleCompactInterval = 30 * time.Second

// moraleIdentity 固定一次请求使用的账户和角色，旧请求也从账户中心解析默认身份。
type moraleIdentity struct {
	AccountID string
	UID       string
	Region    string
	Cookie    string
}

// resolveMoraleIdentity 读请求无需凭据，更新入口显式要求凭据；身份只解析一次。
func resolveMoraleIdentity(c *gin.Context, credentials ...bool) (moraleIdentity, error) {
	manager, err := MysSignIn.DefaultManager()
	if err != nil {
		return moraleIdentity{}, err
	}
	identity, err := manager.ResolveRequestIdentity(c.Request.URL.Query(), len(credentials) > 0 && credentials[0])
	if err != nil {
		return moraleIdentity{}, err
	}
	return moraleIdentity{AccountID: identity.AccountID, UID: identity.UID, Region: identity.Region, Cookie: identity.Cookie}, nil
}

func QueryMoraleRecord(c *gin.Context) {
	identity, err := resolveMoraleIdentity(c)
	if err != nil {
		autoLog.Sugar.Errorf("读取摩拉身份失败: %v", err)
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	dateQuery := c.Query("date")
	queryType, ok := normalizeMoraleQueryType(c.DefaultQuery("type", "day"))
	if !ok {
		c.JSON(400, gin.H{"error": "type 参数必须是 day、today、month 或 year"})
		return
	}
	detailQuery := c.Query("detail") == "1" || c.Query("detail") == "true"

	if dateQuery == "" {
		c.JSON(400, gin.H{"error": "必须传递 date 参数，格式如: 2026-01-03, 2026-01, 或 2026"})
		return
	}
	refreshHour, valid := moraleRefreshHour(c, queryType, dateQuery)
	if !valid {
		return
	}
	ensureMoraleRecordsCompacted()

	// 2. 定义返回结构
	type ResponseData struct {
		TargetDate  string                `json:"target_date"`
		TotalMorale int                   `json:"total_morale"`
		Items       []models.MoraleRecord `json:"items"`
	}
	var res ResponseData
	res.TargetDate = dateQuery
	uid := identity.UID

	items, total, err := queryMoraleRecordsWithRefresh(uid, queryType, dateQuery, detailQuery, refreshHour)
	if err != nil {
		if errors.Is(err, models.ErrMoraleArchiveIncomplete) {
			c.JSON(422, gin.H{"error": err.Error()})
			return
		}
		c.JSON(500, gin.H{"error": "查询摩拉记录失败", "details": err.Error()})
		return
	}
	res.Items = items
	res.TotalMorale = total

	// 6. 返回结果
	c.JSON(200, gin.H{
		"data": res,
	})
}

func QueryMoraleMonsterBook(c *gin.Context) {
	identity, err := resolveMoraleIdentity(c)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	ensureMoraleRecordsCompacted()
	book, err := models.QueryMoraleMonsterBook(identity.UID)
	if err != nil {
		c.JSON(500, gin.H{"error": "查询怪物击杀统计失败", "details": err.Error()})
		return
	}

	c.JSON(200, gin.H{
		"data": book,
	})
}

func QueryMoraleIncomeBook(c *gin.Context) {
	identity, err := resolveMoraleIdentity(c)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	queryType, ok := normalizeMoraleQueryType(c.DefaultQuery("type", "day"))
	if !ok {
		c.JSON(400, gin.H{"error": "type 参数必须是 day、today、month 或 year"})
		return
	}
	dateQuery := c.Query("date")
	if dateQuery == "" {
		switch queryType {
		case "day":
			dateQuery = time.Now().Format("2006-01-02")
		case "month":
			dateQuery = time.Now().Format("2006-01")
		case "year":
			dateQuery = time.Now().Format("2006")
		default:
			c.JSON(400, gin.H{"error": "type 参数必须是 day、month、year 或 today"})
			return
		}
	}
	refreshHour, valid := moraleRefreshHour(c, queryType, dateQuery)
	if !valid {
		return
	}

	ensureMoraleRecordsCompacted()
	items, _, err := queryMoraleRecordsWithRefresh(identity.UID, queryType, dateQuery, false, refreshHour)
	if err != nil {
		if errors.Is(err, models.ErrMoraleArchiveIncomplete) {
			c.JSON(422, gin.H{"error": err.Error()})
			return
		}
		c.JSON(500, gin.H{"error": "查询收益来源统计失败", "details": err.Error()})
		return
	}

	c.JSON(200, gin.H{
		"data": models.BuildMoraleIncomeBook(items, queryType, dateQuery),
	})
}

// moraleRefreshHour 兼容旧请求，仅允许日查询使用游戏刷新时间。
func moraleRefreshHour(c *gin.Context, queryType, date string) (int, bool) {
	switch c.DefaultQuery("refresh_hour", "0") {
	case "0":
		return 0, true
	case "4":
		if queryType != "day" {
			c.JSON(400, gin.H{"error": "4点刷新时间仅支持日查询"})
			return 0, false
		}
		// 兼容旧客户端的斜杠日期格式，同时保持后端按本地日期校验。
		normalizedDate := strings.ReplaceAll(strings.TrimSpace(date), "/", "-")
		parsed, err := time.ParseInLocation("2006-01-02", normalizedDate, time.Local)
		if err != nil || parsed.Format("2006-01-02") != normalizedDate {
			c.JSON(400, gin.H{"error": "日期格式必须为 YYYY-MM-DD"})
			return 0, false
		}
		return 4, true
	default:
		c.JSON(400, gin.H{"error": "refresh_hour 参数必须是 0 或 4"})
		return 0, false
	}
}

// queryMoraleRecordsWithRefresh 让账本和收益分类共享同一份刷新日明细。
func queryMoraleRecordsWithRefresh(uid, queryType, date string, detail bool, hour int) ([]models.MoraleRecord, int, error) {
	if hour == 4 {
		items, err := models.QueryMoraleRefreshDay(uid, date)
		return items, moraleItemsTotal(items), err
	}
	return queryMoraleRecords(uid, queryType, date, detail)
}

func normalizeMoraleQueryType(queryType string) (string, bool) {
	switch queryType {
	case "", "day", "today":
		return "day", true
	case "month", "year":
		return queryType, true
	default:
		return "", false
	}
}

func ensureMoraleRecordsCompacted() {
	// 接口读请求按时间窗口触发压缩，避免每次请求都重复扫描全库。
	now := time.Now()
	moraleCompactGate.Lock()
	if models.MoraleCompactionBusy() {
		moraleCompactGate.Unlock()
		return
	}
	if !moraleCompactGate.lastAttempt.IsZero() && now.Sub(moraleCompactGate.lastAttempt) < moraleCompactInterval {
		moraleCompactGate.Unlock()
		return
	}
	moraleCompactGate.lastAttempt = now
	moraleCompactGate.Unlock()
	if err := models.CompactMoraleRecords(); err != nil {
		// 压缩失败时允许下一次请求立即重试，避免节流窗口掩盖故障。
		moraleCompactGate.Lock()
		moraleCompactGate.lastAttempt = time.Time{}
		moraleCompactGate.Unlock()
		autoLog.Sugar.Warnf("摩拉记录自动归档失败:%v", err)
	}
}

func queryMoraleRecords(uid, queryType, dateQuery string, detailQuery bool) ([]models.MoraleRecord, int, error) {
	var items []models.MoraleRecord
	currentMonth := time.Now().Format("2006-01")
	currentDay := time.Now().Format("2006-01-02")

	switch queryType {
	case "day":
		if detailQuery {
			err := models.DB.Model(&models.MoraleRecord{}).
				Where("uid = ? AND time LIKE ? AND (record_type = ? OR record_type = '' OR record_type IS NULL)", uid, dateQuery+"%", models.MoraleRecordTypeDetail).
				Order("time DESC").
				Find(&items).Error
			if err != nil || len(items) > 0 {
				return finalizeMoraleQuery(items, err)
			}

			err = models.DB.Model(&models.MoraleRecord{}).
				Where("uid = ? AND record_type = ? AND (period = ? OR time LIKE ?)", uid, models.MoraleRecordTypeDay, dateQuery, dateQuery+"%").
				Order("time DESC").
				Find(&items).Error
			if err == nil && len(items) == 0 {
				// 月归档已清理日记录时，从 month.mark.days 恢复指定日期，保持历史日查询可用。
				items, err = queryMoraleArchivedMonthDay(uid, dateQuery)
			}
			return finalizeMoraleQuery(items, err)
		}

		err := models.DB.Model(&models.MoraleRecord{}).
			Where("uid = ? AND record_type = ? AND (period = ? OR time LIKE ?)", uid, models.MoraleRecordTypeDay, dateQuery, dateQuery+"%").
			Find(&items).Error
		if err != nil || len(items) > 0 {
			return finalizeMoraleQuery(items, err)
		}
		err = models.DB.Model(&models.MoraleRecord{}).
			Where("uid = ? AND time LIKE ? AND (record_type = ? OR record_type = '' OR record_type IS NULL)", uid, dateQuery+"%", models.MoraleRecordTypeDetail).
			Order("time DESC").
			Find(&items).Error
		if err == nil && len(items) == 0 {
			// 非明细查询同样回退到月归档中的 days，避免历史日期被压缩后变成空白。
			items, err = queryMoraleArchivedMonthDay(uid, dateQuery)
		}
		return finalizeMoraleQuery(items, err)
	case "month":
		if dateQuery < currentMonth {
			err := models.DB.Model(&models.MoraleRecord{}).
				Where("uid = ? AND record_type = ? AND (period = ? OR ((period = '' OR period IS NULL) AND time LIKE ?))",
					uid, models.MoraleRecordTypeMonth, dateQuery, dateQuery+"%").
				Order("CASE WHEN period = '' OR period IS NULL THEN time ELSE period END DESC").
				Find(&items).Error
			if err != nil || len(items) > 0 {
				return finalizeMoraleQuery(items, err)
			}
		}
		if dateQuery == currentMonth {
			// 当前月只把“今天 detail”叠到本月日汇总上；历史 detail 应先被归档，避免同一天重复统计。
			dayCondition := "(record_type = ? AND (period LIKE ? OR ((period = '' OR period IS NULL) AND time LIKE ?)) AND time < ?)"
			detailCondition := "(time LIKE ? AND (record_type = ? OR record_type = '' OR record_type IS NULL))"
			where := dayCondition + " OR " + detailCondition
			args := []interface{}{models.MoraleRecordTypeDay, dateQuery + "%", dateQuery + "%", currentDay + " 00:00:00", currentDay + "%", models.MoraleRecordTypeDetail}
			if models.MoraleCompactionBusy() {
				// 压缩并发时补读本月全部 detail，防止历史明细暂未归档而在当前月查询中消失。
				where = dayCondition + " OR " + detailCondition
				args = []interface{}{models.MoraleRecordTypeDay, dateQuery + "%", dateQuery + "%", currentDay + " 00:00:00", dateQuery + "%", models.MoraleRecordTypeDetail}
			}
			err := models.DB.Model(&models.MoraleRecord{}).
				Where("uid = ? AND ("+where+")", append([]interface{}{uid}, args...)...).
				Order("time DESC").
				Find(&items).Error
			return finalizeMoraleQuery(items, err)
		}
		err := models.DB.Model(&models.MoraleRecord{}).
			Where("uid = ? AND ((record_type = ? AND (period LIKE ? OR ((period = '' OR period IS NULL) AND time LIKE ?))) OR (time LIKE ? AND (record_type = ? OR record_type = '' OR record_type IS NULL)))",
				uid, models.MoraleRecordTypeDay, dateQuery+"%", dateQuery+"%", dateQuery+"%", models.MoraleRecordTypeDetail).
			Order("time DESC").
			Find(&items).Error
		return finalizeMoraleQuery(items, err)
	case "year":
		if dateQuery != time.Now().Format("2006") {
			err := models.DB.Model(&models.MoraleRecord{}).
				Where("uid = ? AND record_type = ? AND (period LIKE ? OR ((period = '' OR period IS NULL) AND time LIKE ?))",
					uid,
					models.MoraleRecordTypeMonth,
					dateQuery+"%",
					dateQuery+"%",
				).
				// period 为空的历史归档按 time 排序，保持月份倒序展示稳定。
				Order("CASE WHEN period = '' OR period IS NULL THEN time ELSE period END DESC").
				Find(&items).Error
			if err != nil || len(items) > 0 {
				return finalizeMoraleQuery(items, err)
			}
			// 旧数据只有日汇总或明细时，按年份回退读取，避免历史年度没有月归档就显示为空。
			err = models.DB.Model(&models.MoraleRecord{}).
				Where("uid = ? AND ((record_type = ? AND (period LIKE ? OR ((period = '' OR period IS NULL) AND time LIKE ?))) OR (time LIKE ? AND (record_type = ? OR record_type = '' OR record_type IS NULL)))",
					uid, models.MoraleRecordTypeDay, dateQuery+"%", dateQuery+"%", dateQuery+"%", models.MoraleRecordTypeDetail).
				Order("time DESC").
				Find(&items).Error
			return finalizeMoraleQuery(items, err)
		}
		monthCondition := "(record_type = ? AND (period LIKE ? OR ((period = '' OR period IS NULL) AND time LIKE ?)) AND (period < ? OR ((period = '' OR period IS NULL) AND time < ?)))"
		dayCondition := "(record_type = ? AND (period LIKE ? OR ((period = '' OR period IS NULL) AND time LIKE ?)) AND time >= ? AND time < ?)"
		detailCondition := "(time LIKE ? AND (record_type = ? OR record_type = '' OR record_type IS NULL))"
		where := monthCondition + " OR " + dayCondition + " OR " + detailCondition
		args := []interface{}{
			models.MoraleRecordTypeMonth, dateQuery + "%", dateQuery + "%", currentMonth, currentMonth + "-01 00:00:00",
			models.MoraleRecordTypeDay, dateQuery + "%", dateQuery + "%", currentMonth + "-01 00:00:00", currentDay + " 00:00:00",
			currentDay + "%", models.MoraleRecordTypeDetail,
		}
		if models.MoraleCompactionBusy() {
			// 压缩并发时补读本年度全部 detail，覆盖尚未形成 month/day 归档的历史记录。
			where = monthCondition + " OR " + dayCondition + " OR (time LIKE ? AND (record_type = ? OR record_type = '' OR record_type IS NULL))"
			args = append(args[:len(args)-2], dateQuery+"%", models.MoraleRecordTypeDetail)
		}
		err := models.DB.Model(&models.MoraleRecord{}).
			Where("uid = ? AND ("+where+")", append([]interface{}{uid}, args...)...).
			Order("time DESC").
			Find(&items).Error
		return finalizeMoraleQuery(items, err)
	default:
		err := models.DB.Model(&models.MoraleRecord{}).
			Where("uid = ? AND time LIKE ? AND (record_type = ? OR record_type = '' OR record_type IS NULL)", uid, dateQuery+"%", models.MoraleRecordTypeDetail).
			Order("time DESC").
			Find(&items).Error
		return finalizeMoraleQuery(items, err)
	}
}

// queryMoraleArchivedMonthDay 从月汇总备注中提取单日记录，兼容归档清理后的历史日期查询。
func queryMoraleArchivedMonthDay(uid, day string) ([]models.MoraleRecord, error) {
	if len(day) < 7 {
		return nil, nil
	}
	month := day[:7]
	var months []models.MoraleRecord
	err := models.DB.Model(&models.MoraleRecord{}).
		Where("uid = ? AND record_type = ? AND (period = ? OR ((period = '' OR period IS NULL) AND time LIKE ?))",
			uid, models.MoraleRecordTypeMonth, month, month+"%").
		Order("time DESC").
		Find(&months).Error
	if err != nil {
		return nil, err
	}
	result := make([]models.MoraleRecord, 0, 1)
	seen := make(map[string]struct{})
	for _, monthRecord := range months {
		dayRecord, ok := models.ExpandMoraleMonthDay(monthRecord, day)
		if !ok {
			continue
		}
		if _, exists := seen[dayRecord.Period]; exists {
			continue
		}
		seen[dayRecord.Period] = struct{}{}
		result = append(result, dayRecord)
	}
	return result, nil
}

// finalizeMoraleQuery 统一处理压缩并发下的明细去重和总额计算，保证接口与前端主台账口径一致。
func finalizeMoraleQuery(items []models.MoraleRecord, err error) ([]models.MoraleRecord, int, error) {
	if err != nil {
		return items, 0, err
	}
	items = models.DeduplicateMoraleRecords(items)
	return items, moraleItemsTotal(items), nil
}

func moraleItemsTotal(items []models.MoraleRecord) int {
	total := 0
	for _, item := range items {
		total += item.Num
	}
	return total
}

// 更新摩拉记录
func UpdateMoraleRecord(c *gin.Context) {
	identity, err := resolveMoraleIdentity(c, true)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	// 无参数旧调用也已解析为默认账户快照，不能执行中再次读取默认设置。
	result := RankWithResultForAccount(identity.AccountID, identity.Cookie, identity.UID, identity.Region)
	c.JSON(200, gin.H{
		"message": result.Message,
		"data":    result,
	})

}
