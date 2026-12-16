package warehouse

import (
	"archive/zip"
	"auto-bgi/JsAPI"
	"auto-bgi/ScriptRepo"
	"auto-bgi/autoLog"
	"auto-bgi/bgipath"
	"auto-bgi/config"
	"auto-bgi/tools"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/otiai10/copy"
)

type repoProviderKind string

const (
	// GitHub/GitCode/CNB 三个平台的目录接口和 raw 文件地址格式不同，
	// 新脚本屋只在这里区分平台，安装更新流程保持一致。
	repoProviderGitHub  repoProviderKind = "github"
	repoProviderGitCode repoProviderKind = "gitcode"
	repoProviderCNB     repoProviderKind = "cnb"
)

const defaultScriptRepoURL = "https://cnb.cool/bettergi/bettergi-scripts-list.git"

const (
	newScriptHouseHTTPTimeout        = 90 * time.Second
	newScriptHouseArchiveHTTPTimeout = 10 * time.Minute
)

var newScriptHouseArchiveDownloadMu sync.Mutex

// loadScriptHouseRepoData 便于服务测试注入稳定仓库数据，生产环境默认读取真实远程源。
var loadScriptHouseRepoData = loadRemoteRepoData

type httpRepoSource struct {
	Kind           repoProviderKind
	Owner          string
	Repo           string
	Branch         string
	RepoURL        string
	ContentsAPIURL string
	Client         *http.Client
}

// remoteRepoEntry 统一承接 GitHub/GitCode/CNB 的目录项返回。
// GitHub/GitCode 返回数组，CNB 返回 tree.entries；字段名大体兼容。
type remoteRepoEntry struct {
	Type        string            `json:"type"`
	Path        string            `json:"path"`
	Name        string            `json:"name"`
	DownloadURL string            `json:"download_url"`
	Links       map[string]string `json:"_links"`
}

// remoteFileContent 承接 GitCode/CNB contents API 返回的 base64 文件内容。
// GitHub/CNB raw 地址会直接返回文件字节，不会走这个结构。
type remoteFileContent struct {
	Type     string `json:"type"`
	Encoding string `json:"encoding"`
	Content  string `json:"content"`
}

// newScriptHouseArchiveCacheMeta 记录本地压缩包缓存对应的远程仓库状态。
// repoTime 来自 repo.json 的 time 字段，downloadedAt 是本机实际下载时间，方便排查缓存来源。
type newScriptHouseArchiveCacheMeta struct {
	RepoURL      string `json:"repoUrl"`
	Branch       string `json:"branch"`
	ArchiveURL   string `json:"archiveUrl"`
	RepoTime     string `json:"repoTime"`
	DownloadedAt string `json:"downloadedAt"`
}

func newScriptHouseLogf(level, format string, args ...any) {
	message := "[新脚本屋] " + fmt.Sprintf(format, args...)
	if autoLog.Sugar == nil {
		fmt.Printf("%s %s %s\n", time.Now().Format("2006-01-02 15:04:05"), level, message)
		return
	}
	switch level {
	case "ERROR":
		autoLog.Sugar.Error(message)
	case "WARN":
		autoLog.Sugar.Warn(message)
	default:
		autoLog.Sugar.Info(message)
	}
}

func newScriptHouseInfof(format string, args ...any) {
	newScriptHouseLogf("INFO", format, args...)
}

func newScriptHouseWarnf(format string, args ...any) {
	newScriptHouseLogf("WARN", format, args...)
}

func newScriptHouseErrorf(format string, args ...any) {
	newScriptHouseLogf("ERROR", format, args...)
}

// PathingDirectory 表示远程路线仓库中的目录树节点。
type PathingDirectory struct {
	Name     string             `json:"name"`
	Children []PathingDirectory `json:"children"`
}

// NewScriptHouseListResponse 是新脚本屋列表接口的内部响应模型。
type NewScriptHouseListResponse struct {
	Source  string                      `json:"source"`
	RepoURL string                      `json:"repoUrl"`
	Data    []NewScriptHouseScriptState `json:"data"`
}

// NewScriptHouseScriptState 表示一个本地脚本与远程仓库版本的对比结果。
// 字段沿用页面既有的大写 JSON 命名，保持前后端数据契约稳定。
type NewScriptHouseScriptState struct {
	Name        string `json:"Name"`
	ChineseName string `json:"ChineseName"`
	NowVersion  string `json:"NowVersion"`
	NewVersion  string `json:"NewVersion"`
	Mark        string `json:"Mark"`
	LastUpdated string `json:"LastUpdated"`
	Description string `json:"Description"`
}

// NewScriptHouseScriptInfo 表示安装弹窗里用于搜索和选择的远程脚本信息。
type NewScriptHouseScriptInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     string `json:"version"`
	LastUpdated string `json:"lastUpdated"`
}

// NewScriptHouseUpdatedItem 记录一次成功更新的脚本，供网页、通知和机器人统一展示结果。
type NewScriptHouseUpdatedItem struct {
	Name        string `json:"name"`
	ChineseName string `json:"chineseName"`
	Version     string `json:"version"`
	Message     string `json:"message"`
}

// NewScriptHouseUpdateSummary 汇总批量或指定更新的成功、跳过和失败结果。
type NewScriptHouseUpdateSummary struct {
	Updated  []NewScriptHouseUpdatedItem `json:"updated"`
	Skipped  []string                    `json:"skipped"`
	Failures []string                    `json:"failures"`
	// 全量和指定更新都用本次实际比对结果生成通知，完整日志仍沿用原有字段。
	allUpToDate bool
}

// NoticeText 在所有目标都确认无需更新时给出一条汇总，指定更新另可通知已更新的脚本。
func (summary NewScriptHouseUpdateSummary) NoticeText(notifyUpdated bool) string {
	if summary.allUpToDate {
		return "本次检查的脚本均无需更新。"
	}
	if notifyUpdated && len(summary.Updated) > 0 {
		return "脚本已更新：" + summary.UpdatedText()
	}
	return ""
}

// UpdatedText 列出实际更新成功的脚本名称和版本，没有更新时返回空串。
func (summary NewScriptHouseUpdateSummary) UpdatedText() string {
	names := make([]string, 0, len(summary.Updated))
	for _, item := range summary.Updated {
		name := item.ChineseName
		if strings.TrimSpace(name) == "" {
			name = item.Name
		}
		if strings.TrimSpace(item.Version) != "" {
			name += " v" + item.Version
		}
		names = append(names, name)
	}
	return strings.Join(names, "、")
}

// SummaryText 为运行记录、日志和机器人回复保留更新、跳过和失败的完整摘要。
func (summary NewScriptHouseUpdateSummary) SummaryText() string {
	parts := make([]string, 0, 3)
	if updated := summary.UpdatedText(); updated != "" {
		parts = append(parts, "已更新："+updated)
	}
	if len(summary.Skipped) > 0 {
		parts = append(parts, "已跳过："+strings.Join(summary.Skipped, "；"))
	}
	if len(summary.Failures) > 0 {
		parts = append(parts, "失败："+strings.Join(summary.Failures, "；"))
	}
	if len(parts) == 0 {
		return "当前没有需要更新的脚本"
	}
	return strings.Join(parts, "；")
}

// parseHTTPRepoSource 将 BGI 配置里的 git 仓库地址转换为 HTTP 下载源。
// 这里只解析 owner/repo 和平台类型，不进行网络请求。
func parseHTTPRepoSource(repoURL string) (httpRepoSource, error) {
	repoURL = strings.TrimSpace(repoURL)
	if repoURL == "" {
		repoURL = defaultScriptRepoURL
	}

	parsed, err := url.Parse(repoURL)
	if err != nil {
		return httpRepoSource{}, fmt.Errorf("仓库地址格式错误: %w", err)
	}

	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 2 {
		return httpRepoSource{}, fmt.Errorf("仓库地址缺少 owner/repo: %s", repoURL)
	}

	owner := parts[0]
	repo := strings.TrimSuffix(parts[1], ".git")
	source := httpRepoSource{
		Owner:   owner,
		Repo:    repo,
		Branch:  "main",
		RepoURL: repoURL,
	}

	switch strings.ToLower(parsed.Host) {
	case "github.com", "www.github.com":
		source.Kind = repoProviderGitHub
		source.ContentsAPIURL = fmt.Sprintf("https://api.github.com/repos/%s/%s/contents", owner, repo)
	case "gitcode.com", "www.gitcode.com":
		source.Kind = repoProviderGitCode
		source.ContentsAPIURL = fmt.Sprintf("https://gitcode.com/api/v5/repos/%s/%s/contents", owner, repo)
	case "cnb.cool", "www.cnb.cool":
		source.Kind = repoProviderCNB
		source.ContentsAPIURL = fmt.Sprintf("https://cnb.cool/%s/%s/-/git/contents", owner, repo)
	default:
		return httpRepoSource{}, fmt.Errorf("暂不支持的脚本仓库: %s", parsed.Host)
	}

	return source, nil
}

// currentHTTPRepoSource 优先使用 BetterGI 配置中的脚本仓库地址。
// 旧配置字段为空时使用默认 CNB 源，保持与 BgiConfg.go 的默认行为一致。
func currentHTTPRepoSource() (httpRepoSource, error) {
	repoURL := config.BgiCfg.RepoUrl
	if repoURL == "" {
		repoURL = config.Cfg.RepoUrl
	}
	if repoURL == "" {
		repoURL = defaultScriptRepoURL
	}
	return parseHTTPRepoSource(repoURL)
}

// displayName 返回前端展示用的平台名。
func (s httpRepoSource) displayName() string {
	switch s.Kind {
	case repoProviderGitHub:
		return "GitHub"
	case repoProviderGitCode:
		return "GitCode"
	case repoProviderCNB:
		return "CNB"
	default:
		return "未知仓库"
	}
}

