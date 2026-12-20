package bgiStatus

import (
	"archive/zip"
	"auto-bgi/BackpackStatistics"
	"auto-bgi/JsScript/ArtifactExpCount"
	"auto-bgi/JsScript/BagScan"
	"auto-bgi/JsScript/TeyvatNotebook"
	"auto-bgi/Notice"
	"auto-bgi/ScriptRepo"
	"auto-bgi/abgiConstant"
	"auto-bgi/autoLog"
	"auto-bgi/backupmanager"
	"auto-bgi/bgipath"
	"auto-bgi/config"
	"auto-bgi/control"
	"auto-bgi/genshin/maintenance"
	"auto-bgi/models"
	"auto-bgi/tools"
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/agnivade/levenshtein"
	"github.com/fsnotify/fsnotify"
	"github.com/robfig/cron/v3"
)

// 检查当前 Windows 用户/会话中的程序是否在运行
func IsWechatRunning(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}

	args := []string{
		"/FI", fmt.Sprintf("IMAGENAME eq %s", name),
	}
	if username := strings.TrimSpace(control.GetSysTemUser()); username != "" {
		args = append(args, "/FI", fmt.Sprintf("USERNAME eq %s", username))
	}
	if sessionID, ok := currentProcessSessionID(); ok {
		args = append(args, "/FI", fmt.Sprintf("SESSION eq %d", sessionID))
	}
	args = append(args, "/NH")

	cmd := exec.Command("tasklist", args...)
	//autoLog.Sugar.Infof("执行命令：%s", cmd.String())
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	output, err := cmd.Output()
	if err != nil {

		autoLog.Sugar.Error(name+" 是否在运行:", err)
		return false
	}

	return strings.Contains(strings.ToLower(string(output)), strings.ToLower(name))
}

func CheckBetterGIStatus() {
	cronTab := cron.New(cron.WithSeconds())
	spec := "*/50 * * * * *"

	// 共享检测状态覆盖重复启动的轮询器；首次采样只初始化，关闭需要再次确认。
	task := pollBetterGIStatus
	task()

	if _, err := cronTab.AddFunc(spec, task); err != nil {
		autoLog.Sugar.Errorf("添加定时任务失败: %v", err)
		return
	}

	cronTab.Start()
	select {}
}

var GIRunning = true

func CheckGIStatus() {
	cronTab := cron.New(cron.WithSeconds())
	spec := "*/50 * * * * *"
	var observedMaintenanceEpoch uint64

	task := func() {
		running := IsWechatRunning("YuanShen.exe")
		active, epoch := maintenance.Snapshot()
		if active || epoch != observedMaintenanceEpoch {
			observedMaintenanceEpoch = epoch
			GIRunning = running
			return
		}
		if running != GIRunning {
			if running {
				autoLog.Sugar.Infof("YuanShen 正在运行: %s", time.Now().Format("2006-01-02 15:04:05"))
			} else {

				Notice.SentText("YuanShen 已经关闭:"+config.Cfg.Content, config.Cfg.Notice.Type)
				autoLog.Sugar.Infof("YuanShen 已关闭: %s", time.Now().Format("2006-01-02 15:04:05"))
			}
			GIRunning = running
		}
	}

	if _, err := cronTab.AddFunc(spec, task); err != nil {
		autoLog.Sugar.Errorf("添加定时任务失败: %v", err)
		return
	}

	cronTab.Start()
	select {}
}

func TodayHarvest(fileName string) (map[string]int, error) {

	autoLog.Sugar.Infof("今日收获统计")
	re := regexp.MustCompile(`^交互或拾取："([^"]*)"`)

	filename := filepath.Clean(fmt.Sprintf("%s\\log\\%s", config.Cfg.BetterGIAddress, fileName))

	file, err := os.Open(filename)
	if err != nil {
		return nil, fmt.Errorf("TodayHarvest打开文件失败: %v", err)
	}
	defer file.Close()

	// 初始化map用于存储物品和出现次数
	harvestStats := make(map[string]int)

	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := scanner.Text()

		// 第一种匹配（交互或拾取）
		if matches := re.FindAllStringSubmatch(line, -1); matches != nil {
			for _, match := range matches {
				if len(match) > 1 {
					item := match[1]
					harvestStats[item]++
				}
			}

		}

	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取文件错误: %v", err)
	}

	return harvestStats, nil
}

type Material struct {
	Data     string
	Cl       string
	Num      string
	Source   string `json:"Source,omitempty"`   // 数据来源，仅脚本适配记录需要填写。
	Category string `json:"Category,omitempty"` // 外部脚本自己的页签分类。
}

// BagStatistics 保留无参数入口，统计内容只来自提瓦特记事本和本地脚本。
func BagStatistics() ([]Material, error) {
	return BagStatisticsForAccount(nil)
}

// BagStatisticsForAccount 保留旧调用协议，account 只用于选择背包扫描账户。
func BagStatisticsForAccount(account *string) ([]Material, error) {

	autoLog.Sugar.Infof("背包统计")

	var bags []Material
	var bag Material

	if TeyvatNotebook.IsInstalled(config.Cfg.BetterGIAddress) {
		// 安装提瓦特记事本后统一使用它的数据，读取失败也不回退旧脚本，避免重复统计。
		notebookRecords, err := TeyvatNotebook.List(config.Cfg.BetterGIAddress)
		if err != nil {
			autoLog.Sugar.Errorf("读取提瓦特记事本统计失败: %v", err)
		} else {
			for _, record := range notebookRecords {
				bags = append(bags, Material{
					Data:   record.Data,
					Cl:     record.Cl,
					Num:    record.Num,
					Source: "TeyvatNotebook",
				})
			}
		}
	} else {
		// 未安装提瓦特记事本时继续兼容原有三路统计脚本。
		morasStatistics, _ := MorasStatistics()
		bags = append(bags, morasStatistics...)

		yuanShiStatistics, _ := YuanShiStatistics()
		bags = append(bags, yuanShiStatistics...)

		expBottleStatistics, err := ArtifactExpCount.List(config.Cfg.BetterGIAddress)
		if err != nil {
			autoLog.Sugar.Infof("没有相关JS:ArtifactExpCount: %v", err)
		} else {
			for _, record := range expBottleStatistics {
				bags = append(bags, Material{
					Data: record.Data,
					Cl:   record.Cl,
					Num:  record.Num,
				})
			}
		}
	}

	// 背包扫描是独立的文本记录脚本，与提瓦特记事本并行加入旅行者札记。
	if account != nil || BagScan.IsInstalled(config.Cfg.BetterGIAddress) {
		var bagScanRecords []BagScan.Record
		var err error
		if account == nil {
			bagScanRecords, err = BagScan.List(config.Cfg.BetterGIAddress)
		} else {
			bagScanRecords, err = BagScan.ListAccount(config.Cfg.BetterGIAddress, *account)
		}
		if err != nil {
			autoLog.Sugar.Errorf("读取背包扫描统计失败: %v", err)
			return nil, err
		} else {
			for _, record := range bagScanRecords {
				bags = append(bags, Material{
					Data:     record.Data,
					Cl:       record.Cl,
					Num:      record.Num,
					Source:   "BagScan",
					Category: record.Category,
				})
			}
		}
	}

	if len(bags) == 0 {
		bag.Data = "没有数据"
		bag.Cl = "没有数据"
		bag.Num = "没有数据"
		bags = append(bags, bag)
	}

	return bags, nil
}

// CheckBag 未确认默认身份或库存归属时返回错误，避免误报背包容量正常。
func CheckBag() (map[string]int64, error) {
	_, getBagInfo, _, err := config.DefaultBagInfo()
	if err != nil {
		return nil, err
	}
	allItems := make(map[string]int64)
	for s, nodes := range getBagInfo {
		if s == "贵重收集物" || s == "木材" {
			continue
		}
		for _, node := range nodes {
			if node.Number >= 8000 {
				autoLog.Sugar.Infof("背包检查: %s 数量超过8000", node.Name)
				allItems[node.Name] = node.Number
			}
		}
	}
	return allItems, nil
}

// 原石统计
func YuanShiStatistics() ([]Material, error) {
	autoLog.Sugar.Infof("原石统计")
	var bags []Material
	filename, err := bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "JsScript", "OCR读取当前抽卡资源并发送通知", "Resources_log.txt")
	if err != nil {
		return bags, err
	}
	file, err := os.Open(filename)
	if err != nil {
		autoLog.Sugar.Errorf("没有相关JS:OCR读取当前抽卡资源并发送通知")
		return bags, err
	}
	defer file.Close()

	// 创建一个扫描器来读取文件
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var bag Material
		line := scanner.Text()
		split := strings.Split(line, " —— ")
		if len(split) < 4 {
			continue
		}
		bag.Data = split[0]

		bag.Cl = "原石"

		yuanShiNum := split[3]
		//提取数字
		re := regexp.MustCompile(`\d+`)
		num := re.FindString(yuanShiNum)
		bag.Num = num

		bags = append(bags, bag)
	}
	// 扫描中途失败时向调用方报告，已解析的有效记录仍可使用。
	return bags, scanner.Err()
}

