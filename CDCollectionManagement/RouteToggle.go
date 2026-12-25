package CDCollectionManagement

import (
	"auto-bgi/bgipath"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	// disabledRouteSuffix 是禁用路线使用的文件名后缀。
	disabledRouteSuffix = ".不跑"
	// maxRouteTogglePaths 限制单次请求处理的路线数量，避免异常请求占用过多文件系统操作。
	maxRouteTogglePaths = 5000
	// maxRouteToggleBodySize 限制批量改名请求体大小，避免异常路径输入占用过多内存。
	maxRouteToggleBodySize int64 = 2 << 20
)

// routeToggleMutex 防止同一进程内批量切换和批量删除同时改动路线文件。
var routeToggleMutex sync.Mutex

// RouteToggleFailure 描述批量切换中单条路线失败的原因。
type RouteToggleFailure struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// RouteToggleResult 是批量禁用或恢复路线的操作结果。
type RouteToggleResult struct {
	Message      string               `json:"message"`
	Paths        []string             `json:"paths"`
	SuccessCount int                  `json:"successCount"`
	FailedCount  int                  `json:"failedCount"`
	Failures     []RouteToggleFailure `json:"failures,omitempty"`
}

// IsDisabledRouteFileName 判断文件名是否为“路线.json.不跑”格式。
func IsDisabledRouteFileName(name string) bool {
	return strings.HasSuffix(strings.ToLower(strings.TrimSpace(name)), strings.ToLower(disabledRouteSuffix)) &&
		isActiveRouteFileName(strings.TrimSuffix(strings.TrimSpace(name), disabledRouteSuffix))
}

// logicalRouteFileName 返回路线参与冲突判断时使用的逻辑文件名。
func logicalRouteFileName(name string) string {
	name = strings.TrimSpace(name)
	if IsDisabledRouteFileName(name) {
		return strings.TrimSuffix(name, disabledRouteSuffix)
	}
	return name
}

// isActiveRouteFileName 判断文件名是否为可运行的 JSON 路线。
func isActiveRouteFileName(name string) bool {
	return strings.EqualFold(filepath.Ext(strings.TrimSpace(name)), ".json")
}

// routeFileBaseName 返回文件名对应的启用状态和目标文件名。
func routeFileBaseName(name string, disabled bool) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("路线文件名不能为空")
	}
	if disabled {
		if !isActiveRouteFileName(name) {
			return "", fmt.Errorf("只能禁用 .json 路线文件")
		}
		return name + disabledRouteSuffix, nil
	}
	if !IsDisabledRouteFileName(name) {
		return "", fmt.Errorf("只能恢复 .json%s 路线文件", disabledRouteSuffix)
	}
	// IsDisabledRouteFileName 已确认后缀存在，这里使用长度切片避免误删文件名中的其他内容。
	return name[:len(name)-len(disabledRouteSuffix)], nil
}