// newHTTPClient 创建当前下载源使用的 HTTP 客户端，测试中注入的客户端保持原样。
// GitHub 在国内网络下复用 TG 通知代理，其他仓库继续沿用默认网络设置。
func (s httpRepoSource) newHTTPClient(timeout time.Duration) *http.Client {
	if s.Client != nil {
		return s.Client
	}
	client := &http.Client{Timeout: timeout}
	proxyAddress := strings.TrimSpace(config.Cfg.Notice.TGNotice.Proxy)
	if s.Kind != repoProviderGitHub || proxyAddress == "" {
		return client
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	proxyURL, err := url.Parse(proxyAddress)
	if err != nil || proxyURL.Hostname() == "" {
		// 代理配置错误时让请求明确失败，避免用户以为请求已经经过代理。
		proxyErr := errors.New("TG 代理地址格式错误，请填写带协议的完整地址")
		transport.Proxy = func(*http.Request) (*url.URL, error) {
			return nil, proxyErr
		}
	} else {
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	client.Transport = transport
	return client
}

// client 返回普通目录和文件请求使用的 HTTP 客户端。
func (s httpRepoSource) client() *http.Client {
	return s.newHTTPClient(newScriptHouseHTTPTimeout)
}

// archiveClient 返回整仓压缩包下载专用客户端。
// 压缩包通常比 repo.json 和目录清单大很多，单独放宽总超时，避免慢速网络读取响应体时被提前取消。
func (s httpRepoSource) archiveClient() *http.Client {
	return s.newHTTPClient(newScriptHouseArchiveHTTPTimeout)
}

// withBranch 复制一份下载源并切换分支，用于 main/release 回退尝试。
func (s httpRepoSource) withBranch(branch string) httpRepoSource {
	next := s
	next.Branch = branch
	return next
}

// contentsURL 返回目录或文件的 contents API 地址。
func (s httpRepoSource) contentsURL(repoPath string) string {
	base := strings.TrimRight(s.ContentsAPIURL, "/")
	return fmt.Sprintf("%s/%s?ref=%s", base, escapeRepoPath(repoPath), url.QueryEscape(s.Branch))
}

// rawFileURL 返回直接读取文件内容的地址。
// GitCode 的 raw 链接依赖 blob sha，因此这里走 contents API 再解 base64。
func (s httpRepoSource) rawFileURL(repoPath string) string {
	escapedPath := escapeRepoPath(repoPath)
	switch s.Kind {
	case repoProviderGitHub:
		return fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/%s", s.Owner, s.Repo, url.PathEscape(s.Branch), escapedPath)
	case repoProviderGitCode:
		return fmt.Sprintf("https://gitcode.com/api/v5/repos/%s/%s/contents/%s?ref=%s", s.Owner, s.Repo, escapedPath, url.QueryEscape(s.Branch))
	case repoProviderCNB:
		return fmt.Sprintf("https://cnb.cool/%s/%s/-/git/raw/%s/%s", s.Owner, s.Repo, url.PathEscape(s.Branch), escapedPath)
	default:
		return ""
	}
}

func providerKindFromURL(rawURL string) repoProviderKind {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "github.com", "www.github.com", "codeload.github.com":
		return repoProviderGitHub
	case "gitcode.com", "www.gitcode.com":
		return repoProviderGitCode
	case "cnb.cool", "www.cnb.cool":
		return repoProviderCNB
	default:
		return ""
	}
}

func (s httpRepoSource) platformArchiveURL() string {
	switch s.Kind {
	case repoProviderGitHub:
		return fmt.Sprintf("https://github.com/%s/%s/archive/refs/heads/%s.zip", s.Owner, s.Repo, url.PathEscape(s.Branch))
	case repoProviderCNB:
		return fmt.Sprintf("https://cnb.cool/%s/%s/-/git/archive/%s.zip", s.Owner, s.Repo, url.PathEscape(s.Branch))
	default:
		return ""
	}
}

// archiveURL 返回本次更新使用的仓库压缩包地址。
// repo.json 的 url 可能指向上游 GitHub；当它和用户配置的仓库平台不一致时，优先使用当前配置源自己的 zip。
func (s httpRepoSource) archiveURL(repoData RepoData) string {
	repoArchiveURL := strings.TrimSpace(repoData.URL)
	platformArchiveURL := s.platformArchiveURL()
	if repoArchiveURL == "" {
		return platformArchiveURL
	}
	if platformArchiveURL != "" {
		repoArchiveKind := providerKindFromURL(repoArchiveURL)
		if repoArchiveKind != "" && repoArchiveKind != s.Kind {
			return platformArchiveURL
		}
	}
	return repoArchiveURL
}

func (s httpRepoSource) archiveCachePaths(archiveURL string) (cacheDir, archivePath, metaPath string) {
	// 新脚本屋只保留一个仓库压缩包缓存位。
	// 远程 repo.json.time 变化或仓库源变化时，下一次下载会直接覆盖 repo.zip 和 meta.json。
	cacheDir = filepath.Join("cache", "newScriptHouse")
	return cacheDir, filepath.Join(cacheDir, "repo.zip"), filepath.Join(cacheDir, "meta.json")
}

// cachedArchiveIsFresh 判断本地 zip 是否能复用。
// 只有 repo.json.time、仓库地址、分支和压缩包地址都一致时才命中缓存。
func (s httpRepoSource) cachedArchiveIsFresh(repoData RepoData, archiveURL, archivePath, metaPath string) bool {
	ok, _ := s.archiveCacheFreshStatus(repoData, archiveURL, archivePath, metaPath)
	return ok
}

func (s httpRepoSource) archiveCacheFreshStatus(repoData RepoData, archiveURL, archivePath, metaPath string) (bool, string) {
	repoTime := strings.TrimSpace(repoData.Time)
	if repoTime == "" {
		return false, "repo.json time 为空"
	}
	info, err := os.Stat(archivePath)
	if err != nil || info.IsDir() || info.Size() == 0 {
		if err != nil {
			return false, fmt.Sprintf("缓存压缩包不可用: %v", err)
		}
		if info.IsDir() {
			return false, "缓存路径是目录"
		}
		return false, "缓存压缩包为空"
	}
	body, err := os.ReadFile(metaPath)
	if err != nil {
		return false, fmt.Sprintf("缓存元数据不可读: %v", err)
	}
	var meta newScriptHouseArchiveCacheMeta
	if err := json.Unmarshal(body, &meta); err != nil {
		return false, fmt.Sprintf("缓存元数据解析失败: %v", err)
	}
	if meta.RepoTime != repoTime {
		return false, fmt.Sprintf("repo time 变化: cache=%s remote=%s", meta.RepoTime, repoTime)
	}
	if meta.RepoURL != s.RepoURL {
		return false, fmt.Sprintf("仓库地址变化: cache=%s remote=%s", meta.RepoURL, s.RepoURL)
	}
	if meta.Branch != s.Branch {
		return false, fmt.Sprintf("分支变化: cache=%s remote=%s", meta.Branch, s.Branch)
	}
	if meta.ArchiveURL != archiveURL {
		return false, fmt.Sprintf("压缩包地址变化: cache=%s remote=%s", meta.ArchiveURL, archiveURL)
	}
	return true, fmt.Sprintf("命中缓存 repoTime=%s downloadedAt=%s size=%d", repoTime, meta.DownloadedAt, info.Size())
}

func (s httpRepoSource) writeArchiveCacheMeta(repoData RepoData, archiveURL, metaPath string) error {
	meta := newScriptHouseArchiveCacheMeta{
		RepoURL:      s.RepoURL,
		Branch:       s.Branch,
		ArchiveURL:   archiveURL,
		RepoTime:     strings.TrimSpace(repoData.Time),
		DownloadedAt: time.Now().Format("20060102150405"),
	}
	body, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(metaPath, body, 0o644)
}

// escapeRepoPath 对仓库路径逐段转义，避免中文脚本名、空格或特殊字符破坏 URL。
func escapeRepoPath(repoPath string) string {
	parts := strings.Split(strings.Trim(repoPath, "/"), "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

// downloadDirectory 将远程目录完整下载到本地目录。
// repo.json 只记录脚本目录元信息，没有文件清单，所以必须递归请求目录 API。
func (s httpRepoSource) downloadDirectory(remotePath, dstRoot string) error {
	return s.downloadDirectoryInto(remotePath, remotePath, dstRoot)
}

// downloadDirectoryInto 递归下载 currentRemotePath，并按 rootRemotePath 计算相对路径。
func (s httpRepoSource) downloadDirectoryInto(rootRemotePath, currentRemotePath, dstRoot string) error {
	entries, err := s.listDirectory(currentRemotePath)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		entryPath := entry.Path
		if entryPath == "" {
			entryPath = path.Join(currentRemotePath, entry.Name)
		}

		relPath, err := relativeRepoPath(rootRemotePath, entryPath)
		if err != nil || relPath == "." {
			return fmt.Errorf("远程路径异常: %s", entryPath)
		}

		localPath := filepath.Join(dstRoot, filepath.FromSlash(relPath))
		switch normalizeRemoteEntryType(entry.Type) {
		case "dir":
			if err := os.MkdirAll(localPath, 0o755); err != nil {
				return err
			}
			if err := s.downloadDirectoryInto(rootRemotePath, entryPath, dstRoot); err != nil {
				return err
			}
		case "file":
			data, err := s.downloadFile(entry)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(localPath), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(localPath, data, 0o644); err != nil {
				return err
			}
		}
	}

	return nil
}

// relativeRepoPath 计算远程条目相对脚本根目录的路径，并防止写出目标目录。
func relativeRepoPath(rootRemotePath, entryPath string) (string, error) {
	root := strings.Trim(path.Clean(rootRemotePath), "/")
	entry := strings.Trim(path.Clean(entryPath), "/")
	if entry == root {
		return ".", nil
	}
	prefix := root + "/"
	if !strings.HasPrefix(entry, prefix) {
		return "", fmt.Errorf("entry %s is outside %s", entryPath, rootRemotePath)
	}
	return strings.TrimPrefix(entry, prefix), nil
}

// listDirectory 读取远程目录清单，并统一解析三种平台的返回结构。
func (s httpRepoSource) listDirectory(remotePath string) ([]remoteRepoEntry, error) {
	body, err := s.getJSONBytes(s.contentsURL(remotePath))
	if err != nil {
		return nil, err
	}
	return parseRemoteEntries(body)
}

// downloadFile 下载单个文件。优先使用平台返回的 download_url，
// 缺失时回退到当前平台可推导的 raw/contents 地址。
func (s httpRepoSource) downloadFile(entry remoteRepoEntry) ([]byte, error) {
	fileURL := entry.DownloadURL
	if fileURL == "" {
		fileURL = entry.Links["self"]
	}
	if fileURL == "" {
		fileURL = s.rawFileURL(entry.Path)
	}
	if fileURL == "" {
		return nil, fmt.Errorf("文件缺少下载地址: %s", entry.Path)
	}

	body, err := s.getBytes(fileURL)
	if err != nil {
		return nil, err
	}
	if decoded, ok, err := decodeRemoteFileContent(body); ok || err != nil {
		return decoded, err
	}
	return body, nil
}

// getBytes 执行普通 HTTP GET，并把非 2xx 状态转换为可读错误。
func (s httpRepoSource) getBytes(requestURL string) ([]byte, error) {
	return s.getBytesWithAccept(requestURL, "application/json,text/plain,*/*")
}

// getJSONBytes 专门用于 contents API。
// CNB 的目录接口对 Accept 头比较敏感，混合 Accept 会返回 HTML 页面。
func (s httpRepoSource) getJSONBytes(requestURL string) ([]byte, error) {
	return s.getBytesWithAccept(requestURL, "application/json")
}

func (s httpRepoSource) getBytesWithAccept(requestURL, accept string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "auto-bgi-new-script-house")
	req.Header.Set("Accept", accept)

	resp, err := s.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("请求失败 %d: %s", resp.StatusCode, requestURL)
	}
	return body, nil
}

