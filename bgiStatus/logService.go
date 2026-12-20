package bgiStatus

import (
	"auto-bgi/auth"
	"auto-bgi/config"
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
)

// 获取所有日志文件
func GetLogFiles(context *gin.Context) {
	filePath := filepath.Clean(fmt.Sprintf("%s\\log", config.Cfg.BetterGIAddress)) // 本地日志路径
	files, err := findLogFiles(filePath)
	if err != nil {
		return
	}
	context.JSON(http.StatusOK, gin.H{"files": files})
}

// 获取指定日志文件内容
func GetLogFileContent(context *gin.Context) {
	fileName := context.Query("fileName")
	filePath := filepath.Clean(fmt.Sprintf("%s\\log\\%s", config.Cfg.BetterGIAddress, fileName)) // 本地日志路径
	logInfo, err := GetLogInfo(filePath)
	if err != nil {
		context.String(http.StatusInternalServerError, "读取日志失败")
	}

	context.String(http.StatusOK, logInfo)
}

func GetLatestLogLines(limit int) (LatestLogLines, error) {
	if limit <= 0 {
		limit = 100
	}

	betterGIRoot := strings.TrimSpace(config.Cfg.BetterGIAddress)
	if betterGIRoot == "" {
		return LatestLogLines{}, fmt.Errorf("BetterGIAddress 为空，无法定位 log 文件夹")
	}

	logDir := filepath.Join(betterGIRoot, "log")
	files, err := findLogFiles(logDir)
	if err != nil {
		return LatestLogLines{}, fmt.Errorf("读取 log 文件夹失败: %w", err)
	}
	if len(files) == 0 {
		return LatestLogLines{}, fmt.Errorf("未找到 BetterGI 日志文件")
	}

	fileName := files[0]
	filePath := filepath.Join(logDir, fileName)
	lines, err := readLastLogLines(filePath, limit)
	if err != nil {
		return LatestLogLines{}, err
	}

	return LatestLogLines{
		FileName: fileName,
		FilePath: filePath,
		Lines:    lines,
	}, nil
}

