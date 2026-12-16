package CDCollectionManagement

import (
	"auto-bgi/abgiConstant"
	"auto-bgi/autoLog"
	"auto-bgi/bgipath"
	"auto-bgi/config"
	"auto-bgi/tools"
	"auto-bgi/warehouse"
	"bytes"
	"errors"
	"fmt"
	"github.com/tidwall/gjson"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Record struct {
	FileName string //文件名
	CdTime   string //收集时间
	Status   string
	History  []History
}

type History struct {
	Item        map[string]int
	DurationSec int
}

type MaterialRouteAnalysis struct {
	Query      string                `json:"query"`
	Exact      bool                  `json:"exact"`
	LatestOnly bool                  `json:"latestOnly"`
	Total      int                   `json:"total"`
	Routes     []MaterialRouteRecord `json:"routes"`
	Summary    MaterialRouteSummary  `json:"summary"`
}

type MaterialRouteRecord struct {
	RouteName         string         `json:"routeName"`
	FolderName        string         `json:"folderName"`
	FolderPath        string         `json:"folderPath"`
	Path              string         `json:"path"`
	Status            string         `json:"status"`
	CdTime            string         `json:"cdTime"`
	MatchedItems      map[string]int `json:"matchedItems"`
	LatestItems       map[string]int `json:"latestItems"`
	LatestMatched     bool           `json:"latestMatched"`
	MatchedCount      int            `json:"matchedCount"`
	MatchedRuns       int            `json:"matchedRuns"`
	HistoryRuns       int            `json:"historyRuns"`
	AverageDuration   int            `json:"averageDurationSec"`
	AverageEfficiency float64        `json:"averageEfficiency"`
}

type MaterialRouteSummary struct {
	MatchedItems     map[string]int `json:"matchedItems"`
	LatestRouteCount int            `json:"latestRouteCount"`
	ConflictCount    int            `json:"conflictCount"`
	ConflictFolders  []string       `json:"conflictFolders"`
}

type MaterialRouteFile struct {
	RemoteFolder string `json:"remoteFolder"`
	FileName     string `json:"fileName"`
	Count        int    `json:"count"`
}

type AddMaterialPathingResult struct {
	MaterialName      string              `json:"materialName"`
	Quantity          int                 `json:"quantity"`
	CDType            string              `json:"cdType"`
	RemoteFolder      string              `json:"remoteFolder"`
	SelectedFiles     []MaterialRouteFile `json:"selectedFiles"`
	SelectedTotal     int                 `json:"selectedTotal"`
	DestinationFolder string              `json:"destinationFolder"`
	InstalledFiles    []string            `json:"installedFiles"`
	SkippedFiles      []string            `json:"skippedFiles"`
}

var materialRouteCountRegex = regexp.MustCompile(`(\d+)个[^.]*\.json$`)

func pathingRootDir() string {
	return filepath.Join(bgipath.UserDirOrDefault(config.Cfg.BetterGIAddress), "JsScript", "采集cd管理", "pathing")
}

// 读取所有多用户
func ReadAllUser() []string {

	directories, err := tools.ListDirectories(filepath.Join(bgipath.UserDirOrDefault(config.Cfg.BetterGIAddress), "JsScript", "采集cd管理", "record"))
	if err != nil {
		logCDCollectionErrorf("读取record.json失败: %v", err)
		return nil
	}
	return directories
}

// 遍历文件，获取路径和json文件
func ReadAllPathing() (*FileNode, error) {
	tree, err := GenerateTree(pathingRootDir(), ".js", ".txt", ".ini", ".ico", ".md")
	if err != nil {
		logCDCollectionErrorf("ReadAllPathing:%s", err.Error())
		return nil, err
	}
	return tree, nil
}

func CreatePathingFolder(parentPath, folderName string) (string, error) {
	rootPath := filepath.Clean(pathingRootDir())
	cleanParentPath := filepath.Clean(strings.TrimSpace(parentPath))
	cleanFolderName := strings.TrimSpace(folderName)

	if cleanFolderName == "" {
		return "", fmt.Errorf("文件夹名称不能为空")
	}
	if cleanFolderName == "." || cleanFolderName == ".." {
		return "", fmt.Errorf("文件夹名称不合法")
	}
	if strings.ContainsAny(cleanFolderName, `<>:"/\|?*`) {
		return "", fmt.Errorf("文件夹名称包含非法字符")
	}
	if cleanParentPath == "" {
		cleanParentPath = rootPath
	}

	relativePath, err := filepath.Rel(rootPath, cleanParentPath)
	if err != nil {
		return "", fmt.Errorf("父级目录校验失败: %w", err)
	}
	if relativePath == ".." || strings.HasPrefix(relativePath, ".."+string(os.PathSeparator)) || filepath.IsAbs(relativePath) {
		return "", fmt.Errorf("父级目录不在采集目录范围内")
	}

	parentInfo, err := os.Stat(cleanParentPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("父级目录不存在")
		}
		return "", fmt.Errorf("读取父级目录失败: %w", err)
	}
	if !parentInfo.IsDir() {
		return "", fmt.Errorf("父级路径不是文件夹")
	}

	targetPath := filepath.Join(cleanParentPath, cleanFolderName)
	if _, err = os.Stat(targetPath); err == nil {
		return "", fmt.Errorf("文件夹已存在")
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("检查文件夹是否存在失败: %w", err)
	}

	if err = os.MkdirAll(targetPath, 0o755); err != nil {
		return "", fmt.Errorf("创建文件夹失败: %w", err)
	}

	return targetPath, nil
}

