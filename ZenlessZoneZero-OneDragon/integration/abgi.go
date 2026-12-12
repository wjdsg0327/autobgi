package integration // 将独立绝区零服务接入现有 ABGI 基础能力。

import ( // 只在适配层引用现有业务包以保持核心服务可独立测试。
	"auto-bgi/AbgiBot"                       // 注册共用机器人指令的 ZZZ 启动入口。
	"auto-bgi/Notice"                        // 复用已配置通知渠道。
	"auto-bgi/TaskCron"                      // 复用现有定时任务注册和恢复。
	zzz "auto-bgi/ZenlessZoneZero-OneDragon" // 引入独立的绝区零服务。
	"auto-bgi/autoLog"                       // 记录模块初始化和调度错误。
	"auto-bgi/config"                        // 读取现有通知类型。
	"auto-bgi/models"                        // 复用已有数据库及配置模型。
	"errors"                                 // 区分缺少配置与数据库故障。
	"fmt"                                    // 包装模块初始化失败原因。
	"github.com/gin-gonic/gin"               // 接入已有鉴权路由组。
	"gorm.io/gorm"                           // 使用现有 ORM 事务能力。
) // 结束适配层依赖。

type databaseStore struct{} // 定义现有配置表的存储适配器。

func (databaseStore) Load(key string) (string, error) { // 从现有数据库读取独立配置键。
	value, err := models.GetAutoBgiValue(key)   // 保留真实数据库错误。
	if errors.Is(err, gorm.ErrRecordNotFound) { // 检查当前条件并执行对应的处理分支。
		return "", nil // 返回当前操作的结果或错误。
	} // 首次使用时返回空配置。
	return value, err // 将数据或故障返回核心服务。
} // 结束存储读取适配。

func (databaseStore) Save(key, value string) error { // 在事务中保存独立模块状态。
	return models.DB.Transaction(func(tx *gorm.DB) error { // 保证单次快照更新完整提交。
		var record models.AutoBgiConfig                               // 使用已有通用配置表，无需新增数据库模型。
		err := tx.Where("auto_bgi_key = ?", key).First(&record).Error // 查询独立配置项。
		if errors.Is(err, gorm.ErrRecordNotFound) {                   // 检查当前条件并执行对应的处理分支。
			return tx.Create(&models.AutoBgiConfig{AutoBgiKey: key, AutoBgiValue: value}).Error // 返回当前操作的结果或错误。
		} // 首次保存时创建配置键。
		if err != nil { // 检查当前条件并执行对应的处理分支。
			return err // 返回当前操作的结果或错误。
		} // 数据库故障时不尝试插入重复配置。
		return tx.Model(&record).Update("auto_bgi_value", value).Error // 按已有主键保存快照。
	}) // 结束原子保存事务。
} // 结束存储保存适配。

var service *zzz.Service      // 保存本进程唯一的绝区零模块服务。
var initializationError error // 保留初始化失败原因供接口展示。

func Initialize() { // 在现有定时任务恢复之前初始化并注册模块。
	AbgiBot.RegisterZZZOneDragonStarter(func() (string, error) { // 让共用机器人指令使用本模块唯一服务。
		if service == nil { // 在模块创建失败或尚未初始化时拒绝启动。
			if initializationError != nil { // 保留真实初始化故障供机器人回复。
				return "", fmt.Errorf("ZZZ 一条龙模块初始化失败：%w", initializationError) // 返回具体初始化错误。
			} // 结束初始化故障判断。
			return "", errors.New("ZZZ 一条龙模块尚未初始化") // 返回明确的服务未就绪原因。
		} // 结束服务可用性判断。
		record, err := service.Start(nil, "bot") // 沿用已保存的默认账号和关闭游戏选项。
		if err != nil {                          // 将服务原始失败原因交给机器人处理。
			return "", err // 保留即时回复和延时通知中的错误原因。
		} // 结束启动故障判断。
		return record.ID, nil // 返回本次受管运行编号。
	}) // 完成机器人启动回调注册。
	TaskCron.Task["ZZZ一条龙"] = func(data string) { // 即使未配置路径也必须先注册任务类型。
		if service == nil { // 检查当前条件并执行对应的处理分支。
			autoLog.Sugar.Errorf("ZZZ 一条龙模块不可用：%v", initializationError) // 完成当前步骤的数据处理。
			return                                                       // 完成当前步骤的数据处理。
		} // 初始化失败时保留计划而不启动程序。
		if err := service.RunScheduled(data); err != nil { // 检查当前条件并执行对应的处理分支。
			autoLog.Sugar.Errorf("ZZZ 定时启动未执行：%v", err) // 完成当前步骤的数据处理。
		} // 由独立服务记录跳过原因和通知。
	} // 结束定时任务函数注册。
	TaskCron.TaskCronParamMetas["ZZZ一条龙"] = TaskCron.TaskCronParamMeta{ParamRequired: false, ParamPlaceholder: "留空使用 ZZZ 模块默认设置", ParamFormat: "账号实例和结束后关闭游戏选项", ParamExample: `{"instanceIds":[1,2],"closeGame":false}`, ParamTip: "空参数沿用模块默认设置；自定义时选择账号，留空账号沿用官方配置。"} // 提供现有任务页面可读取的中文说明。
	service, initializationError = zzz.NewService(databaseStore{}, func(text string) {                                                                                                                                                                                  // 注入数据库和已有通知渠道。
		if config.Cfg.Notice.Type != "" { // 检查当前条件并执行对应的处理分支。
			Notice.SentText(text, config.Cfg.Notice.Type) // 完成当前步骤的数据处理。
		} // 未配置渠道时不触发无效发送。
	}) // 完成独立服务创建。
	if initializationError != nil { // 检查当前条件并执行对应的处理分支。
		autoLog.Sugar.Errorf("初始化 ZZZ 一条龙模块失败：%v", initializationError) // 完成当前步骤的数据处理。
		return                                                          // 完成当前步骤的数据处理。
	} // 模块故障不阻止原有 ABGI 启动。
	service.Recover() // 恢复已有监控，不自动启动新的一条龙任务。
} // 结束模块初始化与任务注册。

func RegisterRoutes(parent *gin.RouterGroup) { // 在已鉴权路由组下接入模块接口。
	if service != nil { // 检查当前条件并执行对应的处理分支。
		service.RegisterRoutes(parent) // 完成当前步骤的数据处理。
		return                         // 完成当前步骤的数据处理。
	} // 正常初始化时注册完整接口。
	parent.Any("/zzz-one-dragon/*path", func(c *gin.Context) { c.JSON(503, gin.H{"error": "ZZZ 模块初始化失败，请查看 ABGI 日志"}) }) // 初始化异常时返回明确不可用状态。
} // 结束鉴权路由接线。

func Close() { // 在 ABGI 退出时释放本模块监控。
	if service != nil { // 检查当前条件并执行对应的处理分支。
		service.Close() // 完成当前步骤的数据处理。
	} // 幂等保存最后一次可恢复状态。
} // 结束模块退出接线。
