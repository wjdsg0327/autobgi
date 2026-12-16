package abgiAi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"auto-bgi/bgiStatus"
	"auto-bgi/bgipath"
	"auto-bgi/config"
	"auto-bgi/warehouse"
	"github.com/cloudwego/eino/components/tool"
	toolutils "github.com/cloudwego/eino/components/tool/utils"
)

const (
	maxJsScriptReadmeChars        = 48000
	maxJsScriptFeatureFileChars   = 24000
	maxJsScriptFeatureTotalChars  = 120000
	maxJsScriptFeatureFileSummary = 6
)

var (
	jsSettingPattern  = regexp.MustCompile(`settings\.([A-Za-z_][A-Za-z0-9_]*)`)
	jsFunctionPattern = regexp.MustCompile(
		`(?m)(?:function\s+([A-Za-z_][A-Za-z0-9_]*)\s*\()|(?:const|let|var)\s+([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(?:async\s*)?\([^)]*\)\s*=>|(?:const|let|var)\s+([A-Za-z_][A-Za-z0-9_]*)\s*=\s*async\s+function`,
	)
	jsLineCommentPattern  = regexp.MustCompile(`(?m)^\s*//\s*(.+?)\s*$`)
	jsBlockCommentPattern = regexp.MustCompile(`(?s)/\*+(.*?)\*/`)
)

type listJsScriptsInput struct{}

type listJsScriptsOutput struct {
	Total   int             `json:"total"`
	Scripts []jsScriptBrief `json:"scripts"`
}

type jsScriptBrief struct {
	Name        string `json:"name"`
	ChineseName string `json:"chineseName"`
	NowVersion  string `json:"nowVersion"`
	NewVersion  string `json:"newVersion"`
	Mark        string `json:"mark"`
	HasUpdate   bool   `json:"hasUpdate"`
}

type inspectJsScriptInput struct {
	Query string `json:"query" jsonschema:"required,description=用户想查看的脚本名称，支持中文名、目录名或近似说法，例如：AAA狗粮批发、脚本AAA狗粮批发"`
}

type inspectJsScriptOutput struct {
	Query       string `json:"query"`
	Name        string `json:"name"`
	ChineseName string `json:"chineseName"`
	Directory   string `json:"directory"`
	ReadmePath  string `json:"readmePath"`
	NowVersion  string `json:"nowVersion"`
	NewVersion  string `json:"newVersion"`
	Mark        string `json:"mark"`
	LastUpdated string `json:"lastUpdated"`
	Summary     string `json:"summary"`
}

type inspectJsScriptFeatureInput struct {
	Query string `json:"query" jsonschema:"required,description=用户想分析功能的脚本名称，支持中文名、目录名或近似说法，例如：脚本狗粮批发有什么功能、脚本锄地一条龙做什么用"`
}

type inspectJsScriptFeatureOutput struct {
	Query       string   `json:"query"`
	Name        string   `json:"name"`
	ChineseName string   `json:"chineseName"`
	Directory   string   `json:"directory"`
	CodeFiles   []string `json:"codeFiles"`
	NowVersion  string   `json:"nowVersion"`
	NewVersion  string   `json:"newVersion"`
	Mark        string   `json:"mark"`
	LastUpdated string   `json:"lastUpdated"`
	Summary     string   `json:"summary"`
}

type jsScriptMatchCandidate struct {
	Info  warehouse.NewScriptHouseScriptState
	Score int
}

type jsScriptCodeFile struct {
	Path    string
	Content string
}

type jsCapabilityRule struct {
	Keywords   []string
	Summary    string
	MinMatches int
}

type markdownSection struct {
	Title string
	Lines []string
}

