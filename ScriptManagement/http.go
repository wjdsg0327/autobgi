package ScriptManagement // 提供脚本管理的鉴权 HTTP 接口。

import ( // 引入 HTTP、JSON 和路由处理依赖。
	"auto-bgi/models" // 使用脚本模型声明启动结果类型。
	"encoding/json"   // 解析启动接口中的字符串或数组参数。
	"errors"          // 判断脚本管理业务错误。
	"fmt"             // 包装参数错误以保留业务错误类型。
	"net/http"        // 返回标准 HTTP 状态码。
	"strconv"         // 解析 URL 中的脚本编号。
	"strings"         // 清理查询参数。

	"github.com/gin-gonic/gin" // 使用项目统一的 Gin 路由框架。
)

func RegisterRoutes(group *gin.RouterGroup) { // 将脚本管理接口挂载到鉴权路由组。
	if group == nil { // 防止调用方传入空路由组。
		return // 空路由组不注册任何接口。
	} // 结束路由组检查。
	scriptGroup := group.Group("/scriptManagement")         // 创建脚本管理接口前缀。
	scriptGroup.GET("/list", listHandler)                   // 注册脚本列表接口。
	scriptGroup.GET("/detail", detailHandler)               // 注册脚本详情接口。
	scriptGroup.POST("/create", createHandler)              // 注册脚本创建接口。
	scriptGroup.POST("/update", updateHandler)              // 注册脚本更新接口。
	scriptGroup.DELETE("/delete", deleteHandler)            // 注册脚本删除接口。
	scriptGroup.POST("/run", runHandler)                    // 注册脚本启动接口。
	scriptGroup.POST("/queue", queueHandler)                // 注册临时按顺序创建脚本队列接口。
	scriptGroup.GET("/queue/status", queueStatusHandler)    // 注册脚本运行状态查询接口。
	scriptGroup.POST("/queue/abort", queueAbortHandler)     // 注册脚本队列中止接口。
	scriptGroup.GET("/queues", listQueuesHandler)           // 注册持久化脚本队列列表接口。
	scriptGroup.GET("/queue/detail", queueDetailHandler)    // 注册持久化脚本队列详情接口。
	scriptGroup.POST("/queue/create", createQueueHandler)   // 注册持久化脚本队列创建接口。
	scriptGroup.POST("/queue/update", updateQueueHandler)   // 注册持久化脚本队列更新接口。
	scriptGroup.DELETE("/queue/delete", deleteQueueHandler) // 注册持久化脚本队列删除接口。
	scriptGroup.POST("/queue/run", runQueueHandler)         // 注册持久化脚本队列运行接口。
} // 结束路由注册。

func listHandler(c *gin.Context) { // 处理脚本列表请求。
	items, err := List() // 查询全部脚本记录。
	if err != nil {      // 查询失败时返回统一错误。
		writeError(c, err) // 输出数据库错误。
		return             // 结束当前请求。
	} // 结束查询错误处理。
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "查询成功", "data": items}) // 返回脚本列表。
} // 结束列表处理器。

func detailHandler(c *gin.Context) { // 处理脚本详情请求。
	id, err := parseID(c.Query("id")) // 解析查询参数中的脚本编号。
	if err != nil {                   // 编号格式错误时直接返回。
		writeError(c, err) // 输出参数错误。
		return             // 结束当前请求。
	} // 结束编号解析。
	item, err := Get(id) // 查询指定脚本记录。
	if err != nil {      // 查询失败时返回统一错误。
		writeError(c, err) // 输出查询错误。
		return             // 结束当前请求。
	} // 结束查询错误处理。
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "查询成功", "data": item}) // 返回脚本详情。
} // 结束详情处理器。

func createHandler(c *gin.Context) { // 处理脚本创建请求。
	var request EntryRequest                           // 创建 JSON 请求接收对象。
	if err := c.ShouldBindJSON(&request); err != nil { // 解析请求 JSON 内容。
		writeError(c, fmt.Errorf("%w: 请求参数格式错误", ErrInvalidScript)) // 返回统一参数错误。
		return                                                      // 结束当前请求。
	} // 结束请求解析。
	item, err := Create(request) // 校验并保存脚本记录。
	if err != nil {              // 创建失败时返回业务错误。
		writeError(c, err) // 输出创建错误。
		return             // 结束当前请求。
	} // 结束创建错误处理。
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "创建成功", "data": item}) // 返回新建脚本。
} // 结束创建处理器。

