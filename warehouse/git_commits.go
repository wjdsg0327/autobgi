package warehouse

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	defaultGitCommitDays = 7
	maxGitCommitDays     = 30
	commitPageSize       = 100
	maxCommitPages       = 5
	gitCommitCachePrefix = "gitCommit"
	gitCommitCacheTTL    = time.Hour
)

const (
	gitCommitRepoScript = "script"
	gitCommitRepoBGI    = "bgi"
	bgiGitCommitRepoURL = "https://github.com/babalae/better-genshin-impact"
)

// GitCommitLogResponse is the normalized response consumed by Gitlog.vue.
type GitCommitLogResponse struct {
	Source  string      `json:"source"`
	RepoURL string      `json:"repoUrl"`
	Branch  string      `json:"branch"`
	Since   string      `json:"since"`
	Until   string      `json:"until"`
	Commits []GitCommit `json:"commits"`
}

// GitCommit is a provider-neutral commit view.
type GitCommit struct {
	SHA      string `json:"sha"`
	ShortSHA string `json:"shortSha"`
	Message  string `json:"message"`
	Author   string `json:"author"`
	Date     string `json:"date"`
	HTMLURL  string `json:"htmlUrl"`
}

type providerCommitPerson struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Date  string `json:"date"`
}

type providerCommitUser struct {
	Login string `json:"login"`
	Name  string `json:"name"`
}

type providerCommit struct {
	SHA     string `json:"sha"`
	URL     string `json:"url"`
	HTMLURL string `json:"html_url"`
	Commit  struct {
		Author    providerCommitPerson `json:"author"`
		Committer providerCommitPerson `json:"committer"`
		Message   string               `json:"message"`
	} `json:"commit"`
	Author    *providerCommitUser `json:"author"`
	Committer *providerCommitUser `json:"committer"`
	ShortMsg  string              `json:"shortMsg"`
	RemainMsg string              `json:"remainMsg"`
	Date      string              `json:"date"`
	Time      string              `json:"time"`
}

type gitCommitCacheRecord struct {
	CachedAt time.Time            `json:"cachedAt"`
	Days     int                  `json:"days"`
	RepoURL  string               `json:"repoUrl"`
	Response GitCommitLogResponse `json:"response"`
}

type gitCommitCacheLoadFunc func(key string) (string, error)
type gitCommitCacheSaveFunc func(key, value string) error

var (
	gitCommitCacheStoreMu sync.RWMutex
	gitCommitCacheLoad    gitCommitCacheLoadFunc
	gitCommitCacheSave    gitCommitCacheSaveFunc
	gitCommitRefreshMu    sync.Mutex
)

var fetchGitCommitProviderCommits = fetchProviderCommits

// RegisterGitCommitCacheStore registers the autoBgi_config backed cache store.
// It mirrors config.RegisterBagInfoCacheStore but lives in warehouse so commit
// fetching does not need to import models directly.
func RegisterGitCommitCacheStore(load gitCommitCacheLoadFunc, save gitCommitCacheSaveFunc) {
	gitCommitCacheStoreMu.Lock()
	defer gitCommitCacheStoreMu.Unlock()
	gitCommitCacheLoad = load
	gitCommitCacheSave = save
}

// GitCommits handles /api/gitCommits. It reads real commits via HTTP and never
// touches the local bettergi-scripts-list-git worktree.
func GitCommits(context *gin.Context) {
	days := parseCommitDays(context.Query("days"))
	repoKey, err := parseGitCommitRepoKey(context.Query("repo"))
	if err != nil {
		context.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"status":  "error",
			"msg":     err.Error(),
			"commits": []GitCommit{},
		})
		return
	}

	result, err := ListRecentRepositoryCommitsForRepo(repoKey, days)
	if err != nil {
		context.JSON(http.StatusBadGateway, gin.H{
			"code":    500,
			"status":  "error",
			"msg":     err.Error(),
			"commits": []GitCommit{},
		})
		return
	}

	context.JSON(http.StatusOK, gin.H{
		"code":    200,
		"status":  "success",
		"source":  result.Source,
		"repoUrl": result.RepoURL,
		"branch":  result.Branch,
		"since":   result.Since,
		"until":   result.Until,
		"commits": result.Commits,
	})
}

