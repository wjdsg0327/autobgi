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
	"strconv"
	"strings"
	"time"
	"unicode"

	"auto-bgi/OneLong"
	"auto-bgi/bgiStatus"
	"auto-bgi/bgipath"
	"auto-bgi/config"
	"github.com/cloudwego/eino/components/tool"
	toolutils "github.com/cloudwego/eino/components/tool/utils"
)

type currentTimeInput struct{}

type currentTimeOutput struct {
	Now  string `json:"now"`
	Unix int64  `json:"unix"`
}

type listCombatStrategiesInput struct {
	Path string `json:"path" jsonschema:"description=战斗策略目录，支持相对于 BetterGI/User/AutoFight 的子目录；留空时默认整个战斗策略目录"`
}

type listCombatStrategiesOutput struct {
	Path       string   `json:"path"`
	Strategies []string `json:"strategies"`
}

type readCombatStrategyInput struct {
	Path string `json:"path" jsonschema:"required,description=要读取的战斗策略名称或 txt 文件路径；工具会先遍历 BetterGI/User/AutoFight 下全部 txt 再匹配目标文件"`
}

type readCombatStrategyOutput struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type createCombatStrategyInput struct {
	Command string `json:"command" jsonschema:"required,description=生成战斗策略的命令，格式为四个角色名字，例如：钟离 雷电将军 纳西妲 芙宁娜"`
}

type createCombatStrategyOutput struct {
	Path       string   `json:"path"`
	Characters []string `json:"characters"`
	Templates  []string `json:"templates"`
	Content    string   `json:"content"`
	Warnings   []string `json:"warnings,omitempty"`
}

type createCombatStrategyFromContentInput struct {
	Content string `json:"content" jsonschema:"required,description=用户直接提供的战斗策略文本内容，支持注释与多行"`
}

type summarizeTodayLogInput struct {
	Date string `json:"date" jsonschema:"description=想总结的日志日期，支持今天、昨天、前天、2026-04-20、2026年4月20日、4月20号；留空默认今天"`
}

type summarizeTodayLogOutput struct {
	Date             string   `json:"date"`
	LogFile          string   `json:"logFile"`
	TotalLines       int      `json:"totalLines"`
	ConfigGroupCount int      `json:"configGroupCount"`
	ConfigGroups     []string `json:"configGroups"`
	DeathCount       int      `json:"deathCount"`
	ErrorCount       int      `json:"errorCount"`
	Errors           []string `json:"errors"`
	GainSummary      []string `json:"gainSummary"`
	ExecutionSummary []string `json:"executionSummary"`
	RouteSummary     []string `json:"routeSummary"`
	DeathSummary     []string `json:"deathSummary"`
	KeyMoments       []string `json:"keyMoments"`
	// 新增：分类统计
	PickupCategories []pickupCategoryStat  `json:"pickupCategories"`
	ConfigGroupTypes []configGroupTypeStat `json:"configGroupTypes"`
}

type pickupCategoryStat struct {
	Category string   `json:"category"`
	Items    []string `json:"items"`
	Count    int      `json:"count"`
}

type configGroupTypeStat struct {
	Type      string   `json:"type"`
	Groups    []string `json:"groups"`
	RunCount  int      `json:"runCount"`
	TotalTime string   `json:"totalTime"`
}

type queryTodayLogDetailInput struct {
	Date  string `json:"date" jsonschema:"description=想查询的日志日期，支持今天、昨天、前天、2026-04-20、2026年4月20日、4月20号；留空默认今天"`
	Query string `json:"query" jsonschema:"required,description=用户想追问的日志细节，例如：路线分均效率最高的是哪一条路线"`
}

type queryTodayLogDetailOutput struct {
	Date              string                 `json:"date"`
	LogFile           string                 `json:"logFile"`
	Query             string                 `json:"query"`
	RouteCount        int                    `json:"routeCount"`
	AverageEfficiency float64                `json:"averageEfficiency"`
	Highest           *routeEfficiencyRecord `json:"highest,omitempty"`
	DeathCount        int                    `json:"deathCount"`
	Deaths            []logRouteEvent        `json:"deaths,omitempty"`
	Answer            string                 `json:"answer"`
}

type continueOneDragonFromMarkerInput struct {
	ConfigName string `json:"configName" jsonschema:"description=一条龙配置名；留空时使用 BetterGI 当前选中的一条龙配置"`
}

type continueOneDragonFromMarkerOutput struct {
	ConfigName   string `json:"configName"`
	NextTaskID   string `json:"nextTaskId"`
	NextTaskName string `json:"nextTaskName"`
	TaskIndex    int    `json:"taskIndex"`
	Started      bool   `json:"started"`
	Message      string `json:"message"`
}

var continueOneDragonFromMarker = func(configName string) (bgiStatus.OneDragonResumeTarget, error) {
	var service OneLong.OneLong
	return service.ContinueOneLong(configName)
}

func executeContinueOneDragonFromMarker(input *continueOneDragonFromMarkerInput) (*continueOneDragonFromMarkerOutput, error) {
	configName := ""
	if input != nil {
		configName = input.ConfigName
	}
	target, err := continueOneDragonFromMarker(configName)
	if err != nil {
		return nil, err
	}
	return &continueOneDragonFromMarkerOutput{
		ConfigName:   target.ConfigName,
		NextTaskID:   target.NextTaskID,
		NextTaskName: target.NextTaskName,
		TaskIndex:    target.TaskIndex,
		Started:      true,
		Message:      fmt.Sprintf("已从「%s」继续一条龙「%s」", target.NextTaskName, target.ConfigName),
	}, nil
}

type combatStrategyCandidate struct {
	Path    string
	Line    int
	Content string
}

type routeEfficiencyRecord struct {
	Time        string  `json:"time"`
	ConfigGroup string  `json:"configGroup"`
	PathGroup   string  `json:"pathGroup"`
	Route       string  `json:"route"`
	Efficiency  float64 `json:"efficiency"`
}

type logRouteEvent struct {
	Time        string `json:"time"`
	ConfigGroup string `json:"configGroup"`
	PathGroup   string `json:"pathGroup"`
	Route       string `json:"route"`
	Level       string `json:"level,omitempty"`
	Message     string `json:"message"`
}

type todayLogDetailData struct {
	ConfigGroups []string
	ConfigRuns   []todayLogConfigGroupRun
	Routes       []routeEfficiencyRecord
	Deaths       []logRouteEvent
	Errors       []logRouteEvent
	Entries      []logRouteEvent
	Pickups      []todayLogPickup
}

type todayLogConfigGroupRun struct {
	Name       string
	StartTime  string
	EndTime    string
	StartLine  int
	EndLine    int
	Entries    []logRouteEvent
	Routes     []routeEfficiencyRecord
	Deaths     []logRouteEvent
	Errors     []logRouteEvent
	Pickups    []todayLogPickup
	IsFinished bool
}

type todayLogPickup struct {
	Time        string `json:"time"`
	ConfigGroup string `json:"configGroup"`
	PathGroup   string `json:"pathGroup"`
	Route       string `json:"route"`
	Item        string `json:"item"`
}

type pickupStat struct {
	Item         string
	Count        int
	RouteCounter map[string]int
	RouteMeta    map[string]todayLogPickup
}

type logDateSelection struct {
	Time time.Time
	Date string
}

func buildProjectTools(projectRoot string) ([]tool.BaseTool, error) {
	currentTimeTool, err := toolutils.InferTool(
		"current_time",
		"获取当前本地时间。当用户问'现在几点'、'今天几号'或需要时间上下文时使用",
		func(ctx context.Context, _ *currentTimeInput) (*currentTimeOutput, error) {
			now := time.Now()
			return &currentTimeOutput{
				Now:  now.Format("2006-01-02 15:04:05"),
				Unix: now.Unix(),
			}, nil
		},
	)
	if err != nil {
		return nil, fmt.Errorf("创建 current_time 工具失败: %w", err)
	}

	listCombatStrategiesTool, err := toolutils.InferTool(
		"list_combat_strategies",
		"读取 BetterGI 的战斗策略文件夹，递归列出所有 txt 战斗策略文件。当用户问'有哪些策略'、'策略列表'、'战斗策略有什么'时使用。也可以先调用此工具确认策略文件名，再用 read_combat_strategy 读取具体内容",
		func(ctx context.Context, input *listCombatStrategiesInput) (*listCombatStrategiesOutput, error) {
			strategyRoot, err := resolveCombatStrategyPath(input.Path)
			if err != nil {
				return nil, err
			}

			strategies := make([]string, 0)
			err = bgipath.WalkDirFollowSymlinks(strategyRoot, func(path string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if d.IsDir() {
					return nil
				}
				if !strings.EqualFold(filepath.Ext(d.Name()), ".txt") {
					return nil
				}

				rel, err := filepath.Rel(strategyRoot, path)
				if err != nil {
					return err
				}
				strategies = append(strategies, filepath.ToSlash(rel))
				return nil
			})
			if err != nil {
				return nil, fmt.Errorf("读取战斗策略目录失败: %w", err)
			}

			sort.Strings(strategies)
			return &listCombatStrategiesOutput{
				Path:       strategyRoot,
				Strategies: strategies,
			}, nil
		},
	)
	if err != nil {
		return nil, fmt.Errorf("创建 list_combat_strategies 工具失败: %w", err)
	}

	readCombatStrategyTool, err := toolutils.InferTool(
		"read_combat_strategy",
		"读取 BetterGI 战斗策略 txt 文件的内容。会先遍历战斗策略目录下所有 txt，再匹配用户要读取的策略文件。适合'帮我看看XXX策略'、'读取XXX战斗策略'这类问题。如果不确定文件名，可以先调用 list_combat_strategies 获取完整列表",
		func(ctx context.Context, input *readCombatStrategyInput) (*readCombatStrategyOutput, error) {
			targetPath, err := resolveCombatStrategyFilePath(input.Path)
			if err != nil {
				return nil, err
			}

			data, err := os.ReadFile(targetPath)
			if err != nil {
				return nil, fmt.Errorf("读取战斗策略失败: %w", err)
			}

			content := string(data)
			if len(content) > 64*1024 {
				content = content[:64*1024] + "\n...[truncated]"
			}

			return &readCombatStrategyOutput{
				Path:    targetPath,
				Content: content,
			}, nil
		},
	)
	if err != nil {
		return nil, fmt.Errorf("创建 read_combat_strategy 工具失败: %w", err)
	}

	createCombatStrategyTool, err := toolutils.InferTool(
		"create_combat_strategy",
		"根据用户提供的四个角色名字，从万能战斗策略模板中匹配并创建新的战斗策略 txt 文件。当用户说'帮我生成XXX的战斗策略'、'生成战斗策略 钟离 雷电将军 纳西妲 芙宁娜'时使用。输入格式为四个角色名字，用空格或逗号分隔",
		func(ctx context.Context, input *createCombatStrategyInput) (*createCombatStrategyOutput, error) {
			names, err := parseCombatStrategyCommand(input.Command)
			if err != nil {
				return nil, err
			}

			templatePaths, err := findUniversalCombatStrategyTemplates()
			if err != nil {
				return nil, err
			}

			candidatesByName := make(map[string][]combatStrategyCandidate, len(names))
			for _, name := range names {
				candidates, err := collectCombatStrategyCandidates(templatePaths, name)
				if err != nil {
					return nil, err
				}
				if len(candidates) == 0 {
					return nil, fmt.Errorf("在万能战斗策略中未找到角色 %s 的策略，请检查角色名是否正确", name)
				}
				candidatesByName[name] = candidates
			}

			var builder strings.Builder
			warnings := make([]string, 0)

			builder.WriteString("// AI 自动生成战斗策略\n")
			builder.WriteString("// 命令: " + strings.Join(names, " ") + "\n")
			builder.WriteString("// 生成时间: " + time.Now().Format("2006-01-02 15:04:05") + "\n")
			builder.WriteString("// 来源模板:\n")
			for _, templatePath := range templatePaths {
				builder.WriteString("// - " + templatePath + "\n")
			}
			builder.WriteString("\n")

			for _, name := range names {
				candidates := candidatesByName[name]
				builder.WriteString(candidates[0].Content + "\n")

				if len(candidates) > 1 {
					warnings = append(warnings, fmt.Sprintf("角色 %s 在模板中有 %d 条候选策略，已默认使用第一条，其余已作为注释写入文件", name, len(candidates)))
					builder.WriteString("// 备选策略:\n")
					for _, candidate := range candidates[1:] {
						builder.WriteString("// " + candidate.Content + "\n")
					}
				}
			}

			content := builder.String()
			outputPath, err := writeGeneratedCombatStrategy(names, content)
			if err != nil {
				return nil, err
			}

			return &createCombatStrategyOutput{
				Path:       outputPath,
				Characters: names,
				Templates:  templatePaths,
				Content:    content,
				Warnings:   warnings,
			}, nil
		},
	)
	if err != nil {
		return nil, fmt.Errorf("创建 create_combat_strategy 工具失败: %w", err)
	}

	createCombatStrategyFromContentTool, err := toolutils.InferTool(
		"create_combat_strategy_from_content",
		"当用户直接粘贴了战斗策略的完整文本内容时，按内容原样创建新的战斗策略 txt 文件。注意：只有用户明确给出了策略代码内容才用这个工具，如果只说了角色名字应该用 create_combat_strategy",
		func(ctx context.Context, input *createCombatStrategyFromContentInput) (*createCombatStrategyOutput, error) {
			return createCombatStrategyFromContent(input.Content)
		},
	)
	if err != nil {
		return nil, fmt.Errorf("创建 create_combat_strategy_from_content 工具失败: %w", err)
	}

	summarizeTodayLogTool, err := toolutils.InferTool(
		"summarize_today_log",
		"完整遍历 BetterGI 指定日期的日志，"+
			"返回全局执行脉络、收益、路线、错误、死亡和关键事件上下文，特别是狗粮路线获取狗粮经验这个记录。"+
			"当用户问'今天日志怎么样'、'总结一下今天的log'、'昨天运行情况'时使用。支持今天、昨天、前天、2026-04-20、2026年4月20日、4月20号等日期格式，未指定默认今天。"+
			"适合先调用此工具获取全局概览，再用 query_today_log_detail 追问细节",
		func(ctx context.Context, input *summarizeTodayLogInput) (*summarizeTodayLogOutput, error) {
			date := ""
			if input != nil {
				date = input.Date
			}
			return summarizeTodayLog(date)
		},
	)
	if err != nil {
		return nil, fmt.Errorf("创建 summarize_today_log 工具失败: %w", err)
	}

	queryTodayLogDetailTool, err := toolutils.InferTool(
		"query_today_log_detail",
		"查询 BetterGI 指定日期日志的详细明细，支持追问路线效率、死亡、错误、拾取、配置组等具体问题。适合'路线分均效率最高的是哪条'、'今天哪里死了'、'有哪些错误'、'拾取了什么材料'这类追问。可以先用 summarize_today_log 获取概览，再用此工具深入细节",
		func(ctx context.Context, input *queryTodayLogDetailInput) (*queryTodayLogDetailOutput, error) {
			if input == nil {
				return nil, errors.New("query 不能为空")
			}
			return queryTodayLogDetail(input.Query, input.Date)
		},
	)
	if err != nil {
		return nil, fmt.Errorf("创建 query_today_log_detail 工具失败: %w", err)
	}

	continueOneDragonTool, err := toolutils.InferTool(
		"continue_one_dragon_from_marker",
		"从 BetterGI 原生 NextTaskId 书签继续一条龙。可传一条龙配置名；留空时使用 BetterGI 当前选中的配置。书签不存在时不会启动",
		func(ctx context.Context, input *continueOneDragonFromMarkerInput) (*continueOneDragonFromMarkerOutput, error) {
			return executeContinueOneDragonFromMarker(input)
		},
	)
	if err != nil {
		return nil, fmt.Errorf("创建 continue_one_dragon_from_marker 工具失败: %w", err)
	}

	jsScriptTools, err := buildJsScriptTools()
	if err != nil {
		return nil, err
	}

	tools := []tool.BaseTool{
		currentTimeTool,
		listCombatStrategiesTool,
		readCombatStrategyTool,
		createCombatStrategyTool,
		createCombatStrategyFromContentTool,
		summarizeTodayLogTool,
		queryTodayLogDetailTool,
		continueOneDragonTool,
	}
	tools = append(tools, jsScriptTools...)
	return tools, nil
}

