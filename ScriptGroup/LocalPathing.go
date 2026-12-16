package ScriptGroup

import (
	"auto-bgi/autoLog"
	"auto-bgi/bgipath"
	"auto-bgi/config"
	"encoding/json"
	"github.com/tidwall/gjson"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type LocalPathingFileInfo struct {
	Name         string `json:"name"`
	FolderName   string `json:"folderName"`
	RelativePath string `json:"relativePath"`
}

// pathingContentSummary 是供前端缩略图使用的简化 pathing JSON 摘要。
// 字段全部小写（JSON tag），positions 仅保留绘制需要的 x/y/type/move_mode。
type pathingInfoSummary struct {
	Name        string   `json:"name"`
	MapName     string   `json:"mapName"`
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

type pathingPositionSummary struct {
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Type     string  `json:"type"`
	MoveMode string  `json:"moveMode,omitempty"`
}

type pathingContentSummary struct {
	Info      pathingInfoSummary       `json:"info"`
	Positions []pathingPositionSummary `json:"positions"`
	LoadError string                   `json:"loadError,omitempty"`
}

// pathingContentCacheEntry 单条 pathing 摘要缓存条目。
type pathingContentCacheEntry struct {
	LoadedAt time.Time
	Summary  pathingContentSummary
}

// pathingSummaryCache 内存缓存：key=相对路径（/ 分隔），value=带过期时间的摘要。
// 使用 sync.Map 避免并发读写冲突；命中即直接返回，避免重复磁盘 IO。
var pathingSummaryCache sync.Map

// pathingSummaryTTL 摘要缓存有效期 30s；保存配置组后调用 invalidate 主动清理。
const pathingSummaryTTL = 30 * time.Second

func pathingSummaryKey(relativePath string) string {
	return strings.ReplaceAll(relativePath, "\\", "/")
}

func readPathingSummary(absolutePath string) (pathingContentSummary, error) {
	data, err := os.ReadFile(absolutePath)
	if err != nil {
		return pathingContentSummary{}, err
	}

	summary := pathingContentSummary{
		Info: pathingInfoSummary{Tags: []string{}},
	}
	// 优先使用 gjson 直接读取 JSON 节点，避免反序列化整个 pathing 文件。
	if v := gjson.GetBytes(data, "info.name").String(); v != "" {
		summary.Info.Name = v
	}
	if v := gjson.GetBytes(data, "info.map_name").String(); v != "" {
		summary.Info.MapName = v
	}
	if v := gjson.GetBytes(data, "info.type").String(); v != "" {
		summary.Info.Type = v
	}
	if v := gjson.GetBytes(data, "info.description").String(); v != "" {
		summary.Info.Description = v
	}
	for _, tag := range gjson.GetBytes(data, "info.tags").Array() {
		if t := tag.String(); t != "" {
			summary.Info.Tags = append(summary.Info.Tags, t)
		}
	}

	// 只取绘制缩略图需要的字段，避免把大文件（动辄 100KB+）整段返回。
	for _, item := range gjson.GetBytes(data, "positions").Array() {
		pos := pathingPositionSummary{
			X:        item.Get("x").Float(),
			Y:        item.Get("y").Float(),
			Type:     item.Get("type").String(),
			MoveMode: item.Get("move_mode").String(),
		}
		summary.Positions = append(summary.Positions, pos)
	}

	return summary, nil
}

// GetPathingContent 提供 pathing JSON 的摘要给前端渲染缩略图。
// 支持单个或多个相对路径：单路径直接用 ?paths=xxx；多路径用 ?paths=["a.json","b/x.json"]。
func (s *ScriptGroupConfig) GetPathingContent(c *gin.Context) {
	raw := strings.TrimSpace(c.Query("paths"))
	if raw == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": "paths 不能为空"})
		return
	}

	pathingDir := filepath.Join(bgipath.UserDirOrDefault(config.Cfg.BetterGIAddress), "AutoPathing")

	// 统一解码：浏览器 fetch 会自动 URL 编码，但用户手填 | 分隔的多路径时需要保留原文。
	decode := func(value string) string {
		if value == "" {
			return ""
		}
		if decoded, err := url.QueryUnescape(value); err == nil {
			return decoded
		}
		return value
	}

	requestPaths := make([]string, 0)
	decodedRaw := decode(raw)
	if strings.HasPrefix(decodedRaw, "[") {
		// 数组形式：原样按 JSON 解析。
		var arr []string
		if err := json.Unmarshal([]byte(decodedRaw), &arr); err == nil {
			requestPaths = append(requestPaths, arr...)
		}
	} else {
		// 兼容单路径或 | 分隔的多路径。
		for _, p := range strings.Split(decodedRaw, "|") {
			if p = strings.TrimSpace(p); p != "" {
				requestPaths = append(requestPaths, p)
			}
		}
	}

	results := make([]gin.H, 0, len(requestPaths))
	for _, rel := range requestPaths {
		key := pathingSummaryKey(rel)
		now := time.Now()

		if cached, ok := pathingSummaryCache.Load(key); ok {
			entry := cached.(pathingContentCacheEntry)
			if now.Sub(entry.LoadedAt) < pathingSummaryTTL {
				results = append(results, gin.H{"path": rel, "data": entry.Summary, "cached": true})
				continue
			}
		}

		absolute := filepath.Join(pathingDir, rel)
		summary, err := readPathingSummary(absolute)
		if err != nil {
			autoLog.Sugar.Warnf("读取 pathing JSON 失败: %s %v", rel, err)
			results = append(results, gin.H{
				"path": rel,
				"data": pathingContentSummary{LoadError: err.Error()},
			})
			continue
		}

		pathingSummaryCache.Store(key, pathingContentCacheEntry{LoadedAt: now, Summary: summary})
		results = append(results, gin.H{"path": rel, "data": summary, "cached": false})
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": results})
}

// InvalidatePathingSummary 清空 pathing 摘要缓存，配置组保存后调用以避免缩略图与磁盘内容不一致。
func InvalidatePathingSummary() {
	pathingSummaryCache.Range(func(key, _ interface{}) bool {
		pathingSummaryCache.Delete(key)
		return true
	})
}
func (s *ScriptGroupConfig) ListLocalPathingFiles(c *gin.Context) {
	pathingDir := filepath.Join(bgipath.UserDirOrDefault(config.Cfg.BetterGIAddress), "AutoPathing")
	files := make([]LocalPathingFileInfo, 0)

	if err := filepath.WalkDir(pathingDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() || strings.ToLower(filepath.Ext(d.Name())) != ".json" {
			return nil
		}

		relativePath, err := filepath.Rel(pathingDir, path)
		if err != nil {
			return nil
		}

		folderName := filepath.Dir(relativePath)
		if folderName == "." {
			folderName = ""
		}

		files = append(files, LocalPathingFileInfo{
			Name:         filepath.Base(path),
			FolderName:   folderName,
			RelativePath: relativePath,
		})
		return nil
	}); err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": []LocalPathingFileInfo{}})
		return
	}

	sort.SliceStable(files, func(i, j int) bool {
		return files[i].RelativePath < files[j].RelativePath
	})

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": files})
}