func parseGitCommitRepoKey(raw string) (string, error) {
	repoKey := strings.TrimSpace(strings.ToLower(raw))
	if repoKey == "" {
		return gitCommitRepoScript, nil
	}
	switch repoKey {
	case gitCommitRepoScript, gitCommitRepoBGI:
		return repoKey, nil
	default:
		return "", fmt.Errorf("不支持的 commit 仓库: %s", raw)
	}
}

func parseCommitDays(raw string) int {
	days := defaultGitCommitDays
	if strings.TrimSpace(raw) != "" {
		if parsed, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
			days = parsed
		}
	}
	if days <= 0 {
		return defaultGitCommitDays
	}
	if days > maxGitCommitDays {
		return maxGitCommitDays
	}
	return days
}

// ListRecentRepositoryCommits returns recent commits from the configured script
// repository source using provider HTTP APIs/pages.
func ListRecentRepositoryCommits(days int) (GitCommitLogResponse, error) {
	return ListRecentRepositoryCommitsForRepo(gitCommitRepoScript, days)
}

// ListRecentRepositoryCommitsForRepo returns recent commits from a whitelisted
// repository. The script repository remains configurable; the BGI repository is
// fixed to avoid turning this endpoint into a general URL fetcher.
func ListRecentRepositoryCommitsForRepo(repoKey string, days int) (GitCommitLogResponse, error) {
	repoKey, err := parseGitCommitRepoKey(repoKey)
	if err != nil {
		return GitCommitLogResponse{}, err
	}

	var source httpRepoSource
	switch repoKey {
	case gitCommitRepoScript:
		source, err = currentHTTPRepoSource()
	case gitCommitRepoBGI:
		source, err = parseHTTPRepoSource(bgiGitCommitRepoURL)
	default:
		err = fmt.Errorf("不支持的 commit 仓库: %s", repoKey)
	}
	if err != nil {
		return GitCommitLogResponse{}, err
	}
	return listRecentRepositoryCommitsWithCache(repoKey, source, time.Now(), days)
}

func gitCommitCacheKey(repoKey string) string {
	repoKey = strings.TrimSpace(strings.ToLower(repoKey))
	if repoKey == "" {
		repoKey = gitCommitRepoScript
	}
	return gitCommitCachePrefix + ":" + repoKey
}

func listRecentRepositoryCommitsWithCache(repoKey string, source httpRepoSource, now time.Time, days int) (GitCommitLogResponse, error) {
	cacheKey := gitCommitCacheKey(repoKey)
	days = parseCommitDays(strconv.Itoa(days))
	if cached, ok := loadFreshGitCommitCache(cacheKey, source.RepoURL, days, now); ok {
		return cached.Response, nil
	}

	gitCommitRefreshMu.Lock()
	defer gitCommitRefreshMu.Unlock()

	// Another request may have refreshed the cache while this request waited.
	if cached, ok := loadFreshGitCommitCache(cacheKey, source.RepoURL, days, now); ok {
		return cached.Response, nil
	}

	stale, staleOK := loadMatchingGitCommitCache(cacheKey, source.RepoURL, days)
	response, err := listRecentRepositoryCommitsFromSource(source, now, days)
	if err == nil {
		saveGitCommitCache(cacheKey, gitCommitCacheRecord{
			CachedAt: now,
			Days:     days,
			RepoURL:  source.RepoURL,
			Response: response,
		})
		return response, nil
	}
	if staleOK {
		return stale.Response, nil
	}
	return GitCommitLogResponse{}, err
}

func loadFreshGitCommitCache(cacheKey, repoURL string, days int, now time.Time) (gitCommitCacheRecord, bool) {
	record, ok := loadMatchingGitCommitCache(cacheKey, repoURL, days)
	if !ok || !isGitCommitCacheFresh(record, now) {
		return gitCommitCacheRecord{}, false
	}
	return record, true
}

