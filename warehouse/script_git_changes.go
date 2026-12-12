package warehouse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

const (
	defaultScriptGitChangeLimit   = 10
	maxScriptGitChangeLimit       = 20
	maxScriptGitCandidateCommits  = 100
	maxWarehouseGitPatchRunes     = 32000
	maxScriptGitResponseBodyBytes = 16 * 1024 * 1024
)

// ScriptGitChangeResponse 表示指定脚本在配置仓库中的近期变更记录。
type ScriptGitChangeResponse struct {
	ScriptName string            `json:"scriptName"`
	Source     string            `json:"source"`
	RepoURL    string            `json:"repoUrl"`
	Branch     string            `json:"branch"`
	RepoPath   string            `json:"repoPath"`
	Commits    []ScriptGitCommit `json:"commits"`
	Warnings   []string          `json:"warnings,omitempty"`
}

// ScriptGitCommit 表示一条已经确认影响当前脚本路径的提交。
type ScriptGitCommit struct {
	SHA      string                 `json:"sha"`
	ShortSHA string                 `json:"shortSha"`
	Message  string                 `json:"message"`
	Author   string                 `json:"author"`
	Date     string                 `json:"date"`
	HTMLURL  string                 `json:"htmlUrl"`
	Files    []ScriptGitChangedFile `json:"files"`
}

// ScriptGitChangedFile 表示提交中与当前脚本相关的单个文件变更。
type ScriptGitChangedFile struct {
	Path             string `json:"path"`
	PreviousPath     string `json:"previousPath,omitempty"`
	TargetPath       string `json:"targetPath,omitempty"`
	Status           string `json:"status"`
	Additions        int    `json:"additions,omitempty"`
	Deletions        int    `json:"deletions,omitempty"`
	Binary           bool   `json:"binary"`
	SharedDependency bool   `json:"sharedDependency"`
	Patch            string `json:"patch,omitempty"`
	PatchTruncated   bool   `json:"patchTruncated"`
}

type scriptGitTrackedPath struct {
	Prefix           string
	SharedDependency bool
}

type providerScriptChangedFile struct {
	Path           string
	PreviousPath   string
	Status         string
	Additions      int
	Deletions      int
	Binary         bool
	Patch          string
	PatchTruncated bool
}

type jsonProviderCommitDetail struct {
	Files []jsonProviderChangedFile `json:"files"`
	Diffs []jsonProviderChangedFile `json:"diffs"`
}

type jsonProviderChangedFile struct {
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previous_filename"`
	Status           string `json:"status"`
	Additions        int    `json:"additions"`
	Deletions        int    `json:"deletions"`
	Patch            string `json:"patch"`
	NewPath          string `json:"new_path"`
	OldPath          string `json:"old_path"`
	Diff             string `json:"diff"`
	NewFile          bool   `json:"new_file"`
	DeletedFile      bool   `json:"deleted_file"`
	RenamedFile      bool   `json:"renamed_file"`
	Binary           bool   `json:"binary"`
}

type cnbCommitFilesState struct {
	Diff cnbCommitDiff `json:"diff"`
}

type cnbCommitDiff struct {
	Files        []cnbChangedFile `json:"files"`
	FileExceeded bool             `json:"file_exceeded"`
	FileLimit    int              `json:"file_limit"`
	Stat         cnbCommitStat    `json:"stat"`
}

type cnbCommitStat struct {
	Paths         []cnbChangedFile `json:"paths"`
	EntryExceeded bool             `json:"entry_exceeded"`
	EntryLimit    int              `json:"entry_limit"`
}

type cnbChangedFile struct {
	Path       string           `json:"path"`
	OldPath    string           `json:"old_path"`
	ChangeType string           `json:"change_type"`
	Insertions int              `json:"insertions"`
	Deletions  int              `json:"deletions"`
	IsBin      bool             `json:"is_bin"`
	OldFile    cnbFileState     `json:"old_file"`
	NewFile    cnbFileState     `json:"new_file"`
	Sections   []cnbDiffSection `json:"sections"`
}