func buildJsScriptTools() ([]tool.BaseTool, error) {
	listJsScriptsTool, err := toolutils.InferTool(
		"list_js_scripts",
		"列出 BetterGI 本地所有 JS 脚本的名称、版本和更新状态。当用户问'有哪些脚本'、'脚本列表'、'有什么脚本'时使用此工具。也可以先调用此工具确认脚本名称，再用 inspect_js_script 或 inspect_js_script_features 查看详情。返回的 hasUpdate 字段标识该脚本是否有新版本可更新",
		func(ctx context.Context, input *listJsScriptsInput) (*listJsScriptsOutput, error) {
			return listJsScripts()
		},
	)
	if err != nil {
		return nil, fmt.Errorf("创建 list_js_scripts 工具失败: %w", err)
	}

	inspectJsScriptFeatureTool, err := toolutils.InferTool(
		"inspect_js_script_features",
		"查看 BetterGI 单个脚本的具体功能。通过中文名或目录名匹配脚本，递归读取该脚本目录下的 .js 文件，基于代码结构、注释、函数名和配置项总结这个脚本主要能做什么。适合处理'脚本XXX有什么功能'、'脚本XXX是干什么的'这类问题。如果不确定脚本名称，可以先调用 list_js_scripts 获取完整列表",
		func(ctx context.Context, input *inspectJsScriptFeatureInput) (*inspectJsScriptFeatureOutput, error) {
			if input == nil || strings.TrimSpace(input.Query) == "" {
				return nil, errors.New("脚本功能查询不能为空")
			}
			return inspectJsScriptFeatures(input.Query)
		},
	)
	if err != nil {
		return nil, fmt.Errorf("创建 inspect_js_script_features 工具失败: %w", err)
	}

	inspectJsScriptTool, err := toolutils.InferTool(
		"inspect_js_script",
		"查看 BetterGI 单个脚本的使用说明。通过中文名或目录名匹配脚本，读取该脚本根目录下的 README.md，供 AI 根据官方说明教用户怎么使用和配置。适合处理'我想看看脚本XXX'、'脚本XXX怎么用'这类问题。如果不确定脚本名称，可以先调用 list_js_scripts 获取完整列表",
		func(ctx context.Context, input *inspectJsScriptInput) (*inspectJsScriptOutput, error) {
			if input == nil || strings.TrimSpace(input.Query) == "" {
				return nil, errors.New("脚本查询不能为空")
			}
			return inspectJsScript(input.Query)
		},
	)
	if err != nil {
		return nil, fmt.Errorf("创建 inspect_js_script 工具失败: %w", err)
	}

	return []tool.BaseTool{listJsScriptsTool, inspectJsScriptFeatureTool, inspectJsScriptTool}, nil
}

func listJsScripts() (*listJsScriptsOutput, error) {
	// AI 列表与正式脚本屋共用远程源，避免继续读取旧 Git 仓库。
	state, err := warehouse.ListNewScriptHouseScripts()
	if err != nil {
		return nil, fmt.Errorf("读取新脚本屋列表失败: %w", err)
	}
	scripts := state.Data
	if len(scripts) == 0 {
		return nil, errors.New("没有读取到本地脚本列表，请先确认 BetterGI 脚本目录是否存在")
	}

	result := &listJsScriptsOutput{
		Total:   len(scripts),
		Scripts: make([]jsScriptBrief, 0, len(scripts)),
	}

	for _, info := range scripts {
		hasUpdate := strings.TrimSpace(info.NowVersion) != "" &&
			strings.TrimSpace(info.NewVersion) != "" &&
			info.NowVersion != info.NewVersion
		result.Scripts = append(result.Scripts, jsScriptBrief{
			Name:        info.Name,
			ChineseName: info.ChineseName,
			NowVersion:  info.NowVersion,
			NewVersion:  info.NewVersion,
			Mark:        info.Mark,
			HasUpdate:   hasUpdate,
		})
	}

	return result, nil
}

func inspectJsScriptFeatures(query string) (*inspectJsScriptFeatureOutput, error) {
	info, err := resolveJsScriptInfo(query)
	if err != nil {
		return nil, err
	}

	dir, err := resolveJsScriptDirectory(info.Name)
	if err != nil {
		return nil, err
	}

	codeFiles, err := readJsScriptCodeFiles(dir)
	if err != nil {
		return nil, err
	}

	fileNames := make([]string, 0, len(codeFiles))
	for _, file := range codeFiles {
		fileNames = append(fileNames, file.Path)
	}

	return &inspectJsScriptFeatureOutput{
		Query:       query,
		Name:        info.Name,
		ChineseName: info.ChineseName,
		Directory:   dir,
		CodeFiles:   fileNames,
		NowVersion:  info.NowVersion,
		NewVersion:  info.NewVersion,
		Mark:        info.Mark,
		LastUpdated: info.LastUpdated,
		Summary:     buildJsScriptFeatureSummary(query, info, dir, codeFiles),
	}, nil
}

