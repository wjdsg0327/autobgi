package abgiObs

import (
	"fmt"
	"io/fs"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"auto-bgi/autoLog"
	"auto-bgi/config"
)

var videoExtensions = map[string]struct{}{
	".mp4":  {},
	".mkv":  {},
	".avi":  {},
	".mov":  {},
	".flv":  {},
	".wmv":  {},
	".webm": {},
}

// SanitizeFileName 移除跨平台非法字符，并避免生成空文件名。
func SanitizeFileName(name string) string {
	reg := regexp.MustCompile(`[<>:"/\\|?*\x00-\x1F]`)
	cleaned := reg.ReplaceAllString(strings.TrimSpace(name), "")
	cleaned = strings.Trim(cleaned, " .")
	cleaned = strings.TrimSuffix(cleaned, ".json")
	if cleaned == "" {
		return "untitled"
	}
	return cleaned
}

// renameRecordedFile 在 OBS 完成写入后进行有限重试；失败时保留原文件而不是报告虚假目标路径。
func renameRecordedFile(outputPath, videoName, savePath string) MediaSaveResult {
	if outputPath == "" {
		return MediaSaveResult{Warning: "OBS 未返回文件路径"}
	}
	if strings.TrimSpace(savePath) == "" {
		return MediaSaveResult{Path: outputPath, Warning: "未配置 OBS 保存目录，保留 OBS 原始文件名"}
	}
	if err := os.MkdirAll(savePath, 0o755); err != nil {
		warning := fmt.Sprintf("无法创建 OBS 保存目录，保留原文件: %v", err)
		autoLog.Sugar.Warn(warning)
		return MediaSaveResult{Path: outputPath, Warning: warning}
	}

	name := SanitizeFileName(videoName)
	if name == "untitled" {
		name = "未指定"
	}
	extension := strings.ToLower(filepath.Ext(outputPath))
	if _, ok := videoExtensions[extension]; !ok {
		extension = filepath.Ext(outputPath)
	}
	base := filepath.Join(savePath, name+"-"+time.Now().Format("2006-01-02-15-04-05"))
	target := uniqueMediaPath(base, extension)

	deadline := time.Now().Add(5 * time.Second)
	for delay := 100 * time.Millisecond; ; delay *= 2 {
		if err := os.Rename(outputPath, target); err == nil {
			autoLog.Sugar.Infof("OBS 文件重命名成功: %s", target)
			return MediaSaveResult{Path: target}
		} else if time.Now().After(deadline) || (!os.IsPermission(err) && !strings.Contains(strings.ToLower(err.Error()), "being used")) {
			warning := fmt.Sprintf("文件重命名失败，保留 OBS 原始文件: %v", err)
			autoLog.Sugar.Warn(warning)
			return MediaSaveResult{Path: outputPath, Warning: warning}
		}
		if delay > time.Second {
			delay = time.Second
		}
		time.Sleep(delay)
	}
}

// uniqueMediaPath 通过数字后缀避免同一秒内的保存覆盖已有文件。
func uniqueMediaPath(base, extension string) string {
	candidate := base + extension
	if _, err := os.Stat(candidate); os.IsNotExist(err) {
		return candidate
	}
	for index := 2; ; index++ {
		candidate = fmt.Sprintf("%s-%d%s", base, index, extension)
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
}

// ResolveVideoPath 将用户输入限制在录制根目录内，并校验扩展名和符号链接最终目标。
func ResolveVideoPath(root, relativePath string) (string, error) {
	root = strings.TrimSpace(root)
	relativePath = strings.TrimSpace(relativePath)
	if root == "" || relativePath == "" {
		return "", fmt.Errorf("%w: 视频路径不能为空", ErrInvalidArgument)
	}
	if filepath.IsAbs(relativePath) || filepath.VolumeName(relativePath) != "" {
		return "", fmt.Errorf("%w: 不允许绝对路径", ErrInvalidArgument)
	}
	clean := filepath.Clean(filepath.FromSlash(relativePath))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("%w: 视频路径越界", ErrInvalidArgument)
	}
	extension := strings.ToLower(filepath.Ext(clean))
	if _, ok := videoExtensions[extension]; !ok {
		return "", fmt.Errorf("%w: 不支持的媒体类型", ErrInvalidArgument)
	}

	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	targetAbs, err := filepath.Abs(filepath.Join(rootAbs, clean))
	if err != nil {
		return "", err
	}
	if !pathWithinRoot(rootAbs, targetAbs) {
		return "", fmt.Errorf("%w: 视频路径越界", ErrInvalidArgument)
	}

	rootResolved, rootErr := filepath.EvalSymlinks(rootAbs)
	targetResolved, targetErr := filepath.EvalSymlinks(targetAbs)
	if rootErr == nil && targetErr == nil && !pathWithinRoot(rootResolved, targetResolved) {
		return "", fmt.Errorf("%w: 视频符号链接越界", ErrInvalidArgument)
	}
	return targetAbs, nil
}

// pathWithinRoot 使用 filepath.Rel 判断目标是否仍位于根目录内。
func pathWithinRoot(root, target string) bool {
	relative, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return relative == "." || (!filepath.IsAbs(relative) && relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator)))
}

// VideoContentType 根据文件扩展名返回浏览器播放所需的 MIME 类型。
func VideoContentType(path string) string {
	if value := mime.TypeByExtension(strings.ToLower(filepath.Ext(path))); value != "" {
		return value
	}
	return "application/octet-stream"
}

// DeleteVideosByAge 删除指定天数以前的视频；days 为 0 时删除全部视频。
// 遍历过程不会跟随符号链接，也不会删除非视频文件。
func DeleteVideosByAge(days int) error {
	if days < 0 {
		return fmt.Errorf("%w: 保留天数不能小于 0", ErrInvalidArgument)
	}
	root := strings.TrimSpace(config.Cfg.ScreenRecord.ObsSavePath)
	if root == "" {
		return fmt.Errorf("未配置 OBS 保存目录")
	}
	cutoff := time.Now().AddDate(0, 0, -days)
	deleted := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if _, ok := videoExtensions[strings.ToLower(filepath.Ext(entry.Name()))]; !ok {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		if days != 0 && !info.ModTime().Before(cutoff) {
			return nil
		}
		if err := os.Remove(path); err != nil {
			autoLog.Sugar.Errorf("删除 OBS 视频失败 [%s]: %v", entry.Name(), err)
			return nil
		}
		deleted++
		return nil
	})
	if err != nil {
		return fmt.Errorf("扫描 OBS 保存目录失败: %w", err)
	}
	autoLog.Sugar.Infof("OBS 视频清理完成，共删除 %d 个文件", deleted)
	return nil
}

// sortVideosByModified 保持媒体接口稳定返回最新文件在前，前端无需重复排序。
func sortVideosByModified(videos []VideoInfo) {
	sort.SliceStable(videos, func(i, j int) bool {
		return videos[i].modifiedAt.After(videos[j].modifiedAt)
	})
}
