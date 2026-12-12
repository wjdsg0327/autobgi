package abgiAi // 归属战斗策略智能体服务。

import ( // 引入日志解析和有界证据序列化工具。
	"crypto/sha256" // 为规范队伍生成稳定标识。
	"encoding/hex"  // 将队伍摘要转换为可传输标识。
	"encoding/json" // 序列化发送给模型的战斗证据。
	"fmt"           // 构造明确的日志输入错误。
	"regexp"        // 识别日志头、角色和技能冷却。
	"sort"          // 规范化队伍集合并稳定输出统计。
	"strconv"       // 解析时间和冷却数值。
	"strings"       // 清理日志正文与角色名称。
	"unicode/utf8"  // 按字符限制中文证据长度。
) // 结束依赖声明。

const combatLogEvidenceLimit = 24000 // 限制每支队伍发送给模型的证据字符数。
const combatLogBattleEventLimit = 24 // 限制单场样本保留的普通事件数量。
const combatLogSampleLimit = 6       // 限制每支队伍保留的代表性战斗数量。

var combatLogHeaderPattern = regexp.MustCompile(`^\[(\d{2}):(\d{2}):(\d{2})(?:\.(\d{1,3}))?\]\s+\[[^\]]+\](?:\s+\[([^\]]+)\])?\s*(.*)$`) // 同时兼容独立日志头和同一行消息。
var combatLogTeamPattern = regexp.MustCompile(`(?:识别到的队伍角色|JSON\s*策略[：:]\s*当前队伍角色)\s*[：:]\s*["“]?([^"”\r\n]+)`)                          // 兼容两种实际队伍识别消息和中英文冒号。
var combatLogSkinPattern = regexp.MustCompile(`[（(][^()（）]*[）)]$`)                                                                       // 仅移除名称末尾完整的皮肤说明。
var combatLogCooldownPattern = regexp.MustCompile(`(?i)cd\s*[：:]\s*(\d+(?:\.\d+)?)\s*秒`)                                                 // 提取日志记录的真实元素战技冷却。
var combatLogPathPattern = regexp.MustCompile(`(?:[A-Za-z]:[\\/]|\\\\)[^\s"“”]+`)                                                        // 清除事件中偶然夹带的本地路径。
var combatLogURLPattern = regexp.MustCompile(`(?i)https?://[^\s"“”]+`)                                                                   // 清除事件中无关的外部地址。
var combatLogSecretPattern = regexp.MustCompile(`(?i)(?:token|cookie|authorization|api[_-]?key)\s*[=:：]\s*[^\s,，;；]+`)                   // 清除事件中意外夹带的凭据字段。
var combatLogSIDPattern = regexp.MustCompile(`S-\d-\d+(?:-\d+){2,}`)                                                                     // 清除可能包含本机用户标识的安全标识符。

type combatLogTeam struct { // 描述可供用户选择的有效战斗队伍。
	ID          string   `json:"id"`          // 使用角色集合生成稳定队伍标识。
	Characters  []string `json:"characters"`  // 保留第一次识别时的四角色顺序。
	BattleCount int      `json:"battleCount"` // 统计包含实际战斗证据的场次。
} // 结束候选队伍定义。

type combatLogAnalysis struct { // 汇总候选队伍及按队伍隔离的模型输入。
	Teams    []combatLogTeam   // 按首次识别顺序输出可用队伍。
	Evidence map[string]string // 使用队伍标识索引有界的证据 JSON。
	Warnings []string          // 告知识别不完整与日志压缩情况。
} // 结束分析结果定义。

type combatLogEvent struct { // 保留模型判断动作顺序所需的最小事件信息。
	Sequence int    `json:"sequence"`       // 保留原始事件顺序以跨午夜排序代表样本。
	Time     string `json:"time,omitempty"` // 显示原始时分秒且不包含实例标识。
	Kind     string `json:"kind"`           // 使用固定分类避免任意文本扩大统计。
	Message  string `json:"message"`        // 保存已脱敏且截短的战斗消息。
} // 结束证据事件定义。

type combatLogCharacterStats struct { // 汇总一个角色的全部战斗行为与冷却观测。
	Skills          int     `json:"skills"`             // 记录元素战技执行次数。
	Bursts          int     `json:"bursts"`             // 记录元素爆发执行次数。
	Attacks         int     `json:"attacks"`            // 记录普通攻击和重击执行次数。
	Switches        int     `json:"switches"`           // 记录成功切换到该角色的次数。
	Retries         int     `json:"retries"`            // 记录与该角色相关的失败重试次数。
	CooldownSamples int     `json:"cooldownSamples"`    // 记录实际冷却观测数量。
	CooldownSum     float64 `json:"cooldownSumSeconds"` // 累加冷却观测以便模型计算均值。
	CooldownMin     float64 `json:"cooldownMinSeconds"` // 保存观测到的最短冷却。
	CooldownMax     float64 `json:"cooldownMaxSeconds"` // 保存观测到的最长冷却。
} // 结束角色统计定义。

type combatLogTotals struct { // 保存全量扫描得到的统计而不依赖采样结果。
	Battles      int            `json:"battles"`            // 记录存在实际证据的战斗总数。
	Completed    int            `json:"completed"`          // 记录识别到正常战斗结束的场次。
	Incomplete   int            `json:"incomplete"`         // 记录缺失明确开始或结束的场次。
	Timeouts     int            `json:"timeouts"`           // 记录战斗超时与旋转次数耗尽的场次。
	TimedBattles int            `json:"timedBattles"`       // 记录具有可靠完整时间范围的场次。
	DurationSum  float64        `json:"durationSumSeconds"` // 累加可可靠计算的战斗耗时。
	DurationMin  float64        `json:"durationMinSeconds"` // 保存最短完整战斗耗时。
	DurationMax  float64        `json:"durationMaxSeconds"` // 保存最长完整战斗耗时。
	Events       map[string]int `json:"events"`             // 按固定行为类别保留全部事件计数。
} // 结束全量统计定义。

