package bgiStatus

import (
	"auto-bgi/BackpackStatistics"
	"auto-bgi/JsScript/ArtifactExpCount"
	"auto-bgi/JsScript/BagScan"
	"auto-bgi/JsScript/TeyvatNotebook"
	"auto-bgi/auth"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/genshin/dailyreport"
	"time"
)

// queryDailyReportFocusedMaterials 读取配置登录用户的札记关注，不迁移或回退旧统计清单。
func queryDailyReportFocusedMaterials(now time.Time) ([]dailyreport.MaterialRow, error) {
	keys, err := BackpackStatistics.ReadFollowedMaterialKeys(auth.GetAuthUserKey(nil))
	if err != nil {
		return nil, err
	}
	focus, invalidKeys := dailyreport.ParseFocusKeys(keys)
	for _, key := range invalidKeys {
		autoLog.Sugar.Warnf("每日汇报-跳过无效关注材料键: %q", key)
	}
	if len(focus) == 0 {
		return nil, nil
	}
	// 原神背包历史已停用，旧的 game 关注键不再出现在每日汇报中。
	activeFocus := make([]dailyreport.Focus, 0, len(focus))
	for _, item := range focus {
		if item.Source != "game" {
			activeFocus = append(activeFocus, item)
		}
	}
	if len(activeFocus) == 0 {
		return nil, nil
	}

	// 数据读取与业务汇总分开，任意来源失败都不影响其他来源的有效库存。
	records := readDailyReportMaterialRecords(activeFocus)
	return dailyreport.BuildFocusedMaterials(activeFocus, records, now), nil
}

// readDailyReportMaterialRecords 适配仍启用的本地统计来源，避免展示接口压缩每日记录。
func readDailyReportMaterialRecords(focus []dailyreport.Focus) []dailyreport.Record {
	wantsNotebook, wantsBagScan := false, false
	for _, item := range focus {
		switch item.Source {
		case "game":
			// 原神背包历史已停用，保留旧关注键但不再读取其数据。
		case "notebook":
			wantsNotebook = true
		case "bagscan":
			wantsBagScan = true
		}
	}

	var records []dailyreport.Record
	// 安装记事本后沿用札记的来源优先级，读取失败也不混入旧脚本库存。
	if wantsNotebook {
		if TeyvatNotebook.IsInstalled(config.Cfg.BetterGIAddress) {
			if wantsNotebook {
				notebookRecords, err := TeyvatNotebook.List(config.Cfg.BetterGIAddress)
				if err != nil {
					autoLog.Sugar.Errorf("每日汇报-读取提瓦特记事本失败: %v", err)
				} else {
					for _, record := range notebookRecords {
						records = append(records, dailyreport.Record{
							Source: "TeyvatNotebook", Name: record.Cl, Time: record.Data, Quantity: record.Num,
						})
					}
				}
			}
		} else {
			// 未安装记事本时兼容原有摩拉、原石及经验瓶脚本，各自独立报告读取错误。
			legacySources := []struct {
				name string
				read func() ([]Material, error)
			}{
				{name: "旧摩拉脚本", read: MorasStatistics},
				{name: "旧原石脚本", read: YuanShiStatistics},
			}
			for _, source := range legacySources {
				materials, err := source.read()
				if err != nil {
					autoLog.Sugar.Warnf("每日汇报-读取%s失败: %v", source.name, err)
				}
				for _, material := range materials {
					records = append(records, dailyreport.Record{
						Source: material.Source, Name: material.Cl, Time: material.Data, Quantity: material.Num,
					})
				}
			}
			experienceRecords, err := ArtifactExpCount.List(config.Cfg.BetterGIAddress)
			if err != nil {
				autoLog.Sugar.Warnf("每日汇报-读取旧经验瓶脚本失败: %v", err)
			} else {
				for _, record := range experienceRecords {
					records = append(records, dailyreport.Record{
						Name: record.Cl, Time: record.Data, Quantity: record.Num,
					})
				}
			}
		}
	}

	// 后台任务使用脚本适配器的稳定默认账户，不依赖浏览器保留的账户选择。
	if wantsBagScan && BagScan.IsInstalled(config.Cfg.BetterGIAddress) {
		scanRecords, err := BagScan.List(config.Cfg.BetterGIAddress)
		if err != nil {
			autoLog.Sugar.Errorf("每日汇报-读取背包扫描失败: %v", err)
		} else {
			for _, record := range scanRecords {
				records = append(records, dailyreport.Record{
					Source: "BagScan", Name: record.Cl, Time: record.Data, Quantity: record.Num,
				})
			}
		}
	}
	return records
}