// validateRouteTogglePath 校验路线来源路径，并计算重命名后的目标路径。
// 校验同时覆盖绝对路径范围、符号链接、目录类型和文件名后缀，避免借助路径穿越操作目录外文件。
func validateRouteTogglePath(rawPath string, disabled bool) (sourcePath, targetPath string, err error) {
	rootPath := filepath.Clean(strings.TrimSpace(pathingRootDir()))
	if rootPath == "" || rootPath == "." {
		return "", "", fmt.Errorf("采集路线根目录未配置")
	}
	rootPath, err = filepath.Abs(rootPath)
	if err != nil {
		return "", "", fmt.Errorf("解析采集路线根目录失败: %w", err)
	}
	rootInfo, err := os.Stat(rootPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", "", fmt.Errorf("采集路线根目录不存在")
		}
		return "", "", fmt.Errorf("读取采集路线根目录失败: %w", err)
	}
	if !rootInfo.IsDir() {
		return "", "", fmt.Errorf("采集路线根路径不是文件夹")
	}

	cleanPath := filepath.Clean(strings.TrimSpace(rawPath))
	if cleanPath == "" || cleanPath == "." || !filepath.IsAbs(cleanPath) {
		return "", "", fmt.Errorf("路线路径必须是采集目录内的绝对路径")
	}
	relativePath, err := filepath.Rel(rootPath, cleanPath)
	if err != nil || relativePath == "." || relativePath == ".." || strings.HasPrefix(relativePath, ".."+string(os.PathSeparator)) || filepath.IsAbs(relativePath) {
		return "", "", fmt.Errorf("路线路径不在采集目录范围内")
	}

	fileInfo, err := os.Lstat(cleanPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", "", fmt.Errorf("路线文件不存在")
		}
		return "", "", fmt.Errorf("读取路线文件失败: %w", err)
	}
	if fileInfo.IsDir() {
		return "", "", fmt.Errorf("不能操作文件夹")
	}
	if fileInfo.Mode()&os.ModeSymlink != 0 {
		return "", "", fmt.Errorf("不允许操作符号链接路线")
	}
	if !fileInfo.Mode().IsRegular() {
		return "", "", fmt.Errorf("路线路径不是普通文件")
	}

	// 解析真实路径，防止父级目录中的符号链接把操作引到采集根目录之外。
	resolvedRoot, err := bgipath.EvalPath(rootPath)
	if err != nil {
		return "", "", fmt.Errorf("解析采集路线根目录失败: %w", err)
	}
	resolvedSource, err := bgipath.EvalPath(cleanPath)
	if err != nil {
		return "", "", fmt.Errorf("解析路线文件失败: %w", err)
	}
	resolvedRelative, err := filepath.Rel(resolvedRoot, resolvedSource)
	if err != nil || resolvedRelative == ".." || strings.HasPrefix(resolvedRelative, ".."+string(os.PathSeparator)) || filepath.IsAbs(resolvedRelative) {
		return "", "", fmt.Errorf("路线真实路径不在采集目录范围内")
	}

	targetName, err := routeFileBaseName(filepath.Base(cleanPath), disabled)
	if err != nil {
		return "", "", err
	}
	targetPath = filepath.Join(filepath.Dir(cleanPath), targetName)
	if targetPath == cleanPath {
		return "", "", fmt.Errorf("路线已经是目标状态")
	}
	// 目标路径和来源路径共享已经校验过的父目录；再次检查相对路径，防止特殊文件名绕过校验。
	targetRelative, err := filepath.Rel(rootPath, targetPath)
	if err != nil || targetRelative == ".." || strings.HasPrefix(targetRelative, ".."+string(os.PathSeparator)) || filepath.IsAbs(targetRelative) {
		return "", "", fmt.Errorf("目标路线路径不在采集目录范围内")
	}
	if targetInfo, statErr := os.Lstat(targetPath); statErr == nil {
		if targetInfo.IsDir() {
			return "", "", fmt.Errorf("目标文件名与文件夹冲突")
		}
		return "", "", fmt.Errorf("目标路线文件已存在")
	} else if !os.IsNotExist(statErr) {
		return "", "", fmt.Errorf("检查目标路线文件失败: %w", statErr)
	}

	return cleanPath, targetPath, nil
}

// ToggleRoutes 批量切换路线文件的禁用状态；单条失败不会影响其他路线。
func ToggleRoutes(paths []string, disabled bool) RouteToggleResult {
	result := RouteToggleResult{
		Paths:    make([]string, 0, len(paths)),
		Failures: make([]RouteToggleFailure, 0),
	}
	seen := make(map[string]struct{}, len(paths))

	routeToggleMutex.Lock()
	defer routeToggleMutex.Unlock()

	for _, rawPath := range paths {
		pathKey := strings.ToLower(filepath.Clean(strings.TrimSpace(rawPath)))
		if _, exists := seen[pathKey]; exists {
			continue
		}
		seen[pathKey] = struct{}{}

		sourcePath, targetPath, err := validateRouteTogglePath(rawPath, disabled)
		if err != nil {
			result.Failures = append(result.Failures, RouteToggleFailure{Path: rawPath, Message: err.Error()})
			continue
		}
		if err := os.Rename(sourcePath, targetPath); err != nil {
			// 重命名前后都不覆盖目标文件；目标在并发请求中出现时也作为当前项失败。
			result.Failures = append(result.Failures, RouteToggleFailure{Path: rawPath, Message: fmt.Sprintf("重命名路线文件失败: %v", err)})
			continue
		}
		result.Paths = append(result.Paths, targetPath)
		result.SuccessCount++
	}

	result.FailedCount = len(result.Failures)
	switch {
	case result.SuccessCount == 0 && result.FailedCount > 0:
		result.Message = "没有路线状态被更新"
	case result.FailedCount > 0:
		result.Message = "部分路线状态已更新"
	default:
		result.Message = "路线状态更新成功"
	}
	return result
}