// RenamePathingFolder 修改采集路线目录中的文件夹名称，并返回新的绝对路径。
func RenamePathingFolder(targetPath, folderName string) (string, error) {
	routeToggleMutex.Lock()         // 与路线删除、启停和冷却操作共用锁，避免改名期间目标被并发修改。
	defer routeToggleMutex.Unlock() // 无论改名成功或失败都释放路线操作锁。

	cleanTargetPath, err := validatePathingTargetPath(targetPath)
	if err != nil {
		return "", err
	}

	// 根目录是采集路线的固定容器，不能通过改名改变目录结构入口。
	rootPath := filepath.Clean(pathingRootDir())
	if cleanTargetPath == rootPath {
		return "", fmt.Errorf("根目录不允许修改")
	}

	// 只有文件夹节点支持改名，路线文件继续使用路线专用操作处理。
	targetInfo, err := os.Stat(cleanTargetPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("目标文件夹不存在")
		}
		return "", fmt.Errorf("读取目标文件夹失败: %w", err)
	}
	if !targetInfo.IsDir() {
		return "", fmt.Errorf("目标路径不是文件夹")
	}

	// 新名称沿用创建文件夹的 Windows 文件名规则，避免生成不可用路径。
	cleanFolderName := strings.TrimSpace(folderName)
	if cleanFolderName == "" {
		return "", fmt.Errorf("文件夹名称不能为空")
	}
	if cleanFolderName == "." || cleanFolderName == ".." {
		return "", fmt.Errorf("文件夹名称不合法")
	}
	if strings.ContainsAny(cleanFolderName, `<>:"/\|?*`) {
		return "", fmt.Errorf("文件夹名称包含非法字符")
	}

	// 改名始终发生在原父目录内，并拒绝覆盖已有节点。
	parentPath := filepath.Dir(cleanTargetPath)
	cleanParentPath, err := validatePathingTargetDir(parentPath)
	if err != nil {
		return "", err
	}
	newPath := filepath.Join(cleanParentPath, cleanFolderName)
	if newPath == cleanTargetPath {
		return "", fmt.Errorf("文件夹名称未发生变化")
	}
	if _, err = os.Stat(newPath); err == nil {
		return "", fmt.Errorf("目标文件夹已存在")
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("检查目标文件夹失败: %w", err)
	}

	if err = os.Rename(cleanTargetPath, newPath); err != nil {
		return "", fmt.Errorf("修改文件夹失败: %w", err)
	}

	return newPath, nil
}

