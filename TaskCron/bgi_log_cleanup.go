package TaskCron

import (
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// bgiLogCleanupTaskName 是清理 BetterGI 日志的定时任务名称。
const bgiLogCleanupTaskName = "清理bgi日志"

// parseBGILogRetentionDays 将任务参数解析为正整数保留天数。
func parseBGILogRetentionDays(data string) (int, error) {
	value := strings.TrimSpace(data)
	if value == "" {
		return 0, fmt.Errorf("保留天数不能为空")
	}
	days, err := strconv.Atoi(value)
	if err != nil || days <= 0 {
		return 0, fmt.Errorf("保留天数必须是大于 0 的整数")
	}
	return days, nil
}

// cleanBGILogFiles 删除 BetterGI 日志目录中早于保留期限的日志文件。
func cleanBGILogFiles(days int) error {
	if days <= 0 {
		return fmt.Errorf("保留天数必须是大于 0 的整数")
	}
	basePath := strings.TrimSpace(config.Cfg.BetterGIAddress)
	if basePath == "" {
		return fmt.Errorf("BetterGI 地址未配置，无法定位日志目录")
	}
	logDir := filepath.Join(basePath, "log")
	entries, err := os.ReadDir(logDir)
	if err != nil {
		return fmt.Errorf("读取 BetterGI 日志目录失败: %w", err)
	}

	cutoff := time.Now().AddDate(0, 0, -days)
	deleted := 0
	failed := 0
	for _, entry := range entries {
		// 只清理日志目录第一层的普通日志文件，避免误处理子目录或链接目标。
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if strings.ToLower(filepath.Ext(entry.Name())) != ".log" {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			autoLog.Sugar.Warnf("读取 BetterGI 日志文件信息失败 [%s]: %v", entry.Name(), infoErr)
			failed++
			continue
		}
		if !info.Mode().IsRegular() || !info.ModTime().Before(cutoff) {
			continue
		}
		if removeErr := os.Remove(filepath.Join(logDir, entry.Name())); removeErr != nil {
			autoLog.Sugar.Errorf("删除 BetterGI 日志失败 [%s]: %v", entry.Name(), removeErr)
			failed++
			continue
		}
		deleted++
	}

	autoLog.Sugar.Infof("BetterGI 日志清理完成: 保留天数=%d, 删除文件=%d, 失败文件=%d", days, deleted, failed)
	if failed > 0 {
		return fmt.Errorf("有 %d 个日志文件清理失败", failed)
	}
	return nil
}