func loadMatchingGitCommitCache(cacheKey, repoURL string, days int) (gitCommitCacheRecord, bool) {
	record, ok := loadGitCommitCache(cacheKey)
	if !ok || record.Days != days || strings.TrimSpace(record.RepoURL) != strings.TrimSpace(repoURL) {
		return gitCommitCacheRecord{}, false
	}
	return record, true
}

func loadGitCommitCache(cacheKey string) (gitCommitCacheRecord, bool) {
	gitCommitCacheStoreMu.RLock()
	load := gitCommitCacheLoad
	gitCommitCacheStoreMu.RUnlock()
	if load == nil {
		return gitCommitCacheRecord{}, false
	}

	value, err := load(cacheKey)
	if err != nil || strings.TrimSpace(value) == "" {
		return gitCommitCacheRecord{}, false
	}

	var record gitCommitCacheRecord
	if err := json.Unmarshal([]byte(value), &record); err != nil {
		return gitCommitCacheRecord{}, false
	}
	if strings.TrimSpace(record.RepoURL) == "" {
		return gitCommitCacheRecord{}, false
	}
	return record, true
}

func saveGitCommitCache(cacheKey string, record gitCommitCacheRecord) {
	gitCommitCacheStoreMu.RLock()
	save := gitCommitCacheSave
	gitCommitCacheStoreMu.RUnlock()
	if save == nil {
		return
	}

	data, err := json.Marshal(record)
	if err != nil {
		return
	}
	_ = save(cacheKey, string(data))
}

func isGitCommitCacheFresh(record gitCommitCacheRecord, now time.Time) bool {
	if record.CachedAt.IsZero() || record.CachedAt.After(now) {
		return false
	}
	return now.Sub(record.CachedAt) < gitCommitCacheTTL
}

func listRecentRepositoryCommitsFromSource(source httpRepoSource, now time.Time, days int) (GitCommitLogResponse, error) {
	days = parseCommitDays(strconv.Itoa(days))
	since := now.Add(-time.Duration(days) * 24 * time.Hour)
	branches := commitCandidateBranches(source.Branch)

	var lastErr error
	for _, branch := range branches {
		candidate := source.withBranch(branch)
		providerCommits, err := fetchGitCommitProviderCommits(candidate, since)
		if err != nil {
			lastErr = err
			continue
		}
		if len(providerCommits) == 0 {
			lastErr = fmt.Errorf("%s 分支没有读取到 commit", branch)
			continue
		}

		commits := filterRecentCommits(providerCommits, since, now, commitHTMLURLBuilder(candidate))
		return GitCommitLogResponse{
			Source:  candidate.displayName(),
			RepoURL: candidate.RepoURL,
			Branch:  branch,
			Since:   since.Format(time.RFC3339),
			Until:   now.Format(time.RFC3339),
			Commits: commits,
		}, nil
	}

	if lastErr != nil {
		return GitCommitLogResponse{}, fmt.Errorf("读取远程 commit 失败: %w", lastErr)
	}
	return GitCommitLogResponse{}, errors.New("读取远程 commit 失败: 未配置可用分支")
}

func commitCandidateBranches(branch string) []string {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		branch = "main"
	}
	branches := []string{branch}
	for _, fallback := range []string{"main", "release"} {
		if !containsString(branches, fallback) {
			branches = append(branches, fallback)
		}
	}
	return branches
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func fetchProviderCommits(source httpRepoSource, since time.Time) ([]providerCommit, error) {
	switch source.Kind {
	case repoProviderGitHub, repoProviderGitCode:
		return fetchJSONProviderCommits(source, since)
	case repoProviderCNB:
		return fetchCNBProviderCommits(source, since)
	default:
		return nil, fmt.Errorf("暂不支持的仓库源: %s", source.displayName())
	}
}

