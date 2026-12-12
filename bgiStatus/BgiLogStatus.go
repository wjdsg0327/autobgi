package bgiStatus

import (
	"auto-bgi/ScriptGroup"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

type bgiLogStatus struct {
	Group                               string // 配置组名称
	Timestamp                           string //时间
	MapTrackingLine                     string // 地图追踪路线
	ScriptName                          string // 脚本名称
	ConfigurationGroupExecutionProgress string // 配置组执行进度
	JSProgress                          string // js进度
	Running                             bool   // 是否运行中
	GroupProgress                       string //一条龙进度
}

var BgiLogStatusInfo bgiLogStatus
var Projects []ScriptGroup.Project

var Group ScriptGroup.ScriptGroupConfig

var BgiGroupEnd = map[string]string{
	"自动秘境结束":               "自动秘境",
	"领取尘歌壶奖励:\"退出到主页\"":    "领取尘歌壶奖励",
	"合成\"浓缩树脂\"":           "合成树脂",
	"→ \"前往冒险家协会领取奖励\" 结束": "领取每日奖励",
	"邮件：\"全部领取\"":          "领取邮件",
}

// 配置组结束正则同时覆盖正常结束和取消结束，供实时状态及日志接口复用。
var configGroupEndRegexp = regexp.MustCompile(`配置组\s+"(.*?)"\s+(?:执行结束|未成功完成，结果:\s*Cancelled)`)

var RunDetail BGIGroupRunDetail

// 倒序读取日志，找到第一个配置组和地图追踪路线就返回
func InitBgiLogStatus() {
	logName := config.Cfg.BgiLog
	if logName == "" {
		autoLog.Sugar.Infof("bgi日志名称为空")
		return
	}
	//filePath := filepath.Join(config.Cfg.BetterGIAddress, "log", logName)

	file, err := os.Open(logName)
	if err != nil {
		autoLog.Sugar.Errorf("打开bgi日志文件失败: %v", err)
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)

	var info bgiLogStatus
	var runDetail BGIGroupRunDetail
	var lastLine string

	for scanner.Scan() {
		line := scanner.Text()

		//一条龙初始化
		if strings.Contains(line, "参数指定的一条龙配置：") {
			name := strings.ReplaceAll(line, "参数指定的一条龙配置：", "")
			//去除空格
			name = strings.TrimSpace(name)
			InitialOneLongProgress(name)
		}

		//找到配置组
		if strings.Contains(line, "配置组") && strings.Contains(line, "开始执行") {
			re := regexp.MustCompile(`"(.*?)"`)
			matches := re.FindStringSubmatch(line)
			if len(matches) > 1 {
				info.Group = matches[1]

				runDetail = bgiLogTimeForGroup(logName, info.Group, lastLine)
				info.Timestamp = formatRunDetailTimestamp(runDetail)

				info.MapTrackingLine = ""
				info.ScriptName = ""
				info.JSProgress = ""
			} else {
				info.Group = "未找到配置组"
			}
		}

		if BgiGroupEnd[line] != "" {
			if _, ok := OneLongProgress.Details[BgiGroupEnd[line]]; ok {
				OneLongProgress.Details[BgiGroupEnd[line]] = true
			}
		}

		// 取消结果同样代表当前配置组已经离开运行态，需要更新首页状态。
		if matches := configGroupEndRegexp.FindStringSubmatch(line); len(matches) > 1 {
			info.Group = matches[1] + "==(已经结束)"
			info.MapTrackingLine = "已经结束"
			info.ScriptName = "已经结束"
			info.JSProgress = "已经结束"
		}

		//查找配置组任务执行
		if strings.Contains(line, "配置组任务执行: ") {
			gp := strings.ReplaceAll(line, "配置组任务执行: ", "")
			info.GroupProgress = gp
		}

		//当前运行脚本
		if strings.Contains(line, "开始执行JS脚本") {

			re := regexp.MustCompile(`"(.*?)"`)
			matches := re.FindStringSubmatch(line)
			if len(matches) > 1 {
				info.ScriptName = matches[1]
			} else {
				info.ScriptName = "未找到脚本名称"
			}
		}

		//当前运行路线
		if strings.Contains(line, "开始执行地图追踪任务") {
			re := regexp.MustCompile(`"(.*?)"`)
			matches := re.FindStringSubmatch(line)
			if len(matches) > 1 {
				info.MapTrackingLine = matches[1]
			} else {
				info.MapTrackingLine = "未找到地图追踪路线"
			}
		}

		//js进度
		if strings.Contains(line, "当前进度：") || strings.Contains(line, "当前次数：") {
			info.JSProgress = line
		}

		lastLine = line
	}

	if err := scanner.Err(); err != nil {
		autoLog.Sugar.Errorf("初始化bgi日志状态失败: %v", err)
		return
	}

	readConfig := Group.ReadConfig(info.Group)
	projects := copyProjects(readConfig.Projects)
	info.ScriptName, info.ConfigurationGroupExecutionProgress = resolveConfigurationProgress(projects, info.ScriptName, info.MapTrackingLine)
	setStatusSnapshot(info, runDetail, projects)
}

func resolveConfigurationProgress(projects []ScriptGroup.Project, scriptName, routeName string) (string, string) {
	index, projectType := getProjectIndex(projects, scriptName)
	if projectType == "Pathing" {
		scriptName = ""
	}
	if routeIndex, _ := getProjectIndex(projects, routeName); routeIndex != 0 {
		index = routeIndex
	}
	return scriptName, fmt.Sprintf("%d/%d", index, len(projects))
}

func getProjectIndex(projects []ScriptGroup.Project, name string) (int, string) {
	for _, project := range projects {
		if project.Name == name {
			return project.Index, project.Type
		}
	}
	return 0, ""
}

// 根据路径名称获取排序
func GetProjectIndex(name string) int {
	_, _, projects := getStatusSnapshot()
	index, _ := getProjectIndex(projects, name)
	return index
}

func dynamicAlreadyRunDuration(runDetail BGIGroupRunDetail, now time.Time) time.Duration {
	alreadyRunDuration := time.Duration(0)

	if runDetail.AlreadyRunTime != "" {
		if parsedDuration, err := time.ParseDuration(runDetail.AlreadyRunTime); err == nil {
			alreadyRunDuration += parsedDuration
		}
	}

	if !runDetail.StartTime.IsZero() && now.After(runDetail.StartTime) {
		alreadyRunDuration += now.Sub(runDetail.StartTime)
	}

	return alreadyRunDuration.Truncate(time.Second)
}

func formatAlreadyRunTime(runDetail BGIGroupRunDetail) string {
	return dynamicAlreadyRunDuration(runDetail, time.Now()).String()
}

func formatRunDetailTimestamp(runDetail BGIGroupRunDetail) string {
	return "【时间：" + runDetail.StartTime.Format("2006-01-02 15:04:05") + "】\n" +
		"【时长：" + runDetail.LastRunDuration + "】\n" +
		"【已经运行：" + formatAlreadyRunTime(runDetail) + "】\n" +
		"【预计：" + runDetail.ExpectedEndTime.Format("2006-01-02 15:04:05") + "】"
}

// bgi时间计算
func BgiLastLine(lastLine string) (time.Time, error) {
	return bgiLastLineForLog(config.Cfg.BgiLog, lastLine)
}

func bgiLastLineForLog(logName, lastLine string) (time.Time, error) {
	// 匹配格式 [HH:MM:SS.mmm]
	re := regexp.MustCompile(`\[(\d{2}:\d{2}:\d{2}\.\d{3})]`)
	timeMatch := re.FindStringSubmatch(lastLine)

	// 解析文件名中的日期
	fileDate := GetFileNameDate(logName)

	// 解析起始时间，例如 09:06:24.391
	start, err := time.Parse("2006-01-02 15:04:05", fileDate+" "+timeMatch[1])
	if err != nil {
		autoLog.Sugar.Errorf("解析时间失败: %v", err)
		return time.Time{}, err
	}
	// 返回解析后的时间
	return start, nil
}

// 配置组运行情况分析
func BgiLogTime(lastLine string) BGIGroupRunDetail {
	return bgiLogTimeForGroup(config.Cfg.BgiLog, BgiLogStatusInfo.Group, lastLine)
}

func bgiLogTimeForGroup(logName, groupName, lastLine string) BGIGroupRunDetail {
	// 匹配格式 [HH:MM:SS.mmm]
	re := regexp.MustCompile(`\[(\d{2}:\d{2}:\d{2}\.\d{3})]`)
	timeMatch := re.FindStringSubmatch(lastLine)
	if len(timeMatch) > 1 {
		time, err := CalculateTime(logName, groupName, timeMatch[1])
		if err != nil {
			return BGIGroupRunDetail{}
		} else {
			return time

		}
	}
	return BGIGroupRunDetail{}
}