func AddPathingScript(parentPath, scriptPath string) (string, error) {
	cleanParentPath, err := validatePathingTargetDir(parentPath)
	if err != nil {
		return "", err
	}

	cleanScriptPath, err := normalizeRelativePath(scriptPath)
	if err != nil {
		return "", err
	}

	scriptName := filepath.Base(cleanScriptPath)
	targetPath := filepath.Join(cleanParentPath, scriptName)
	if info, err := os.Stat(targetPath); err == nil {
		if !info.IsDir() {
			return "", fmt.Errorf("当前目录存在同名文件，无法覆盖: %w", fs.ErrExist)
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("检查目标脚本目录失败: %w", err)
	}

	tempPath, err := os.MkdirTemp(cleanParentPath, ".pathing-download-*")
	if err != nil {
		return "", fmt.Errorf("创建临时目录失败: %w", err)
	}
	defer os.RemoveAll(tempPath)

	if err := warehouse.DownloadHTTPPathingDirectory(cleanScriptPath, tempPath); err != nil {
		return "", fmt.Errorf("新增路线失败: %w", err)
	}

	if err := os.RemoveAll(targetPath); err != nil && !os.IsNotExist(err) {
		return "", fmt.Errorf("移除已有脚本目录失败: %w", err)
	}
	if err := os.Rename(tempPath, targetPath); err != nil {
		return "", fmt.Errorf("新增路线失败: %w", err)
	}

	return targetPath, nil
}

func logCDCollectionInfof(format string, args ...interface{}) {
	if autoLog.Sugar != nil {
		autoLog.Sugar.Infof(format, args...)
	}
}

func logCDCollectionErrorf(format string, args ...interface{}) {
	if autoLog.Sugar != nil {
		autoLog.Sugar.Errorf(format, args...)
	}
}

func AddMaterialPathingScripts(materialName string, quantity int) (AddMaterialPathingResult, error) {
	materialName = strings.TrimSpace(materialName)
	if materialName == "" {
		return AddMaterialPathingResult{}, fmt.Errorf("材料名称不能为空")
	}
	if quantity <= 0 {
		return AddMaterialPathingResult{}, fmt.Errorf("采集数量必须大于0")
	}
	logCDCollectionInfof("MCP采集路线解析开始: material=%s quantity=%d", materialName, quantity)

	cdItem, ok := FindCDDateItemByName(materialName)
	if !ok {
		logCDCollectionErrorf("MCP采集路线解析失败: 未找到材料CD信息 material=%s", materialName)
		return AddMaterialPathingResult{}, fmt.Errorf("未找到材料 CD 信息: %s", materialName)
	}
	if strings.TrimSpace(cdItem.CDType) == "" {
		logCDCollectionErrorf("MCP采集路线解析失败: 材料CDType为空 material=%s", materialName)
		return AddMaterialPathingResult{}, fmt.Errorf("材料 CDType 为空: %s", materialName)
	}
	logCDCollectionInfof("MCP采集路线CD命中: material=%s cdType=%s", materialName, cdItem.CDType)

	archive, err := warehouse.OpenHTTPPathingArchive()
	if err != nil {
		return AddMaterialPathingResult{}, fmt.Errorf("打开远程路线缓存失败: %w", err)
	}
	return addMaterialPathingScriptsWithArchive(archive, materialName, quantity, cdItem, materialName)
}

func addMaterialPathingScriptsWithArchive(archive warehouse.HTTPPathingArchive, materialName string, quantity int, cdItem CDDateItem, destinationFolderName string) (AddMaterialPathingResult, error) {
	logCDCollectionInfof("MCP采集路线缓存已就绪: material=%s archive=%s", materialName, archive.ArchivePath)

	remoteFolder, files, err := resolveMaterialRemoteRoutes(archive, materialName, quantity)
	if err != nil {
		return AddMaterialPathingResult{}, err
	}
	logCDCollectionInfof("MCP采集路线远程目录命中: material=%s remoteFolder=%s files=%d", materialName, remoteFolder, len(files))
	selectedFiles, selectedTotal, err := selectMaterialRouteFiles(materialName, quantity, remoteFolder, files)
	if err != nil {
		return AddMaterialPathingResult{}, err
	}
	logCDCollectionInfof("MCP采集路线选择完成: material=%s requested=%d selected=%d selectedTotal=%d", materialName, quantity, len(selectedFiles), selectedTotal)

	destinationFolder := filepath.Join(pathingRootDir(), cdItem.CDType, destinationFolderName)
	installedFiles, skippedFiles, err := installMaterialRouteFiles(archive, remoteFolder, selectedFiles, destinationFolder)
	if err != nil {
		return AddMaterialPathingResult{}, err
	}
	logCDCollectionInfof("MCP采集路线安装完成: material=%s destination=%s installed=%d skipped=%d", materialName, destinationFolder, len(installedFiles), len(skippedFiles))

	return AddMaterialPathingResult{
		MaterialName:      materialName,
		Quantity:          quantity,
		CDType:            cdItem.CDType,
		RemoteFolder:      remoteFolder,
		SelectedFiles:     selectedFiles,
		SelectedTotal:     selectedTotal,
		DestinationFolder: destinationFolder,
		InstalledFiles:    installedFiles,
		SkippedFiles:      skippedFiles,
	}, nil
}

func parseMaterialRouteCount(filename string) int {
	matches := materialRouteCountRegex.FindStringSubmatch(filepath.Base(filename))
	if len(matches) != 2 {
		return 0
	}
	var count int
	if _, err := fmt.Sscanf(matches[1], "%d", &count); err != nil {
		return 0
	}
	return count
}

func materialRouteSelectableCount(materialName, filename string) int {
	baseName := filepath.Base(filename)
	if !strings.EqualFold(filepath.Ext(baseName), ".json") || !strings.Contains(baseName, materialName) {
		return 0
	}
	if count := parseMaterialRouteCount(baseName); count > 0 {
		return count
	}
	if strings.Contains(baseName, "个") {
		return 0
	}
	// 部分脚本屋路线是一条 JSON 对应一个采集小路线，文件名不带“几个”，按 1 条路线补足目标数量。
	return 1
}

func resolveMaterialRemoteRoutes(archive warehouse.HTTPPathingArchive, materialName string, quantity int) (string, []string, error) {
	directories, err := archive.ListDirectories()
	if err != nil {
		logCDCollectionErrorf("MCP采集路线远程目录读取失败: material=%s err=%v", materialName, err)
		return "", nil, fmt.Errorf("读取远程路线目录失败: %w", err)
	}

	candidates := materialRouteFolderCandidates(directories, materialName)
	logCDCollectionInfof("MCP采集路线候选目录: material=%s candidates=%d folders=%v", materialName, len(candidates), candidates)
	if len(candidates) == 0 {
		logCDCollectionErrorf("MCP采集路线候选目录为空: material=%s", materialName)
		return "", nil, fmt.Errorf("远程仓库中未找到材料路线目录: %s", materialName)
	}

	type routeCandidate struct {
		folder string
		files  []string
		total  int
	}
	matched := make([]routeCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		files, err := archive.ListFiles(candidate)
		if err != nil {
			logCDCollectionErrorf("MCP采集路线候选目录读取失败: material=%s folder=%s err=%v", materialName, candidate, err)
			return "", nil, fmt.Errorf("读取远程路线文件失败 %s: %w", candidate, err)
		}
		total := 0
		matchedFiles := 0
		for _, file := range files {
			count := materialRouteSelectableCount(materialName, file)
			if count > 0 {
				matchedFiles++
			}
			total += count
		}
		logCDCollectionInfof("MCP采集路线候选目录统计: material=%s folder=%s files=%d matchedFiles=%d total=%d", materialName, candidate, len(files), matchedFiles, total)
		if total > 0 {
			matched = append(matched, routeCandidate{folder: candidate, files: files, total: total})
		}
	}
	if len(matched) == 0 {
		logCDCollectionErrorf("MCP采集路线候选目录无有效数量: material=%s candidates=%d", materialName, len(candidates))
		return "", nil, fmt.Errorf("远程材料目录中没有可识别数量的 JSON 路线: %s", materialName)
	}

	// 同名目录优先；否则优先选择能满足数量的稳定排序候选，避免不同平台目录顺序影响结果。
	sort.SliceStable(matched, func(i, j int) bool {
		leftExact := path.Base(matched[i].folder) == materialName
		rightExact := path.Base(matched[j].folder) == materialName
		if leftExact != rightExact {
			return leftExact
		}
		leftEnough := matched[i].total >= quantity
		rightEnough := matched[j].total >= quantity
		if leftEnough != rightEnough {
			return leftEnough
		}
		return matched[i].folder < matched[j].folder
	})
	logCDCollectionInfof("MCP采集路线候选目录选择: material=%s requested=%d folder=%s total=%d matched=%d", materialName, quantity, matched[0].folder, matched[0].total, len(matched))
	return matched[0].folder, matched[0].files, nil
}

func materialRouteFolderCandidates(directories []warehouse.PathingDirectory, materialName string) []string {
	candidates := make([]string, 0)
	walkPathingDirectories(directories, "", func(folder string) {
		folderName := path.Base(folder)
		if folderName == materialName || strings.Contains(folderName, materialName) {
			candidates = append(candidates, folder)
		}
	})
	sort.SliceStable(candidates, func(i, j int) bool {
		leftExact := path.Base(candidates[i]) == materialName
		rightExact := path.Base(candidates[j]) == materialName
		if leftExact != rightExact {
			return leftExact
		}
		return candidates[i] < candidates[j]
	})
	return candidates
}

func walkPathingDirectories(directories []warehouse.PathingDirectory, parent string, visit func(string)) {
	for _, directory := range directories {
		name := strings.TrimSpace(directory.Name)
		if name == "" {
			continue
		}
		folder := name
		if parent != "" {
			folder = path.Join(parent, name)
		}
		visit(folder)
		walkPathingDirectories(directory.Children, folder, visit)
	}
}

func selectMaterialRouteFiles(materialName string, quantity int, remoteFolder string, files []string) ([]MaterialRouteFile, int, error) {
	routes := make([]MaterialRouteFile, 0, len(files))
	for _, file := range files {
		count := materialRouteSelectableCount(materialName, file)
		if count <= 0 {
			continue
		}
		routes = append(routes, MaterialRouteFile{RemoteFolder: remoteFolder, FileName: file, Count: count})
	}
	if len(routes) == 0 {
		logCDCollectionErrorf("MCP采集路线选择失败: material=%s remoteFolder=%s reason=没有匹配JSON", materialName, remoteFolder)
		return nil, 0, fmt.Errorf("远程材料目录中没有匹配路线: %s", materialName)
	}

	// 文件名数量是路线选择的唯一来源，先拿大路线可以用更少 JSON 覆盖目标数量。
	sort.SliceStable(routes, func(i, j int) bool {
		if routes[i].Count != routes[j].Count {
			return routes[i].Count > routes[j].Count
		}
		return routes[i].FileName < routes[j].FileName
	})

	selected := make([]MaterialRouteFile, 0)
	total := 0
	available := 0
	for _, route := range routes {
		available += route.Count
		if total < quantity {
			selected = append(selected, route)
			total += route.Count
		}
	}
	if total < quantity {
		logCDCollectionErrorf("MCP采集路线数量不足: material=%s remoteFolder=%s requested=%d available=%d usableFiles=%d", materialName, remoteFolder, quantity, available, len(routes))
		return nil, 0, fmt.Errorf("远程路线数量不足: 需要%d个%s，当前最多%d个", quantity, materialName, available)
	}
	logCDCollectionInfof("MCP采集路线文件选择: material=%s remoteFolder=%s requested=%d usableFiles=%d available=%d selected=%v", materialName, remoteFolder, quantity, len(routes), available, selected)
	return selected, total, nil
}

func installMaterialRouteFiles(archive warehouse.HTTPPathingArchive, remoteFolder string, selectedFiles []MaterialRouteFile, destinationFolder string) ([]string, []string, error) {
	if err := os.MkdirAll(destinationFolder, 0o755); err != nil {
		logCDCollectionErrorf("MCP采集路线目标目录创建失败: remoteFolder=%s destination=%s err=%v", remoteFolder, destinationFolder, err)
		return nil, nil, fmt.Errorf("创建目标材料目录失败: %w", err)
	}

	tempPath, err := os.MkdirTemp(filepath.Dir(destinationFolder), ".material-pathing-download-*")
	if err != nil {
		logCDCollectionErrorf("MCP采集路线临时目录创建失败: remoteFolder=%s destination=%s err=%v", remoteFolder, destinationFolder, err)
		return nil, nil, fmt.Errorf("创建临时路线目录失败: %w", err)
	}
	defer os.RemoveAll(tempPath)

	files := make([]string, 0, len(selectedFiles))
	for _, file := range selectedFiles {
		files = append(files, file.FileName)
	}
	logCDCollectionInfof("MCP采集路线缓存提取开始: remoteFolder=%s files=%v archive=%s temp=%s", remoteFolder, files, archive.ArchivePath, tempPath)
	if err := archive.ExtractFiles(remoteFolder, files, tempPath); err != nil {
		logCDCollectionErrorf("MCP采集路线缓存提取失败: remoteFolder=%s files=%v archive=%s err=%v", remoteFolder, files, archive.ArchivePath, err)
		return nil, nil, fmt.Errorf("提取材料路线文件失败: %w", err)
	}
	logCDCollectionInfof("MCP采集路线缓存提取完成: remoteFolder=%s files=%d archive=%s temp=%s", remoteFolder, len(files), archive.ArchivePath, tempPath)

	installedFiles := make([]string, 0, len(selectedFiles))
	skippedFiles := make([]string, 0)
	for _, file := range selectedFiles {
		fileName := filepath.Base(file.FileName)
		srcPath := filepath.Join(tempPath, filepath.FromSlash(file.FileName))
		dstPath := filepath.Join(destinationFolder, fileName)
		disabledPath := dstPath + disabledRouteSuffix

		// 禁用文件与启用文件是同一条逻辑路线，自动添加时不能生成第二份启用文件。
		if disabledInfo, disabledErr := os.Lstat(disabledPath); disabledErr == nil {
			if !disabledInfo.Mode().IsRegular() || disabledInfo.Mode()&os.ModeSymlink != 0 {
				return nil, nil, fmt.Errorf("禁用路线不是可比较的普通文件: %s", fileName)
			}
			incoming, readErr := os.ReadFile(srcPath)
			if readErr != nil {
				return nil, nil, fmt.Errorf("读取下载路线失败: %w", readErr)
			}
			existing, readErr := os.ReadFile(disabledPath)
			if readErr != nil {
				return nil, nil, fmt.Errorf("读取禁用路线失败: %w", readErr)
			}
			if bytes.Equal(existing, incoming) {
				logCDCollectionInfof("MCP采集路线已禁用跳过: file=%s destination=%s", fileName, disabledPath)
				skippedFiles = append(skippedFiles, fileName)
				continue
			}
			return nil, nil, fmt.Errorf("目标目录存在内容不同的禁用同名路线: %s", fileName)
		} else if !os.IsNotExist(disabledErr) {
			return nil, nil, fmt.Errorf("检查禁用路线失败: %w", disabledErr)
		}

		// MCP 可能被重复调用；同名同内容视为已安装，不覆盖用户本地改过的路线。
		if existing, err := os.ReadFile(dstPath); err == nil {
			incoming, readErr := os.ReadFile(srcPath)
			if readErr != nil {
				logCDCollectionErrorf("MCP采集路线读取下载文件失败: file=%s src=%s err=%v", fileName, srcPath, readErr)
				return nil, nil, fmt.Errorf("读取下载路线失败: %w", readErr)
			}
			if bytes.Equal(existing, incoming) {
				logCDCollectionInfof("MCP采集路线已存在跳过: file=%s destination=%s", fileName, dstPath)
				skippedFiles = append(skippedFiles, fileName)
				continue
			}
			logCDCollectionErrorf("MCP采集路线同名文件冲突: file=%s destination=%s", fileName, dstPath)
			return nil, nil, fmt.Errorf("目标目录存在不同内容的同名路线，已停止覆盖: %s", fileName)
		} else if !os.IsNotExist(err) {
			logCDCollectionErrorf("MCP采集路线目标文件检查失败: file=%s destination=%s err=%v", fileName, dstPath, err)
			return nil, nil, fmt.Errorf("检查目标路线失败: %w", err)
		}

		if err := os.Rename(srcPath, dstPath); err != nil {
			logCDCollectionErrorf("MCP采集路线安装文件失败: file=%s src=%s destination=%s err=%v", fileName, srcPath, dstPath, err)
			return nil, nil, fmt.Errorf("安装路线文件失败: %w", err)
		}
		logCDCollectionInfof("MCP采集路线安装文件完成: file=%s destination=%s", fileName, dstPath)
		installedFiles = append(installedFiles, fileName)
	}
	return installedFiles, skippedFiles, nil
}

func DeletePathingNode(targetPath string) (string, error) {
	routeToggleMutex.Lock()         // 单条路线或整个文件夹删除与冷却重置共用锁，防止校验后目标被并发删除。
	defer routeToggleMutex.Unlock() // 无论删除成功或失败都释放路线操作锁。
	cleanTargetPath, err := validatePathingTargetPath(targetPath)
	if err != nil {
		return "", err
	}

	rootPath := filepath.Clean(pathingRootDir())
	if cleanTargetPath == rootPath {
		return "", fmt.Errorf("根目录不允许删除")
	}

	if fileInfo, statErr := os.Stat(cleanTargetPath); statErr == nil && !fileInfo.IsDir() {
		if err = os.Remove(cleanTargetPath); err != nil {
			return "", fmt.Errorf("删除文件失败: %w", err)
		}
		return cleanTargetPath, nil
	}

	targetInfo, err := os.Stat(cleanTargetPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("目标目录不存在")
		}
		return "", fmt.Errorf("读取目标目录失败: %w", err)
	}
	if !targetInfo.IsDir() {
		return "", fmt.Errorf("目标路径不是文件夹")
	}

	if err = os.RemoveAll(cleanTargetPath); err != nil {
		return "", fmt.Errorf("删除失败: %w", err)
	}

	return cleanTargetPath, nil
}