func fetchJSONProviderCommits(source httpRepoSource, since time.Time) ([]providerCommit, error) {
	base := strings.TrimSuffix(strings.TrimRight(source.ContentsAPIURL, "/"), "/contents")
	if base == "" {
		return nil, errors.New("commit API 地址为空")
	}

	var result []providerCommit
	for page := 1; page <= maxCommitPages; page++ {
		query := url.Values{}
		query.Set("sha", source.Branch)
		query.Set("page", strconv.Itoa(page))
		query.Set("per_page", strconv.Itoa(commitPageSize))

		body, err := source.getBytesWithAccept(base+"/commits?"+query.Encode(), "application/json")
		if err != nil {
			return nil, err
		}
		pageCommits, err := parseJSONProviderCommits(body)
		if err != nil {
			return nil, err
		}
		if len(pageCommits) == 0 {
			break
		}
		result = append(result, pageCommits...)
		if providerPageHasCommitBefore(pageCommits, since) {
			break
		}
	}
	return result, nil
}

func parseJSONProviderCommits(body []byte) ([]providerCommit, error) {
	var commits []providerCommit
	if err := json.Unmarshal(body, &commits); err != nil {
		return nil, fmt.Errorf("解析 commit JSON 失败: %w", err)
	}
	return commits, nil
}

func fetchCNBProviderCommits(source httpRepoSource, since time.Time) ([]providerCommit, error) {
	base := strings.TrimRight(strings.TrimSuffix(source.RepoURL, ".git"), "/")
	if base == "" {
		base = fmt.Sprintf("https://cnb.cool/%s/%s", source.Owner, source.Repo)
	}

	var result []providerCommit
	for page := 1; page <= maxCommitPages; page++ {
		query := url.Values{}
		query.Set("page", strconv.Itoa(page))
		requestURL := fmt.Sprintf("%s/-/commits/%s?%s", base, url.PathEscape(source.Branch), query.Encode())
		body, err := source.getBytesWithAccept(requestURL, "text/html,application/json")
		if err != nil {
			return nil, err
		}
		pageCommits, err := parseCNBProviderCommits(body)
		if err != nil {
			return nil, err
		}
		if len(pageCommits) == 0 {
			break
		}
		result = append(result, pageCommits...)
		if providerPageHasCommitBefore(pageCommits, since) {
			break
		}
	}
	return result, nil
}

func parseCNBProviderCommits(body []byte) ([]providerCommit, error) {
	text := string(body)
	jsonText, err := extractCommitsStateObject(text)
	if err != nil {
		return nil, err
	}

	var state struct {
		Data map[string][]providerCommit `json:"data"`
	}
	if err := json.Unmarshal([]byte(jsonText), &state); err != nil {
		unescaped := html.UnescapeString(jsonText)
		if retryErr := json.Unmarshal([]byte(unescaped), &state); retryErr != nil {
			return nil, fmt.Errorf("解析 CNB commits 状态失败: %w", err)
		}
	}
	if state.Data == nil {
		return nil, errors.New("CNB commits 状态缺少 data")
	}

	keys := make([]string, 0, len(state.Data))
	for key := range state.Data {
		keys = append(keys, key)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(keys)))

	var commits []providerCommit
	for _, key := range keys {
		commits = append(commits, state.Data[key]...)
	}
	return commits, nil
}

func extractCommitsStateObject(text string) (string, error) {
	marker := "\"commits\""
	idx := strings.Index(text, marker)
	if idx < 0 {
		return "", errors.New("CNB 页面中未找到 commits 状态")
	}
	start := strings.Index(text[idx+len(marker):], "{")
	if start < 0 {
		return "", errors.New("CNB commits 状态不是 JSON 对象")
	}
	start += idx + len(marker)
	return extractBalancedJSONObject(text, start)
}

func extractBalancedJSONObject(text string, start int) (string, error) {
	if start < 0 || start >= len(text) || text[start] != '{' {
		return "", errors.New("JSON 对象起点无效")
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(text); i++ {
		ch := text[i]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return text[start : i+1], nil
			}
		}
	}
	return "", errors.New("JSON 对象未闭合")
}