type combatLogSample struct { // 用有界样本展示实际动作顺序与失败上下文。
	Number          int              `json:"number"`                    // 标识该队伍中的战斗序号。
	Characters      []string         `json:"characters"`                // 保留本场实际识别顺序。
	Complete        bool             `json:"complete"`                  // 区分完整战斗与仅截取到部分的战斗。
	DurationSeconds *float64         `json:"durationSeconds,omitempty"` // 仅输出有可靠起止时间的耗时。
	EventCounts     map[string]int   `json:"eventCounts"`               // 保留本场所有固定分类的计数。
	Events          []combatLogEvent `json:"events"`                    // 保留开始、末尾与异常代表事件。
	OmittedEvents   int              `json:"omittedEvents"`             // 明确说明样本省略的普通事件数量。
} // 结束代表战斗定义。

type combatLogEvidence struct { // 定义提供给专用智能体的受控证据结构。
	Characters []string                            `json:"characters"`   // 限定允许优化的四名角色。
	Totals     combatLogTotals                     `json:"totals"`       // 汇总所有有效战斗而非仅样本。
	PerRole    map[string]*combatLogCharacterStats `json:"perCharacter"` // 汇总每个角色的实际技能行为。
	Samples    []combatLogSample                   `json:"samples"`      // 展示有代表性的时间顺序和异常。
	Notes      []string                            `json:"notes"`        // 说明日志本身无法证明的能力边界。
} // 结束模型证据定义。

type combatLogBattle struct { // 暂存单实例当前战斗的有界状态。
	team       *combatLogTeam                      // 关联本场识别出的合法队伍。
	order      []string                            // 保留本场独立的角色识别顺序。
	started    bool                                // 标记是否明确看到自动战斗开始。
	startKnown bool                                // 标记开始消息是否包含可用时间。
	startMS    int64                               // 保存已经处理午夜回绕的开始毫秒。
	endKnown   bool                                // 标记结束消息是否包含可用时间。
	endMS      int64                               // 保存已经处理午夜回绕的结束毫秒。
	ended      bool                                // 标记本场是否已经收到战斗结束事件。
	timedOut   bool                                // 区分超时退出和正常结束。
	signals    int                                 // 记录动作、技能和失败等实际战斗证据数量。
	eventCount int                                 // 保留所有已分类事件数以计算样本省略量。
	counts     map[string]int                      // 保留本场完整的固定分类计数。
	roles      map[string]*combatLogCharacterStats // 保留本场四角色统计以便结束后一次合并。
	first      []combatLogEvent                    // 保存最早出现的动作上下文。
	last       []combatLogEvent                    // 滚动保存最后出现的动作上下文。
	failures   []combatLogEvent                    // 单独保留普通采样可能丢失的异常。
} // 结束单场状态定义。

type combatLogStream struct { // 独立维护每个实例的时间和战斗上下文。
	team      *combatLogTeam   // 保存当前实例最后一次合法队伍识别。
	order     []string         // 保存当前实例最近一次角色顺序。
	battle    *combatLogBattle // 保存该实例尚未汇总的战斗。
	lastRawMS int64            // 保存上一日志头的日内时间。
	dayMS     int64            // 累计跨午夜后的整日偏移。
	nowMS     int64            // 保存当前日志事件的连续时间。
	hasTime   bool             // 标记当前实例是否出现合法时间头。
	timeText  string           // 保存当前消息对应的原始时分秒。
} // 结束实例状态定义。

type combatLogAccumulator struct { // 保存一个队伍的全量统计与有限样本。
	team     *combatLogTeam    // 引用首次识别顺序的规范队伍。
	evidence combatLogEvidence // 累计与模型共享的全部战斗统计。
	first    *combatLogSample  // 保留最早的一场有效战斗。
	latest   *combatLogSample  // 保留最近的一场有效战斗。
	longest  *combatLogSample  // 保留耗时最长的一场完整战斗。
	failures []combatLogSample // 保留最早与最近的异常战斗。
} // 结束按队伍聚合状态定义。