func inspectJsScript(query string) (*inspectJsScriptOutput, error) {
	info, err := resolveJsScriptInfo(query)
	if err != nil {
		return nil, err
	}

	dir, err := resolveJsScriptDirectory(info.Name)
	if err != nil {
		return nil, err
	}

	readmePath, readmeContent, err := readJsScriptReadme(dir)
	if err != nil {
		return nil, err
	}

	return &inspectJsScriptOutput{
		Query:       query,
		Name:        info.Name,
		ChineseName: info.ChineseName,
		Directory:   dir,
		ReadmePath:  readmePath,
		NowVersion:  info.NowVersion,
		NewVersion:  info.NewVersion,
		Mark:        info.Mark,
		LastUpdated: info.LastUpdated,
		Summary:     buildJsScriptSummary(query, info, readmePath, readmeContent),
	}, nil
}

func resolveJsScriptInfo(query string) (warehouse.NewScriptHouseScriptState, error) {
	// 名称匹配使用新脚本屋列表，版本和更新时间与页面展示保持一致。
	state, err := warehouse.ListNewScriptHouseScripts()
	if err != nil {
		return warehouse.NewScriptHouseScriptState{}, fmt.Errorf("读取新脚本屋列表失败: %w", err)
	}
	scripts := state.Data
	if len(scripts) == 0 {
		return warehouse.NewScriptHouseScriptState{}, errors.New("没有读取到本地脚本列表，请先确认 BetterGI 脚本目录是否存在")
	}

	normalizedQuery := normalizeJsScriptQuery(query)
	if normalizedQuery == "" {
		return warehouse.NewScriptHouseScriptState{}, errors.New("脚本查询不能为空")
	}

	candidates := make([]jsScriptMatchCandidate, 0, len(scripts))
	for _, info := range scripts {
		score := scoreJsScriptCandidate(normalizedQuery, info)
		if score > 0 {
			candidates = append(candidates, jsScriptMatchCandidate{
				Info:  info,
				Score: score,
			})
		}
	}

	if len(candidates) == 0 {
		choices := make([]string, 0, 8)
		for _, info := range scripts {
			label := strings.TrimSpace(info.ChineseName)
			if label == "" {
				label = info.Name
			} else if info.Name != "" && info.Name != info.ChineseName {
				label = fmt.Sprintf("%s(%s)", info.ChineseName, info.Name)
			}
			choices = append(choices, label)
			if len(choices) >= 8 {
				break
			}
		}
		return warehouse.NewScriptHouseScriptState{}, fmt.Errorf("没有找到和'%s'匹配的脚本。可尝试这些名称：%s", query, strings.Join(choices, "、"))
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Score == candidates[j].Score {
			left := strings.TrimSpace(candidates[i].Info.ChineseName)
			right := strings.TrimSpace(candidates[j].Info.ChineseName)
			if left == right {
				return candidates[i].Info.Name < candidates[j].Info.Name
			}
			return left < right
		}
		return candidates[i].Score > candidates[j].Score
	})

	if len(candidates) > 1 && candidates[0].Score-candidates[1].Score <= 10 && candidates[1].Score >= 70 {
		choices := make([]string, 0, 3)
		for _, candidate := range candidates[:minInt(len(candidates), 3)] {
			label := candidate.Info.ChineseName
			if strings.TrimSpace(label) == "" {
				label = candidate.Info.Name
			} else if candidate.Info.Name != "" && candidate.Info.Name != candidate.Info.ChineseName {
				label = fmt.Sprintf("%s(%s)", candidate.Info.ChineseName, candidate.Info.Name)
			}
			choices = append(choices, label)
		}
		return warehouse.NewScriptHouseScriptState{}, fmt.Errorf("'%s'匹配到了多个脚本，请说得更具体一些：%s", query, strings.Join(choices, "、"))
	}

	return candidates[0].Info, nil
}

func scoreJsScriptCandidate(normalizedQuery string, info warehouse.NewScriptHouseScriptState) int {
	fields := []string{info.ChineseName, info.Name}
	best := 0
	for _, field := range fields {
		normalizedField := normalizeJsScriptQuery(field)
		if normalizedField == "" {
			continue
		}

		score := 0
		switch {
		case normalizedField == normalizedQuery:
			score = 120
		case strings.Contains(normalizedField, normalizedQuery):
			score = 105
		case strings.Contains(normalizedQuery, normalizedField):
			score = 95
		default:
			_, similarity := bgiStatus.ComputeDistance(normalizedQuery, normalizedField)
			if similarity >= 0.82 {
				score = 80 + int(similarity*10)
			} else if similarity >= 0.68 {
				score = 60 + int(similarity*10)
			}
		}

		if strings.HasPrefix(normalizedField, normalizedQuery) {
			score += 5
		}
		if score > best {
			best = score
		}
	}
	return best
}