func readLastLogLines(filePath string, limit int) ([]string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("打开日志文件失败: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)

	lines := make([]string, 0, limit)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
		if len(lines) > limit {
			copy(lines, lines[len(lines)-limit:])
			lines = lines[:limit]
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取日志文件失败: %w", err)
	}

	return lines, nil
}

// 首页内容
func GetIndex(context *gin.Context) {
	context.JSON(http.StatusOK, GetIndexData())
}

func GetIndexData() map[string]interface{} {
	info, runDetail, _ := getStatusSnapshot()
	data := make(map[string]interface{})
	data["group"] = info.Group + " [" + info.GroupProgress + "]"

	alreadyRun := formatAlreadyRunTime(runDetail)

	data["ExpectedToEnd"] = "【时间：" + runDetail.StartTime.Format("2006-01-02 15:04:05") + "】\n" +
		"【时长：" + runDetail.LastRunDuration + "】\n" +
		"【已经运行：" + alreadyRun + "】\n" +
		"【预计：" + runDetail.ExpectedEndTime.Format("2006-01-02 15:04:05") + "】"
	data["line"] = info.MapTrackingLine
	data["scriptName"] = info.ScriptName
	data["progress"] = info.ConfigurationGroupExecutionProgress
	data["running"] = info.Running
	data["jsProgress"] = info.JSProgress
	data["title"] = auth.User.SysConfig.SystemName
	data["isAdmin"] = isRunningAsAdministrator()

	return data
}

type GroupLogSegment struct {
	Index     int      `json:"index"`
	StartTime string   `json:"start_time"`
	EndTime   string   `json:"end_time"`
	Lines     []string `json:"lines"`
}

type LatestLogLines struct {
	FileName string   `json:"fileName"`
	FilePath string   `json:"filePath"`
	Lines    []string `json:"lines"`
}

// 获取指定配置组的日志内容（加载完成 ~ 执行结束之间的日志）
func GetGroupLogContent(context *gin.Context) {
	fileName := context.Query("file")
	groupName := context.Query("group")
	taskType := context.DefaultQuery("type", "group")
	if fileName == "" || groupName == "" {
		context.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "缺少 file 或 group 参数"})
		return
	}

	filePath := filepath.Clean(fmt.Sprintf("%s\\log\\%s", config.Cfg.BetterGIAddress, fileName))
	file, err := os.Open(filePath)
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "无法打开日志文件"})
		return
	}
	defer file.Close()

	// 从文件名提取日期，如 2024-05-12
	date := GetFileNameDate(fileName)

	startPattern := regexp.MustCompile(fmt.Sprintf(`配置组 "%s" 加载完成`, regexp.QuoteMeta(groupName)))
	// 指定配置组日志在取消结束时也要闭合当前分段。
	endPattern := regexp.MustCompile(fmt.Sprintf(`配置组 "%s" (?:执行结束|未成功完成，结果:\s*Cancelled)`, regexp.QuoteMeta(groupName)))
	builtinStartPattern := regexp.MustCompile(fmt.Sprintf(`→\s*"?%s任务启动！"?`, regexp.QuoteMeta(groupName)))
	builtinEndPattern := regexp.MustCompile(fmt.Sprintf(`→\s*"?%s任务结束"?`, regexp.QuoteMeta(groupName)))
	unnamedStartPattern := regexp.MustCompile(`(?:^|\s)→\s*"?任务启动！"?\s*$`)
	unnamedEndPattern := regexp.MustCompile(`(?:^|\s)→\s*"?任务结束"?\s*$`)
	configStartPattern := regexp.MustCompile(`配置组 "[^"]+" 加载完成`)
	configEndPattern := regexp.MustCompile(`配置组 "[^"]+" (?:执行结束|未成功完成，结果:\s*Cancelled)`)
	// 日志时间戳格式: [HH:MM:SS.mmm]
	timeExtract := regexp.MustCompile(`\[(\d{2}:\d{2}:\d{2})(?:\.\d{1,3})?\]`)

	var segments []GroupLogSegment
	var currentLines []string
	var capturing bool
	var segIndex int
	var startTime, endTime string
	var lastTime string // 记录上一个时间部分，用于兜底
	var inConfigGroup bool
	var capturingBuiltin bool
	var unnamedBuiltin bool
	var inferredBuiltinName string

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()

		// 记录每行出现的时间戳 [HH:MM:SS.mmm]
		if m := timeExtract.FindStringSubmatch(line); len(m) > 1 {
			lastTime = m[1]
		}

		// 配置组边界优先跟踪，配置组内部的无名任务外壳不能被当作内置任务。
		if configStartPattern.MatchString(line) {
			inConfigGroup = true
		}
		if configEndPattern.MatchString(line) || strings.Contains(line, "主窗体实例化") {
			inConfigGroup = false
		}

		isStart := startPattern.MatchString(line)
		isEnd := endPattern.MatchString(line)
		if taskType == "builtin" || taskType == "one_dragon" {
			isStart = false
			isEnd = false
			if !inConfigGroup {
				isStart = builtinStartPattern.MatchString(line) || unnamedStartPattern.MatchString(strings.TrimRight(line, "\r\n"))
				isEnd = builtinEndPattern.MatchString(line) || unnamedEndPattern.MatchString(strings.TrimRight(line, "\r\n"))
			}
		}

		if isStart {
			// 如果之前有未结束的段，先保存（与 LogAnalysis2 行为一致）；无名内置任务仅在名称匹配时保留
			if capturing && len(currentLines) > 0 && (!capturingBuiltin || !unnamedBuiltin || inferredBuiltinName == groupName) {
				segIndex++
				segments = append(segments, GroupLogSegment{
					Index:     segIndex,
					StartTime: startTime,
					EndTime:   endTime,
					Lines:     currentLines,
				})
			}
			capturing = true
			if taskType == "builtin" || taskType == "one_dragon" {
				capturingBuiltin = true
				unnamedBuiltin = unnamedStartPattern.MatchString(strings.TrimRight(line, "\r\n"))
				inferredBuiltinName = ""
			}
			currentLines = []string{line}
			if lastTime != "" {
				startTime = date + " " + lastTime
			}
			endTime = ""
			continue
		}

		if capturing && (isEnd || strings.Contains(line, "主窗体实例化")) {
			if !capturingBuiltin || !unnamedBuiltin || inferredBuiltinName == groupName {
				currentLines = append(currentLines, line)
				if lastTime != "" {
					endTime = date + " " + lastTime
				}
				segIndex++
				segments = append(segments, GroupLogSegment{
					Index:     segIndex,
					StartTime: startTime,
					EndTime:   endTime,
					Lines:     currentLines,
				})
			}
			capturing = false
			capturingBuiltin = false
			unnamedBuiltin = false
			inferredBuiltinName = ""
			currentLines = nil
			continue
		}

		if capturing {
			if capturingBuiltin && unnamedBuiltin && (inferredBuiltinName == "" || inferredBuiltinName == "一条龙汇总检查") {
				if inferred := inferBuiltinTaskName(line); inferred != "" {
					if inferred != "一条龙汇总检查" || inferredBuiltinName == "" {
						inferredBuiltinName = inferred
					}
				}
			}
			currentLines = append(currentLines, line)
		}
	}

	if err := scanner.Err(); err != nil && err != io.EOF {
		context.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "读取日志文件出错"})
		return
	}

	// 文件结束时，如果有未结束的段也保存（与 LogAnalysis2 行为一致）；无名内置任务仅在名称匹配时保留
	if capturing && len(currentLines) > 0 && (!capturingBuiltin || !unnamedBuiltin || inferredBuiltinName == groupName) {
		if lastTime != "" {
			endTime = date + " " + lastTime
		}
		segIndex++
		segments = append(segments, GroupLogSegment{
			Index:     segIndex,
			StartTime: startTime,
			EndTime:   endTime,
			Lines:     currentLines,
		})
	}

	context.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"group":    groupName,
		"file":     fileName,
		"segments": segments,
		"total":    len(segments),
	})
}