func providerPageHasCommitBefore(commits []providerCommit, since time.Time) bool {
	for _, commit := range commits {
		commitTime := parseProviderCommitTime(commit)
		if !commitTime.IsZero() && commitTime.Before(since) {
			return true
		}
	}
	return false
}

func filterRecentCommits(commits []providerCommit, since, until time.Time, buildURL func(providerCommit) string) []GitCommit {
	result := make([]GitCommit, 0, len(commits))
	seen := map[string]struct{}{}
	for _, commit := range commits {
		normalized, ok := normalizeProviderCommit(commit, buildURL)
		if !ok {
			continue
		}
		commitTime, err := time.Parse(time.RFC3339, normalized.Date)
		if err != nil || commitTime.Before(since) || commitTime.After(until.Add(time.Second)) {
			continue
		}
		if _, exists := seen[normalized.SHA]; exists {
			continue
		}
		seen[normalized.SHA] = struct{}{}
		result = append(result, normalized)
	}

	sort.SliceStable(result, func(i, j int) bool {
		left, _ := time.Parse(time.RFC3339, result[i].Date)
		right, _ := time.Parse(time.RFC3339, result[j].Date)
		return left.After(right)
	})
	return result
}

func normalizeProviderCommit(commit providerCommit, buildURL func(providerCommit) string) (GitCommit, bool) {
	sha := strings.TrimSpace(commit.SHA)
	if sha == "" {
		return GitCommit{}, false
	}
	commitTime := parseProviderCommitTime(commit)
	if commitTime.IsZero() {
		return GitCommit{}, false
	}

	message := firstNonEmpty(commit.Commit.Message, commit.ShortMsg, commit.RemainMsg)
	author := firstNonEmpty(
		commit.Commit.Author.Name,
		commitAuthorLogin(commit.Author),
		commitAuthorLogin(commit.Committer),
		commit.Commit.Committer.Name,
		commit.Commit.Author.Email,
	)
	if author == "" {
		author = "未知作者"
	}

	htmlURL := firstNonEmpty(commit.HTMLURL, commit.URL)
	if htmlURL == "" && buildURL != nil {
		htmlURL = buildURL(commit)
	}

	return GitCommit{
		SHA:      sha,
		ShortSHA: shortCommitSHA(sha),
		Message:  strings.TrimSpace(message),
		Author:   author,
		Date:     commitTime.Format(time.RFC3339),
		HTMLURL:  htmlURL,
	}, true
}

func parseProviderCommitTime(commit providerCommit) time.Time {
	for _, raw := range []string{
		commit.Time,
		commit.Commit.Author.Date,
		commit.Commit.Committer.Date,
		commit.Date,
	} {
		if parsed := parseCommitTime(raw); !parsed.IsZero() {
			return parsed
		}
	}
	return time.Time{}
}

func parseCommitTime(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05"} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed
		}
	}
	if parsed, err := time.ParseInLocation("2006-01-02", raw, time.Local); err == nil {
		return parsed
	}
	return time.Time{}
}

func commitHTMLURLBuilder(source httpRepoSource) func(providerCommit) string {
	base := strings.TrimRight(strings.TrimSuffix(source.RepoURL, ".git"), "/")
	return func(commit providerCommit) string {
		sha := strings.TrimSpace(commit.SHA)
		if sha == "" || base == "" {
			return ""
		}
		switch source.Kind {
		case repoProviderGitHub:
			return fmt.Sprintf("%s/commit/%s", base, sha)
		case repoProviderGitCode:
			return fmt.Sprintf("%s/commits/detail/%s", base, sha)
		case repoProviderCNB:
			return fmt.Sprintf("%s/-/commit/%s", base, sha)
		default:
			return ""
		}
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func commitAuthorLogin(user *providerCommitUser) string {
	if user == nil {
		return ""
	}
	return firstNonEmpty(user.Login, user.Name)
}

func shortCommitSHA(sha string) string {
	sha = strings.TrimSpace(sha)
	if len(sha) <= 8 {
		return sha
	}
	return sha[:8]
}