// 摩拉统计
func MorasStatistics() ([]Material, error) {
	var bags []Material
	autoLog.Sugar.Infof("摩拉统计")
	filename, err := bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "JsScript", "OCR读取当前摩拉记录并发送通知", "mora_log.txt")
	if err != nil {
		return bags, err
	}
	// 打开文件
	file, err := os.Open(filename)
	if err != nil {
		autoLog.Sugar.Infof("没有相关JS")
		return bags, err
	}
	defer file.Close()

	// 创建一个扫描器来读取文件
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var bag Material
		line := scanner.Text()
		// 旧脚本可能混入空行或损坏记录，先校验分隔符再访问字段。
		split := strings.SplitN(line, " - ", 2)
		if len(split) != 2 {
			continue
		}
		bag.Data = split[0]

		ClNum := strings.SplitN(split[1], ":", 2)
		if len(ClNum) != 2 {
			continue
		}
		bag.Cl = ClNum[0]
		bag.Num = ClNum[1]
		bags = append(bags, bag)
	}
	// 保留已解析记录，同时让日报能够记录文件读取异常。
	return bags, scanner.Err()
}

// DeleteBagStatistics 保留旧接口，但不再删除已停用的原神背包历史。
func DeleteBagStatistics() string {
	autoLog.Sugar.Infof("原神背包历史已停用，跳过 BackpackRecord 清理")
	var cleanupErrors []string

	if TeyvatNotebook.IsInstalled(config.Cfg.BetterGIAddress) {
		// 提瓦特记事本按每个账号文件保留最近三批记录，不再清理旧摩拉和原石文件。
		if err := TeyvatNotebook.Delete(config.Cfg.BetterGIAddress); err != nil {
			autoLog.Sugar.Errorf("清理提瓦特记事本统计失败: %v", err)
			cleanupErrors = append(cleanupErrors, fmt.Sprintf("提瓦特记事本清理失败: %v", err))
		} else {
			autoLog.Sugar.Infof("清理提瓦特记事本统计成功，已保留最近3批记录")
		}
	} else {
		autoLog.Sugar.Infof("清理摩拉统计")
		DeleteMoLa()

		autoLog.Sugar.Infof("清理原石统计")
		DeleteYuanShi()
	}

	// 背包扫描按账户分别保留最近三次扫描，切换当前查看账户不改变全局清理范围。
	if BagScan.IsInstalled(config.Cfg.BetterGIAddress) {
		if err := BagScan.Delete(config.Cfg.BetterGIAddress); err != nil {
			autoLog.Sugar.Errorf("清理背包扫描统计失败: %v", err)
			cleanupErrors = append(cleanupErrors, fmt.Sprintf("背包扫描清理失败: %v", err))
		} else {
			autoLog.Sugar.Infof("清理背包扫描统计成功，已保留最近3次扫描")
		}
	}

	if len(cleanupErrors) > 0 {
		message := "清理部分失败：" + strings.Join(cleanupErrors, "；")
		autoLog.Sugar.Errorf("%s", message)
		return message
	}

	autoLog.Sugar.Infof("清理成功，原神背包历史保留")
	return "清理成功；原神背包历史功能已取消，历史数据保留"
}

type DogFood struct {
	FileName     string
	Mark         string
	ActivateTime string
	Detail       []string
}

// 获取当前配置组
func FindLastGroup(filename string) (group string, timestamp string, err error) {
	file, err := os.Open(filename)
	if err != nil {
		return "", "", err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)

	var prevLine string
	for scanner.Scan() {
		line := scanner.Text()
		// 拼接上一行和当前行
		combined := prevLine + " " + line

		// 正则匹配时间和配置组
		pattern := `\[(\d{2}:\d{2}:\d{2}\.\d{3})\]\s+\[INF\].*?配置组 "(.*?)" 加载完成，共\d+个脚本，开始执行`
		re := regexp.MustCompile(pattern)

		matches := re.FindStringSubmatch(combined)
		if matches != nil {
			timestamp = matches[1]
			group = matches[2]
		}

		prevLine = line
	}

	if err := scanner.Err(); err != nil {
		return "", "", err
	}

	if group == "" {
		return "", "", fmt.Errorf("没有找到匹配的行")
	}

	return group, timestamp, nil
}

// 获取配置组进度
func GetGroupP(group string) string {
	file, err := os.Open("OneLongTask.txt")
	if err != nil {
		fmt.Println("打开文件失败：", err)
		return "未知"
	}
	defer file.Close()
	totalLines := 0
	gouliangLines := 0

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		totalLines++
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, group) {
			gouliangLines = totalLines
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Println("读取文件出错：", err)
		return "未知"
	}

	return fmt.Sprintf("%d/%d", gouliangLines, totalLines)
}

// 读取manifest.json的version号
func ReadVersion(filePath string) string {
	// 打开文件
	Path := filepath.Join(filePath, "manifest.json")
	file, err := os.Open(Path)
	if err != nil {
		fmt.Println("打开文件失败:", err)
	}
	defer file.Close()
	// 文件内容转map
	var data map[string]interface{}
	decoder := json.NewDecoder(file)
	err = decoder.Decode(&data)
	if err != nil {
		return "未知版本"
	}
	// 获取version
	version, ok := data["version"].(string)
	if !ok {
		return "未知版本"
	}
	return version

}

func GetAutoArtifactsPro() ([]DogFood, error) {
	// 获取当前目录下所有 .txt 文件
	recordDir, err := bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "JsScript", "AAA-Artifacts-Bulk-Supply", "records")
	if err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(recordDir, "*.txt"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("未找到任何txt文件")
	}
	var data []DogFood
	for _, filename := range files {
		file, err := os.Open(filename)

		if err != nil {

			autoLog.Sugar.Errorf("打开文件失败: %s, 错误: %v\n", filename, err)
			continue
		}
		defer file.Close()

		var dogFood DogFood

		dogFood.FileName = filepath.Base(filename)

		scanner := bufio.NewScanner(file)
		inHistory := false
		Asum := 0

		for scanner.Scan() {
			line := scanner.Text()
			if strings.Contains(line, "上次激活收尾路线时间: ") {
				timeStr := strings.ReplaceAll(line, "上次激活收尾路线时间: ", "")
				parsedTime, err := time.Parse(time.RFC3339, timeStr)
				if err != nil {
					fmt.Println("Error parsing time:", err)
				}
				//加8小时
				parsedTime = parsedTime.Add(8 * time.Hour)
				dogFood.ActivateTime = "上次激活收尾路线时间: " + parsedTime.Format("2006-01-02 15:04:05")
			}

			if !inHistory {
				if strings.Contains(line, "上次运行收尾路线") {
					replace := strings.ReplaceAll(line, "上次运行收尾路线：", "")
					dogFood.Mark = replace
					inHistory = true
				}
				continue
			}

			dogFood.Detail = append(dogFood.Detail, line)

		}

		for _, s := range dogFood.Detail {
			if strings.Contains(s, "额外A") {
				Asum++
			} else {
				break
			}
		}
		dogFood.Mark = dogFood.Mark + fmt.Sprintf("(连续%d个A)", Asum)

		data = append(data, dogFood)

		if err := scanner.Err(); err != nil {

			autoLog.Sugar.Errorf("读取文件出错: %s, 错误: %v\n", filename, err)
		}

	}

	return data, nil
}

type EarningsData struct {
	Dates  []string `json:"dates"`
	Line   []string `json:"line"`
	DogExp []int    `json:"dogExp"`
	Mora   []int    `json:"mora"`
}

func GetAutoArtifactsPro2(fileName string) (*EarningsData, error) {

	autoLog.Sugar.Infof("狗粮查询")
	filePath, err := bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "JsScript", "AAA-Artifacts-Bulk-Supply", "records", fileName)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	data := &EarningsData{}
	inHistory := false

	for scanner.Scan() {

		line := scanner.Text()
		if !inHistory {
			if strings.Contains(line, "上次运行收尾路线") {
				inHistory = true
			}
			continue
		}
		// 1. 分割字符串，获取日期部分
		parts := strings.Split(line, "，")
		if len(parts) != 4 {
			autoLog.Sugar.Errorf("字符串格式不正确，无法提取日期。")
			continue
		}
		//日期

		// 路线
		re := regexp.MustCompile(`[a-zA-Z]`)

		letters := re.FindAllString(parts[1], -1)

		// 狗粮
		DogExpNum := strings.ReplaceAll(parts[2], "狗粮经验", "")
		number, _ := strconv.Atoi(DogExpNum)
		if number <= -1 {
			number = 0
		}

		// 摩拉
		MoraNum := strings.ReplaceAll(parts[3], "摩拉", "")
		number2, _ := strconv.Atoi(MoraNum)
		if number2 <= -1 {
			number2 = 0

		}

		date := strings.ReplaceAll(parts[0], "日期:", "")
		data.Dates = append(data.Dates, date)
		data.Line = append(data.Line, letters[0])
		data.DogExp = append(data.DogExp, number)
		data.Mora = append(data.Mora, number2)

	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return data, nil
}

// IsStringInDictionaryCategory 检查一个字符串是否包含字典数组中的任何词语
func IsStringInDictionaryCategory(target string, dictionary []string) bool {
	for _, word := range dictionary {
		if strings.Contains(target, word) {
			return true // 如果找到任何一个词语，就返回 true
		}
	}
	return false // 遍历完所有词语都没有找到，则返回 false
}

// 定义一个结构体来存储键值对
type KeyValue struct {
	Key   string
	Value int
}

// 圣遗物关键词保留套装名和常见识别片段，避免单字“家”误命中“皇家”等普通物品名称。
var Relics = []string{"冒险家", "游医", "幸运儿", "险家", "医的", "运儿",
	"方巾", "枭羽", "怀钟", "药壶", "银莲", "怀表", "尾羽", "头带", "金杯", "之花", "之杯",
	"沙漏", "绿花", "银冠", "鹰羽", "冒险", "游医的", "教官", "战狂", "流放"}