// parseRemoteEntries 兼容 GitHub/GitCode 的数组格式和 CNB 的 tree.entries 格式。
func parseRemoteEntries(body []byte) ([]remoteRepoEntry, error) {
	var entries []remoteRepoEntry
	if err := json.Unmarshal(body, &entries); err == nil && entries != nil {
		return entries, nil
	}

	var tree struct {
		Entries []remoteRepoEntry `json:"entries"`
	}
	if err := json.Unmarshal(body, &tree); err != nil {
		return nil, fmt.Errorf("解析目录清单失败: %w", err)
	}
	if tree.Entries == nil {
		return nil, errors.New("目录清单为空")
	}
	return tree.Entries, nil
}

// normalizeRemoteEntryType 将不同平台的文件/目录类型名称归一化。
func normalizeRemoteEntryType(entryType string) string {
	switch strings.ToLower(entryType) {
	case "dir", "tree", "directory":
		return "dir"
	case "file", "blob":
		return "file"
	default:
		return ""
	}
}

// decodeRemoteFileContent 尝试解析 contents API 返回的 base64 文件内容。
// 如果 body 不是 contents 文件对象，返回 ok=false，调用方继续按 raw 字节处理。
func decodeRemoteFileContent(body []byte) ([]byte, bool, error) {
	var file remoteFileContent
	if err := json.Unmarshal(body, &file); err != nil || file.Content == "" {
		return nil, false, nil
	}
	if strings.ToLower(file.Encoding) != "base64" {
		return nil, true, fmt.Errorf("不支持的文件编码: %s", file.Encoding)
	}
	compact := strings.NewReplacer("\n", "", "\r", "", " ", "").Replace(file.Content)
	decoded, err := base64.StdEncoding.DecodeString(compact)
	if err != nil {
		return nil, true, err
	}
	return decoded, true, nil
}

// downloadArchive 下载整仓压缩包到临时文件。
// 这样每个脚本更新只需要一次大文件请求，不会对图片等资源逐个打 raw 请求。
func (s httpRepoSource) downloadArchive(repoData RepoData) (string, error) {
	newScriptHouseArchiveDownloadMu.Lock()
	defer newScriptHouseArchiveDownloadMu.Unlock()

	archiveURL := s.archiveURL(repoData)
	if archiveURL == "" {
		err := errors.New("当前仓库没有可用的压缩包下载地址")
		newScriptHouseErrorf("压缩包地址为空 repo=%s branch=%s repoTime=%s", s.RepoURL, s.Branch, repoData.Time)
		return "", err
	}
	if repoArchiveURL := strings.TrimSpace(repoData.URL); repoArchiveURL != "" && repoArchiveURL != archiveURL {
		newScriptHouseInfof("repo.json 压缩包地址与当前仓库源不一致，已改用当前源 repoJSONURL=%s selectedURL=%s source=%s",
			repoArchiveURL, archiveURL, s.displayName())
	}

	cacheDir, archivePath, metaPath := s.archiveCachePaths(archiveURL)
	newScriptHouseInfof("准备获取仓库压缩包 repo=%s source=%s branch=%s repoTime=%s archiveURL=%s cache=%s",
		s.RepoURL, s.displayName(), s.Branch, repoData.Time, archiveURL, archivePath)
	if ok, reason := s.archiveCacheFreshStatus(repoData, archiveURL, archivePath, metaPath); ok {
		newScriptHouseInfof("复用本地压缩包缓存: %s path=%s", reason, archivePath)
		return archivePath, nil
	} else {
		newScriptHouseInfof("本地压缩包缓存未命中: %s", reason)
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		newScriptHouseErrorf("创建压缩包缓存目录失败 dir=%s err=%v", cacheDir, err)
		return "", err
	}

	tmpFile, err := os.CreateTemp(cacheDir, "repo-*.zip")
	if err != nil {
		newScriptHouseErrorf("创建临时压缩包文件失败 dir=%s err=%v", cacheDir, err)
		return "", err
	}
	tmpPath := tmpFile.Name()

	req, err := http.NewRequest(http.MethodGet, archiveURL, nil)
	if err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		newScriptHouseErrorf("创建压缩包下载请求失败 url=%s err=%v", archiveURL, err)
		return "", err
	}
	req.Header.Set("User-Agent", "auto-bgi-new-script-house")
	req.Header.Set("Accept", "application/zip,*/*")

	archiveClient := s.archiveClient()
	startAt := time.Now()
	newScriptHouseInfof("开始下载压缩包 url=%s timeout=%s", archiveURL, archiveClient.Timeout)
	resp, err := archiveClient.Do(req)
	if err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		newScriptHouseErrorf("请求压缩包失败 url=%s timeout=%s err=%v", archiveURL, archiveClient.Timeout, err)
		return "", err
	}
	defer resp.Body.Close()
	newScriptHouseInfof("压缩包响应 status=%d contentLength=%d url=%s", resp.StatusCode, resp.ContentLength, archiveURL)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		err := fmt.Errorf("下载仓库压缩包失败 %d: %s", resp.StatusCode, archiveURL)
		newScriptHouseErrorf("下载压缩包失败 status=%d url=%s", resp.StatusCode, archiveURL)
		return "", err
	}
	written, err := io.Copy(tmpFile, resp.Body)
	if err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		newScriptHouseErrorf("写入临时压缩包失败 tmp=%s written=%d timeout=%s duration=%s err=%v",
			tmpPath, written, archiveClient.Timeout, time.Since(startAt).Round(time.Millisecond), err)
		return "", err
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		newScriptHouseErrorf("关闭临时压缩包失败 tmp=%s err=%v", tmpPath, err)
		return "", err
	}
	newScriptHouseInfof("压缩包下载完成 bytes=%d duration=%s tmp=%s", written, time.Since(startAt).Round(time.Millisecond), tmpPath)

	// Windows 下不能直接覆盖已存在文件，先删除旧缓存再原子替换为新包。
	if err := os.Remove(archivePath); err != nil && !os.IsNotExist(err) {
		_ = os.Remove(tmpPath)
		newScriptHouseErrorf("删除旧压缩包缓存失败 path=%s err=%v", archivePath, err)
		return "", err
	}
	if err := os.Rename(tmpPath, archivePath); err != nil {
		_ = os.Remove(tmpPath)
		newScriptHouseErrorf("替换压缩包缓存失败 tmp=%s dst=%s err=%v", tmpPath, archivePath, err)
		return "", err
	}
	if err := s.writeArchiveCacheMeta(repoData, archiveURL, metaPath); err != nil {
		newScriptHouseErrorf("写入压缩包缓存元数据失败 path=%s err=%v", metaPath, err)
		return "", err
	}
	newScriptHouseInfof("压缩包缓存已更新 path=%s meta=%s repoTime=%s", archivePath, metaPath, repoData.Time)
	return archivePath, nil
}

func DownloadHTTPPathingDirectory(scriptPath, dstRoot string) error {
	cleanScriptPath, err := cleanArchiveRelativePath(scriptPath)
	if err != nil {
		return err
	}

	newScriptHouseInfof("开始下载远程路线 pathing=%s dst=%s", cleanScriptPath, dstRoot)
	repoData, source, err := loadRemoteRepoData()
	if err != nil {
		newScriptHouseErrorf("下载远程路线失败: 读取 repo.json 失败 pathing=%s err=%v", cleanScriptPath, err)
		return err
	}
	archivePath, err := source.downloadArchive(repoData)
	if err != nil {
		newScriptHouseErrorf("下载远程路线失败: 获取压缩包失败 pathing=%s err=%v", cleanScriptPath, err)
		return err
	}
	if err := extractPathingDirectoryFromArchive(archivePath, cleanScriptPath, dstRoot); err != nil {
		newScriptHouseErrorf("下载远程路线失败: 解压路线失败 pathing=%s archive=%s err=%v", cleanScriptPath, archivePath, err)
		return err
	}
	newScriptHouseInfof("远程路线下载完成 pathing=%s dst=%s", cleanScriptPath, dstRoot)
	return nil
}

type HTTPPathingArchive struct {
	ArchivePath string
}

// OpenCachedHTTPPathingArchive 直接复用最近一次完整压缩包，不额外检查远程元数据。
// 交互式批量操作借此避免等待并发执行的长时间缓存刷新。
func OpenCachedHTTPPathingArchive() (HTTPPathingArchive, error) {
	archivePath := filepath.Join("cache", "newScriptHouse", "repo.zip")
	info, err := os.Stat(archivePath)
	if err != nil {
		return HTTPPathingArchive{}, err
	}
	if info.IsDir() || info.Size() == 0 {
		return HTTPPathingArchive{}, fmt.Errorf("本地路线缓存不可用: %s", archivePath)
	}

	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return HTTPPathingArchive{}, fmt.Errorf("本地路线缓存损坏: %w", err)
	}
	if err := reader.Close(); err != nil {
		return HTTPPathingArchive{}, fmt.Errorf("关闭本地路线缓存失败: %w", err)
	}
	newScriptHouseInfof("交互操作复用本地路线缓存 path=%s size=%d", archivePath, info.Size())
	return HTTPPathingArchive{ArchivePath: archivePath}, nil
}

func OpenHTTPPathingArchive() (HTTPPathingArchive, error) {
	repoData, source, err := loadRemoteRepoData()
	if err != nil {
		newScriptHouseErrorf("打开远程路线缓存失败: 读取 repo.json 失败 err=%v", err)
		return HTTPPathingArchive{}, err
	}
	archivePath, err := source.downloadArchive(repoData)
	if err != nil {
		newScriptHouseErrorf("打开远程路线缓存失败: 获取压缩包失败 err=%v", err)
		return HTTPPathingArchive{}, err
	}
	return HTTPPathingArchive{ArchivePath: archivePath}, nil
}

