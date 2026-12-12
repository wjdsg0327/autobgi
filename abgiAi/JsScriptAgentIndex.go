package abgiAi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"auto-bgi/config"
	"auto-bgi/warehouse"
	"github.com/cloudwego/eino/components/tool"
	toolutils "github.com/cloudwego/eino/components/tool/utils"
)

const (
	maxScriptAgentReadLines     = 400
	maxScriptAgentReadRunes     = 80000
	maxScriptAgentLineBytes     = 16 * 1024 * 1024
	maxScriptAgentSearchBytes   = 256 * 1024 * 1024
	maxScriptAgentToolFiles     = 500
	maxScriptAgentGitChanges    = 20
	maxScriptAgentGitPatchRunes = 8000
	maxScriptAgentGitTotalRunes = 60000
)

var (
	scriptAgentDotSettingPattern     = regexp.MustCompile(`\bsettings(?:\?\.|\.)([A-Za-z_$][A-Za-z0-9_$]*)`)
	scriptAgentBracketSettingPattern = regexp.MustCompile(
		`\bsettings\s*\[\s*["']([A-Za-z_$][A-Za-z0-9_$]*)["']\s*\]`,
	)
	scriptAgentDynamicBracketPattern = regexp.MustCompile(
		`\bsettings\s*\[\s*([A-Za-z_$][A-Za-z0-9_$]*)\s*\]`,
	)
	scriptAgentDotTemplatePattern = regexp.MustCompile(
		`\bsettings\.([A-Za-z_$][A-Za-z0-9_$]*(?:\$\{[^}\r\n]+\}[A-Za-z0-9_$]*)+)`,
	)
	scriptAgentBracketTemplatePattern = regexp.MustCompile(
		"\\bsettings\\s*\\[\\s*[`\"']([A-Za-z_$][A-Za-z0-9_$]*(?:\\$\\{[^}\\r\\n]+\\}[A-Za-z0-9_$]*)+)[`\"']\\s*\\]",
	)
	scriptAgentTemplateTokenPattern  = regexp.MustCompile(`\$\{[^}]+\}`)
	scriptAgentRunFileLiteralPattern = regexp.MustCompile(
		"(?i)\\bpathingScript\\.runFile\\s*\\(\\s*[\\\"'`]([^\\\"'`]+\\.json)[\\\"'`]",
	)

	scriptAgentSensitiveQuotedPattern = regexp.MustCompile(
		`(?i)(["']?(?:api[_-]?key|access[_-]?token|refresh[_-]?token|token|cookie|password|passwd|secret|authorization|private[_-]?key|webhook(?:url)?)["']?\s*[:=]\s*)(["'])([^"']*)(["'])`,
	)
	scriptAgentSensitivePlainPattern = regexp.MustCompile(
		`(?i)(\b(?:api[_-]?key|access[_-]?token|refresh[_-]?token|token|cookie|password|passwd|secret|authorization|private[_-]?key|webhook(?:url)?)\b\s*[:=]\s*)([^\["'\s,;}\]][^\s,;}\]]*)`,
	)
	scriptAgentSensitiveHeaderPattern = regexp.MustCompile(`(?im)(\b(?:cookie|authorization)\b\s*:\s*)[^\r\n]+`)
	scriptAgentBearerPattern          = regexp.MustCompile(`(?i)(\bbearer\s+)[A-Za-z0-9._~+/=-]+`)
	scriptAgentQuerySecretPattern     = regexp.MustCompile(
		`(?i)([?&](?:key|token|access_token|api_key|secret|signature)=)[^&\s"']+`,
	)
	scriptAgentWindowsAbsPathPattern = regexp.MustCompile(`(?i)\b[A-Z]:[\\/][^\r\n\t"'<>|]+`)
	scriptAgentUNCPathPattern        = regexp.MustCompile(`\\\\[^\\\s]+\\[^\r\n\t"'<>|]+`)

	loadScriptRepositoryChanges = warehouse.ListScriptRepositoryChanges
)

type jsScriptAgentIndex struct {
	ScriptName string
	root       string
	Files      []jsScriptAgentFile `json:"files"`
	byPath     map[string]int

	cacheMu         sync.RWMutex
	overviewCache   *jsScriptAgentOverviewOutput
	settingsCache   *jsScriptAgentSettingsOutput
	gitChangesMu    sync.Mutex
	gitChangesCache *jsScriptAgentGitChangesOutput
}

type jsScriptAgentFile struct {
	Path              string `json:"path"`
	Size              int64  `json:"size"`
	Modified          string `json:"modified,omitempty"`
	Kind              string `json:"kind"`
	Text              bool   `json:"text"`
	ContentExcluded   bool   `json:"contentExcluded"`
	ContentExcludeWhy string `json:"contentExcludeReason,omitempty"`
}

type jsScriptAgentOverviewInput struct{}

type jsScriptAgentOverviewOutput struct {
	ScriptName      string         `json:"scriptName"`
	TotalFiles      int            `json:"totalFiles"`
	TextFiles       int            `json:"textFiles"`
	BinaryFiles     int            `json:"binaryFiles"`
	ContentExcluded int            `json:"contentExcludedFiles"`
	ManifestPath    string         `json:"manifestPath,omitempty"`
	Manifest        map[string]any `json:"manifest,omitempty"`
	ImportantFiles  []string       `json:"importantFiles"`
	Warnings        []string       `json:"warnings,omitempty"`
}

type jsScriptAgentListFilesInput struct {
	Prefix string `json:"prefix" jsonschema:"description=可选的相对目录或文件名前缀，例如 assets/；留空列出整个脚本"`
	Offset int    `json:"offset" jsonschema:"description=分页起点，从 0 开始"`
	Limit  int    `json:"limit" jsonschema:"description=返回数量，默认 200，最大 500"`
}

type jsScriptAgentListFilesOutput struct {
	Total  int                 `json:"total"`
	Offset int                 `json:"offset"`
	Limit  int                 `json:"limit"`
	Files  []jsScriptAgentFile `json:"files"`
}

type jsScriptAgentReadTextInput struct {
	Path      string `json:"path" jsonschema:"required,description=脚本目录内的相对文件路径，必须来自 list_script_files"`
	StartLine int    `json:"startLine" jsonschema:"description=起始行号，从 1 开始，默认 1"`
	MaxLines  int    `json:"maxLines" jsonschema:"description=读取行数，默认 160，最大 400"`
}

type jsScriptAgentReadTextOutput struct {
	Path      string `json:"path"`
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine"`
	Content   string `json:"content"`
	Truncated bool   `json:"truncated"`
}

type jsScriptAgentSearchInput struct {
	Query      string `json:"query" jsonschema:"required,description=要搜索的代码、配置名、错误文本或关键词"`
	PathPrefix string `json:"pathPrefix" jsonschema:"description=可选的相对路径前缀，用于缩小搜索范围"`
	MaxResults int    `json:"maxResults" jsonschema:"description=最大匹配数，默认 40，最大 100"`
}

type jsScriptAgentSearchMatch struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Snippet string `json:"snippet"`
}

type jsScriptAgentSearchOutput struct {
	Query        string                     `json:"query"`
	Matches      []jsScriptAgentSearchMatch `json:"matches"`
	ScannedFiles int                        `json:"scannedFiles"`
	Truncated    bool                       `json:"truncated"`
	Warnings     []string                   `json:"warnings,omitempty"`
}