func analyzeCombatStrategyLog(lines []string) (*combatLogAnalysis, error) { // 分析当前执行完整日志并隔离不同队伍和实例。
	if len(lines) == 0 { // 拒绝没有日志内容的请求。
		return nil, fmt.Errorf("当前执行没有可分析的日志") // 返回可直接展示的中文错误。
	} // 结束空输入检查。
	analysis := &combatLogAnalysis{Teams: []combatLogTeam{}, Evidence: make(map[string]string), Warnings: []string{}} // 初始化稳定的空集合响应。
	known := combatStrategyKnownCharacterSet()                                                                        // 复用战斗策略现有的角色目录。
	registered := make(map[string]*combatLogTeam)                                                                     // 缓存规范角色集合及首次识别顺序。
	teamOrder := []string{}                                                                                           // 保存日志中的队伍首次出现顺序。
	streams := make(map[string]*combatLogStream)                                                                      // 分离多实例交错写入的日志。
	streamOrder := []string{}                                                                                         // 稳定处理文件末尾仍未完成的战斗。
	accumulators := make(map[string]*combatLogAccumulator)                                                            // 累计各队伍的统计与代表样本。
	currentID := ""                                                                                                   // 将不带实例头的旧版日志归入默认实例。
	unknownSeen, compressed := false, false                                                                           // 记录需要告知用户的识别和采样情况。
	finish := func(stream *combatLogStream) {                                                                         // 在明确边界处汇总并释放当前战斗状态。
		battle := stream.battle                                         // 读取该实例当前正在收集的战斗。
		stream.battle = nil                                             // 先清理引用避免后续事件污染已结束战斗。
		if battle == nil || battle.team == nil || battle.signals == 0 { // 排除无合法四角色或没有实际动作证据的战斗。
			return // 不把仅开始和结束的记录当作可优化战斗。
		} // 结束有效战斗判断。
		accumulator := accumulators[battle.team.ID] // 查找该队伍已存在的聚合状态。
		if accumulator == nil {                     // 首场有效战斗时创建统计。
			accumulator = newCombatLogAccumulator(battle.team) // 初始化队伍和角色统计。
			accumulators[battle.team.ID] = accumulator         // 注册后续同队伍战斗的聚合目标。
		} // 结束首次有效战斗初始化。
		accumulator.addBattle(battle) // 在采样前合并全量计数与耗时。
	} // 结束单场汇总闭包。
	for _, rawLine := range lines { // 遍历当前执行全部日志而非截取前若干行。
		line := strings.TrimSpace(strings.TrimPrefix(rawLine, "\ufeff")) // 清除空白与可能出现的文本文件标记。
		if line == "" {                                                  // 跳过多行日志中的空白分隔行。
			continue // 等待下一条日志头或消息。
		} // 结束空行判断。
		header := combatLogHeaderPattern.FindStringSubmatch(line) // 识别独立时间头并恢复实例上下文。
		if header != nil {                                        // 使用当前日志头选择消息所属实例。
			currentID = header[5] // 完整实例字段包含进程和启动标识。
		} // 结束当前实例选择。
		stream := streams[currentID] // 查找当前消息所属实例的解析状态。
		if stream == nil {           // 第一次遇到该实例时初始化时间上下文。
			stream = &combatLogStream{lastRawMS: -1}     // 使用负值区分尚未出现时间和午夜零点。
			streams[currentID] = stream                  // 保存独立的战斗与角色识别状态。
			streamOrder = append(streamOrder, currentID) // 记录稳定的实例遍历顺序。
		} // 结束实例状态初始化。
		if header != nil { // 为后续单独一行的消息保留时间。
			stream.updateTime(header)                                          // 解析毫秒并处理真实午夜回绕。
			line = strings.TrimSpace(header[6])                                // 兼容日志头后直接附带消息的格式。
			if line == "" || strings.HasPrefix(line, "BetterGenshinImpact.") { // 不把单独的类名当成战斗正文。
				continue // 等待紧随日志头的消息内容。
			} // 结束纯日志头过滤。
		} // 结束日志头解析。
		if strings.Contains(line, "主窗体实例化") || strings.Contains(line, "配置组") && (strings.Contains(line, "加载完成") || strings.Contains(line, "执行结束")) { // 避免跨启动和配置组继承角色。
			finish(stream)                       // 保存已有有效战斗且将未结束者标记为不完整。
			stream.team, stream.order = nil, nil // 清空已失去适用范围的队伍上下文。
			continue                             // 不向模型发送配置组名称或启动信息。
		} // 结束运行边界处理。
		if strings.Contains(line, `执行 "自动战斗"`) || strings.Contains(line, `执行“自动战斗”`) { // 识别实际自动战斗开始消息。
			finish(stream)                                   // 先结束同实例上一场战斗。
			stream.team, stream.order = nil, nil             // 每场新战斗必须重新识别队伍而不能继承旧场角色。
			stream.battle = newCombatLogBattle(stream, true) // 记录有明确开始时间的新战斗。
			continue                                         // 开始标记本身不算技能证据。
		} // 结束战斗开始处理。
		if match := combatLogTeamPattern.FindStringSubmatch(line); match != nil { // 解析自动战斗与策略输出的队伍识别。
			characters, id := normalizeCombatLogTeam(match[1], known) // 严格规范化四个不重复的已知角色。
			if id == "" {                                             // 遇到未知角色或不完整识别时立即隔离。
				finish(stream)                                    // 保存此前已明确归属的证据但不关联后续未知动作。
				stream.team, stream.order = nil, nil              // 禁止错误沿用上一支合法队伍。
				stream.battle = newCombatLogBattle(stream, false) // 收集未知上下文但最终不会生成候选。
				unknownSeen = true                                // 告知用户已跳过无法确认的队伍。
				continue                                          // 等待后续重新成功识别队伍。
			} // 结束无效队伍隔离。
			team := registered[id] // 查询集合相同而顺序可能不同的队伍。
			if team == nil {       // 首次识别该集合时保留当时角色顺序。
				team = &combatLogTeam{ID: id, Characters: characters} // 创建候选队伍的规范身份。
				registered[id] = team                                 // 缓存后续相同角色集合。
				teamOrder = append(teamOrder, id)                     // 记录最早出现的展示顺序。
			} // 结束新队伍注册。
			if stream.battle != nil && (stream.battle.ended || stream.battle.team != nil && stream.battle.team.ID != id || stream.battle.team == nil && stream.battle.signals > 0) { // 新队伍或结束后识别必须切断旧战斗上下文。
				finish(stream) // 避免未知动作被后来的有效识别追溯归属。
			} // 结束队伍切换处理。
			stream.team, stream.order = team, characters // 更新本实例已明确识别的队伍与顺序。
			if stream.battle == nil {                    // 支持日志从已进入战斗的中间位置开始。
				stream.battle = newCombatLogBattle(stream, false) // 将缺失开始标记的战斗保守标记为半场。
			} // 结束缺失战斗开始的处理。
			stream.battle.team, stream.battle.order = team, characters // 将紧随开始标记的识别绑定到本场。
			continue                                                   // 队伍识别本身不构成实际动作证据。
		} // 结束角色识别处理。
		battle := stream.battle // 读取当前实例可关联的战斗。
		if battle == nil {      // 缺少战斗开始或队伍上下文时不猜测日志归属。
			continue // 排除路径追踪与启动时的无关消息。
		} // 结束缺少上下文判断。
		kind, significant := classifyCombatLogMessage(line) // 只选择可解释战斗行为的固定消息分类。
		if kind == "" {                                     // 丢弃坐标、采集、登录及其他无关内容。
			continue // 不把完整原始日志发送给模型。
		} // 结束无关消息过滤。
		if battle.ended && (kind != "survival" || !stream.hasTime || !battle.endKnown || stream.nowMS-battle.endMS < 0 || stream.nowMS-battle.endMS > 60000) { // 仅保留结束后一分钟内可关联的回血和复活证据。
			continue // 防止后续路径动作或很久后的恢复污染战斗。
		} // 结束已结束战斗的尾随事件筛选。
		if kind == "end" || kind == "timeout" { // 用明确日志标记结束战斗并保留尾随恢复上下文。
			battle.ended, battle.endKnown, battle.endMS = true, stream.hasTime, stream.nowMS // 保存可靠结束时间而不使用文件末尾代替。
			battle.timedOut = kind == "timeout"                                              // 单独记录超时而非正常获胜。
		} // 结束战斗结束处理。
		message := sanitizeCombatLogMessage(line)  // 对允许保留的事件进行路径凭据清理。
		if utf8.RuneCountInString(message) > 180 { // 按字符截短异常冗长的动作标记。
			message = string([]rune(message)[:180]) + "…" // 保留中文完整字符且明确省略。
			compressed = true                             // 标记模型输入已执行有界压缩。
		} // 结束事件长度控制。
		battle.addEvent(combatLogEvent{Time: stream.timeText, Kind: kind, Message: message}, line, significant) // 全量统计使用原消息而代表样本使用脱敏消息。
	} // 结束完整日志扫描。
	for _, id := range streamOrder { // 按实例首次出现顺序完成文件末尾战斗。
		finish(streams[id]) // 保留有效半场并避免伪造正常结束。
	} // 结束文件末尾汇总。
	for _, id := range teamOrder { // 按队伍最早识别顺序构造候选和证据。
		accumulator := accumulators[id] // 取出有实际动作的聚合结果。
		if accumulator == nil {         // 仅有队伍识别而无战斗证据时不提供生成入口。
			continue // 留给调用方展示缺少有效战斗日志的提示。
		} // 结束无证据队伍过滤。
		team := *accumulator.team                               // 复制展示结构避免污染规范队伍缓存。
		team.BattleCount = accumulator.evidence.Totals.Battles  // 将全量有效场次提供给队伍选择器。
		analysis.Teams = append(analysis.Teams, team)           // 保留首次识别顺序和正确场次。
		evidence, reduced, err := accumulator.marshalEvidence() // 将统计和代表样本编码为字符数受限的 JSON。
		if err != nil {                                         // 将无法序列化的内部错误交给调用方处理。
			return nil, fmt.Errorf("整理战斗日志证据失败：%w", err) // 不返回不完整或无效的模型输入。
		} // 结束证据编码检查。
		analysis.Evidence[id] = evidence   // 将受控 JSON 保存到对应队伍名下。
		compressed = compressed || reduced // 合并最终字符预算触发的采样状态。
	} // 结束所有有效队伍的证据构造。
	if len(analysis.Teams) == 0 { // 明确区分可以选择的队伍和没有足够依据的日志。
		return nil, fmt.Errorf("日志中没有有效四人队伍或对应战斗证据，请选择包含角色识别和实际技能动作的执行日志") // 阻止无依据生成并给出可执行的中文提示。
	} // 结束无有效证据的错误处理。
	if unknownSeen { // 告知存在被主动隔离的未知角色记录。
		analysis.Warnings = append(analysis.Warnings, "部分队伍识别包含未知、重复或不足四名角色，已跳过这些记录。") // 明确说明没有猜测未知角色。
	} // 结束识别警告构造。
	if compressed { // 告知日志压缩不会丢失全量统计。
		analysis.Warnings = append(analysis.Warnings, "日志较长，已保留全部战斗统计并压缩为代表性战斗样本。") // 提醒模型与用户不要将样本视为所有原文。
	} // 结束压缩警告构造。
	return analysis, nil // 返回候选队伍和严格隔离的战斗证据。
} // 结束日志分析入口。