// LogAnalysis 分析日志材料，返回记录次数至少为 10 的材料及分类、原始值和关注状态。
func LogAnalysis(fileName string) []map[string]interface{} {
	// 记录日志分析开始
	autoLog.Sugar.Infof("日志分析")
	// 获取今日收获的数据，忽略错误
	res, _ := TodayHarvest(fileName)

	// 保留原有关注查询，将纯统计逻辑独立出来，避免分类和原始值依赖数据库。
	focused := make(map[string]bool)
	for _, item := range BackpackStatistics.List() {
		focused[item.Material] = true
	}
	return buildLogAnalysisData(res, focused)
}

// logAnalysisRawItem 保留名称清理和材料归并之前的日志名称及记录次数。
type logAnalysisRawItem struct {
	Name  string `json:"name"`  // 日志中的原始名称，保留特殊字符和识别差异。
	Count int    `json:"count"` // 该原始名称在日志中出现的次数。
}

// buildLogAnalysisData 沿用既有匹配和数量阈值，仅补充分类及原始值明细。
func buildLogAnalysisData(res map[string]int, focused map[string]bool) []map[string]interface{} {
	var syw = 0 // 圣遗物计数器
	var xie = 0 // 螃蟹计数器
	// 专项归并的原始值与专项计数同步，避免混入旧逻辑最终舍弃的模糊匹配结果。
	var relicRawItems, crabRawItems []logAnalysisRawItem

	// 创建一个map用于存储材料统计结果
	data := make(map[string]int)
	// 每个归并后的材料保留全部原始条目，前端无需猜测或反推原始名称。
	rawItems := make(map[string][]logAnalysisRawItem)

	// 遍历今日收获的每个项目及其数量
	for item, count := range res {
		rawItem := logAnalysisRawItem{Name: item, Count: count}

		// 清理项目名称，移除特殊字符
		item = strings.ReplaceAll(item, "·", "")
		item = strings.ReplaceAll(item, "。", "")

		// 鳗类和蟹类优先按统一规则归并，不再交给圣遗物关键词或模糊匹配判断。
		normalizedName := abgiConstant.NormalizeMaterialName(item)
		if normalizedName == "鳗鱼" {
			data[normalizedName] += count
			rawItems[normalizedName] = append(rawItems[normalizedName], rawItem)
		} else if normalizedName == "螃蟹" {
			xie += count // 增加螃蟹计数
			crabRawItems = append(crabRawItems, rawItem)
		} else if IsStringInDictionaryCategory(item, Relics) {
			syw += count // 增加圣遗物计数
			relicRawItems = append(relicRawItems, rawItem)
		} else {
			// 处理普通材料
			material := abgiConstant.Material
			var name = item           // 最匹配的材料名称
			var bestSim float64 = 0.0 // 最高相似度

			// 遍历所有材料进行匹配
			for _, m := range material {
				// 特殊处理：月萤虫视为晶蝶
				if item == "月萤虫" {
					name = "晶蝶"
					bestSim = 1.0
					break
				}

				// 计算当前材料与日志项目的相似度
				_, f := ComputeDistance(item, m)
				if f > bestSim { // 找到更相似的匹配
					bestSim = f
					name = m
				}
			}

			// 如果相似度达不到阈值，则视为未知
			if bestSim < 0.1 {
				autoLog.Sugar.Infof("未判断出的材料:%s", item)
			}
			data[name] += count
			rawItems[name] = append(rawItems[name], rawItem)
		}

	}

	data["圣遗物"] = syw
	data["螃蟹"] = xie
	rawItems["圣遗物"] = relicRawItems
	rawItems["螃蟹"] = crabRawItems

	// 保持原有至少 10 次的展示阈值，不改变统计范围。
	var mapDatas []map[string]interface{}
	for s, i2 := range data {
		mapData := make(map[string]interface{})
		if i2 >= 10 {
			mapData["name"] = s
			mapData["count"] = i2
			mapData["isFocus"] = focused[s]

			// 复用统一材料分类，圣遗物单独展示，未配置分类的材料明确标为未分类。
			category := string(abgiConstant.MaterialCategoryMap[s])
			if s == "圣遗物" {
				category = "圣遗物"
			} else if category == "" {
				category = "未分类"
			}
			mapData["category"] = category

			// 原始值按次数降序、名称升序排列，避免映射遍历导致每次显示顺序不同。
			originals := rawItems[s]
			sort.Slice(originals, func(i, j int) bool {
				if originals[i].Count != originals[j].Count {
					return originals[i].Count > originals[j].Count
				}
				return originals[i].Name < originals[j].Name
			})
			mapData["rawItems"] = originals
			mapDatas = append(mapDatas, mapData)
		}
	}

	return mapDatas

}

// 相似的计算
func ComputeDistance(a, b string) (int, float64) {
	distance := levenshtein.ComputeDistance(a, b)
	//fmt.Println("编辑距离:", distance)

	// 转化为相似度（0~1之间）
	similarity := 1 - float64(distance)/float64(max(len([]rune(a)), len([]rune(b))))
	//fmt.Printf("相似度: %.2f\n", similarity)
	return distance, similarity
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func findLogFiles(dirPath string) ([]string, error) {
	pattern := filepath.Join(dirPath, "*.log")

	files, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}

	// 保存文件名和时间
	type fileInfo struct {
		name string
		time time.Time
	}

	var fileInfos []fileInfo
	for _, f := range files {
		info, err := os.Stat(f)
		if err != nil {
			continue // 读取失败跳过
		}
		fileInfos = append(fileInfos, fileInfo{
			name: filepath.Base(f),
			time: info.ModTime(),
		})
	}

	// 按时间倒序排序
	sort.Slice(fileInfos, func(i, j int) bool {
		return fileInfos[i].time.After(fileInfos[j].time)
	})

	// 只返回文件名
	var filenames []string
	for _, fi := range fileInfos {
		filenames = append(filenames, fi.name)
	}

	return filenames, nil
}

func FindLogFiles1Remote(dirPath string) ([]string, error) {
	// 匹配 OneRemote.log_20250810.md 这种文件名
	pattern := filepath.Join(dirPath, "OneRemote.log_*.md")

	files, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}

	// 保存文件名和修改时间
	type fileInfo struct {
		name string
		time time.Time
	}

	var fileInfos []fileInfo
	for _, f := range files {
		info, err := os.Stat(f)
		if err != nil {
			continue // 读取失败跳过
		}
		fileInfos = append(fileInfos, fileInfo{
			name: filepath.Base(f), // 只保存文件名
			time: info.ModTime(),
		})
	}

	// 按修改时间倒序排序（最新的在前）
	sort.Slice(fileInfos, func(i, j int) bool {
		return fileInfos[i].time.After(fileInfos[j].time)
	})

	// 只返回文件名
	var filenames []string
	for _, fi := range fileInfos {
		filenames = append(filenames, fi.name)
	}

	return filenames, nil
}

// 解压 zip 中 repo 文件夹的内容
func UnzipRepo(zipPath, outputDir, targetPrefix string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	rootPrefix := ""
	if len(r.File) > 0 {
		parts := strings.SplitN(r.File[0].Name, "/", 2)
		if len(parts) > 1 {
			rootPrefix = parts[0] + "/"
		}
	}

	fullTarget := rootPrefix + targetPrefix

	for _, f := range r.File {
		if !strings.HasPrefix(f.Name, fullTarget) {
			continue // 跳过不在 repo/ 下的内容
		}

		relPath := strings.TrimPrefix(f.Name, fullTarget)
		fpath := filepath.Join(outputDir, relPath)

		if f.FileInfo().IsDir() {
			os.MkdirAll(fpath, os.ModePerm)
			continue
		}

		if err := os.MkdirAll(filepath.Dir(fpath), os.ModePerm); err != nil {
			return err
		}

		rc, err := f.Open()
		if err != nil {
			return err
		}
		defer rc.Close()

		outFile, err := os.Create(fpath)
		if err != nil {
			return err
		}
		defer outFile.Close()

		_, err = io.Copy(outFile, rc)
		if err != nil {
			return err
		}
	}

	return nil
}

// 下载文件
func downloadFile(filename, url string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	out, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, resp.Body)
	return err
}

// zipDir 压缩 sourceDir 到 zipFilePath
// keepRoot = true 时会在压缩包中保留 sourceDir 的目录名
func ZipDir(sourceDir, zipFilePath string, keepRoot bool) error {

	////清理历史备份
	//_ = ClearDir("Users")

	fmt.Println("压缩目录:", sourceDir)
	fmt.Println("输出文件:", zipFilePath)

	zipFile, err := os.Create(zipFilePath)
	if err != nil {
		return err
	}
	defer zipFile.Close()

	zipWriter := zip.NewWriter(zipFile)
	defer zipWriter.Close()

	base := filepath.Clean(sourceDir)
	parent := filepath.Dir(base)

	err = filepath.Walk(base, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			// ✅ 不写入目录条目，让解压自动生成
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}

		// 计算压缩包内路径
		var relPath string
		if keepRoot {
			relPath, _ = filepath.Rel(parent, path) // 保留根目录
		} else {
			relPath, _ = filepath.Rel(base, path) // 去掉根目录
		}

		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(relPath) // ✅ 统一分隔符
		header.Method = zip.Deflate

		writer, err := zipWriter.CreateHeader(header)
		if err != nil {
			return err
		}

		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()

		_, err = io.Copy(writer, file)
		return err
	})

	return err
}