func resolveCombatStrategyPath(rawPath string) (string, error) {
	betterGIRoot := strings.TrimSpace(config.Cfg.BetterGIAddress)
	if betterGIRoot == "" {
		return "", errors.New("BetterGIAddress 为空，无法定位战斗策略目录")
	}

	root, err := bgipath.ResolveBetterGIUserSubpath(betterGIRoot, "AutoFight")
	if err != nil {
		return "", err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("解析战斗策略根目录失败: %w", err)
	}

	target := strings.TrimSpace(rawPath)
	if target == "" {
		target = "."
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(root, target)
	}

	target, err = filepath.Abs(target)
	if err != nil {
		return "", fmt.Errorf("解析战斗策略目标路径失败: %w", err)
	}

	rel, err := filepath.Rel(root, target)
	if err != nil {
		return "", fmt.Errorf("校验战斗策略路径失败: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("目标路径超出战斗策略目录范围: %s", target)
	}

	info, err := os.Stat(target)
	if err != nil {
		return "", fmt.Errorf("战斗策略目录不存在: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("战斗策略路径不是目录: %s", target)
	}

	return target, nil
}

func resolveCombatStrategyFilePath(rawPath string) (string, error) {
	query := strings.TrimSpace(rawPath)
	if query == "" {
		return "", errors.New("战斗策略文件路径不能为空")
	}

	root, err := resolveCombatStrategyPath(".")
	if err != nil {
		return "", err
	}

	allFiles, err := listAllCombatStrategyFiles(root)
	if err != nil {
		return "", err
	}

	target, err := matchCombatStrategyFile(root, allFiles, query)
	if err != nil {
		return "", err
	}

	rel, err := filepath.Rel(root, target)
	if err != nil {
		return "", fmt.Errorf("校验战斗策略文件路径失败: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("目标文件超出战斗策略目录范围: %s", target)
	}

	if !strings.EqualFold(filepath.Ext(target), ".txt") {
		return "", fmt.Errorf("战斗策略文件必须是 txt: %s", target)
	}

	info, err := os.Stat(target)
	if err != nil {
		return "", fmt.Errorf("战斗策略文件不存在: %w", err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("战斗策略路径不是文件: %s", target)
	}

	return target, nil
}

func listAllCombatStrategyFiles(root string) ([]string, error) {
	files := make([]string, 0)

	err := bgipath.WalkDirFollowSymlinks(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if !strings.EqualFold(filepath.Ext(d.Name()), ".txt") {
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("遍历战斗策略文件失败: %w", err)
	}

	sort.Strings(files)
	return files, nil
}

func matchCombatStrategyFile(root string, allFiles []string, query string) (string, error) {
	normalizedQuery := normalizeStrategyQuery(query)
	if normalizedQuery == "" {
		return "", errors.New("战斗策略文件路径不能为空")
	}

	exactMatches := make([]string, 0)
	baseMatches := make([]string, 0)
	fuzzyMatches := make([]string, 0)

	for _, path := range allFiles {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return "", fmt.Errorf("匹配战斗策略文件失败: %w", err)
		}

		relSlash := filepath.ToSlash(rel)
		relNoExt := strings.TrimSuffix(relSlash, filepath.Ext(relSlash))
		baseName := filepath.Base(relSlash)
		baseNoExt := strings.TrimSuffix(baseName, filepath.Ext(baseName))

		normalizedRel := normalizeStrategyQuery(relSlash)
		normalizedRelNoExt := normalizeStrategyQuery(relNoExt)
		normalizedBase := normalizeStrategyQuery(baseName)
		normalizedBaseNoExt := normalizeStrategyQuery(baseNoExt)

		if normalizedRel == normalizedQuery || normalizedRelNoExt == normalizedQuery {
			exactMatches = append(exactMatches, path)
			continue
		}
		if normalizedBase == normalizedQuery || normalizedBaseNoExt == normalizedQuery {
			baseMatches = append(baseMatches, path)
			continue
		}
		if strings.Contains(normalizedRel, normalizedQuery) || strings.Contains(normalizedBase, normalizedQuery) {
			fuzzyMatches = append(fuzzyMatches, path)
		}
	}

	switch {
	case len(exactMatches) == 1:
		return exactMatches[0], nil
	case len(exactMatches) > 1:
		return "", buildCombatStrategyAmbiguousError(root, "找到多个同路径候选策略文件", exactMatches)
	case len(baseMatches) == 1:
		return baseMatches[0], nil
	case len(baseMatches) > 1:
		return "", buildCombatStrategyAmbiguousError(root, "找到多个同名策略文件", baseMatches)
	case len(fuzzyMatches) == 1:
		return fuzzyMatches[0], nil
	case len(fuzzyMatches) > 1:
		return "", buildCombatStrategyAmbiguousError(root, "根据关键字匹配到多个策略文件", fuzzyMatches)
	default:
		return "", fmt.Errorf("未找到策略文件: %s", query)
	}
}

func buildCombatStrategyAmbiguousError(root, prefix string, paths []string) error {
	choices := make([]string, 0, len(paths))
	for _, path := range paths {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			choices = append(choices, filepath.ToSlash(path))
			continue
		}
		choices = append(choices, filepath.ToSlash(rel))
	}
	sort.Strings(choices)
	return fmt.Errorf("%s，请说得更具体一些：%s", prefix, strings.Join(choices, "、"))
}

func normalizeStrategyQuery(value string) string {
	value = filepath.ToSlash(strings.TrimSpace(value))
	value = strings.TrimSuffix(value, ".txt")
	value = strings.ToLower(value)
	value = strings.ReplaceAll(value, " ", "")
	value = strings.ReplaceAll(value, "\t", "")
	return value
}

func parseCombatStrategyCommand(command string) ([]string, error) {
	parts := strings.FieldsFunc(strings.TrimSpace(command), func(r rune) bool {
		return unicode.IsSpace(r) || r == ',' || r == '，' || r == '、' || r == '/' || r == '|'
	})

	names := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		names = append(names, part)
	}

	if len(names) != 4 {
		return nil, errors.New("战斗策略命令格式错误，请按'四个角色名字'的方式输入，例如：钟离 雷电将军 纳西妲 芙宁娜")
	}

	return names, nil
}

func findUniversalCombatStrategyTemplates() ([]string, error) {
	root, err := resolveCombatStrategyPath(".")
	if err != nil {
		return nil, err
	}

	templates := make([]string, 0)
	err = bgipath.WalkDirFollowSymlinks(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if !strings.EqualFold(filepath.Ext(d.Name()), ".txt") {
			return nil
		}
		if !strings.Contains(d.Name(), "万能战斗策略") {
			return nil
		}
		templates = append(templates, path)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("搜索万能战斗策略模板失败: %w", err)
	}
	if len(templates) == 0 {
		return nil, errors.New("未找到任何'万能战斗策略'模板文件")
	}

	sort.Strings(templates)
	return templates, nil
}

func collectCombatStrategyCandidates(templatePaths []string, roleName string) ([]combatStrategyCandidate, error) {
	candidates := make([]combatStrategyCandidate, 0)

	for _, templatePath := range templatePaths {
		data, err := os.ReadFile(templatePath)
		if err != nil {
			return nil, fmt.Errorf("读取万能战斗策略模板失败: %w", err)
		}

		lines := strings.Split(string(data), "\n")
		for idx, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "//") {
				continue
			}
			if !strings.HasPrefix(trimmed, roleName) {
				continue
			}

			rest := strings.TrimPrefix(trimmed, roleName)
			if rest == "" {
				continue
			}

			runes := []rune(rest)
			if len(runes) == 0 || !unicode.IsSpace(runes[0]) {
				continue
			}

			candidates = append(candidates, combatStrategyCandidate{
				Path:    templatePath,
				Line:    idx + 1,
				Content: trimmed,
			})
		}
	}

	return dedupeCombatStrategyCandidates(candidates), nil
}

func dedupeCombatStrategyCandidates(candidates []combatStrategyCandidate) []combatStrategyCandidate {
	seen := make(map[string]struct{}, len(candidates))
	result := make([]combatStrategyCandidate, 0, len(candidates))

	for _, candidate := range candidates {
		if _, ok := seen[candidate.Content]; ok {
			continue
		}
		seen[candidate.Content] = struct{}{}
		result = append(result, candidate)
	}

	return result
}