func normalizeCombatLogTeam(value string, known map[string]struct{}) ([]string, string) { // 将日志识别内容规范为四名已知且不重复的角色。
	parts := strings.Split(strings.NewReplacer("，", ",", "、", ",").Replace(strings.TrimSpace(value)), ",") // 兼容中英文分隔符并保留空位置以拒绝缺员识别。
	if len(parts) != 4 {                                                                                   // 自动战斗策略必须绑定完整四人队伍。
		return nil, "" // 拒绝缺员和额外角色识别。
	} // 结束队伍数量验证。
	characters, seen := make([]string, 0, 4), make(map[string]bool) // 分别保留原顺序和已出现角色。
	for _, part := range parts {                                    // 逐一规范化角色名称及已知皮肤标记。
		name := normalizeCombatStrategyTXTCharacterName(strings.Trim(strings.TrimSpace(part), `"“”`)) // 复用已有别名归一化规则。
		if _, exists := known[name]; !exists {                                                        // 仅在完整名称不属于角色目录时尝试皮肤后缀。
			base := normalizeCombatStrategyTXTCharacterName(strings.TrimSpace(combatLogSkinPattern.ReplaceAllString(name, ""))) // 移除末尾皮肤标签后重新规范别名。
			if _, valid := known[base]; !valid {                                                                                // 必须有角色目录证据才能接受剥离后的名称。
				return nil, "" // 不猜测未知角色或任意括号内容。
			} // 结束皮肤名称验证。
			name = base // 使用已经确认存在的标准角色名称。
		} // 结束角色名称规范化。
		if seen[name] { // 防止皮肤与本名同时被识别为两个角色。
			return nil, "" // 拒绝重复角色队伍。
		} // 结束角色唯一性检查。
		seen[name] = true                     // 记录规范后的角色身份。
		characters = append(characters, name) // 按原识别顺序保存角色。
	} // 结束四角色解析。
	sorted := append([]string(nil), characters...)                // 复制角色列表以避免改变展示顺序。
	sort.Strings(sorted)                                          // 对角色集合排序使不同站位映射到同一队伍。
	digest := sha256.Sum256([]byte(strings.Join(sorted, "\x00"))) // 使用不可混淆的角色边界计算稳定摘要。
	return characters, hex.EncodeToString(digest[:12])            // 返回首次站位顺序和足够区分队伍的标识。
} // 结束队伍规范化方法。