func validatePathingTargetDir(targetPath string) (string, error) {
	rootPath := filepath.Clean(pathingRootDir())
	cleanTargetPath := filepath.Clean(strings.TrimSpace(targetPath))
	if cleanTargetPath == "" {
		cleanTargetPath = rootPath
	}

	relativePath, err := filepath.Rel(rootPath, cleanTargetPath)
	if err != nil {
		return "", fmt.Errorf("目录校验失败: %w", err)
	}
	if relativePath == ".." || strings.HasPrefix(relativePath, ".."+string(os.PathSeparator)) || filepath.IsAbs(relativePath) {
		return "", fmt.Errorf("目标目录不在采集目录范围内")
	}

	targetInfo, err := os.Stat(cleanTargetPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("目标目录不存在")
		}
		return "", fmt.Errorf("读取目标目录失败: %w", err)
	}
	if !targetInfo.IsDir() {
		return "", fmt.Errorf("目标路径不是文件夹")
	}

	return cleanTargetPath, nil
}

func validatePathingTargetPath(targetPath string) (string, error) {
	rootPath := filepath.Clean(pathingRootDir())
	cleanTargetPath := filepath.Clean(strings.TrimSpace(targetPath))
	if cleanTargetPath == "" {
		cleanTargetPath = rootPath
	}

	relativePath, err := filepath.Rel(rootPath, cleanTargetPath)
	if err != nil {
		return "", fmt.Errorf("目录校验失败: %w", err)
	}
	if relativePath == ".." || strings.HasPrefix(relativePath, ".."+string(os.PathSeparator)) || filepath.IsAbs(relativePath) {
		return "", fmt.Errorf("目标不在采集目录范围内")
	}

	if _, err = os.Stat(cleanTargetPath); err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("目标不存在")
		}
		return "", fmt.Errorf("读取目标失败: %w", err)
	}

	return cleanTargetPath, nil
}