func writeGeneratedCombatStrategy(names []string, content string) (string, error) {
	root, err := resolveCombatStrategyPath(".")
	if err != nil {
		return "", err
	}

	outputDir := filepath.Join(root, "AI生成")
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return "", fmt.Errorf("创建 AI 战斗策略目录失败: %w", err)
	}

	fileNameParts := make([]string, 0, len(names))
	for _, name := range names {
		fileNameParts = append(fileNameParts, sanitizeCombatStrategyFileName(name))
	}

	fileName := strings.Join(fileNameParts, "-") + ".txt"
	outputPath := filepath.Join(outputDir, fileName)
	if _, err := os.Stat(outputPath); err == nil {
		fileName = strings.Join(fileNameParts, "-") + "-" + time.Now().Format("20060102-150405") + ".txt"
		outputPath = filepath.Join(outputDir, fileName)
	}
	if err := os.WriteFile(outputPath, []byte(content), 0644); err != nil {
		return "", fmt.Errorf("写入 AI 战斗策略文件失败: %w", err)
	}

	return outputPath, nil
}

func sanitizeCombatStrategyFileName(name string) string {
	replacer := strings.NewReplacer(
		"<", "_",
		">", "_",
		":", "_",
		"\"", "_",
		"/", "_",
		"\\", "_",
		"|", "_",
		"?", "_",
		"*", "_",
	)
	return replacer.Replace(strings.TrimSpace(name))
}

func tryHandleCombatStrategyPrompt(prompt string) (string, bool, error) {
	trimmed := strings.TrimSpace(prompt)
	if trimmed == "" {
		return "", false, nil
	}

	// 只保留直接粘贴战斗策略内容的快捷路径，其余全部交给 agent 自行调用工具
	if content, ok := extractCreateCombatStrategyContent(trimmed); ok {
		result, err := createCombatStrategyFromContent(content)
		if err != nil {
			return "", true, err
		}
		return formatCreateCombatStrategyResult(result), true, nil
	}

	return "", false, nil
}

func extractCreateCombatStrategyContent(prompt string) (string, bool) {
	if !(strings.Contains(prompt, "创建") || strings.Contains(prompt, "生成")) {
		return "", false
	}
	if !strings.Contains(prompt, "战斗策略") {
		return "", false
	}

	markers := []string{"内容是：", "内容是:", "内容：", "内容:", "如下：", "如下:"}
	for _, marker := range markers {
		index := strings.Index(prompt, marker)
		if index < 0 {
			continue
		}

		content := strings.TrimSpace(prompt[index+len(marker):])
		if looksLikeCombatStrategyContent(content) {
			return content, true
		}
	}

	return "", false
}

func looksLikeCombatStrategyContent(content string) bool {
	content = strings.TrimSpace(content)
	if content == "" {
		return false
	}

	lines := strings.Split(content, "\n")
	validLines := 0
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "//") {
			validLines++
			continue
		}
		if strings.Contains(trimmed, "keypress(") || strings.Contains(trimmed, "attack(") || strings.Contains(trimmed, "wait(") || strings.Contains(trimmed, "keydown(") || strings.Contains(trimmed, "dash(") || strings.Contains(trimmed, "charge(") || strings.Contains(trimmed, "click(") || strings.Contains(trimmed, "moveby(") || strings.Contains(trimmed, " e,") || strings.Contains(trimmed, " q,") {
			validLines++
		}
	}

	return validLines > 0
}

func listCombatStrategies(path string) (*listCombatStrategiesOutput, error) {
	strategyRoot, err := resolveCombatStrategyPath(path)
	if err != nil {
		return nil, err
	}

	strategies := make([]string, 0)
	err = bgipath.WalkDirFollowSymlinks(strategyRoot, func(currentPath string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if !strings.EqualFold(filepath.Ext(d.Name()), ".txt") {
			return nil
		}

		rel, err := filepath.Rel(strategyRoot, currentPath)
		if err != nil {
			return err
		}
		strategies = append(strategies, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("读取战斗策略目录失败: %w", err)
	}

	sort.Strings(strategies)
	return &listCombatStrategiesOutput{
		Path:       strategyRoot,
		Strategies: strategies,
	}, nil
}

func readCombatStrategy(query string) (*readCombatStrategyOutput, error) {
	targetPath, err := resolveCombatStrategyFilePath(query)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(targetPath)
	if err != nil {
		return nil, fmt.Errorf("读取战斗策略失败: %w", err)
	}

	content := string(data)
	if len(content) > 64*1024 {
		content = content[:64*1024] + "\n...[truncated]"
	}

	return &readCombatStrategyOutput{
		Path:    targetPath,
		Content: content,
	}, nil
}

func createCombatStrategy(command string) (*createCombatStrategyOutput, error) {
	names, err := parseCombatStrategyCommand(command)
	if err != nil {
		return nil, err
	}

	templatePaths, err := findUniversalCombatStrategyTemplates()
	if err != nil {
		return nil, err
	}

	candidatesByName := make(map[string][]combatStrategyCandidate, len(names))
	for _, name := range names {
		candidates, err := collectCombatStrategyCandidates(templatePaths, name)
		if err != nil {
			return nil, err
		}
		if len(candidates) == 0 {
			return nil, fmt.Errorf("在万能战斗策略中未找到角色 %s 的策略，请检查角色名是否正确", name)
		}
		candidatesByName[name] = candidates
	}

	var builder strings.Builder
	warnings := make([]string, 0)

	builder.WriteString("// AI 自动生成战斗策略\n")
	builder.WriteString("// 命令: " + strings.Join(names, " ") + "\n")
	builder.WriteString("// 生成时间: " + time.Now().Format("2006-01-02 15:04:05") + "\n")
	builder.WriteString("// 来源模板:\n")
	for _, templatePath := range templatePaths {
		builder.WriteString("// - " + templatePath + "\n")
	}
	builder.WriteString("\n")

	for _, name := range names {
		candidates := candidatesByName[name]
		builder.WriteString(candidates[0].Content + "\n")

		if len(candidates) > 1 {
			warnings = append(warnings, fmt.Sprintf("角色 %s 在模板中有 %d 条候选策略，已默认使用第一条，其余已作为注释写入文件", name, len(candidates)))
			builder.WriteString("// 备选策略:\n")
			for _, candidate := range candidates[1:] {
				builder.WriteString("// " + candidate.Content + "\n")
			}
		}
	}

	content := builder.String()
	outputPath, err := writeGeneratedCombatStrategy(names, content)
	if err != nil {
		return nil, err
	}

	return &createCombatStrategyOutput{
		Path:       outputPath,
		Characters: names,
		Templates:  templatePaths,
		Content:    content,
		Warnings:   warnings,
	}, nil
}

func createCombatStrategyFromContent(content string) (*createCombatStrategyOutput, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, errors.New("战斗策略内容不能为空")
	}

	characters := extractCharactersFromStrategyContent(content)
	if len(characters) == 0 {
		characters = []string{"自定义战斗策略"}
	}

	var builder strings.Builder
	builder.WriteString("// AI 按用户提供内容创建战斗策略\n")
	builder.WriteString("// 生成时间: " + time.Now().Format("2006-01-02 15:04:05") + "\n\n")
	builder.WriteString(content)
	if !strings.HasSuffix(content, "\n") {
		builder.WriteString("\n")
	}

	finalContent := builder.String()
	outputPath, err := writeGeneratedCombatStrategy(characters, finalContent)
	if err != nil {
		return nil, err
	}

	return &createCombatStrategyOutput{
		Path:       outputPath,
		Characters: characters,
		Templates:  nil,
		Content:    finalContent,
	}, nil
}

func extractCharactersFromStrategyContent(content string) []string {
	lines := strings.Split(content, "\n")
	seen := make(map[string]struct{})
	characters := make([]string, 0, 4)

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") {
			continue
		}

		fields := strings.Fields(trimmed)
		if len(fields) == 0 {
			continue
		}

		name := strings.TrimSpace(fields[0])
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		characters = append(characters, name)
		if len(characters) >= 4 {
			break
		}
	}

	return characters
}

func formatListCombatStrategiesResult(result *listCombatStrategiesOutput) string {
	if result == nil || len(result.Strategies) == 0 {
		return "没有找到任何战斗策略 txt 文件。"
	}
	return "已找到以下战斗策略：\n" + strings.Join(result.Strategies, "\n")
}

func formatReadCombatStrategyResult(result *readCombatStrategyOutput) string {
	if result == nil {
		return "读取战斗策略失败。"
	}
	return fmt.Sprintf("已读取战斗策略文件：%s\n\n```txt\n%s\n```", result.Path, result.Content)
}

func formatCreateCombatStrategyResult(result *createCombatStrategyOutput) string {
	if result == nil {
		return "生成战斗策略失败。"
	}

	var builder strings.Builder
	builder.WriteString("已生成战斗策略文件：")
	builder.WriteString(result.Path)
	builder.WriteString("\n\n```txt\n")
	builder.WriteString(result.Content)
	builder.WriteString("\n```")

	if len(result.Warnings) > 0 {
		builder.WriteString("\n\n提示：\n")
		builder.WriteString(strings.Join(result.Warnings, "\n"))
	}

	return builder.String()
}

func summarizeTodayLog(dateSpec string) (*summarizeTodayLogOutput, error) {
	selectedDate, err := resolveLogDateSelection(dateSpec, "")
	if err != nil {
		return nil, err
	}

	logFile, err := resolveTodayLogFilePath(selectedDate)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(logFile)
	if err != nil {
		return nil, fmt.Errorf("读取%s日志失败: %w", selectedDate.Date, err)
	}

	lines := strings.Split(string(data), "\n")
	detail := parseTodayLogDetailData(lines)
	errorSeen := make(map[string]struct{})
	pickupCounter := make(map[string]int)
	pathGroupCompleted := make([]string, 0)
	pathGroupSeen := make(map[string]struct{})
	errorsList := make([]string, 0)
	efficiencies := make([]float64, 0, len(detail.Routes))
	for _, route := range detail.Routes {
		efficiencies = append(efficiencies, route.Efficiency)
	}
	for _, pickup := range detail.Pickups {
		pickupCounter[pickup.Item]++
	}

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}

		if strings.Contains(line, "路径组") && strings.Contains(line, "所有任务运行完成") {
			if _, ok := pathGroupSeen[line]; !ok {
				pathGroupSeen[line] = struct{}{}
				pathGroupCompleted = append(pathGroupCompleted, line)
			}
		}

		if looksLikeLogError(line) {
			normalized := shrinkMemoryText(line, 200)
			if _, ok := errorSeen[normalized]; !ok {
				errorSeen[normalized] = struct{}{}
				errorsList = append(errorsList, normalized)
			}
		}
	}

	gainSummary := buildGainSummary(pickupCounter, efficiencies, pathGroupCompleted)
	executionSummary := buildTodayLogExecutionSummary(detail, lines, pathGroupCompleted)
	routeSummary := buildTodayLogRouteSummary(detail.Routes)
	deathSummary := buildTodayLogDeathSummary(detail.Deaths)
	keyMoments := buildTodayLogKeyMoments(detail)

	// 构建分类统计
	pickupCategories := buildPickupCategories(pickupCounter)
	configGroupTypes := buildConfigGroupTypeStats(detail.ConfigGroups, detail.ConfigRuns)

	return &summarizeTodayLogOutput{
		Date:             selectedDate.Date,
		LogFile:          logFile,
		TotalLines:       len(lines),
		ConfigGroupCount: len(detail.ConfigGroups),
		ConfigGroups:     detail.ConfigGroups,
		DeathCount:       len(detail.Deaths),
		ErrorCount:       len(errorsList),
		Errors:           errorsList,
		GainSummary:      localizeLogDateLines(gainSummary, selectedDate.Date),
		ExecutionSummary: localizeLogDateLines(executionSummary, selectedDate.Date),
		RouteSummary:     localizeLogDateLines(routeSummary, selectedDate.Date),
		DeathSummary:     localizeLogDateLines(deathSummary, selectedDate.Date),
		KeyMoments:       localizeLogDateLines(keyMoments, selectedDate.Date),
		PickupCategories: pickupCategories,
		ConfigGroupTypes: configGroupTypes,
	}, nil
}

