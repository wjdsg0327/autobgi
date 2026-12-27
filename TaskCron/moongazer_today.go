package TaskCron

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"auto-bgi/Notice"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/genshin/moongazer"
	"auto-bgi/models"
)

const moongazerTodayArtifactTaskName = "望月今日胚子检测"

// formatMoongazerTodayNotification 按检测结果拼接今日胚子通知文本。
func formatMoongazerTodayNotification(options moongazer.TodayArtifactOptions, result moongazer.TodayArtifactResult, mark string) string {
	return moongazer.FormatTodayArtifactNotification(options, result, mark)
}

// parseMoongazerTodayArtifactData 严格解析并验证今日胚子任务参数。
func parseMoongazerTodayArtifactData(data string) (moongazer.TodayArtifactOptions, error) {
	var options moongazer.TodayArtifactOptions
	decoder := json.NewDecoder(strings.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&options); err != nil {
		return options, fmt.Errorf("参数必须是合法 JSON：%w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return options, fmt.Errorf("参数只能包含一个 JSON 对象")
	}
	if err := moongazer.ValidateTodayArtifactOptions(options); err != nil {
		return options, err
	}
	return options, nil
}

// runMoongazerTodayArtifact 执行望月数据比较并按结果发送中文通知。
func runMoongazerTodayArtifact(data string) {
	runMoongazerTodayArtifactWithMark(data, "")
}

// runMoongazerTodayArtifactWithMark 执行今日胚子检测并在通知中附带排班备注。
func runMoongazerTodayArtifactWithMark(data string, mark string) {
	options, err := parseMoongazerTodayArtifactData(data)
	if err != nil {
		autoLog.Sugar.Errorf("望月今日胚子检测参数错误: %v", err)
		Notice.SentText("望月今日胚子检测参数错误："+err.Error(), config.Cfg.Notice.Type)
		return
	}
	if models.DB == nil {
		err = fmt.Errorf("ABGI 数据库未初始化")
	} else {
		var dbErr error
		// models.DB 与配置表共享同一 SQLite 文件；由 GORM 获取数据库句柄供 moongazer 读取配置。
		sqlDB, dbErr := models.DB.DB()
		if dbErr != nil {
			err = dbErr
		} else {
			var result moongazer.TodayArtifactResult
			result, err = moongazer.DetectTodayArtifacts(context.Background(), sqlDB, options, time.Now())
			if err == nil {
				// 仅在日志服务可用时记录各账号的脱敏快照摘要。
				if autoLog.Sugar != nil {
					for _, line := range result.Diagnostics {
						autoLog.Sugar.Infof("望月今日胚子检测[定时/手动]: %s", line)
					}
				}
				Notice.SentText(formatMoongazerTodayNotification(options, result, mark), config.Cfg.Notice.Type)
				return
			}
		}
	}
	autoLog.Sugar.Errorf("望月今日胚子检测失败: %v", err)
	Notice.SentText("望月今日胚子检测失败："+err.Error(), config.Cfg.Notice.Type)
}

// validateMoongazerTodayArtifactTaskData 让任务保存与手动执行共用严格参数校验。
func validateMoongazerTodayArtifactTaskData(data string) error {
	_, err := parseMoongazerTodayArtifactData(data)
	return err
}
