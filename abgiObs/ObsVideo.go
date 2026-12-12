package abgiObs

import (
	"auto-bgi/config"
	"auto-bgi/tools"
	"fmt"
	"github.com/gin-gonic/gin"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type VideoInfo struct {
	Name         string    `json:"name"`
	Path         string    `json:"path"`
	RelativePath string    `json:"relativePath"`
	Extension    string    `json:"extension"`
	SizeBytes    int64     `json:"sizeBytes"`
	SizeMB       float64   `json:"sizeMB"`
	ModifiedTime string    `json:"modifiedTime"`
	modifiedAt   time.Time `json:"-"`
}

// GetAllRecordingsInfo 获取指定目录下的视频信息列表
func (V *VideoInfo) GetAllRecordingsInfo(obsPath string) ([]VideoInfo, error) {
	obsPath = strings.TrimSpace(obsPath)
	if obsPath == "" {
		return nil, fmt.Errorf("未指定 OBS 录制路径")
	}

	videos := make([]VideoInfo, 0)
	err := filepath.WalkDir(obsPath, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if _, ok := videoExtensions[ext]; !ok {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		relativePath, err := filepath.Rel(obsPath, path)
		if err != nil || relativePath == "." || !pathWithinRoot(obsPath, path) {
			return nil
		}
		rawSizeMB := float64(info.Size()) / 1024.0 / 1024.0
		videos = append(videos, VideoInfo{
			Name:         info.Name(),
			Path:         path,
			RelativePath: filepath.ToSlash(relativePath),
			Extension:    ext,
			SizeBytes:    info.Size(),
			SizeMB:       tools.RoundFloat(rawSizeMB, 2),
			ModifiedTime: info.ModTime().Format("2006-01-02 15:04:05"),
			modifiedAt:   info.ModTime(),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sortVideosByModified(videos)
	return videos, nil
}

// DeleteVideo 只删除录制根目录内通过安全校验的视频文件。
func (V *VideoInfo) DeleteVideo(filename string) error {
	if filename == "" {
		return fmt.Errorf("未指定要删除的视频文件")
	}

	videoPath, err := ResolveVideoPath(config.Cfg.ScreenRecord.ObsSavePath, filename)
	if err != nil {
		return err
	}

	if _, err := os.Stat(videoPath); os.IsNotExist(err) {
		return fmt.Errorf("视频文件不存在: %s", filename)
	}

	err = os.Remove(videoPath)
	if err != nil {
		return fmt.Errorf("删除视频失败: %v", err)
	}

	return nil
}

// DeleteAllVideo 处理清空视频的 HTTP 请求，不会删除截图或其他文件。
func (V *VideoInfo) DeleteAllVideo(context *gin.Context) {
	err := DeleteVideosByAge(0)
	if err != nil {
		context.JSON(500, gin.H{
			"message": err.Error(),
		})
		return
	}
	context.JSON(200, gin.H{
		"status": "success",
		"msg":    "删除所有视频成功",
	})
}
