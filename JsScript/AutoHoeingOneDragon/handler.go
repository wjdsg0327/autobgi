package AutoHoeingOneDragon // 提供锄地一条龙看板的认证路由。

import ( // 导入路由处理所需依赖。
	"encoding/json" // 解析管理请求 JSON。
	"errors"        // 识别数据层定义的参数错误。
	"net/http"      // 返回标准 HTTP 状态码。
	"os"            // 识别脚本目录不存在的错误。
	"time"          // 为看板计算服务端当前时间。

	"github.com/gin-gonic/gin" // 复用项目现有的 Gin 路由框架。
) // 结束依赖导入。

func RegisterRoutes(api *gin.RouterGroup, betterGIRoot func() string) { // 将锄地一条龙接口挂载到认证路由组。
	group := api.Group("/autoHoeingOneDragon") // 固定锄地一条龙接口前缀。
	group.Use(func(c *gin.Context) {           // 为本地脚本数据禁止浏览器缓存。
		c.Header("Cache-Control", "no-store") // 确保手动刷新读取最新记录。
		c.Next()                              // 继续执行看板请求处理器。
	}) // 结束缓存控制中间件。
	group.GET("/dashboard", func(c *gin.Context) { // 提供账户可选的只读看板接口。
		root := ""               // 预留 BetterGI 根目录变量。
		if betterGIRoot != nil { // 兼容调用方未提供目录函数的情况。
			root = betterGIRoot() // 读取当前配置中的 BetterGI 根目录。
		} // 结束目录函数判空。
		data, err := LoadDashboard(root, c.Query("profile"), time.Now()) // 读取并合并当前账户看板数据。
		if err != nil {                                                  // 将读取失败转换为统一中文响应。
			writeHoeingError(c, err) // 按错误类型写出 HTTP 状态。
			return                   // 结束失败请求。
		} // 结束读取异常处理。
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": data}) // 返回统一成功响应。
	}) // 结束看板接口。
	group.PUT("/blacklist", func(c *gin.Context) { // 提供账户黑名单立即保存接口。
		root := hoeingRoot(betterGIRoot)                                      // 读取当前 BetterGI 根目录。
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20) // 限制黑名单请求体大小。
		var request struct {                                                  // 定义黑名单保存请求。
			Profile string   `json:"profile"` // 保存目标账户名称。
			Version string   `json:"version"` // 保存客户端读取到的版本。
			Items   []string `json:"items"`   // 保存完整黑名单数组。
		} // 结束黑名单请求定义。
		if err := c.ShouldBindJSON(&request); err != nil { // 解析黑名单 JSON。
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": "黑名单保存参数格式错误"}) // 返回参数格式错误。
			return                                                                        // 结束无效请求。
		} // 结束请求解析。
		data, err := saveBlacklist(root, request.Profile, request.Version, request.Items) // 执行版本校验和原子保存。
		if err != nil {                                                                   // 检查黑名单保存结果。
			writeHoeingError(c, err) // 返回中文管理错误。
			return                   // 结束保存失败请求。
		} // 结束保存结果检查。
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": data}) // 返回保存后的黑名单和版本。
	}) // 结束黑名单保存接口。
	group.GET("/pickupItems", func(c *gin.Context) { // 提供拾取模板目录列表接口。
		data, err := loadPickupItems(hoeingRoot(betterGIRoot)) // 读取源模板和保留模板。
		if err != nil {                                        // 检查模板目录读取结果。
			writeHoeingError(c, err) // 返回中文管理错误。
			return                   // 结束读取失败请求。
		} // 结束目录读取结果检查。
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": data}) // 返回模板目录列表。
	}) // 结束模板列表接口。
	group.POST("/pickupItems", func(c *gin.Context) { // 提供拾取模板复制接口。
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20) // 限制复制请求体大小。
		var request struct {                                                  // 定义模板复制请求。
			Path string `json:"path"` // 保存源模板相对路径。
		} // 结束复制请求定义。
		if err := json.NewDecoder(c.Request.Body).Decode(&request); err != nil { // 解析模板复制 JSON。
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": "拾取模板复制参数格式错误"}) // 返回参数格式错误。
			return                                                                         // 结束无效复制请求。
		} // 结束复制请求解析。
		data, err := copyPickupItem(hoeingRoot(betterGIRoot), request.Path) // 执行安全复制。
		if err != nil {                                                     // 检查复制结果。
			writeHoeingError(c, err) // 返回中文管理错误。
			return                   // 结束复制失败请求。
		} // 结束复制结果检查。
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": data}) // 返回复制后的模板列表。
	}) // 结束模板复制接口。
	group.DELETE("/pickupItems", func(c *gin.Context) { // 提供保留拾取模板删除接口。
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20) // 限制删除请求体大小。
		var request struct {                                                  // 定义模板删除请求。
			Path string `json:"path"` // 保存保留模板相对路径。
		} // 结束删除请求定义。
		if err := json.NewDecoder(c.Request.Body).Decode(&request); err != nil { // 解析模板删除 JSON。
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": "拾取模板删除参数格式错误"}) // 返回参数格式错误。
			return                                                                         // 结束无效删除请求。
		} // 结束删除请求解析。
		data, err := deletePickupItem(hoeingRoot(betterGIRoot), request.Path) // 执行安全删除。
		if err != nil {                                                       // 检查删除结果。
			writeHoeingError(c, err) // 返回中文管理错误。
			return                   // 结束删除失败请求。
		} // 结束删除结果检查。
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": data}) // 返回删除后的模板列表。
	}) // 结束模板删除接口。
	group.GET("/generator/options", func(c *gin.Context) { // 提供调试路线生成选项接口。
		data, err := generatorOptions(hoeingRoot(betterGIRoot)) // 读取配置组和手动参数默认值。
		if err != nil {                                         // 检查生成选项读取结果。
			writeHoeingError(c, err) // 返回中文管理错误。
			return                   // 结束读取失败请求。
		} // 结束读取结果检查。
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": data}) // 返回生成选项。
	}) // 结束生成选项接口。
	group.POST("/generator/generate", func(c *gin.Context) { // 提供 ABGI 原生调试路线生成接口。
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20) // 限制生成请求体大小。
		var request GeneratorRequest                                          // 创建生成请求容器。
		if err := c.ShouldBindJSON(&request); err != nil {                    // 解析生成请求 JSON。
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": "调试路线生成参数格式错误"}) // 返回参数格式错误。
			return                                                                         // 结束无效生成请求。
		} // 结束生成请求解析。
		data, err := generateDebugRoutes(hoeingRoot(betterGIRoot), request) // 执行原生路线选择和目录生成。
		if err != nil {                                                     // 检查生成结果。
			writeHoeingError(c, err) // 返回中文生成错误。
			return                   // 结束生成失败请求。
		} // 结束生成结果检查。
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": data}) // 返回生成统计。
	}) // 结束调试路线生成接口。
} // 结束路由注册。

