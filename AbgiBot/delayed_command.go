package AbgiBot // 提供机器人通用的一次性延时命令解析与调度能力。

import ( // 引入严格格式校验、计时和串行执行所需的标准库。
	"auto-bgi/autoLog" // 记录图片定时任务成功后的后台结果。
	"fmt"              // 构造任务回复和错误信息。
	"strconv"          // 将分钟数转换为整数。
	"strings"          // 按首个连字符拆分并保留完整普通命令。
	"sync"             // 避免多个延时任务同时执行。
	"time"             // 计算执行时间并创建一次性计时器。
	"unicode"          // 检查分隔符后的各种空白字符。
) // 结束标准库导入。

const delayedBotCommandUsage = "格式：正整数-Bot命令，单位为分钟，分隔符两侧不能有空格，例如 5-截图" // 统一帮助和参数错误中的格式说明。

type delayedBotCommand struct { // 仅保存通用延时所需的信息，不再单独解释具体动作的参数。
	delay   time.Duration // 保存从接收命令起计算的等待时长。
	command string        // 保存首个连字符后完整的普通命令及参数。
} // 结束任务参数定义。

func isDelayedBotCommandCandidate(command string) bool { // 识别正确或常见错误的延时输入，让机器人回复格式错误而不响应普通聊天。
	command = strings.TrimSpace(command) // 与机器人入口采用相同的首尾空白处理。
	if command == "" {                   // 空消息不属于延时输入。
		return false // 保持普通空消息处理行为。
	} // 结束空消息检查。
	numericStart := command[0] >= '0' && command[0] <= '9' || strings.ContainsRune("+.-", rune(command[0])) // 识别数字、负数和小数等待校验的时间前缀。
	if _, inner, separated := strings.Cut(command, "-"); separated {                                        // 只检查首个连字符，后面的连字符属于普通命令。
		inner = strings.TrimSpace(inner)                                                     // 此处仅为识别错误格式，不修改最终保存的命令。
		if numericStart || isImmediateBotCommandText(inner) || isQQBotOpenIDCommand(inner) { // 数字前缀或明确的命令后缀表示用户尝试创建延时任务。
			return true // 让解析器进一步校验分钟数和分隔符。
		} // 结束连字符格式候选检查。
	} // 结束连字符输入检查。
	if _, inner, legacy := strings.Cut(command, "分钟"); legacy { // 识别已经停用的自然语言格式，避免误触发立即执行。
		inner = strings.TrimSpace(inner)                   // 清理旧格式中的间隔以便识别动作。
		for _, suffix := range []string{"之后", "以后", "后"} { // 识别旧格式及常见的相近写法。
			if tail, found := strings.CutPrefix(inner, suffix); found { // 去除一次时间后缀以识别命令。
				inner = strings.TrimSpace(tail) // 只用于候选识别，不接受该格式创建任务。
				break                           // 避免反复删除动作文本。
			} // 结束旧后缀检查。
		} // 结束旧格式动作提取。
		return numericStart || isImmediateBotCommandText(inner) || isQQBotOpenIDCommand(inner) // 拦截旧命令，同时忽略普通聊天中的分钟文字。
	} // 结束旧格式候选识别。
	tail := strings.TrimLeft(command, "0123456789+-. \t\r\n") // 识别漏写分隔符但后面有明确命令的输入。
	return tail != command && isImmediateBotCommandText(tail) // 让诸如“10截图”得到格式提示，纯数字聊天保持忽略。
} // 结束延时输入候选识别。

func parseDelayedBotCommand(command string) (delayedBotCommand, bool, error) { // 返回任务、是否为延时输入及校验错误，错误输入不可落入普通命令执行。
	request := delayedBotCommand{}                                                    // 初始化通用任务参数。
	command = strings.TrimSpace(command)                                              // 仅去掉整条消息首尾空白。
	if isImmediateBotCommandText(command) || !isDelayedBotCommandCandidate(command) { // 先保护普通命令及其名称中的连字符和时间文字。
		return request, false, nil // 将普通命令交回统一执行入口。
	} // 结束普通命令与聊天检查。
	minutesText, inner, separated := strings.Cut(command, "-")                                                                   // 严格按首个半角连字符拆分，后面的内容保持原样。
	if !separated || minutesText == "" || strings.IndexFunc(minutesText, func(r rune) bool { return r < '0' || r > '9' }) >= 0 { // 拒绝旧语法、非数字、小数、负数和分隔符左侧空白。
		return request, true, fmt.Errorf("延时命令格式错误：%s", delayedBotCommandUsage) // 统一提示新格式，禁止继续执行普通命令。
	} // 结束时间语法检查。
	minutes, err := strconv.ParseInt(minutesText, 10, 64)                    // 使用固定宽度解析分钟数。
	if err != nil || minutes > int64((time.Duration(1<<63-1))/time.Minute) { // 在转换为纳秒前检查整数和时长溢出。
		return request, true, fmt.Errorf("延时命令格式错误：分钟数超出支持的时间范围") // 拒绝可能导致提前触发的溢出输入。
	} // 结束时间范围检查。
	if minutes <= 0 { // 零分钟不满足正整数延时要求。
		return request, true, fmt.Errorf("延时命令格式错误：分钟数必须为正整数") // 明确拒绝零分钟任务。
	} // 结束分钟数正值检查。
	if inner == "" || strings.TrimLeftFunc(inner, unicode.IsSpace) != inner { // 不允许空命令或分隔符右侧空白，命令参数内部空白保持原样。
		return request, true, fmt.Errorf("延时命令格式错误：%s", delayedBotCommandUsage) // 提示正确的数字与命令分隔规则。
	} // 结束命令边界检查。
	if !isImmediateBotCommandText(inner) { // 只允许统一普通命令执行器实际支持的命令。
		if isDelayedBotCommandCandidate(inner) { // 内层再次采用延时格式时禁止创建嵌套任务。
			return request, true, fmt.Errorf("延时命令格式错误：不支持嵌套延时，请直接填写要执行的Bot命令") // 防止到点再次创建计时器。
		} // 结束嵌套延时检查。
		if isQQBotOpenIDCommand(inner) { // OpenID 查询依赖原始 QQ 消息上下文，不能通用延时执行。
			return request, true, fmt.Errorf("延时命令格式错误：OpenID查询需要原始消息信息，请直接发送查询命令") // 保留原有即时查询入口。
		} // 结束上下文命令检查。
		return request, true, fmt.Errorf("延时命令格式错误：未知Bot命令，请发送“帮助”查看支持的命令") // 拒绝未知动作及错误的命令名称。
	} // 结束内层命令校验。
	request.delay = time.Duration(minutes) * time.Minute // 安全地转换为等待时长。
	request.command = inner                              // 完整保存普通命令，配置组和脚本路径中的连字符不再被拆分。
	return request, true, nil                            // 返回可以安全注册的通用一次性任务。
} // 结束严格延时命令解析。