type jsScriptAgentSettingsInput struct{}

type jsScriptAgentCodeEvidence struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Snippet string `json:"snippet"`
}

type jsScriptAgentSetting struct {
	Name              string                      `json:"name"`
	Type              string                      `json:"type,omitempty"`
	Label             string                      `json:"label,omitempty"`
	Description       string                      `json:"description,omitempty"`
	Default           any                         `json:"default,omitempty"`
	Options           []any                       `json:"options,omitempty"`
	References        []jsScriptAgentCodeEvidence `json:"references,omitempty"`
	DeclaredButUnused bool                        `json:"declaredButUnused"`
}

type jsScriptAgentUndeclaredSetting struct {
	Name       string                      `json:"name"`
	References []jsScriptAgentCodeEvidence `json:"references"`
}

type jsScriptAgentDynamicSetting struct {
	Pattern        string                      `json:"pattern"`
	MatchedNames   []string                    `json:"matchedNames,omitempty"`
	References     []jsScriptAgentCodeEvidence `json:"references"`
	UnresolvedNote string                      `json:"unresolvedNote,omitempty"`
}

type jsScriptAgentSettingsOutput struct {
	SettingsPath        string                           `json:"settingsPath,omitempty"`
	Settings            []jsScriptAgentSetting           `json:"settings"`
	UndeclaredCodeUsage []jsScriptAgentUndeclaredSetting `json:"undeclaredCodeUsage,omitempty"`
	DynamicUsage        []jsScriptAgentDynamicSetting    `json:"dynamicUsage,omitempty"`
	Warnings            []string                         `json:"warnings,omitempty"`
}

type jsScriptAgentGitChangesInput struct {
	Limit int `json:"limit" jsonschema:"description=返回最近提交数量，默认 10，最大 20"`
}

type jsScriptAgentGitChangedFile struct {
	Path                 string `json:"path"`
	PreviousPath         string `json:"previousPath,omitempty"`
	TargetPath           string `json:"targetPath,omitempty"`
	Status               string `json:"status"`
	Additions            int    `json:"additions,omitempty"`
	Deletions            int    `json:"deletions,omitempty"`
	SharedDependency     bool   `json:"sharedDependency"`
	Patch                string `json:"patch,omitempty"`
	PatchTruncated       bool   `json:"patchTruncated"`
	ContentExcluded      bool   `json:"contentExcluded"`
	ContentExcludeReason string `json:"contentExcludeReason,omitempty"`
}

type jsScriptAgentGitCommit struct {
	SHA      string                        `json:"sha"`
	ShortSHA string                        `json:"shortSha"`
	Message  string                        `json:"message"`
	Author   string                        `json:"author"`
	Date     string                        `json:"date"`
	HTMLURL  string                        `json:"htmlUrl"`
	Files    []jsScriptAgentGitChangedFile `json:"files"`
}

type jsScriptAgentGitChangesOutput struct {
	ScriptName string                   `json:"scriptName"`
	Source     string                   `json:"source"`
	RepoURL    string                   `json:"repoUrl"`
	Branch     string                   `json:"branch"`
	RepoPath   string                   `json:"repoPath"`
	Commits    []jsScriptAgentGitCommit `json:"commits"`
	Warnings   []string                 `json:"warnings,omitempty"`
}

func buildJsScriptAgentIndex(scriptName string) (*jsScriptAgentIndex, error) {
	betterGIRoot := strings.TrimSpace(config.Cfg.BetterGIAddress)
	if betterGIRoot == "" {
		return nil, errors.New("BetterGIAddress 为空，无法定位脚本目录")
	}
	return buildJsScriptAgentIndexAt(filepath.Join(betterGIRoot, "User", "JsScript"), scriptName)
}

func buildJsScriptAgentIndexAt(scriptsRoot, scriptName string) (*jsScriptAgentIndex, error) {
	if err := validateJsScriptAgentName(scriptName); err != nil {
		return nil, err
	}

	scriptsRoot = filepath.Clean(scriptsRoot)
	rootInfo, err := os.Lstat(scriptsRoot)
	if err != nil {
		return nil, errors.New("BetterGI 的 User/JsScript 目录不存在")
	}
	if rootInfo.Mode()&os.ModeSymlink != 0 || !rootInfo.IsDir() {
		return nil, errors.New("BetterGI 的 User/JsScript 路径必须是真实目录，不能是符号链接")
	}

	scriptRoot := filepath.Join(scriptsRoot, scriptName)
	if !pathContainedBy(scriptsRoot, scriptRoot) {
		return nil, errors.New("脚本目录超出 BetterGI/User/JsScript 安全范围")
	}

	info, err := os.Lstat(scriptRoot)
	if err != nil {
		return nil, fmt.Errorf("脚本 %q 的本地目录不存在", scriptName)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("脚本目录不能是符号链接")
	}
	if !info.IsDir() {
		return nil, errors.New("脚本路径不是目录")
	}

	index := &jsScriptAgentIndex{
		ScriptName: scriptName,
		root:       scriptRoot,
		Files:      make([]jsScriptAgentFile, 0, 64),
		byPath:     make(map[string]int),
	}

	err = filepath.WalkDir(scriptRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("无法访问脚本中的文件")
		}
		if path == scriptRoot || entry.IsDir() {
			return nil
		}

		rel, relErr := filepath.Rel(scriptRoot, path)
		if relErr != nil || !pathContainedBy(scriptRoot, path) {
			return errors.New("脚本文件超出安全范围")
		}
		rel = filepath.ToSlash(rel)

		entryInfo, infoErr := entry.Info()
		if infoErr != nil {
			return fmt.Errorf("无法读取脚本文件信息: %s", rel)
		}

		file := jsScriptAgentFile{
			Path:     rel,
			Size:     entryInfo.Size(),
			Modified: entryInfo.ModTime().Format(time.RFC3339),
			Kind:     "pending",
		}

		switch {
		case entryInfo.Mode()&os.ModeSymlink != 0:
			file.Kind = "symlink"
			file.ContentExcluded = true
			file.ContentExcludeWhy = "符号链接仅列出，不跟随也不读取"
		case isScriptAgentExcludedDirectoryPath(rel):
			file.Kind = "excluded-content"
			file.ContentExcluded = true
			file.ContentExcludeWhy = "生成目录内容仅列出"
		case isScriptAgentRouteJSON(rel):
			file.Kind = "route-json"
			file.ContentExcluded = true
			file.ContentExcludeWhy = "地图追踪路线 JSON 仅列出，禁止读取"
		case isKnownBinaryExtension(strings.ToLower(filepath.Ext(rel))):
			file.Kind = "binary"
		case isScriptAgentCodeExtension(rel):
			text, textErr := isUTF8TextFile(path, entryInfo.Size())
			if textErr != nil {
				return fmt.Errorf("无法检查脚本代码文件: %s", rel)
			}
			file.Text = text
			if text {
				file.Kind = "text"
			} else {
				file.Kind = "binary"
			}
		default:
		}

		index.byPath[indexPathKey(rel)] = len(index.Files)
		index.Files = append(index.Files, file)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("建立脚本文件索引失败: %w", err)
	}
	index.markLiteralRouteJSONReferences()
	if err := index.classifyDeferredTextFiles(); err != nil {
		return nil, err
	}

	sort.Slice(index.Files, func(i, j int) bool {
		return strings.ToLower(index.Files[i].Path) < strings.ToLower(index.Files[j].Path)
	})
	index.byPath = make(map[string]int, len(index.Files))
	for i := range index.Files {
		index.byPath[indexPathKey(index.Files[i].Path)] = i
	}
	return index, nil
}