func hoeingRoot(betterGIRoot func() string) string { // 安全读取 BetterGI 根目录回调。
	if betterGIRoot == nil { // 调用方没有提供根目录函数时返回空值。
		return "" // 让数据层返回统一根目录错误。
	} // 结束回调判空。
	return betterGIRoot() // 返回当前配置的 BetterGI 根目录。
} // 结束根目录读取。

func writeHoeingError(c *gin.Context, err error) { // 将数据层错误转换成前端可读的错误响应。
	status := http.StatusInternalServerError // 默认将文件读取故障视为服务端错误。
	var managementErr *HoeingManagementError // 接收管理接口的业务错误。
	if errors.As(err, &managementErr) {      // 优先使用管理错误指定的状态码。
		status = managementErr.Status // 返回参数、冲突或文件状态码。
	} else if errors.Is(err, ErrInvalidRoot) || errors.Is(err, ErrInvalidProfile) { // 识别客户端目录和账户参数错误。
		status = http.StatusBadRequest // 返回请求参数错误状态。
	} else if errors.Is(err, os.ErrNotExist) { // 识别目标脚本目录或文件不存在。
		status = http.StatusNotFound // 返回脚本未安装状态。
	} // 结束错误状态分类。
	c.JSON(status, gin.H{"status": "error", "msg": err.Error()}) // 返回中文错误消息。
} // 结束错误响应。
