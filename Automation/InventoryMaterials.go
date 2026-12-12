package Automation

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"auto-bgi/JsScript/BagScan"
	"auto-bgi/JsScript/TeyvatNotebook"
	"auto-bgi/MysSignIn"
	"auto-bgi/config"
	domain "auto-bgi/genshin/automation"
	"github.com/gin-gonic/gin"
)

// bagScanRootID 使用不能作为 Windows 账户目录名的标识，区分显式选择的根账号和未选择。
const bagScanRootID = ":root:"

// bagScanAccountID 把脚本的根目录映射为可保存的显式账号，命名目录沿用原标识。
func bagScanAccountID(account string) string {
	if account == "" {
		return bagScanRootID
	}
	return account
}

// inventoryMaterialsHandler 只加载当前条件选择的身份，一次返回可在浏览器本地检索的同一批库存。
func inventoryMaterialsHandler(c *gin.Context) {
	var counts map[string]int64
	// 名称可以来自识别失败的扫描行、记事本观测或游戏材料目录，只有明确数量参与条件判断。
	names := make(map[string]struct{})
	var err error
	account := c.Query("account")
	switch domain.InventorySource(c.Query("source")) {
	case domain.InventoryBagScan:
		if account == "" {
			writeAutomationError(c, http.StatusBadRequest, errors.New("请选择背包扫描账号"))
			return
		}
		if account == bagScanRootID {
			account = ""
		}
		var unknown map[string]bool
		counts, unknown, err = bagScanCounts(config.Cfg.BetterGIAddress, account)
		for name := range unknown {
			names[name] = struct{}{}
		}
	case domain.InventoryTeyvatNotebook:
		sourceID := c.Query("recordId")
		if strings.TrimSpace(sourceID) == "" {
			writeAutomationError(c, http.StatusBadRequest, errors.New("请选择提瓦特记事本记录来源"))
			return
		}
		var observed map[string]time.Time
		counts, observed, err = notebookCounts(config.Cfg.BetterGIAddress, sourceID)
		for name := range observed {
			names[name] = struct{}{}
		}
	case domain.InventoryGameBag:
		uid, region := c.Query("uid"), c.Query("region")
		if strings.TrimSpace(account) == "" || strings.TrimSpace(uid) == "" || strings.TrimSpace(region) == "" {
			writeAutomationError(c, http.StatusBadRequest, errors.New("请选择米游社账号和角色"))
			return
		}
		// 仅显式刷新时请求所选角色的线上库存，普通搜索使用同一份有效快照。
		var groups map[string][]config.ChildNode
		groups, counts, err = roleBagCounts(account, uid, region, c.Query("refresh") == "true")
		for _, entries := range groups {
			for _, entry := range entries {
				if name := strings.TrimSpace(entry.Name); name != "" {
					names[name] = struct{}{}
				}
			}
		}
	default:
		writeAutomationError(c, http.StatusBadRequest, errors.New("库存来源无效"))
		return
	}
	// 查询失败保留来源错误；材料已识别但数量未知时返回 null，显式的零库存仍返回 0。
	if err != nil {
		writeAutomationError(c, http.StatusServiceUnavailable, err)
		return
	}
	type material struct {
		Name     string `json:"name"`
		Quantity *int64 `json:"quantity"`
	}
	for name := range counts {
		names[name] = struct{}{}
	}
	items := make([]material, 0, len(names))
	for _, name := range sortedSet(names) {
		item := material{Name: name}
		if quantity, known := counts[name]; known {
			item.Quantity = &quantity
		}
		items = append(items, item)
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"items": items}})
}

// bagScanCounts 只合计选中账号最新扫描块里同名材料的各条记录。
func bagScanCounts(address, account string) (map[string]int64, map[string]bool, error) {
	latest, err := BagScan.LatestSnapshotAccount(address, account)
	if err != nil {
		return nil, nil, err
	}
	counts := make(map[string]int64, len(latest.Records))
	for _, record := range latest.Records {
		name := strings.TrimSpace(record.Cl)
		count, err := strconv.ParseInt(strings.TrimSpace(record.Num), 10, 64)
		// 同名材料只要有一项缺数或合计溢出，跳过整项，其他材料的有效库存可继续选择。
		if latest.UnknownMaterials[name] {
			continue
		}
		if err != nil || count < 0 || counts[name] > math.MaxInt64-count {
			latest.UnknownMaterials[name] = true
			delete(counts, name)
			continue
		}
		counts[name] += count
	}
	return counts, latest.UnknownMaterials, nil
}

// notebookCounts 为每种材料保留指定记录文件内最新的观测；时间相同以文件后面的记录为准。
func notebookCounts(address, sourceID string) (map[string]int64, map[string]time.Time, error) {
	records, err := TeyvatNotebook.ListSource(address, sourceID)
	if err != nil {
		return nil, nil, err
	}
	counts := make(map[string]int64)
	times := make(map[string]time.Time)
	for _, record := range records {
		name, recorded := notebookMaterialName(record.Cl), parseRecordTime(record.Data)
		count, err := strconv.ParseInt(strings.TrimSpace(record.Num), 10, 64)
		if name == "" || recorded.IsZero() {
			return nil, nil, fmt.Errorf("提瓦特记事本材料 %s 的记录无效", name)
		}
		if previous, ok := times[name]; !ok || !recorded.Before(previous) {
			// 数量无效也更新时间，避免更早的有效观测覆盖未知状态。
			times[name] = recorded
			if err != nil {
				delete(counts, name)
			} else {
				counts[name] = count
			}
		}
	}
	return counts, times, nil
}

// roleBagCounts 由账户中心校验账号、UID、区服的归属，再读取该身份的最新有效背包。
func roleBagCounts(accountID, uid, region string, forceRefresh bool) (map[string][]config.ChildNode, map[string]int64, error) {
	manager, err := MysSignIn.DefaultManager()
	if err != nil {
		return nil, nil, err
	}
	identity, err := manager.ResolveAccountIdentityBySelection(accountID, uid, region, true)
	if err != nil {
		return nil, nil, err
	}
	groups, counts, err := config.GetReportedBagInfoForIdentity(identity, forceRefresh)
	if err != nil {
		return nil, nil, err
	}
	if counts == nil {
		return nil, nil, errors.New("所选角色暂无可用的背包数量")
	}
	return groups, counts, nil
}