func normalizeJsScriptQuery(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	replacer := strings.NewReplacer(
		"脚本", "",
		"有什么功能", "",
		"具体功能", "",
		"主要功能", "",
		"有什么作用", "",
		"有什么用途", "",
		"做什么用", "",
		"做什么", "",
		"干什么", "",
		"有啥用", "",
		"有什么用", "",
		"功能", "",
		"作用", "",
		"用途", "",
		"能力", "",
		"特性", "",
		"怎么用", "",
		"如何使用", "",
		"使用方法", "",
		"怎么配置", "",
		"如何配置", "",
		"配置方法", "",
		"教程", "",
		"指南", "",
		"介绍", "",
		"说明", "",
		"内容", "",
		"情况", "",
		"问题", "",
		"为什么", "",
		"不会", "",
		"不能", "",
		" ", "",
		"\t", "",
		"\r", "",
		"\n", "",
		"-", "",
		"_", "",
		"/", "",
		"\\", "",
		"(", "",
		")", "",
		"（", "",
		"）", "",
		"[", "",
		"]", "",
		"【", "",
		"】", "",
		".", "",
		",", "",
		"，", "",
		":", "",
		"：", "",
		"。", "",
	)
	value = replacer.Replace(value)

	var builder strings.Builder
	builder.Grow(len(value))
	for _, r := range value {
		if unicode.IsSpace(r) {
			continue
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

func resolveJsScriptDirectory(name string) (string, error) {
	root := strings.TrimSpace(config.Cfg.BetterGIAddress)
	if root == "" {
		return "", errors.New("BetterGIAddress 为空，无法定位脚本目录")
	}

	dir, err := bgipath.ResolveBetterGIUserSubpath(root, "JsScript", name)
	if err != nil {
		return "", fmt.Errorf("解析脚本目录失败: %w", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("脚本目录不存在: %s", dir)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("脚本路径不是目录: %s", dir)
	}
	return dir, nil
}

func readJsScriptCodeFiles(root string) ([]jsScriptCodeFile, error) {
	paths := make([]string, 0, 8)
	err := bgipath.WalkDirFollowSymlinks(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			lowerName := strings.ToLower(d.Name())
			if lowerName == ".git" || lowerName == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(d.Name()), ".js") {
			return nil
		}
		paths = append(paths, path)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("遍历脚本代码文件失败: %w", err)
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("脚本目录 %s 下没有找到 .js 文件", root)
	}

	sort.Strings(paths)

	files := make([]jsScriptCodeFile, 0, len(paths))
	totalChars := 0
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("读取脚本文件失败: %w", err)
		}

		content := strings.TrimSpace(string(data))
		if content == "" {
			continue
		}

		runes := []rune(content)
		if len(runes) > maxJsScriptFeatureFileChars {
			content = string(runes[:maxJsScriptFeatureFileChars]) + "\n/* truncated */"
			runes = []rune(content)
		}

		remaining := maxJsScriptFeatureTotalChars - totalChars
		if remaining <= 0 {
			break
		}
		if len(runes) > remaining {
			content = string(runes[:remaining]) + "\n/* truncated */"
			runes = []rune(content)
		}

		relativePath, err := filepath.Rel(root, path)
		if err != nil {
			relativePath = path
		}

		files = append(files, jsScriptCodeFile{
			Path:    filepath.ToSlash(relativePath),
			Content: content,
		})
		totalChars += len(runes)
	}

	if len(files) == 0 {
		return nil, fmt.Errorf("脚本目录 %s 下的 .js 文件为空", root)
	}

	return files, nil
}

func readJsScriptReadme(root string) (string, string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", "", fmt.Errorf("读取脚本目录失败: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !strings.EqualFold(entry.Name(), "README.md") {
			continue
		}

		readmePath := filepath.Join(root, entry.Name())
		data, err := os.ReadFile(readmePath)
		if err != nil {
			return "", "", fmt.Errorf("读取 README.md 失败: %w", err)
		}

		content := strings.TrimSpace(string(data))
		if content == "" {
			return readmePath, "(README.md 为空)", nil
		}

		runes := []rune(content)
		if len(runes) > maxJsScriptReadmeChars {
			content = string(runes[:maxJsScriptReadmeChars]) + "\n...[truncated]"
		}
		return readmePath, content, nil
	}

	return "", "", fmt.Errorf("脚本目录 %s 下没有找到 README.md", root)
}