func resolveTodayLogFilePath(selectedDate logDateSelection) (string, error) {
	logDir := filepath.Join(strings.TrimSpace(config.Cfg.BetterGIAddress), "log")
	if strings.TrimSpace(config.Cfg.BetterGIAddress) == "" {
		return "", errors.New("BetterGIAddress 为空，无法定位 log 文件夹")
	}

	targetDate := selectedDate.Time.Format("20060102")
	entries, err := os.ReadDir(logDir)
	if err != nil {
		return "", fmt.Errorf("读取 log 文件夹失败: %w", err)
	}

	candidates := make([]string, 0)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(strings.ToLower(name), ".log") {
			continue
		}
		if strings.Contains(name, targetDate) {
			candidates = append(candidates, filepath.Join(logDir, name))
		}
	}
	if len(candidates) > 0 {
		sort.Strings(candidates)
		return candidates[len(candidates)-1], nil
	}

	if configured := strings.TrimSpace(config.Cfg.BgiLog); configured != "" {
		configuredPath := filepath.Join(logDir, configured)
		if strings.Contains(configured, targetDate) {
			if _, err := os.Stat(configuredPath); err == nil {
				return configuredPath, nil
			}
		}
		if targetDate == time.Now().Format("20060102") {
			if _, err := os.Stat(configuredPath); err == nil {
				return configuredPath, nil
			}
		}
	}

	return "", fmt.Errorf("未找到 %s 的 BetterGI 日志文件", selectedDate.Date)
}

func resolveLogDateSelection(explicitDate, fallbackText string) (logDateSelection, error) {
	now := time.Now()
	if selection, ok, err := parseLogDateSelection(explicitDate, now); err != nil {
		return logDateSelection{}, err
	} else if ok {
		return selection, nil
	}

	if selection, ok, err := extractLogDateSelectionFromText(fallbackText, now); err != nil {
		return logDateSelection{}, err
	} else if ok {
		return selection, nil
	}

	return logDateSelection{
		Time: now,
		Date: now.Format("2006-01-02"),
	}, nil
}

func parseLogDateSelection(raw string, now time.Time) (logDateSelection, bool, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return logDateSelection{}, false, nil
	}

	return parseSingleLogDateSelection(trimmed, now)
}

func extractLogDateSelectionFromText(text string, now time.Time) (logDateSelection, bool, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return logDateSelection{}, false, nil
	}

	keywordDates := []string{"前天", "昨天", "昨日", "今天", "今日"}
	for _, keyword := range keywordDates {
		if strings.Contains(trimmed, keyword) {
			return parseSingleLogDateSelection(keyword, now)
		}
	}

	patterns := []*regexp.Regexp{
		regexp.MustCompile(`\d{4}[年/-]\d{1,2}[月/-]\d{1,2}(?:日|号)?`),
		regexp.MustCompile(`\d{1,2}月\d{1,2}(?:日|号)`),
	}
	for _, pattern := range patterns {
		match := pattern.FindString(trimmed)
		if match == "" {
			continue
		}
		return parseSingleLogDateSelection(match, now)
	}

	return logDateSelection{}, false, nil
}

func parseSingleLogDateSelection(raw string, now time.Time) (logDateSelection, bool, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return logDateSelection{}, false, nil
	}

	switch trimmed {
	case "今天", "今日":
		return logDateSelection{Time: now, Date: now.Format("2006-01-02")}, true, nil
	case "昨天", "昨日":
		target := now.AddDate(0, 0, -1)
		return logDateSelection{Time: target, Date: target.Format("2006-01-02")}, true, nil
	case "前天":
		target := now.AddDate(0, 0, -2)
		return logDateSelection{Time: target, Date: target.Format("2006-01-02")}, true, nil
	}

	layouts := []string{"2006-1-2", "2006/1/2", "2006年1月2日", "2006年1月2号", "2006-01-02", "2006/01/02"}
	for _, layout := range layouts {
		if parsed, err := time.ParseInLocation(layout, trimmed, now.Location()); err == nil {
			return logDateSelection{Time: parsed, Date: parsed.Format("2006-01-02")}, true, nil
		}
	}

	monthDayPattern := regexp.MustCompile(`^(\d{1,2})月(\d{1,2})(?:日|号)$`)
	if matches := monthDayPattern.FindStringSubmatch(trimmed); len(matches) == 3 {
		month, _ := strconv.Atoi(matches[1])
		day, _ := strconv.Atoi(matches[2])
		parsed := time.Date(now.Year(), time.Month(month), day, 0, 0, 0, 0, now.Location())
		if parsed.Month() != time.Month(month) || parsed.Day() != day {
			return logDateSelection{}, false, fmt.Errorf("无法识别日期: %s", trimmed)
		}
		return logDateSelection{Time: parsed, Date: parsed.Format("2006-01-02")}, true, nil
	}

	return logDateSelection{}, false, fmt.Errorf("无法识别日期: %s", trimmed)
}

func localizeLogDateLines(lines []string, date string) []string {
	if len(lines) == 0 {
		return nil
	}

	localized := make([]string, 0, len(lines))
	for _, line := range lines {
		localized = append(localized, localizeLogDateText(line, date))
	}
	return localized
}

func localizeLogDateText(text, date string) string {
	if strings.TrimSpace(text) == "" || strings.TrimSpace(date) == "" {
		return text
	}

	replacer := strings.NewReplacer(
		"根据今天的日志", "根据"+date+" 的日志",
		"根据今日日志", "根据"+date+" 日志",
		"今天的日志", date+" 的日志",
		"今日日志", date+" 日志",
		"今天日志", date+" 日志",
	)
	return replacer.Replace(text)
}

func looksLikeLogError(line string) bool {
	if strings.Contains(line, "[ERR]") || strings.Contains(line, "[WRN]") {
		return true
	}

	keywords := []string{
		"失败",
		"出错",
		"错误",
		"未识别到突发任务",
		"OCR 识别失败",
		"执行路径时出错",
		"传送点未激活或不存在",
		"存在角色被击败",
		"复苏界面",
		"背包满OCR",
	}
	for _, keyword := range keywords {
		if strings.Contains(line, keyword) {
			return true
		}
	}
	return false
}

func buildGainSummary(pickupCounter map[string]int, efficiencies []float64, pathGroupCompleted []string) []string {
	lines := make([]string, 0)

	totalPickups := 0
	type pickupStat struct {
		Name  string
		Count int
	}
	stats := make([]pickupStat, 0, len(pickupCounter))
	for name, count := range pickupCounter {
		totalPickups += count
		stats = append(stats, pickupStat{Name: name, Count: count})
	}
	sort.Slice(stats, func(i, j int) bool {
		if stats[i].Count == stats[j].Count {
			return stats[i].Name < stats[j].Name
		}
		return stats[i].Count > stats[j].Count
	})

	if totalPickups > 0 {
		lines = append(lines, fmt.Sprintf("今日共记录到 %d 次拾取/交互。", totalPickups))
	}
	if len(stats) > 0 {
		top := 5
		if len(stats) < top {
			top = len(stats)
		}
		items := make([]string, 0, top)
		for _, item := range stats[:top] {
			items = append(items, fmt.Sprintf("%s x%d", item.Name, item.Count))
		}
		lines = append(lines, "高频收益项："+strings.Join(items, "、"))
	}

	if len(efficiencies) > 0 {
		var total float64
		maxValue := efficiencies[0]
		for _, value := range efficiencies {
			total += value
			if value > maxValue {
				maxValue = value
			}
		}
		lines = append(lines, fmt.Sprintf("路线分均效率平均值 %.2f，最高 %.2f。", total/float64(len(efficiencies)), maxValue))
	}

	if len(pathGroupCompleted) > 0 {
		lines = append(lines, "已完成的路径组："+strings.Join(pathGroupCompleted, "；"))
	}

	if len(lines) == 0 {
		lines = append(lines, "今天的日志里没有识别到明显的收益统计。")
	}

	return lines
}

func buildTodayLogExecutionSummary(detail *todayLogDetailData, lines []string, pathGroupCompleted []string) []string {
	summary := make([]string, 0)
	summary = append(summary, fmt.Sprintf("今日日志共遍历 %d 行内容。", len(lines)))
	summary = append(summary, fmt.Sprintf("识别到 %d 个配置组、%d 条路线效率记录、%d 条交互/拾取记录。", len(detail.ConfigGroups), len(detail.Routes), len(detail.Pickups)))
	if len(pathGroupCompleted) > 0 {
		summary = append(summary, "完成的路径组："+strings.Join(pathGroupCompleted, "；"))
	}
	if len(detail.Errors) > 0 {
		summary = append(summary, fmt.Sprintf("全日志共发现 %d 条错误/异常相关记录。", len(detail.Errors)))
	}
	if len(detail.Deaths) > 0 {
		summary = append(summary, fmt.Sprintf("全日志共发现 %d 次角色死亡/复苏事件。", len(detail.Deaths)))
	}
	return summary
}

func buildTodayLogRouteSummary(routes []routeEfficiencyRecord) []string {
	if len(routes) == 0 {
		return []string{"今天的日志里没有识别到路线效率记录。"}
	}

	ordered := append([]routeEfficiencyRecord(nil), routes...)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Efficiency == ordered[j].Efficiency {
			return ordered[i].Time < ordered[j].Time
		}
		return ordered[i].Efficiency > ordered[j].Efficiency
	})

	lines := make([]string, 0)
	limit := 5
	if len(ordered) < limit {
		limit = len(ordered)
	}
	lines = append(lines, "高效率路线 Top：")
	for _, route := range ordered[:limit] {
		line := fmt.Sprintf("%.2f - %s", route.Efficiency, route.Route)
		if route.PathGroup != "" {
			line += "，" + route.PathGroup
		}
		if route.ConfigGroup != "" {
			line += "，配置组 " + route.ConfigGroup
		}
		if route.Time != "" {
			line += "，时间 " + route.Time
		}
		lines = append(lines, line)
	}

	lowOrdered := append([]routeEfficiencyRecord(nil), ordered...)
	sort.Slice(lowOrdered, func(i, j int) bool {
		if lowOrdered[i].Efficiency == lowOrdered[j].Efficiency {
			return lowOrdered[i].Time < lowOrdered[j].Time
		}
		return lowOrdered[i].Efficiency < lowOrdered[j].Efficiency
	})
	lines = append(lines, "低效率路线 Top：")
	for _, route := range lowOrdered[:limit] {
		line := fmt.Sprintf("%.2f - %s", route.Efficiency, route.Route)
		if route.PathGroup != "" {
			line += "，" + route.PathGroup
		}
		if route.ConfigGroup != "" {
			line += "，配置组 " + route.ConfigGroup
		}
		if route.Time != "" {
			line += "，时间 " + route.Time
		}
		lines = append(lines, line)
	}

	return lines
}

func buildTodayLogDeathSummary(deaths []logRouteEvent) []string {
	if len(deaths) == 0 {
		return []string{"今天的日志里没有识别到角色死亡记录。"}
	}

	type stat struct {
		Route string
		Count int
	}
	counter := make(map[string]int)
	for _, death := range deaths {
		route := death.Route
		if route == "" {
			route = "未定位到具体路线"
		}
		counter[route]++
	}
	stats := make([]stat, 0, len(counter))
	for route, count := range counter {
		stats = append(stats, stat{Route: route, Count: count})
	}
	sort.Slice(stats, func(i, j int) bool {
		if stats[i].Count == stats[j].Count {
			return stats[i].Route < stats[j].Route
		}
		return stats[i].Count > stats[j].Count
	})

	lines := []string{fmt.Sprintf("今天共识别到 %d 次角色死亡/复苏事件。", len(deaths))}
	limit := 5
	if len(stats) < limit {
		limit = len(stats)
	}
	for _, item := range stats[:limit] {
		lines = append(lines, fmt.Sprintf("%s：%d 次", item.Route, item.Count))
	}
	return lines
}

func buildTodayLogKeyMoments(detail *todayLogDetailData) []string {
	if len(detail.Entries) == 0 {
		return []string{"今天的日志里没有可供提取的关键事件。"}
	}

	keyMoments := make([]string, 0)
	patterns := []string{
		"配置组 ",
		"当前进度：执行路线",
		"路径组",
		"检测到复苏界面",
		"执行路径时候发生错误",
		"当前路线分均效率为",
	}
	for _, entry := range detail.Entries {
		for _, pattern := range patterns {
			if strings.Contains(entry.Message, pattern) {
				line := ""
				if entry.Time != "" {
					line += "[" + entry.Time + "] "
				}
				if entry.Route != "" && strings.Contains(entry.Message, "当前进度：执行路线") == false {
					line += entry.Route + " -> "
				}
				line += entry.Message
				keyMoments = append(keyMoments, line)
				break
			}
		}
		if len(keyMoments) >= 20 {
			break
		}
	}
	if len(keyMoments) == 0 {
		return []string{"今天的日志里没有命中预设关键事件，但完整内容已被遍历。"}
	}
	return keyMoments
}

