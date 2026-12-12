package bgiStatus

import (
	"auto-bgi/Notice"
	"auto-bgi/ScriptGroup"
	"auto-bgi/abgiSSE"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/control"
	"auto-bgi/redblood"
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/go-vgo/robotgo"
)

var AudioService control.Audio

// 联机团购收益依次给出经验和摩拉，兼容日志里的中英文标点。
var dogFoodGainRegexp = regexp.MustCompile(`收益[：:]\s*经验\s*(\d+)[，,]\s*摩拉\s*(\d+)`)

type LogMonitor struct {
	LogFile      string
	WebhookURL   string
	ScanInterval int
	lastPosition int64
	stopChan     chan struct{}
}

func NewLogMonitor(logFile string, interval int) *LogMonitor {
	return &LogMonitor{
		LogFile:      logFile,
		WebhookURL:   config.Cfg.Notice.Wechat,
		ScanInterval: interval,
		stopChan:     make(chan struct{}),
	}
}

func (m *LogMonitor) scanLog() ([]string, error) {
	return readNewLogLines(m.LogFile, &m.lastPosition)
}

func readNewLogLines(logFile string, lastPosition *int64) ([]string, error) {
	f, err := os.Open(logFile)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err == nil && *lastPosition > info.Size() {
		*lastPosition = 0
	}

	_, err = f.Seek(*lastPosition, io.SeekStart)
	if err != nil {
		return nil, err
	}

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	var newLines []string
	for scanner.Scan() {
		newLines = append(newLines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	pos, _ := f.Seek(0, io.SeekCurrent)
	*lastPosition = pos
	return newLines, nil
}

func (m *LogMonitor) Monitor() {

	if f, err := os.Open(m.LogFile); err == nil {
		pos, _ := f.Seek(0, io.SeekEnd)
		m.lastPosition = pos
		f.Close()
	}

	fmt.Println("====== 日志监控启动 ======")
	fmt.Println("文件:", m.LogFile)
	autoLog.Sugar.Infof("当前监控的日志文件:%s", m.LogFile)
	fmt.Println("=========================")

	ticker := time.NewTicker(time.Duration(m.ScanInterval) * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			lines, err := m.scanLog()
			if err != nil {
				if os.IsNotExist(err) {
					logDir := filepath.Dir(m.LogFile)
					files, ferr := findLogFiles(logDir)
					if ferr != nil || len(files) == 0 {
						fmt.Println("日志文件被删除，且未找到新的日志文件")
						continue
					}

					newLogFile := filepath.Join(logDir, files[0])
					fmt.Println("日志文件被删除，切换到新的日志文件:", newLogFile)

					m.LogFile = newLogFile

					if f2, err2 := os.Open(newLogFile); err2 == nil {
						pos2, _ := f2.Seek(0, io.SeekEnd)
						m.lastPosition = pos2
						f2.Close()
					} else {
						m.lastPosition = 0
					}

					currentLogFile = newLogFile
					go func() {
						config.Cfg.BgiLog = newLogFile
						InitBgiLogStatus()
					}()

					fmt.Println("====== 日志监控切换 ======")
					fmt.Println("文件:", m.LogFile)
					autoLog.Sugar.Infof("正在监控的文件:%s", m.LogFile)
					fmt.Println("=========================")

					continue
				}

				fmt.Println("[!] 读取日志错误:", err)
				autoLog.Sugar.Errorf("读取日志错误: %v", err)
				go Notice.SentText(fmt.Sprintf("ABGI-日志监控服务异常: %v", err), config.Cfg.Notice.Type)
				continue
			}

			if len(lines) == 0 {
				continue
			}

			var lastLine string

			for _, line := range lines {

				LogKeywordLog(line)

				if strings.HasPrefix(line, "ABGI") {
					JsLogHandler(line)
				}

				JsLogRestart(line)

				//一条龙结束操作
				if strings.Contains(line, "一条龙和配置组任务结束") {

					go func() {
						archiveConfig, ArchiveRecordMap, groupNameOrder := ArchiveConfig()
						if config.Cfg.Notice.Type == "QQBot" {
							// 一条龙结束独立发送简洁纯文本，保留发送时间并绕过统一通知模板。
							data := BuildQQBotOneDragonCompletion(archiveConfig, ArchiveRecordMap, groupNameOrder, time.Now())
							if err := Notice.SendQQText(Notice.FormatNoticeText(data)); err != nil {
								autoLog.Sugar.Errorf("QQBot一条龙结束通知发送失败: %v", err)
							}
						} else {
							// 其他通知渠道继续使用原来的纯文本汇总格式。
							data := fmt.Sprintf("一条龙和配置组任务结束(%s)\n", time.Now().Format("2006-01-02"))
							sumExecuteTime, _ := time.ParseDuration("0s")
							dataMap := make(map[int]string)

							for _, groupMap := range archiveConfig {
								executeTime, _ := time.ParseDuration("0s")
								for _, segment := range groupMap.Segments {
									if segment.Consuming != "" {
										duration, err := time.ParseDuration(segment.Consuming)
										if err != nil {
											autoLog.Sugar.Errorf("解析时间失败: %v", err)
											continue
										}
										executeTime += duration
									}
								}

								var diff time.Duration
								if archiveRecord, ok := ArchiveRecordMap[groupMap.GroupName]; ok {
									duration, err := time.ParseDuration(archiveRecord)
									if err != nil {
										fmt.Println("条龙和配置组任务结束 解析错误:", err)
										continue
									}
									diff = executeTime - duration
								}

								index := slices.Index(groupNameOrder, groupMap.GroupName)
								dataMap[index] = fmt.Sprintf("%d.【%s--%s】(%s)\n", index, groupMap.GroupName, executeTime, diff)
								sumExecuteTime += executeTime
							}

							keys := make([]int, 0, len(dataMap))
							for k := range dataMap {
								keys = append(keys, k)
							}
							slices.Sort(keys)
							for _, key := range keys {
								data += dataMap[key]
							}

							data += fmt.Sprintf("【%s--%s】\n", "合计", sumExecuteTime)
							// 其他通知渠道保留原有的纯文本结束通知。
							Notice.SentText(data, config.Cfg.Notice.Type)
						}
						autoLog.Sugar.Infof("一条龙和配置组任务结束，所有配置组已归档")

					}()
				}

				// 通知回显会重复包含原文，只有原始收益日志需要记账。
				if strings.Contains(line, "收益") && strings.Contains(line, "经验") && strings.Contains(line, "摩拉") &&
					!strings.Contains(line, "通知发送成功") && !strings.Contains(line, "消息被拦截") {
					// 只写入识别出的团购收益，其他格式继续走本行后续处理和关键词监听。
					if matches := dogFoodGainRegexp.FindStringSubmatch(line); matches != nil {
						abgiSSE.WriteDogFoodNum(matches[1])
						abgiSSE.WriteDogFoodMoraNum(matches[2])
					}
				}

				if strings.Contains(line, "自动吃药：\"发现红血\"，使用小道具") {
					if err := redblood.RecordHealFrom(redblood.RedBloodSourceBGI); err != nil {
						autoLog.Sugar.Errorf("回血统计写入失败: %v", err)
					}
				}

				if strings.Contains(line, "自动吃药：发现复活药，使用小道具") {
					if err := redblood.RecordDeathFrom(redblood.RedBloodSourceBGI); err != nil {
						autoLog.Sugar.Errorf("复活统计写入失败，未发送成功通知: %v", err)
					}
				}

				//首页相关
				//一条龙初始化
				if strings.Contains(line, "参数指定的一条龙配置：") {
					name := strings.ReplaceAll(line, "参数指定的一条龙配置：", "")
					//去除空格
					name = strings.TrimSpace(name)
					InitialOneLongProgress(name)
				}

				if BgiGroupEnd[line] != "" {
					if _, ok := OneLongProgress.Details[BgiGroupEnd[line]]; ok {
						OneLongProgress.Details[BgiGroupEnd[line]] = true
					}
				}

				//配置组名称
				if strings.Contains(line, "配置组") && strings.Contains(line, "开始执行") {
					re := regexp.MustCompile(`"(.*?)"`)
					matches := re.FindStringSubmatch(line)
					if len(matches) > 1 {
						updateStatusState(func(info *bgiLogStatus, runDetail *BGIGroupRunDetail, projects *[]ScriptGroup.Project) {
							info.Group = matches[1]
							autoLog.Sugar.Infof("配置组：【%s】开始执行", matches[1])

							*runDetail = bgiLogTimeForGroup(config.Cfg.BgiLog, info.Group, lastLine)
							info.Timestamp = formatRunDetailTimestamp(*runDetail)

							info.MapTrackingLine = ""
							info.ScriptName = ""
							info.JSProgress = ""

							readConfig := Group.ReadConfig(info.Group)
							*projects = copyProjects(readConfig.Projects)
							info.ConfigurationGroupExecutionProgress = fmt.Sprintf("%d/%d", 0, len(*projects))
						})

					} else {
						updateStatusState(func(info *bgiLogStatus, _ *BGIGroupRunDetail, _ *[]ScriptGroup.Project) {
							info.Group = "未找到配置组"
						})
					}
				}

				// 正常结束和取消结束都要立即刷新当前配置组状态。
				if matches := configGroupEndRegexp.FindStringSubmatch(line); len(matches) > 1 {
					updateStatusState(func(info *bgiLogStatus, runDetail *BGIGroupRunDetail, _ *[]ScriptGroup.Project) {
						info.Group = matches[1]
						autoLog.Sugar.Infof("配置组：【%s】结束执行", matches[1])
						info.MapTrackingLine = "已经结束"
						info.ScriptName = "已经结束"
						info.JSProgress = "已经结束"
						info.ConfigurationGroupExecutionProgress = "已经结束"

					})
				}

				//查找配置组任务执行
				if strings.Contains(line, "配置组任务执行: ") {
					gp := strings.ReplaceAll(line, "配置组任务执行: ", "")
					autoLog.Sugar.Infof("一条龙进度：【%s】", gp)
					updateStatusState(func(info *bgiLogStatus, _ *BGIGroupRunDetail, _ *[]ScriptGroup.Project) {
						info.GroupProgress = gp
					})
				}

				if strings.HasPrefix(line, "→ 开始执行JS脚本: ") {
					re := regexp.MustCompile(`"(.*?)"`)
					matches := re.FindStringSubmatch(line)
					updateStatusState(func(info *bgiLogStatus, _ *BGIGroupRunDetail, projects *[]ScriptGroup.Project) {
						if len(matches) > 1 {
							info.ScriptName = matches[1]
						} else {
							info.ScriptName = "未找到脚本名称"
						}
						index, _ := getProjectIndex(*projects, info.ScriptName)
						info.ConfigurationGroupExecutionProgress = fmt.Sprintf("%d/%d", index, len(*projects))
					})
				}

				//当前运行路线
				if strings.Contains(line, "开始执行地图追踪任务") {
					re := regexp.MustCompile(`"(.*?)"`)
					matches := re.FindStringSubmatch(line)
					updateStatusState(func(info *bgiLogStatus, _ *BGIGroupRunDetail, projects *[]ScriptGroup.Project) {
						if len(matches) > 1 {
							info.MapTrackingLine = matches[1]
							index, _ := getProjectIndex(*projects, info.MapTrackingLine)
							if index != 0 {
								info.ConfigurationGroupExecutionProgress = fmt.Sprintf("%d/%d", index, len(*projects))
							}
						} else {
							info.MapTrackingLine = "未找到地图追踪路线"
						}
					})
				}

				//js进度
				if strings.Contains(line, "当前进度") || strings.Contains(line, ": 开始执行") {
					updateStatusState(func(info *bgiLogStatus, _ *BGIGroupRunDetail, _ *[]ScriptGroup.Project) {
						info.JSProgress = line
					})
				}

				//if pr1.MatchString(line) {
				//	updateStatusState(func(info *bgiLogStatus, _ *BGIGroupRunDetail, _ *[]ScriptGroup.Project) {
				//		info.JSProgress = line
				//	})
				//}

				//原神闪退检测
				if strings.Contains(line, "当前获取焦点的窗口不是原神，尝试恢复窗口") {
					go Notice.SentText("当前获取焦点的窗口不是原神，尝试恢复窗口", config.Cfg.Notice.Type)
					autoLog.Sugar.Infof("当前获取焦点的窗口不是原神，尝试恢复窗口")

				}

				lastLine = line
			}
		case <-m.stopChan:
			fmt.Println("[i] 日志监控已退出:", m.LogFile)
			return
		}
	}
}

func (m *LogMonitor) Stop() {
	close(m.stopChan)
}

var (
	user32         = syscall.NewLazyDLL("user32.dll")
	procKeybdEvent = user32.NewProc("keybd_event")
)

const (
	VK_LWIN         = 0x5B // 左 Win 键
	VK_D            = 0x44 // D 键
	KEYEVENTF_KEYUP = 0x0002
)

// 调用 Windows API 模拟键盘事件
func keybdEvent(bVk byte, bScan byte, dwFlags uint32, dwExtraInfo uintptr) {
	procKeybdEvent.Call(
		uintptr(bVk),
		uintptr(bScan),
		uintptr(dwFlags),
		dwExtraInfo,
	)
}

// Win+D 返回桌面
func pressWinD() {
	keybdEvent(VK_LWIN, 0, 0, 0)               // 按下 Win
	keybdEvent(VK_D, 0, 0, 0)                  // 按下 D
	time.Sleep(50 * time.Millisecond)          // 稍微延迟
	keybdEvent(VK_D, 0, KEYEVENTF_KEYUP, 0)    // 松开 D
	keybdEvent(VK_LWIN, 0, KEYEVENTF_KEYUP, 0) // 松开 Win
}

func aaa() {
	autoLog.Sugar.Infof("正在执行会话关闭后操作...")
	time.Sleep(2 * time.Second)

	// 返回 Windows 桌面（Win + D）
	pressWinD()

	time.Sleep(1 * time.Second)

	// 按下 Alt + M
	robotgo.KeyDown("alt")
	robotgo.KeyTap("m")
	time.Sleep(500 * time.Millisecond)
	robotgo.KeyUp("alt")
	robotgo.KeyUp("m")

	time.Sleep(100 * time.Millisecond)

	// 按两次 Enter，间隔 0.3 秒
	robotgo.KeyTap("enter")
	time.Sleep(300 * time.Millisecond)
	robotgo.KeyTap("enter")

	autoLog.Sugar.Infof("操作完成！")
}

// 读取文件
func GetLogInfo(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	var lines []string
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}

	return strings.Join(lines, "\n"), nil

}