type delayedBotScheduler struct { // 通过依赖注入隔离真实计时、命令执行和通知，便于无副作用验证。
	executionMu sync.Mutex                              // 仅对新增延时任务的执行过程加锁。
	now         func() time.Time                        // 提供接收时间和计时器注册时间。
	afterFunc   func(time.Duration, func()) *time.Timer // 生产环境使用一次性计时器，测试环境可控制触发时间。
	execute     func(string) (string, error)            // 直接执行普通命令，禁止重新进入延时解析入口。
	report      func(string, error)                     // 将执行结果写入日志并发送到配置的通知渠道。
} // 结束调度器定义。

func (scheduler *delayedBotScheduler) handle(command string) (string, bool) { // 接收命令并立即回复创建结果，不等待命令执行。
	receivedAt := scheduler.now()                            // 在解析前记录接收时间。
	request, matched, err := parseDelayedBotCommand(command) // 区分普通命令、错误输入和有效任务。
	if !matched {                                            // 普通命令不应创建计时器。
		return "", false // 交回原有机器人即时处理流程。
	} // 结束普通命令检查。
	if err != nil { // 错误延时输入必须在此结束处理。
		return "创建一次性定时任务失败：" + err.Error(), true // 回复错误并阻止立即执行。
	} // 结束参数错误处理。
	runAt := receivedAt.Add(request.delay)                   // 计算本机时间下的预计执行时刻。
	scheduler.afterFunc(runAt.Sub(scheduler.now()), func() { // 独立注册一次性回调，并扣除解析消耗的时间。
		result, runErr := scheduler.run(request)                 // 串行执行普通命令，失败不会重新注册任务。
		if runErr == nil && isImageBotCommand(request.command) { // 图片命令成功时图片本身就是结果，避免再发延时成功文字。
			if autoLog.Sugar != nil {
				autoLog.Sugar.Infof("一次性定时任务已发送图片：命令=%s，预计执行时间=%s", request.command, runAt.Format("2006-01-02 15:04:05"))
			}
			return
		}
		title := "一次性定时任务执行结果" // 普通命令返回的文字直接作为任务结果。
		if runErr != nil {     // 接收到真实执行错误时保留错误级别。
			title = "一次性定时任务执行失败" // 将通知标题标记为失败。
			if result == "" {     // 普通命令已有错误回复时原样保留。
				result = runErr.Error() // 没有文字回复的异常使用底层错误作为结果。
			} // 结束结果回退处理。
		} // 结束错误结果处理。
		message := fmt.Sprintf("%s\n命令：%s\n预计执行时间：%s\n%s", title, request.command, runAt.Format("2006-01-02 15:04:05"), result) // 附上完整命令和预计时间，透传执行结果。
		scheduler.report(message, runErr)                                                                                       // 释放执行锁之后再发送通知，避免慢通知阻塞其他任务。
	}) // 完成内存任务注册，不写入数据库或任务列表。
	return fmt.Sprintf("一次性定时任务已创建\n命令：%s\n延时：%d 分钟\n预计执行时间：%s\nABGI 退出后任务失效。", request.command, request.delay/time.Minute, runAt.Format("2006-01-02 15:04:05")), true // 立即回复可核对的任务信息。
} // 结束通用任务创建。

func (scheduler *delayedBotScheduler) run(request delayedBotCommand) (result string, err error) { // 串行执行一次普通命令，并将异常转换为执行失败。
	scheduler.executionMu.Lock()         // 防止多个延时命令同时操作共享状态。
	defer scheduler.executionMu.Unlock() // 无论成功、失败或异常都释放执行锁。
	defer func() {                       // 保护一次性计时器协程。
		if recovered := recover(); recovered != nil { // 捕获普通命令执行期间的异常。
			err = fmt.Errorf("执行异常：%v", recovered) // 将异常交给统一日志和通知流程。
		} // 结束异常检查。
	}() // 注册执行异常处理。
	return scheduler.execute(request.command) // 直接调用普通命令执行器，不递归创建延时任务。
} // 结束串行执行。