func (stream *combatLogStream) updateTime(header []string) { // 将日内日志时间转换为实例内连续毫秒。
	hour, _ := strconv.Atoi(header[1])                 // 解析日志小时。
	minute, _ := strconv.Atoi(header[2])               // 解析日志分钟。
	second, _ := strconv.Atoi(header[3])               // 解析日志秒数。
	millis, _ := strconv.Atoi((header[4] + "000")[:3]) // 将一至三位小数统一为毫秒。
	if hour > 23 || minute > 59 || second > 59 {       // 排除格式吻合但时间范围无效的日志头。
		stream.hasTime, stream.timeText = false, "" // 禁止将无效时间用于战斗耗时。
		return                                      // 保留其他上下文供后续合法事件继续解析。
	} // 结束时间范围验证。
	rawMS := int64(((hour*60+minute)*60+second)*1000 + millis)           // 计算当天零点以来的毫秒数。
	if stream.lastRawMS >= 0 && stream.lastRawMS-rawMS > 12*60*60*1000 { // 仅将超过半天的回绕判断为跨午夜。
		stream.dayMS += 24 * 60 * 60 * 1000 // 延续上一日战斗的时间轴。
	} // 结束跨午夜处理。
	stream.lastRawMS, stream.nowMS = rawMS, stream.dayMS+rawMS                         // 保存当前实例独立的原始和连续时间。
	stream.hasTime = true                                                              // 标记后续多行消息可使用当前时间。
	stream.timeText = fmt.Sprintf("%02d:%02d:%02d.%03d", hour, minute, second, millis) // 输出不含本机信息的标准时间文本。
} // 结束实例时间更新。

func newCombatLogBattle(stream *combatLogStream, started bool) *combatLogBattle { // 初始化一场有界战斗记录。
	return &combatLogBattle{team: stream.team, order: stream.order, started: started, startKnown: started && stream.hasTime, startMS: stream.nowMS, counts: make(map[string]int), roles: make(map[string]*combatLogCharacterStats)} // 仅明确开始时允许后续计算完整耗时。
} // 结束战斗状态初始化。

func classifyCombatLogMessage(message string) (string, bool) { // 筛选实际战斗消息并标记是否具有可优化证据。
	switch { // 使用固定分类控制统计大小并避免无关日志进入模型。
	case strings.Contains(message, "战斗超时结束"), strings.Contains(message, "旋转次数达到上限，战斗结束"): // 识别自动战斗失败退出。
		return "timeout", false // 仅超时边界不能代替实际技能证据。
	case strings.Contains(message, "识别到战斗结束"), strings.Contains(message, "检测到战斗结束"): // 兼容底层结束识别与策略动作结束标记。
		return "end", false // 正常结束本身不构成技能证据。
	case strings.Contains(message, "未检测到技能冷却"), strings.Contains(message, "切换角色卡住"), strings.Contains(message, "切人失败"), strings.Contains(message, "切换角色失败"), strings.Contains(message, "技能释放失败"), strings.Contains(message, "未检测到元素爆发"), strings.Contains(message, "技能未就绪"): // 捕捉与轮转可靠性有关的明确失败。
		return "retry", true // 失败是需要优化的实际战斗证据。
	case strings.Contains(message, "血量过低"), strings.Contains(message, "自动吃药"), strings.Contains(message, "使用复活料理"), strings.Contains(message, "使用回血料理"), strings.Contains(message, "血量恢复完成"), strings.Contains(message, "前往七天神像复活"), strings.Contains(message, "角色死亡"), strings.Contains(message, "角色倒下"): // 保留战斗中的生存和恢复证据。
		return "survival", true // 生存失败可以影响策略中的护盾和回血安排。
	case strings.Contains(message, "点按元素战技"), strings.Contains(message, "长按元素战技"), strings.Contains(message, "释放元素战技"), strings.Contains(message, "使用元素战技"): // 识别实际元素战技执行。
		return "skill", true // 技能执行是直接轮转证据。
	case strings.Contains(message, "释放元素爆发"), strings.Contains(message, "使用元素爆发"), strings.Contains(message, "点按元素爆发"), strings.Contains(message, "释放大招"): // 识别实际元素爆发执行。
		return "burst", true // 爆发执行可以支撑能量与轮转建议。
	case strings.Contains(message, "普通攻击"), strings.Contains(message, "重击"), strings.Contains(message, "普攻"): // 识别战斗中记录的攻击行为。
		return "attack", true // 保留站场攻击及其顺序。
	case strings.Contains(message, "成功切换角色"): // 识别明确成功的切人动作。
		return "switch", false // 单独切人不足以证明有技能战斗记录。
	case strings.Contains(message, "自动战斗："), strings.Contains(message, "自动战斗:"): // 识别 JSON 策略已执行的动作标记。
		if strings.Contains(message, "轮次完成") || strings.Contains(message, "结束检测") || strings.Contains(message, "等待") { // 排除只有调度过程而没有角色动作的标记。
			return "control", false // 控制标记仅用于解释动作之间的间隔。
		} // 结束控制动作过滤。
		return "action", true // 保留其他实际策略动作的执行顺序。
	case strings.Contains(message, "跳过战斗结束检查"), strings.Contains(message, "打开编队界面检查战斗是否结束"), strings.Contains(message, "提前跳出战斗结束检查"): // 记录影响战斗耗时的结束检测行为。
		return "endCheck", false // 高频检测只计数并在样本中限量展示。
	default: // 排除无法确认与实际战斗有关的文本。
		return "", false // 不发送原始启动、坐标、账户与采集信息。
	} // 结束固定行为分类。
} // 结束战斗消息筛选。