// Backup 使用备份管理服务创建本地 BGI User 归档，并执行保留数量清理。
func Backup() error {

	autoLog.Sugar.Infof("开始备份user文件夹")
	backupConfig := backupmanager.Config{
		RuntimeRoot:     ".",
		BetterGIAddress: config.Cfg.BetterGIAddress,
		LocalPath:       config.Cfg.Backup.LocalPath,
		MaxBGICount:     config.Cfg.Backup.MaxBGICount,
		MaxABGICount:    config.Cfg.Backup.MaxABGICount,
	}
	autoLog.Sugar.Infof("手动 BGI 备份开始: localPath=%s maxKeep=%d", backupConfig.LocalPath, backupConfig.MaxBGICount)
	record, err := backupmanager.DefaultService().CreateLocalBGI(context.Background(), backupConfig)
	if err != nil {
		Notice.SendBackupResultNotification(backupmanager.KindBGI, []backupmanager.Destination{backupmanager.DestinationLocal}, backupmanager.RunResult{}, err, config.Cfg.Backup.NotificationType)
		autoLog.Sugar.Errorf("手动 BGI 备份失败: localPath=%s maxKeep=%d error=%v", backupConfig.LocalPath, backupConfig.MaxBGICount, err)
		return fmt.Errorf("备份失败")
	}

	autoLog.Sugar.Infof("手动 BGI 备份完成: file=%s createdAt=%s bytes=%d localPath=%s", record.Name, record.CreatedAt.Format(time.RFC3339), record.Bytes, backupConfig.LocalPath)
	Notice.SendBackupResultNotification(backupmanager.KindBGI, []backupmanager.Destination{backupmanager.DestinationLocal}, backupmanager.RunResult{
		Items: []backupmanager.ResultItem{{Record: record, Message: "备份成功"}},
	}, nil, config.Cfg.Backup.NotificationType)
	return nil
}

type GroupMap struct {
	//标题
	Title  string
	Detail GroupDetail
}

type GroupDetail struct {
	// 开始时间
	StartTime string
	// 结束时间
	EndTime string
	// 执行时间
	ExecuteTime string
}

// 提取文件名字日期
func GetFileNameDate(filePath string) string {

	fileName := filepath.Base(filePath)

	//提取文件名字的数字
	// 正则表达式匹配数字
	re := regexp.MustCompile(`\d+`)
	// 查找所有匹配项
	matches := re.FindAllString(fileName, -1)
	// 检查是否找到匹配项
	if len(matches) > 0 {
		//格式化转换
		formatted := matches[0][:4] + "-" + matches[0][4:6] + "-" + matches[0][6:]

		return formatted
	}
	return ""
}

// 日志分析
// GroupTime 函数用于分析日志文件并按配置组进行分组统计
// 参数:
//
//	fileName - 日志文件名
//
// 返回值:
//
//	[]LogAnalysis2Struct - 分析结果的结构体切片
func GroupTime(fileName string) ([]LogAnalysis2Struct, []string) {
	// 构建完整的日志文件路径
	filePath := filepath.Join(config.Cfg.BetterGIAddress, "log")
	fullPath := filepath.Join(filePath, fileName)
	date := GetFileNameDate(fileName) // 从文件名中提取日期

	// 打开日志文件
	file, err := os.Open(fullPath)
	if err != nil {
		fmt.Println("GroupTime无法打开日志文件:", err)
		return nil, nil
	}
	defer file.Close() // 确保文件在函数结束时关闭

	// 创建文件读取器
	reader := bufio.NewReader(file)

	// 🔹正则提前编译（避免循环里重复编译）
	startRegexp := regexp.MustCompile(`配置组 "(.*?)" 加载完成`)
	// 配置组结束日志同时兼容正常完成和取消导致的未成功完成两种格式。
	endRegexp := regexp.MustCompile(`配置组 "(.*?)" (?:执行结束|未成功完成，结果:\s*Cancelled)`)
	// 初始化变量
	var logAnalysis2Structs []LogAnalysis2Struct
	var currentStruct *LogAnalysis2Struct
	var lastLine string

	//配置组顺序
	var groupNameOrder []string

	// 逐行读取文件内容
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				//autoLog.Sugar.Infof("分析完毕")
				// 🔹文件结束时检查是否有未结束的配置组
				if currentStruct != nil {
					logAnalysis2Structs = append(logAnalysis2Structs, *currentStruct)
				}
				break
			}
			autoLog.Sugar.Errorf("配置组分析文件出错: %v", err)
			break
		}

		// 默认时间戳
		timestampLine := lastLine
		if tools.HasTimestamp(line) {
			timestampLine = line
		}
		if timestampLine == "" {
			// 防止开头无时间戳导致空值
			timestampLine = date + " 00:00:00"
		}

		// 配置组开始
		if matches := startRegexp.FindStringSubmatch(line); len(matches) > 1 {
			// 🔹记录配置组顺序
			groupNameOrder = append(groupNameOrder, matches[1])
			currentStruct = &LogAnalysis2Struct{
				GroupName:    matches[1],
				ErrorSummary: make(map[string]int),
				SumIncome:    make(map[string]int),
			}
			if t, err := tools.ExtractLogTime2(date, timestampLine); err == nil {
				seg := ExecutionSegment{StartTime: t}
				currentStruct.Segments = append(currentStruct.Segments, seg)
			}
		}

		// 配置组结束
		if currentStruct != nil {
			if matches := endRegexp.FindStringSubmatch(line); len(matches) > 1 && matches[1] == currentStruct.GroupName || strings.Contains(line, "主窗体实例化") {
				if t, err := tools.ExtractLogTime2(date, timestampLine); err == nil {
					segIdx := len(currentStruct.Segments) - 1
					segStart := currentStruct.Segments[segIdx].StartTime
					currentStruct.Segments[segIdx].EndTime = t
					currentStruct.Segments[segIdx].Consuming =
						tools.CalculateDuration(segStart, t)
				}

				// 🔹统计错误（按子任务聚合）
				for _, subTask := range currentStruct.LogAnalysis2Json {
					for errStr, count := range subTask.Errors {
						currentStruct.ErrorSummary[errStr] += count
					}
				}

				logAnalysis2Structs = append(logAnalysis2Structs, *currentStruct)
				currentStruct = nil
			}
		}

		// 内置任务结束行独立于配置组边界处理，保留一条龙的嵌套范围。
		lastLine = line
	}

	// 🔹合并同名配置组（分段执行支持）
	merged := make(map[string]*LogAnalysis2Struct)
	for _, s := range logAnalysis2Structs {
		m, ok := merged[s.GroupName]
		if !ok {
			copyS := s
			if copyS.ErrorSummary == nil {
				copyS.ErrorSummary = make(map[string]int)
			}
			if copyS.SumIncome == nil {
				copyS.SumIncome = make(map[string]int)
			}
			merged[s.GroupName] = &copyS
			continue
		}

		// 🔹追加分段
		m.Segments = append(m.Segments, s.Segments...)
		// 将合并后的结果转换为切片

	}

	result := make([]LogAnalysis2Struct, 0, len(merged))
	for _, v := range merged {
		result = append(result, *v)
	}

	return result, groupNameOrder
}

func GetGroupPInfo() string {

	//读取文件内容
	file := "OneLongTask.txt"

	openFile, _ := os.OpenFile(file, os.O_RDWR, os.ModePerm)

	stat, _ := openFile.Stat()
	if stat == nil {
		return ""
	}

	defer openFile.Close()

	reader := bufio.NewReader(openFile)

	//读取
	s1 := make([]byte, stat.Size())
	_, err := reader.Read(s1)
	if err != nil {
		return ""
	}

	return string(s1)
}

type GitLogStruct struct {
	//提交时间
	CommitTime string
	//作者
	Author string
	//更新内容
	Message string
	//提交修改的文件
	Files []string
}

// git拉取代码
func GitPull() {
	maxRetries := 3
	for i := 0; i < maxRetries; i++ {
		_, _, err := ScriptRepo.UpdateRepoGit()
		if err != nil {
			if strings.Contains(err.Error(), "worktree contains unstaged changes") {
				autoLog.Sugar.Info("仓库没有更新")
				return
			}
			if i < maxRetries-1 {
				autoLog.Sugar.Warnf("仓库更新失败，尝试重试 (%d/%d): %s", i+1, maxRetries, err.Error())
				time.Sleep(time.Duration(i+1) * 3 * time.Second) // 递增延迟
				continue
			}
			autoLog.Sugar.Errorf("仓库更新失败（已重试%d次），请去bgi重置仓库:%s", maxRetries, err.Error())
			return
		}
		// 成功则返回
		return
	}
}

func Archive(data LogAnalysis2Struct) string {
	title := data.GroupName
	//合并时间
	executeTime, _ := time.ParseDuration("0s")
	for _, segment := range data.Segments {
		if segment.Consuming != "" {
			duration, err := time.ParseDuration(segment.Consuming)
			if err != nil {
				autoLog.Sugar.Errorf("解析时间失败: %v", err)
				continue
			}
			executeTime += duration

		}
	}

	//如果时间小于600s就不归档
	if executeTime.Seconds() < 60 {
		autoLog.Sugar.Infof("%s执行时间小于60s，不归档", title)
		return "执行时间小于60s，不归档"
	}

	if title == "" || executeTime.String() == "" || executeTime.String() == "0s" {
		autoLog.Sugar.Errorf("归档数据字段缺失或格式错误: %s, %s", title, executeTime.String())
		return "归档数据字段缺失或格式错误"
	}

	autoLog.Sugar.Infof("执行归档记录写入")

	archiveTime := time.Now()
	archiveDate := data.ArchiveDate
	if archiveDate == "" && len(data.Segments) > 0 && len(data.Segments[0].StartTime) >= 10 {
		archiveDate = data.Segments[0].StartTime[:10]
	}
	if archiveDate != "" {
		parsedDate, parseErr := time.ParseInLocation("2006-01-02", archiveDate, time.Local)
		if parseErr != nil {
			autoLog.Sugar.Errorf("归档日期格式错误: %s, %v", archiveDate, parseErr)
			return "归档日期格式错误"
		}
		archiveTime = parsedDate
	}

	err := models.UpsertArchiveRecordForDay(title, executeTime, archiveTime)
	if err != nil {
		autoLog.Sugar.Errorf("写入数据库失败: %v", err)
		return "写入数据库失败"
	}
	autoLog.Sugar.Infof("成功归档：%s (%s)", title, executeTime)
	return "归档成功"
}

