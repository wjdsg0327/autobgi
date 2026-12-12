package task

import (
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/models"
	"time"
)

// 发送摩拉排行榜:
func SendMoraleRank() {
	//捕获异常
	defer func() {
		if r := recover(); r != nil {
			autoLog.Sugar.Errorf("摩拉排行榜异常:%v", r)
			return
		}
	}()

	//判断时间是否在5点之后
	hour := time.Now().Hour()
	if hour <= 4 {
		autoLog.Sugar.Infof("不在发送摩拉排行榜的时间范围内")
		return
	}

	//今天是否已经发送
	if !models.IsSendMoraleRank() {
		autoLog.Sugar.Infof("今天已经发送摩拉排行榜")
		return
	}
	role, ok := config.CurrentGameRole()
	if !ok {
		autoLog.Sugar.Errorf("请先在米游社账户管理设置默认账户及原神角色")
		return
	}

	//获取摩拉排行榜
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	if err := models.CompactMoraleDayForRank(role.GameId, yesterday); err != nil {
		autoLog.Sugar.Errorf("发送摩拉排行榜前补充日归档失败:%v", err)
		return
	}
	TotalMorale, err := models.QueryMoraleDayTotal(role.GameId, yesterday)
	if err != nil {
		autoLog.Sugar.Errorf("获取摩拉排行榜失败:%v", err)
		return
	}
	autoLog.Sugar.Infof("昨天摩拉排行榜总收益:%v", TotalMorale)
	if TotalMorale == 0 {
		return
	}

}