func sanitizeCombatLogMessage(message string) string { // 对已选中的战斗消息移除无关敏感字段。
	message = combatLogPathPattern.ReplaceAllString(message, "[本地路径]")    // 隐去本地用户名和文件位置。
	message = combatLogURLPattern.ReplaceAllString(message, "[链接]")       // 隐去外部地址及可能携带的访问参数。
	message = combatLogSecretPattern.ReplaceAllString(message, "[凭据已隐藏]") // 隐去偶然夹带的认证字段。
	return combatLogSIDPattern.ReplaceAllString(message, "[用户标识]")        // 返回不包含本机安全标识符的消息。
} // 结束战斗消息脱敏。

func (battle *combatLogBattle) addEvent(event combatLogEvent, original string, significant bool) { // 全量计数与有界采样同步处理一个战斗事件。
	battle.eventCount++                // 即使样本已经满额也保留全量事件数。
	event.Sequence = battle.eventCount // 为独立保留的异常事件记录真实顺序。
	battle.counts[event.Kind]++        // 按固定类别累加本场所有事件。
	if significant {                   // 统计可以支持策略优化的实际证据。
		battle.signals++ // 防止仅有开始、结束和队伍识别的空场次。
	} // 结束有效证据计数。
	if len(battle.first) < combatLogBattleEventLimit/2 { // 保留前半部分动作以展示开场顺序。
		battle.first = append(battle.first, event) // 保存最早的一组原始顺序事件。
	} else { // 开场样本满后滚动保留后半部分动作。
		battle.last = append(battle.last, event)            // 先放入当前最新事件。
		if len(battle.last) > combatLogBattleEventLimit/2 { // 限制末尾样本内存占用。
			battle.last = battle.last[1:] // 丢弃最旧的末尾样本。
		} // 结束末尾样本限制。
	} // 结束普通事件采样。
	if (event.Kind == "retry" || event.Kind == "survival" || event.Kind == "timeout") && len(battle.failures) < 8 { // 独立保留最多八条异常供模型分析。
		battle.failures = append(battle.failures, event) // 防止长场次中间的失败被首尾采样掩盖。
	} // 结束异常样本保留。
	if battle.team == nil { // 未知队伍的动作不能分配给任何角色。
		return // 等待明确识别后开启新的可靠上下文。
	} // 结束未知角色统计保护。
	for _, character := range battle.team.Characters { // 仅检查本场已确认的四名角色。
		if !strings.Contains(original, character) { // 日志没有明确提及角色时不猜测动作归属。
			continue // 保留全队行为计数而不伪造角色统计。
		} // 结束角色归属判断。
		stats := battle.roles[character] // 读取本场该角色的已有观测。
		if stats == nil {                // 首次出现该角色动作时创建统计。
			stats = &combatLogCharacterStats{} // 初始化零值技能和冷却观测。
			battle.roles[character] = stats    // 保存本场角色统计。
		} // 结束角色统计初始化。
		switch event.Kind { // 仅使用日志明确报告的技能类型进行计数。
		case "skill": // 统计真实元素战技执行。
			stats.Skills++ // 不把策略标签重复计作技能执行。
		case "burst": // 统计真实元素爆发执行。
			stats.Bursts++ // 不根据动作名称推断实际成功释放。
		case "attack": // 统计日志记录的站场攻击。
			stats.Attacks++ // 保留普通攻击与重击合计次数。
		case "switch": // 统计成功切到角色的行为。
			stats.Switches++ // 不把尝试切人混入成功次数。
		case "retry": // 统计角色相关的技能或切人失败。
			stats.Retries++ // 为可靠性优化保留完整失败数量。
		} // 结束角色行为计数。
		if match := combatLogCooldownPattern.FindStringSubmatch(original); event.Kind == "skill" && match != nil { // 仅把实际技能消息中的冷却计入观测。
			cooldown, err := strconv.ParseFloat(match[1], 64)   // 解析以秒为单位的实际冷却。
			if err == nil && cooldown >= 0 && cooldown <= 600 { // 排除非法或显然异常的冷却值。
				if stats.CooldownSamples == 0 || cooldown < stats.CooldownMin { // 初始化或更新最小实际冷却。
					stats.CooldownMin = cooldown // 保存全部观测中的最低值。
				} // 结束最小冷却维护。
				if cooldown > stats.CooldownMax { // 更新最大实际冷却。
					stats.CooldownMax = cooldown // 保存全部观测中的最高值。
				} // 结束最大冷却维护。
				stats.CooldownSamples++       // 无论样本是否保留都增加观测数量。
				stats.CooldownSum += cooldown // 保留可精确计算平均值的冷却总和。
			} // 结束冷却有效性判断。
		} // 结束实际冷却采集。
	} // 结束四角色统计。
} // 结束单事件统计与采样。

func newCombatLogAccumulator(team *combatLogTeam) *combatLogAccumulator { // 创建某个规范队伍的全量统计。
	return &combatLogAccumulator{team: team, evidence: combatLogEvidence{Characters: team.Characters, Totals: combatLogTotals{Events: make(map[string]int)}, PerRole: make(map[string]*combatLogCharacterStats), Notes: []string{"统计遍历当前执行完整日志；样本仅展示部分战斗。", "动作标签不代表技能成功命中；日志没有记录的伤害、装备、命座和能量不可推测。"}}} // 限定模型可使用的证据与未知信息边界。
} // 结束队伍聚合初始化。