func buildJsScriptFeatureSummary(query string, info warehouse.NewScriptHouseScriptState, directory string, files []jsScriptCodeFile) string {
	var builder strings.Builder
	title := strings.TrimSpace(info.ChineseName)
	if title == "" {
		title = info.Name
	}

	capabilities := detectJsScriptCapabilities(files)
	settings := extractJsSettingNames(files, 8)
	functions := extractJsFunctionNames(files, 8)
	commentHints := extractJsCommentHints(files, 6)
	fileList := summarizeJsScriptFiles(files, maxJsScriptFeatureFileSummary)

	builder.WriteString("脚本功能分析\n")
	builder.WriteString(fmt.Sprintf("- 查询词：%s\n", strings.TrimSpace(query)))
	builder.WriteString(fmt.Sprintf("- 脚本名称：%s\n", title))
	if strings.TrimSpace(info.Name) != "" && info.Name != title {
		builder.WriteString(fmt.Sprintf("- 目录名：%s\n", info.Name))
	}
	builder.WriteString(fmt.Sprintf("- 代码目录：%s\n", directory))
	builder.WriteString(fmt.Sprintf("- 读取到的 .js 文件：%d 个", len(files)))
	if len(fileList) > 0 {
		builder.WriteString("（")
		builder.WriteString(strings.Join(fileList, "、"))
		if len(files) > len(fileList) {
			builder.WriteString(" 等")
		}
		builder.WriteString("）")
	}
	builder.WriteString("\n")
	if strings.TrimSpace(info.NowVersion) != "" || strings.TrimSpace(info.NewVersion) != "" {
		builder.WriteString(fmt.Sprintf("- 版本：本地 %s / 最新 %s\n", emptyAsUnknown(info.NowVersion), emptyAsUnknown(info.NewVersion)))
	}
	if strings.TrimSpace(info.Mark) != "" {
		builder.WriteString(fmt.Sprintf("- 更新状态：%s\n", info.Mark))
	}
	if strings.TrimSpace(info.LastUpdated) != "" {
		builder.WriteString(fmt.Sprintf("- 最近更新时间：%s\n", info.LastUpdated))
	}

	builder.WriteString("\n这个脚本主要功能是：\n")
	if len(capabilities) == 0 {
		builder.WriteString("- 代码里没有明显的功能标签，但从文件结构看，它应该是一个可配置的自动化脚本，建议结合 README 和 BetterGI 的自定义配置项一起确认细节。\n")
	} else {
		for _, capability := range capabilities {
			builder.WriteString("- ")
			builder.WriteString(capability)
			builder.WriteString("\n")
		}
	}

	if len(settings) > 0 {
		builder.WriteString("\n代码里能看出的可配置项：\n")
		builder.WriteString("- 发现了这些配置字段：")
		builder.WriteString(strings.Join(settings, "、"))
		builder.WriteString("\n")
	}

	if len(functions) > 0 {
		builder.WriteString("\n代码结构线索：\n")
		builder.WriteString("- 关键函数名里出现了：")
		builder.WriteString(strings.Join(functions, "、"))
		builder.WriteString("\n")
	}

	if len(commentHints) > 0 {
		builder.WriteString("\n代码注释里提到的重点：\n")
		for _, line := range commentHints {
			builder.WriteString("- ")
			builder.WriteString(line)
			builder.WriteString("\n")
		}
	}

	builder.WriteString("\n以上结论来自脚本目录下 .js 文件的静态分析。")
	return strings.TrimSpace(builder.String())
}