func formatTodayLogSummaryResult(result *summarizeTodayLogOutput) string {
	if result == nil {
		return "今日日志总结失败。"
	}

	dateLabel := strings.TrimSpace(result.Date)
	if dateLabel == "" {
		dateLabel = time.Now().Format("2006-01-02")
	}

	var builder strings.Builder
	builder.WriteString(dateLabel)
	builder.WriteString(" 日志总结\n")
	builder.WriteString("日志文件：")
	builder.WriteString(result.LogFile)
	builder.WriteString("\n")
	builder.WriteString(fmt.Sprintf("日志总行数：%d\n\n", result.TotalLines))

	builder.WriteString(fmt.Sprintf("运行配置组：%d 个\n", result.ConfigGroupCount))
	if len(result.ConfigGroups) > 0 {
		builder.WriteString(strings.Join(result.ConfigGroups, "、"))
		builder.WriteString("\n")
	}

	// 新增：配置组类型统计
	if len(result.ConfigGroupTypes) > 0 {
		builder.WriteString("\n配置组类型统计：\n")
		for _, stat := range result.ConfigGroupTypes {
			builder.WriteString(fmt.Sprintf("- %s：%d 个配置组", stat.Type, stat.RunCount))
			if len(stat.Groups) > 0 {
				builder.WriteString(fmt.Sprintf("（%s）", strings.Join(stat.Groups[:minInt(len(stat.Groups), 3)], "、")))
				if len(stat.Groups) > 3 {
					builder.WriteString(fmt.Sprintf(" 等 %d 个", len(stat.Groups)))
				}
			}
			builder.WriteString("\n")
		}
	}

	if len(result.ExecutionSummary) > 0 {
		builder.WriteString("\n执行概览：\n")
		for _, line := range result.ExecutionSummary {
			builder.WriteString("- ")
			builder.WriteString(line)
			builder.WriteString("\n")
		}
	}

	builder.WriteString(fmt.Sprintf("\n角色死亡次数：%d\n", result.DeathCount))
	builder.WriteString(fmt.Sprintf("错误/异常条目：%d\n", result.ErrorCount))

	if len(result.GainSummary) > 0 {
		builder.WriteString("\n收益总结：\n")
		for _, line := range result.GainSummary {
			builder.WriteString("- ")
			builder.WriteString(line)
			builder.WriteString("\n")
		}
	}

	// 新增：分类收益统计
	if len(result.PickupCategories) > 0 {
		builder.WriteString("\n分类收益统计：\n")
		for _, cat := range result.PickupCategories {
			builder.WriteString(fmt.Sprintf("- %s：%d 次", cat.Category, cat.Count))
			if len(cat.Items) > 0 {
				topItems := cat.Items[:minInt(len(cat.Items), 3)]
				builder.WriteString(fmt.Sprintf("（%s）", strings.Join(topItems, "、")))
			}
			builder.WriteString("\n")
		}
	}

	if len(result.RouteSummary) > 0 {
		builder.WriteString("\n路线总结：\n")
		for _, line := range result.RouteSummary {
			builder.WriteString("- ")
			builder.WriteString(line)
			builder.WriteString("\n")
		}
	}

	if len(result.DeathSummary) > 0 {
		builder.WriteString("\n死亡总结：\n")
		for _, line := range result.DeathSummary {
			builder.WriteString("- ")
			builder.WriteString(line)
			builder.WriteString("\n")
		}
	}

	if len(result.Errors) > 0 {
		builder.WriteString("\n主要错误/异常：\n")
		limit := 10
		if len(result.Errors) < limit {
			limit = len(result.Errors)
		}
		for _, line := range result.Errors[:limit] {
			builder.WriteString("- ")
			builder.WriteString(line)
			builder.WriteString("\n")
		}
	}

	if len(result.KeyMoments) > 0 {
		builder.WriteString("\n关键事件：\n")
		limit := 12
		if len(result.KeyMoments) < limit {
			limit = len(result.KeyMoments)
		}
		for _, line := range result.KeyMoments[:limit] {
			builder.WriteString("- ")
			builder.WriteString(line)
			builder.WriteString("\n")
		}
	}

	return strings.TrimSpace(builder.String())
}

func queryTodayLogDetail(query, dateSpec string) (*queryTodayLogDetailOutput, error) {
	selectedDate, err := resolveLogDateSelection(dateSpec, query)
	if err != nil {
		return nil, err
	}

	logFile, err := resolveTodayLogFilePath(selectedDate)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(logFile)
	if err != nil {
		return nil, fmt.Errorf("读取%s日志失败: %w", selectedDate.Date, err)
	}

	detail := parseTodayLogDetailData(strings.Split(string(data), "\n"))
	if len(detail.Routes) == 0 && len(detail.Deaths) == 0 && len(detail.Errors) == 0 && len(detail.Entries) == 0 {
		return nil, fmt.Errorf("%s 日志里没有识别到可用的明细内容", selectedDate.Date)
	}

	average := 0.0
	if len(detail.Routes) > 0 {
		var total float64
		for _, record := range detail.Routes {
			total += record.Efficiency
		}
		average = total / float64(len(detail.Routes))
	}

	topRecords := append([]routeEfficiencyRecord(nil), detail.Routes...)
	sort.Slice(topRecords, func(i, j int) bool {
		if topRecords[i].Efficiency == topRecords[j].Efficiency {
			return topRecords[i].Time < topRecords[j].Time
		}
		return topRecords[i].Efficiency > topRecords[j].Efficiency
	})

	answer := localizeLogDateText(buildTodayLogDetailAnswer(query, average, topRecords, detail), selectedDate.Date)
	var highest *routeEfficiencyRecord
	if len(topRecords) > 0 {
		top := topRecords[0]
		highest = &top
	}

	return &queryTodayLogDetailOutput{
		Date:              selectedDate.Date,
		LogFile:           logFile,
		Query:             query,
		RouteCount:        len(detail.Routes),
		AverageEfficiency: average,
		Highest:           highest,
		DeathCount:        len(detail.Deaths),
		Deaths:            detail.Deaths,
		Answer:            answer,
	}, nil
}

func parseTodayLogDetailData(lines []string) *todayLogDetailData {
	configGroupRegex := regexp.MustCompile(`配置组 "([^"]+)" 加载完成`)
	configGroupEndRegex := regexp.MustCompile(`配置组 "([^"]+)" 执行结束`)
	progressRegex := regexp.MustCompile(`当前进度：执行路线\s+(.+?)，(路径组\d+)`)
	efficiencyRegex := regexp.MustCompile(`当前路线分均效率为\s*([0-9]+(?:\.[0-9]+)?)`)
	pickupRegex := regexp.MustCompile(`交互或拾取："([^"]+)"`)
	timeRegex := regexp.MustCompile(`^\[([0-9:.]+)\]\s+\[([A-Z]+)\]`)

	detail := &todayLogDetailData{
		ConfigGroups: make([]string, 0),
		ConfigRuns:   make([]todayLogConfigGroupRun, 0),
		Routes:       make([]routeEfficiencyRecord, 0),
		Deaths:       make([]logRouteEvent, 0),
		Errors:       make([]logRouteEvent, 0),
		Entries:      make([]logRouteEvent, 0),
		Pickups:      make([]todayLogPickup, 0),
	}
	currentConfigGroup := ""
	configGroupSeen := make(map[string]struct{})
	var pending *routeEfficiencyRecord
	var currentRoute *routeEfficiencyRecord
	activeConfigRunIndex := -1
	lastTimestamp := ""
	lastLevel := ""

	for idx, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}

		if timeMatches := timeRegex.FindStringSubmatch(line); len(timeMatches) == 3 {
			lastTimestamp = strings.TrimSpace(timeMatches[1])
			lastLevel = strings.TrimSpace(timeMatches[2])
			continue
		}

		if matches := configGroupRegex.FindStringSubmatch(line); len(matches) == 2 {
			currentConfigGroup = strings.TrimSpace(matches[1])
			if currentConfigGroup != "" {
				if _, ok := configGroupSeen[currentConfigGroup]; !ok {
					configGroupSeen[currentConfigGroup] = struct{}{}
					detail.ConfigGroups = append(detail.ConfigGroups, currentConfigGroup)
				}
				detail.ConfigRuns = append(detail.ConfigRuns, todayLogConfigGroupRun{
					Name:      currentConfigGroup,
					StartTime: lastTimestamp,
					StartLine: idx + 1,
					Entries:   make([]logRouteEvent, 0),
					Routes:    make([]routeEfficiencyRecord, 0),
					Deaths:    make([]logRouteEvent, 0),
					Errors:    make([]logRouteEvent, 0),
					Pickups:   make([]todayLogPickup, 0),
				})
				activeConfigRunIndex = len(detail.ConfigRuns) - 1
			}
		}

		entry := logRouteEvent{
			Time:        lastTimestamp,
			ConfigGroup: currentConfigGroup,
			Level:       lastLevel,
			Message:     line,
		}
		if currentRoute != nil {
			entry.Route = currentRoute.Route
			entry.PathGroup = currentRoute.PathGroup
			if entry.ConfigGroup == "" {
				entry.ConfigGroup = currentRoute.ConfigGroup
			}
		}
		detail.Entries = append(detail.Entries, entry)
		if activeConfigRunIndex >= 0 {
			detail.ConfigRuns[activeConfigRunIndex].Entries = append(detail.ConfigRuns[activeConfigRunIndex].Entries, entry)
		}

		if matches := progressRegex.FindStringSubmatch(line); len(matches) == 3 {
			record := &routeEfficiencyRecord{
				Route:       strings.TrimSpace(matches[1]),
				PathGroup:   strings.TrimSpace(matches[2]),
				ConfigGroup: currentConfigGroup,
			}
			record.Time = lastTimestamp
			pending = record
			currentRoute = &routeEfficiencyRecord{
				Time:        record.Time,
				ConfigGroup: record.ConfigGroup,
				PathGroup:   record.PathGroup,
				Route:       record.Route,
			}
			continue
		}

		if matches := efficiencyRegex.FindStringSubmatch(line); len(matches) == 2 && pending != nil {
			value, err := strconv.ParseFloat(matches[1], 64)
			if err != nil {
				continue
			}

			record := *pending
			record.Efficiency = value
			if record.Time == "" {
				record.Time = lastTimestamp
			}
			detail.Routes = append(detail.Routes, record)
			if activeConfigRunIndex >= 0 {
				detail.ConfigRuns[activeConfigRunIndex].Routes = append(detail.ConfigRuns[activeConfigRunIndex].Routes, record)
			}
			pending = nil
		}

		if matches := pickupRegex.FindStringSubmatch(line); len(matches) == 2 {
			item := strings.TrimSpace(matches[1])
			if item != "" {
				pickup := todayLogPickup{
					Time:        lastTimestamp,
					ConfigGroup: entry.ConfigGroup,
					PathGroup:   entry.PathGroup,
					Route:       entry.Route,
					Item:        item,
				}
				detail.Pickups = append(detail.Pickups, pickup)
				if activeConfigRunIndex >= 0 {
					detail.ConfigRuns[activeConfigRunIndex].Pickups = append(detail.ConfigRuns[activeConfigRunIndex].Pickups, pickup)
				}
			}
		}

		if strings.Contains(line, "存在角色被击败") || strings.Contains(line, "检测到复苏界面") {
			detail.Deaths = append(detail.Deaths, entry)
			if activeConfigRunIndex >= 0 {
				detail.ConfigRuns[activeConfigRunIndex].Deaths = append(detail.ConfigRuns[activeConfigRunIndex].Deaths, entry)
			}
		}

		if looksLikeLogError(line) {
			detail.Errors = append(detail.Errors, entry)
			if activeConfigRunIndex >= 0 {
				detail.ConfigRuns[activeConfigRunIndex].Errors = append(detail.ConfigRuns[activeConfigRunIndex].Errors, entry)
			}
		}

		if matches := configGroupEndRegex.FindStringSubmatch(line); len(matches) == 2 && activeConfigRunIndex >= 0 {
			name := strings.TrimSpace(matches[1])
			if name == detail.ConfigRuns[activeConfigRunIndex].Name {
				detail.ConfigRuns[activeConfigRunIndex].EndTime = lastTimestamp
				detail.ConfigRuns[activeConfigRunIndex].EndLine = idx + 1
				detail.ConfigRuns[activeConfigRunIndex].IsFinished = true
				activeConfigRunIndex = -1
				currentConfigGroup = ""
			}
		}
	}

	if activeConfigRunIndex >= 0 {
		detail.ConfigRuns[activeConfigRunIndex].EndLine = len(lines)
	}

	return detail
}