func normalizeRelativePath(path string) (string, error) {
	cleanPath := strings.TrimSpace(path)
	cleanPath = strings.ReplaceAll(cleanPath, "/", string(os.PathSeparator))
	cleanPath = strings.Trim(cleanPath, `\/`)
	if cleanPath == "" {
		return "", fmt.Errorf("脚本路径不能为空")
	}

	cleanPath = filepath.Clean(cleanPath)
	if cleanPath == "." || cleanPath == ".." {
		return "", fmt.Errorf("脚本路径不合法")
	}
	if filepath.IsAbs(cleanPath) || strings.HasPrefix(cleanPath, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("脚本路径不合法")
	}
	return cleanPath, nil
}

func pathingScriptExists(scriptName string) (bool, error) {
	scriptName = strings.TrimSpace(scriptName)
	if scriptName == "" {
		return false, nil
	}

	stopErr := errors.New("script found")
	err := filepath.WalkDir(pathingRootDir(), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == pathingRootDir() || !d.IsDir() {
			return nil
		}
		if d.Name() == scriptName {
			return stopErr
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, stopErr) {
			return true, nil
		}
		return false, err
	}
	return false, nil
}

// 读取record.json
func ReadRecord(name string) *FileNode {

	data, err := os.ReadFile(filepath.Join(bgipath.UserDirOrDefault(config.Cfg.BetterGIAddress), "JsScript", "采集cd管理", "record", name, "record.json"))
	if err != nil {
		logCDCollectionErrorf("读取record.json失败: %v", err)
		return nil
	}

	result := gjson.Parse(string(data))

	var records []Record

	recordMap := make(map[string]Record)

	result.ForEach(func(key, value gjson.Result) bool {
		fileName := gjson.Get(value.String(), "fileName")

		//历史收集
		var record Record
		value.Get("history").ForEach(func(_, hVal gjson.Result) bool {
			hist := History{
				DurationSec: int(hVal.Get("durationSec").Int()),
				Item:        make(map[string]int),
			}
			hVal.Get("items").ForEach(func(k, v gjson.Result) bool {
				hist.Item[k.String()] = int(v.Int())

				return true
			})

			record.History = append(record.History, hist)
			return true
		})

		record.FileName = fileName.String()
		parse, _ := time.Parse(time.RFC3339Nano, value.Get("cdTime").String())
		localTime := parse.Local()
		record.CdTime = localTime.Format("2006-01-02 15:04:05")
		//判断收集时间是否到达
		if time.Now().After(localTime) {
			record.Status = "可采集"
		} else {
			record.Status = "冷却中"
		}

		records = append(records, record)
		recordMap[fileName.String()] = record
		return true
	})

	pathing, err := ReadAllPathing()
	if err != nil {
		return nil
	}

	PrintTree(pathing, recordMap)

	return pathing

}