func (accumulator *combatLogAccumulator) addBattle(battle *combatLogBattle) { // 在选择代表样本前汇总本场全部统计。
	totals := &accumulator.evidence.Totals     // 读取当前队伍全量统计。
	totals.Battles++                           // 记录一场有实际证据的战斗。
	complete := battle.started && battle.ended // 缺少任一显式边界都视为不完整场次。
	if !complete {                             // 对截取或异常中止的场次保留明确统计。
		totals.Incomplete++ // 不将半场误报为可靠完整战斗。
	} else if !battle.timedOut { // 只有正常结束的完整战斗才属于完成场次。
		totals.Completed++ // 保留正常结束数量。
	} // 结束战斗完成状态汇总。
	if battle.timedOut { // 无论是否截到开头都记录超时失败。
		totals.Timeouts++ // 支撑策略耗时和结束检测问题分析。
	} // 结束超时场次计数。
	var duration *float64                                                                   // 缺少可靠起止时间时省略样本耗时。
	if complete && battle.startKnown && battle.endKnown && battle.endMS >= battle.startMS { // 仅对真实完整时间范围计算耗时。
		seconds := float64(battle.endMS-battle.startMS) / 1000        // 支持跨午夜和毫秒精度战斗。
		duration = &seconds                                           // 为样本保留可验证的战斗时长。
		if totals.TimedBattles == 0 || seconds < totals.DurationMin { // 初始化或更新最短完整战斗。
			totals.DurationMin = seconds // 保存所有可靠耗时中的最小值。
		} // 结束最短耗时维护。
		if seconds > totals.DurationMax { // 更新最长完整战斗。
			totals.DurationMax = seconds // 保存所有可靠耗时中的最大值。
		} // 结束最长耗时维护。
		totals.TimedBattles++         // 增加有可靠耗时的场次分母。
		totals.DurationSum += seconds // 保留所有有效耗时总和。
	} // 结束完整战斗耗时汇总。
	for kind, count := range battle.counts { // 合并本场所有固定类别事件。
		totals.Events[kind] += count // 采样不会影响失败、技能或检测事件总数。
	} // 结束全量事件汇总。
	for character, stats := range battle.roles { // 合并本场所有已确认角色的动作与冷却。
		destination := accumulator.evidence.PerRole[character] // 查找该角色累计统计。
		if destination == nil {                                // 首次遇到角色动作时创建累计统计。
			destination = &combatLogCharacterStats{}              // 使用零值作为聚合初值。
			accumulator.evidence.PerRole[character] = destination // 注册已确认角色的统计。
		} // 结束累计角色统计初始化。
		mergeCombatLogCharacterStats(destination, stats) // 合并全部动作次数和冷却观测。
	} // 结束四角色全量汇总。
	events := append(append([]combatLogEvent{}, battle.first...), battle.last...) // 保留开场与末尾的实际日志顺序。
	for _, failure := range battle.failures {                                     // 将普通样本遗漏的重要异常补入代表样本。
		found := false                 // 检查同一时间和消息是否已被普通采样覆盖。
		for _, event := range events { // 最多几十条样本内查找已保留异常。
			if event == failure { // 完全一致的样本不重复向模型展示。
				found = true // 标记该异常已经包含在代表事件中。
				break        // 结束重复样本查找。
			} // 结束异常重复判断。
		} // 结束现有样本扫描。
		if !found { // 仅添加尚未保留的重要异常。
			events = append(events, failure) // 在证据中补充发生在中间的失败信息。
		} // 结束异常样本补充。
	} // 结束异常与普通样本合并。
	sort.Slice(events, func(i, j int) bool { return events[i].Sequence < events[j].Sequence })                                                                                                                             // 保持中间异常和跨午夜事件的真实先后顺序。
	sample := combatLogSample{Number: totals.Battles, Characters: battle.order, Complete: complete, DurationSeconds: duration, EventCounts: battle.counts, Events: events, OmittedEvents: battle.eventCount - len(events)} // 样本携带全场计数和省略数量。
	if accumulator.first == nil {                                                                                                                                                                                          // 首场有效战斗必定保留。
		accumulator.first = &sample // 为模型展示实际开场行为。
	} // 结束首场样本维护。
	accumulator.latest = &sample                                                                             // 持续保留最近一场战斗。
	if duration != nil && (accumulator.longest == nil || *duration > *accumulator.longest.DurationSeconds) { // 选择耗时最长且可可靠计时的完整战斗。
		accumulator.longest = &sample // 为慢战斗优化保留代表实例。
	} // 结束最长战斗维护。
	if battle.counts["retry"] > 0 || battle.counts["survival"] > 0 || battle.timedOut { // 失败或生存异常的战斗优先采样。
		if len(accumulator.failures) == 3 { // 限制异常战斗数量并保留最早异常。
			accumulator.failures = append(accumulator.failures[:1], accumulator.failures[2:]...) // 腾出位置保存最新异常场次。
		} // 结束异常战斗窗口限制。
		accumulator.failures = append(accumulator.failures, sample) // 保存首次与最近出现的异常战斗。
	} // 结束异常战斗采样。
} // 结束整场战斗汇总。

func mergeCombatLogCharacterStats(destination, source *combatLogCharacterStats) { // 将本场角色观测合并到队伍完整统计。
	destination.Skills += source.Skills     // 累计全部元素战技执行次数。
	destination.Bursts += source.Bursts     // 累计全部元素爆发执行次数。
	destination.Attacks += source.Attacks   // 累计全部攻击执行次数。
	destination.Switches += source.Switches // 累计全部成功切人次数。
	destination.Retries += source.Retries   // 累计全部角色失败次数。
	if source.CooldownSamples > 0 {         // 仅有实际冷却观测时更新范围。
		if destination.CooldownSamples == 0 || source.CooldownMin < destination.CooldownMin { // 首次观测或出现更短冷却时更新下界。
			destination.CooldownMin = source.CooldownMin // 保留完整日志的最小实际冷却。
		} // 结束冷却下界更新。
		if source.CooldownMax > destination.CooldownMax { // 出现更长冷却时更新上界。
			destination.CooldownMax = source.CooldownMax // 保留完整日志的最大实际冷却。
		} // 结束冷却上界更新。
		destination.CooldownSamples += source.CooldownSamples // 累计全部冷却观测次数。
		destination.CooldownSum += source.CooldownSum         // 累计全部冷却观测总和。
	} // 结束冷却统计合并。
} // 结束角色统计合并。