func (index *jsScriptAgentIndex) classifyDeferredTextFiles() error {
	for i := range index.Files {
		file := &index.Files[i]
		if file.Kind != "pending" {
			continue
		}
		target := filepath.Join(index.root, filepath.FromSlash(file.Path))
		text, err := isUTF8TextFile(target, file.Size)
		if err != nil {
			return fmt.Errorf("无法检查脚本文件: %s", file.Path)
		}
		file.Text = text
		if text {
			file.Kind = "text"
		} else {
			file.Kind = "binary"
		}
	}
	return nil
}

func (index *jsScriptAgentIndex) markLiteralRouteJSONReferences() {
	for i := range index.Files {
		file := &index.Files[i]
		if file.ContentExcluded || !file.Text || !isScriptAgentCodeExtension(file.Path) {
			continue
		}

		handle, err := index.openIndexedTextFile(file)
		if err != nil {
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(handle, 16*1024*1024))
		handle.Close()
		if readErr != nil {
			continue
		}

		for _, match := range scriptAgentRunFileLiteralPattern.FindAllStringSubmatch(string(data), -1) {
			if len(match) < 2 {
				continue
			}
			relativePath, normalizeErr := normalizeScriptAgentRelativePath(match[1], false)
			if normalizeErr != nil {
				continue
			}
			position, ok := index.byPath[indexPathKey(relativePath)]
			if !ok || !strings.EqualFold(filepath.Ext(index.Files[position].Path), ".json") {
				continue
			}
			target := &index.Files[position]
			target.Text = false
			target.Kind = "route-json"
			target.ContentExcluded = true
			target.ContentExcludeWhy = "地图追踪路线 JSON 仅列出，禁止读取"
		}
	}
}