func PrintTree(node *FileNode, recordMap map[string]Record) {
	if node == nil {
		return
	}
	// 先按节点原名匹配；禁用路线再去掉“.不跑”后缀匹配原始采集记录。
	if record, ok := recordMap[node.Name]; ok {
		node.Record = record
	} else if node.Disabled {
		activeName := strings.TrimSuffix(node.Name, disabledRouteSuffix)
		if record, ok := recordMap[activeName]; ok {
			node.Record = record
		}
	}
	// 3. 递归遍历子节点
	for _, child := range node.Children {
		PrintTree(child, recordMap)
	}
	return
}

func AnalyzeMaterialRoutes(name, query string, exact, latestOnly bool) (*MaterialRouteAnalysis, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return &MaterialRouteAnalysis{
			Query:      query,
			Exact:      exact,
			LatestOnly: latestOnly,
			Routes:     []MaterialRouteRecord{},
			Summary: MaterialRouteSummary{
				MatchedItems: map[string]int{},
			},
		}, nil
	}

	tree := ReadRecord(name)
	if tree == nil {
		return nil, fmt.Errorf("读取采集记录失败")
	}

	analysis := &MaterialRouteAnalysis{
		Query:      query,
		Exact:      exact,
		LatestOnly: latestOnly,
		Routes:     make([]MaterialRouteRecord, 0),
		Summary: MaterialRouteSummary{
			MatchedItems: make(map[string]int),
		},
	}

	walkMaterialRoutes(tree, query, exact, latestOnly, analysis)
	sort.SliceStable(analysis.Routes, func(i, j int) bool {
		left := analysis.Routes[i]
		right := analysis.Routes[j]
		if left.LatestMatched != right.LatestMatched {
			return left.LatestMatched
		}
		if left.MatchedCount != right.MatchedCount {
			return left.MatchedCount > right.MatchedCount
		}
		if left.AverageEfficiency != right.AverageEfficiency {
			return left.AverageEfficiency > right.AverageEfficiency
		}
		return left.RouteName < right.RouteName
	})

	conflictFolders := collectMaterialConflictFolders(analysis.Routes, latestOnly)
	analysis.Routes = filterMaterialConflictRoutes(analysis.Routes, conflictFolders, latestOnly)
	analysis.Total = len(analysis.Routes)
	analysis.Summary = buildMaterialRouteSummary(analysis.Routes)
	analysis.Summary.ConflictFolders = conflictFolders
	analysis.Summary.ConflictCount = len(analysis.Summary.ConflictFolders)

	return analysis, nil
}

