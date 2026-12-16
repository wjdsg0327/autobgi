package moongazer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"auto-bgi/genshin/internal/userpath"
	"github.com/gin-gonic/gin"
)

const (
	officialRepoTreeURL      = "https://api.github.com/repos/babalae/bettergi-scripts-list/git/trees/main?recursive=1"
	officialRepoRawPrefix    = "https://raw.githubusercontent.com/babalae/bettergi-scripts-list/main/repo/pathing/"
	officialRepoCacheTTL     = 30 * time.Minute
	pathingRepoFilesCacheTTL = 2 * time.Minute
)

var officialRepoCache struct {
	mu        sync.Mutex
	files     []string
	fetchedAt time.Time
}

// pathingRepoFilesCacheEntry 保存指定 BetterGI 目录的合并路线及缓存时间。
type pathingRepoFilesCacheEntry struct {
	files    []string
	cachedAt time.Time
}

// pathingRepoFilesCache 使用互斥锁保护按 BetterGI 根目录区分的路线缓存。
var pathingRepoFilesCache = struct {
	mu      sync.Mutex
	entries map[string]pathingRepoFilesCacheEntry
}{entries: make(map[string]pathingRepoFilesCacheEntry)}

// PathingRepoFallback 为本地 Repos 目录缺失时提供脚本屋/远程仓库兜底能力。
type PathingRepoFallback struct {
	ListFiles   func() ([]string, error)
	InstallFile func(relPath, dstRoot string) error
}

// RegisterPathingRepoRoutes 暴露 BetterGI 本地、脚本屋缓存或远端官方仓库的路线检索与按需安装接口。
func RegisterPathingRepoRoutes(authenticated *gin.RouterGroup, bgiRootFn func() string, fallback ...PathingRepoFallback) {
	if authenticated == nil || bgiRootFn == nil {
		return
	}
	var fb PathingRepoFallback
	if len(fallback) > 0 {
		fb = fallback[0]
	}
	group := authenticated.Group("/moongazer/pathing-repo")

	group.GET("/files", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		bgiRoot := strings.TrimSpace(bgiRootFn())
		refresh := shouldRefreshPathingRepoFiles(c.Query("refresh"))
		// 缓存有效时直接返回副本，避免重复扫描和远程合并。
		if !refresh {
			if files, ok := getCachedPathingRepoFiles(bgiRoot); ok {
				c.JSON(http.StatusOK, gin.H{"data": files})
				return
			}
		}

		merged := make(map[string]struct{}, 1024)
		addAll := func(items []string) {
			for _, item := range items {
				if item != "" {
					merged[item] = struct{}{}
				}
			}
		}

		addAll(listLocalRepoPathingFiles(bgiRoot))
		if fb.ListFiles != nil {
			if warehouseFiles, err := fb.ListFiles(); err == nil {
				addAll(warehouseFiles)
			}
		}
		if remoteFiles, err := listRemoteOfficialPathingFiles(c.Request.Context(), refresh); err == nil {
			addAll(remoteFiles)
		}

		files := make([]string, 0, len(merged))
		for item := range merged {
			files = append(files, item)
		}
		sort.Strings(files)
		// 保存本次合并结果，供相同 BetterGI 目录的后续请求复用。
		setCachedPathingRepoFiles(bgiRoot, files)
		c.JSON(http.StatusOK, gin.H{"data": files})
	})

	group.POST("/install", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var input struct {
			Path string `json:"path"`
		}
		if err := c.ShouldBindJSON(&input); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式无效"})
			return
		}
		rel, ok := sanitizeRepoRelPath(input.Path)
		if !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "路线相对路径无效"})
			return
		}
		bgiRoot := strings.TrimSpace(bgiRootFn())
		if bgiRoot == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "未配置 BetterGI 安装目录"})
			return
		}
		userPathingRoot, err := userpath.Path(bgiRoot, "AutoPathing")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		dstPath, err := joinContainedPath(userPathingRoot, rel)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		if content, readErr := readLocalRepoPathingFile(bgiRoot, rel); readErr == nil {
			if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("创建本地路线目录失败：%v", err)})
				return
			}
			if err := userpath.WriteFilePreserveHardlink(dstPath, content, 0644); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"installed": true, "path": rel})
			return
		}

		if fb.InstallFile != nil {
			if installErr := fb.InstallFile(rel, userPathingRoot); installErr == nil {
				c.JSON(http.StatusOK, gin.H{"installed": true, "path": rel})
				return
			}
		}

		content, err := downloadRemoteOfficialPathingFile(c.Request.Context(), rel)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": fmt.Sprintf("获取仓库路线失败：%v", err)})
			return
		}
		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("创建本地路线目录失败：%v", err)})
			return
		}
		if err := userpath.WriteFilePreserveHardlink(dstPath, content, 0644); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"installed": true, "path": rel})
	})
}

// shouldRefreshPathingRepoFiles 判断请求是否要求绕过路线列表缓存并重新扫描。
func shouldRefreshPathingRepoFiles(value string) bool {
	value = strings.TrimSpace(value)
	return value == "1" || strings.EqualFold(value, "true")
}