type BGIGroupRunDetail struct {
	GroupName       string    `json:"groupName" comment:"配置组名"`
	StartTime       time.Time `json:"startTime" comment:"开始时间"`
	LastRunDuration string    `json:"lastTime" comment:"上次运行时长"`
	AlreadyRunTime  string    `json:"alreadyRunTime" comment:"已经运行时长"`
	ExpectedEndTime time.Time `json:"ExpectedEndTime" comment:"预计结束时间"`
}

// 时间计算
func CalculateTime(filename, groupName, startTime string) (BGIGroupRunDetail, error) {
	// 解析文件名中的日期
	fileDate := GetFileNameDate(filename)

	//根据title查询数据库
	archiveRecords, err := ArchiveRecordDetail(groupName)
	if err != nil {
		return BGIGroupRunDetail{}, err
	}

	// BetterGI 日志记录本机时间，按本地时区解析，避免与 time.Now 相减时偏移八小时。
	start, err := time.ParseInLocation("2006-01-02 15:04:05", fileDate+" "+startTime, time.Local)
	if err != nil {
		return BGIGroupRunDetail{}, err
	}

	// 将执行时长字符串 "HH:MM:SS" 转为 Duration
	duration, err := time.ParseDuration(archiveRecords.ExecuteTime)
	if err != nil {
		return BGIGroupRunDetail{}, err
	}

	//查询已经运行了多少
	groupTime, _ := GroupTime(filepath.Base(filename))
	sumExecuteTime, _ := time.ParseDuration("0s")
	for _, groupMap := range groupTime {
		if groupMap.GroupName != groupName {
			continue
		}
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
		sumExecuteTime += executeTime
	}

	// 使用同一个带时区的开始时间推算剩余时长，保留毫秒，不再二次解析为 UTC。
	expectedEnd := start.Add(duration - sumExecuteTime)

	var bGIGroupRunDetail = BGIGroupRunDetail{
		GroupName:       groupName,
		StartTime:       start,
		LastRunDuration: archiveRecords.ExecuteTime,
		AlreadyRunTime:  sumExecuteTime.String(),
		ExpectedEndTime: expectedEnd,
	}
	return bGIGroupRunDetail, nil

}

// ListArchive 归档查询
func ListArchive() []models.ArchiveRecords {
	//查询所有归档
	archiveRecords := models.ListArchiveRecords()
	return archiveRecords

}

var aa string
var i int

func ReadLog() {
	filePath := filepath.Clean(fmt.Sprintf("%s\\log", config.Cfg.BetterGIAddress))
	files, err := findLogFiles(filePath)
	if err != nil || len(files) == 0 {
		fmt.Println("找不到日志文件")
		return
	}
	fileLog := files[0]
	file, err := os.Open(filepath.Join(filePath, fileLog))
	if err != nil {
		fmt.Println("无法打开日志文件:", err)
		return
	}
	defer file.Close()

	// 定位到文件末尾
	file.Seek(0, io.SeekEnd)

	reader := bufio.NewReader(file)
	for {
		line, _ := reader.ReadString('\n')

		if aa == line {
			if i < 30 {
				i++
				aa = line
				time.Sleep(1000 * time.Millisecond)
				continue
			} else if i == 30 {
				autoLog.Sugar.Info("bgi" + strconv.Itoa(i) + "秒没有动静")
				Notice.SentText("bgi30秒没有动静", config.Cfg.Notice.Type)
				i++
			}
		} else {
			aa = line
			i = 0
		}

	}
}

// defaultErrorKeywords 是编译期内置的默认错误关键字列表，用户重置时恢复为这些内容。
var defaultErrorKeywords = []string{
	"未识别到突发任务",
	"OCR 识别失败",
	"此路线出现3次卡死，重试一次路线或放弃此路线！",
	"检测到复苏界面，存在角色被击败",
	"执行路径时出错",
	"传送点未激活或不存在",
	"疑似卡死，尝试脱离...",
	"此追踪脚本未正常走完！",
	"执行超时，放弃此次追踪",
	"路径点执行超时，放弃整条路径",
	"战斗超时结束",
	"使用小道具",
}

// errorKeywords 是当前生效的错误关键字列表，初始值来自默认列表，可被用户自定义覆盖。
var errorKeywords = append([]string{}, defaultErrorKeywords...)

// errorKeywordsDBKey 是错误关键字在 autoBgi_config 表中的保存键名。
const errorKeywordsDBKey = "errorKeywords"

// InitErrorKeywordsFromDB 数据库就绪后调用，加载用户自定义的错误关键字。
func InitErrorKeywordsFromDB() {
	loadErrorKeywordsFromDB()
}

// loadErrorKeywordsFromDB 从数据库加载用户自定义的错误关键字，未保存过或加载失败时保持默认列表。
func loadErrorKeywordsFromDB() {
	value, err := models.GetAutoBgiValue(errorKeywordsDBKey)
	if err != nil || strings.TrimSpace(value) == "" {
		// 数据库中还没有自定义记录属于正常情况，继续使用默认关键字。
		return
	}
	var keywords []string
	if err := json.Unmarshal([]byte(value), &keywords); err != nil {
		autoLog.Sugar.Errorf("解析错误关键字配置失败，使用默认列表: %v", err)
		return
	}
	if len(keywords) > 0 {
		errorKeywords = keywords
	}
}

// GetErrorKeywords 返回当前生效的错误关键字列表副本，避免外部直接修改内部状态。
func GetErrorKeywords() []string {
	return append([]string{}, errorKeywords...)
}

// GetDefaultErrorKeywords 返回编译期内置的默认错误关键字列表副本。
func GetDefaultErrorKeywords() []string {
	return append([]string{}, defaultErrorKeywords...)
}

// SaveErrorKeywords 将用户自定义的错误关键字序列化保存到 autoBgi_config 表并更新内存列表。
func SaveErrorKeywords(keywords []string) error {
	// 过滤空白并去重，保证保存的列表干净可用。
	seen := make(map[string]struct{}, len(keywords))
	cleaned := make([]string, 0, len(keywords))
	for _, keyword := range keywords {
		keyword = strings.TrimSpace(keyword)
		if keyword == "" {
			continue
		}
		if _, exists := seen[keyword]; exists {
			continue
		}
		seen[keyword] = struct{}{}
		cleaned = append(cleaned, keyword)
	}
	data, err := json.Marshal(cleaned)
	if err != nil {
		return err
	}
	if err := models.UpdateAutoBgiValue(errorKeywordsDBKey, string(data)); err != nil {
		return err
	}
	errorKeywords = cleaned
	return nil
}

// ResetErrorKeywords 删除数据库中的自定义记录并恢复为默认关键字列表。
func ResetErrorKeywords() []string {
	if err := models.DeleteAutoBgiValue(errorKeywordsDBKey); err != nil {
		autoLog.Sugar.Errorf("删除错误关键字配置失败: %v", err)
	}
	errorKeywords = append([]string{}, defaultErrorKeywords...)
	return append([]string{}, defaultErrorKeywords...)
}

func isErrorLine(line string) (matched string, ok bool) {
	for _, keyword := range errorKeywords {
		if strings.Contains(line, keyword) {
			return line, true
		}
	}
	return "", false
}

// 🔹执行分段
type ExecutionSegment struct {
	StartTime string
	EndTime   string
	Consuming string
	Mola      int64
}

type LogAnalysis2Struct struct {
	GroupName        string
	TaskType         string
	ArchiveDate      string
	Segments         []ExecutionSegment // 每段执行的开始/结束/耗时
	LogAnalysis2Json []LogAnalysis2Json
	ErrorSummary     map[string]int // 所有分段合并的错误统计
	SumIncome        map[string]int // 所有分段合并的收入统计
}

type LogAnalysis2Json struct {
	JsonName   string
	StartTime  string
	EndTime    string
	Income     map[string]int // 收入项及其数量
	Errors     map[string]int // 错误项及其数量
	ErrorsMark map[string]int
	ErrorTime  string
	Consuming  string
	Mola       int64 // 摩拉收益
}

type EfficiencyRoute struct {
	GroupName    string
	RouteName    string
	StartTime    string
	EndTime      string
	Consuming    string
	DurationSec  int64
	Income       map[string]int
	IncomeTotal  int
	IncomePerMin float64
	ErrorTotal   int
	SelectedLog  string
}

func sumIntMap(m map[string]int) int {
	if m == nil {
		return 0
	}
	sum := 0
	for _, v := range m {
		sum += v
	}
	return sum
}

func durationSecondsFromSubTask(sub LogAnalysis2Json) int64 {
	if sub.Consuming != "" {
		if d, err := time.ParseDuration(sub.Consuming); err == nil {
			return int64(d.Seconds())
		}
	}

	if sub.StartTime != "" && sub.EndTime != "" {
		layout := "2006-01-02 15:04:05"
		start, err1 := time.Parse(layout, sub.StartTime)
		end, err2 := time.Parse(layout, sub.EndTime)
		if err1 == nil && err2 == nil {
			return int64(end.Sub(start).Seconds())
		}
	}

	return 0
}