func walkMaterialRoutes(node *FileNode, query string, exact, latestOnly bool, analysis *MaterialRouteAnalysis) {
	if node == nil {
		return
	}

	// 已禁用路线不会参与材料冲突分析，避免把不会运行的路线当成有效来源。
	if !node.IsDir && !node.Disabled && node.Record.FileName != "" {
		if route, ok := buildMaterialRouteRecord(node, query, exact, latestOnly); ok {
			analysis.Routes = append(analysis.Routes, route)
			if route.LatestMatched {
				analysis.Summary.LatestRouteCount++
			}
			for itemName, count := range route.MatchedItems {
				analysis.Summary.MatchedItems[itemName] += count
			}
		}
	}

	for _, child := range node.Children {
		walkMaterialRoutes(child, query, exact, latestOnly, analysis)
	}
}

func buildMaterialRouteRecord(node *FileNode, query string, exact, latestOnly bool) (MaterialRouteRecord, bool) {
	record := node.Record
	folderPath, folderName := materialRouteFolder(node.Path)
	route := MaterialRouteRecord{
		RouteName:    record.FileName,
		FolderName:   folderName,
		FolderPath:   folderPath,
		Path:         node.Path,
		Status:       record.Status,
		CdTime:       record.CdTime,
		MatchedItems: make(map[string]int),
		LatestItems:  make(map[string]int),
		HistoryRuns:  len(record.History),
	}

	var matchedDuration int
	var matchedTotalItems int
	for index, history := range record.History {
		historyMatched := false
		for itemName, count := range history.Item {
			if !materialNameMatches(itemName, query, exact) {
				continue
			}
			historyMatched = true
			route.MatchedItems[itemName] += count
			route.MatchedCount += count
			if index == 0 {
				route.LatestItems[itemName] += count
				route.LatestMatched = true
			}
		}
		if historyMatched {
			route.MatchedRuns++
			matchedDuration += history.DurationSec
			matchedTotalItems += sumHistoryItems(history.Item)
		}
	}

	if route.MatchedCount == 0 || (latestOnly && !route.LatestMatched) {
		return MaterialRouteRecord{}, false
	}

	if route.RouteName == "" {
		route.RouteName = node.Name
	}
	if route.MatchedRuns > 0 {
		route.AverageDuration = matchedDuration / route.MatchedRuns
	}
	if matchedDuration > 0 {
		route.AverageEfficiency = float64(matchedTotalItems) / float64(matchedDuration) * 60
	}

	return route, true
}

func collectMaterialConflictFolders(routes []MaterialRouteRecord, latestOnly bool) []string {
	folderSet := make(map[string]struct{})
	for _, route := range routes {
		if latestOnly && !route.LatestMatched {
			continue
		}
		folderKey := strings.TrimSpace(route.FolderPath)
		if folderKey == "" {
			folderKey = strings.TrimSpace(route.FolderName)
		}
		if folderKey == "" {
			folderKey = strings.TrimSpace(route.RouteName)
		}
		if folderKey != "" {
			folderSet[folderKey] = struct{}{}
		}
	}

	folders := make([]string, 0, len(folderSet))
	for folder := range folderSet {
		folders = append(folders, folder)
	}
	sort.Strings(folders)
	if len(folders) <= 1 {
		return []string{}
	}
	return folders
}

func filterMaterialConflictRoutes(routes []MaterialRouteRecord, conflictFolders []string, latestOnly bool) []MaterialRouteRecord {
	if len(conflictFolders) == 0 {
		return []MaterialRouteRecord{}
	}

	conflictSet := make(map[string]struct{}, len(conflictFolders))
	for _, folder := range conflictFolders {
		conflictSet[folder] = struct{}{}
	}

	filtered := make([]MaterialRouteRecord, 0, len(routes))
	for _, route := range routes {
		if latestOnly && !route.LatestMatched {
			continue
		}
		if _, ok := conflictSet[materialRouteFolderKey(route)]; ok {
			filtered = append(filtered, route)
		}
	}
	return filtered
}

func buildMaterialRouteSummary(routes []MaterialRouteRecord) MaterialRouteSummary {
	summary := MaterialRouteSummary{
		MatchedItems: make(map[string]int),
	}
	for _, route := range routes {
		if route.LatestMatched {
			summary.LatestRouteCount++
		}
		for itemName, count := range route.MatchedItems {
			summary.MatchedItems[itemName] += count
		}
	}
	return summary
}

func materialRouteFolderKey(route MaterialRouteRecord) string {
	folderKey := strings.TrimSpace(route.FolderPath)
	if folderKey == "" {
		folderKey = strings.TrimSpace(route.FolderName)
	}
	if folderKey == "" {
		folderKey = strings.TrimSpace(route.RouteName)
	}
	return folderKey
}

func materialRouteFolder(routePath string) (string, string) {
	cleanPath := filepath.Clean(strings.TrimSpace(routePath))
	if cleanPath == "" || cleanPath == "." {
		return "", ""
	}

	folderPath := filepath.Dir(cleanPath)
	if folderPath == "." {
		return "", ""
	}

	rootPath := filepath.Clean(pathingRootDir())
	if rel, err := filepath.Rel(rootPath, folderPath); err == nil && rel != "." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && !filepath.IsAbs(rel) {
		return rel, filepath.Base(folderPath)
	}

	return folderPath, filepath.Base(folderPath)
}