// getCachedPathingRepoFiles 在缓存未过期时返回指定目录的路线副本。
func getCachedPathingRepoFiles(bgiRoot string) ([]string, bool) {
	pathingRepoFilesCache.mu.Lock()
	defer pathingRepoFilesCache.mu.Unlock()

	entry, ok := pathingRepoFilesCache.entries[bgiRoot]
	if !ok {
		return nil, false
	}
	if time.Since(entry.cachedAt) >= pathingRepoFilesCacheTTL {
		delete(pathingRepoFilesCache.entries, bgiRoot)
		return nil, false
	}
	return append([]string(nil), entry.files...), true
}

// setCachedPathingRepoFiles 保存合并路线的副本，避免调用方修改缓存内容。
func setCachedPathingRepoFiles(bgiRoot string, files []string) {
	pathingRepoFilesCache.mu.Lock()
	defer pathingRepoFilesCache.mu.Unlock()

	pathingRepoFilesCache.entries[bgiRoot] = pathingRepoFilesCacheEntry{
		files:    append([]string(nil), files...),
		cachedAt: time.Now(),
	}
}
func listLocalRepoPathingFiles(bgiRoot string) []string {
	if bgiRoot == "" {
		return []string{}
	}
	repoRoot := findLocalPathingRepoRoot(bgiRoot)
	if repoRoot == "" {
		return []string{}
	}
	files := make([]string, 0, 256)
	_ = filepath.WalkDir(repoRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		if !strings.EqualFold(filepath.Ext(d.Name()), ".json") {
			return nil
		}
		rel, relErr := filepath.Rel(repoRoot, path)
		if relErr != nil {
			return nil
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(files)
	return files
}

func findLocalPathingRepoRoot(bgiRoot string) string {
	direct := filepath.Join(bgiRoot, "Repos", "bettergi-scripts-list-git", "repo", "pathing")
	if info, err := os.Stat(direct); err == nil && info.IsDir() {
		return direct
	}
	reposDir := filepath.Join(bgiRoot, "Repos")
	entries, err := os.ReadDir(reposDir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		candidate := filepath.Join(reposDir, entry.Name(), "repo", "pathing")
		if info, statErr := os.Stat(candidate); statErr == nil && info.IsDir() {
			return candidate
		}
	}
	return ""
}

func readLocalRepoPathingFile(bgiRoot, rel string) ([]byte, error) {
	repoRoot := findLocalPathingRepoRoot(bgiRoot)
	if repoRoot == "" {
		return nil, os.ErrNotExist
	}
	srcPath, err := joinContainedPath(repoRoot, rel)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(srcPath)
}

func listRemoteOfficialPathingFiles(ctx context.Context, refresh bool) ([]string, error) {
	officialRepoCache.mu.Lock()
	if !refresh && len(officialRepoCache.files) > 0 && time.Since(officialRepoCache.fetchedAt) < officialRepoCacheTTL {
		cached := append([]string(nil), officialRepoCache.files...)
		officialRepoCache.mu.Unlock()
		return cached, nil
	}
	officialRepoCache.mu.Unlock()

	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, officialRepoTreeURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "AutoBGI-MoongazerDailyPlanner")
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		Tree []struct {
			Path string `json:"path"`
			Type string `json:"type"`
		} `json:"tree"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&parsed); err != nil {
		return nil, err
	}
	const prefix = "repo/pathing/"
	files := make([]string, 0, 512)
	for _, node := range parsed.Tree {
		if node.Type != "blob" || !strings.HasPrefix(node.Path, prefix) {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(node.Path), ".json") {
			continue
		}
		files = append(files, strings.TrimPrefix(node.Path, prefix))
	}
	sort.Strings(files)

	officialRepoCache.mu.Lock()
	officialRepoCache.files = append([]string(nil), files...)
	officialRepoCache.fetchedAt = time.Now()
	officialRepoCache.mu.Unlock()
	return files, nil
}

func downloadRemoteOfficialPathingFile(ctx context.Context, rel string) ([]byte, error) {
	parts := strings.Split(rel, "/")
	for i, seg := range parts {
		parts[i] = url.PathEscape(seg)
	}
	rawURL := officialRepoRawPrefix + strings.Join(parts, "/")
	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "AutoBGI-MoongazerDailyPlanner")
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

func sanitizeRepoRelPath(raw string) (string, bool) {
	cleaned := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	cleaned = strings.TrimPrefix(cleaned, "/")
	if cleaned == "" || strings.Contains(cleaned, ":") || strings.ContainsRune(cleaned, '\x00') {
		return "", false
	}
	if !strings.HasSuffix(strings.ToLower(cleaned), ".json") {
		return "", false
	}
	for _, seg := range strings.Split(cleaned, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.ContainsAny(seg, `*?"<>|`) {
			return "", false
		}
	}
	return cleaned, true
}

func joinContainedPath(root, relSlash string) (string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("解析目录失败：%w", err)
	}
	target := filepath.Join(absRoot, filepath.FromSlash(relSlash))
	rel, err := filepath.Rel(absRoot, target)
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("路线路径超出允许目录")
	}
	return target, nil
}