// inferBuiltinTaskName 从内置任务日志行识别任务名称；具体业务特征优先于通用子任务名称。
func inferBuiltinTaskName(line string) string {
	patterns := []struct {
		name string
		keys []string
	}{
		{"领取邮件", []string{"邮件：\"全部领取\"", "领取邮件"}},
		{"领取尘歌壶奖励", []string{"领取尘歌壶奖励:", "领取尘歌壶奖励：", "切换到区域：\"尘歌壶\""}},
		{"自动秘境", []string{"自动秘境任务：执行", "→ \"自动秘境", "自动秘境："}},
		{"合成浓缩树脂", []string{"→ \"前往合成台\" 开始", "合成\"浓缩树脂\"", "合成浓缩树脂"}},
		{"领取每日奖励", []string{"→ \"前往冒险家协会领取奖励\" 开始", "领取每日奖励"}},
		{"自动地脉花", []string{"自动地脉花", "地脉花："}},
		{"自动首领讨伐", []string{"自动首领讨伐", "首领讨伐"}},
		{"自动幽境危战", []string{"自动幽境危战", "幽境危战"}},
		{"领取纪行", []string{"领取纪行", "纪行奖励"}},
		{"领取历练点", []string{"领取历练点"}},
		{"自动钓鱼", []string{"自动钓鱼", "→ 钓鱼任务"}},
		{"自动伐木", []string{"自动伐木"}},
		{"自动烹饪", []string{"自动烹饪"}},
		{"自动七圣召唤", []string{"自动七圣召唤", "七圣召唤"}},
		{"自动音游", []string{"自动音游", "自动演奏"}},
		{"自动分解圣遗物", []string{"自动分解圣遗物", "分解圣遗物"}},
		{"自动使用兑换码", []string{"自动使用兑换码"}},
		{"自动战斗", []string{"自动战斗"}},
	}
	for _, pattern := range patterns {
		for _, key := range pattern.keys {
			if strings.Contains(line, key) {
				return pattern.name
			}
		}
	}
	if matches := regexp.MustCompile(`→\s*"([^"\r\n]+)"\s*开始`).FindStringSubmatch(line); len(matches) > 1 {
		return strings.TrimSpace(matches[1])
	}
	if strings.Contains(line, "汇总通知：") || strings.Contains(line, "一条龙和配置组任务结束") {
		return "一条龙汇总检查"
	}
	return ""
}

func LogAnalysis2EfficiencyRoutes(fileName string) []EfficiencyRoute {
	groups := LogAnalysis2(fileName)
	if len(groups) == 0 {
		return nil
	}

	routes := make([]EfficiencyRoute, 0, 128)
	for _, g := range groups {
		if g.GroupName == "合计" || (g.TaskType != "" && g.TaskType != "group") {
			continue
		}
		for _, sub := range g.LogAnalysis2Json {
			durSec := durationSecondsFromSubTask(sub)
			incomeTotal := sumIntMap(sub.Income)
			errorTotal := sumIntMap(sub.Errors)
			incomePerMin := 0.0
			if durSec > 0 {
				incomePerMin = float64(incomeTotal) * 60.0 / float64(durSec)
			}

			routes = append(routes, EfficiencyRoute{
				GroupName:    g.GroupName,
				RouteName:    sub.JsonName,
				StartTime:    sub.StartTime,
				EndTime:      sub.EndTime,
				Consuming:    sub.Consuming,
				DurationSec:  durSec,
				Income:       sub.Income,
				IncomeTotal:  incomeTotal,
				IncomePerMin: incomePerMin,
				ErrorTotal:   errorTotal,
				SelectedLog:  fileName,
			})
		}
	}

	sort.Slice(routes, func(i, j int) bool {
		if routes[i].IncomePerMin != routes[j].IncomePerMin {
			return routes[i].IncomePerMin > routes[j].IncomePerMin
		}
		if routes[i].DurationSec != routes[j].DurationSec {
			if routes[i].DurationSec == 0 {
				return false
			}
			if routes[j].DurationSec == 0 {
				return true
			}
			return routes[i].DurationSec < routes[j].DurationSec
		}
		if routes[i].IncomeTotal != routes[j].IncomeTotal {
			return routes[i].IncomeTotal > routes[j].IncomeTotal
		}
		if routes[i].GroupName != routes[j].GroupName {
			return routes[i].GroupName < routes[j].GroupName
		}
		return routes[i].RouteName < routes[j].RouteName
	})

	return routes
}