func buildJsScriptSummary(query string, info warehouse.NewScriptHouseScriptState, readmePath, readmeContent string) string {
	var builder strings.Builder
	title := strings.TrimSpace(info.ChineseName)
	if title == "" {
		title = info.Name
	}

	sections := parseMarkdownSections(readmeContent)
	purposeLines := collectSectionLines(sections, []string{"功能", "说明", "简介", "原理", "收益"}, 4)
	usageLines := collectSectionLines(sections, []string{"使用方法", "配置", "调度器"}, 6)
	tipLines := collectSectionLines(sections, []string{"建议", "注意", "误区", "路径结构", "队伍配置"}, 5)
	faqLines := collectSectionLines(sections, []string{"常见问题", "问题"}, 5)

	builder.WriteString("脚本使用说明\n")
	builder.WriteString(fmt.Sprintf("- 查询词：%s\n", strings.TrimSpace(query)))
	builder.WriteString(fmt.Sprintf("- 脚本名称：%s\n", title))
	if strings.TrimSpace(info.Name) != "" && info.Name != title {
		builder.WriteString(fmt.Sprintf("- 目录名：%s\n", info.Name))
	}
	if strings.TrimSpace(readmePath) != "" {
		builder.WriteString(fmt.Sprintf("- 说明文件：%s\n", readmePath))
	}
	if strings.TrimSpace(info.NowVersion) != "" || strings.TrimSpace(info.NewVersion) != "" {
		builder.WriteString(fmt.Sprintf("- 版本：本地 %s / 最新 %s\n", emptyAsUnknown(info.NowVersion), emptyAsUnknown(info.NewVersion)))
	}
	if strings.TrimSpace(info.Mark) != "" {
		builder.WriteString(fmt.Sprintf("- 更新状态：%s\n", info.Mark))
	}
	if strings.TrimSpace(info.LastUpdated) != "" {
		builder.WriteString(fmt.Sprintf("- 最近更新时间：%s\n", info.LastUpdated))
	}

	if len(purposeLines) > 0 {
		builder.WriteString("\n这个脚本主要是做什么的：\n")
		for _, line := range purposeLines {
			builder.WriteString("- ")
			builder.WriteString(line)
			builder.WriteString("\n")
		}
	}

	if len(usageLines) > 0 {
		builder.WriteString("\n怎么使用：\n")
		for _, line := range usageLines {
			builder.WriteString("- ")
			builder.WriteString(line)
			builder.WriteString("\n")
		}
	} else {
		builder.WriteString("\n怎么使用：\n")
		builder.WriteString("- README 里没有明确拆出'使用方法'章节，建议先打开脚本右键的自定义配置，按说明项逐个填写。\n")
	}

	if len(tipLines) > 0 {
		builder.WriteString("\n使用前要注意：\n")
		for _, line := range tipLines {
			builder.WriteString("- ")
			builder.WriteString(line)
			builder.WriteString("\n")
		}
	}

	if len(faqLines) > 0 {
		builder.WriteString("\nREADME 里提到的常见问题：\n")
		for _, line := range faqLines {
			builder.WriteString("- ")
			builder.WriteString(line)
			builder.WriteString("\n")
		}
	}

	builder.WriteString("\n说明来源：")
	builder.WriteString(readmePath)

	return strings.TrimSpace(builder.String())
}

func detectJsScriptCapabilities(files []jsScriptCodeFile) []string {
	rules := []jsCapabilityRule{
		{Keywords: []string{"pathingscript", "runfile", "route", "路线"}, Summary: "会按预设路线执行自动化流程，适合锄地、跑图或分段任务。", MinMatches: 2},
		{Keywords: []string{"teleport", "传送", "waypoint"}, Summary: "会自动处理传送或定位起点，再开始后续动作。", MinMatches: 1},
		{Keywords: []string{"collect", "pickup", "loot", "采集", "拾取"}, Summary: "包含采集、拾取或收集类操作。", MinMatches: 1},
		{Keywords: []string{"fight", "combat", "battle", "enemy", "monster", "战斗", "清怪"}, Summary: "包含战斗、清怪或敌人处理逻辑。", MinMatches: 1},
		{Keywords: []string{"artifact", "圣遗物", "dogfood", "bulk-supply", "artifacts"}, Summary: "核心目标和圣遗物狗粮、批量处理或整理相关。", MinMatches: 1},
		{Keywords: []string{"dispatcher", "trigger", "event", "监听"}, Summary: "会根据事件或触发器自动衔接下一步动作，不只是单次执行。", MinMatches: 1},
		{Keywords: []string{"notification", "notify", "notice", "通知"}, Summary: "运行完成、异常或关键节点时会发送通知。", MinMatches: 1},
		{Keywords: []string{"ocr", "recognize", "recognition", "识别", "图像"}, Summary: "依赖界面识别、OCR 或状态判断来决定下一步。", MinMatches: 1},
		{Keywords: []string{"settings.", "config", "option", "参数", "配置"}, Summary: "提供了较多自定义配置，可以按你的需求调整行为。", MinMatches: 2},
		{Keywords: []string{"logger", "log.", "console.log", "日志"}, Summary: "执行过程中会输出日志，方便观察进度和排查问题。", MinMatches: 1},
	}

	combinedParts := make([]string, 0, len(files)*2)
	for _, file := range files {
		combinedParts = append(combinedParts, strings.ToLower(file.Path))
		combinedParts = append(combinedParts, strings.ToLower(file.Content))
	}
	combined := strings.Join(combinedParts, "\n")

	capabilities := make([]string, 0, len(rules))
	for _, rule := range rules {
		matches := 0
		for _, keyword := range rule.Keywords {
			if strings.Contains(combined, strings.ToLower(keyword)) {
				matches++
			}
		}
		if matches < maxInt(rule.MinMatches, 1) {
			continue
		}
		capabilities = append(capabilities, rule.Summary)
	}

	if len(capabilities) > 6 {
		capabilities = capabilities[:6]
	}
	return capabilities
}

