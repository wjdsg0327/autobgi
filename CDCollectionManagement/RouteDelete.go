package CDCollectionManagement

import (
	"auto-bgi/bgipath"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// maxRouteDeletePaths 限制单次批量删除的路线数量，避免异常请求触发过多文件操作。
	maxRouteDeletePaths = 5000
	// maxRouteDeleteBodySize 限制批量删除请求体大小，避免异常路径输入占用过多内存。
	maxRouteDeleteBodySize int64 = 2 << 20
)

// RouteDeleteFailure 描述批量删除中单条路线失败的原因。
type RouteDeleteFailure struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// RouteDeleteResult 是批量删除路线的操作结果。
type RouteDeleteResult struct {
	Message      string               `json:"message"`
	Paths        []string             `json:"paths"`
	SuccessCount int                  `json:"successCount"`
	FailedCount  int                  `json:"failedCount"`
	Failures     []RouteDeleteFailure `json:"failures,omitempty"`
}

// validateRouteDeletePath 校验待删除路径，确保它是采集目录内的普通路线文件。
func validateRouteDeletePath(rawPath string) (string, error) {
	rootPath := filepath.Clean(strings.TrimSpace(pathingRootDir()))
	if rootPath == "" || rootPath == "." {
		return "", fmt.Errorf("采集路线根目录未配置")
	}
	rootPath, err := filepath.Abs(rootPath)
	if err != nil {
		return "", fmt.Errorf("解析采集路线根目录失败: %w", err)
	}
	rootInfo, err := os.Stat(rootPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("采集路线根目录不存在")
		}
		return "", fmt.Errorf("读取采集路线根目录失败: %w", err)
	}
	if !rootInfo.IsDir() {
		return "", fmt.Errorf("采集路线根路径不是文件夹")
	}

	cleanPath := filepath.Clean(strings.TrimSpace(rawPath))
	if cleanPath == "" || cleanPath == "." || !filepath.IsAbs(cleanPath) {
		return "", fmt.Errorf("路线路径必须是采集目录内的绝对路径")
	}
	relativePath, err := filepath.Rel(rootPath, cleanPath)
	if err != nil || relativePath == "." || relativePath == ".." || strings.HasPrefix(relativePath, ".."+string(os.PathSeparator)) || filepath.IsAbs(relativePath) {
		return "", fmt.Errorf("路线路径不在采集目录范围内")
	}

	fileInfo, err := os.Lstat(cleanPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("路线文件不存在")
		}
		return "", fmt.Errorf("读取路线文件失败: %w", err)
	}
	if fileInfo.IsDir() {
		return "", fmt.Errorf("不能批量删除文件夹")
	}
	if fileInfo.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("不允许删除符号链接路线")
	}
	if !fileInfo.Mode().IsRegular() {
		return "", fmt.Errorf("路线路径不是普通文件")
	}
	fileName := filepath.Base(cleanPath)
	if !isActiveRouteFileName(fileName) && !IsDisabledRouteFileName(fileName) {
		return "", fmt.Errorf("只能批量删除路线文件")
	}

	// 解析真实路径，防止父级目录中的符号链接把删除操作引到采集根目录之外。
	resolvedRoot, err := bgipath.EvalPath(rootPath)
	if err != nil {
		return "", fmt.Errorf("解析采集路线根目录失败: %w", err)
	}
	resolvedSource, err := bgipath.EvalPath(cleanPath)
	if err != nil {
		return "", fmt.Errorf("解析路线文件失败: %w", err)
	}
	resolvedRelative, err := filepath.Rel(resolvedRoot, resolvedSource)
	if err != nil || resolvedRelative == "." || resolvedRelative == ".." || strings.HasPrefix(resolvedRelative, ".."+string(os.PathSeparator)) || filepath.IsAbs(resolvedRelative) {
		return "", fmt.Errorf("路线真实路径不在采集目录范围内")
	}

	return cleanPath, nil
}

// DeleteRoutes 批量删除路线文件；单条失败不会影响其他路线。
func DeleteRoutes(paths []string) RouteDeleteResult {
	result := RouteDeleteResult{
		Paths:    make([]string, 0, len(paths)),
		Failures: make([]RouteDeleteFailure, 0),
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

		targetPath, err := validateRouteDeletePath(rawPath)
		if err != nil {
			result.Failures = append(result.Failures, RouteDeleteFailure{Path: rawPath, Message: err.Error()})
			continue
		}
		if err := os.Remove(targetPath); err != nil {
			result.Failures = append(result.Failures, RouteDeleteFailure{Path: rawPath, Message: fmt.Sprintf("删除路线文件失败: %v", err)})
			continue
		}
		result.Paths = append(result.Paths, targetPath)
		result.SuccessCount++
	}

	result.FailedCount = len(result.Failures)
	switch {
	case result.SuccessCount == 0 && result.FailedCount > 0:
		result.Message = "没有路线被删除"
	case result.FailedCount > 0:
		result.Message = "部分路线已删除"
	default:
		result.Message = "路线删除成功"
	}
	return result
}