func updateHandler(c *gin.Context) { // 处理脚本更新请求。
	var request EntryRequest                           // 创建 JSON 请求接收对象。
	if err := c.ShouldBindJSON(&request); err != nil { // 解析请求 JSON 内容。
		writeError(c, fmt.Errorf("%w: 请求参数格式错误", ErrInvalidScript)) // 返回统一参数错误。
		return                                                      // 结束当前请求。
	} // 结束请求解析。
	item, err := Update(request) // 校验并保存脚本修改。
	if err != nil {              // 更新失败时返回业务错误。
		writeError(c, err) // 输出更新错误。
		return             // 结束当前请求。
	} // 结束更新错误处理。
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "更新成功", "data": item}) // 返回更新后的脚本。
} // 结束更新处理器。

func deleteHandler(c *gin.Context) { // 处理脚本删除请求。
	id, err := parseID(c.Query("id")) // 解析查询参数中的脚本编号。
	if err != nil {                   // 编号格式错误时直接返回。
		writeError(c, err) // 输出参数错误。
		return             // 结束当前请求。
	} // 结束编号解析。
	if err := Delete(id); err != nil { // 删除指定脚本记录。
		writeError(c, err) // 输出删除错误。
		return             // 结束当前请求。
	} // 结束删除错误处理。
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "删除成功"}) // 返回删除成功。
} // 结束删除处理器。

func runHandler(c *gin.Context) { // 处理脚本启动请求。
	var request struct { // 定义脚本编号和可选单次启动参数。
		ID        uint            `json:"id"`        // 保存待启动脚本编号。
		Arguments json.RawMessage `json:"arguments"` // 保存本次启动覆盖使用的参数文本或数组。
	} // 结束启动请求定义。
	if err := c.ShouldBindJSON(&request); err != nil || request.ID == 0 { // 解析并校验启动编号。
		writeError(c, fmt.Errorf("%w: 脚本编号无效", ErrInvalidScript)) // 返回统一参数错误。
		return                                                    // 结束当前请求。
	} // 结束启动参数校验。
	arguments, hasOverride, err := decodeRunArguments(request.Arguments) // 解析可选覆盖参数。
	if err != nil {                                                      // 参数格式错误时拒绝启动。
		writeError(c, err) // 输出参数解析错误。
		return             // 结束当前请求。
	} // 结束覆盖参数解析。
	var item models.ScriptEntry // 保存已受理启动的脚本记录。
	if hasOverride {            // 传入参数时只对本次启动覆盖默认参数。
		item, err = StartByIDWithArguments(request.ID, arguments) // 创建使用单次参数的脚本后台进程。
	} else { // 未传入覆盖参数时使用记录中保存的默认参数。
		item, err = StartByID(request.ID) // 创建使用默认参数的脚本后台进程。
	} // 结束参数来源分支。
	if err != nil { // 进程创建失败时返回启动错误。
		writeError(c, err) // 输出启动错误。
		return             // 结束当前请求。
	} // 结束启动错误处理。
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "脚本已启动", "data": gin.H{"id": item.ID, "nickname": item.Nickname}}) // 返回立即启动结果。
} // 结束启动处理器。

func decodeRunArguments(raw json.RawMessage) ([]string, bool, error) { // 兼容启动参数文本和参数数组两种请求格式。
	if len(raw) == 0 || string(raw) == "null" { // 请求没有提供覆盖参数时沿用脚本默认值。
		return nil, false, nil // 返回未覆盖标志。
	} // 结束缺省参数判断。
	if raw[0] == '[' { // 数组格式用于调用方已经完成参数拆分的场景。
		var arguments []string                                  // 保存请求中的独立参数。
		if err := json.Unmarshal(raw, &arguments); err != nil { // 解析数组参数内容。
			return nil, true, fmt.Errorf("%w: 启动参数数组格式错误", ErrInvalidScript) // 返回数组格式错误。
		} // 结束数组解析检查。
		if err := validateScriptArgumentList(arguments); err != nil { // 复用统一的参数安全校验。
			return nil, true, err // 返回参数校验错误。
		} // 结束数组参数校验。
		return arguments, true, nil // 返回已拆分的覆盖参数。
	} // 结束数组格式处理。
	var text string                                    // 保存请求中的命令行参数文本。
	if err := json.Unmarshal(raw, &text); err != nil { // 解析字符串格式参数。
		return nil, true, fmt.Errorf("%w: 启动参数应为字符串或字符串数组", ErrInvalidScript) // 返回类型错误。
	} // 结束字符串解析检查。
	normalized, err := normalizeScriptArguments(text) // 校验参数文本并检查引号完整性。
	if err != nil {                                   // 参数文本不合法时拒绝启动。
		return nil, true, err // 返回参数校验错误。
	} // 结束参数文本校验。
	arguments, err := parseCommandArguments(normalized) // 按 Windows 规则拆分参数文本。
	if err != nil {                                     // 参数拆分失败时拒绝启动。
		return nil, true, err // 返回参数解析错误。
	} // 结束参数拆分检查。
	return arguments, true, nil // 返回已拆分的覆盖参数。
} // 结束启动参数解码方法。