type cnbFileState struct {
	Path     string `json:"path"`
	IsBinary bool   `json:"is_binary"`
}

type cnbDiffSection struct {
	Lines []cnbDiffLine `json:"lines"`
}

type cnbDiffLine struct {
	Content         string `json:"content"`
	Type            string `json:"type"`
	Prefix          string `json:"prefix"`
	LeftLineNumber  int    `json:"left_line_number"`
	RightLineNumber int    `json:"right_line_number"`
}

// ListScriptRepositoryChanges 查询配置仓库中最近影响指定脚本目录的提交。
func ListScriptRepositoryChanges(ctx context.Context, scriptName string, limit int) (ScriptGitChangeResponse, error) {
	if err := validateScriptGitName(scriptName); err != nil {
		return ScriptGitChangeResponse{}, err
	}
	source, err := currentHTTPRepoSource()
	if err != nil {
		return ScriptGitChangeResponse{}, err
	}
	return listScriptRepositoryChangesFromSource(ctx, source, scriptName, normalizeScriptGitLimit(limit))
}

func listScriptRepositoryChangesFromSource(
	ctx context.Context,
	source httpRepoSource,
	scriptName string,
	limit int,
) (ScriptGitChangeResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	limit = normalizeScriptGitLimit(limit)
	trackedPaths := scriptGitTrackedPaths(scriptName)
	mainRepoPath := trackedPaths[0].Prefix

	var lastErr error
	for _, branch := range commitCandidateBranches(source.Branch) {
		candidateSource := source.withBranch(branch)
		providerCommits, warnings, err := fetchScriptCommitCandidates(ctx, candidateSource, trackedPaths, limit)
		if err != nil {
			lastErr = err
			continue
		}
		if len(providerCommits) == 0 {
			lastErr = fmt.Errorf("%s 分支没有查询到影响脚本路径的 commit", branch)
			continue
		}

		result := ScriptGitChangeResponse{
			ScriptName: scriptName,
			Source:     candidateSource.displayName(),
			RepoURL:    candidateSource.RepoURL,
			Branch:     branch,
			RepoPath:   mainRepoPath,
			Commits:    make([]ScriptGitCommit, 0, limit),
			Warnings:   warnings,
		}
		buildURL := commitHTMLURLBuilder(candidateSource)
		for _, providerCommit := range providerCommits {
			if len(result.Commits) >= limit {
				break
			}
			commit, ok := normalizeProviderCommit(providerCommit, buildURL)
			if !ok {
				continue
			}
			changedFiles, detailTruncated, detailErr := fetchProviderScriptCommitFiles(ctx, candidateSource, commit.SHA)
			if detailErr != nil {
				result.Warnings = append(result.Warnings, fmt.Sprintf("提交 %s 的文件详情读取失败: %v", commit.ShortSHA, detailErr))
				result.Commits = append(result.Commits, scriptGitCommitFromProvider(commit, nil))
				continue
			}
			files := filterScriptGitChangedFiles(changedFiles, trackedPaths)
			if len(files) == 0 {
				continue
			}
			if detailTruncated {
				result.Warnings = append(result.Warnings, fmt.Sprintf("提交 %s 的文件详情被仓库平台截断", commit.ShortSHA))
			}
			result.Commits = append(result.Commits, scriptGitCommitFromProvider(commit, files))
		}
		if len(result.Commits) > 0 {
			result.Warnings = append(result.Warnings, "具体看仓库差异")
			return result, nil
		}
		lastErr = errors.New("仓库返回了候选提交，但没有取得可验证的脚本文件变更")
	}

	if lastErr != nil {
		return ScriptGitChangeResponse{}, fmt.Errorf("查询脚本 Git 变更失败: %w", lastErr)
	}
	return ScriptGitChangeResponse{}, errors.New("查询脚本 Git 变更失败: 未配置可用分支")
}