func (a HTTPPathingArchive) ListDirectories() ([]PathingDirectory, error) {
	return listPathingDirectoriesFromArchive(a.ArchivePath)
}

func (a HTTPPathingArchive) ListFiles(scriptPath string) ([]string, error) {
	cleanScriptPath, err := cleanArchiveRelativePath(scriptPath)
	if err != nil {
		return nil, err
	}
	return listPathingFilesFromArchive(a.ArchivePath, cleanScriptPath)
}

func (a HTTPPathingArchive) ExtractFiles(scriptPath string, files []string, dstRoot string) error {
	cleanScriptPath, err := cleanArchiveRelativePath(scriptPath)
	if err != nil {
		return err
	}
	cleanFiles, err := cleanRequestedPathingFiles(files)
	if err != nil {
		return err
	}
	return extractPathingFilesFromArchive(a.ArchivePath, cleanScriptPath, cleanFiles, dstRoot)
}

func openPreferredHTTPPathingArchive() (HTTPPathingArchive, error) {
	if archive, err := OpenCachedHTTPPathingArchive(); err == nil {
		return archive, nil
	}
	return OpenHTTPPathingArchive()
}

// ListAllHTTPPathingFiles 从脚本屋缓存或当前配置的远程仓库压缩包枚举全部 pathing JSON 路线。
func ListAllHTTPPathingFiles() ([]string, error) {
	archive, err := openPreferredHTTPPathingArchive()
	if err != nil {
		return nil, err
	}
	reader, err := zip.OpenReader(archive.ArchivePath)
	if err != nil {
		return nil, fmt.Errorf("打开仓库压缩包失败: %w", err)
	}
	defer reader.Close()

	const prefix = "repo/pathing/"
	files := make([]string, 0, 512)
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}
		innerPath, ok := stripArchiveRoot(file.Name)
		if !ok || !strings.HasPrefix(innerPath, prefix) {
			continue
		}
		relPath := strings.TrimPrefix(innerPath, prefix)
		cleanRelPath, cleanErr := cleanArchiveRelativePath(relPath)
		if cleanErr != nil || !strings.EqualFold(path.Ext(cleanRelPath), ".json") {
			continue
		}
		files = append(files, cleanRelPath)
	}
	sort.Strings(files)
	return files, nil
}

// InstallHTTPPathingFile 从脚本屋缓存或远程仓库压缩包提取单条路线到 BetterGI/User/AutoPathing。
func InstallHTTPPathingFile(relPath, dstRoot string) error {
	cleanRelPath, err := cleanArchiveRelativePath(relPath)
	if err != nil {
		return err
	}
	archive, err := openPreferredHTTPPathingArchive()
	if err != nil {
		return err
	}
	dirPart := path.Dir(cleanRelPath)
	filePart := path.Base(cleanRelPath)
	if dirPart == "." || dirPart == "" {
		return fmt.Errorf("路线路径缺少分类目录: %s", cleanRelPath)
	}
	targetDir := filepath.Join(dstRoot, filepath.FromSlash(dirPart))
	return extractPathingFilesFromArchive(archive.ArchivePath, dirPart, []string{filePart}, targetDir)
}

func ListHTTPPathingFiles(scriptPath string) ([]string, error) {
	cleanScriptPath, err := cleanArchiveRelativePath(scriptPath)
	if err != nil {
		return nil, err
	}

	newScriptHouseInfof("开始读取远程路线文件列表 pathing=%s", cleanScriptPath)
	repoData, source, err := loadRemoteRepoData()
	if err != nil {
		newScriptHouseErrorf("读取远程路线文件列表失败: 读取 repo.json 失败 pathing=%s err=%v", cleanScriptPath, err)
		return nil, err
	}
	archivePath, err := source.downloadArchive(repoData)
	if err != nil {
		newScriptHouseErrorf("读取远程路线文件列表失败: 获取压缩包失败 pathing=%s err=%v", cleanScriptPath, err)
		return nil, err
	}
	files, err := listPathingFilesFromArchive(archivePath, cleanScriptPath)
	if err != nil {
		newScriptHouseErrorf("读取远程路线文件列表失败: 扫描压缩包失败 pathing=%s archive=%s err=%v", cleanScriptPath, archivePath, err)
		return nil, err
	}
	newScriptHouseInfof("远程路线文件列表读取完成 pathing=%s files=%d", cleanScriptPath, len(files))
	return files, nil
}

func DownloadHTTPPathingFiles(scriptPath string, files []string, dstRoot string) error {
	cleanScriptPath, err := cleanArchiveRelativePath(scriptPath)
	if err != nil {
		return err
	}
	cleanFiles, err := cleanRequestedPathingFiles(files)
	if err != nil {
		return err
	}

	newScriptHouseInfof("开始获取远程路线文件 pathing=%s files=%d dst=%s", cleanScriptPath, len(cleanFiles), dstRoot)
	repoData, source, err := loadRemoteRepoData()
	if err != nil {
		newScriptHouseErrorf("获取远程路线文件失败: 读取 repo.json 失败 pathing=%s err=%v", cleanScriptPath, err)
		return err
	}
	archivePath, err := source.downloadArchive(repoData)
	if err != nil {
		newScriptHouseErrorf("获取远程路线文件失败: 获取压缩包失败 pathing=%s err=%v", cleanScriptPath, err)
		return err
	}
	if err := extractPathingFilesFromArchive(archivePath, cleanScriptPath, cleanFiles, dstRoot); err != nil {
		newScriptHouseErrorf("获取远程路线文件失败: 解压文件失败 pathing=%s archive=%s err=%v", cleanScriptPath, archivePath, err)
		return err
	}
	newScriptHouseInfof("远程路线文件获取完成 pathing=%s files=%d dst=%s", cleanScriptPath, len(cleanFiles), dstRoot)
	return nil
}

func cleanRequestedPathingFiles(files []string) ([]string, error) {
	seen := make(map[string]struct{}, len(files))
	cleanFiles := make([]string, 0, len(files))
	for _, file := range files {
		cleanFile, err := cleanArchiveRelativePath(file)
		if err != nil {
			return nil, fmt.Errorf("路线文件路径不合法 %q: %w", file, err)
		}
		if _, ok := seen[cleanFile]; ok {
			continue
		}
		seen[cleanFile] = struct{}{}
		cleanFiles = append(cleanFiles, cleanFile)
	}
	if len(cleanFiles) == 0 {
		return nil, fmt.Errorf("路线文件不能为空")
	}
	sort.Strings(cleanFiles)
	return cleanFiles, nil
}

func listPathingFilesFromArchive(archivePath, scriptPath string) ([]string, error) {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, fmt.Errorf("打开仓库压缩包失败: %w", err)
	}
	defer reader.Close()

	prefix := path.Join("repo", "pathing", scriptPath) + "/"
	foundDir := false
	files := make([]string, 0)
	for _, file := range reader.File {
		innerPath, ok := stripArchiveRoot(file.Name)
		if !ok || !strings.HasPrefix(innerPath, prefix) {
			continue
		}
		foundDir = true
		if file.FileInfo().IsDir() {
			continue
		}

		relPath := strings.TrimPrefix(innerPath, prefix)
		cleanRelPath, err := cleanArchiveRelativePath(relPath)
		if err != nil {
			return nil, fmt.Errorf("压缩包路线文件路径不合法 %q: %w", relPath, err)
		}
		// MCP 自动采集只需要可加入采集管理的路线 JSON，资源文件不参与数量匹配。
		if strings.EqualFold(path.Ext(cleanRelPath), ".json") {
			files = append(files, cleanRelPath)
		}
	}
	if !foundDir {
		return nil, fmt.Errorf("压缩包中未找到路线目录: %s", scriptPath)
	}
	sort.Strings(files)
	return files, nil
}

func extractPathingFilesFromArchive(archivePath, scriptPath string, files []string, dstRoot string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("打开仓库压缩包失败: %w", err)
	}
	defer reader.Close()

	requested := make(map[string]bool, len(files))
	for _, file := range files {
		requested[file] = false
	}
	prefix := path.Join("repo", "pathing", scriptPath) + "/"
	var extractedBytes int64
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}
		innerPath, ok := stripArchiveRoot(file.Name)
		if !ok || !strings.HasPrefix(innerPath, prefix) {
			continue
		}

		relPath := strings.TrimPrefix(innerPath, prefix)
		cleanRelPath, err := cleanArchiveRelativePath(relPath)
		if err != nil {
			return fmt.Errorf("压缩包路线文件路径不合法 %q: %w", relPath, err)
		}
		if _, ok := requested[cleanRelPath]; !ok {
			continue
		}

		// 只按请求清单写入文件，并复用 safeLocalJoin 防止 zip 条目越界覆盖本地文件。
		dstPath, err := safeLocalJoin(dstRoot, filepath.FromSlash(cleanRelPath))
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			return err
		}
		src, err := file.Open()
		if err != nil {
			return err
		}
		dst, err := os.Create(dstPath)
		if err != nil {
			_ = src.Close()
			return err
		}
		written, copyErr := io.Copy(dst, src)
		closeSrcErr := src.Close()
		closeDstErr := dst.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeSrcErr != nil {
			return closeSrcErr
		}
		if closeDstErr != nil {
			return closeDstErr
		}
		extractedBytes += written
		requested[cleanRelPath] = true
	}

	missing := make([]string, 0)
	for file, found := range requested {
		if !found {
			missing = append(missing, file)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return fmt.Errorf("压缩包中缺少路线文件: %s", strings.Join(missing, ", "))
	}
	newScriptHouseInfof("远程路线文件解压完成 pathing=%s files=%d bytes=%d dst=%s", scriptPath, len(files), extractedBytes, dstRoot)
	return nil
}

func ListHTTPPathingDirectories() ([]PathingDirectory, error) {
	newScriptHouseInfof("开始读取远程路线目录列表")
	repoData, source, err := loadRemoteRepoData()
	if err != nil {
		newScriptHouseErrorf("读取远程路线目录列表失败: 读取 repo.json 失败 err=%v", err)
		return nil, err
	}
	archivePath, err := source.downloadArchive(repoData)
	if err != nil {
		newScriptHouseErrorf("读取远程路线目录列表失败: 获取压缩包失败 err=%v", err)
		return nil, err
	}
	directories, err := listPathingDirectoriesFromArchive(archivePath)
	if err != nil {
		newScriptHouseErrorf("读取远程路线目录列表失败: 扫描压缩包失败 archive=%s err=%v", archivePath, err)
		return nil, err
	}
	newScriptHouseInfof("远程路线目录列表读取完成 count=%d archive=%s", len(directories), archivePath)
	return directories, nil
}