func buildTodayLogDetailAnswer(query string, average float64, topRecords []routeEfficiencyRecord, detail *todayLogDetailData) string {
	var builder strings.Builder
	normalizedQuery := strings.TrimSpace(query)

	if configName, ok := detectConfigGroupMention(normalizedQuery, detail); ok {
		return buildConfigGroupFocusedAnswer(configName, detail)
	}

	if strings.Contains(normalizedQuery, "拾取") || strings.Contains(normalizedQuery, "交互") || strings.Contains(normalizedQuery, "交换") || strings.Contains(normalizedQuery, "材料") {
		if answer, ok := buildPickupDetailAnswer(normalizedQuery, detail.Pickups); ok {
			return answer
		}
	}

	if strings.Contains(normalizedQuery, "角色死亡") || strings.Contains(normalizedQuery, "被击败") || strings.Contains(normalizedQuery, "复苏界面") {
		return buildDeathDetailAnswer(detail.Deaths)
	}

	if strings.Contains(normalizedQuery, "错误") || strings.Contains(normalizedQuery, "异常") || strings.Contains(normalizedQuery, "失败") || strings.Contains(normalizedQuery, "出错") {
		return buildErrorDetailAnswer(detail.Errors)
	}

	if strings.Contains(normalizedQuery, "配置组") && (strings.Contains(normalizedQuery, "多少") || strings.Contains(normalizedQuery, "几个") || strings.Contains(normalizedQuery, "哪些") || strings.Contains(normalizedQuery, "什么")) {
		return buildConfigGroupDetailAnswer(detail.ConfigGroups)
	}

	if answer, ok := buildSpecificRouteEfficiencyAnswer(normalizedQuery, average, topRecords); ok {
		return answer
	}

	if answer, ok := buildGenericLogQueryAnswer(normalizedQuery, detail, topRecords); ok {
		return answer
	}

	if len(topRecords) == 0 {
		if len(detail.Deaths) > 0 {
			return buildDeathDetailAnswer(detail.Deaths)
		}
		return "今日日志里没有可用的路线效率明细。"
	}

	highest := topRecords[0]
	if strings.Contains(normalizedQuery, "哪条路线") || strings.Contains(normalizedQuery, "哪一条路线") || strings.Contains(normalizedQuery, "最高") {
		builder.WriteString(fmt.Sprintf("今日日志里，路线分均效率最高的是：%s\n", highest.Route))
		builder.WriteString(fmt.Sprintf("最高效率：%.2f\n", highest.Efficiency))
		if highest.ConfigGroup != "" {
			builder.WriteString("配置组：")
			builder.WriteString(highest.ConfigGroup)
			builder.WriteString("\n")
		}
		if highest.PathGroup != "" {
			builder.WriteString("路径组：")
			builder.WriteString(highest.PathGroup)
			builder.WriteString("\n")
		}
		if highest.Time != "" {
			builder.WriteString("出现时间：")
			builder.WriteString(highest.Time)
			builder.WriteString("\n")
		}
		builder.WriteString(fmt.Sprintf("今日共统计 %d 条路线效率记录，平均值 %.2f。", len(topRecords), average))
	} else {
		builder.WriteString(fmt.Sprintf("今日日志共统计 %d 条路线效率记录，平均值 %.2f。\n", len(topRecords), average))
		builder.WriteString(fmt.Sprintf("最高效率路线：%s（%.2f）", highest.Route, highest.Efficiency))
		if highest.PathGroup != "" {
			builder.WriteString("，")
			builder.WriteString(highest.PathGroup)
		}
		if highest.ConfigGroup != "" {
			builder.WriteString("，配置组 ")
			builder.WriteString(highest.ConfigGroup)
		}
	}

	top := 5
	if len(topRecords) < top {
		top = len(topRecords)
	}
	if top > 0 {
		builder.WriteString("\n前几条高效率路线：")
		for i := 0; i < top; i++ {
			record := topRecords[i]
			builder.WriteString(fmt.Sprintf("\n- %.2f：%s", record.Efficiency, record.Route))
			if record.PathGroup != "" {
				builder.WriteString("（")
				builder.WriteString(record.PathGroup)
				builder.WriteString("）")
			}
		}
	}

	return strings.TrimSpace(builder.String())
}

func buildSpecificRouteEfficiencyAnswer(query string, average float64, topRecords []routeEfficiencyRecord) (string, bool) {
	if len(topRecords) == 0 {
		return "", false
	}

	numberRegex := regexp.MustCompile(`\d+(?:\.\d+)?`)
	numbers := numberRegex.FindAllString(query, -1)
	if len(numbers) == 0 {
		return "", false
	}

	var matches []routeEfficiencyRecord
	for _, raw := range numbers {
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			continue
		}
		for _, record := range topRecords {
			if absFloat(record.Efficiency-value) < 0.01 {
				matches = append(matches, record)
			}
		}
	}
	if len(matches) == 0 {
		return "", false
	}

	var builder strings.Builder
	builder.WriteString(fmt.Sprintf("根据今日日志，和你提到的数值最匹配的是这些路线（今日平均值 %.2f）：", average))
	limit := 5
	if len(matches) < limit {
		limit = len(matches)
	}
	for _, record := range matches[:limit] {
		builder.WriteString(fmt.Sprintf("\n- %.2f：%s", record.Efficiency, record.Route))
		if record.PathGroup != "" {
			builder.WriteString("，")
			builder.WriteString(record.PathGroup)
		}
		if record.ConfigGroup != "" {
			builder.WriteString("，配置组 ")
			builder.WriteString(record.ConfigGroup)
		}
		if record.Time != "" {
			builder.WriteString("，时间 ")
			builder.WriteString(record.Time)
		}
	}

	return strings.TrimSpace(builder.String()), true
}

func buildConfigGroupDetailAnswer(configGroups []string) string {
	if len(configGroups) == 0 {
		return "今日日志里没有识别到配置组记录。"
	}
	return fmt.Sprintf("今日日志里共识别到 %d 个配置组：%s", len(configGroups), strings.Join(configGroups, "、"))
}

func detectConfigGroupMention(query string, detail *todayLogDetailData) (string, bool) {
	if detail == nil || len(detail.ConfigGroups) == 0 {
		return "", false
	}

	groups := append([]string(nil), detail.ConfigGroups...)
	sort.Slice(groups, func(i, j int) bool {
		return len([]rune(groups[i])) > len([]rune(groups[j]))
	})
	for _, name := range groups {
		if name == "" {
			continue
		}
		if strings.Contains(query, name) {
			return name, true
		}
	}
	return "", false
}

func buildConfigGroupFocusedAnswer(configGroup string, detail *todayLogDetailData) string {
	runs := make([]todayLogConfigGroupRun, 0)
	for _, run := range detail.ConfigRuns {
		if strings.TrimSpace(run.Name) == strings.TrimSpace(configGroup) {
			runs = append(runs, run)
		}
	}
	if len(runs) == 0 {
		return fmt.Sprintf("今日日志里没有找到配置组 %s 的执行区间。", configGroup)
	}

	totalEntries := 0
	totalRoutes := 0
	totalDeaths := 0
	totalErrors := 0
	allRoutes := make([]routeEfficiencyRecord, 0)
	allPickups := make([]todayLogPickup, 0)
	highlights := make([]string, 0)
	for _, run := range runs {
		totalEntries += len(run.Entries)
		totalRoutes += len(run.Routes)
		totalDeaths += len(run.Deaths)
		totalErrors += len(run.Errors)
		allRoutes = append(allRoutes, run.Routes...)
		allPickups = append(allPickups, run.Pickups...)
		if len(run.Entries) > 0 {
			highlights = append(highlights, buildConfigRunHighlights(run)...)
		}
	}

	var builder strings.Builder
	builder.WriteString("配置组重点分析：")
	builder.WriteString(configGroup)
	builder.WriteString("\n")
	builder.WriteString(fmt.Sprintf("共定位到 %d 段执行区间，区间内累计 %d 行日志。", len(runs), totalEntries))

	for idx, run := range runs {
		builder.WriteString(fmt.Sprintf("\n\n第 %d 段：", idx+1))
		if run.StartTime != "" {
			builder.WriteString("开始 ")
			builder.WriteString(run.StartTime)
		}
		if run.EndTime != "" {
			builder.WriteString("，结束 ")
			builder.WriteString(run.EndTime)
		} else if !run.IsFinished {
			builder.WriteString("，日志中未看到明确的执行结束标记")
		}
		builder.WriteString(fmt.Sprintf("，覆盖第 %d 到 %d 行。", run.StartLine, maxConfigRunLine(run.EndLine, run.StartLine)))
		builder.WriteString(fmt.Sprintf("\n- 区间内路线效率记录 %d 条，拾取/交互 %d 条，错误/异常 %d 条，死亡/复苏 %d 次。", len(run.Routes), len(run.Pickups), len(run.Errors), len(run.Deaths)))

		if routeLine := buildConfigRunRouteSummary(run.Routes); routeLine != "" {
			builder.WriteString("\n- ")
			builder.WriteString(routeLine)
		}
		if pickupLine := buildConfigRunPickupSummary(run.Pickups); pickupLine != "" {
			builder.WriteString("\n- ")
			builder.WriteString(pickupLine)
		}
		if len(run.Errors) > 0 {
			builder.WriteString("\n- 主要异常：")
			limit := 3
			if len(run.Errors) < limit {
				limit = len(run.Errors)
			}
			for _, item := range run.Errors[:limit] {
				builder.WriteString("\n  ")
				if item.Time != "" {
					builder.WriteString("[")
					builder.WriteString(item.Time)
					builder.WriteString("] ")
				}
				if item.Route != "" {
					builder.WriteString(item.Route)
					builder.WriteString(" -> ")
				}
				builder.WriteString(item.Message)
			}
		}
		if len(run.Deaths) > 0 {
			builder.WriteString("\n- 死亡路线：")
			routeCounter := make(map[string]int)
			for _, item := range run.Deaths {
				route := item.Route
				if route == "" {
					route = "未定位到具体路线"
				}
				routeCounter[route]++
			}
			type deathStat struct {
				Route string
				Count int
			}
			stats := make([]deathStat, 0, len(routeCounter))
			for route, count := range routeCounter {
				stats = append(stats, deathStat{Route: route, Count: count})
			}
			sort.Slice(stats, func(i, j int) bool {
				if stats[i].Count == stats[j].Count {
					return stats[i].Route < stats[j].Route
				}
				return stats[i].Count > stats[j].Count
			})
			limit := 3
			if len(stats) < limit {
				limit = len(stats)
			}
			for _, stat := range stats[:limit] {
				builder.WriteString("\n  ")
				builder.WriteString(stat.Route)
				builder.WriteString(fmt.Sprintf("：%d 次", stat.Count))
			}
		}
	}

	if len(allRoutes) > 0 {
		var totalEfficiency float64
		best := allRoutes[0]
		worst := allRoutes[0]
		for _, route := range allRoutes {
			totalEfficiency += route.Efficiency
			if route.Efficiency > best.Efficiency {
				best = route
			}
			if route.Efficiency < worst.Efficiency {
				worst = route
			}
		}
		builder.WriteString(fmt.Sprintf("\n\n综合看，这个配置组的路线效率平均值为 %.2f。", totalEfficiency/float64(len(allRoutes))))
		builder.WriteString(fmt.Sprintf("\n- 最优路线：%s（%.2f）", best.Route, best.Efficiency))
		builder.WriteString(fmt.Sprintf("\n- 最低路线：%s（%.2f）", worst.Route, worst.Efficiency))
	}

	if len(allPickups) > 0 {
		if pickupLine := buildConfigRunPickupSummary(allPickups); pickupLine != "" {
			builder.WriteString("\n- 主要收益：")
			builder.WriteString(pickupLine)
		}
	}

	if totalErrors == 0 && totalDeaths == 0 {
		builder.WriteString("\n整体看，这个配置组今天执行相对平稳，没有明显异常。")
	} else {
		builder.WriteString(fmt.Sprintf("\n整体看，这个配置组今天需要重点关注：错误/异常 %d 条，死亡/复苏 %d 次。", totalErrors, totalDeaths))
	}

	if len(highlights) > 0 {
		builder.WriteString("\n关键片段：")
		limit := 8
		if len(highlights) < limit {
			limit = len(highlights)
		}
		for _, line := range highlights[:limit] {
			builder.WriteString("\n- ")
			builder.WriteString(line)
		}
	}

	return strings.TrimSpace(builder.String())
}