func queueHandler(c *gin.Context) { // 处理脚本队列创建请求。
	var request struct { // 定义按顺序保存脚本编号的请求。
		IDs          []uint `json:"ids"`          // 保存前端选择的脚本编号顺序。
		DelaySeconds int    `json:"delaySeconds"` // 保存相邻脚本之间等待的秒数。
	} // 结束队列请求定义。
	if err := c.ShouldBindJSON(&request); err != nil { // 解析队列请求 JSON。
		writeError(c, fmt.Errorf("%w: 请求参数格式错误", ErrInvalidScript)) // 返回统一参数错误。
		return                                                      // 结束当前请求。
	} // 结束队列请求解析。
	status, err := EnqueueWithDelay(request.IDs, request.DelaySeconds) // 创建带指定间隔的后台串行执行队列。
	if err != nil {                                                    // 入队校验失败时不启动任何脚本。
		writeError(c, err) // 输出入队错误。
		return             // 结束当前请求。
	} // 结束入队错误处理。
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "工坊队列已启动", "data": status}) // 返回队列编号和初始状态。
} // 结束脚本队列创建处理器。

func queueStatusHandler(c *gin.Context) { // 处理脚本队列状态查询请求。
	queueID := strings.TrimSpace(c.Query("id")) // 读取并清理队列编号。
	if queueID == "" {                          // 空队列编号无法定位状态。
		writeError(c, fmt.Errorf("%w: 队列编号不能为空", ErrInvalidScript)) // 返回统一参数错误。
		return                                                      // 结束当前请求。
	} // 结束队列编号校验。
	status, err := GetQueueStatus(queueID) // 读取队列实时状态。
	if err != nil {                        // 队列不存在时返回错误。
		writeError(c, err) // 输出状态查询错误。
		return             // 结束当前请求。
	} // 结束状态查询错误处理。
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "查询成功", "data": status}) // 返回队列状态。
} // 结束脚本队列状态处理器。

func queueAbortHandler(c *gin.Context) { // 处理脚本队列中止请求。
	var request struct { // 定义运行任务编号请求。
		ID string `json:"id"` // 保存队列运行任务编号。
	} // 结束中止请求定义。
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.ID) == "" { // 解析并校验运行任务编号。
		writeError(c, fmt.Errorf("%w: 队列运行编号无效", ErrInvalidScript)) // 返回统一参数错误。
		return                                                      // 结束当前请求。
	} // 结束中止参数校验。
	if err := AbortQueue(request.ID); err != nil { // 发送队列中止信号。
		writeError(c, err) // 输出中止错误。
		return             // 结束当前请求。
	} // 结束中止处理。
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "工坊队列中止请求已发送"}) // 返回中止请求成功。
} // 结束脚本队列中止处理器。

func listQueuesHandler(c *gin.Context) { // 处理持久化脚本队列列表请求。
	queues, err := ListQueues() // 查询并展开全部脚本队列。
	if err != nil {             // 查询失败时返回统一错误。
		writeError(c, err) // 输出队列查询错误。
		return             // 结束当前请求。
	} // 结束查询错误处理。
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "查询成功", "data": queues}) // 返回队列列表。
} // 结束脚本队列列表处理器。

func queueDetailHandler(c *gin.Context) { // 处理持久化脚本队列详情请求。
	id, err := parseID(c.Query("id")) // 解析队列编号。
	if err != nil {                   // 编号格式错误时直接返回。
		writeError(c, err) // 输出参数错误。
		return             // 结束当前请求。
	} // 结束编号解析。
	queue, err := GetQueue(id) // 查询并展开队列详情。
	if err != nil {            // 查询失败时返回统一错误。
		writeError(c, err) // 输出队列查询错误。
		return             // 结束当前请求。
	} // 结束查询错误处理。
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "查询成功", "data": queue}) // 返回队列详情。
} // 结束脚本队列详情处理器。

func createQueueHandler(c *gin.Context) { // 处理持久化脚本队列创建请求。
	var request QueueRequest                           // 创建队列请求接收对象。
	if err := c.ShouldBindJSON(&request); err != nil { // 解析请求 JSON 内容。
		writeError(c, fmt.Errorf("%w: 请求参数格式错误", ErrInvalidScript)) // 返回统一参数错误。
		return                                                      // 结束当前请求。
	} // 结束请求解析。
	queue, err := CreateQueue(request) // 校验并保存持久化队列。
	if err != nil {                    // 创建失败时返回业务错误。
		writeError(c, err) // 输出创建错误。
		return             // 结束当前请求。
	} // 结束创建错误处理。
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "工坊队列已创建", "data": queue}) // 返回新建队列。
} // 结束脚本队列创建处理器。