func extractJsSettingNames(files []jsScriptCodeFile, limit int) []string {
	if limit <= 0 {
		return nil
	}

	seen := make(map[string]struct{})
	settings := make([]string, 0, limit)
	for _, file := range files {
		matches := jsSettingPattern.FindAllStringSubmatch(file.Content, -1)
		for _, match := range matches {
			if len(match) < 2 {
				continue
			}
			name := strings.TrimSpace(match[1])
			if name == "" {
				continue
			}
			if _, ok := seen[name]; ok {
				continue
			}
			seen[name] = struct{}{}
			settings = append(settings, name)
			if len(settings) >= limit {
				return settings
			}
		}
	}
	return settings
}

func extractJsFunctionNames(files []jsScriptCodeFile, limit int) []string {
	if limit <= 0 {
		return nil
	}

	seen := make(map[string]struct{})
	functions := make([]string, 0, limit)
	for _, file := range files {
		matches := jsFunctionPattern.FindAllStringSubmatch(file.Content, -1)
		for _, match := range matches {
			name := firstNonEmpty(match[1:]...)
			if name == "" || shouldSkipJsFunctionName(name) {
				continue
			}
			if _, ok := seen[name]; ok {
				continue
			}
			seen[name] = struct{}{}
			functions = append(functions, name)
			if len(functions) >= limit {
				return functions
			}
		}
	}
	return functions
}

func extractJsCommentHints(files []jsScriptCodeFile, limit int) []string {
	if limit <= 0 {
		return nil
	}

	seen := make(map[string]struct{})
	hints := make([]string, 0, limit)
	appendLine := func(line string) bool {
		cleaned := cleanJsInsightLine(line)
		if cleaned == "" {
			return false
		}
		if _, ok := seen[cleaned]; ok {
			return false
		}
		seen[cleaned] = struct{}{}
		hints = append(hints, cleaned)
		return len(hints) >= limit
	}

	for _, file := range files {
		for _, match := range jsLineCommentPattern.FindAllStringSubmatch(file.Content, -1) {
			if len(match) >= 2 && appendLine(match[1]) {
				return hints
			}
		}
		for _, match := range jsBlockCommentPattern.FindAllStringSubmatch(file.Content, -1) {
			if len(match) < 2 {
				continue
			}
			for _, line := range strings.Split(match[1], "\n") {
				if appendLine(line) {
					return hints
				}
			}
		}
	}
	return hints
}

func summarizeJsScriptFiles(files []jsScriptCodeFile, limit int) []string {
	if limit <= 0 {
		return nil
	}

	summary := make([]string, 0, limit)
	for _, file := range files {
		summary = append(summary, file.Path)
		if len(summary) >= limit {
			break
		}
	}
	return summary
}

func parseMarkdownSections(content string) []markdownSection {
	lines := strings.Split(content, "\n")
	sections := make([]markdownSection, 0)
	current := markdownSection{Title: "README"}

	flush := func() {
		if len(current.Lines) == 0 && strings.TrimSpace(current.Title) == "" {
			return
		}
		copied := make([]string, 0, len(current.Lines))
		for _, line := range current.Lines {
			cleaned := cleanMarkdownLine(line)
			if cleaned == "" {
				continue
			}
			copied = append(copied, cleaned)
		}
		if len(copied) == 0 && current.Title != "README" {
			return
		}
		sections = append(sections, markdownSection{
			Title: current.Title,
			Lines: copied,
		})
	}

	for _, rawLine := range lines {
		trimmed := strings.TrimSpace(rawLine)
		if strings.HasPrefix(trimmed, "#") {
			flush()
			title := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			current = markdownSection{Title: cleanMarkdownLine(title)}
			continue
		}
		current.Lines = append(current.Lines, rawLine)
	}
	flush()
	return sections
}

