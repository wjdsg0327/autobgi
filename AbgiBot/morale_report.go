package AbgiBot

import (
	"auto-bgi/Notice"
	"auto-bgi/auth"
	"auto-bgi/config"
	"auto-bgi/genshin/morale"
	"context"
	"os"
	"strings"
	"time"
)

const (
	// TodayMoraleReportCommand 是机器人对外使用的今日收益海报指令。
	TodayMoraleReportCommand = "今日收益札记"
	// 保留包内短名称，避免固定命令注册表重复写入长常量名。
	todayMoraleReportCommand = TodayMoraleReportCommand
)

// runTodayMoraleReport 查询本机当前 4 点刷新日收益并生成图片后交给当前通知渠道。
func runTodayMoraleReport() (string, error) {
	// 收益札记按凌晨 4 点切日，4 点前仍查询昨天的刷新日。
	date := morale.TodayRefreshDate(time.Now())
	report, err := morale.FetchTodayReport(context.Background(), morale.FetchOptions{
		BaseURL: localAPIBaseURL(),
		APIKey:  auth.User.Auth.APIKey,
		Date:    date,
	})
	if err != nil {
		return "今日收益札记发送失败：" + err.Error(), err
	}

	file, err := os.CreateTemp("", "abgi-morale-report-*.png")
	if err != nil {
		return "今日收益札记发送失败：创建临时图片失败", err
	}
	imagePath := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(imagePath)
		return "今日收益札记发送失败：准备临时图片失败", err
	}
	_ = os.Remove(imagePath)
	defer os.Remove(imagePath)

	if err := morale.RenderPNG(report, imagePath); err != nil {
		return "今日收益札记发送失败：" + err.Error(), err
	}
	if err := Notice.SendImage(imagePath); err != nil {
		return "今日收益札记发送失败：" + err.Error(), err
	}
	return "今日收益札记已发送", nil
}

// localAPIBaseURL 将配置中的 Gin 监听地址转换为本机 HTTP 请求地址。
func localAPIBaseURL() string {
	post := strings.TrimSpace(config.Cfg.Post)
	if post == "" || post == ":" {
		post = ":8082"
	}
	if strings.HasPrefix(post, "http://") || strings.HasPrefix(post, "https://") {
		return strings.TrimRight(post, "/")
	}
	if strings.HasPrefix(post, ":") {
		return "http://127.0.0.1" + post
	}
	if strings.HasPrefix(post, "localhost:") || strings.HasPrefix(post, "127.0.0.1:") {
		return "http://" + post
	}
	if !strings.Contains(post, ":") {
		post = ":" + post
	}
	return "http://127.0.0.1" + post
}

// isImageBotCommand 判断命令成功后是否应该抑制额外的文字回复。
func isImageBotCommand(command string) bool {
	return strings.TrimSpace(command) == todayMoraleReportCommand
}

// todayMoraleReportResponseOK 判断收益命令返回的文本是否代表图片已发送。
func todayMoraleReportResponseOK(command, response string) bool {
	return isImageBotCommand(command) && strings.TrimSpace(response) == "今日收益札记已发送"
}