func updateQueueHandler(c *gin.Context) { // 处理持久化脚本队列更新请求。
	var request QueueRequest                           // 创建更新请求接收对象。
	if err := c.ShouldBindJSON(&request); err != nil { // 解析请求 JSON 内容。
		writeError(c, fmt.Errorf("%w: 请求参数格式错误", ErrInvalidScript)) // 返回统一参数错误。
		return                                                      // 结束当前请求。
	} // 结束请求解析。
	queue, err := UpdateQueue(request) // 校验并保存队列更新内容。
	if err != nil {                    // 更新失败时返回业务错误。
		writeError(c, err) // 输出更新错误。
		return             // 结束当前请求。
	} // 结束更新错误处理。
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "工坊队列已更新", "data": queue}) // 返回更新后的队列。
} // 结束脚本队列更新处理器。

func deleteQueueHandler(c *gin.Context) { // 处理持久化脚本队列删除请求。
	id, err := parseID(c.Query("id")) // 解析队列编号。
	if err != nil {                   // 编号格式错误时直接返回。
		writeError(c, err) // 输出参数错误。
		return             // 结束当前请求。
	} // 结束编号解析。
	if err := DeleteQueue(id); err != nil { // 删除指定持久化队列。
		writeError(c, err) // 输出删除错误。
		return             // 结束当前请求。
	} // 结束删除错误处理。
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "工坊队列已删除"}) // 返回删除成功。
} // 结束脚本队列删除处理器。

func runQueueHandler(c *gin.Context) { // 处理持久化脚本队列运行请求。
	var request struct { // 定义队列编号请求。
		ID uint `json:"id"` // 保存待运行的持久化队列编号。
	} // 结束运行请求定义。
	if err := c.ShouldBindJSON(&request); err != nil || request.ID == 0 { // 解析并校验队列编号。
		writeError(c, fmt.Errorf("%w: 队列编号无效", ErrInvalidScript)) // 返回统一参数错误。
		return                                                    // 结束当前请求。
	} // 结束运行参数校验。
	status, err := StartQueueByID(request.ID) // 启动指定持久化队列。
	if err != nil {                           // 队列读取或启动失败时返回错误。
		writeError(c, err) // 输出队列运行错误。
		return             // 结束当前请求。
	} // 结束运行错误处理。
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "工坊队列已启动", "data": status}) // 返回运行任务状态。
} // 结束脚本队列运行处理器。

func parseID(value string) (uint, error) { // 解析接口查询参数中的正整数编号。
	number, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64) // 解析十进制编号。
	if err != nil || number == 0 || uint64(uint(number)) != number {   // 拒绝空值、零值和溢出编号。
		return 0, fmt.Errorf("%w: 脚本编号无效", ErrInvalidScript) // 返回统一编号错误。
	} // 结束编号范围检查。
	return uint(number), nil // 返回有效主键。
} // 结束编号解析。

func writeError(c *gin.Context, err error) { // 将业务错误转换为统一 JSON 响应。
	status := http.StatusInternalServerError // 默认返回服务器内部错误。
	if errors.Is(err, ErrInvalidScript) {    // 参数校验错误返回客户端错误。
		status = http.StatusBadRequest // 设置 400 状态码。
	} else if errors.Is(err, ErrScriptNotFound) { // 记录不存在返回资源错误。
		status = http.StatusNotFound // 设置 404 状态码。
	} else if errors.Is(err, ErrScriptConflict) { // 昵称冲突返回资源冲突。
		status = http.StatusConflict // 设置 409 状态码。
	} else if errors.Is(err, ErrQueueNotFound) { // 队列不存在返回资源错误。
		status = http.StatusNotFound // 设置 404 状态码。
	} else if errors.Is(err, ErrQueueConflict) { // 队列名称冲突返回资源冲突。
		status = http.StatusConflict // 设置 409 状态码。
	} else if errors.Is(err, ErrQueueBusy) || errors.Is(err, ErrScriptRunning) { // 运行中的队列或程序拒绝重复启动。
		status = http.StatusConflict // 设置 409 状态码。
	} // 结束错误状态映射。
	c.JSON(status, gin.H{"code": 0, "msg": err.Error(), "error": err.Error()}) // 返回前端可读错误。
} // 结束错误响应方法。