func collectSectionLines(sections []markdownSection, keywords []string, limit int) []string {
	if limit <= 0 {
		return nil
	}

	collected := make([]string, 0, limit)
	seen := make(map[string]struct{})
	for _, section := range sections {
		if !containsAny(section.Title, keywords) && !sectionHasKeyword(section.Lines, keywords) {
			continue
		}
		for _, line := range section.Lines {
			cleaned := cleanMarkdownLine(line)
			if cleaned == "" {
				continue
			}
			if _, ok := seen[cleaned]; ok {
				continue
			}
			seen[cleaned] = struct{}{}
			collected = append(collected, cleaned)
			if len(collected) >= limit {
				return collected
			}
		}
	}
	return collected
}

func sectionHasKeyword(lines []string, keywords []string) bool {
	for _, line := range lines {
		if containsAny(line, keywords) {
			return true
		}
	}
	return false
}

func containsAny(text string, keywords []string) bool {
	normalized := strings.ToLower(strings.TrimSpace(text))
	for _, keyword := range keywords {
		if strings.Contains(normalized, strings.ToLower(keyword)) {
			return true
		}
	}
	return false
}

func cleanMarkdownLine(line string) string {
	line = strings.TrimSpace(line)
	if line == "" {
		return ""
	}

	replacer := strings.NewReplacer(
		"`", "",
		"**", "",
		"__", "",
		"*", "",
		"###", "",
		"##", "",
		"#", "",
	)
	line = replacer.Replace(line)
	line = strings.TrimSpace(line)
	line = strings.TrimLeft(line, "-•")
	line = strings.TrimSpace(line)

	for len(line) > 0 {
		r := []rune(line)
		if len(r) < 2 {
			break
		}
		if !unicode.IsDigit(r[0]) {
			break
		}
		if r[1] != '.' && r[1] != '、' {
			break
		}
		line = strings.TrimSpace(string(r[2:]))
	}

	line = strings.ReplaceAll(line, "[", "")
	line = strings.ReplaceAll(line, "]", "")
	line = strings.ReplaceAll(line, "(", "")
	line = strings.ReplaceAll(line, ")", "")
	line = strings.ReplaceAll(line, "（", "")
	line = strings.ReplaceAll(line, "）", "")
	return strings.TrimSpace(line)
}

func formatInspectJsScriptResult(result *inspectJsScriptOutput) string {
	if result == nil {
		return "脚本信息查询失败。"
	}
	return strings.TrimSpace(result.Summary)
}

func formatInspectJsScriptFeatureResult(result *inspectJsScriptFeatureOutput) string {
	if result == nil {
		return "脚本功能查询失败。"
	}
	return strings.TrimSpace(result.Summary)
}

func cleanJsInsightLine(line string) string {
	line = strings.TrimSpace(line)
	if line == "" {
		return ""
	}

	replacer := strings.NewReplacer(
		"*", "",
		"`", "",
		"\t", " ",
	)
	line = replacer.Replace(line)
	line = strings.TrimSpace(strings.TrimLeft(line, "/-# "))
	line = strings.TrimSpace(line)

	lowerLine := strings.ToLower(line)
	switch {
	case lowerLine == "":
		return ""
	case strings.HasPrefix(lowerLine, "@"):
		return ""
	case strings.HasPrefix(lowerLine, "todo"):
		return ""
	case strings.HasPrefix(lowerLine, "fixme"):
		return ""
	case strings.Contains(lowerLine, "http://"), strings.Contains(lowerLine, "https://"):
		return ""
	}

	runes := []rune(line)
	if len(runes) < 5 {
		return ""
	}
	if !containsChinese(line) && len(runes) < 10 {
		return ""
	}

	return strings.TrimSpace(line)
}

func shouldSkipJsFunctionName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "main", "init", "run", "start", "stop":
		return true
	default:
		return false
	}
}

func containsChinese(text string) bool {
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func emptyAsUnknown(value string) string {
	if strings.TrimSpace(value) == "" {
		return "未知"
	}
	return strings.TrimSpace(value)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