// 日志分析
func LogAnalysis2(fileName string) []LogAnalysis2Struct {
	filePath := filepath.Join(config.Cfg.BetterGIAddress, "log")
	fullPath := filepath.Join(filePath, fileName)
	date := GetFileNameDate(fileName)

	file, err := os.Open(fullPath)
	if err != nil {
		fmt.Println("无法打开日志文件:", err)
		return nil
	}
	defer file.Close()

	reader := bufio.NewReader(file)

	// 🔹正则提前编译（避免循环里重复编译）
	startRegexp := regexp.MustCompile(`配置组 "(.*?)" 加载完成`)
	// 配置组结束日志同时兼容正常完成和取消导致的未成功完成两种格式。
	endRegexp := regexp.MustCompile(`配置组 "(.*?)" (?:执行结束|未成功完成，结果:\s*Cancelled)`)
	pickupRegexp := regexp.MustCompile(`交互或拾取："(.*?)"`)
	builtinStartRegexp := regexp.MustCompile(`→\s*"?([^"\r\n]+?)任务启动！"?`)
	builtinEndRegexp := regexp.MustCompile(`→\s*"?([^"\r\n]+?)任务结束"?`)
	unnamedStartRegexp := regexp.MustCompile(`(?:^|\s)→\s*"?任务启动！"?\s*$`)
	unnamedEndRegexp := regexp.MustCompile(`(?:^|\s)→\s*"?任务结束"?\s*$`)
	rewardRegexp := regexp.MustCompile(`本轮奖励识别结果\s*(.+)`)
	rewardItemRegexp := regexp.MustCompile(`([^,，]+?)\s*x\s*(\d+)`)

	var logAnalysis2Structs []LogAnalysis2Struct
	var currentStruct *LogAnalysis2Struct
	var currentBuiltin *LogAnalysis2Struct
	var unnamedBuiltin bool
	var lastLine string
	var xy string

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				//autoLog.Sugar.Infof("分析完毕")
				// 🔹文件结束时检查是否有未结束的配置组
				if currentStruct != nil {
					logAnalysis2Structs = append(logAnalysis2Structs, *currentStruct)
				}
				if currentBuiltin != nil {
					// 文件结束时聚合未闭合内置任务的子任务错误。
					for _, subTask := range currentBuiltin.LogAnalysis2Json {
						for errStr, count := range subTask.Errors {
							currentBuiltin.ErrorSummary[errStr] += count
						}
					}
					// 未识别出名称的无名内置任务直接丢弃，避免产生垃圾卡片。
					if currentBuiltin.GroupName != "" {
						logAnalysis2Structs = append(logAnalysis2Structs, *currentBuiltin)
					}
				}
				break
			}
			autoLog.Sugar.Errorf("配置组分析文件出错: %v", err)
			break
		}

		// 默认时间戳
		timestampLine := lastLine
		if tools.HasTimestamp(line) {
			timestampLine = line
		}
		if timestampLine == "" {
			// 防止开头无时间戳导致空值
			timestampLine = date + " 00:00:00"
		}

		// BetterGI 内置任务单独跟踪，允许一条龙中嵌套配置组。
		// 无名外壳：配置组外部遇到 → "任务启动！"/→ "任务结束"，任务名靠块内特征推断。
		if currentStruct == nil && unnamedStartRegexp.MatchString(strings.TrimRight(line, "\r\n")) {
			// 无名外壳启动时先收录仍未闭合的上一个内置任务及其错误统计。
			if currentBuiltin != nil && currentBuiltin.GroupName != "" {
				for _, subTask := range currentBuiltin.LogAnalysis2Json {
					for errStr, count := range subTask.Errors {
						currentBuiltin.ErrorSummary[errStr] += count
					}
				}
				logAnalysis2Structs = append(logAnalysis2Structs, *currentBuiltin)
			}
			currentBuiltin = &LogAnalysis2Struct{TaskType: "builtin", ErrorSummary: make(map[string]int), SumIncome: make(map[string]int)}
			unnamedBuiltin = true
			if t, timeErr := tools.ExtractLogTime2(date, timestampLine); timeErr == nil {
				currentBuiltin.Segments = append(currentBuiltin.Segments, ExecutionSegment{StartTime: t})
				currentBuiltin.LogAnalysis2Json = append(currentBuiltin.LogAnalysis2Json, LogAnalysis2Json{StartTime: t, Income: make(map[string]int), Errors: make(map[string]int), ErrorsMark: make(map[string]int)})
			}
		}
		if currentStruct == nil && currentBuiltin != nil && unnamedBuiltin {
			if name := inferBuiltinTaskName(line); name != "" && (currentBuiltin.GroupName == "" || currentBuiltin.GroupName == "一条龙汇总检查") && name != "一条龙汇总检查" {
				// 首个确定下来的特征名即作为该无名内置任务的正式名称。
				currentBuiltin.GroupName = name
				if len(currentBuiltin.LogAnalysis2Json) > 0 {
					currentBuiltin.LogAnalysis2Json[len(currentBuiltin.LogAnalysis2Json)-1].JsonName = "内置任务: " + name
				}
			}
		}
		// 新版有名外壳：→ "name任务启动！" 直接确定任务名和类型。
		if currentStruct == nil {
			if matches := builtinStartRegexp.FindStringSubmatch(line); len(matches) > 1 {
				name := strings.Trim(strings.TrimSpace(matches[1]), "\"")
				if name != "" {
					if currentBuiltin != nil {
						// 新内置任务启动时先收录仍未闭合任务及其错误统计。
						for _, subTask := range currentBuiltin.LogAnalysis2Json {
							for errStr, count := range subTask.Errors {
								currentBuiltin.ErrorSummary[errStr] += count
							}
						}
						logAnalysis2Structs = append(logAnalysis2Structs, *currentBuiltin)
					}
					taskType := "builtin"
					if name == "一条龙" {
						taskType = "one_dragon"
					}
					currentBuiltin = &LogAnalysis2Struct{GroupName: name, TaskType: taskType, ErrorSummary: make(map[string]int), SumIncome: make(map[string]int)}
					unnamedBuiltin = false
					if t, timeErr := tools.ExtractLogTime2(date, timestampLine); timeErr == nil {
						currentBuiltin.Segments = append(currentBuiltin.Segments, ExecutionSegment{StartTime: t})
						currentBuiltin.LogAnalysis2Json = append(currentBuiltin.LogAnalysis2Json, LogAnalysis2Json{JsonName: "内置任务: " + name, StartTime: t, Income: make(map[string]int), Errors: make(map[string]int), ErrorsMark: make(map[string]int)})
					}
				}
			}
		}

		// 配置组开始
		if matches := startRegexp.FindStringSubmatch(line); len(matches) > 1 {
			currentStruct = &LogAnalysis2Struct{
				GroupName:    matches[1],
				TaskType:     "group",
				ErrorSummary: make(map[string]int),
				SumIncome:    make(map[string]int),
			}
			if t, err := tools.ExtractLogTime2(date, timestampLine); err == nil {
				seg := ExecutionSegment{StartTime: t}
				currentStruct.Segments = append(currentStruct.Segments, seg)
			}
		}

		// 内置任务结束：即使其内部配置组已结束，也保留独立的外层边界。
		if currentBuiltin != nil {
			finish := strings.Contains(line, "主窗体实例化") || (unnamedBuiltin && unnamedEndRegexp.MatchString(strings.TrimRight(line, "\r\n")))
			// 有名外壳按名称匹配结束行，无名外壳只认无名结束行。
			if !unnamedBuiltin {
				if matches := builtinEndRegexp.FindStringSubmatch(line); len(matches) > 1 && strings.Trim(strings.TrimSpace(matches[1]), "\"") == currentBuiltin.GroupName {
					finish = true
				}
			}
			if finish {
				if t, timeErr := tools.ExtractLogTime2(date, timestampLine); timeErr == nil && len(currentBuiltin.Segments) > 0 {
					idx := len(currentBuiltin.Segments) - 1
					segStart := currentBuiltin.Segments[idx].StartTime
					currentBuiltin.Segments[idx].EndTime = t
					currentBuiltin.Segments[idx].Consuming = tools.CalculateDuration(segStart, t)
					if currentBuiltin.TaskType == "builtin" {
						for _, record := range models.MoraLogByTimeRange(segStart, t) {
							currentBuiltin.Segments[idx].Mola += int64(record.Num)
						}
						if len(currentBuiltin.LogAnalysis2Json) > 0 {
							currentBuiltin.LogAnalysis2Json[len(currentBuiltin.LogAnalysis2Json)-1].Mola = currentBuiltin.Segments[idx].Mola
						}
					}
					if len(currentBuiltin.LogAnalysis2Json) > 0 {
						sub := &currentBuiltin.LogAnalysis2Json[len(currentBuiltin.LogAnalysis2Json)-1]
						sub.EndTime = t
						sub.Consuming = currentBuiltin.Segments[idx].Consuming
					}
				}
				for _, sub := range currentBuiltin.LogAnalysis2Json {
					for key, count := range sub.Errors {
						currentBuiltin.ErrorSummary[key] += count
					}
				}
				// 未识别出名称的无名内置任务直接丢弃，避免产生垃圾卡片。
				if currentBuiltin.GroupName != "" {
					logAnalysis2Structs = append(logAnalysis2Structs, *currentBuiltin)
				}
				currentBuiltin = nil
				unnamedBuiltin = false
			}
		}

		// 配置组结束
		if currentStruct != nil {
			if matches := endRegexp.FindStringSubmatch(line); len(matches) > 1 && matches[1] == currentStruct.GroupName || strings.Contains(line, "主窗体实例化") {
				if t, err := tools.ExtractLogTime2(date, timestampLine); err == nil {
					segIdx := len(currentStruct.Segments) - 1
					segStart := currentStruct.Segments[segIdx].StartTime
					currentStruct.Segments[segIdx].EndTime = t
					currentStruct.Segments[segIdx].Consuming =
						tools.CalculateDuration(segStart, t)

					// 🔹一次性查询该配置组时间段内所有摩拉记录，再分配到各路线
					moraRecords := models.MoraLogByTimeRange(segStart, t)
					var segMolaTotal int64
					for i := range currentStruct.LogAnalysis2Json {
						sub := &currentStruct.LogAnalysis2Json[i]
						if sub.StartTime == "" || sub.EndTime == "" {
							continue
						}
						var routeMola int64
						for _, r := range moraRecords {
							if r.Time >= sub.StartTime && r.Time <= sub.EndTime {
								routeMola += int64(r.Num)
							}
						}
						sub.Mola = routeMola
						segMolaTotal += routeMola
					}
					currentStruct.Segments[segIdx].Mola = segMolaTotal
				}

				// 🔹统计错误（按子任务聚合）
				for _, subTask := range currentStruct.LogAnalysis2Json {
					for errStr, count := range subTask.Errors {
						currentStruct.ErrorSummary[errStr] += count
					}
				}

				logAnalysis2Structs = append(logAnalysis2Structs, *currentStruct)
				currentStruct = nil
			}
		}

		// 地图追踪任务开始
		if currentStruct != nil && strings.HasPrefix(line, "→ 开始执行地图追踪任务") {
			subTask := LogAnalysis2Json{JsonName: line}
			if t, err := tools.ExtractLogTime2(date, timestampLine); err == nil {
				subTask.StartTime = t
			}
			currentStruct.LogAnalysis2Json = append(currentStruct.LogAnalysis2Json, subTask)
		}

		// 脚本执行结束（地图追踪/JS 脚本共用）
		if currentStruct != nil && strings.HasPrefix(line, "→ 脚本执行结束") {
			n := len(currentStruct.LogAnalysis2Json)
			if n > 0 {
				current := &currentStruct.LogAnalysis2Json[n-1]
				if t, err := tools.ExtractLogTime2(date, timestampLine); err == nil {
					current.EndTime = t
					current.Consuming = tools.CalculateDuration(current.StartTime, current.EndTime)
				}
			}
		}

		// JS脚本开始
		if currentStruct != nil && strings.HasPrefix(line, "→ 开始执行JS脚本") {
			subTask := LogAnalysis2Json{JsonName: line}
			if t, err := tools.ExtractLogTime2(date, timestampLine); err == nil {
				subTask.StartTime = t
			}
			currentStruct.LogAnalysis2Json = append(currentStruct.LogAnalysis2Json, subTask)
		}

		// 收入情况
		if currentStruct != nil && pickupRegexp.MatchString(line) {
			matches := pickupRegexp.FindStringSubmatch(line)
			if len(matches) > 1 {
				item := matches[1]
				n := len(currentStruct.LogAnalysis2Json)
				if n > 0 {
					current := &currentStruct.LogAnalysis2Json[n-1]
					if current.Income == nil {
						current.Income = make(map[string]int)
					}
					current.Income[item]++
					currentStruct.SumIncome[item]++
				}
			}
		}
		// 配置组未活动时将收入和错误归属到当前内置任务汇总子项。
		if currentStruct == nil && currentBuiltin != nil && len(currentBuiltin.LogAnalysis2Json) > 0 {
			sub := &currentBuiltin.LogAnalysis2Json[len(currentBuiltin.LogAnalysis2Json)-1]
			if matches := pickupRegexp.FindStringSubmatch(line); len(matches) > 1 {
				sub.Income[matches[1]]++
				currentBuiltin.SumIncome[matches[1]]++
			}
			if matches := rewardRegexp.FindStringSubmatch(line); len(matches) > 1 {
				for _, itemMatch := range rewardItemRegexp.FindAllStringSubmatch(matches[1], -1) {
					if len(itemMatch) == 3 {
						if count, parseErr := strconv.Atoi(itemMatch[2]); parseErr == nil && count > 0 {
							item := strings.TrimSpace(itemMatch[1])
							sub.Income[item] += count
							currentBuiltin.SumIncome[item] += count
						}
					}
				}
			}
			matched, isErr := isErrorLine(line)
			if !isErr && (strings.Contains(line, "任务失败：") || strings.Contains(line, "任务失败:") || strings.Contains(line, "任务中断:") || strings.Contains(line, "任务中断：")) {
				matched, isErr = line, true
			}
			if isErr {
				sub.Errors[matched]++
				if xy != "" {
					sub.ErrorsMark[xy]++
				}
				time2, _ := tools.ExtractLogTime2(date, timestampLine)
				sub.ErrorTime = strings.ReplaceAll(time2, date, "")
			}
		}

		// 错误记录
		if currentStruct != nil {
			if matched, ok := isErrorLine(line); ok {
				n := len(currentStruct.LogAnalysis2Json)
				if n > 0 {
					current := &currentStruct.LogAnalysis2Json[n-1]
					if current.Errors == nil {
						current.Errors = make(map[string]int)
					}
					if current.ErrorsMark == nil {
						current.ErrorsMark = make(map[string]int)
					}
					current.Errors[matched]++
					if xy != "" {
						current.ErrorsMark[xy]++
					}
					time2, _ := tools.ExtractLogTime2(date, timestampLine)

					current.ErrorTime = strings.ReplaceAll(time2, date, "")
				}
			}
		}

		// 坐标记录
		if strings.Contains(line, "粗略接近途经点，位置") {
			xy = line
		}

		lastLine = line
	}

	// 🔹合并同名配置组（分段执行支持）
	merged := make(map[string]*LogAnalysis2Struct)
	for _, s := range logAnalysis2Structs {
		if s.TaskType == "" {
			s.TaskType = "group"
		}
		key := s.TaskType + "\x00" + s.GroupName
		m, ok := merged[key]
		if !ok {
			copyS := s
			if copyS.ErrorSummary == nil {
				copyS.ErrorSummary = make(map[string]int)
			}
			if copyS.SumIncome == nil {
				copyS.SumIncome = make(map[string]int)
			}
			merged[key] = &copyS
			continue
		}

		// 🔹追加分段
		m.Segments = append(m.Segments, s.Segments...)

		// 🔹合并子任务
		m.LogAnalysis2Json = append(m.LogAnalysis2Json, s.LogAnalysis2Json...)

		// 🔹合并错误统计
		for k, v := range s.ErrorSummary {
			m.ErrorSummary[k] += v
		}

		// 🔹合并收入统计
		for k, v := range s.SumIncome {
			m.SumIncome[k] += v
		}
	}

	result := make([]LogAnalysis2Struct, 0, len(merged))
	for _, v := range merged {
		result = append(result, *v)
	}

	var sumLog LogAnalysis2Struct
	sumLog.GroupName = "合计"
	//总耗时
	sumSeg, _ := time.ParseDuration("0s")
	var seg ExecutionSegment
	// 🔹累加总耗时
	for _, s := range result {
		for _, seg := range s.Segments {
			dur, _ := time.ParseDuration(seg.Consuming)
			sumSeg += dur
		}
	}
	seg.Consuming = sumSeg.String()
	sumLog.Segments = append(sumLog.Segments, seg)
	result = append(result, sumLog)

	// 🔹按配置组最早开始时间排序
	sort.Slice(result, func(i, j int) bool {
		if result[i].GroupName == "合计" {
			return false
		}
		if result[j].GroupName == "合计" {
			return true
		}
		if len(result[i].Segments) == 0 || len(result[j].Segments) == 0 {
			return result[i].GroupName < result[j].GroupName
		}
		return result[i].Segments[0].StartTime < result[j].Segments[0].StartTime
	})

	return result
}