func listPathingDirectoriesFromArchive(archivePath string) ([]PathingDirectory, error) {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, fmt.Errorf("打开仓库压缩包失败: %w", err)
	}
	defer reader.Close()

	root := &pathingDirectoryNode{children: make(map[string]*pathingDirectoryNode)}
	prefix := "repo/pathing/"
	found := false
	for _, file := range reader.File {
		innerPath, ok := stripArchiveRoot(file.Name)
		if !ok || !strings.HasPrefix(innerPath, prefix) {
			continue
		}

		relPath := strings.Trim(strings.TrimPrefix(innerPath, prefix), "/")
		if relPath == "" {
			continue
		}
		if !file.FileInfo().IsDir() {
			relPath = path.Dir(relPath)
			if relPath == "." || relPath == "" {
				continue
			}
		}

		insertPathingDirectory(root, strings.Split(relPath, "/"))
		found = true
	}
	if !found {
		return nil, errors.New("压缩包中未找到路线目录")
	}
	return root.toPathingDirectories(), nil
}

type pathingDirectoryNode struct {
	name     string
	children map[string]*pathingDirectoryNode
}

func insertPathingDirectory(root *pathingDirectoryNode, parts []string) {
	current := root
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" || part == "." {
			continue
		}
		if current.children == nil {
			current.children = make(map[string]*pathingDirectoryNode)
		}
		child, ok := current.children[part]
		if !ok {
			child = &pathingDirectoryNode{name: part, children: make(map[string]*pathingDirectoryNode)}
			current.children[part] = child
		}
		current = child
	}
}

func (n *pathingDirectoryNode) toPathingDirectories() []PathingDirectory {
	names := make([]string, 0, len(n.children))
	for name := range n.children {
		names = append(names, name)
	}
	sort.Strings(names)

	result := make([]PathingDirectory, 0, len(names))
	for _, name := range names {
		child := n.children[name]
		result = append(result, PathingDirectory{
			Name:     child.name,
			Children: child.toPathingDirectories(),
		})
	}
	return result
}

func cleanArchiveRelativePath(repoPath string) (string, error) {
	cleanPath := strings.TrimSpace(strings.ReplaceAll(repoPath, "\\", "/"))
	cleanPath = strings.Trim(cleanPath, "/")
	if cleanPath == "" {
		return "", fmt.Errorf("脚本路径不能为空")
	}
	cleanPath = path.Clean(cleanPath)
	if cleanPath == "." || cleanPath == ".." || path.IsAbs(cleanPath) || strings.HasPrefix(cleanPath, "../") {
		return "", fmt.Errorf("脚本路径不合法")
	}
	return cleanPath, nil
}

func extractScriptDirectoryFromArchive(archivePath, scriptName, dstRoot string) error {
	return extractRepoDirectoryFromArchive(archivePath, path.Join("repo", "js", scriptName), "脚本", scriptName, dstRoot)
}

func extractPathingDirectoryFromArchive(archivePath, scriptPath, dstRoot string) error {
	cleanScriptPath, err := cleanArchiveRelativePath(scriptPath)
	if err != nil {
		return err
	}
	return extractRepoDirectoryFromArchive(archivePath, path.Join("repo", "pathing", cleanScriptPath), "路线", cleanScriptPath, dstRoot)
}

// extractRepoDirectoryFromArchive 解压必须存在的仓库目录。
// 脚本目录、路线目录属于强依赖，压缩包里找不到时直接返回错误，避免安装出不完整内容。
func extractRepoDirectoryFromArchive(archivePath, repoPrefix, itemType, itemName, dstRoot string) error {
	_, err := extractRepoDirectoryFromArchiveMaybe(archivePath, repoPrefix, itemType, itemName, dstRoot, true)
	return err
}

// extractOptionalRepoDirectoryFromArchive 解压可选的仓库目录。
// 目前用于 LinneaMining 的 packages 特殊处理：老包或异常包里没有 packages 时不阻断普通安装。
func extractOptionalRepoDirectoryFromArchive(archivePath, repoPrefix, itemType, itemName, dstRoot string) (bool, error) {
	return extractRepoDirectoryFromArchiveMaybe(archivePath, repoPrefix, itemType, itemName, dstRoot, false)
}

// extractRepoDirectoryFromArchiveMaybe 是 zip 目录解压的公共实现。
// required 控制目录缺失时的行为：必须目录报错，可选目录返回 found=false。
func extractRepoDirectoryFromArchiveMaybe(archivePath, repoPrefix, itemType, itemName, dstRoot string, required bool) (bool, error) {
	newScriptHouseInfof("开始解压%s archive=%s name=%s dst=%s", itemType, archivePath, itemName, dstRoot)
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		newScriptHouseErrorf("打开仓库压缩包失败 archive=%s name=%s err=%v", archivePath, itemName, err)
		return false, fmt.Errorf("打开仓库压缩包失败: %w", err)
	}
	defer reader.Close()

	prefix := strings.Trim(path.Clean(repoPrefix), "/") + "/"
	found := false
	fileCount := 0
	dirCount := 0
	var extractedBytes int64
	for _, file := range reader.File {
		// 不同平台 zip 结构不同：GitHub 带仓库根目录，CNB 直接从 repo/ 或 packages/ 开始。
		innerPath, ok := stripArchiveRoot(file.Name)
		if !ok || !strings.HasPrefix(innerPath, prefix) {
			continue
		}

		relPath := strings.TrimPrefix(innerPath, prefix)
		if relPath == "" {
			continue
		}
		dstPath, err := safeLocalJoin(dstRoot, filepath.FromSlash(relPath))
		if err != nil {
			return false, err
		}

		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(dstPath, 0o755); err != nil {
				newScriptHouseErrorf("创建解压目录失败 name=%s path=%s err=%v", itemName, dstPath, err)
				return false, err
			}
			dirCount++
			found = true
			continue
		}

		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			newScriptHouseErrorf("创建解压文件父目录失败 name=%s path=%s err=%v", itemName, filepath.Dir(dstPath), err)
			return false, err
		}
		src, err := file.Open()
		if err != nil {
			newScriptHouseErrorf("打开压缩包条目失败 name=%s entry=%s err=%v", itemName, file.Name, err)
			return false, err
		}
		dst, err := os.Create(dstPath)
		if err != nil {
			_ = src.Close()
			newScriptHouseErrorf("创建解压文件失败 name=%s path=%s err=%v", itemName, dstPath, err)
			return false, err
		}
		written, copyErr := io.Copy(dst, src)
		closeSrcErr := src.Close()
		closeDstErr := dst.Close()
		if copyErr != nil {
			newScriptHouseErrorf("复制压缩包条目失败 name=%s entry=%s dst=%s err=%v", itemName, file.Name, dstPath, copyErr)
			return false, copyErr
		}
		if closeSrcErr != nil {
			newScriptHouseErrorf("关闭压缩包条目失败 name=%s entry=%s err=%v", itemName, file.Name, closeSrcErr)
			return false, closeSrcErr
		}
		if closeDstErr != nil {
			newScriptHouseErrorf("关闭解压文件失败 name=%s dst=%s err=%v", itemName, dstPath, closeDstErr)
			return false, closeDstErr
		}
		fileCount++
		extractedBytes += written
		found = true
	}

	if !found {
		if !required {
			newScriptHouseInfof("压缩包中没有%s目录，跳过 name=%s archive=%s prefix=%s entries=%d", itemType, itemName, archivePath, prefix, len(reader.File))
			return false, nil
		}
		newScriptHouseErrorf("压缩包中未找到%s目录 name=%s archive=%s prefix=%s entries=%d", itemType, itemName, archivePath, prefix, len(reader.File))
		return false, fmt.Errorf("压缩包中未找到%s目录: %s", itemType, itemName)
	}
	newScriptHouseInfof("%s解压完成 name=%s files=%d dirs=%d bytes=%d dst=%s", itemType, itemName, fileCount, dirCount, extractedBytes, dstRoot)
	return true, nil
}

// installScriptScopedPackagesFromArchive 只为 LinneaMining 处理仓库根目录 packages。
// 这个脚本依赖仓库根目录的共享工具；按约定安装时把 packages 放进脚本目录内，
// 最终路径是 User/JsScript/LinneaMining/packages，避免污染 BetterGI 根目录。
func installScriptScopedPackagesFromArchive(scriptName, archivePath, scriptTempDir string) error {
	if scriptName != "LinneaMining" {
		return nil
	}

	targetPath := filepath.Join(scriptTempDir, "packages")
	found, err := extractOptionalRepoDirectoryFromArchive(archivePath, "packages", "脚本共享依赖", scriptName+"/packages", targetPath)
	if err != nil {
		return err
	}
	if !found {
		newScriptHouseWarnf("LinneaMining 需要 packages 共享依赖，但压缩包中未找到 packages 目录 archive=%s", archivePath)
		return nil
	}
	newScriptHouseInfof("LinneaMining 共享依赖已放入脚本目录 packages=%s", targetPath)
	return nil
}

// installHTTPScriptFromArchive 从整仓 zip 中提取目标脚本并安装。
// 这是新脚本屋的核心更新路径，避免对脚本资源文件逐个发起 raw 请求。
func installHTTPScriptFromArchive(scriptName string, remoteIndex Index, archivePath string, keepHistory bool) (string, error) {
	newScriptHouseInfof("开始安装脚本 script=%s remoteVersion=%s keepHistory=%t archive=%s", scriptName, remoteIndex.Version, keepHistory, archivePath)
	tempDir, err := os.MkdirTemp("", "abgi-new-script-house-*")
	if err != nil {
		newScriptHouseErrorf("创建脚本临时目录失败 script=%s err=%v", scriptName, err)
		return "", err
	}
	defer os.RemoveAll(tempDir)
	newScriptHouseInfof("脚本临时目录已创建 script=%s tempDir=%s", scriptName, tempDir)

	if err := extractScriptDirectoryFromArchive(archivePath, scriptName, tempDir); err != nil {
		return "", err
	}
	manifest, err := config.ReadManifest(tempDir)
	if err != nil {
		newScriptHouseErrorf("读取下载脚本 manifest 失败 script=%s tempDir=%s err=%v", scriptName, tempDir, err)
		return "", fmt.Errorf("下载的脚本缺少 manifest.json: %w", err)
	}
	newScriptHouseInfof("下载脚本 manifest 读取成功 script=%s manifestName=%s manifestVersion=%s savedFiles=%d", scriptName, manifest.Name, manifest.Version, len(manifest.SavedFiles))

	// LinneaMining 的 packages 要先合并进临时脚本目录，再跟脚本本体一起覆盖安装。
	// 这样历史备份和最终安装目录里都会保持同一份完整脚本内容。
	if err := installScriptScopedPackagesFromArchive(scriptName, archivePath, tempDir); err != nil {
		return "", err
	}

	newScriptHouseInfof("等待脚本仓库锁 script=%s", scriptName)
	ScriptRepo.RepoLock.Lock()
	defer ScriptRepo.RepoLock.Unlock()
	newScriptHouseInfof("已获取脚本仓库锁 script=%s", scriptName)

	if keepHistory {
		version := remoteIndex.Version
		if version == "" {
			version = manifest.Version
		}
		newScriptHouseInfof("准备备份历史版本 script=%s version=%s", scriptName, version)
		if err := backupDownloadedScriptHistory(scriptName, tempDir, version); err != nil {
			newScriptHouseWarnf("历史版本备份失败 script=%s version=%s err=%v", scriptName, version, err)
		} else {
			newScriptHouseInfof("历史版本备份完成 script=%s version=%s", scriptName, version)
		}
	}

	if err := installDownloadedScript(scriptName, tempDir); err != nil {
		newScriptHouseErrorf("脚本安装失败 script=%s tempDir=%s err=%v", scriptName, tempDir, err)
		return "", err
	}

	newScriptHouseInfof("脚本安装完成 script=%s version=%s", scriptName, manifest.Version)
	return fmt.Sprintf("脚本 %s 已通过压缩包更新", scriptName), nil
}

