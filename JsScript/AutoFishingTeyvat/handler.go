package AutoFishingTeyvat // 提供提瓦特钓鱼数据和配置的认证接口。

import ( // 引入接口处理所需依赖。
	"errors"                   // 识别配置冲突等结构化错误。
	"github.com/gin-gonic/gin" // 复用项目现有路由框架。
	"net/http"                 // 使用标准响应状态和请求大小限制。
	"os"                       // 识别脚本文件不存在的错误。
	"strconv"                  // 校验配置实例的数组位置。
	"time"                     // 使用服务端当前时间计算冷却。
) // 结束依赖声明。

func RegisterRoutes(api *gin.RouterGroup, betterGIRoot func() string) { // 将钓鱼功能挂载到现有认证路由并实时读取安装目录。
	group := api.Group("/autoFishingTeyvat") // 固定功能的接口前缀。
	group.Use(func(c *gin.Context) {         // 禁止浏览器缓存本地记录和配置版本。
		c.Header("Cache-Control", "no-store") // 确保刷新和保存校验使用最新数据。
		c.Next()                              // 继续处理认证后的请求。
	}) // 结束缓存控制中间件。
	group.GET("/dashboard", func(c *gin.Context) { // 提供按记录标识读取的看板数据。
		data, err := LoadDashboard(betterGIRoot(), c.Query("profile"), time.Now()) // 从实际脚本目录计算昼夜状态。
		if err != nil {                                                            // 将读取失败明确返回，允许前端保留旧数据。
			writeFishingError(c, err) // 按错误类型输出状态码。
			return                    // 终止本次失败请求。
		} // 结束读取异常分支。
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": data}) // 使用统一成功响应格式。
	}) // 结束看板接口。
	group.POST("/archive/backup", func(c *gin.Context) { // 提供手动备份钓鱼冷却记录。
		data, err := BackupArchive(betterGIRoot()) // 在 BetterGI 脚本目录中创建同目录备份。
		if err != nil {                            // 处理目录缺失或备份失败。
			writeFishingError(c, err) // 返回可展示的错误说明。
			return                    // 终止失败请求。
		} // 结束备份异常分支。
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": data}) // 返回备份相对路径。
	}) // 结束手动备份接口。
	group.POST("/archive/reset", func(c *gin.Context) { // 提供单时段或整条记录标识清理。
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10) // 限制清理请求体大小。
		var request ArchiveResetRequest                                        // 接收明确的记录清理范围。
		if err := c.ShouldBindJSON(&request); err != nil {                     // 拒绝缺少或错误格式的请求。
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": "钓鱼 CD 清理参数格式错误"}) // 不执行任何文件修改。
			return                                                                           // 终止非法请求。
		} // 完成请求体解析。
		data, err := ResetArchive(betterGIRoot(), request) // 自动备份后原子清理目标记录。
		if err != nil {                                    // 处理并发变化、记录不存在或文件损坏。
			writeFishingError(c, err) // 返回明确的业务错误。
			return                    // 终止失败请求。
		} // 结束清理异常分支。
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": data}) // 返回备份路径和清理范围。
	}) // 结束记录清理接口。
	group.GET("/configurations", func(c *gin.Context) { // 提供已有钓鱼实例列表。
		data, err := ListConfigurations(betterGIRoot()) // 仅列出真正引用钓鱼脚本的实例。
		if err != nil {                                 // 捕获配置组枚举失败。
			writeFishingError(c, err) // 返回可显示的错误说明。
			return                    // 停止输出成功响应。
		} // 结束异常分支。
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": data}) // 返回组名和实例位置。
	}) // 结束配置组列表接口。
	group.GET("/settings", func(c *gin.Context) { // 读取单个钓鱼实例的原始设置和有序字段定义。
		position, err := strconv.Atoi(c.Query("arrayPosition")) // 严格解析实际数组位置。
		if err != nil || position < 0 {                         // 拒绝缺失或非法实例位置。
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": "请选择有效的钓鱼脚本实例"}) // 给出明确参数错误。
			return                                                                         // 不继续访问配置文件。
		} // 结束位置校验。
		data, err := LoadSettings(betterGIRoot(), c.Query("groupName"), position) // 读取版本及当前实例。
		if err != nil {                                                           // 捕获目标变更和读取失败。
			writeFishingError(c, err) // 输出对应错误状态。
			return                    // 保留前端现有草稿。
		} // 结束读取异常分支。
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": data}) // 返回表单所需完整数据。
	}) // 结束设置读取接口。
	group.PUT("/settings", func(c *gin.Context) { // 仅保存当前实例的字段补丁。
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20) // 限制配置补丁大小避免异常请求占用内存。
		var payload struct {                                                  // 使用指针区分合法的第零个实例和未传递位置。
			SaveSettingsRequest      // 复用配置保存的其他请求字段。
			ArrayPosition       *int `json:"arrayPosition"` // 要求调用者明确指定目标实例。
		} // 结束接口必填字段包装。
		if err := c.ShouldBindJSON(&payload); err != nil || payload.ArrayPosition == nil { // 拒绝无法解析或缺少实例位置的请求。
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": "钓鱼配置保存参数格式错误"}) // 不向客户端回显原始请求。
			return                                                                         // 不执行任何文件写入。
		} // 结束请求解析。
		payload.SaveSettingsRequest.ArrayPosition = *payload.ArrayPosition     // 传递已经明确提供的数组位置。
		data, err := SaveSettings(betterGIRoot(), payload.SaveSettingsRequest) // 校验版本并安全更新指定实例。
		if err != nil {                                                        // 保存冲突或失败时保留前端草稿。
			writeFishingError(c, err) // 冲突使用独立状态码返回。
			return                    // 不报告保存成功。
		} // 结束保存异常分支。
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": data}) // 返回回读后的设置及新版本。
	}) // 结束设置保存接口。
} // 结束路由注册。

func writeFishingError(c *gin.Context, err error) { // 将数据层错误转换成统一接口响应。
	status := http.StatusInternalServerError // 默认将文件读写故障视为服务端错误。
	var settingsErr *SettingsError           // 接收配置层的参数及冲突错误。
	if errors.As(err, &settingsErr) {        // 优先采用配置层明确指定的状态码。
		status = settingsErr.Status // 保留参数错误、缺失目标和版本冲突语义。
	} else if errors.Is(err, ErrInvalidProfile) || errors.Is(err, ErrInvalidRoot) { // 识别非法存档标识和未配置的安装目录。
		status = http.StatusBadRequest // 拒绝不符合要求的查询参数。
	} else if errors.Is(err, os.ErrNotExist) { // 区分未安装脚本与其他读取失败。
		status = http.StatusNotFound // 允许界面展示缺失脚本提示。
	} // 结束错误分类。
	c.JSON(status, gin.H{"status": "error", "msg": err.Error()}) // 返回中文错误说明供页面展示。
} // 结束统一错误响应。
