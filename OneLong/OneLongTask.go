package OneLong

import (
	"auto-bgi/abgiObs"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/warehouse"
)

// 启动一条龙
func (o *OneLong) OneLongTask(longName string) {
	autoLog.Sugar.Info("开始执行一条龙任务")

	// 4. 批量更新脚本
	if config.Cfg.OneLong.AutoUpdateJs {
		autoLog.Sugar.Info("开始批量更新脚本")
		// 保留 AutoUpdateJs 配置语义，底层统一改用新脚本屋压缩包更新。
		summary, err := warehouse.BatchUpdateNewScriptHouseScripts()
		if err != nil {
			autoLog.Sugar.Errorf("批量更新脚本失败: %v", err)
		} else {
			autoLog.Sugar.Infof("批量更新脚本完成: %s", summary.SummaryText())
		}
	} else {
		autoLog.Sugar.Info("自动更新js已关闭")
	}

	//是否开启obs回放缓存
	if config.Cfg.Control.OBSReplayBuffer {
		autoLog.Sugar.Info("开启回放obs缓存")
		err := abgiObs.StartReplayBuffer()
		if err != nil {
			autoLog.Sugar.Errorf("回放obs缓存失败: %v", err)
		}
	} else {
		autoLog.Sugar.Info("不开启回放obs缓存")
	}

	o.StartOneLong(longName)

	autoLog.Sugar.Info("一条龙任务执行完成")
}

func (o *OneLong) PlanTask(PlanName string) {
	autoLog.Sugar.Info("开始执行计划表任务")

	// 4. 批量更新脚本
	if config.Cfg.OneLong.AutoUpdateJs {
		autoLog.Sugar.Info("开始批量更新脚本")
		// 计划表与普通一条龙共用同一套新脚本屋更新结果。
		summary, err := warehouse.BatchUpdateNewScriptHouseScripts()
		if err != nil {
			autoLog.Sugar.Errorf("批量更新脚本失败: %v", err)
		} else {
			autoLog.Sugar.Infof("批量更新脚本完成: %s", summary.SummaryText())
		}
	} else {
		autoLog.Sugar.Info("自动更新js已关闭")
	}

	//是否开启obs回放缓存
	if config.Cfg.Control.OBSReplayBuffer {
		autoLog.Sugar.Info("开启回放obs缓存")
		err := abgiObs.StartReplayBuffer()
		if err != nil {
			autoLog.Sugar.Errorf("回放obs缓存失败: %v", err)
		}
	} else {
		autoLog.Sugar.Info("不开启回放obs缓存")
	}

	o.StartOneLongPlan(PlanName)

	autoLog.Sugar.Info("一条龙任务执行完成")
}