// backupDownloadedScriptHistory 备份刚解压出的脚本目录。
// zip 方案使用临时目录承载脚本，所以这里必须显式使用脚本名作为历史版本目录名。
func backupDownloadedScriptHistory(scriptName, downloadedDir, version string) error {
	if strings.TrimSpace(version) == "" {
		return nil
	}
	if err := os.MkdirAll("historyVersion", 0o755); err != nil {
		return err
	}
	target := filepath.Join("historyVersion", scriptName+"-version-"+version)
	if err := os.RemoveAll(target); err != nil {
		return err
	}
	if err := copy.Copy(downloadedDir, target); err != nil {
		return err
	}
	cleanupDownloadedScriptHistory(scriptName, 5)
	return nil
}

// cleanupDownloadedScriptHistory 仅保留最近的若干个历史版本目录。
func cleanupDownloadedScriptHistory(scriptName string, keep int) {
	entries, err := os.ReadDir("historyVersion")
	if err != nil {
		return
	}
	type historyEntry struct {
		name    string
		modTime time.Time
	}
	histories := make([]historyEntry, 0)
	prefix := scriptName + "-version-"
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		histories = append(histories, historyEntry{name: entry.Name(), modTime: info.ModTime()})
	}
	sort.Slice(histories, func(i, j int) bool {
		return histories[i].modTime.After(histories[j].modTime)
	})
	for i := keep; i < len(histories); i++ {
		_ = os.RemoveAll(filepath.Join("historyVersion", histories[i].name))
	}
}

// stripArchiveRoot 去掉 zip 自动附带的仓库根目录。
func stripArchiveRoot(zipPath string) (string, bool) {
	cleaned := strings.Trim(strings.ReplaceAll(zipPath, "\\", "/"), "/")
	if cleaned == "" {
		return "", false
	}
	// CNB 的仓库 zip 不带顶层仓库目录，repo/js/... 需要原样保留。
	if strings.HasPrefix(cleaned, "repo/") {
		return cleaned, true
	}
	// 共享依赖 packages 也位于仓库根目录，CNB zip 中同样没有顶层目录。
	if strings.HasPrefix(cleaned, "packages/") {
		return cleaned, true
	}
	parts := strings.SplitN(cleaned, "/", 2)
	if len(parts) != 2 {
		return "", false
	}
	return parts[1], true
}

// safeLocalJoin 防止恶意 zip 条目通过 ../ 写出目标目录。
func safeLocalJoin(root, relPath string) (string, error) {
	dst := filepath.Clean(filepath.Join(root, relPath))
	rootClean := filepath.Clean(root)
	if dst == rootClean {
		return dst, nil
	}
	prefix := rootClean + string(os.PathSeparator)
	if !strings.HasPrefix(dst, prefix) {
		return "", fmt.Errorf("压缩包路径越界: %s", relPath)
	}
	return dst, nil
}

func previewLogText(body []byte, maxLen int) string {
	text := strings.TrimSpace(string(body))
	text = strings.ReplaceAll(text, "\n", " ")
	text = strings.ReplaceAll(text, "\r", " ")
	if len(text) <= maxLen {
		return text
	}
	return text[:maxLen] + "..."
}

// loadRemoteRepoData 读取远程 repo.json，并在 main 失败时尝试 release。
func loadRemoteRepoData() (RepoData, httpRepoSource, error) {
	source, err := currentHTTPRepoSource()
	if err != nil {
		newScriptHouseErrorf("解析当前脚本仓库配置失败 err=%v", err)
		return RepoData{}, httpRepoSource{}, err
	}
	newScriptHouseInfof("开始读取远程 repo.json repo=%s source=%s owner=%s repoName=%s", source.RepoURL, source.displayName(), source.Owner, source.Repo)

	branches := []string{"main", "release"}
	var lastErr error
	for _, branch := range branches {
		candidate := source.withBranch(branch)
		newScriptHouseInfof("尝试读取 repo.json branch=%s url=%s", branch, candidate.rawFileURL("repo.json"))
		body, err := candidate.downloadRepoJSON()
		if err != nil {
			lastErr = err
			newScriptHouseWarnf("读取 repo.json 失败 branch=%s err=%v", branch, err)
			continue
		}
		newScriptHouseInfof("repo.json 下载完成 branch=%s bytes=%d", branch, len(body))

		var repoData RepoData
		if err := json.Unmarshal(body, &repoData); err != nil {
			lastErr = err
			newScriptHouseWarnf("repo.json JSON 解析失败 branch=%s err=%v bodyPrefix=%s", branch, err, previewLogText(body, 180))
			continue
		}
		if len(repoData.Indexes) == 0 {
			lastErr = errors.New("repo.json 中没有 indexes")
			newScriptHouseWarnf("repo.json indexes 为空 branch=%s repoTime=%s", branch, repoData.Time)
			continue
		}
		newScriptHouseInfof("repo.json 读取成功 branch=%s repoTime=%s archiveURL=%s indexes=%d jsScripts=%d",
			branch, repoData.Time, repoData.URL, len(repoData.Indexes), len(repoDataJSIndex(repoData)))
		return repoData, candidate, nil
	}

	err = fmt.Errorf("读取远程 repo.json 失败: %w", lastErr)
	newScriptHouseErrorf("读取远程 repo.json 全部分支失败 repo=%s err=%v", source.RepoURL, err)
	return RepoData{}, httpRepoSource{}, err
}

// downloadRepoJSON 读取远程 repo.json。GitCode 会返回 base64 JSON，需要额外解码。
func (s httpRepoSource) downloadRepoJSON() ([]byte, error) {
	body, err := s.getBytes(s.rawFileURL("repo.json"))
	if err != nil {
		return nil, err
	}
	if decoded, ok, err := decodeRemoteFileContent(body); ok || err != nil {
		return decoded, err
	}
	return body, nil
}

// repoDataJSIndex 从 repo.json 中抽出 js 分类，按脚本目录名建立索引。
func repoDataJSIndex(repoData RepoData) map[string]Index {
	result := make(map[string]Index)
	for _, idx := range repoData.Indexes {
		if idx.Name != "js" {
			continue
		}
		for _, child := range idx.Children {
			result[child.Name] = child
		}
		break
	}
	return result
}

// installDownloadedScript 将已经下载并校验过的脚本目录安装到 User/JsScript。
// 安装前会按新 manifest 的 saved_files 备份本地用户数据，覆盖后再还原。
func installDownloadedScript(scriptName, downloadedDir string) error {
	manifest, err := config.ReadManifest(downloadedDir)
	if err != nil {
		newScriptHouseErrorf("安装前读取 manifest 失败 script=%s downloadedDir=%s err=%v", scriptName, downloadedDir, err)
		return fmt.Errorf("读取新脚本 manifest 失败: %w", err)
	}

	targetPath, err := bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "JsScript", scriptName)
	if err != nil {
		return fmt.Errorf("解析本地脚本目录失败: %w", err)
	}
	backupRoot := filepath.Join("backups", "newScriptHouse", scriptName)
	newScriptHouseInfof("准备覆盖本地脚本 script=%s target=%s downloadedDir=%s savedFiles=%d", scriptName, targetPath, downloadedDir, len(manifest.SavedFiles))

	if err := os.RemoveAll(backupRoot); err != nil {
		newScriptHouseErrorf("清理旧备份失败 script=%s backupRoot=%s err=%v", scriptName, backupRoot, err)
		return fmt.Errorf("清理旧备份失败: %w", err)
	}

	backupCount := 0
	for _, pattern := range manifest.SavedFiles {
		matches, err := filepath.Glob(filepath.Join(targetPath, pattern))
		if err != nil {
			newScriptHouseWarnf("路径匹配失败 script=%s pattern=%s err=%v", scriptName, pattern, err)
			continue
		}
		newScriptHouseInfof("用户文件备份匹配 script=%s pattern=%s matches=%d", scriptName, pattern, len(matches))
		for _, match := range matches {
			relPath, err := filepath.Rel(targetPath, match)
			if err != nil || strings.HasPrefix(relPath, "..") {
				newScriptHouseWarnf("跳过异常备份路径 script=%s match=%s rel=%s err=%v", scriptName, match, relPath, err)
				continue
			}
			dstPath := filepath.Join(backupRoot, relPath)
			if err := copy.Copy(match, dstPath); err != nil {
				newScriptHouseWarnf("用户文件备份失败 script=%s src=%s dst=%s err=%v", scriptName, match, dstPath, err)
			} else {
				backupCount++
			}
		}
	}
	newScriptHouseInfof("用户文件备份阶段完成 script=%s backupCount=%d backupRoot=%s", scriptName, backupCount, backupRoot)

	if err := os.RemoveAll(targetPath); err != nil {
		newScriptHouseErrorf("删除旧脚本失败 script=%s target=%s err=%v", scriptName, targetPath, err)
		return fmt.Errorf("删除旧脚本失败: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		newScriptHouseErrorf("创建脚本父目录失败 script=%s parent=%s err=%v", scriptName, filepath.Dir(targetPath), err)
		return err
	}
	if err := copy.Copy(downloadedDir, targetPath); err != nil {
		newScriptHouseErrorf("复制新脚本失败 script=%s src=%s dst=%s err=%v", scriptName, downloadedDir, targetPath, err)
		return fmt.Errorf("复制新脚本失败: %w", err)
	}
	newScriptHouseInfof("新脚本复制完成 script=%s target=%s", scriptName, targetPath)

	restoreCount := 0
	for _, pattern := range manifest.SavedFiles {
		matches, err := filepath.Glob(filepath.Join(backupRoot, pattern))
		if err != nil {
			newScriptHouseWarnf("还原匹配失败 script=%s pattern=%s err=%v", scriptName, pattern, err)
			continue
		}
		newScriptHouseInfof("用户文件还原匹配 script=%s pattern=%s matches=%d", scriptName, pattern, len(matches))
		for _, backupItem := range matches {
			relPath, err := filepath.Rel(backupRoot, backupItem)
			if err != nil || strings.HasPrefix(relPath, "..") {
				newScriptHouseWarnf("跳过异常还原路径 script=%s backupItem=%s rel=%s err=%v", scriptName, backupItem, relPath, err)
				continue
			}
			restorePath := filepath.Join(targetPath, relPath)
			if err := os.MkdirAll(filepath.Dir(restorePath), 0o755); err != nil {
				newScriptHouseErrorf("创建还原父目录失败 script=%s path=%s err=%v", scriptName, filepath.Dir(restorePath), err)
				return err
			}
			if err := copy.Copy(backupItem, restorePath); err != nil {
				newScriptHouseWarnf("用户文件还原失败 script=%s src=%s dst=%s err=%v", scriptName, backupItem, restorePath, err)
			} else {
				restoreCount++
			}
		}
	}

	newScriptHouseInfof("本地脚本覆盖完成 script=%s backupCount=%d restoreCount=%d target=%s", scriptName, backupCount, restoreCount, targetPath)
	return nil
}

