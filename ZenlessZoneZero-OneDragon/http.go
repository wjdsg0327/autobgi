package zzz // 提供挂载现有鉴权的模块接口。

import ( // 引入请求解析与路由工具。
	"encoding/json"            // 解析结构化启动参数。
	"errors"                   // 判断空请求及解析错误。
	"fmt"                      // 生成中文校验说明。
	"github.com/gin-gonic/gin" // 复用现有 HTTP 路由框架。
	"io"                       // 检查请求是否仅含一个 JSON 值。
	"net/http"                 // 使用标准 HTTP 状态码。
	"strconv"                  // 解析递增日志游标。
	"strings"                  // 处理定时任务参数。
) // 结束依赖声明。

func decodeJSON(reader io.Reader, target any) error { // 对用户参数进行严格且唯一的 JSON 解析。
	decoder := json.NewDecoder(reader)             // 创建顺序解析器。
	decoder.DisallowUnknownFields()                // 拒绝不受支持的启动参数。
	if err := decoder.Decode(target); err != nil { // 检查当前条件并执行对应的处理分支。
		return err // 返回当前操作的结果或错误。
	} // 传递第一个值的解析结果。
	var extra any                                     // 用于检测第一个 JSON 后的多余内容。
	if err := decoder.Decode(&extra); err != io.EOF { // 检查当前条件并执行对应的处理分支。
		return errors.New("请求只能包含一个 JSON 对象") // 返回当前操作的结果或错误。
	} // 防止合法前缀后夹带额外内容。
	return nil // 参数结构完整且唯一。
} // 结束严格 JSON 解析。

func bindRequest(c *gin.Context, target any) error { // 限制模块控制请求的输入大小。
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64*1024) // 避免超大 JSON 消耗内存。
	return decodeJSON(c.Request.Body, target)                               // 统一解析请求体。
} // 结束有限请求绑定。

func respondError(c *gin.Context, code int, err error) { // 使用前端已有拦截器可识别的错误格式。
	c.JSON(code, gin.H{"error": err.Error()}) // 输出明确的中文操作错误。
} // 结束统一错误响应。

func ParseRunOptions(data string) (*RunOptions, error) { // 解析手动或定时请求中可选的运行参数。
	if strings.TrimSpace(data) == "" { // 检查当前条件并执行对应的处理分支。
		return nil, nil // 返回当前操作的结果或错误。
	} // 空定时参数沿用当前模块默认配置。
	var options *RunOptions                                               // 只接受对象，不把 JSON 空值当作显式选项。
	if err := decodeJSON(strings.NewReader(data), &options); err != nil { // 检查当前条件并执行对应的处理分支。
		return nil, fmt.Errorf("ZZZ 运行参数错误：%w", err) // 返回当前操作的结果或错误。
	} // 拒绝错误类型、额外字段及多余 JSON。
	if options == nil { // 检查当前条件并执行对应的处理分支。
		return nil, errors.New("ZZZ 运行参数必须是对象") // 返回当前操作的结果或错误。
	} // 禁止用空值隐藏错误配置。
	return options, nil // 实例存在性在启动前按最新官方配置校验。
} // 结束可选运行参数解析。

func (s *Service) RunScheduled(data string) error { // 将现有调度器触发接入相同的启动服务。
	options, err := ParseRunOptions(data) // 检查保存的定时参数格式。
	if err == nil {                       // 检查当前条件并执行对应的处理分支。
		_, err = s.Start(options, "scheduled") // 完成当前步骤的数据处理。
	} // 统一校验权限、冲突和实例。
	if err != nil { // 检查当前条件并执行对应的处理分支。
		s.RecordSkipped(err.Error()) // 完成当前步骤的数据处理。
	} // 拒绝时保存原因并按配置通知。
	return err // 向现有任务日志返回执行结果。
} // 结束定时触发处理。