func materialNameMatches(itemName, query string, exact bool) bool {
	itemName = strings.TrimSpace(itemName)
	if itemName == "" {
		return false
	}
	if exact {
		return itemName == query
	}
	return strings.Contains(itemName, query)
}

func sumHistoryItems(items map[string]int) int {
	total := 0
	for _, count := range items {
		total += count
	}
	return total
}

// 调整后的拾取记录结构：外层map是分类，内层map是物品名-数量
type PickupRecord struct {
	Date string
	Item map[string]map[string]int // 结构：{"采集": {"晶蝶": 5, "铁块": 3}, "怪物掉落": {"史莱姆凝液": 10}}
}

// 读取拾取记录（修复覆盖问题+完善分类逻辑）
func ReadPickupRecord(name string) []PickupRecord {
	// 1. 读取JSON文件
	data, err := os.ReadFile(filepath.Join(bgipath.UserDirOrDefault(config.Cfg.BetterGIAddress), "JsScript", "采集cd管理", "record", name, "拾取记录.json"))
	if err != nil {
		logCDCollectionErrorf("读取record.json失败: %v", err)
		return nil
	}

	var pickupRecords []PickupRecord
	result := gjson.Parse(string(data))

	// 2. 遍历每条拾取记录
	result.ForEach(func(key, value gjson.Result) bool {
		pickupRecord := PickupRecord{
			Date: gjson.Get(value.String(), "date").String(),
			Item: make(map[string]map[string]int), // 初始化外层分类map
		}

		// 3. 解析当前记录的所有物品
		items := gjson.Get(value.String(), "items")
		items.ForEach(func(k, v gjson.Result) bool {
			// 3.1 获取物品名和数量
			itemName := k.String()
			itemCount := int(v.Int())

			// 鳗类和蟹类先统一名称再查询分类，未列出的品种也能归入正确类别。
			itemName = abgiConstant.NormalizeMaterialName(itemName)

			// 3.2 获取物品分类（从常量映射表读取，无匹配则为"未知"）
			category := abgiConstant.MaterialCategoryMap[itemName]
			categoryStr := string(category)
			if categoryStr == "" {
				categoryStr = "未知"
				autoLog.Sugar.Warnf("物品[%s]未匹配到分类，默认归为'未知'", itemName)
			}

			// 其余既有归并规则保持不变；已归并的鳗鱼和螃蟹不再重复改名。
			if strings.Contains(itemName, "晶蝶") {
				itemName = "晶蝶"
			} else if strings.Contains(itemName, "蜥") {
				itemName = "蜥"
			} else if strings.Contains(itemName, "鲈") {
				itemName = "鲈鱼"
			}

			// 3.4 添加物品到分类
			// 如果该分类还未初始化内层map，先初始化
			if pickupRecord.Item[categoryStr] == nil {
				pickupRecord.Item[categoryStr] = make(map[string]int)
			}
			// 向该分类的内层map添加物品-数量（支持同一分类多个物品）
			pickupRecord.Item[categoryStr][itemName] = pickupRecord.Item[categoryStr][itemName] + itemCount

			//// 3.3 核心修复：避免同一分类下物品被覆盖
			//// 如果该分类还未初始化内层map，先初始化
			//if pickupRecord.Item[categoryStr] == nil {
			//	pickupRecord.Item[categoryStr] = make(map[string]int)
			//}
			//// 向该分类的内层map添加物品-数量（支持同一分类多个物品）
			//pickupRecord.Item[categoryStr][itemName] = pickupRecord.Item[categoryStr][itemName] + itemCount

			return true
		})

		// 4. 将当前记录加入结果列表
		pickupRecords = append(pickupRecords, pickupRecord)
		return true
	})

	return pickupRecords
}

type FileNode struct {
	Name     string      `json:"name"`               // 文件名
	Path     string      `json:"path"`               // 完整路径
	IsDir    bool        `json:"is_dir"`             // 是否是目录
	Disabled bool        `json:"disabled"`           // 是否为已禁用路线
	Size     int64       `json:"size"`               // 大小 (字节)
	Children []*FileNode `json:"children,omitempty"` // 子节点 (如果是文件则为空)
	Record   Record      `json:"record,omitempty"`
}

// GenerateTree 递归生成文件树
func GenerateTree(path string, exclude ...string) (*FileNode, error) {
	// 1. 获取当前路径的文件信息
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}

	// 2. 创建当前节点
	node := &FileNode{
		Name:     info.Name(),
		Path:     path,
		IsDir:    info.IsDir(),
		Disabled: !info.IsDir() && IsDisabledRouteFileName(info.Name()),
		Size:     info.Size(),
	}

	// 3. 如果是文件，直接返回（没有子节点）
	if !info.IsDir() {
		return node, nil
	}

	// 4. 如果是目录，读取目录下所有内容
	entries, err := os.ReadDir(path)
	if err != nil {
		// 如果读取目录失败（例如权限问题），这里可以选择返回错误，或者记录日志并返回空目录
		// 这里选择返回错误
		return nil, err
	}

	// 5. 遍历目录内容，递归构建子节点
	for _, entry := range entries {

		if tools.DetermineFileType(entry.Name(), exclude...) {
			//fmt.Println(entry.Name())
			continue
		}

		// 构建子文件的完整路径
		childPath := filepath.Join(path, entry.Name())

		// 递归调用
		childNode, err := GenerateTree(childPath, exclude...)
		if err != nil {
			// 这里可以根据需求处理子节点的错误，例如跳过权限不足的文件
			fmt.Printf("Error processing %s: %v\n", childPath, err)
			continue
		}

		node.Children = append(node.Children, childNode)
	}

	return node, nil
}