// downloadAndInstallHTTPScript 是“下载远程脚本 -> 校验 -> 可选历史备份 -> 安装”的主流程。
// 调用方只需要关心脚本名和是否写入历史版本。
func downloadAndInstallHTTPScript(scriptName string, keepHistory bool) (string, error) {
	startAt := time.Now()
	newScriptHouseInfof("开始更新脚本 script=%s keepHistory=%t", scriptName, keepHistory)
	repoData, source, err := loadScriptHouseRepoData()
	if err != nil {
		newScriptHouseErrorf("更新脚本失败: 读取 repo.json 失败 script=%s err=%v", scriptName, err)
		return "", err
	}
	newScriptHouseInfof("远程仓库信息 script=%s source=%s repo=%s branch=%s repoTime=%s archiveURL=%s",
		scriptName, source.displayName(), source.RepoURL, source.Branch, repoData.Time, repoData.URL)

	remoteIndex := repoDataJSIndex(repoData)
	index, ok := remoteIndex[scriptName]
	if !ok {
		err := fmt.Errorf("远程仓库未找到脚本: %s", scriptName)
		newScriptHouseErrorf("更新脚本失败: 远程索引未找到 script=%s remoteScriptCount=%d", scriptName, len(remoteIndex))
		return "", err
	}
	newScriptHouseInfof("远程脚本索引命中 script=%s version=%s lastUpdated=%s description=%s",
		scriptName, index.Version, index.LastUpdated, previewLogText([]byte(index.Description), 120))

	archivePath, err := source.downloadArchive(repoData)
	if err != nil {
		newScriptHouseErrorf("更新脚本失败: 获取压缩包失败 script=%s err=%v", scriptName, err)
		return "", err
	}
	newScriptHouseInfof("压缩包准备完成 script=%s archive=%s", scriptName, archivePath)

	message, err := installHTTPScriptFromArchive(scriptName, index, archivePath, keepHistory)
	if err != nil {
		newScriptHouseErrorf("更新脚本失败: 安装阶段失败 script=%s archive=%s err=%v duration=%s",
			scriptName, archivePath, err, time.Since(startAt).Round(time.Millisecond))
		return "", err
	}
	newScriptHouseInfof("更新脚本成功 script=%s duration=%s", scriptName, time.Since(startAt).Round(time.Millisecond))
	return message, nil
}

// readLocalScriptManifest 读取本地脚本 manifest；读取失败时返回稳定的未知状态。
func readLocalScriptManifest(scriptDir, scriptName string) (version, name string) {
	manifest, err := config.ReadManifest(filepath.Join(scriptDir, scriptName))
	if err != nil {
		return "未知版本", scriptName
	}
	if manifest.Name != "" {
		name = manifest.Name
	} else {
		name = scriptName
	}
	if manifest.Version != "" {
		version = manifest.Version
	} else {
		version = "未知版本"
	}
	return version, name
}

// listNewScriptHouseState 返回本地脚本列表，以及每个脚本与 HTTP 远程源的版本对比。
func listNewScriptHouseState() (NewScriptHouseListResponse, error) {
	repoData, source, err := loadScriptHouseRepoData()
	if err != nil {
		return NewScriptHouseListResponse{}, err
	}
	remoteIndex := repoDataJSIndex(repoData)

	scriptDir, err := bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "JsScript")
	if err != nil {
		return NewScriptHouseListResponse{}, fmt.Errorf("解析本地脚本目录失败: %w", err)
	}
	subDirs, err := tools.ListSubDirsOnly(scriptDir)
	if err != nil {
		if os.IsNotExist(err) {
			subDirs = []string{}
		} else {
			return NewScriptHouseListResponse{}, err
		}
	}

	items := make([]NewScriptHouseScriptState, 0, len(subDirs))
	for _, name := range subDirs {
		nowVersion, chineseName := readLocalScriptManifest(scriptDir, name)
		remote, ok := remoteIndex[name]
		if !ok {
			items = append(items, NewScriptHouseScriptState{
				Name:        name,
				ChineseName: chineseName,
				NowVersion:  nowVersion,
				NewVersion:  "未知",
				Mark:        "未知",
			})
			continue
		}

		mark := "无更新"
		if tools.CompareVersion(nowVersion, remote.Version) == -1 {
			mark = "有更新"
		}

		items = append(items, NewScriptHouseScriptState{
			Name:        name,
			ChineseName: chineseName,
			NowVersion:  nowVersion,
			NewVersion:  remote.Version,
			Mark:        mark,
			LastUpdated: remote.LastUpdated,
			Description: remote.Description,
		})
	}

	return NewScriptHouseListResponse{
		Source:  source.displayName(),
		RepoURL: source.RepoURL,
		Data:    items,
	}, nil
}

// searchNewScriptHouseScripts 在远程 repo.json 的 js 分类里按名称和描述搜索脚本。
func searchNewScriptHouseScripts(search string) ([]NewScriptHouseScriptInfo, error) {
	repoData, _, err := loadScriptHouseRepoData()
	if err != nil {
		return nil, err
	}

	search = strings.ToLower(strings.TrimSpace(search))
	result := make([]NewScriptHouseScriptInfo, 0)
	for _, index := range repoDataJSIndex(repoData) {
		if search != "" {
			text := strings.ToLower(index.Name + "\n" + index.Description)
			if !strings.Contains(text, search) {
				continue
			}
		}
		result = append(result, NewScriptHouseScriptInfo{
			Name:        index.Name,
			Description: index.Description,
			Version:     index.Version,
			LastUpdated: index.LastUpdated,
		})
	}
	return result, nil
}

// ListNewScriptHouseScripts 返回本地脚本与新脚本屋远程版本的对比结果。
func ListNewScriptHouseScripts() (NewScriptHouseListResponse, error) {
	return listNewScriptHouseState()
}

// FindNewScriptHouseScriptState 按目录名查询单个本地脚本的远程版本状态。
func FindNewScriptHouseScriptState(scriptName string) (NewScriptHouseScriptState, bool, error) {
	scriptName = strings.TrimSpace(scriptName)
	if scriptName == "" {
		return NewScriptHouseScriptState{}, false, errors.New("脚本名称不能为空")
	}
	state, err := ListNewScriptHouseScripts()
	if err != nil {
		return NewScriptHouseScriptState{}, false, err
	}
	for _, item := range state.Data {
		if item.Name == scriptName {
			return item, true, nil
		}
	}
	return NewScriptHouseScriptState{}, false, nil
}

// InstallNewScriptHouseScript 从远程压缩包安装脚本，安装场景不额外生成历史版本。
func InstallNewScriptHouseScript(scriptName string) (string, error) {
	scriptName = strings.TrimSpace(scriptName)
	if scriptName == "" {
		return "", errors.New("脚本名称不能为空")
	}
	return downloadAndInstallHTTPScript(scriptName, false)
}

// UpdateNewScriptHouseScript 从远程压缩包更新脚本，并保留可供回滚的历史版本。
func UpdateNewScriptHouseScript(scriptName string) (string, error) {
	scriptName = strings.TrimSpace(scriptName)
	if scriptName == "" {
		return "", errors.New("脚本名称不能为空")
	}
	return downloadAndInstallHTTPScript(scriptName, true)
}

// BatchUpdateNewScriptHouseScripts 更新所有检测到新版本的本地脚本。
func BatchUpdateNewScriptHouseScripts() (NewScriptHouseUpdateSummary, error) {
	return updateNewScriptHouseScripts(nil, false)
}

// UpdateSelectedNewScriptHouseScripts 仅更新指定且确实存在新版本的本地脚本。
func UpdateSelectedNewScriptHouseScripts(scriptNames []string) (NewScriptHouseUpdateSummary, error) {
	return updateNewScriptHouseScripts(scriptNames, true)
}