func (accumulator *combatLogAccumulator) marshalEvidence() (string, bool, error) { // 在保留全部统计的前提下限制模型证据字符数。
	candidates := []*combatLogSample{accumulator.first, accumulator.latest, accumulator.longest} // 优先展示最早、最近和最慢战斗。
	for index := range accumulator.failures {                                                    // 将保留的异常战斗加入代表样本候选。
		candidates = append(candidates, &accumulator.failures[index]) // 使用稳定数组元素地址收集异常样本。
	} // 结束样本候选组合。
	seen := make(map[int]bool)          // 防止同一场同时属于多个代表类别时重复输出。
	for _, sample := range candidates { // 保留最多六场不重复的代表性战斗。
		if sample != nil && !seen[sample.Number] { // 过滤不存在和已经包含的样本。
			accumulator.evidence.Samples = append(accumulator.evidence.Samples, *sample) // 将有界代表样本写入证据。
			seen[sample.Number] = true                                                   // 记录已包含的战斗序号。
		} // 结束样本去重。
	} // 结束代表样本选择。
	sort.Slice(accumulator.evidence.Samples, func(i, j int) bool {
		return accumulator.evidence.Samples[i].Number < accumulator.evidence.Samples[j].Number
	}) // 按真实战斗序号展示样本。
	reduced := len(accumulator.evidence.Samples) < accumulator.evidence.Totals.Battles // 记录整场样本是否已经压缩。
	for _, sample := range accumulator.evidence.Samples {                              // 检查单场原文是否已在采样阶段压缩。
		reduced = reduced || sample.OmittedEvents > 0 // 单场长战斗也需要说明保留了统计但省略原文。
	} // 结束单场样本压缩检查。
	for { // 最终序列化后按实际字符预算裁减代表事件。
		encoded, err := json.Marshal(accumulator.evidence) // 生成严格 JSON 并保留完整统计。
		if err != nil {                                    // 返回无法编码的内部异常。
			return "", reduced, err // 不将损坏内容传给模型。
		} // 结束 JSON 编码错误检查。
		if utf8.RuneCount(encoded) <= combatLogEvidenceLimit { // 检查包括 JSON 字段在内的完整字符数。
			return string(encoded), reduced, nil // 返回可直接拼入模型提示的有界 JSON。
		} // 结束模型输入预算检查。
		largest, removable := -1, -1                                 // 寻找可删除普通中间事件的最大代表战斗。
		for priority := 0; priority < 4 && largest < 0; priority++ { // 先删普通中间事件，再逐步放宽到首尾和异常兜底。
			for index := range accumulator.evidence.Samples { // 在有限代表样本中选择同优先级的最大目标。
				candidate := combatLogRemovableEvent(accumulator.evidence.Samples[index].Events, priority)                                                  // 判断该样本是否有当前优先级允许删除的事件。
				if candidate >= 0 && (largest < 0 || len(accumulator.evidence.Samples[index].Events) > len(accumulator.evidence.Samples[largest].Events)) { // 优先均匀降低较长样本且保留诊断异常。
					largest, removable = index, candidate // 记录待裁减样本及允许删除的事件位置。
				} // 结束可删除事件比较。
			} // 结束当前优先级样本选择。
		} // 结束预算裁减优先级选择。
		if largest < 0 { // 只剩固定统计仍超限时避免静默截断 JSON。
			return "", reduced, fmt.Errorf("战斗统计超过模型证据长度限制") // 由调用方报告无法构造合法证据。
		} // 结束无法继续压缩的保护。
		sample := &accumulator.evidence.Samples[largest]                                  // 读取本轮裁减目标。
		sample.Events = append(sample.Events[:removable], sample.Events[removable+1:]...) // 仅删除代表原文而不改变完整统计。
		sample.OmittedEvents++                                                            // 明确累加因预算省略的事件数量。
		reduced = true                                                                    // 告知调用方模型证据已经压缩。
	} // 结束有界证据编码循环。
} // 结束模型证据序列化。

func combatLogRemovableEvent(events []combatLogEvent, priority int) int { // 在字符预算裁减时保护首尾和异常诊断消息。
	selected, distance := -1, len(events)+1 // 初始化距离中间位置最近的可删事件。
	for index, event := range events {      // 检查当前代表样本中的有限事件。
		boundary := index == 0 || index == len(events)-1 || event.Kind == "end"                                      // 保护本场首尾及明确结束消息。
		exceptional := event.Kind == "retry" || event.Kind == "survival" || event.Kind == "timeout"                  // 优先保留能解释失败和生存问题的异常。
		if priority == 0 && (boundary || exceptional) || priority == 1 && exceptional || priority == 2 && boundary { // 按普通中间、普通首尾、异常中间、最后兜底依次裁减。
			continue // 保留当前优先级不可删除的证据。
		} // 结束删除优先级保护。
		gap := index - len(events)/2 // 计算该事件与样本中间位置的偏移。
		if gap < 0 {                 // 将前半段偏移转换为非负距离。
			gap = -gap // 保持两侧事件的选择标准一致。
		} // 结束事件距离计算。
		if gap < distance { // 同一优先级优先删除中部普通事件。
			selected, distance = index, gap // 保留最合适的本轮删除目标。
		} // 结束删除目标更新。
	} // 结束代表事件删除目标扫描。
	return selected // 返回允许删除的位置或表示不可删的负值。
} // 结束保护异常的预算裁减选择。