func validateScriptGitName(scriptName string) error {
	if strings.TrimSpace(scriptName) == "" {
		return errors.New("脚本名称不能为空")
	}
	if scriptName != strings.TrimSpace(scriptName) {
		return errors.New("脚本名称不能包含首尾空白")
	}
	if len([]rune(scriptName)) > 160 {
		return errors.New("脚本名称过长")
	}
	if strings.Contains(scriptName, "..") || strings.ContainsAny(scriptName, `/\`) {
		return errors.New("脚本名称不能包含路径跳转或分隔符")
	}
	if strings.IndexFunc(scriptName, unicode.IsControl) >= 0 {
		return errors.New("脚本名称不能包含控制字符")
	}
	return nil
}

func normalizeScriptGitLimit(limit int) int {
	if limit <= 0 {
		return defaultScriptGitChangeLimit
	}
	if limit > maxScriptGitChangeLimit {
		return maxScriptGitChangeLimit
	}
	return limit
}

func scriptGitTrackedPaths(scriptName string) []scriptGitTrackedPath {
	paths := []scriptGitTrackedPath{{Prefix: path.Join("repo", "js", scriptName)}}
	if scriptName == "LinneaMining" {
		paths = append(paths, scriptGitTrackedPath{Prefix: "packages", SharedDependency: true})
	}
	return paths
}

func fetchScriptCommitCandidates(
	ctx context.Context,
	source httpRepoSource,
	trackedPaths []scriptGitTrackedPath,
	limit int,
) ([]providerCommit, []string, error) {
	wanted := limit * 4
	if wanted < maxScriptGitChangeLimit {
		wanted = maxScriptGitChangeLimit
	}
	if wanted > maxScriptGitCandidateCommits {
		wanted = maxScriptGitCandidateCommits
	}

	combined := make([]providerCommit, 0, wanted)
	warnings := make([]string, 0)
	var lastErr error
	for _, trackedPath := range trackedPaths {
		var commits []providerCommit
		var err error
		switch source.Kind {
		case repoProviderGitHub, repoProviderGitCode:
			commits, err = fetchJSONProviderScriptCommits(ctx, source, trackedPath.Prefix, wanted)
		case repoProviderCNB:
			commits, err = fetchCNBProviderScriptCommits(ctx, source, trackedPath.Prefix, wanted)
		default:
			err = fmt.Errorf("暂不支持的仓库源: %s", source.displayName())
		}
		if err != nil {
			lastErr = err
			warnings = append(warnings, fmt.Sprintf("路径 %s 的 commit 查询失败: %v", trackedPath.Prefix, err))
			continue
		}
		combined = append(combined, commits...)
	}
	combined = deduplicateAndSortProviderCommits(combined)
	if len(combined) == 0 && lastErr != nil {
		return nil, warnings, lastErr
	}
	if len(combined) > wanted {
		combined = combined[:wanted]
	}
	return combined, warnings, nil
}

func fetchJSONProviderScriptCommits(
	ctx context.Context,
	source httpRepoSource,
	repoPath string,
	limit int,
) ([]providerCommit, error) {
	base := strings.TrimSuffix(strings.TrimRight(source.ContentsAPIURL, "/"), "/contents")
	if base == "" {
		return nil, errors.New("commit API 地址为空")
	}

	result := make([]providerCommit, 0, limit)
	for pageNumber := 1; pageNumber <= maxCommitPages && len(result) < limit; pageNumber++ {
		query := url.Values{}
		query.Set("sha", source.Branch)
		query.Set("path", repoPath)
		query.Set("page", strconv.Itoa(pageNumber))
		query.Set("per_page", strconv.Itoa(commitPageSize))
		body, err := getScriptGitBytes(ctx, source, base+"/commits?"+query.Encode(), "application/json")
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
		if len(pageCommits) < commitPageSize {
			break
		}
	}
	if len(result) > limit {
		result = result[:limit]
	}
	return result, nil
}

func fetchCNBProviderScriptCommits(
	ctx context.Context,
	source httpRepoSource,
	repoPath string,
	limit int,
) ([]providerCommit, error) {
	base := strings.TrimRight(strings.TrimSuffix(source.RepoURL, ".git"), "/")
	if base == "" {
		return nil, errors.New("CNB 仓库地址为空")
	}

	result := make([]providerCommit, 0, limit)
	for pageNumber := 1; pageNumber <= maxCommitPages && len(result) < limit; pageNumber++ {
		query := url.Values{}
		query.Set("page", strconv.Itoa(pageNumber))
		requestURL := fmt.Sprintf(
			"%s/-/commits/%s/%s?%s",
			base,
			url.PathEscape(source.Branch),
			escapeRepoPath(repoPath),
			query.Encode(),
		)
		body, err := getScriptGitBytes(ctx, source, requestURL, "text/html,application/json")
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
	}
	if len(result) > limit {
		result = result[:limit]
	}
	return result, nil
}

func deduplicateAndSortProviderCommits(commits []providerCommit) []providerCommit {
	seen := make(map[string]struct{}, len(commits))
	result := make([]providerCommit, 0, len(commits))
	for _, commit := range commits {
		sha := strings.TrimSpace(commit.SHA)
		if sha == "" {
			continue
		}
		if _, exists := seen[sha]; exists {
			continue
		}
		seen[sha] = struct{}{}
		result = append(result, commit)
	}
	sort.SliceStable(result, func(left, right int) bool {
		return parseProviderCommitTime(result[left]).After(parseProviderCommitTime(result[right]))
	})
	return result
}

func fetchProviderScriptCommitFiles(
	ctx context.Context,
	source httpRepoSource,
	sha string,
) ([]providerScriptChangedFile, bool, error) {
	switch source.Kind {
	case repoProviderGitHub, repoProviderGitCode:
		files, err := fetchJSONProviderCommitFiles(ctx, source, sha)
		return files, false, err
	case repoProviderCNB:
		return fetchCNBProviderCommitFiles(ctx, source, sha)
	default:
		return nil, false, fmt.Errorf("暂不支持的仓库源: %s", source.displayName())
	}
}

func fetchJSONProviderCommitFiles(
	ctx context.Context,
	source httpRepoSource,
	sha string,
) ([]providerScriptChangedFile, error) {
	base := strings.TrimSuffix(strings.TrimRight(source.ContentsAPIURL, "/"), "/contents")
	body, err := getScriptGitBytes(ctx, source, base+"/commits/"+url.PathEscape(sha), "application/json")
	if err != nil {
		return nil, err
	}
	var detail jsonProviderCommitDetail
	if err := json.Unmarshal(body, &detail); err != nil {
		return nil, fmt.Errorf("解析 commit 详情失败: %w", err)
	}
	files := detail.Files
	if len(files) == 0 {
		files = detail.Diffs
	}
	result := make([]providerScriptChangedFile, 0, len(files))
	for _, file := range files {
		status := file.Status
		if status == "" {
			switch {
			case file.RenamedFile:
				status = "renamed"
			case file.NewFile:
				status = "added"
			case file.DeletedFile:
				status = "deleted"
			default:
				status = "modified"
			}
		}
		patch, truncated := truncateWarehouseGitPatch(firstNonEmpty(file.Patch, file.Diff))
		result = append(result, providerScriptChangedFile{
			Path:           firstNonEmpty(file.Filename, file.NewPath),
			PreviousPath:   firstNonEmpty(file.PreviousFilename, file.OldPath),
			Status:         normalizeScriptGitStatus(status),
			Additions:      file.Additions,
			Deletions:      file.Deletions,
			Binary:         file.Binary,
			Patch:          patch,
			PatchTruncated: truncated,
		})
	}
	return result, nil
}

func fetchCNBProviderCommitFiles(
	ctx context.Context,
	source httpRepoSource,
	sha string,
) ([]providerScriptChangedFile, bool, error) {
	base := strings.TrimRight(strings.TrimSuffix(source.RepoURL, ".git"), "/")
	body, err := getScriptGitBytes(
		ctx,
		source,
		fmt.Sprintf("%s/-/commit/%s", base, url.PathEscape(sha)),
		"text/html,application/json",
	)
	if err != nil {
		return nil, false, err
	}
	state, err := parseCNBCommitFilesState(body)
	if err != nil {
		return nil, false, err
	}
	files := mergeCNBChangedFiles(state.Diff.Stat.Paths, state.Diff.Files)
	result := make([]providerScriptChangedFile, 0, len(files))
	for _, file := range files {
		patch, truncated := truncateWarehouseGitPatch(buildCNBFilePatch(file))
		result = append(result, providerScriptChangedFile{
			Path:           firstNonEmpty(file.Path, file.NewFile.Path),
			PreviousPath:   firstNonEmpty(file.OldPath, file.OldFile.Path),
			Status:         normalizeScriptGitStatus(file.ChangeType),
			Additions:      file.Insertions,
			Deletions:      file.Deletions,
			Binary:         file.IsBin || file.OldFile.IsBinary || file.NewFile.IsBinary,
			Patch:          patch,
			PatchTruncated: truncated,
		})
	}
	truncated := state.Diff.FileExceeded || state.Diff.Stat.EntryExceeded
	return result, truncated, nil
}

func parseCNBCommitFilesState(body []byte) (cnbCommitFilesState, error) {
	text := string(body)
	searchOffset := 0
	for searchOffset < len(text) {
		position := strings.Index(text[searchOffset:], `"files"`)
		if position < 0 {
			break
		}
		position += searchOffset
		objectOffset := strings.Index(text[position:], "{")
		if objectOffset < 0 {
			break
		}
		objectOffset += position
		objectText, err := extractBalancedJSONObject(text, objectOffset)
		if err != nil {
			searchOffset = objectOffset + 1
			continue
		}
		var state cnbCommitFilesState
		if err := json.Unmarshal([]byte(objectText), &state); err == nil &&
			(len(state.Diff.Files) > 0 || len(state.Diff.Stat.Paths) > 0) {
			return state, nil
		}
		searchOffset = objectOffset + len(objectText)
	}
	return cnbCommitFilesState{}, errors.New("CNB commit 页面中未找到文件变更状态")
}

func mergeCNBChangedFiles(statFiles, detailFiles []cnbChangedFile) []cnbChangedFile {
	result := append([]cnbChangedFile(nil), statFiles...)
	positions := make(map[string]int, len(result))
	for index, file := range result {
		positions[cnbChangedFileKey(file)] = index
	}
	for _, file := range detailFiles {
		key := cnbChangedFileKey(file)
		if position, ok := positions[key]; ok {
			result[position] = file
			continue
		}
		positions[key] = len(result)
		result = append(result, file)
	}
	return result
}

func cnbChangedFileKey(file cnbChangedFile) string {
	return firstNonEmpty(file.Path, file.NewFile.Path, file.OldPath, file.OldFile.Path)
}

func buildCNBFilePatch(file cnbChangedFile) string {
	var builder strings.Builder
	for _, section := range file.Sections {
		for _, line := range section.Lines {
			prefix := line.Prefix
			if prefix == "" {
				switch strings.ToLower(line.Type) {
				case "addition", "add":
					prefix = "+"
				case "deletion", "delete":
					prefix = "-"
				case "context":
					prefix = " "
				}
			}
			builder.WriteString(prefix)
			builder.WriteString(line.Content)
			builder.WriteByte('\n')
		}
	}
	return strings.TrimSuffix(builder.String(), "\n")
}

func filterScriptGitChangedFiles(
	files []providerScriptChangedFile,
	trackedPaths []scriptGitTrackedPath,
) []ScriptGitChangedFile {
	result := make([]ScriptGitChangedFile, 0, len(files))
	for _, file := range files {
		currentRelative, currentShared, currentMatched := matchScriptGitTrackedPath(file.Path, trackedPaths)
		previousRelative, previousShared, previousMatched := matchScriptGitTrackedPath(file.PreviousPath, trackedPaths)
		if !currentMatched && !previousMatched {
			continue
		}

		changed := ScriptGitChangedFile{
			Status:           normalizeScriptGitStatus(file.Status),
			Additions:        file.Additions,
			Deletions:        file.Deletions,
			Binary:           file.Binary,
			SharedDependency: currentShared || previousShared,
			Patch:            file.Patch,
			PatchTruncated:   file.PatchTruncated,
		}
		switch {
		case currentMatched && previousMatched:
			changed.Path = currentRelative
			if previousRelative != currentRelative {
				changed.PreviousPath = previousRelative
			}
		case currentMatched:
			changed.Path = currentRelative
			if strings.TrimSpace(file.PreviousPath) != "" {
				changed.PreviousPath = cleanRepositoryDisplayPath(file.PreviousPath)
			}
		case previousMatched:
			changed.Path = previousRelative
			changed.TargetPath = cleanRepositoryDisplayPath(file.Path)
		}
		result = append(result, changed)
	}
	sort.SliceStable(result, func(left, right int) bool {
		return strings.ToLower(result[left].Path) < strings.ToLower(result[right].Path)
	})
	return result
}

func matchScriptGitTrackedPath(repoPath string, trackedPaths []scriptGitTrackedPath) (string, bool, bool) {
	cleanPath := cleanRepositoryDisplayPath(repoPath)
	for _, trackedPath := range trackedPaths {
		prefix := strings.Trim(path.Clean(trackedPath.Prefix), "/")
		if cleanPath == prefix {
			return path.Base(cleanPath), trackedPath.SharedDependency, true
		}
		if strings.HasPrefix(cleanPath, prefix+"/") {
			return strings.TrimPrefix(cleanPath, prefix+"/"), trackedPath.SharedDependency, true
		}
	}
	return "", false, false
}

func cleanRepositoryDisplayPath(value string) string {
	value = strings.ReplaceAll(strings.TrimSpace(value), `\`, "/")
	value = strings.TrimPrefix(path.Clean("/"+value), "/")
	if value == "." {
		return ""
	}
	return value
}

func normalizeScriptGitStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "add", "added", "new":
		return "added"
	case "delete", "deleted", "removed", "remove":
		return "deleted"
	case "rename", "renamed", "move", "moved":
		return "renamed"
	case "copy", "copied":
		return "copied"
	default:
		return "modified"
	}
}

func truncateWarehouseGitPatch(patch string) (string, bool) {
	runes := []rune(patch)
	if len(runes) <= maxWarehouseGitPatchRunes {
		return patch, false
	}
	return string(runes[:maxWarehouseGitPatchRunes]), true
}

func scriptGitCommitFromProvider(commit GitCommit, files []ScriptGitChangedFile) ScriptGitCommit {
	return ScriptGitCommit{
		SHA:      commit.SHA,
		ShortSHA: commit.ShortSHA,
		Message:  commit.Message,
		Author:   commit.Author,
		Date:     commit.Date,
		HTMLURL:  commit.HTMLURL,
		Files:    files,
	}
}

func getScriptGitBytes(
	ctx context.Context,
	source httpRepoSource,
	requestURL string,
	accept string,
) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "auto-bgi-script-ai")
	request.Header.Set("Accept", accept)

	response, err := source.client().Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("请求失败 %d: %s", response.StatusCode, requestURL)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxScriptGitResponseBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxScriptGitResponseBodyBytes {
		return nil, fmt.Errorf("仓库响应超过 %d 字节限制", maxScriptGitResponseBodyBytes)
	}
	return body, nil
}