func (s *Service) RegisterRoutes(parent *gin.RouterGroup) { // 仅在现有已鉴权的路由组下注册接口。
	group := parent.Group("/zzz-one-dragon")                                         // 为模块保留独立接口前缀。
	group.GET("/config", func(c *gin.Context) { c.JSON(http.StatusOK, s.Config()) }) // 获取独立配置。
	group.POST("/config", func(c *gin.Context) {                                     // 保存安装及默认运行设置。
		cfg := s.Config()                            // 缺省字段保留现有配置值。
		if err := bindRequest(c, &cfg); err != nil { // 检查当前条件并执行对应的处理分支。
			respondError(c, http.StatusBadRequest, err) // 完成当前步骤的数据处理。
			return                                      // 完成当前步骤的数据处理。
		} // 拒绝错误请求。
		result, err := s.SaveConfig(cfg) // 保存前检查环境和默认实例。
		if err != nil {                  // 检查当前条件并执行对应的处理分支。
			respondError(c, http.StatusBadRequest, err) // 完成当前步骤的数据处理。
			return                                      // 完成当前步骤的数据处理。
		} // 返回可供页面展示的保存错误。
		c.JSON(http.StatusOK, result) // 返回真实持久化的配置。
	}) // 结束配置保存路由。
	group.POST("/detect", func(c *gin.Context) { // 检测未保存的安装路径。
		var request struct { // 声明当前处理需要的局部数据。
			InstallDir string `json:"installDir"` // 完成当前步骤的数据处理。
			Launcher   string `json:"launcher"`   // 完成当前步骤的数据处理。
		} // 仅允许指定目录及官方启动器。
		if err := bindRequest(c, &request); err != nil { // 检查当前条件并执行对应的处理分支。
			respondError(c, http.StatusBadRequest, err) // 完成当前步骤的数据处理。
			return                                      // 完成当前步骤的数据处理。
		} // 拒绝无法解析的输入。
		result, err := detectInstallation(request.InstallDir, request.Launcher) // 检测仅读取配置，不启动官方程序。
		if err != nil {                                                         // 检查当前条件并执行对应的处理分支。
			respondError(c, http.StatusBadRequest, err) // 完成当前步骤的数据处理。
			return                                      // 完成当前步骤的数据处理。
		} // 显示真实环境检测错误。
		c.JSON(http.StatusOK, result) // 返回可用启动器和实例列表。
	}) // 结束安装检测路由。
	group.GET("/instances", func(c *gin.Context) { // 读取已保存安装中的最新账号实例。
		cfg := s.Config()                               // 固定本次读取的配置快照。
		instances, err := readInstances(cfg.InstallDir) // 只读官方 YAML 文件。
		if err != nil {                                 // 检查当前条件并执行对应的处理分支。
			respondError(c, http.StatusBadRequest, err) // 完成当前步骤的数据处理。
			return                                      // 完成当前步骤的数据处理。
		} // 账号配置缺失时不编造默认实例。
		c.JSON(http.StatusOK, gin.H{"instances": instances}) // 返回实例列表对象。
	}) // 结束实例查询路由。
	group.POST("/start", func(c *gin.Context) { // 快速受理本次一条龙启动。
		var options *RunOptions                                                     // 空请求体表示使用模块默认设置。
		if err := bindRequest(c, &options); err != nil && !errors.Is(err, io.EOF) { // 检查当前条件并执行对应的处理分支。
			respondError(c, http.StatusBadRequest, err) // 完成当前步骤的数据处理。
			return                                      // 完成当前步骤的数据处理。
		} // 严格限制公开运行参数。
		record, err := s.Start(options, "manual") // 后台执行并立即返回受管运行。
		if err != nil {                           // 检查当前条件并执行对应的处理分支。
			respondError(c, http.StatusConflict, err) // 完成当前步骤的数据处理。
			return                                    // 完成当前步骤的数据处理。
		} // 将无法发起运行的原因返回页面。
		c.JSON(http.StatusAccepted, gin.H{"run": record}) // 返回可关联状态和停止操作的运行编号。
	}) // 结束启动路由。
	group.POST("/stop", func(c *gin.Context) { // 停止明确指定的运行。
		var request struct { // 声明当前处理需要的局部数据。
			RunID string `json:"runId"` // 完成当前步骤的数据处理。
		} // 停止请求必须携带运行编号。
		if err := bindRequest(c, &request); err != nil { // 检查当前条件并执行对应的处理分支。
			respondError(c, http.StatusBadRequest, err) // 完成当前步骤的数据处理。
			return                                      // 完成当前步骤的数据处理。
		} // 拒绝缺失或错误的结构。
		if request.RunID == "" { // 检查当前条件并执行对应的处理分支。
			respondError(c, http.StatusBadRequest, errors.New("缺少运行编号")) // 完成当前步骤的数据处理。
			return                                                       // 完成当前步骤的数据处理。
		} // 防止无目标的停止操作。
		record, err := s.Stop(request.RunID) // 定向核对并停止本次受管进程。
		if err != nil {                      // 检查当前条件并执行对应的处理分支。
			respondError(c, http.StatusConflict, err) // 完成当前步骤的数据处理。
			return                                    // 完成当前步骤的数据处理。
		} // 返回过期编号或权限错误。
		c.JSON(http.StatusOK, gin.H{"run": record}) // 由页面继续等待真实终态。
	}) // 结束停止路由。
	group.GET("/status", func(c *gin.Context) { // 读取可恢复的运行状态。
		busy, record, storageError := s.Status()                                                                                           // 查询一致的运行快照。
		c.JSON(http.StatusOK, gin.H{"configured": s.Config().InstallDir != "", "busy": busy, "run": record, "storageError": storageError}) // 同时暴露无法保存状态的实际错误。
	}) // 结束状态路由。
	group.GET("/logs", func(c *gin.Context) { // 返回指定运行的下一批日志。
		cursor, err := strconv.ParseUint(c.DefaultQuery("cursor", "0"), 10, 64) // 解析无符号递增游标。
		if err != nil {                                                         // 检查当前条件并执行对应的处理分支。
			respondError(c, http.StatusBadRequest, errors.New("日志游标无效")) // 完成当前步骤的数据处理。
			return                                                       // 完成当前步骤的数据处理。
		} // 拒绝非法游标。
		entries, next, reset, err := s.Logs(c.Query("runId"), cursor) // 检查运行编号并读取有界增量日志。
		if err != nil {                                               // 检查当前条件并执行对应的处理分支。
			respondError(c, http.StatusConflict, err) // 完成当前步骤的数据处理。
			return                                    // 完成当前步骤的数据处理。
		} // 通知页面切换到当前运行。
		c.JSON(http.StatusOK, gin.H{"runId": c.Query("runId"), "entries": entries, "cursor": next, "reset": reset}) // 返回实际已交付日志的末尾游标及关联运行编号。
	}) // 结束日志路由。
} // 结束模块路由注册。
