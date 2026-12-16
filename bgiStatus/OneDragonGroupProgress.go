package bgiStatus

import (
	"auto-bgi/bgipath"
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"auto-bgi/config"
	"auto-bgi/task"
)

const (
	// 一条龙开始和结束标记用于切分一次完整的运行区间。
	oneDragonLogStartMarker = "参数指定的一条龙配置："
	oneDragonLogEndMarker   = "一条龙和配置组任务结束"
)

var oneDragonGroupEndRegexp = regexp.MustCompile(`配置组\s+"(.*?)"\s+执行结束`)

// OneDragonGroupProgressItem 表示一个配置组在最近一次一条龙中的完成状态。
type OneDragonGroupProgressItem struct {
	Name      string `json:"name"`
	Completed bool   `json:"completed"`
}

// OneDragonGroupProgress 是首页“继续跑”功能使用的日志分析结果。
type OneDragonGroupProgress struct {
	ConfigName   string                       `json:"configName"`
	RunFound     bool                         `json:"runFound"`
	RunCompleted bool                         `json:"runCompleted"`
	LogFile      string                       `json:"logFile"`
	Groups       []OneDragonGroupProgressItem `json:"groups"`
}

// PendingOneDragonGroups 统一首页、命令行与关闭恢复使用的未完成组规则，并保持原始顺序。
func PendingOneDragonGroups(progress OneDragonGroupProgress) []string {
	groups := make([]string, 0, len(progress.Groups))
	if progress.RunCompleted {
		return groups
	}
	for _, group := range progress.Groups {
		if !group.Completed && strings.TrimSpace(group.Name) != "" {
			groups = append(groups, group.Name)
		}
	}
	return groups
}

// ContinueOneDragonGroups 根据日志进度继续尚未完成的配置组，不启动新的 ABGI 进程。
func ContinueOneDragonGroups(name string) ([]string, error) {
	groups, err := PendingOneDragonGroupsAt(config.Cfg.BetterGIAddress, name)
	if err != nil {
		return nil, err
	}
	return groups, task.StartGroups(groups)
}

// PendingOneDragonGroupsAt 从指定 BetterGI 安装目录读取一条龙进度，按任务顺序返回待运行的配置组。
func PendingOneDragonGroupsAt(betterGIDirectory, name string) ([]string, error) {
	progress, err := oneDragonGroupProgressAt(betterGIDirectory, name)
	if err != nil {
		return nil, err
	}
	groups := PendingOneDragonGroups(progress)
	if len(groups) == 0 {
		return nil, fmt.Errorf("一条龙[%s]没有需要继续运行的配置组", name)
	}
	return groups, nil
}

// oneDragonProgressLogFile 保存排序和定位日志所需的最小信息。
type oneDragonProgressLogFile struct {
	Name    string
	Path    string
	ModTime int64
}

// GetOneDragonGroupProgress 根据当前一条龙配置和最近一次运行日志生成配置组进度。
func GetOneDragonGroupProgress(name string) (OneDragonGroupProgress, error) {
	return oneDragonGroupProgressAt(config.Cfg.BetterGIAddress, name)
}

func oneDragonGroupProgressAt(betterGIDirectory, name string) (OneDragonGroupProgress, error) {
	selectedName := strings.TrimSpace(name)
	revision, _, err := readOneDragonConfigAt(betterGIDirectory, name)
	if err != nil {
		return OneDragonGroupProgress{}, err
	}

	groupRoot := filepath.Join(bgipath.UserDirOrDefault(betterGIDirectory), "ScriptGroup")
	groups, err := enabledOneDragonScriptGroups(
		revision.Config.Tasks,
		groupRoot,
	)
	if err != nil {
		return OneDragonGroupProgress{}, err
	}

	logFiles, err := listOneDragonProgressLogFiles(filepath.Join(betterGIDirectory, "log"))
	if err != nil {
		return OneDragonGroupProgress{}, err
	}

	return analyzeOneDragonGroupProgress(selectedName, groups, logFiles)
}

// enabledOneDragonScriptGroups 只保留能够通过 --startGroups 启动的真实配置组。
// 一条龙任务中还包含领取邮件、自动秘境等内置任务，不能直接作为配置组参数下发。
func enabledOneDragonScriptGroups(tasks []OneDragonTask, scriptGroupDir string) ([]string, error) {
	available, err := listScriptGroupNames(scriptGroupDir)
	if err != nil {
		return nil, err
	}

	// 按一条龙原始任务顺序输出，并按规范化名称去重。
	groups := make([]string, 0, len(tasks))
	seen := make(map[string]struct{}, len(tasks))
	for _, task := range tasks {
		name := strings.TrimSpace(task.Name)
		key := normalizeGroupName(name)
		if !task.Enabled || key == "" {
			continue
		}
		if _, ok := available[key]; !ok {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		groups = append(groups, name)
	}
	return groups, nil
}

// listScriptGroupNames 遍历 User/ScriptGroup，建立可启动配置组名称索引。
func listScriptGroupNames(root string) (map[string]struct{}, error) {
	groups := make(map[string]struct{})
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
			return nil
		}

		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		name := strings.TrimSuffix(relative, filepath.Ext(relative))
		groups[normalizeGroupName(name)] = struct{}{}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("读取 BetterGI 配置组目录失败: %w", err)
	}
	return groups, nil
}

