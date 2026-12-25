package CDCollectionManagement

import (
	"auto-bgi/bgipath"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const maxAutomationRouteFiles = 5000

// RouteFolderCatalog 描述采集管理目录中的一个服务端文件夹标识。
// ID 使用相对于采集根目录的路径，不把本机绝对路径暴露给前端或规则定义。
type RouteFolderCatalog struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	RouteCount    int    `json:"routeCount"`
	EnabledCount  int    `json:"enabledCount"`
	DisabledCount int    `json:"disabledCount"`
}

// RouteFolderToggleResult 返回一次文件夹批量启停的逐项结果。
type RouteFolderToggleResult struct {
	FolderID string `json:"folderId"`
	Disabled bool   `json:"disabled"`
	RouteToggleResult
}

// ListRouteFolderCatalog 枚举采集管理根目录和全部子目录。
// 目录统计按递归范围计算，便于自动化规则直接选择一个文件夹。
func ListRouteFolderCatalog() ([]RouteFolderCatalog, error) {
	rootPath, err := resolveAutomationRouteFolder(".")
	if err != nil {
		return nil, err
	}

	folders := map[string]*RouteFolderCatalog{
		".": {ID: ".", Name: filepath.Base(rootPath)},
	}
	err = filepath.WalkDir(rootPath, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != rootPath && entry.Type()&os.ModeSymlink != 0 {
				return filepath.SkipDir
			}
			if path != rootPath {
				relative, relativeErr := filepath.Rel(rootPath, path)
				if relativeErr != nil {
					return relativeErr
				}
				id := filepath.ToSlash(relative)
				folders[id] = &RouteFolderCatalog{ID: id, Name: filepath.Base(path)}
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 || !entry.Type().IsRegular() {
			return nil
		}
		isEnabled := isActiveRouteFileName(entry.Name())
		isDisabled := IsDisabledRouteFileName(entry.Name())
		if !isEnabled && !isDisabled {
			return nil
		}
		relative, relativeErr := filepath.Rel(rootPath, filepath.Dir(path))
		if relativeErr != nil {
			return relativeErr
		}
		folderID := "."
		if relative != "." {
			folderID = filepath.ToSlash(relative)
		}
		for current := folderID; ; current = parentFolderID(current) {
			folder := folders[current]
			if folder == nil {
				return fmt.Errorf("采集目录索引缺少文件夹 %s", current)
			}
			folder.RouteCount++
			if isDisabled {
				folder.DisabledCount++
			} else {
				folder.EnabledCount++
			}
			if current == "." {
				break
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("读取采集管理文件夹失败: %w", err)
	}

	result := make([]RouteFolderCatalog, 0, len(folders))
	for _, folder := range folders {
		result = append(result, *folder)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].ID == "." {
			return true
		}
		if result[j].ID == "." {
			return false
		}
		return strings.ToLower(result[i].ID) < strings.ToLower(result[j].ID)
	})
	return result, nil
}

// ToggleRouteFolder 按服务端文件夹标识递归启用或禁用 JSON 路线。
// 状态切换仍复用 ToggleRoutes 的路径校验、并发锁和逐项失败结果。
func ToggleRouteFolder(folderID string, disabled bool) (RouteFolderToggleResult, error) {
	cleanID := normalizeAutomationFolderID(folderID)
	folderPath, err := resolveAutomationRouteFolder(cleanID)
	if err != nil {
		return RouteFolderToggleResult{}, err
	}
	paths, err := automationRouteFiles(folderPath, disabled)
	if err != nil {
		return RouteFolderToggleResult{}, err
	}
	if len(paths) == 0 {
		return RouteFolderToggleResult{
			FolderID: cleanID,
			Disabled: disabled,
			RouteToggleResult: RouteToggleResult{
				Message:  "没有需要更新的路线",
				Paths:    []string{},
				Failures: []RouteToggleFailure{},
			},
		}, nil
	}
	result := ToggleRoutes(paths, disabled)
	return RouteFolderToggleResult{FolderID: cleanID, Disabled: disabled, RouteToggleResult: result}, nil
}

// automationRouteFiles 只返回当前目标状态相反的普通文件，避免重复改名产生误报。
func automationRouteFiles(folderPath string, disabling bool) ([]string, error) {
	paths := make([]string, 0)
	err := filepath.WalkDir(folderPath, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != folderPath && entry.Type()&os.ModeSymlink != 0 {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 || !entry.Type().IsRegular() {
			return nil
		}
		matched := (disabling && isActiveRouteFileName(entry.Name())) || (!disabling && IsDisabledRouteFileName(entry.Name()))
		if !matched {
			return nil
		}
		paths = append(paths, path)
		if len(paths) > maxAutomationRouteFiles {
			return fmt.Errorf("单次自动化路线启停最多处理 %d 个文件", maxAutomationRouteFiles)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("枚举采集路线失败: %w", err)
	}
	sort.Strings(paths)
	return paths, nil
}

// resolveAutomationRouteFolder 将服务端标识解析到采集根目录内的真实目录。
// 解析阶段拒绝绝对路径、路径穿越、符号链接和目录外的真实路径。
func resolveAutomationRouteFolder(folderID string) (string, error) {
	// 在清理路径前拒绝显式的上级目录片段，避免把路径穿越输入归一化成合法目录标识。
	rawID := strings.TrimSpace(strings.ReplaceAll(folderID, "\\", "/"))
	for _, part := range strings.Split(rawID, "/") {
		if part == ".." {
			return "", fmt.Errorf("采集文件夹标识包含路径穿越片段")
		}
	}
	rootPath, err := filepath.Abs(filepath.Clean(pathingRootDir()))
	if err != nil {
		return "", fmt.Errorf("解析采集根目录失败: %w", err)
	}
	rootInfo, err := os.Stat(rootPath)
	if err != nil {
		return "", fmt.Errorf("读取采集根目录失败: %w", err)
	}
	if !rootInfo.IsDir() {
		return "", fmt.Errorf("采集根路径不是文件夹")
	}

	cleanID := normalizeAutomationFolderID(folderID)
	if filepath.IsAbs(cleanID) {
		return "", fmt.Errorf("采集文件夹标识不能是绝对路径")
	}
	relative := filepath.FromSlash(cleanID)
	if relative == "." {
		relative = ""
	}
	if relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("采集文件夹标识超出根目录范围")
	}
	folderPath := filepath.Join(rootPath, relative)
	info, err := os.Lstat(folderPath)
	if err != nil {
		return "", fmt.Errorf("读取采集文件夹失败: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("采集文件夹标识不是普通文件夹")
	}

	resolvedRoot, err := bgipath.EvalPath(rootPath)
	if err != nil {
		return "", fmt.Errorf("解析采集根目录失败: %w", err)
	}
	resolvedFolder, err := bgipath.EvalPath(folderPath)
	if err != nil {
		return "", fmt.Errorf("解析采集文件夹失败: %w", err)
	}
	relativeResolved, err := filepath.Rel(resolvedRoot, resolvedFolder)
	if err != nil || relativeResolved == ".." || strings.HasPrefix(relativeResolved, ".."+string(os.PathSeparator)) || filepath.IsAbs(relativeResolved) {
		return "", fmt.Errorf("采集文件夹真实路径不在根目录范围内")
	}
	return folderPath, nil
}

// normalizeAutomationFolderID 统一目录标识格式并保留根目录“.”。
func normalizeAutomationFolderID(folderID string) string {
	cleanID := strings.TrimSpace(strings.ReplaceAll(folderID, "\\", "/"))
	if cleanID == "" || cleanID == "." {
		return "."
	}
	cleanID = filepath.ToSlash(filepath.Clean(filepath.FromSlash(cleanID)))
	return cleanID
}

// parentFolderID 返回目录标识的上一级，用于聚合递归统计。
func parentFolderID(folderID string) string {
	if folderID == "." {
		return "."
	}
	parent := filepath.ToSlash(filepath.Dir(filepath.FromSlash(folderID)))
	if parent == "" || parent == "." {
		return "."
	}
	return parent
}
