package LogKeyword

import (
	"context"
	"encoding/json"
	"errors"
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

// 今日胚子检测需要保留参数，独立于望月启停行为。
const moongazerTodayArtifactsBehavior = "moongazer_today_artifacts"

// 保留独立的渲染、图片发送与纯文本回退入口。
var (
	sendMoongazerTodayImageFunc   = Notice.SendImage
	renderMoongazerTodayImageFunc = moongazer.RenderTodayArtifactNotificationImageWithTheme
	sentNoticeTextFunc            = sendMoongazerTodayPlainText
)

// QQBot 的 SentText 会重新渲染通知模板，需直接调用纯文本接口。
func sendMoongazerTodayPlainText(text, channel string) {
	if channel != "QQBot" {
		Notice.SentText(text, channel)
		return
	}
	if err := Notice.SendQQText(text); err != nil && autoLog.Sugar != nil {
		autoLog.Sugar.Errorf("望月今日胚子检测[日志编排]文本发送失败：%v", err)
	}
}

// 用指针区分明确选择全部账号和缺失或为 null 的账号参数。
type moongazerTodayFields struct {
	UID      *int64                           `json:"uid"`
	Substats []moongazer.TodayArtifactSubstat `json:"substats"`
}

// parseMoongazerTodayArtifactActionData 严格解析日志行为参数并返回去空白后的备注。
func parseMoongazerTodayArtifactActionData(data string) (moongazer.TodayArtifactOptions, string, error) {
	// 省略备注时保留空字符串，显式传入 null 则拒绝。
	payload := struct {
		moongazerTodayFields
		Mark *string `json:"mark"`
	}{Mark: new(string)}
	options, err := decodeMoongazerTodayData(data, &payload, &payload.moongazerTodayFields)
	if err != nil {
		return options, "", err
	}
	if payload.Mark == nil {
		return options, "", errors.New("mark 必须是字符串")
	}
	return options, strings.TrimSpace(*payload.Mark), nil
}

// 值班表备注属于外层请求，内层只解码账号和副词条。
func parseMoongazerTodayArtifactTaskData(data string) (moongazer.TodayArtifactOptions, error) {
	var fields moongazerTodayFields
	return decodeMoongazerTodayData(data, &fields, &fields)
}

// 两种入口共用单对象检查和五星副词条校验。
func decodeMoongazerTodayData(data string, target any, fields *moongazerTodayFields) (moongazer.TodayArtifactOptions, error) {
	var options moongazer.TodayArtifactOptions
	if strings.TrimSpace(data) == "" {
		return options, errors.New("参数不能为空")
	}
	decoder := json.NewDecoder(strings.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return options, fmt.Errorf("参数必须是合法 JSON：%w", err)
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return options, errors.New("参数只能包含一个 JSON 对象")
	}
	if fields.UID == nil {
		return options, errors.New("uid 必须是整数，全部账号请填 0")
	}
	options = moongazer.TodayArtifactOptions{UID: *fields.UID, Substats: fields.Substats}
	if err := moongazer.ValidateTodayArtifactOptions(options); err != nil {
		return options, err
	}
	return options, nil
}

// executeMoongazerTodayArtifactsAction 执行检测并吞掉业务错误，确保继续执行后续节点。
func executeMoongazerTodayArtifactsAction(ctx ActionContext) (string, error) {
	options, mark, err := parseMoongazerTodayArtifactActionData(ctx.Payload)
	if err != nil {
		return moongazerTodayArtifactFailure("参数错误", err)
	}
	if models.DB == nil {
		return moongazerTodayArtifactFailure("失败", errors.New("ABGI 数据库未初始化"))
	}
	sqlDB, err := models.DB.DB()
	if err != nil {
		return moongazerTodayArtifactFailure("失败", err)
	}
	detectCtx := ctx.Context
	if detectCtx == nil {
		detectCtx = context.Background()
	}
	result, err := moongazer.DetectTodayArtifacts(detectCtx, sqlDB, options, time.Now())
	if err != nil {
		return moongazerTodayArtifactFailure("失败", err)
	}
	// 日志编排单独标记来源，脱敏摘要不进入通知正文。
	if autoLog.Sugar != nil {
		for _, line := range result.Diagnostics {
			autoLog.Sugar.Infof("望月今日胚子检测[日志编排]: %s", line)
		}
	}
	// 按当前网页主题渲染，图片通知失败只补发文本，不改变后续节点的执行状态。
	picture, ext, imageErr := renderMoongazerTodayImageFunc(options, result, mark, time.Now(), config.NormalizeWebTheme(config.Cfg.WebTheme))
	if imageErr == nil {
		imageErr = moongazer.SendTodayArtifactImage(picture, ext, sendMoongazerTodayImageFunc)
	}
	if imageErr != nil {
		if autoLog.Sugar != nil {
			autoLog.Sugar.Errorf("望月今日胚子检测[日志编排]图片通知失败，回退纯文本：%v", imageErr)
		}
		sentNoticeTextFunc(moongazer.FormatTodayArtifactNotification(options, result, mark), config.Cfg.Notice.Type)
	}
	return "ok", nil
}

// moongazerTodayArtifactFailure 记录并发送失败信息，同时保持日志编排继续运行。
func moongazerTodayArtifactFailure(prefix string, err error) (string, error) {
	// 日志服务尚未初始化时仍要发送失败通知。
	if autoLog.Sugar != nil {
		autoLog.Sugar.Errorf("望月今日胚子检测%s: %v", prefix, err)
	}
	sentNoticeTextFunc("望月今日胚子检测"+prefix+"："+err.Error(), config.Cfg.Notice.Type)
	return "ok", nil
}