// listOneDragonProgressLogFiles 按修改时间从旧到新排列 BetterGI 日志。
func listOneDragonProgressLogFiles(logDir string) ([]oneDragonProgressLogFile, error) {
	entries, err := os.ReadDir(logDir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取 BetterGI 日志目录失败: %w", err)
	}

	files := make([]oneDragonProgressLogFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".log") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("读取 BetterGI 日志信息失败: %w", err)
		}
		files = append(files, oneDragonProgressLogFile{
			Name:    entry.Name(),
			Path:    filepath.Join(logDir, entry.Name()),
			ModTime: info.ModTime().UnixNano(),
		})
	}

	sort.Slice(files, func(i, j int) bool {
		if files[i].ModTime == files[j].ModTime {
			return files[i].Name < files[j].Name
		}
		return files[i].ModTime < files[j].ModTime
	})
	return files, nil
}

// analyzeOneDragonGroupProgress 分析所选配置最近一次一条龙运行段。
func analyzeOneDragonGroupProgress(configName string, groups []string, logFiles []oneDragonProgressLogFile) (OneDragonGroupProgress, error) {
	result := OneDragonGroupProgress{
		ConfigName: configName,
		Groups:     make([]OneDragonGroupProgressItem, 0, len(groups)),
	}
	// 使用名称到下标的映射，在更新状态时仍保持一条龙配置中的展示顺序。
	groupIndexes := make(map[string]int, len(groups))
	for _, group := range groups {
		key := normalizeGroupName(group)
		groupIndexes[key] = len(result.Groups)
		result.Groups = append(result.Groups, OneDragonGroupProgressItem{Name: group})
	}

	// 跨日志文件只负责寻找最近一次启动位置；一次运行段在该日志 EOF 处即视为中断。
	startFileIndex, startOffset, found, err := findLatestOneDragonRun(logFiles, configName)
	if err != nil {
		return OneDragonGroupProgress{}, err
	}
	if !found {
		return result, nil
	}

	result.RunFound = true
	result.LogFile = logFiles[startFileIndex].Name
	logFile := logFiles[startFileIndex]
	file, err := os.Open(logFile.Path)
	if err != nil {
		return OneDragonGroupProgress{}, fmt.Errorf("打开 BetterGI 日志失败 %s: %w", logFile.Name, err)
	}
	if _, err := file.Seek(startOffset, io.SeekStart); err != nil {
		_ = file.Close()
		return OneDragonGroupProgress{}, fmt.Errorf("定位 BetterGI 日志失败 %s: %w", logFile.Name, err)
	}

	// 起始偏移正好位于目标标记；后续再出现任意一条龙标记时结束本次统计。
	initialMarkerPending := true
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if _, ok := oneDragonConfigNameFromLog(line); ok {
			if initialMarkerPending {
				initialMarkerPending = false
				continue
			}
			break
		}
		if strings.Contains(line, oneDragonLogEndMarker) {
			result.RunCompleted = true
			break
		}
		// 只有明确出现“执行结束”才算已跑，加载后中断的配置组仍保持未跑。
		matches := oneDragonGroupEndRegexp.FindStringSubmatch(line)
		if len(matches) < 2 {
			continue
		}
		if index, ok := groupIndexes[normalizeGroupName(matches[1])]; ok {
			result.Groups[index].Completed = true
		}
	}
	scanErr := scanner.Err()
	closeErr := file.Close()
	if scanErr != nil {
		return OneDragonGroupProgress{}, fmt.Errorf("读取 BetterGI 日志失败 %s: %w", logFile.Name, scanErr)
	}
	if closeErr != nil {
		return OneDragonGroupProgress{}, fmt.Errorf("关闭 BetterGI 日志失败 %s: %w", logFile.Name, closeErr)
	}

	return result, nil
}

// findLatestOneDragonRun 从最新日志向前查找，返回所选一条龙最后一次启动的字节偏移。
func findLatestOneDragonRun(logFiles []oneDragonProgressLogFile, configName string) (int, int64, bool, error) {
	for fileIndex := len(logFiles) - 1; fileIndex >= 0; fileIndex-- {
		offset, found, err := findLastOneDragonMarkerOffset(logFiles[fileIndex], configName)
		if err != nil {
			return 0, 0, false, err
		}
		if found {
			return fileIndex, offset, true, nil
		}
	}
	return 0, 0, false, nil
}

// findLastOneDragonMarkerOffset 查找单个日志内最后一个同名一条龙标记。
func findLastOneDragonMarkerOffset(logFile oneDragonProgressLogFile, configName string) (int64, bool, error) {
	file, err := os.Open(logFile.Path)
	if err != nil {
		return 0, false, fmt.Errorf("打开 BetterGI 日志失败 %s: %w", logFile.Name, err)
	}
	defer file.Close()

	reader := bufio.NewReader(file)
	var offset int64
	var latestOffset int64
	found := false
	for {
		lineStart := offset
		line, readErr := reader.ReadString('\n')
		offset += int64(len(line))
		if markerName, ok := oneDragonConfigNameFromLog(line); ok && strings.EqualFold(markerName, configName) {
			latestOffset = lineStart
			found = true
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return 0, false, fmt.Errorf("读取 BetterGI 日志失败 %s: %w", logFile.Name, readErr)
		}
	}
	return latestOffset, found, nil
}

// oneDragonConfigNameFromLog 从一条龙启动日志中提取配置名称。
func oneDragonConfigNameFromLog(line string) (string, bool) {
	index := strings.Index(line, oneDragonLogStartMarker)
	if index < 0 {
		return "", false
	}
	name := strings.TrimSpace(line[index+len(oneDragonLogStartMarker):])
	return name, name != ""
}

// normalizeGroupName 统一路径分隔符和大小写，兼容嵌套配置组及 Windows 文件名比较。
func normalizeGroupName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	return strings.ToLower(filepath.ToSlash(filepath.Clean(name)))
}