var monitor *LogMonitor
var currentLogFile string

func switchLogFile(newLogFile string) {
	fmt.Printf("检测到新日志文件: %s\n", newLogFile)
	currentLogFile = newLogFile
	config.Cfg.BgiLog = newLogFile
	InitBgiLogStatus()

	if monitor != nil {
		monitor.Stop()
	}

	monitor = NewLogMonitor(newLogFile, 5)
	go monitor.Monitor()
}

func LogM() {
	logDir := filepath.Clean(fmt.Sprintf("%s\\log", config.Cfg.BetterGIAddress))

	files, err := findLogFiles(logDir)
	if err != nil || len(files) == 0 {
		fmt.Println("找不到日志文件")
	} else {
		newLogFile := filepath.Join(logDir, files[0])
		if newLogFile != currentLogFile {
			switchLogFile(newLogFile)
		}
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		fmt.Println("创建日志目录监控失败:", err)
		return
	}
	defer watcher.Close()

	if err := watcher.Add(logDir); err != nil {
		fmt.Println("监听日志目录失败:", err)
		return
	}

	for {
		select {
		case event, ok := <-watcher.Events:
			if !ok {
				return
			}

			if event.Name == "" {
				continue
			}

			ext := strings.ToLower(filepath.Ext(event.Name))
			if ext != ".log" {
				continue
			}

			if event.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Rename|fsnotify.Remove) == 0 {
				continue
			}

			files, err := findLogFiles(logDir)
			if err != nil || len(files) == 0 {
				fmt.Println("日志事件触发，但未找到日志文件")
				continue
			}

			newLogFile := filepath.Join(logDir, files[0])
			if newLogFile != currentLogFile {
				switchLogFile(newLogFile)
			}
		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			fmt.Println("日志目录监控错误:", err)
		}
	}
}

//func Log1Remote() {
//
//	var Log1RemoteCurrentLogFile string
//	var Log1RemoteMonitor *LogMonitor
//
//	// 关键字
//	keywords := []string{
//		"OnRdpClientDisconnected",
//	}
//
//	// 每 30 分钟检查一次最新日志文件
//	ticker := time.NewTicker(30 * time.Minute)
//	defer ticker.Stop()
//
//	for {
//		files, err := FindLogFiles1Remote(config.Cfg.OneRemote.LogFilePath)
//		if err != nil || len(files) == 0 {
//			fmt.Println("找不到 OneRemote 日志文件")
//			<-ticker.C
//			continue
//		}
//
//		newLogFile := filepath.Join(config.Cfg.OneRemote.LogFilePath, files[0]) // 最新文件
//
//		if newLogFile != Log1RemoteCurrentLogFile {
//			fmt.Printf("检测到新的 OneRemote 日志文件: %s\n", newLogFile)
//			Log1RemoteCurrentLogFile = newLogFile
//
//			if Log1RemoteMonitor != nil {
//				Log1RemoteMonitor.Stop()
//			}
//
//			Log1RemoteMonitor = NewLogMonitor(newLogFile, 5)
//			go Log1RemoteMonitor.Monitor()
//		}
//
//		<-ticker.C
//	}
//}

// 将今日所有配置组归档
func ArchiveConfig() ([]LogAnalysis2Struct, map[string]string, []string) {
	//查询归档记录
	ArchiveRecordMap, _ := ArchiveRecordList()
	// 生成日志文件名
	date := time.Now().Format("20060102")
	filename := fmt.Sprintf("better-genshin-impact%s.log", date)
	//获取今日所有配置组
	groupTime, groupNameOrder := GroupTime(filename)
	for _, groupMap := range groupTime {

		Archive(groupMap)

		autoLog.Sugar.Infof("归档配置组 %s", groupMap.GroupName)
	}
	return groupTime, ArchiveRecordMap, groupNameOrder

}

// 查询今日执行配置组
func TodayGroupsInfo() {
	if config.Cfg.Notice.Type == "QQBot" {
		// QQBot 配置组汇总使用专用 Markdown，避免被普通通知模板再次包装。
		if err := Notice.SendQQMarkdownText(BuildQQBotGroupSummary(time.Now())); err != nil {
			autoLog.Sugar.Errorf("QQBot配置组汇总发送失败: %v", err)
		}
		return
	}
	//查询归档记录
	ArchiveRecordMap, _ := ArchiveRecordList()

	date := time.Now().Format("20060102")
	filename := fmt.Sprintf("better-genshin-impact%s.log", date)
	//获取今日所有配置组
	groupTime, groupNameOrder := GroupTime(filename)
	NoticeData := fmt.Sprintf("今日配置组执行情况(%s):\n", time.Now().Format("2006-01-02"))
	sumExecuteTime, _ := time.ParseDuration("0s")

	dataMap := make(map[int]string)

	for _, groupMap := range groupTime {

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
		Archive(groupMap)
		//计算差值
		var diff time.Duration
		if archiveRecord, ok := ArchiveRecordMap[groupMap.GroupName]; ok {
			duration, err := time.ParseDuration(archiveRecord)
			if err != nil {
				fmt.Println("解析错误:", err)
				return
			}
			diff = executeTime - duration
		}
		index := slices.Index(groupNameOrder, groupMap.GroupName)
		dataMap[index] = fmt.Sprintf("%d.【%s--%s】(%s)\n", index, groupMap.GroupName, executeTime, diff)

		//NoticeData += fmt.Sprintf("【%s--%s】(%s)\n", groupMap.GroupName, executeTime, diff)
		sumExecuteTime += executeTime
	}

	// 1. 提取所有的 Key
	keys := make([]int, 0, len(dataMap))
	for k := range dataMap {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	// 2. 对 Key 进行排序

	for i2 := range keys {
		NoticeData += dataMap[keys[i2]]
	}

	NoticeData += fmt.Sprintf("【%s--%s】\n", "合计", sumExecuteTime)
	NoticeData += "\n"

	//var TotalMorale int

	////获取摩拉收益
	//format := time.Now().Format("20060102")
	//err := models.DB.Model(&models.MoraleRecord{}).
	//	Select("COALESCE(SUM(num), 0)").
	//	Where("time LIKE ? and uid = ?", format+"%", 默认角色UID).
	//	Row().Scan(&TotalMorale)
	//if err != nil {
	//	autoLog.Sugar.Errorf("摩拉获取失败: %v", err)
	//}
	//NoticeData += "今日摩拉收益：" + strconv.Itoa(TotalMorale)
	//NoticeData += "\n"

	//材料收益

	Notice.SentText(NoticeData, config.Cfg.Notice.Type)

}