func buildConfigRunHighlights(run todayLogConfigGroupRun) []string {
	highlights := make([]string, 0)
	for _, entry := range run.Entries {
		if strings.Contains(entry.Message, "当前进度：执行路线") ||
			strings.Contains(entry.Message, "当前路线分均效率为") ||
			strings.Contains(entry.Message, "检测到复苏界面") ||
			looksLikeLogError(entry.Message) {
			line := ""
			if entry.Time != "" {
				line += "[" + entry.Time + "] "
			}
			if entry.Route != "" && !strings.Contains(entry.Message, "当前进度：执行路线") {
				line += entry.Route + " -> "
			}
			line += entry.Message
			highlights = append(highlights, line)
		}
		if len(highlights) >= 12 {
			break
		}
	}
	return highlights
}

func buildConfigRunRouteSummary(routes []routeEfficiencyRecord) string {
	if len(routes) == 0 {
		return ""
	}
	var total float64
	best := routes[0]
	for _, route := range routes {
		total += route.Efficiency
		if route.Efficiency > best.Efficiency {
			best = route
		}
	}
	line := fmt.Sprintf("区间路线效率平均值 %.2f，最高为 %s（%.2f）", total/float64(len(routes)), best.Route, best.Efficiency)
	if best.PathGroup != "" {
		line += "，" + best.PathGroup
	}
	return line
}

func buildConfigRunPickupSummary(pickups []todayLogPickup) string {
	if len(pickups) == 0 {
		return ""
	}
	counter := make(map[string]int)
	for _, pickup := range pickups {
		counter[pickup.Item]++
	}
	type itemStat struct {
		Item  string
		Count int
	}
	stats := make([]itemStat, 0, len(counter))
	for item, count := range counter {
		stats = append(stats, itemStat{Item: item, Count: count})
	}
	sort.Slice(stats, func(i, j int) bool {
		if stats[i].Count == stats[j].Count {
			return stats[i].Item < stats[j].Item
		}
		return stats[i].Count > stats[j].Count
	})
	limit := 5
	if len(stats) < limit {
		limit = len(stats)
	}
	parts := make([]string, 0, limit)
	for _, stat := range stats[:limit] {
		parts = append(parts, fmt.Sprintf("%s x%d", stat.Item, stat.Count))
	}
	return "区间内主要拾取/交互：" + strings.Join(parts, "、")
}

func maxConfigRunLine(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func buildPickupDetailAnswer(query string, pickups []todayLogPickup) (string, bool) {
	if len(pickups) == 0 {
		return "今日日志里没有识别到交互或拾取记录。", true
	}

	allStats := make(map[string]*pickupStat)
	materialStats := make(map[string]*pickupStat)
	for _, pickup := range pickups {
		appendPickupStat(allStats, pickup)
		if isMaterialLikePickup(pickup.Item) {
			appendPickupStat(materialStats, pickup)
		}
	}

	allTop := sortPickupStats(allStats)
	materialTop := sortPickupStats(materialStats)

	var builder strings.Builder
	isAskingTop := strings.Contains(query, "最高") || strings.Contains(query, "最多") || strings.Contains(query, "排行") || strings.Contains(query, "排序")
	isAskingMaterial := strings.Contains(query, "材料")

	if isAskingMaterial {
		if len(materialTop) == 0 {
			return "今日日志里没有识别到具体材料拾取记录。", true
		}
		top := materialTop[0]
		builder.WriteString(fmt.Sprintf("根据今日日志，交互和拾取次数最高的材料是：%s（%d 次）。", top.Item, top.Count))
		appendPickupRouteSummary(&builder, top)
		if len(allTop) > 0 && allTop[0].Item != top.Item {
			builder.WriteString(fmt.Sprintf("\n补充：如果按全部交互/拾取记录算，最高的是 %s（%d 次）。", allTop[0].Item, allTop[0].Count))
		}
		return strings.TrimSpace(builder.String()), true
	}

	if isAskingTop {
		if len(allTop) == 0 {
			return "今日日志里没有可用的交互或拾取统计。", true
		}
		top := allTop[0]
		builder.WriteString(fmt.Sprintf("根据今日日志，交互和拾取次数最高的是：%s（%d 次）。", top.Item, top.Count))
		appendPickupRouteSummary(&builder, top)
		if len(materialTop) > 0 && materialTop[0].Item != top.Item {
			builder.WriteString(fmt.Sprintf("\n如果只看具体材料，最高的是 %s（%d 次）。", materialTop[0].Item, materialTop[0].Count))
		}
		return strings.TrimSpace(builder.String()), true
	}

	keywords := extractLogQueryKeywords(query)
	if len(keywords) == 0 {
		return "", false
	}
	matched := make([]*pickupStat, 0)
	for _, item := range allTop {
		for _, keyword := range keywords {
			if strings.Contains(item.Item, keyword) {
				matched = append(matched, item)
				break
			}
		}
	}
	if len(matched) == 0 {
		return "", false
	}

	builder.WriteString("根据今日日志，和你问题相关的交互/拾取材料有：")
	limit := 5
	if len(matched) < limit {
		limit = len(matched)
	}
	for _, stat := range matched[:limit] {
		builder.WriteString(fmt.Sprintf("\n- %s：%d 次", stat.Item, stat.Count))
		topRoute, topCount := topPickupRoute(stat)
		if topRoute.Route != "" {
			builder.WriteString(fmt.Sprintf("，主要出现在 %s（%d 次）", topRoute.Route, topCount))
		}
	}

	return strings.TrimSpace(builder.String()), true
}

func appendPickupStat(target map[string]*pickupStat, pickup todayLogPickup) {
	stat, ok := target[pickup.Item]
	if !ok {
		stat = &pickupStat{
			Item:         pickup.Item,
			RouteCounter: make(map[string]int),
			RouteMeta:    make(map[string]todayLogPickup),
		}
		target[pickup.Item] = stat
	}
	stat.Count++
	routeKey := pickup.Route + "||" + pickup.PathGroup + "||" + pickup.ConfigGroup
	stat.RouteCounter[routeKey]++
	if _, ok := stat.RouteMeta[routeKey]; !ok {
		stat.RouteMeta[routeKey] = pickup
	}
}

func sortPickupStats(source map[string]*pickupStat) []*pickupStat {
	items := make([]*pickupStat, 0, len(source))
	for _, stat := range source {
		items = append(items, stat)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Count == items[j].Count {
			return items[i].Item < items[j].Item
		}
		return items[i].Count > items[j].Count
	})
	return items
}

func topPickupRoute(stat *pickupStat) (todayLogPickup, int) {
	bestCount := 0
	bestMeta := todayLogPickup{}
	for routeKey, count := range stat.RouteCounter {
		if count > bestCount {
			bestCount = count
			bestMeta = stat.RouteMeta[routeKey]
		}
	}
	return bestMeta, bestCount
}

func appendPickupRouteSummary(builder *strings.Builder, stat *pickupStat) {
	topRoute, topCount := topPickupRoute(stat)
	if topRoute.Route == "" {
		return
	}
	builder.WriteString(fmt.Sprintf("\n它主要出现在路线 %s（%d 次）", topRoute.Route, topCount))
	if topRoute.PathGroup != "" {
		builder.WriteString("，")
		builder.WriteString(topRoute.PathGroup)
	}
	if topRoute.ConfigGroup != "" {
		builder.WriteString("，配置组 ")
		builder.WriteString(topRoute.ConfigGroup)
	}
	if topRoute.Time != "" {
		builder.WriteString("，首次记录时间 ")
		builder.WriteString(topRoute.Time)
	}
}

func isMaterialLikePickup(item string) bool {
	generic := map[string]struct{}{
		"小怪": {},
		"精英": {},
	}
	_, blocked := generic[item]
	return !blocked
}

// 拾取物品分类
func categorizePickupItem(item string) string {
	item = strings.ToLower(item)

	// 矿产类
	oreKeywords := []string{"矿", "水晶", "石珀", "铁", "铜", "银", "金", "白铁", "夜泊", "紫晶", "魔晶"}
	for _, keyword := range oreKeywords {
		if strings.Contains(item, keyword) {
			return "矿产"
		}
	}

	// 圣遗物/狗粮类
	artifactKeywords := []string{"圣遗物", "狗粮", "祝圣", "秘典", "封印", "追忆", "角斗士", "流浪者", "学士", "赌徒", "武人", "勇士", "行者", "祭司", "奇迹", "守护之心", "染血", "魔女", "如雷", "平雷", "逆飞", "悠古", "千岩", "绝缘", "旗印", "华馆", "海染", "辰砂", "余响", "沙上", "乐园", "花海", "逐影", "剧坊"}
	for _, keyword := range artifactKeywords {
		if strings.Contains(item, keyword) {
			return "圣遗物"
		}
	}

	// 食材/烹饪类
	foodKeywords := []string{"肉", "鱼", "蛋", "奶", "菜", "果", "蘑菇", "松茸", "兽禽", "禽肉", "兽肉", "鱼肉", "螃蟹", "虾仁", "豆腐", "面粉", "米", "糖", "盐", "酱", "醋", "油"}
	for _, keyword := range foodKeywords {
		if strings.Contains(item, keyword) {
			return "食材"
		}
	}

	// 素材/突破材料类
	materialKeywords := []string{"碎屑", "断片", "石块", "玛瑙", "翡翠", "宝钻", "花蜜", "花粉", "精华", "原浆", "孢子", "菌核", "徽记", "箭簇", "鸦印", "绘卷", "导能", "封魔", "破咒", "禁咒"}
	for _, keyword := range materialKeywords {
		if strings.Contains(item, keyword) {
			return "突破材料"
		}
	}

	// 摩拉/经验类
	moneyKeywords := []string{"摩拉", "经验", "大英雄", "流浪者的经验", "精锻用良矿", "精锻用魔矿"}
	for _, keyword := range moneyKeywords {
		if strings.Contains(item, keyword) {
			return "摩拉/经验"
		}
	}

	// 特殊物品
	specialKeywords := []string{"原石", "纠缠之缘", "相遇之缘", "星辉", "星尘"}
	for _, keyword := range specialKeywords {
		if strings.Contains(item, keyword) {
			return "特殊物品"
		}
	}

	return "其他"
}

// 检测配置组类型
func detectConfigGroupType(groupName string) string {
	groupName = strings.ToLower(groupName)

	// 锄地一条龙
	if strings.Contains(groupName, "一条龙") || strings.Contains(groupName, "long") {
		return "锄地一条龙"
	}

	// 矿产批发
	if strings.Contains(groupName, "矿产") || strings.Contains(groupName, "矿石") || strings.Contains(groupName, "水晶") || strings.Contains(groupName, "石珀") {
		return "矿产批发"
	}

	// 狗粮批发
	if strings.Contains(groupName, "狗粮") || strings.Contains(groupName, "圣遗物") || strings.Contains(groupName, "artifact") || strings.Contains(groupName, "dogfood") {
		return "狗粮批发"
	}

	// 自动钓鱼
	if strings.Contains(groupName, "钓鱼") || strings.Contains(groupName, "fish") {
		return "自动钓鱼"
	}

	// 自动烹饪
	if strings.Contains(groupName, "烹饪") || strings.Contains(groupName, "cook") {
		return "自动烹饪"
	}

	// 自动采集
	if strings.Contains(groupName, "采集") || strings.Contains(groupName, "collect") || strings.Contains(groupName, "gather") {
		return "自动采集"
	}

	return "其他"
}