// updateNewScriptHouseScripts 共用一次仓库元数据和压缩包下载，避免批量更新重复请求远程仓库。
func updateNewScriptHouseScripts(scriptNames []string, selectedOnly bool) (NewScriptHouseUpdateSummary, error) {
	summary := NewScriptHouseUpdateSummary{
		Updated:  make([]NewScriptHouseUpdatedItem, 0),
		Skipped:  make([]string, 0),
		Failures: make([]string, 0),
	}
	requested := make(map[string]struct{})
	for _, name := range scriptNames {
		name = strings.TrimSpace(name)
		if name != "" {
			requested[name] = struct{}{}
		}
	}
	if selectedOnly && len(requested) == 0 {
		return summary, errors.New("至少需要指定一个脚本名称")
	}

	newScriptHouseInfof("开始更新新脚本屋脚本 selectedOnly=%t requested=%d", selectedOnly, len(requested))
	state, err := listNewScriptHouseState()
	if err != nil {
		newScriptHouseErrorf("更新失败: 读取脚本列表失败 err=%v", err)
		return summary, err
	}

	waitingUpdates := make([]NewScriptHouseScriptState, 0)
	found := make(map[string]struct{})
	// 只统计有明确版本、仓库判断为无更新的目标，未知脚本和手动更新项不计入。
	upToDateCount := 0
	for _, item := range state.Data {
		if selectedOnly {
			if _, ok := requested[item.Name]; !ok {
				continue
			}
			found[item.Name] = struct{}{}
		}
		if item.Mark != "有更新" {
			if item.Mark == "无更新" && comparableScriptVersion(item.NowVersion) && comparableScriptVersion(item.NewVersion) {
				upToDateCount++
			}
			if selectedOnly {
				summary.Skipped = append(summary.Skipped, fmt.Sprintf("%s 当前状态为%s", item.Name, item.Mark))
			}
			continue
		}
		if item.Name == "CD-Aware-AutoGather" {
			newScriptHouseWarnf("自动更新跳过需要手动更新的脚本 script=%s", item.Name)
			summary.Skipped = append(summary.Skipped, "CD-Aware-AutoGather 需要手动更新")
			continue
		}
		waitingUpdates = append(waitingUpdates, item)
	}
	if selectedOnly {
		for name := range requested {
			if _, ok := found[name]; !ok {
				summary.Failures = append(summary.Failures, fmt.Sprintf("%s: 本地未安装该脚本", name))
			}
		}
	}
	if len(waitingUpdates) == 0 {
		// 指定模式按原选择核对，避免已卸载脚本或空目录被报成全部无需更新。
		targetCount := len(state.Data)
		if selectedOnly {
			targetCount = len(requested)
		}
		summary.allUpToDate = targetCount > 0 && upToDateCount == targetCount
		newScriptHouseInfof("没有需要自动更新的脚本 skipped=%d failures=%d", len(summary.Skipped), len(summary.Failures))
		return summary, nil
	}

	repoData, source, err := loadScriptHouseRepoData()
	if err != nil {
		newScriptHouseErrorf("更新失败: 重新读取 repo.json 失败 err=%v", err)
		return summary, err
	}
	remoteIndex := repoDataJSIndex(repoData)
	archivePath, err := source.downloadArchive(repoData)
	if err != nil {
		newScriptHouseErrorf("更新失败: 获取压缩包失败 err=%v", err)
		return summary, err
	}
	newScriptHouseInfof("更新压缩包准备完成 archive=%s repoTime=%s", archivePath, repoData.Time)

	for _, item := range waitingUpdates {
		newScriptHouseInfof("开始安装更新 script=%s now=%s remote=%s", item.Name, item.NowVersion, item.NewVersion)
		index, ok := remoteIndex[item.Name]
		if !ok {
			failure := fmt.Sprintf("%s: 远程仓库未找到脚本", item.Name)
			newScriptHouseErrorf("更新脚本远程索引缺失 script=%s", item.Name)
			summary.Failures = append(summary.Failures, failure)
			continue
		}
		message, installErr := installHTTPScriptFromArchive(item.Name, index, archivePath, true)
		if installErr != nil {
			newScriptHouseErrorf("更新脚本失败 script=%s err=%v", item.Name, installErr)
			summary.Failures = append(summary.Failures, fmt.Sprintf("%s: %v", item.Name, installErr))
			continue
		}
		summary.Updated = append(summary.Updated, NewScriptHouseUpdatedItem{
			Name:        item.Name,
			ChineseName: item.ChineseName,
			Version:     item.NewVersion,
			Message:     message,
		})
		newScriptHouseInfof("更新脚本成功 script=%s version=%s", item.Name, item.NewVersion)
	}
	newScriptHouseInfof("更新结束 updated=%d skipped=%d failures=%d", len(summary.Updated), len(summary.Skipped), len(summary.Failures))
	return summary, nil
}

// 版本比较器按点分整数比较；缺失和非数字段不能作为“无需更新”的依据。
func comparableScriptVersion(version string) bool {
	for part := range strings.SplitSeq(version, ".") {
		if _, err := strconv.ParseUint(part, 10, strconv.IntSize-1); err != nil {
			return false
		}
	}
	return true
}

// DeleteNewScriptHouseScript 删除本地脚本目录；仅接受单层目录名以避免越界删除。
func DeleteNewScriptHouseScript(scriptName string) error {
	scriptName = strings.TrimSpace(scriptName)
	if scriptName == "" || scriptName == "." || scriptName == ".." || filepath.Base(scriptName) != scriptName {
		return errors.New("脚本名称不合法")
	}
	scriptPath, err := bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "JsScript", scriptName)
	if err != nil {
		return fmt.Errorf("解析本地脚本目录失败: %w", err)
	}
	return os.RemoveAll(scriptPath)
}

// QueryNewScriptHouseHistory 查询指定脚本当前可回滚的历史版本。
func QueryNewScriptHouseHistory(scriptName string) ([]string, error) {
	scriptName = strings.TrimSpace(scriptName)
	if scriptName == "" {
		return nil, errors.New("脚本名称不能为空")
	}
	return JsAPI.QueryHistoryVersion(scriptName)
}

// RollbackNewScriptHouseHistory 将指定脚本恢复到选中的历史版本。
func RollbackNewScriptHouseHistory(scriptName, version string) (string, error) {
	scriptName = strings.TrimSpace(scriptName)
	version = strings.TrimSpace(version)
	if scriptName == "" || version == "" {
		return "", errors.New("脚本名称和历史版本不能为空")
	}
	return JsAPI.RollbackHistoryVersion(scriptName, version)
}

// NewScriptHouseJsNames 查询新脚本屋列表。
func NewScriptHouseJsNames(context *gin.Context) {
	state, err := ListNewScriptHouseScripts()
	if err != nil {
		context.JSON(http.StatusOK, gin.H{"code": 500, "msg": err.Error(), "data": []NewScriptHouseScriptState{}})
		return
	}
	context.JSON(http.StatusOK, gin.H{
		"code":    200,
		"status":  "success",
		"source":  state.Source,
		"repoUrl": state.RepoURL,
		"data":    state.Data,
	})
}

// NewScriptHouseScripts 搜索远程可安装脚本。
func NewScriptHouseScripts(context *gin.Context) {
	scripts, err := searchNewScriptHouseScripts(context.Query("search"))
	if err != nil {
		context.JSON(http.StatusOK, gin.H{"code": 500, "msg": err.Error()})
		return
	}
	context.JSON(http.StatusOK, gin.H{"code": 200, "msg": "success", "data": scripts})
}

// NewScriptHouseSubscribe 安装一个远程脚本。
func NewScriptHouseSubscribe(context *gin.Context) {
	scriptName := strings.TrimSpace(context.Query("ScriptName"))
	if scriptName == "" {
		context.JSON(http.StatusBadRequest, gin.H{"error": "缺少 ScriptName"})
		return
	}
	newScriptHouseInfof("HTTP 安装脚本请求 script=%s client=%s", scriptName, context.ClientIP())
	message, err := InstallNewScriptHouseScript(scriptName)
	if err != nil {
		newScriptHouseErrorf("HTTP 安装脚本失败 script=%s err=%v", scriptName, err)
		context.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	newScriptHouseInfof("HTTP 安装脚本成功 script=%s message=%s", scriptName, message)
	context.JSON(http.StatusOK, gin.H{"success": true, "message": message})
}

// NewScriptHouseUpdate 更新一个本地脚本。
func NewScriptHouseUpdate(context *gin.Context) {
	scriptName := strings.TrimSpace(context.Param("name"))
	if scriptName == "" {
		context.JSON(http.StatusBadRequest, gin.H{"error": "缺少脚本名"})
		return
	}
	newScriptHouseInfof("HTTP 更新脚本请求 script=%s client=%s", scriptName, context.ClientIP())
	message, err := UpdateNewScriptHouseScript(scriptName)
	if err != nil {
		newScriptHouseErrorf("HTTP 更新脚本失败 script=%s err=%v", scriptName, err)
		context.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	newScriptHouseInfof("HTTP 更新脚本成功 script=%s message=%s", scriptName, message)
	context.JSON(http.StatusOK, gin.H{"success": true, "message": message})
}

// NewScriptHouseBatchUpdate 批量更新所有待更新脚本。
func NewScriptHouseBatchUpdate(context *gin.Context) {
	newScriptHouseInfof("HTTP 批量更新脚本请求 client=%s", context.ClientIP())
	summary, err := BatchUpdateNewScriptHouseScripts()
	if err != nil {
		newScriptHouseErrorf("HTTP 批量更新脚本失败 err=%v", err)
		context.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}
	if len(summary.Failures) > 0 {
		newScriptHouseWarnf("HTTP 批量更新部分失败 failures=%v", summary.Failures)
		context.JSON(http.StatusOK, gin.H{
			"status":   "partial",
			"message":  summary.SummaryText(),
			"updated":  summary.Updated,
			"skipped":  summary.Skipped,
			"failures": summary.Failures,
		})
		return
	}
	newScriptHouseInfof("HTTP 批量更新脚本成功")
	context.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"message":  summary.SummaryText(),
		"updated":  summary.Updated,
		"skipped":  summary.Skipped,
		"failures": summary.Failures,
	})
}

// NewScriptHouseDelete 删除未知或不再需要的本地脚本。
func NewScriptHouseDelete(context *gin.Context) {
	var request struct {
		Name string `json:"name"`
	}
	if err := context.ShouldBindJSON(&request); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": err.Error()})
		return
	}
	if err := DeleteNewScriptHouseScript(request.Name); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": err.Error()})
		return
	}
	context.JSON(http.StatusOK, gin.H{"code": 200, "msg": "success"})
}

// NewScriptHouseHistory 查询脚本历史版本，响应结构与正式页面保持一致。
func NewScriptHouseHistory(context *gin.Context) {
	versions, err := QueryNewScriptHouseHistory(context.Query("jsName"))
	if err != nil {
		context.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "versions": versions})
}

// NewScriptHouseRollback 回滚脚本历史版本，并保留原有用户配置文件恢复逻辑。
func NewScriptHouseRollback(context *gin.Context) {
	var request struct {
		Version string `json:"version"`
		JSName  string `json:"jsName"`
	}
	if err := context.ShouldBindJSON(&request); err != nil {
		context.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}
	message, err := RollbackNewScriptHouseHistory(request.JSName, request.Version)
	if err != nil {
		context.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "message": message})
}