func validateJsScriptAgentName(scriptName string) error {
	if strings.TrimSpace(scriptName) == "" {
		return errors.New("scriptName 不能为空")
	}
	if scriptName != strings.TrimSpace(scriptName) {
		return errors.New("scriptName 不能包含首尾空白")
	}
	if len([]rune(scriptName)) > 160 {
		return errors.New("scriptName 过长")
	}
	if strings.Contains(scriptName, "..") {
		return errors.New("scriptName 不能包含 ..")
	}
	if strings.ContainsAny(scriptName, `/\`) {
		return errors.New("scriptName 不能包含路径分隔符")
	}
	if filepath.IsAbs(scriptName) || filepath.VolumeName(scriptName) != "" || scriptName == "." {
		return errors.New("scriptName 必须是单个脚本目录名")
	}
	if strings.IndexFunc(scriptName, unicode.IsControl) >= 0 {
		return errors.New("scriptName 不能包含控制字符")
	}
	return nil
}

func pathContainedBy(root, target string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(target))
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func normalizeScriptAgentRelativePath(value string, allowEmpty bool) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		if allowEmpty {
			return "", nil
		}
		return "", errors.New("相对文件路径不能为空")
	}
	value = strings.ReplaceAll(value, `\`, "/")
	if strings.HasPrefix(value, "/") || filepath.IsAbs(filepath.FromSlash(value)) || filepath.VolumeName(value) != "" {
		return "", errors.New("只能使用脚本目录内的相对路径")
	}
	for _, part := range strings.Split(value, "/") {
		if part == ".." {
			return "", errors.New("相对路径不能包含 ..")
		}
	}
	cleaned := filepath.ToSlash(filepath.Clean(filepath.FromSlash(value)))
	if cleaned == "." {
		if allowEmpty {
			return "", nil
		}
		return "", errors.New("相对文件路径不能为空")
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", errors.New("相对路径超出脚本目录")
	}
	return cleaned, nil
}

func indexPathKey(path string) string {
	return strings.ToLower(filepath.ToSlash(path))
}

func isScriptAgentExcludedDirectoryPath(rel string) bool {
	parts := strings.Split(strings.ToLower(filepath.ToSlash(rel)), "/")
	for _, part := range parts[:maxInt(0, len(parts)-1)] {
		switch part {
		case ".git", "node_modules", "webview2data":
			return true
		}
	}
	return false
}

func isScriptAgentRouteJSON(rel string) bool {
	if !strings.EqualFold(filepath.Ext(rel), ".json") {
		return false
	}

	lower := strings.ToLower(filepath.ToSlash(rel))
	parts := strings.Split(lower, "/")
	for _, part := range parts[:maxInt(0, len(parts)-1)] {
		if part == "pathing" || part == "paths" || strings.Contains(part, "pathing") ||
			strings.Contains(part, "artifactspath") || strings.Contains(part, "autopath") || strings.Contains(part, "gotoboss") ||
			part == "route" || part == "routes" || strings.Contains(part, "tracking") ||
			strings.Contains(part, "maptrack") || strings.Contains(part, "路线") || strings.Contains(part, "路径") ||
			strings.Contains(part, "地图追踪") || part == "矿物" {
			return true
		}
	}

	base := strings.TrimSuffix(filepath.Base(lower), filepath.Ext(lower))
	return strings.Contains(base, "pathing") || strings.Contains(base, "route") ||
		strings.Contains(base, "maptrack") || strings.Contains(base, "地图追踪") ||
		strings.Contains(base, "追踪路线") || strings.Contains(base, "路径") || strings.HasSuffix(base, "路线") ||
		strings.HasSuffix(base, "前往") || strings.Contains(base, "传送") || strings.Contains(base, "滚轮") ||
		strings.HasPrefix(base, "调为白天") || strings.HasPrefix(base, "调为夜晚") ||
		strings.HasPrefix(base, "强制黑") || strings.HasPrefix(base, "强制白")
}

func isUTF8TextFile(path string, size int64) (bool, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if isKnownBinaryExtension(ext) {
		return false, nil
	}

	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer file.Close()

	const sampleSize = 64 * 1024
	sample := make([]byte, sampleSize)
	n, readErr := file.Read(sample)
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		return false, readErr
	}
	sample = sample[:n]
	if len(sample) == 0 {
		return isKnownTextExtension(ext) || size == 0, nil
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return false, nil
	}

	validSample := sample
	if size > int64(n) {
		for trim := 0; trim <= 3 && len(validSample) > 0; trim++ {
			if utf8.Valid(validSample) {
				return true, nil
			}
			validSample = validSample[:len(validSample)-1]
		}
		return false, nil
	}
	return utf8.Valid(sample), nil
}

func isKnownTextExtension(ext string) bool {
	switch strings.ToLower(ext) {
	case ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".json", ".json5", ".md", ".txt", ".log",
		".yaml", ".yml", ".toml", ".ini", ".cfg", ".conf", ".csv", ".xml", ".html", ".css", ".scss",
		".py", ".lua", ".go", ".cs", ".java", ".properties", ".env", ".bat", ".cmd", ".ps1", ".sh":
		return true
	default:
		return false
	}
}

func isKnownBinaryExtension(ext string) bool {
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".ico", ".svgz", ".pdf", ".zip", ".7z", ".rar",
		".gz", ".tar", ".db", ".sqlite", ".sqlite3", ".dll", ".exe", ".bin", ".dat", ".mp3", ".wav", ".ogg",
		".mp4", ".avi", ".mov", ".webm", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".woff", ".woff2", ".ttf", ".otf":
		return true
	default:
		return false
	}
}

func (index *jsScriptAgentIndex) fileByRelativePath(path string) (*jsScriptAgentFile, error) {
	normalized, err := normalizeScriptAgentRelativePath(path, false)
	if err != nil {
		return nil, err
	}
	position, ok := index.byPath[indexPathKey(normalized)]
	if !ok {
		return nil, fmt.Errorf("脚本中不存在文件 %q", normalized)
	}
	return &index.Files[position], nil
}

func (index *jsScriptAgentIndex) openIndexedTextFile(file *jsScriptAgentFile) (*os.File, error) {
	if file == nil {
		return nil, errors.New("文件信息为空")
	}
	if file.ContentExcluded {
		return nil, fmt.Errorf("%s：%s", file.Path, file.ContentExcludeWhy)
	}
	if !file.Text {
		return nil, fmt.Errorf("%s 不是可读取的 UTF-8 文本文件", file.Path)
	}
	rootInfo, err := os.Lstat(index.root)
	if err != nil || !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("脚本目录已失效或被替换为符号链接")
	}

	target := filepath.Join(index.root, filepath.FromSlash(file.Path))
	if !pathContainedBy(index.root, target) {
		return nil, errors.New("文件超出脚本目录安全范围")
	}
	current := index.root
	for _, part := range strings.Split(file.Path, "/") {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return nil, fmt.Errorf("文件已不存在: %s", file.Path)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("拒绝读取符号链接: %s", file.Path)
		}
	}

	handle, err := os.Open(target)
	if err != nil {
		return nil, fmt.Errorf("无法读取文件: %s", file.Path)
	}
	return handle, nil
}

func (index *jsScriptAgentIndex) readWholeTextRaw(path string, maxBytes int64) (string, error) {
	file, err := index.fileByRelativePath(path)
	if err != nil {
		return "", err
	}
	handle, err := index.openIndexedTextFile(file)
	if err != nil {
		return "", err
	}
	defer handle.Close()

	data, err := io.ReadAll(io.LimitReader(handle, maxBytes+1))
	if err != nil {
		return "", fmt.Errorf("读取文件失败: %s", file.Path)
	}
	if int64(len(data)) > maxBytes {
		return "", fmt.Errorf("文件 %s 过大，请使用 read_script_text 分段读取", file.Path)
	}
	if !utf8.Valid(data) {
		return "", fmt.Errorf("文件 %s 不是有效 UTF-8 文本", file.Path)
	}
	return string(data), nil
}

func (index *jsScriptAgentIndex) readWholeText(path string, maxBytes int64) (string, error) {
	content, err := index.readWholeTextRaw(path, maxBytes)
	if err != nil {
		return "", err
	}
	return redactScriptAgentSensitiveText(content), nil
}

func buildJsScriptAgentTools(index *jsScriptAgentIndex) ([]tool.BaseTool, error) {
	overviewTool, err := toolutils.InferTool(
		"get_script_overview",
		"获取当前脚本的文件统计、manifest 和重要文件。开始分析脚本用途、入口、配置或教程前优先调用；返回内容只含相对路径",
		func(ctx context.Context, _ *jsScriptAgentOverviewInput) (*jsScriptAgentOverviewOutput, error) {
			return index.overview()
		},
	)
	if err != nil {
		return nil, fmt.Errorf("创建 get_script_overview 工具失败: %w", err)
	}

	listTool, err := toolutils.InferTool(
		"list_script_files",
		"分页列出当前脚本目录的完整文件清单。地图追踪路线 JSON、二进制和排除目录内容也会列出，但不会被任何工具读取",
		func(ctx context.Context, input *jsScriptAgentListFilesInput) (*jsScriptAgentListFilesOutput, error) {
			return index.listFiles(input)
		},
	)
	if err != nil {
		return nil, fmt.Errorf("创建 list_script_files 工具失败: %w", err)
	}

	readTool, err := toolutils.InferTool(
		"read_script_text",
		"按行读取当前脚本中的 UTF-8 文本文件，适合查看源码、README、manifest、配置和日志。只能读取 list_script_files 标记为 text 且未排除的文件",
		func(ctx context.Context, input *jsScriptAgentReadTextInput) (*jsScriptAgentReadTextOutput, error) {
			return index.readText(ctx, input)
		},
	)
	if err != nil {
		return nil, fmt.Errorf("创建 read_script_text 工具失败: %w", err)
	}

	searchTool, err := toolutils.InferTool(
		"search_script_text",
		"在当前脚本全部可读 UTF-8 文本中搜索关键词，并返回相对路径、行号和脱敏片段。适合定位配置用途、函数、错误信息和调用关系",
		func(ctx context.Context, input *jsScriptAgentSearchInput) (*jsScriptAgentSearchOutput, error) {
			return index.searchText(ctx, input)
		},
	)
	if err != nil {
		return nil, fmt.Errorf("创建 search_script_text 工具失败: %w", err)
	}

	settingsTool, err := toolutils.InferTool(
		"analyze_script_settings",
		"完整解析 manifest.settings_ui 指向的配置列表，并关联 settings.foo、settings['foo']、模板字符串和动态下标代码引用。回答怎么配置、配置列表及每项作用时必须调用",
		func(ctx context.Context, _ *jsScriptAgentSettingsInput) (*jsScriptAgentSettingsOutput, error) {
			return index.analyzeSettings(ctx)
		},
	)
	if err != nil {
		return nil, fmt.Errorf("创建 analyze_script_settings 工具失败: %w", err)
	}

	gitChangesTool, err := toolutils.InferTool(
		"get_script_git_changes",
		"查询配置的脚本 Git 仓库中最近影响当前脚本目录的提交、变更文件和受限代码 diff。回答更新记录、最近修改、changelog、改了什么时必须调用；不能查询任意仓库或路径",
		func(ctx context.Context, input *jsScriptAgentGitChangesInput) (*jsScriptAgentGitChangesOutput, error) {
			return index.gitChanges(ctx, input)
		},
	)
	if err != nil {
		return nil, fmt.Errorf("创建 get_script_git_changes 工具失败: %w", err)
	}

	return []tool.BaseTool{overviewTool, listTool, readTool, searchTool, settingsTool, gitChangesTool}, nil
}

func (index *jsScriptAgentIndex) overview() (*jsScriptAgentOverviewOutput, error) {
	index.cacheMu.Lock()
	defer index.cacheMu.Unlock()
	if index.overviewCache != nil {
		return index.overviewCache, nil
	}

	result, err := index.buildOverview()
	if err != nil {
		return nil, err
	}
	index.overviewCache = result
	return result, nil
}

func (index *jsScriptAgentIndex) buildOverview() (*jsScriptAgentOverviewOutput, error) {
	result := &jsScriptAgentOverviewOutput{
		ScriptName:     index.ScriptName,
		TotalFiles:     len(index.Files),
		ImportantFiles: make([]string, 0, 12),
	}

	for _, file := range index.Files {
		switch {
		case file.ContentExcluded:
			result.ContentExcluded++
		case file.Text:
			result.TextFiles++
		default:
			result.BinaryFiles++
		}
		lowerBase := strings.ToLower(filepath.Base(file.Path))
		if lowerBase == "manifest.json" || lowerBase == "readme.md" || lowerBase == "main.js" ||
			lowerBase == "settings.json" || lowerBase == "settings_ui.json" {
			result.ImportantFiles = append(result.ImportantFiles, file.Path)
		}
	}

	manifestFile := index.findFileByBaseName("manifest.json")
	if manifestFile == nil {
		result.Warnings = append(result.Warnings, "没有找到 manifest.json")
		return result, nil
	}
	result.ManifestPath = manifestFile.Path
	content, err := index.readWholeTextRaw(manifestFile.Path, 1024*1024)
	if err != nil {
		result.Warnings = append(result.Warnings, err.Error())
		return result, nil
	}
	var manifest map[string]any
	if err := decodeLooseJSON([]byte(content), &manifest); err != nil {
		result.Warnings = append(result.Warnings, "manifest.json 解析失败: "+err.Error())
		return result, nil
	}
	result.Manifest = redactScriptAgentJSON(manifest, "").(map[string]any)
	return result, nil
}

func (index *jsScriptAgentIndex) listFiles(input *jsScriptAgentListFilesInput) (*jsScriptAgentListFilesOutput, error) {
	if input == nil {
		input = &jsScriptAgentListFilesInput{}
	}
	prefix, err := normalizeScriptAgentRelativePath(input.Prefix, true)
	if err != nil {
		return nil, err
	}
	limit := input.Limit
	if limit <= 0 {
		limit = 200
	}
	if limit > maxScriptAgentToolFiles {
		limit = maxScriptAgentToolFiles
	}
	offset := input.Offset
	if offset < 0 {
		return nil, errors.New("offset 不能小于 0")
	}

	matched := make([]jsScriptAgentFile, 0, len(index.Files))
	for _, file := range index.Files {
		if prefix == "" || strings.HasPrefix(strings.ToLower(file.Path), strings.ToLower(prefix)) {
			matched = append(matched, file)
		}
	}
	if offset > len(matched) {
		offset = len(matched)
	}
	end := minInt(len(matched), offset+limit)
	return &jsScriptAgentListFilesOutput{
		Total:  len(matched),
		Offset: offset,
		Limit:  limit,
		Files:  append([]jsScriptAgentFile(nil), matched[offset:end]...),
	}, nil
}

func (index *jsScriptAgentIndex) readText(ctx context.Context, input *jsScriptAgentReadTextInput) (*jsScriptAgentReadTextOutput, error) {
	if input == nil {
		return nil, errors.New("读取参数不能为空")
	}
	file, err := index.fileByRelativePath(input.Path)
	if err != nil {
		return nil, err
	}
	startLine := input.StartLine
	if startLine <= 0 {
		startLine = 1
	}
	maxLines := input.MaxLines
	if maxLines <= 0 {
		maxLines = 160
	}
	if maxLines > maxScriptAgentReadLines {
		maxLines = maxScriptAgentReadLines
	}

	handle, err := index.openIndexedTextFile(file)
	if err != nil {
		return nil, err
	}
	defer handle.Close()

	scanner := bufio.NewScanner(handle)
	scanner.Buffer(make([]byte, 64*1024), maxScriptAgentLineBytes)
	var builder strings.Builder
	readRunes := 0
	lineNumber := 0
	readLines := 0
	lastLine := startLine - 1
	truncated := false
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		lineNumber++
		if lineNumber < startLine {
			continue
		}
		if readLines >= maxLines {
			truncated = true
			break
		}
		line := redactScriptAgentSensitiveText(scanner.Text())
		candidate := fmt.Sprintf("%d: %s\n", lineNumber, line)
		candidateRunes := len([]rune(candidate))
		if readRunes+candidateRunes > maxScriptAgentReadRunes {
			truncated = true
			break
		}
		builder.WriteString(candidate)
		readRunes += candidateRunes
		readLines++
		lastLine = lineNumber
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取 %s 失败，可能存在超长单行", file.Path)
	}

	return &jsScriptAgentReadTextOutput{
		Path:      file.Path,
		StartLine: startLine,
		EndLine:   lastLine,
		Content:   strings.TrimSuffix(builder.String(), "\n"),
		Truncated: truncated,
	}, nil
}

func (index *jsScriptAgentIndex) searchText(ctx context.Context, input *jsScriptAgentSearchInput) (*jsScriptAgentSearchOutput, error) {
	if input == nil || strings.TrimSpace(input.Query) == "" {
		return nil, errors.New("搜索关键词不能为空")
	}
	query := strings.TrimSpace(input.Query)
	if len([]rune(query)) > 300 {
		return nil, errors.New("搜索关键词过长")
	}
	prefix, err := normalizeScriptAgentRelativePath(input.PathPrefix, true)
	if err != nil {
		return nil, err
	}
	maxResults := input.MaxResults
	if maxResults <= 0 {
		maxResults = 40
	}
	if maxResults > 100 {
		maxResults = 100
	}

	result := &jsScriptAgentSearchOutput{Query: query, Matches: make([]jsScriptAgentSearchMatch, 0, maxResults)}
	lowerQuery := strings.ToLower(query)
	var scannedBytes int64
	for i := range index.Files {
		file := &index.Files[i]
		if file.ContentExcluded || !file.Text || (prefix != "" && !strings.HasPrefix(strings.ToLower(file.Path), strings.ToLower(prefix))) {
			continue
		}
		if scannedBytes >= maxScriptAgentSearchBytes {
			result.Truncated = true
			result.Warnings = append(result.Warnings, "已达到单次搜索内容预算，请用 pathPrefix 缩小范围")
			break
		}

		handle, openErr := index.openIndexedTextFile(file)
		if openErr != nil {
			result.Warnings = append(result.Warnings, openErr.Error())
			continue
		}
		result.ScannedFiles++
		scanner := bufio.NewScanner(handle)
		scanner.Buffer(make([]byte, 64*1024), maxScriptAgentLineBytes)
		lineNumber := 0
		for scanner.Scan() {
			if err := ctx.Err(); err != nil {
				handle.Close()
				return nil, err
			}
			lineNumber++
			line := scanner.Text()
			scannedBytes += int64(len(line) + 1)
			if strings.Contains(strings.ToLower(line), lowerQuery) {
				result.Matches = append(result.Matches, jsScriptAgentSearchMatch{
					Path:    file.Path,
					Line:    lineNumber,
					Snippet: truncateScriptAgentLine(redactScriptAgentSensitiveText(strings.TrimSpace(line)), 600),
				})
				if len(result.Matches) >= maxResults {
					result.Truncated = true
					handle.Close()
					return result, nil
				}
			}
			if scannedBytes >= maxScriptAgentSearchBytes {
				result.Truncated = true
				break
			}
		}
		if scanErr := scanner.Err(); scanErr != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("跳过存在超长单行的文件: %s", file.Path))
		}
		handle.Close()
	}
	return result, nil
}

func (index *jsScriptAgentIndex) analyzeSettings(ctx context.Context) (*jsScriptAgentSettingsOutput, error) {
	index.cacheMu.Lock()
	defer index.cacheMu.Unlock()
	if index.settingsCache != nil {
		return index.settingsCache, nil
	}

	result, err := index.analyzeSettingsUncached(ctx)
	if err != nil {
		return nil, err
	}
	index.settingsCache = result
	return result, nil
}

func (index *jsScriptAgentIndex) analyzeSettingsUncached(ctx context.Context) (*jsScriptAgentSettingsOutput, error) {
	result := &jsScriptAgentSettingsOutput{Settings: make([]jsScriptAgentSetting, 0)}
	settingsPath, warnings := index.resolveSettingsUIPath()
	result.Warnings = append(result.Warnings, warnings...)
	if settingsPath == "" {
		result.Warnings = append(result.Warnings, "manifest 未声明 settings_ui，且没有找到 settings.json/settings_ui.json")
		return result, nil
	}
	result.SettingsPath = settingsPath

	content, err := index.readWholeTextRaw(settingsPath, 8*1024*1024)
	if err != nil {
		return nil, err
	}
	var root any
	if err := decodeLooseJSON([]byte(content), &root); err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", settingsPath, err)
	}
	collectScriptAgentSettings(root, &result.Settings)
	if len(result.Settings) == 0 {
		result.Warnings = append(result.Warnings, "配置文件中没有识别到带 name 的配置控件")
	}

	directRefs, dynamicRefs, scanWarnings, err := index.collectSettingReferences(ctx)
	if err != nil {
		return nil, err
	}
	result.Warnings = append(result.Warnings, scanWarnings...)

	declared := make(map[string]int, len(result.Settings))
	for i := range result.Settings {
		declared[result.Settings[i].Name] = i
	}
	for name, refs := range directRefs {
		if position, ok := declared[name]; ok {
			result.Settings[position].References = refs
			continue
		}
		result.UndeclaredCodeUsage = append(result.UndeclaredCodeUsage, jsScriptAgentUndeclaredSetting{Name: name, References: refs})
	}

	for i := range dynamicRefs {
		for name, position := range declared {
			if dynamicSettingPatternMatches(dynamicRefs[i].Pattern, name) {
				dynamicRefs[i].MatchedNames = append(dynamicRefs[i].MatchedNames, name)
				result.Settings[position].References = mergeScriptAgentEvidence(result.Settings[position].References, dynamicRefs[i].References)
			}
		}
		sort.Strings(dynamicRefs[i].MatchedNames)
		if len(dynamicRefs[i].MatchedNames) == 0 {
			dynamicRefs[i].UnresolvedNote = "动态配置名无法静态对应到已声明配置，需要结合生成变量的代码继续分析"
		}
	}
	result.DynamicUsage = dynamicRefs

	for i := range result.Settings {
		result.Settings[i].DeclaredButUnused = len(result.Settings[i].References) == 0
		result.Settings[i].Default = redactScriptAgentJSON(result.Settings[i].Default, result.Settings[i].Name)
		for optionIndex := range result.Settings[i].Options {
			result.Settings[i].Options[optionIndex] = redactScriptAgentJSON(result.Settings[i].Options[optionIndex], result.Settings[i].Name)
		}
	}
	sort.Slice(result.UndeclaredCodeUsage, func(i, j int) bool {
		return result.UndeclaredCodeUsage[i].Name < result.UndeclaredCodeUsage[j].Name
	})
	return result, nil
}

func (index *jsScriptAgentIndex) gitChanges(
	ctx context.Context,
	input *jsScriptAgentGitChangesInput,
) (*jsScriptAgentGitChangesOutput, error) {
	limit := 10
	if input != nil && input.Limit > 0 {
		limit = input.Limit
	}
	if limit > maxScriptAgentGitChanges {
		limit = maxScriptAgentGitChanges
	}

	index.cacheMu.RLock()
	cached := index.gitChangesCache
	index.cacheMu.RUnlock()
	if cached != nil {
		return sliceScriptAgentGitChanges(cached, limit), nil
	}

	index.gitChangesMu.Lock()
	defer index.gitChangesMu.Unlock()
	index.cacheMu.RLock()
	cached = index.gitChangesCache
	index.cacheMu.RUnlock()
	if cached != nil {
		return sliceScriptAgentGitChanges(cached, limit), nil
	}

	changes, err := loadScriptRepositoryChanges(ctx, index.ScriptName, maxScriptAgentGitChanges)
	if err != nil {
		return nil, err
	}
	result := index.buildJsScriptAgentGitChangesOutput(changes)
	index.cacheMu.Lock()
	index.gitChangesCache = result
	index.cacheMu.Unlock()
	return sliceScriptAgentGitChanges(result, limit), nil
}

func sliceScriptAgentGitChanges(
	result *jsScriptAgentGitChangesOutput,
	limit int,
) *jsScriptAgentGitChangesOutput {
	if result == nil {
		return nil
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > len(result.Commits) {
		limit = len(result.Commits)
	}
	copyResult := *result
	copyResult.Commits = append([]jsScriptAgentGitCommit(nil), result.Commits[:limit]...)
	copyResult.Warnings = append([]string(nil), result.Warnings...)
	return &copyResult
}

func (index *jsScriptAgentIndex) buildJsScriptAgentGitChangesOutput(changes warehouse.ScriptGitChangeResponse) *jsScriptAgentGitChangesOutput {
	result := &jsScriptAgentGitChangesOutput{
		ScriptName: changes.ScriptName,
		Source:     changes.Source,
		RepoURL:    changes.RepoURL,
		Branch:     changes.Branch,
		RepoPath:   changes.RepoPath,
		Commits:    make([]jsScriptAgentGitCommit, 0, len(changes.Commits)),
		Warnings:   make([]string, 0, len(changes.Warnings)+1),
	}
	for _, warning := range changes.Warnings {
		result.Warnings = append(result.Warnings, redactScriptAgentSensitiveText(warning))
	}

	totalPatchRunes := 0
	budgetWarningAdded := false
	for _, commit := range changes.Commits {
		converted := jsScriptAgentGitCommit{
			SHA:      commit.SHA,
			ShortSHA: commit.ShortSHA,
			Message:  redactScriptAgentSensitiveText(commit.Message),
			Author:   redactScriptAgentSensitiveText(commit.Author),
			Date:     commit.Date,
			HTMLURL:  commit.HTMLURL,
			Files:    make([]jsScriptAgentGitChangedFile, 0, len(commit.Files)),
		}
		for _, file := range commit.Files {
			convertedFile := jsScriptAgentGitChangedFile{
				Path:             file.Path,
				PreviousPath:     file.PreviousPath,
				TargetPath:       file.TargetPath,
				Status:           file.Status,
				Additions:        file.Additions,
				Deletions:        file.Deletions,
				SharedDependency: file.SharedDependency,
				PatchTruncated:   file.PatchTruncated,
			}
			if reason := index.scriptAgentGitPatchExcludeReason(file); reason != "" {
				convertedFile.ContentExcluded = true
				convertedFile.ContentExcludeReason = reason
				converted.Files = append(converted.Files, convertedFile)
				continue
			}
			if strings.TrimSpace(file.Patch) == "" {
				converted.Files = append(converted.Files, convertedFile)
				continue
			}

			patch := redactScriptAgentSensitiveText(file.Patch)
			patchRunes := []rune(patch)
			if len(patchRunes) > maxScriptAgentGitPatchRunes {
				patchRunes = patchRunes[:maxScriptAgentGitPatchRunes]
				convertedFile.PatchTruncated = true
			}
			remaining := maxScriptAgentGitTotalRunes - totalPatchRunes
			if remaining <= 0 {
				convertedFile.ContentExcluded = true
				convertedFile.ContentExcludeReason = "本次 Git 代码 diff 已达到总内容上限，仅保留文件记录"
				if !budgetWarningAdded {
					result.Warnings = append(result.Warnings, "Git 代码 diff 已达到总内容上限，后续文件仅列出名称")
					budgetWarningAdded = true
				}
				converted.Files = append(converted.Files, convertedFile)
				continue
			}
			if len(patchRunes) > remaining {
				patchRunes = patchRunes[:remaining]
				convertedFile.PatchTruncated = true
			}
			convertedFile.Patch = string(patchRunes)
			totalPatchRunes += len(patchRunes)
			converted.Files = append(converted.Files, convertedFile)
		}
		result.Commits = append(result.Commits, converted)
	}
	return result
}

func (index *jsScriptAgentIndex) scriptAgentGitPatchExcludeReason(file warehouse.ScriptGitChangedFile) string {
	paths := []string{file.Path, file.PreviousPath, file.TargetPath}
	if file.Binary {
		return "二进制文件只列出变更记录，禁止读取 diff"
	}
	for _, filePath := range paths {
		if filePath == "" {
			continue
		}
		if indexedFile, err := index.fileByRelativePath(filePath); err == nil {
			if indexedFile.ContentExcluded {
				return indexedFile.ContentExcludeWhy + "，Git 变更只保留文件记录"
			}
			if !indexedFile.Text {
				return "本地索引将该文件识别为非文本内容，只列出 Git 变更记录"
			}
		}
		if isScriptAgentRouteJSON(filePath) {
			return "地图追踪路线 JSON 只列出变更记录，禁止读取 diff"
		}
		if isScriptAgentExcludedDirectoryPath(filePath) {
			return "排除目录中的文件只列出变更记录，禁止读取 diff"
		}
		if isKnownBinaryExtension(filepath.Ext(filePath)) {
			return "已知二进制文件只列出变更记录，禁止读取 diff"
		}
	}
	if !isKnownTextExtension(filepath.Ext(file.Path)) && !isScriptAgentCodeExtension(file.Path) {
		return "未识别为安全文本或代码文件，仅保留变更记录"
	}
	return ""
}

func (index *jsScriptAgentIndex) cacheStatusInstruction() string {
	index.cacheMu.RLock()
	overviewCached := index.overviewCache != nil
	settingsCached := index.settingsCache != nil
	gitChangesCached := index.gitChangesCache != nil
	index.cacheMu.RUnlock()

	overviewStatus := "尚未缓存，首次需要时再读取"
	if overviewCached {
		overviewStatus = "已缓存，直接复用"
	}
	settingsStatus := "尚未缓存，首次询问配置时再解析"
	if settingsCached {
		settingsStatus = "已缓存，直接复用"
	}
	gitChangesStatus := "尚未缓存，首次询问更新记录时再查询"
	if gitChangesCached {
		gitChangesStatus = "已缓存，直接复用"
	}
	return fmt.Sprintf("文件清单与安全分类已缓存；脚本概况%s；配置分析%s；Git 更新记录%s。", overviewStatus, settingsStatus, gitChangesStatus)
}

func (index *jsScriptAgentIndex) resolveSettingsUIPath() (string, []string) {
	warnings := make([]string, 0)
	manifest := index.findFileByBaseName("manifest.json")
	if manifest != nil && manifest.Text && !manifest.ContentExcluded {
		content, err := index.readWholeTextRaw(manifest.Path, 1024*1024)
		if err == nil {
			var value map[string]any
			if decodeErr := decodeLooseJSON([]byte(content), &value); decodeErr == nil {
				if declared, ok := value["settings_ui"].(string); ok && strings.TrimSpace(declared) != "" {
					normalized, normalizeErr := normalizeScriptAgentRelativePath(declared, false)
					if normalizeErr != nil {
						warnings = append(warnings, "manifest.settings_ui 不是安全的相对路径")
					} else if file, lookupErr := index.fileByRelativePath(normalized); lookupErr == nil && file.Text && !file.ContentExcluded {
						return file.Path, warnings
					} else {
						warnings = append(warnings, "manifest.settings_ui 指向的文件不存在或不可读取")
					}
				}
			} else {
				warnings = append(warnings, "manifest.json 无法解析，改用常见配置文件名查找")
			}
		} else {
			warnings = append(warnings, err.Error())
		}
	}

	for _, candidate := range []string{"settings.json", "settings_ui.json"} {
		if file, err := index.fileByRelativePath(candidate); err == nil && file.Text && !file.ContentExcluded {
			return file.Path, warnings
		}
	}
	return "", warnings
}

func collectScriptAgentSettings(value any, settings *[]jsScriptAgentSetting) {
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			collectScriptAgentSettings(item, settings)
		}
	case map[string]any:
		name, _ := typed["name"].(string)
		_, hasDefault := typed["default"]
		_, hasOptions := typed["options"]
		settingType, _ := typed["type"].(string)
		label, _ := typed["label"].(string)
		hasNested := false
		for _, key := range []string{"children", "items", "settings", "controls", "groups", "sections", "tabs"} {
			if _, ok := typed[key]; ok {
				hasNested = true
			}
		}
		if strings.TrimSpace(name) != "" && !hasNested && (strings.TrimSpace(settingType) != "" || strings.TrimSpace(label) != "" || hasDefault || hasOptions) {
			setting := jsScriptAgentSetting{
				Name:        strings.TrimSpace(name),
				Type:        strings.TrimSpace(settingType),
				Label:       strings.TrimSpace(label),
				Description: firstNonEmpty(stringValue(typed["description"]), stringValue(typed["help"]), stringValue(typed["tooltip"])),
				Default:     typed["default"],
			}
			if options, ok := typed["options"].([]any); ok {
				setting.Options = append([]any(nil), options...)
			}
			*settings = append(*settings, setting)
		}

		for key, nested := range typed {
			if key == "options" {
				continue
			}
			switch nested.(type) {
			case []any, map[string]any:
				collectScriptAgentSettings(nested, settings)
			}
		}
	}
}

func (index *jsScriptAgentIndex) collectSettingReferences(ctx context.Context) (map[string][]jsScriptAgentCodeEvidence, []jsScriptAgentDynamicSetting, []string, error) {
	direct := make(map[string][]jsScriptAgentCodeEvidence)
	dynamicMap := make(map[string]*jsScriptAgentDynamicSetting)
	warnings := make([]string, 0)

	for i := range index.Files {
		file := &index.Files[i]
		if file.ContentExcluded || !file.Text || !isScriptAgentCodeExtension(file.Path) {
			continue
		}
		handle, err := index.openIndexedTextFile(file)
		if err != nil {
			warnings = append(warnings, err.Error())
			continue
		}
		scanner := bufio.NewScanner(handle)
		scanner.Buffer(make([]byte, 64*1024), maxScriptAgentLineBytes)
		lineNumber := 0
		for scanner.Scan() {
			if err := ctx.Err(); err != nil {
				handle.Close()
				return nil, nil, nil, err
			}
			lineNumber++
			line := scanner.Text()
			evidence := jsScriptAgentCodeEvidence{
				Path:    file.Path,
				Line:    lineNumber,
				Snippet: truncateScriptAgentLine(redactScriptAgentSensitiveText(strings.TrimSpace(line)), 700),
			}

			for _, pattern := range []struct {
				re *regexp.Regexp
			}{
				{scriptAgentDotTemplatePattern},
				{scriptAgentBracketTemplatePattern},
			} {
				for _, match := range pattern.re.FindAllStringSubmatch(line, -1) {
					if len(match) < 2 {
						continue
					}
					entry := dynamicMap[match[1]]
					if entry == nil {
						entry = &jsScriptAgentDynamicSetting{Pattern: match[1]}
						dynamicMap[match[1]] = entry
					}
					entry.References = mergeScriptAgentEvidence(entry.References, []jsScriptAgentCodeEvidence{evidence})
				}
			}

			for _, match := range scriptAgentDotSettingPattern.FindAllStringSubmatchIndex(line, -1) {
				if len(match) < 4 {
					continue
				}
				if match[1]+2 <= len(line) && line[match[1]:match[1]+2] == "${" {
					continue
				}
				name := line[match[2]:match[3]]
				direct[name] = mergeScriptAgentEvidence(direct[name], []jsScriptAgentCodeEvidence{evidence})
			}
			for _, match := range scriptAgentBracketSettingPattern.FindAllStringSubmatch(line, -1) {
				if len(match) >= 2 {
					direct[match[1]] = mergeScriptAgentEvidence(direct[match[1]], []jsScriptAgentCodeEvidence{evidence})
				}
			}
			for _, match := range scriptAgentDynamicBracketPattern.FindAllStringSubmatch(line, -1) {
				if len(match) < 2 {
					continue
				}
				patternName := "[dynamic:" + match[1] + "]"
				entry := dynamicMap[patternName]
				if entry == nil {
					entry = &jsScriptAgentDynamicSetting{Pattern: patternName}
					dynamicMap[patternName] = entry
				}
				entry.References = mergeScriptAgentEvidence(entry.References, []jsScriptAgentCodeEvidence{evidence})
			}
		}
		if err := scanner.Err(); err != nil {
			warnings = append(warnings, fmt.Sprintf("分析配置引用时跳过超长单行: %s", file.Path))
		}
		handle.Close()
	}

	dynamic := make([]jsScriptAgentDynamicSetting, 0, len(dynamicMap))
	for _, item := range dynamicMap {
		dynamic = append(dynamic, *item)
	}
	sort.Slice(dynamic, func(i, j int) bool { return dynamic[i].Pattern < dynamic[j].Pattern })
	return direct, dynamic, warnings, nil
}

func dynamicSettingPatternMatches(pattern, name string) bool {
	if strings.HasPrefix(pattern, "[dynamic:") {
		return false
	}
	parts := scriptAgentTemplateTokenPattern.Split(pattern, -1)
	if len(parts) <= 1 {
		return pattern == name
	}
	var expression strings.Builder
	expression.WriteString("^")
	for i, part := range parts {
		if i > 0 {
			expression.WriteString(".+")
		}
		expression.WriteString(regexp.QuoteMeta(part))
	}
	expression.WriteString("$")
	matched, err := regexp.MatchString(expression.String(), name)
	return err == nil && matched
}

func mergeScriptAgentEvidence(existing, additions []jsScriptAgentCodeEvidence) []jsScriptAgentCodeEvidence {
	seen := make(map[string]struct{}, len(existing)+len(additions))
	result := make([]jsScriptAgentCodeEvidence, 0, len(existing)+len(additions))
	for _, evidence := range append(append([]jsScriptAgentCodeEvidence(nil), existing...), additions...) {
		key := fmt.Sprintf("%s:%d", evidence.Path, evidence.Line)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, evidence)
	}
	return result
}

func (index *jsScriptAgentIndex) findFileByBaseName(name string) *jsScriptAgentFile {
	for i := range index.Files {
		if strings.EqualFold(filepath.Base(index.Files[i].Path), name) {
			return &index.Files[i]
		}
	}
	return nil
}

func isScriptAgentCodeExtension(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".vue", ".html", ".htm", ".py", ".lua":
		return true
	default:
		return false
	}
}

func decodeLooseJSON(data []byte, target any) error {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	cleaned, err := stripJSONCommentsAndTrailingCommas(data)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(cleaned))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	return nil
}

func stripJSONCommentsAndTrailingCommas(data []byte) ([]byte, error) {
	withoutComments := make([]byte, 0, len(data))
	inString := false
	escaped := false
	for i := 0; i < len(data); i++ {
		ch := data[i]
		if inString {
			withoutComments = append(withoutComments, ch)
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			withoutComments = append(withoutComments, ch)
			continue
		}
		if ch == '/' && i+1 < len(data) {
			switch data[i+1] {
			case '/':
				i += 2
				for i < len(data) && data[i] != '\n' && data[i] != '\r' {
					i++
				}
				if i < len(data) {
					withoutComments = append(withoutComments, data[i])
				}
				continue
			case '*':
				i += 2
				closed := false
				for i+1 < len(data) {
					if data[i] == '*' && data[i+1] == '/' {
						i++
						closed = true
						break
					}
					if data[i] == '\n' || data[i] == '\r' {
						withoutComments = append(withoutComments, data[i])
					}
					i++
				}
				if !closed {
					return nil, errors.New("JSON 块注释没有闭合")
				}
				continue
			}
		}
		withoutComments = append(withoutComments, ch)
	}
	if inString {
		return nil, errors.New("JSON 字符串没有闭合")
	}

	result := make([]byte, 0, len(withoutComments))
	inString = false
	escaped = false
	for i := 0; i < len(withoutComments); i++ {
		ch := withoutComments[i]
		if inString {
			result = append(result, ch)
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			result = append(result, ch)
			continue
		}
		if ch == ',' {
			j := i + 1
			for j < len(withoutComments) && (withoutComments[j] == ' ' || withoutComments[j] == '\t' || withoutComments[j] == '\r' || withoutComments[j] == '\n') {
				j++
			}
			if j < len(withoutComments) && (withoutComments[j] == ']' || withoutComments[j] == '}') {
				continue
			}
		}
		result = append(result, ch)
	}
	return result, nil
}

func redactScriptAgentSensitiveText(text string) string {
	text = scriptAgentSensitiveQuotedPattern.ReplaceAllString(text, `${1}${2}[REDACTED]${4}`)
	text = scriptAgentSensitiveHeaderPattern.ReplaceAllString(text, `${1}[REDACTED]`)
	text = scriptAgentBearerPattern.ReplaceAllString(text, `${1}[REDACTED]`)
	text = scriptAgentQuerySecretPattern.ReplaceAllString(text, `${1}[REDACTED]`)
	text = scriptAgentSensitivePlainPattern.ReplaceAllString(text, `${1}[REDACTED]`)
	text = scriptAgentWindowsAbsPathPattern.ReplaceAllString(text, `<absolute-path>`)
	text = scriptAgentUNCPathPattern.ReplaceAllString(text, `<absolute-path>`)
	return text
}

func redactScriptAgentJSON(value any, key string) any {
	if isScriptAgentSensitiveKey(key) && value != nil {
		return "[REDACTED]"
	}
	switch typed := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(typed))
		for childKey, childValue := range typed {
			result[childKey] = redactScriptAgentJSON(childValue, childKey)
		}
		return result
	case []any:
		result := make([]any, len(typed))
		for i := range typed {
			result[i] = redactScriptAgentJSON(typed[i], key)
		}
		return result
	case string:
		return redactScriptAgentSensitiveText(typed)
	default:
		return value
	}
}

func isScriptAgentSensitiveKey(key string) bool {
	normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(strings.TrimSpace(key)))
	for _, marker := range []string{"apikey", "accesstoken", "refreshtoken", "token", "cookie", "password", "passwd", "secret", "authorization", "privatekey", "webhook"} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return false
}

func truncateScriptAgentLine(text string, limit int) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit]) + "..."
}

func stringValue(value any) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}