// 构建分类统计
func buildPickupCategories(pickupCounter map[string]int) []pickupCategoryStat {
	categoryMap := make(map[string]*pickupCategoryStat)

	for item, count := range pickupCounter {
		category := categorizePickupItem(item)
		if _, ok := categoryMap[category]; !ok {
			categoryMap[category] = &pickupCategoryStat{
				Category: category,
				Items:    make([]string, 0),
				Count:    0,
			}
		}
		categoryMap[category].Items = append(categoryMap[category].Items, item)
		categoryMap[category].Count += count
	}

	// 转换为切片并排序
	categories := make([]pickupCategoryStat, 0, len(categoryMap))
	for _, cat := range categoryMap {
		categories = append(categories, *cat)
	}

	sort.Slice(categories, func(i, j int) bool {
		return categories[i].Count > categories[j].Count
	})

	return categories
}

// 构建配置组类型统计
func buildConfigGroupTypeStats(configGroups []string, configRuns []todayLogConfigGroupRun) []configGroupTypeStat {
	typeMap := make(map[string]*configGroupTypeStat)

	for _, group := range configGroups {
		groupType := detectConfigGroupType(group)
		if _, ok := typeMap[groupType]; !ok {
			typeMap[groupType] = &configGroupTypeStat{
				Type:   groupType,
				Groups: make([]string, 0),
			}
		}
		typeMap[groupType].Groups = append(typeMap[groupType].Groups, group)
		typeMap[groupType].RunCount++
	}

	// 计算总时间
	for _, run := range configRuns {
		groupType := detectConfigGroupType(run.Name)
		if stat, ok := typeMap[groupType]; ok {
			if run.StartTime != "" && run.EndTime != "" {
				// 简单累加，实际可以计算时间差
				stat.TotalTime = run.StartTime + " - " + run.EndTime
			}
		}
	}

	// 转换为切片
	stats := make([]configGroupTypeStat, 0, len(typeMap))
	for _, stat := range typeMap {
		stats = append(stats, *stat)
	}

	return stats
}

func buildErrorDetailAnswer(errors []logRouteEvent) string {
	if len(errors) == 0 {
		return "今日日志里没有识别到明显的错误或异常记录。"
	}

	type routeErrorStat struct {
		Route       string
		PathGroup   string
		ConfigGroup string
		Count       int
	}

	stats := make(map[string]*routeErrorStat)
	order := make([]string, 0)
	for _, item := range errors {
		key := item.Route + "||" + item.PathGroup + "||" + item.ConfigGroup
		if _, ok := stats[key]; !ok {
			stats[key] = &routeErrorStat{
				Route:       item.Route,
				PathGroup:   item.PathGroup,
				ConfigGroup: item.ConfigGroup,
			}
			order = append(order, key)
		}
		stats[key].Count++
	}
	sort.Slice(order, func(i, j int) bool {
		left := stats[order[i]]
		right := stats[order[j]]
		if left.Count == right.Count {
			return left.Route < right.Route
		}
		return left.Count > right.Count
	})

	var builder strings.Builder
	builder.WriteString(fmt.Sprintf("今日日志里共识别到 %d 条错误/异常相关记录。", len(errors)))
	builder.WriteString("\n高频出错路线：")
	limit := 5
	if len(order) < limit {
		limit = len(order)
	}
	for _, key := range order[:limit] {
		item := stats[key]
		builder.WriteString("\n- ")
		if item.Route != "" {
			builder.WriteString(item.Route)
		} else {
			builder.WriteString("未定位到具体路线")
		}
		builder.WriteString(fmt.Sprintf("：%d 条", item.Count))
		if item.PathGroup != "" {
			builder.WriteString("，")
			builder.WriteString(item.PathGroup)
		}
		if item.ConfigGroup != "" {
			builder.WriteString("，配置组 ")
			builder.WriteString(item.ConfigGroup)
		}
	}

	builder.WriteString("\n最近几条错误/异常：")
	recentLimit := 5
	if len(errors) < recentLimit {
		recentLimit = len(errors)
	}
	for _, item := range errors[len(errors)-recentLimit:] {
		builder.WriteString("\n- ")
		if item.Time != "" {
			builder.WriteString("[")
			builder.WriteString(item.Time)
			builder.WriteString("] ")
		}
		if item.Route != "" {
			builder.WriteString(item.Route)
			builder.WriteString(" -> ")
		}
		builder.WriteString(item.Message)
	}

	return strings.TrimSpace(builder.String())
}

func buildGenericLogQueryAnswer(query string, detail *todayLogDetailData, topRecords []routeEfficiencyRecord) (string, bool) {
	keywords := extractLogQueryKeywords(query)
	if len(keywords) == 0 {
		return "", false
	}

	type scoredEntry struct {
		Entry logRouteEvent
		Score int
	}
	scored := make([]scoredEntry, 0)
	for _, entry := range detail.Entries {
		score := scoreLogEntry(query, keywords, entry)
		if score <= 0 {
			continue
		}
		scored = append(scored, scoredEntry{Entry: entry, Score: score})
	}
	if len(scored) == 0 {
		return "", false
	}

	sort.Slice(scored, func(i, j int) bool {
		if scored[i].Score == scored[j].Score {
			return scored[i].Entry.Time < scored[j].Entry.Time
		}
		return scored[i].Score > scored[j].Score
	})

	var builder strings.Builder
	builder.WriteString("根据你的问题，我在今日日志里找到了这些相关内容：")
	limit := 8
	if len(scored) < limit {
		limit = len(scored)
	}
	for _, item := range scored[:limit] {
		builder.WriteString("\n- ")
		if item.Entry.Time != "" {
			builder.WriteString("[")
			builder.WriteString(item.Entry.Time)
			builder.WriteString("] ")
		}
		if item.Entry.Route != "" {
			builder.WriteString(item.Entry.Route)
			builder.WriteString(" | ")
		}
		if item.Entry.PathGroup != "" {
			builder.WriteString(item.Entry.PathGroup)
			builder.WriteString(" | ")
		}
		if item.Entry.ConfigGroup != "" {
			builder.WriteString(item.Entry.ConfigGroup)
			builder.WriteString(" | ")
		}
		builder.WriteString(item.Entry.Message)
	}

	if len(topRecords) > 0 && (strings.Contains(query, "效率") || strings.Contains(query, "路线")) {
		builder.WriteString(fmt.Sprintf("\n补充：今日日志共统计 %d 条路线效率记录，最高 %.2f，对应 %s。", len(topRecords), topRecords[0].Efficiency, topRecords[0].Route))
	}

	return strings.TrimSpace(builder.String()), true
}

func extractLogQueryKeywords(query string) []string {
	replacer := strings.NewReplacer("，", " ", "。", " ", "：", " ", ":", " ", "？", " ", "?", " ", "、", " ", ",", " ", "\n", " ", "\t", " ")
	cleaned := replacer.Replace(strings.TrimSpace(query))
	parts := strings.Fields(cleaned)
	stopwords := map[string]struct{}{
		"今天": {}, "今日日志": {}, "日志": {}, "log": {}, "里面": {}, "里的": {}, "这个": {}, "那个": {},
		"一下": {}, "一下子": {}, "请": {}, "帮我": {}, "帮忙": {}, "看看": {}, "查询": {}, "查": {}, "问": {},
		"详细": {}, "详情": {}, "内容": {}, "相关": {}, "什么": {}, "哪些": {}, "哪个": {}, "哪条": {}, "哪一条": {},
		"分别": {}, "就是": {}, "对应": {}, "是不是": {}, "多少": {}, "几次": {},
	}
	keywords := make([]string, 0)
	seen := make(map[string]struct{})
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if _, ok := stopwords[part]; ok {
			continue
		}
		if utf8RuneCount(part) <= 1 && !regexp.MustCompile(`\d`).MatchString(part) {
			continue
		}
		if _, ok := seen[part]; ok {
			continue
		}
		seen[part] = struct{}{}
		keywords = append(keywords, part)
	}
	return keywords
}

func scoreLogEntry(query string, keywords []string, entry logRouteEvent) int {
	text := strings.Join([]string{
		entry.Time,
		entry.Level,
		entry.ConfigGroup,
		entry.PathGroup,
		entry.Route,
		entry.Message,
	}, " ")
	score := 0
	for _, keyword := range keywords {
		if strings.Contains(text, keyword) {
			score += 2
		}
	}
	numberRegex := regexp.MustCompile(`\d+(?:\.\d+)?`)
	for _, number := range numberRegex.FindAllString(query, -1) {
		if strings.Contains(text, number) {
			score += 4
		}
	}
	if strings.Contains(query, "错误") || strings.Contains(query, "异常") || strings.Contains(query, "失败") {
		if entry.Level == "ERR" || entry.Level == "WRN" || looksLikeLogError(entry.Message) {
			score += 2
		}
	}
	if strings.Contains(query, "死亡") || strings.Contains(query, "被击败") {
		if strings.Contains(entry.Message, "被击败") || strings.Contains(entry.Message, "复苏界面") {
			score += 3
		}
	}
	return score
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func utf8RuneCount(s string) int {
	return len([]rune(s))
}

func buildDeathDetailAnswer(deaths []logRouteEvent) string {
	if len(deaths) == 0 {
		return "今日日志里没有识别到角色死亡记录。"
	}

	type routeDeathStat struct {
		Route       string
		PathGroup   string
		ConfigGroup string
		Count       int
		Times       []string
	}

	routeOrder := make([]string, 0)
	routeStats := make(map[string]*routeDeathStat)
	for _, death := range deaths {
		key := death.Route + "||" + death.PathGroup + "||" + death.ConfigGroup
		if _, ok := routeStats[key]; !ok {
			routeStats[key] = &routeDeathStat{
				Route:       death.Route,
				PathGroup:   death.PathGroup,
				ConfigGroup: death.ConfigGroup,
				Times:       make([]string, 0),
			}
			routeOrder = append(routeOrder, key)
		}
		routeStats[key].Count++
		if death.Time != "" {
			routeStats[key].Times = append(routeStats[key].Times, death.Time)
		}
	}

	sort.Slice(routeOrder, func(i, j int) bool {
		left := routeStats[routeOrder[i]]
		right := routeStats[routeOrder[j]]
		if left.Count == right.Count {
			return left.Route < right.Route
		}
		return left.Count > right.Count
	})

	var builder strings.Builder
	builder.WriteString(fmt.Sprintf("今日日志里共识别到 %d 次角色死亡/复苏记录。", len(deaths)))
	builder.WriteString("\n分别出现在这些路线：")
	for _, key := range routeOrder {
		item := routeStats[key]
		builder.WriteString("\n- ")
		if item.Route != "" {
			builder.WriteString(item.Route)
		} else {
			builder.WriteString("未定位到具体路线")
		}
		builder.WriteString(fmt.Sprintf("：%d 次", item.Count))
		if item.PathGroup != "" {
			builder.WriteString("，")
			builder.WriteString(item.PathGroup)
		}
		if item.ConfigGroup != "" {
			builder.WriteString("，配置组 ")
			builder.WriteString(item.ConfigGroup)
		}
		if len(item.Times) > 0 {
			builder.WriteString("，时间 ")
			builder.WriteString(strings.Join(item.Times, "、"))
		}
	}

	limit := 5
	if len(deaths) < limit {
		limit = len(deaths)
	}
	if limit > 0 {
		builder.WriteString("\n最近几条死亡明细：")
		for _, death := range deaths[len(deaths)-limit:] {
			builder.WriteString("\n- ")
			if death.Time != "" {
				builder.WriteString("[")
				builder.WriteString(death.Time)
				builder.WriteString("] ")
			}
			if death.Route != "" {
				builder.WriteString(death.Route)
				builder.WriteString(" -> ")
			}
			builder.WriteString(death.Message)
		}
	}

	return strings.TrimSpace(builder.String())
}

func formatTodayLogDetailResult(result *queryTodayLogDetailOutput) string {
	if result == nil {
		return "今日日志详情查询失败。"
	}

	dateLabel := strings.TrimSpace(result.Date)
	if dateLabel == "" {
		dateLabel = time.Now().Format("2006-01-02")
	}

	var builder strings.Builder
	builder.WriteString(dateLabel)
	builder.WriteString(" 日志详情\n")
	builder.WriteString("日志文件：")
	builder.WriteString(result.LogFile)
	builder.WriteString("\n\n")
	builder.WriteString(strings.TrimSpace(result.Answer))

	return strings.TrimSpace(builder.String())
}
