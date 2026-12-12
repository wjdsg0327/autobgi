package menu // 提供首页重启接口与更新操作互斥。

import ( // 导入响应和重启依赖。
	"auto-bgi/autoLog"         // 记录助手准备失败原因。
	"auto-bgi/tools"           // 使用独立助手握手协议。
	"errors"                   // 识别维护操作被占用的错误。
	"github.com/gin-gonic/gin" // 定义 HTTP 请求处理。
	"github.com/google/uuid"   // 区分同版本重启前后的实例。
	"net/http"                 // 使用明确的 HTTP 状态码。
	"strings"                  // 清理当前版本字段。
) // 结束依赖声明。

var restartInstanceID = uuid.NewString() // 每次主程序启动生成新的实例标识。

// prepareABGIRestart 为网页和托盘准备同版本重启，助手就绪后由调用方安排退出。
func prepareABGIRestart() (func(), error) {
	// 与更新共用维护占用，避免在替换程序期间启动另一个实例。
	release, acquired := tools.TryBeginProgramMaintenance()
	if !acquired {
		return nil, tools.ErrProgramMaintenanceBusy
	}

	// 普通重启只检查当前版本，握手失败时释放占用以便重试。
	exit, err := tools.PrepareRestart(strings.TrimSpace(CurrentVersion), tools.RestartHealthURL(), false)
	if err != nil {
		release()
		return nil, err
	}
	return exit, nil
}

// RestartABgi 在助手就绪且响应完成之后退出，避免 GET 断线重放造成循环重启。
func RestartABgi(c *gin.Context) { // 处理首页的 POST 重启请求。
	var request struct { // 可选携带请求所针对的旧实例。
		InstanceID string `json:"instanceId"` // 阻止重放请求重启新实例。
	} // 结束请求结构。
	if err := c.ShouldBindJSON(&request); err != nil { // 拒绝无法解析的请求。
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "msg": "重启请求格式错误"}) // 返回明确错误。
		return                                                                    // 保留当前服务。
	} // 结束请求校验。
	if request.InstanceID == "" || request.InstanceID != restartInstanceID { // 过期页面或重放请求不能关闭新服务。
		c.JSON(http.StatusConflict, gin.H{"success": false, "msg": "服务实例已变化，请刷新页面后重试"}) // 引导获取当前实例。
		return                                                                          // 不创建助手。
	} // 结束实例校验。
	// 网页与托盘使用相同的并发保护和助手握手流程。
	exit, err := prepareABGIRestart()
	if errors.Is(err, tools.ErrProgramMaintenanceBusy) {
		c.JSON(http.StatusConflict, gin.H{"success": false, "msg": err.Error()})
		return
	}
	if err != nil { // 握手失败时继续运行当前主程序。
		autoLog.Sugar.Errorf("准备 ABGI 重启失败: %v", err)                                                                  // 记录诊断信息。
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "restartScheduled": false, "msg": err.Error()}) // 不能误报重启中。
		return                                                                                                         // 不触发退出。
	} // 结束准备错误处理。
	c.Header("Cache-Control", "no-store")                                                                                                                                                       // 禁止缓存重启结果。
	c.JSON(http.StatusAccepted, gin.H{"success": true, "restartScheduled": true, "instanceId": restartInstanceID, "targetVersion": strings.TrimSpace(CurrentVersion), "msg": "重启已安排，正在等待服务恢复"}) // 助手就绪后才响应成功。
	c.Writer.Flush()                                                                                                                                                                            // 明确发送响应，避免断线造成重放。
	exit()                                                                                                                                                                                      // 响应完成后安排清理与退出，任务锁保持到进程退出。
} // 结束重启接口。

// RejectLegacyRestart 禁止旧缓存页面的 GET 请求再次触发进程退出。
func RejectLegacyRestart(c *gin.Context) { // 返回可诊断的升级提示。
	c.Header("Allow", "POST")                                                                 // 声明正确的请求方式。
	c.JSON(http.StatusMethodNotAllowed, gin.H{"success": false, "msg": "重启接口已更新，请强制刷新页面后重试"}) // 引导加载新页面。
} // 结束旧接口保护。
