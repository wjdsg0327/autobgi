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
				if len(result.Matched) == 0 {
					Notice.SentText(fmt.Sprintf("吾已收摄%d件圣遗物，然此间并无契合天命之遗物降世。", result.TotalNew), config.Cfg.Notice.Type)
					return
				}
				messages := make([]string, 0, len(result.Matched))
				for _, artifact := range result.Matched {
					messages = append(messages, moongazer.FormatTodayArtifact(artifact))
				}
				Notice.SentText("望月今日胚子检测\n\n"+strings.Join(messages, "\n\n"), config.Cfg.Notice.Type)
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
