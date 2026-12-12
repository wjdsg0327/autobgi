package ScriptManagement // 提供脚本记录和脚本进程启动能力。

import ( // 引入脚本管理所需的标准库和项目依赖。
	"auto-bgi/Notice"  // 使用统一通知入口发送队列进度消息。
	"auto-bgi/autoLog" // 使用项目统一日志记录脚本退出结果。
	"auto-bgi/config"  // 读取当前通知类型配置。
	"auto-bgi/models"  // 使用项目统一数据库保存脚本记录。
	"errors"           // 区分参数、冲突和不存在错误。
	"fmt"              // 构造可读的错误信息。
	"gorm.io/gorm"     // 使用 GORM 的标准未找到错误。
	"os"               // 检查脚本文件是否存在。
	"os/exec"          // 创建脚本进程。
	"path/filepath"    // 规范化脚本路径并设置工作目录。
	"strconv"          // 解析允许的进程退出码。
	"strings"          // 清理昵称和路径输入。
	"sync"             // 保护工坊队列状态。
	"sync/atomic"      // 生成并发安全的队列编号。
	"time"             // 记录工坊队列的开始和结束时间。
	"unicode"          // 拒绝昵称中的控制字符。
)

var ( // 定义脚本管理服务使用的业务错误。
	ErrInvalidScript  = errors.New("脚本参数无效")            // 表示昵称或路径校验失败。
	ErrScriptNotFound = errors.New("脚本不存在")             // 表示数据库中找不到脚本记录。
	ErrScriptConflict = errors.New("脚本昵称已存在")           // 表示昵称已经被其他记录使用。
	ErrQueueNotFound  = errors.New("工坊队列不存在")           // 表示数据库或运行时找不到队列记录。
	ErrQueueConflict  = errors.New("工坊队列名称已存在")         // 表示队列名称已经被其他记录使用。
	ErrQueueAborted   = errors.New("工坊队列已中止")           // 表示队列被用户主动中止。
	ErrQueueBusy      = errors.New("已有工坊队列正在运行")        // 表示同一时刻只能运行一条工坊队列。
	ErrScriptRunning  = errors.New("同路径程序已经运行，请先关闭后重试") // 表示 BetterGI 已由本服务或系统其他入口启动。
) // 结束业务错误定义。

type EntryRequest struct { // 定义创建和更新脚本的请求结构。
	ID               uint   `json:"id"`               // 保存更新时使用的脚本编号。
	Nickname         string `json:"nickname"`         // 保存机器人使用的昵称。
	Path             string `json:"path"`             // 保存脚本文件的绝对路径。
	Arguments        string `json:"arguments"`        // 保存启动时使用的命令行参数文本。
	SuccessExitCodes string `json:"successExitCodes"` // 保存额外允许的非零退出码。
	QueueMode        string `json:"queueMode"`        // 保存队列等待退出或启动后继续的方式。
} // 结束请求结构定义。

type QueueRequest struct { // 定义工坊队列新增和更新请求结构。
	ID           uint   `json:"id"`           // 保存更新或删除时使用的队列编号。
	Name         string `json:"name"`         // 保存队列名称。
	ScriptIDs    []uint `json:"scriptIds"`    // 保存按顺序排列的脚本编号。
	DelaySeconds int    `json:"delaySeconds"` // 保存相邻脚本之间等待的秒数。
} // 结束工坊队列请求结构定义。

type QueueRecord struct { // 定义展开脚本明细后的队列返回结构。
	ID           uint                 `json:"id"`           // 保存队列编号。
	Name         string               `json:"name"`         // 保存队列名称。
	Scripts      []models.ScriptEntry `json:"scripts"`      // 保存按执行顺序排列的脚本记录。
	DelaySeconds int                  `json:"delaySeconds"` // 保存相邻脚本之间等待的秒数。
	CreatedAt    time.Time            `json:"createdAt"`    // 保存队列创建时间。
	UpdatedAt    time.Time            `json:"updatedAt"`    // 保存队列更新时间。
} // 结束工坊队列返回结构定义。

type QueueStatus struct { // 描述一个工坊队列的实时执行状态。
	ID                    string     `json:"id"`                    // 保存本次运行任务编号。
	Name                  string     `json:"name"`                  // 保存持久化队列名称。
	Status                string     `json:"status"`                // 保存队列状态：queued、running、completed、failed 或 aborted。
	Total                 int        `json:"total"`                 // 保存队列中的脚本总数。
	CurrentIndex          int        `json:"currentIndex"`          // 保存当前脚本在队列中的顺序索引。
	CurrentID             uint       `json:"currentId"`             // 保存当前运行脚本编号。
	CurrentNickname       string     `json:"currentNickname"`       // 保存当前运行脚本昵称。
	LastCompletedNickname string     `json:"lastCompletedNickname"` // 保存最近完成脚本昵称，便于队列结束后仍可展示。
	Completed             int        `json:"completed"`             // 保存已经完成的脚本数量。
	DelaySeconds          int        `json:"delaySeconds"`          // 保存本次运行使用的相邻脚本间隔秒数。
	NextStartAt           *time.Time `json:"nextStartAt,omitempty"` // 等待间隔时保存下一脚本最早启动时间。
	Error                 string     `json:"error"`                 // 保存失败或中止时的错误信息。
	StartedAt             time.Time  `json:"startedAt"`             // 保存队列开始运行时间。
	FinishedAt            *time.Time `json:"finishedAt,omitempty"`  // 保存队列结束时间。
} // 结束队列状态定义。

var ( // 定义工坊队列运行时状态。
	queueMutex    sync.RWMutex                     // 保护队列状态读写。
	queueStatuses = make(map[string]*QueueStatus)  // 保存最近创建的工坊队列运行状态。
	queueCancels  = make(map[string]chan struct{}) // 保存运行任务的中止信号。
	queueSequence uint64                           // 生成唯一运行任务编号。
) // 结束队列运行时状态定义。

var ( // 保护本服务启动的 BetterGI 实例及其提权交接身份。
	managedProcessMutex sync.Mutex                  // 串行化同一路径 BetterGI 的启动和等待。
	managedProcesses    = make(map[string]struct{}) // 记录仍在本服务管理中的完整程序路径。
) // 结束 BetterGI 运行时状态定义。

func List() ([]models.ScriptEntry, error) { // 按昵称返回全部脚本记录。
	if models.DB == nil { // 数据库未初始化时拒绝继续查询。
		return nil, errors.New("脚本数据库尚未初始化") // 返回明确的初始化错误。
	} // 结束数据库状态检查。
	items := make([]models.ScriptEntry, 0)                                                     // 使用空切片保证 JSON 返回数组。
	if err := models.DB.Order("nickname asc").Order("id asc").Find(&items).Error; err != nil { // 执行排序查询。
		return nil, fmt.Errorf("查询脚本失败: %w", err) // 包装底层数据库错误。
	} // 结束查询结果检查。
	return items, nil // 返回脚本列表。
} // 结束脚本列表方法。

func Get(id uint) (models.ScriptEntry, error) { // 按编号读取脚本记录。
	if id == 0 { // 零编号不是有效的数据库主键。
		return models.ScriptEntry{}, fmt.Errorf("%w: 脚本编号无效", ErrInvalidScript) // 返回参数错误。
	} // 结束编号校验。
	if models.DB == nil { // 数据库未初始化时拒绝读取。
		return models.ScriptEntry{}, errors.New("脚本数据库尚未初始化") // 返回明确的初始化错误。
	} // 结束数据库状态检查。
	var item models.ScriptEntry                              // 创建脚本记录接收对象。
	if err := models.DB.First(&item, id).Error; err != nil { // 按主键读取记录。
		if errors.Is(err, gormErrRecordNotFound()) { // 将 GORM 未找到错误转换为业务错误。
			return models.ScriptEntry{}, ErrScriptNotFound // 返回统一的不存在错误。
		} // 结束未找到错误处理。
		return models.ScriptEntry{}, fmt.Errorf("读取脚本失败: %w", err) // 返回其他数据库错误。
	} // 结束读取结果检查。
	return item, nil // 返回脚本记录。
} // 结束脚本详情方法。

func GetByNickname(nickname string) (models.ScriptEntry, error) { // 按机器人昵称读取脚本记录。
	nickname = strings.TrimSpace(nickname) // 清理用户输入首尾空白。
	if nickname == "" {                    // 空昵称不能定位脚本。
		return models.ScriptEntry{}, fmt.Errorf("%w: 脚本昵称不能为空", ErrInvalidScript) // 返回参数错误。
	} // 结束昵称校验。
	if models.DB == nil { // 数据库未初始化时拒绝读取。
		return models.ScriptEntry{}, errors.New("脚本数据库尚未初始化") // 返回明确的初始化错误。
	} // 结束数据库状态检查。
	var item models.ScriptEntry                                                          // 创建脚本记录接收对象。
	if err := models.DB.Where("nickname = ?", nickname).First(&item).Error; err != nil { // 按唯一昵称读取记录。
		if errors.Is(err, gormErrRecordNotFound()) { // 将 GORM 未找到错误转换为业务错误。
			return models.ScriptEntry{}, ErrScriptNotFound // 返回统一的不存在错误。
		} // 结束未找到错误处理。
		return models.ScriptEntry{}, fmt.Errorf("读取脚本失败: %w", err) // 返回其他数据库错误。
	} // 结束读取结果检查。
	return item, nil // 返回脚本记录。
} // 结束昵称读取方法。

func Create(request EntryRequest) (models.ScriptEntry, error) { // 校验并创建脚本记录。
	nickname, path, arguments, err := normalizeEntry(request.Nickname, request.Path, request.Arguments) // 统一校验昵称、路径和启动参数。
	if err != nil {                                                                                     // 校验失败时不写入数据库。
		return models.ScriptEntry{}, err // 返回具体校验错误。
	} // 结束输入校验。
	successExitCodes, err := normalizeSuccessExitCodes(request.SuccessExitCodes) // 规范化额外允许的退出码。
	if err != nil {                                                              // 退出码配置有误时不写入数据库。
		return models.ScriptEntry{}, err // 返回具体退出码错误。
	} // 结束退出码校验。
	queueMode, err := normalizeQueueMode(request.QueueMode) // 规范化脚本在队列中的完成条件。
	if err != nil {                                         // 队列方式有误时不写入数据库。
		return models.ScriptEntry{}, err // 返回具体队列方式错误。
	} // 结束队列方式校验。
	if models.DB == nil { // 数据库未初始化时拒绝创建。
		return models.ScriptEntry{}, errors.New("脚本数据库尚未初始化") // 返回明确的初始化错误。
	} // 结束数据库状态检查。
	var existing models.ScriptEntry                                                          // 创建昵称冲突查询对象。
	if err := models.DB.Where("nickname = ?", nickname).First(&existing).Error; err == nil { // 检查昵称是否已存在。
		return models.ScriptEntry{}, ErrScriptConflict // 返回冲突错误。
	} else if !errors.Is(err, gormErrRecordNotFound()) { // 其他查询错误不能被忽略。
		return models.ScriptEntry{}, fmt.Errorf("检查脚本昵称失败: %w", err) // 返回数据库错误。
	} // 结束昵称冲突检查。
	item := models.ScriptEntry{Nickname: nickname, Path: path, Arguments: arguments, SuccessExitCodes: successExitCodes, QueueMode: queueMode} // 创建待保存的脚本记录。
	if err := models.DB.Create(&item).Error; err != nil {                                                                                      // 持久化脚本记录。
		if isUniqueError(err) { // 兼容并发创建时的唯一索引冲突。
			return models.ScriptEntry{}, ErrScriptConflict // 返回统一冲突错误。
		} // 结束唯一索引错误处理。
		return models.ScriptEntry{}, fmt.Errorf("创建脚本失败: %w", err) // 返回其他数据库错误。
	} // 结束创建结果检查。
	return item, nil // 返回新建脚本记录。
} // 结束脚本创建方法。

func Update(request EntryRequest) (models.ScriptEntry, error) { // 校验并更新脚本记录。
	if request.ID == 0 { // 更新必须提供有效主键。
		return models.ScriptEntry{}, fmt.Errorf("%w: 脚本编号不能为空", ErrInvalidScript) // 返回参数错误。
	} // 结束主键校验。
	nickname, path, arguments, err := normalizeEntry(request.Nickname, request.Path, request.Arguments) // 统一校验更新字段。
	if err != nil {                                                                                     // 校验失败时不修改数据库。
		return models.ScriptEntry{}, err // 返回具体校验错误。
	} // 结束输入校验。
	successExitCodes, err := normalizeSuccessExitCodes(request.SuccessExitCodes) // 规范化额外允许的退出码。
	if err != nil {                                                              // 退出码配置有误时不修改数据库。
		return models.ScriptEntry{}, err // 返回具体退出码错误。
	} // 结束退出码校验。
	queueMode, err := normalizeQueueMode(request.QueueMode) // 规范化脚本在队列中的完成条件。
	if err != nil {                                         // 队列方式有误时不修改数据库。
		return models.ScriptEntry{}, err // 返回具体队列方式错误。
	} // 结束队列方式校验。
	if models.DB == nil { // 数据库未初始化时拒绝更新。
		return models.ScriptEntry{}, errors.New("脚本数据库尚未初始化") // 返回明确的初始化错误。
	} // 结束数据库状态检查。
	var item models.ScriptEntry                                      // 创建待更新记录对象。
	if err := models.DB.First(&item, request.ID).Error; err != nil { // 按主键读取原记录。
		if errors.Is(err, gormErrRecordNotFound()) { // 将未找到转换为业务错误。
			return models.ScriptEntry{}, ErrScriptNotFound // 返回统一的不存在错误。
		} // 结束未找到错误处理。
		return models.ScriptEntry{}, fmt.Errorf("读取脚本失败: %w", err) // 返回其他数据库错误。
	} // 结束原记录读取。
	var existing models.ScriptEntry                                                                                  // 创建昵称冲突查询对象。
	if err := models.DB.Where("nickname = ? AND id <> ?", nickname, request.ID).First(&existing).Error; err == nil { // 检查其他记录是否占用昵称。
		return models.ScriptEntry{}, ErrScriptConflict // 返回冲突错误。
	} else if !errors.Is(err, gormErrRecordNotFound()) { // 其他查询错误不能被忽略。
		return models.ScriptEntry{}, fmt.Errorf("检查脚本昵称失败: %w", err) // 返回数据库错误。
	} // 结束昵称冲突检查。
	item.Nickname = nickname                            // 写入新的脚本昵称。
	item.Path = path                                    // 写入新的脚本路径。
	item.Arguments = arguments                          // 写入新的启动参数。
	item.SuccessExitCodes = successExitCodes            // 写入额外允许的退出码。
	item.QueueMode = queueMode                          // 写入队列执行方式。
	if err := models.DB.Save(&item).Error; err != nil { // 持久化更新后的记录。
		if isUniqueError(err) { // 兼容并发更新时的唯一索引冲突。
			return models.ScriptEntry{}, ErrScriptConflict // 返回统一冲突错误。
		} // 结束唯一索引错误处理。
		return models.ScriptEntry{}, fmt.Errorf("更新脚本失败: %w", err) // 返回其他数据库错误。
	} // 结束更新结果检查。
	return item, nil // 返回更新后的脚本记录。
} // 结束脚本更新方法。

func Delete(id uint) error { // 删除指定脚本记录。
	if id == 0 { // 零编号不是有效的数据库主键。
		return fmt.Errorf("%w: 脚本编号无效", ErrInvalidScript) // 返回参数错误。
	} // 结束编号校验。
	if models.DB == nil { // 数据库未初始化时拒绝删除。
		return errors.New("脚本数据库尚未初始化") // 返回明确的初始化错误。
	} // 结束数据库状态检查。
	result := models.DB.Transaction(func(tx *gorm.DB) error { // 使用事务同步删除队列引用和脚本记录。
		if err := tx.Where("script_id = ?", id).Delete(&models.ScriptQueueItem{}).Error; err != nil { // 清理已删除脚本的队列项。
			return fmt.Errorf("删除工坊队列引用失败: %w", err) // 返回队列引用删除错误。
		} // 结束队列引用清理。
		deleted := tx.Delete(&models.ScriptEntry{}, id) // 执行主键删除。
		if deleted.Error != nil {                       // 检查脚本删除错误。
			return fmt.Errorf("删除脚本失败: %w", deleted.Error) // 返回底层数据库错误。
		} // 结束脚本删除错误检查。
		if deleted.RowsAffected == 0 { // 没有删除任何记录表示脚本不存在。
			return ErrScriptNotFound // 返回统一的不存在错误。
		} // 结束影响行数检查。
		return nil // 返回事务成功。
	}) // 结束脚本和队列引用删除事务。
	return result // 返回事务处理结果。
} // 结束脚本删除方法。

func ListQueues() ([]QueueRecord, error) { // 查询全部持久化工坊队列。
	if models.DB == nil { // 数据库未初始化时拒绝查询。
		return nil, errors.New("脚本数据库尚未初始化") // 返回明确的初始化错误。
	} // 结束数据库状态检查。
	var queues []models.ScriptQueue                                                         // 创建队列接收切片。
	if err := models.DB.Order("name asc").Order("id asc").Find(&queues).Error; err != nil { // 按名称读取全部队列。
		return nil, fmt.Errorf("查询工坊队列失败: %w", err) // 返回数据库错误。
	} // 结束队列查询。
	result := make([]QueueRecord, 0, len(queues)) // 使用空切片保证 JSON 返回数组。
	for _, queue := range queues {                // 依次展开队列中的脚本明细。
		record, err := loadQueueRecord(queue) // 读取当前队列及其顺序脚本。
		if err != nil {                       // 队列项损坏时返回明确错误。
			return nil, err // 中止列表返回，避免展示错误顺序。
		} // 结束队列展开检查。
		result = append(result, record) // 加入展开后的队列记录。
	} // 结束队列展开遍历。
	return result, nil // 返回队列列表。
} // 结束队列列表方法。

func GetQueue(id uint) (QueueRecord, error) { // 按编号读取持久化工坊队列。
	if id == 0 { // 零编号不是有效的队列主键。
		return QueueRecord{}, fmt.Errorf("%w: 队列编号无效", ErrInvalidScript) // 返回参数错误。
	} // 结束编号校验。
	if models.DB == nil { // 数据库未初始化时拒绝查询。
		return QueueRecord{}, errors.New("脚本数据库尚未初始化") // 返回明确的初始化错误。
	} // 结束数据库状态检查。
	var queue models.ScriptQueue                              // 创建队列接收对象。
	if err := models.DB.First(&queue, id).Error; err != nil { // 按主键查询队列。
		if errors.Is(err, gormErrRecordNotFound()) { // 转换 GORM 未找到错误。
			return QueueRecord{}, ErrQueueNotFound // 返回统一队列不存在错误。
		} // 结束未找到处理。
		return QueueRecord{}, fmt.Errorf("读取工坊队列失败: %w", err) // 返回其他数据库错误。
	} // 结束队列查询。
	return loadQueueRecord(queue) // 返回展开后的队列记录。
} // 结束队列详情方法。

func GetQueueByName(name string) (QueueRecord, error) { // 按名称读取持久化工坊队列。
	name = strings.TrimSpace(name) // 清理队列名称首尾空白。
	if name == "" {                // 空名称不能定位队列。
		return QueueRecord{}, fmt.Errorf("%w: 队列名称不能为空", ErrInvalidScript) // 返回参数错误。
	} // 结束名称校验。
	if models.DB == nil { // 数据库未初始化时拒绝查询。
		return QueueRecord{}, errors.New("脚本数据库尚未初始化") // 返回明确的初始化错误。
	} // 结束数据库状态检查。
	var queue models.ScriptQueue                                                  // 创建队列接收对象。
	if err := models.DB.Where("name = ?", name).First(&queue).Error; err != nil { // 按唯一名称查询队列。
		if errors.Is(err, gormErrRecordNotFound()) { // 转换 GORM 未找到错误。
			return QueueRecord{}, ErrQueueNotFound // 返回统一队列不存在错误。
		} // 结束未找到处理。
		return QueueRecord{}, fmt.Errorf("读取工坊队列失败: %w", err) // 返回其他数据库错误。
	} // 结束队列查询。
	return loadQueueRecord(queue) // 返回展开后的队列记录。
} // 结束队列名称查询方法。

func CreateQueue(request QueueRequest) (QueueRecord, error) { // 创建持久化工坊队列。
	if err := validateQueueDelaySeconds(request.DelaySeconds); err != nil { // 保存前检查脚本间隔范围。
		return QueueRecord{}, err // 返回秒数配置错误。
	} // 结束间隔校验。
	name, items, err := normalizeQueueRequest(request.Name, request.ScriptIDs) // 校验名称和脚本顺序。
	if err != nil {                                                            // 校验失败时不创建队列。
		return QueueRecord{}, err // 返回具体校验错误。
	} // 结束请求校验。
	if models.DB == nil { // 数据库未初始化时拒绝创建。
		return QueueRecord{}, errors.New("脚本数据库尚未初始化") // 返回明确的初始化错误。
	} // 结束数据库状态检查。
	var existing models.ScriptQueue                                                  // 创建名称冲突查询对象。
	if err := models.DB.Where("name = ?", name).First(&existing).Error; err == nil { // 检查队列名称是否已存在。
		return QueueRecord{}, ErrQueueConflict // 返回名称冲突错误。
	} else if !errors.Is(err, gormErrRecordNotFound()) { // 其他查询错误不能忽略。
		return QueueRecord{}, fmt.Errorf("检查工坊队列名称失败: %w", err) // 返回数据库错误。
	} // 结束名称冲突检查。
	var queue models.ScriptQueue                              // 创建待保存队列对象。
	result := models.DB.Transaction(func(tx *gorm.DB) error { // 使用事务确保队列和顺序项同时落库。
		queue = models.ScriptQueue{Name: name, DelaySeconds: request.DelaySeconds} // 写入规范化队列名称和间隔。
		if err := tx.Create(&queue).Error; err != nil {                            // 保存队列主体。
			if isUniqueError(err) { // 兼容并发创建时的唯一索引冲突。
				return ErrQueueConflict // 返回统一名称冲突错误。
			} // 结束唯一索引处理。
			return fmt.Errorf("创建工坊队列失败: %w", err) // 返回其他创建错误。
		} // 结束队列主体保存。
		return createQueueItems(tx, queue.ID, items) // 保存脚本顺序项。
	}) // 结束队列创建事务。
	if result != nil { // 创建事务失败时不返回不完整记录。
		return QueueRecord{}, result // 返回事务错误。
	} // 结束事务检查。
	return loadQueueRecord(queue) // 返回新建并展开的队列。
} // 结束队列创建方法。

func UpdateQueue(request QueueRequest) (QueueRecord, error) { // 更新持久化工坊队列名称和脚本顺序。
	if request.ID == 0 { // 更新必须提供有效队列编号。
		return QueueRecord{}, fmt.Errorf("%w: 队列编号不能为空", ErrInvalidScript) // 返回参数错误。
	} // 结束队列编号校验。
	if err := validateQueueDelaySeconds(request.DelaySeconds); err != nil { // 更新前检查脚本间隔范围。
		return QueueRecord{}, err // 返回秒数配置错误。
	} // 结束间隔校验。
	name, items, err := normalizeQueueRequest(request.Name, request.ScriptIDs) // 校验更新内容。
	if err != nil {                                                            // 校验失败时不更新队列。
		return QueueRecord{}, err // 返回具体校验错误。
	} // 结束请求校验。
	if models.DB == nil { // 数据库未初始化时拒绝更新。
		return QueueRecord{}, errors.New("脚本数据库尚未初始化") // 返回明确的初始化错误。
	} // 结束数据库状态检查。
	var queue models.ScriptQueue                                      // 创建待更新队列对象。
	if err := models.DB.First(&queue, request.ID).Error; err != nil { // 确认队列存在。
		if errors.Is(err, gormErrRecordNotFound()) { // 转换未找到错误。
			return QueueRecord{}, ErrQueueNotFound // 返回统一不存在错误。
		} // 结束未找到处理。
		return QueueRecord{}, fmt.Errorf("读取工坊队列失败: %w", err) // 返回数据库错误。
	} // 结束队列存在性检查。
	var existing models.ScriptQueue                                                                          // 创建名称冲突查询对象。
	if err := models.DB.Where("name = ? AND id <> ?", name, request.ID).First(&existing).Error; err == nil { // 检查其他队列是否占用名称。
		return QueueRecord{}, ErrQueueConflict // 返回名称冲突错误。
	} else if !errors.Is(err, gormErrRecordNotFound()) { // 其他查询错误不能忽略。
		return QueueRecord{}, fmt.Errorf("检查工坊队列名称失败: %w", err) // 返回数据库错误。
	} // 结束名称冲突检查。
	result := models.DB.Transaction(func(tx *gorm.DB) error { // 使用事务更新队列主体和顺序项。
		if err := tx.Model(&queue).Updates(map[string]interface{}{"name": name, "delay_seconds": request.DelaySeconds}).Error; err != nil { // 同时更新名称和允许为零的间隔。
			return fmt.Errorf("更新工坊队列失败: %w", err) // 返回队列主体更新错误。
		} // 结束队列主体更新。
		if err := tx.Where("queue_id = ?", queue.ID).Delete(&models.ScriptQueueItem{}).Error; err != nil { // 删除旧顺序项。
			return fmt.Errorf("清理工坊队列项失败: %w", err) // 返回旧项清理错误。
		} // 结束旧顺序项清理。
		return createQueueItems(tx, queue.ID, items) // 写入新顺序项。
	}) // 结束队列更新事务。
	if result != nil { // 更新事务失败时返回错误。
		return QueueRecord{}, result // 返回事务错误。
	} // 结束事务检查。
	queue.Name = name                         // 将内存对象同步为新名称。
	queue.DelaySeconds = request.DelaySeconds // 将内存对象同步为新间隔。
	return loadQueueRecord(queue)             // 返回更新后的队列。
} // 结束队列更新方法。

func DeleteQueue(id uint) error { // 删除持久化工坊队列。
	if id == 0 { // 零编号不是有效队列编号。
		return fmt.Errorf("%w: 队列编号无效", ErrInvalidScript) // 返回参数错误。
	} // 结束编号校验。
	if models.DB == nil { // 数据库未初始化时拒绝删除。
		return errors.New("脚本数据库尚未初始化") // 返回明确的初始化错误。
	} // 结束数据库状态检查。
	result := models.DB.Transaction(func(tx *gorm.DB) error { // 使用事务删除队列主体及其顺序项。
		if err := tx.Where("queue_id = ?", id).Delete(&models.ScriptQueueItem{}).Error; err != nil { // 先删除队列项。
			return fmt.Errorf("删除工坊队列项失败: %w", err) // 返回队列项删除错误。
		} // 结束队列项删除。
		deleted := tx.Delete(&models.ScriptQueue{}, id) // 删除队列主体。
		if deleted.Error != nil {                       // 检查队列删除错误。
			return fmt.Errorf("删除工坊队列失败: %w", deleted.Error) // 返回底层数据库错误。
		} // 结束队列删除错误检查。
		if deleted.RowsAffected == 0 { // 没有删除记录表示队列不存在。
			return ErrQueueNotFound // 返回统一不存在错误。
		} // 结束影响行数检查。
		return nil // 返回事务成功。
	}) // 结束队列删除事务。
	return result // 返回事务结果。
} // 结束队列删除方法。

func loadQueueRecord(queue models.ScriptQueue) (QueueRecord, error) { // 展开队列中的脚本明细。
	var rows []models.ScriptQueueItem                                                                                         // 创建顺序项接收切片。
	if err := models.DB.Where("queue_id = ?", queue.ID).Order("position asc").Order("id asc").Find(&rows).Error; err != nil { // 按顺序读取队列项。
		return QueueRecord{}, fmt.Errorf("查询工坊队列项失败: %w", err) // 返回队列项查询错误。
	} // 结束队列项查询。
	scripts := make([]models.ScriptEntry, 0, len(rows)) // 使用空切片保证脚本数组稳定返回。
	for _, row := range rows {                          // 依次读取每个脚本记录。
		item, err := Get(row.ScriptID) // 读取脚本当前名称和路径。
		if err != nil {                // 队列引用失效时返回错误。
			return QueueRecord{}, fmt.Errorf("队列[%s]引用脚本失败: %w", queue.Name, err) // 返回可读的引用错误。
		} // 结束脚本读取检查。
		scripts = append(scripts, item) // 按队列位置加入脚本。
	} // 结束脚本展开遍历。
	return QueueRecord{ID: queue.ID, Name: queue.Name, Scripts: scripts, DelaySeconds: queue.DelaySeconds, CreatedAt: queue.CreatedAt, UpdatedAt: queue.UpdatedAt}, nil // 返回队列展开结果。
} // 结束队列展开方法。

func normalizeQueueRequest(name string, ids []uint) (string, []models.ScriptEntry, error) { // 校验队列名称和脚本顺序。
	name = strings.TrimSpace(name)             // 清理队列名称两侧空白。
	if name == "" || len([]rune(name)) > 128 { // 拒绝空名称和过长名称。
		return "", nil, fmt.Errorf("%w: 队列名称不能为空且不能超过128个字符", ErrInvalidScript) // 返回名称校验错误。
	} // 结束名称长度校验。
	for _, char := range name { // 检查队列名称中的控制字符。
		if unicode.IsControl(char) { // 控制字符会破坏页面显示和日志内容。
			return "", nil, fmt.Errorf("%w: 队列名称不能包含控制字符", ErrInvalidScript) // 返回名称字符错误。
		} // 结束控制字符检查。
	} // 结束名称字符遍历。
	if len(ids) < 2 { // 队列至少需要两个脚本。
		return "", nil, fmt.Errorf("%w: 队列至少需要两个脚本", ErrInvalidScript) // 返回队列长度错误。
	} // 结束队列长度校验。
	items := make([]models.ScriptEntry, 0, len(ids)) // 保存按顺序校验后的脚本。
	seen := make(map[uint]struct{}, len(ids))        // 保存已出现的脚本编号。
	for _, id := range ids {                         // 按请求顺序读取并校验脚本。
		if id == 0 { // 零编号不是有效脚本编号。
			return "", nil, fmt.Errorf("%w: 队列脚本编号无效", ErrInvalidScript) // 返回编号错误。
		} // 结束编号校验。
		if _, exists := seen[id]; exists { // 拒绝重复脚本，避免队列配置产生歧义。
			return "", nil, fmt.Errorf("%w: 队列不能重复选择同一个脚本", ErrInvalidScript) // 返回重复脚本错误。
		} // 结束重复校验。
		seen[id] = struct{}{} // 记录脚本编号。
		item, err := Get(id)  // 读取脚本记录。
		if err != nil {       // 脚本不存在时不能保存队列。
			return "", nil, err // 返回脚本查询错误。
		} // 结束脚本查询检查。
		if _, err := prepareCommand(item); err != nil { // 保存前检查路径和解释器可用性。
			return "", nil, fmt.Errorf("脚本[%s]无法加入队列: %w", item.Nickname, err) // 返回脚本校验错误。
		} // 结束脚本可执行性检查。
		items = append(items, item) // 保存通过检查的脚本。
	} // 结束脚本列表校验。
	return name, items, nil // 返回规范化名称和脚本记录。
} // 结束队列请求校验方法。

const maxQueueDelaySeconds = 86400 // 将相邻脚本间隔限制在一天以内，避免误填后长时间占用队列。

func validateQueueDelaySeconds(delaySeconds int) error { // 校验相邻脚本的等待秒数。
	if delaySeconds < 0 || delaySeconds > maxQueueDelaySeconds { // 拒绝负数和超过一天的异常配置。
		return fmt.Errorf("%w: 脚本间隔须为0到%d之间的整数秒", ErrInvalidScript, maxQueueDelaySeconds) // 返回可读范围错误。
	} // 结束间隔范围检查。
	return nil // 零表示不等待，正数表示完成后等待指定秒数。
} // 结束间隔校验方法。

func createQueueItems(tx *gorm.DB, queueID uint, items []models.ScriptEntry) error { // 按顺序创建队列项。
	rows := make([]models.ScriptQueueItem, 0, len(items)) // 创建队列项切片。
	for index, item := range items {                      // 遍历校验后的脚本顺序。
		rows = append(rows, models.ScriptQueueItem{QueueID: queueID, ScriptID: item.ID, Position: index}) // 保存队列编号、脚本编号和顺序。
	} // 结束队列项组装。
	if err := tx.Create(&rows).Error; err != nil { // 批量保存队列项。
		return fmt.Errorf("创建工坊队列项失败: %w", err) // 返回队列项创建错误。
	} // 结束队列项保存。
	return nil // 返回创建成功。
} // 结束队列项创建方法。

func StartByID(id uint) (models.ScriptEntry, error) { // 按编号启动脚本并返回已启动记录。
	return startByIDWithArguments(id, nil) // 使用脚本记录中保存的默认参数启动。
} // 结束按编号启动方法。

func StartByIDWithArguments(id uint, arguments []string) (models.ScriptEntry, error) { // 按编号启动脚本并允许本次调用覆盖参数。
	return startByIDWithArguments(id, arguments) // 将一次性参数直接传给底层命令构造。
} // 结束带参数按编号启动方法。

func startByIDWithArguments(id uint, arguments []string) (models.ScriptEntry, error) { // 读取脚本并按指定参数启动。
	item, err := Get(id) // 先读取并校验脚本记录存在。
	if err != nil {      // 读取失败时不创建进程。
		return models.ScriptEntry{}, err // 返回读取错误。
	} // 结束读取结果检查。
	if err := startEntryWithArguments(item, arguments); err != nil { // 启动脚本进程并立即返回。
		return item, err // 返回启动错误和对应记录。
	} // 结束启动结果检查。
	return item, nil // 返回已经受理启动的脚本。
} // 结束按编号启动方法。

func StartByNickname(nickname string) (models.ScriptEntry, error) { // 按机器人昵称启动脚本。
	item, err := GetByNickname(nickname) // 先按唯一昵称读取记录。
	if err != nil {                      // 读取失败时不创建进程。
		return models.ScriptEntry{}, err // 返回读取错误。
	} // 结束读取结果检查。
	if err := startEntry(item); err != nil { // 启动脚本进程并立即返回。
		return item, err // 返回启动错误和对应记录。
	} // 结束启动结果检查。
	return item, nil // 返回已经受理启动的脚本。
} // 结束按昵称启动方法。

func startEntry(item models.ScriptEntry) error { // 创建并异步回收脚本进程。
	return startEntryWithArguments(item, nil) // 使用脚本记录中保存的默认参数启动。
} // 结束脚本默认启动方法。

func startEntryWithArguments(item models.ScriptEntry, arguments []string) error { // 创建并异步回收带参数的脚本进程。
	command, err := prepareCommandWithArguments(item, arguments) // 校验脚本并构造带参数命令。
	if err != nil {                                              // 路径或命令不可用时停止启动。
		return err // 返回命令构造错误。
	} // 结束命令构造检查。
	releaseProcess, err := claimManagedProcess(item.Path) // 防止本服务并发启动同一路径 BetterGI，避免提权实例认领混乱。
	if err != nil {                                       // 已有同路径实例由本服务管理时拒绝再次启动。
		return err // 返回重复启动错误。
	} // 结束运行中实例检查。
	var existingProcesses map[uint32]struct{} // 保存 BetterGI 启动前已经存在的同路径进程。
	if isBetterGIExecutable(item.Path) {      // BetterGI 可能通过 UAC 提权启动另一个实例。
		existingProcesses = snapshotRelaunchProcesses(item.Path) // 记录旧实例，避免把它误认为本次重启。
		if existingProcesses == nil {                            // 快照失败时不能安全等待提权后的新实例。
			releaseProcess()                                // 放弃本次程序路径占用。
			return errors.New("无法记录 BetterGI 启动前的进程，已取消启动") // 避免启动后丢失真实程序。
		} // 结束进程快照检查。
		if len(existingProcesses) > 0 { // 已有同路径实例时无法可靠归属本次提权的新进程。
			releaseProcess()        // 本次尚未启动程序，释放路径占用。
			return ErrScriptRunning // 等待旧实例关闭后再启动。
		} // 结束已有系统实例检查。
	} // 结束提权交接快照。
	if err := command.Start(); err != nil { // 只等待进程创建完成，不等待脚本执行完成。
		releaseProcess()                     // 启动失败时释放程序路径占用。
		return fmt.Errorf("启动脚本失败: %w", err) // 返回真实启动错误。
	} // 结束进程启动检查。
	go func() { // 在后台等待进程退出并回收句柄。
		defer releaseProcess()                                                                   // 完整生命周期结束后才允许再次管理该路径。
		result, acceptedCode := evaluateScriptExit(item, command.Wait(), existingProcesses, nil) // 识别普通退出及 BetterGI 提权交接。
		logEntryResult(item, result, acceptedCode)                                               // 统一记录最终脚本退出结果。
	}() // 启动后台回收 goroutine。
	return nil // 返回进程已启动。
} // 结束脚本带参数启动方法。

func prepareCommand(item models.ScriptEntry) (*exec.Cmd, error) { // 为指定脚本创建待执行命令。
	return prepareCommandWithArguments(item, nil) // 使用记录中的默认参数构造命令。
} // 结束默认脚本命令准备方法。

func prepareCommandWithArguments(item models.ScriptEntry, arguments []string) (*exec.Cmd, error) { // 为指定脚本创建可覆盖参数的命令。
	path, err := normalizeScriptPath(item.Path) // 启动前再次校验文件没有失效。
	if err != nil {                             // 路径失效时禁止启动。
		return nil, err // 返回具体路径错误。
	} // 结束启动路径校验。
	if arguments == nil { // 未提供临时参数时读取脚本保存的默认参数。
		arguments, err = parseCommandArguments(item.Arguments) // 将参数文本安全拆分为独立参数。
		if err != nil {                                        // 参数引号不完整时禁止启动。
			return nil, err // 返回参数解析错误。
		} // 结束参数解析检查。
	} else if err := validateScriptArgumentList(arguments); err != nil { // 临时参数已拆分时只校验每一项。
		return nil, err // 返回参数校验错误。
	} // 结束参数来源处理。
	command, err := buildCommand(path, arguments) // 按扩展名创建并附加启动参数的命令。
	if err != nil {                               // 解释器或扩展名不可用时停止启动。
		return nil, err // 返回命令构造错误。
	} // 结束命令构造检查。
	command.Dir = filepath.Dir(path) // 设置脚本目录为工作目录。
	configureHiddenCommand(command)  // 在 Windows 下隐藏脚本窗口。
	return command, nil              // 返回已经准备好的命令。
} // 结束可覆盖参数的脚本命令准备方法。

func runEntry(item models.ScriptEntry) error { // 同步执行一个脚本并等待其自然退出。
	return runEntryWithCancel(item, nil) // 复用可中止执行逻辑，保持原有同步调用行为。
} // 结束同步脚本执行方法。

func runEntryWithCancel(item models.ScriptEntry, cancel <-chan struct{}) error { // 执行脚本并支持队列中止当前进程。
	queueMode, err := normalizeQueueMode(item.QueueMode) // 校验当前脚本的队列完成条件。
	if err != nil {                                      // 无效的历史配置不能直接进入队列。
		return err // 返回队列方式错误。
	} // 结束队列方式校验。
	command, err := prepareCommand(item) // 复用单脚本启动时的安全校验。
	if err != nil {                      // 准备失败时不启动进程。
		return err // 返回命令准备错误。
	} // 结束命令准备检查。
	releaseProcess, err := claimManagedProcess(item.Path) // 防止同一路径 BetterGI 并发启动造成提权实例混淆。
	if err != nil {                                       // 已有由本服务管理的同路径实例时不启动新进程。
		return err // 返回重复启动错误。
	} // 结束运行中实例检查。
	releaseOnReturn := true // 等待退出模式由当前调用释放程序路径。
	defer func() {          // 确保启动失败、中止和普通退出都会释放占用。
		if releaseOnReturn { // 启动后继续模式会把释放责任交给后台回收任务。
			releaseProcess() // 当前执行路径释放程序占用。
		} // 结束释放责任检查。
	}() // 结束程序路径释放保护。
	var existingProcesses map[uint32]struct{} // 保存 BetterGI 启动前已经存在的同路径进程。
	if isBetterGIExecutable(item.Path) {      // 等待退出模式需要识别提权后的真实进程。
		existingProcesses = snapshotRelaunchProcesses(item.Path) // 排除早已运行的同路径实例。
		if existingProcesses == nil {                            // 快照失败时不能安全跟踪真实 GUI 进程。
			return errors.New("无法记录 BetterGI 启动前的进程，已取消启动") // 防止队列继续时程序仍在运行。
		} // 结束进程快照检查。
		if len(existingProcesses) > 0 { // 已有同路径实例时无法可靠归属本次提权的新进程。
			return ErrScriptRunning // 等待旧实例关闭后再启动队列。
		} // 结束已有系统实例检查。
	} // 结束提权交接快照。
	select { // 在创建进程前检查队列是否已经被中止。
	case <-cancel: // 用户已发出中止请求。
		return ErrQueueAborted // 不再创建新程序进程。
	default: // 队列仍允许启动当前脚本。
	} // 结束启动前中止检查。
	if err := command.Start(); err != nil { // 创建脚本进程。
		return fmt.Errorf("启动脚本失败: %w", err) // 返回进程创建错误。
	} // 结束进程启动检查。
	if queueMode == "after_start" { // 用户明确选择进程创建成功后立刻推进队列。
		select { // 防止进程刚启动时到达的中止请求被启动后继续模式忽略。
		case <-cancel: // 中止已到达时进入下方终止流程。
		default: // 用户仍希望队列立即继续。
			releaseOnReturn = false // 后台回收任务接管程序路径占用。
			go func() {             // 在后台回收已经启动的进程。
				defer releaseProcess()                                                                   // 实际进程退出后才允许再次启动同路径程序。
				result, acceptedCode := evaluateScriptExit(item, command.Wait(), existingProcesses, nil) // 保留真实退出日志。
				logEntryResult(item, result, acceptedCode)                                               // 记录后台进程的最终结果。
			}() // 结束启动后继续模式的回收任务。
			return nil // 启动成功即算当前队列项完成。
		} // 结束启动后继续模式中止检查。
	} // 结束启动后继续模式。
	waitResult := make(chan error, 1)            // 使用带缓冲通道接收进程退出结果。
	go func() { waitResult <- command.Wait() }() // 后台等待进程结束，允许主流程监听中止信号。
	var waitErr error                            // 保存脚本退出错误。
	if cancel == nil {                           // 单脚本同步启动不需要监听中止信号。
		waitErr = <-waitResult // 直接等待脚本完成。
	} else { // 队列启动需要同时监听用户中止请求。
		select { // 在进程完成和中止信号之间选择先到事件。
		case waitErr = <-waitResult: // 脚本正常完成或返回失败。
		case <-cancel: // 用户请求中止当前队列。
			var killErr error           // 保存终止原进程的系统错误。
			if command.Process != nil { // 确认进程已经创建成功。
				killErr = command.Process.Kill() // 尽力终止当前脚本。
			} // 结束进程对象检查。
			select { // 终止后最多等待五秒，避免进程拒绝退出时一直卡住队列。
			case waitErr = <-waitResult: // 原进程已经退出并被回收。
			case <-time.After(5 * time.Second): // 原进程没有及时退出。
				releaseOnReturn = false // 后台进程回收后再解除 BetterGI 路径占用。
				go func() {             // 在后台继续等待并回收未退出的进程。
					<-waitResult     // 读取进程真实结束结果。
					releaseProcess() // 进程结束后释放运行路径。
				}() // 结束后台回收任务。
				abortErr := fmt.Errorf("%w：终止程序后等待退出超时，程序可能仍在运行", ErrQueueAborted) // 告知用户仍需检查程序。
				logEntryResult(item, abortErr, 0)                                  // 记录异常中止详情。
				return abortErr                                                    // 返回可区分的中止状态。
			} // 结束进程回收等待。
			abortErr := error(ErrQueueAborted)   // 默认原进程已被成功中止。
			if isBetterGIExecutable(item.Path) { // 原进程可能已启动提权实例，必须检查新进程。
				_, relaunchErr := waitForRelaunch(item.Path, existingProcesses, cancel) // 若已出现新实例则尝试终止。
				if relaunchErr != nil {                                                 // 无法确认或终止新实例时保留明确提示。
					abortErr = fmt.Errorf("%w：%v", ErrQueueAborted, relaunchErr) // 保留队列中止类型及风险详情。
				} // 结束提权新实例处理。
			} // 结束 BetterGI 交接检查。
			if killErr != nil && !errors.Is(killErr, os.ErrProcessDone) { // 原进程终止也可能被系统拒绝。
				abortErr = fmt.Errorf("%w：终止原进程失败，可能仍在运行：%v", abortErr, killErr) // 显示终止失败的原始原因。
			} // 结束原进程终止错误检查。
			logEntryResult(item, abortErr, 0) // 记录中止或残留进程的详情。
			return abortErr                   // 返回队列中止结果。
		} // 结束进程退出和中止选择。
	} // 结束进程等待分支。
	result, acceptedCode := evaluateScriptExit(item, waitErr, existingProcesses, cancel) // 判断真正退出或提权后的新实例。
	logEntryResult(item, result, acceptedCode)                                           // 记录脚本最终退出结果。
	if result != nil {                                                                   // 未允许的退出码或跟踪失败时停止后续队列任务。
		return fmt.Errorf("脚本[%s]执行失败: %w", item.Nickname, result) // 返回带昵称的失败原因。
	} // 结束脚本退出检查。
	return nil // 返回脚本执行成功。
} // 结束可中止脚本执行方法。

func isBetterGIExecutable(path string) bool { // 判断当前可执行文件是否使用 BetterGI 的提权交接协议。
	return strings.EqualFold(filepath.Base(path), "BetterGI.exe") // 只对明确的 BetterGI 可执行文件识别 553。
} // 结束 BetterGI 文件判断方法。

func claimManagedProcess(path string) (func(), error) { // 仅对 BetterGI 进程建立本服务内的同路径独占跟踪。
	if !isBetterGIExecutable(path) { // 其他脚本不需要提权实例归属锁。
		return func() {}, nil // 返回无需释放资源的空操作。
	} // 结束普通脚本处理。
	key := filepath.Clean(path)                                  // 清理脚本配置中的重复分隔符。
	if resolved, err := filepath.EvalSymlinks(key); err == nil { // 与进程发现逻辑一样解析路径别名。
		key = resolved // 不让同一程序的不同路径别名绕过独占锁。
	} // 结束路径别名处理。
	key = strings.ToLower(filepath.Clean(key))      // 使用真实完整路径作为唯一键。
	managedProcessMutex.Lock()                      // 原子检查并占用该程序路径。
	if _, exists := managedProcesses[key]; exists { // 同路径程序已由本服务启动且尚未真正结束。
		managedProcessMutex.Unlock() // 释放共享状态锁。
		return nil, ErrScriptRunning // 拒绝会混淆新实例身份的并发启动。
	} // 结束已有实例检查。
	managedProcesses[key] = struct{}{} // 标记当前路径由本次执行管理。
	managedProcessMutex.Unlock()       // 释放共享状态锁。
	return func() {                    // 向调用方交付生命周期结束时的释放操作。
		managedProcessMutex.Lock()    // 加锁保护运行路径集合。
		delete(managedProcesses, key) // 移除已经结束的程序路径。
		managedProcessMutex.Unlock()  // 释放共享状态锁。
	}, nil // 返回路径释放操作。
} // 结束程序路径占用方法。

func evaluateScriptExit(item models.ScriptEntry, waitErr error, existingProcesses map[uint32]struct{}, cancel <-chan struct{}) (error, int) { // 将子进程退出转换为队列可理解的最终结果。
	if waitErr == nil { // 零退出码表示脚本正常完成。
		return nil, 0 // 返回默认成功结果。
	} // 结束默认成功处理。
	var exitErr *exec.ExitError                                  // 读取目标程序实际返回的退出码。
	if !errors.As(waitErr, &exitErr) || exitErr.ExitCode() < 0 { // 无退出码的等待错误不能当作程序返回值。
		return waitErr, 0 // 保留原始进程错误。
	} // 结束退出码识别。
	code := exitErr.ExitCode()                          // 保存目标进程的非零退出码。
	if code == 553 && isBetterGIExecutable(item.Path) { // BetterGI 的 RestartAsElevated 以 'r'+'u'+'n'+'a'+'s'（553）退出原实例。
		if existingProcesses == nil { // 缺少启动前进程快照时无法安全地识别新实例。
			return errors.New("BetterGI 已发出提权交接，但无法安全定位新实例"), 0 // 明确告知跟踪失败。
		} // 结束进程快照检查。
		if autoLog.Sugar != nil { // 日志已初始化时记录提权交接阶段。
			autoLog.Sugar.Infof("脚本[%s]已提权重启，等待新实例退出", item.Nickname) // 避免把 553 错记成运行失败。
		} // 结束交接日志处理。
		relaunchedCode, err := waitForRelaunch(item.Path, existingProcesses, cancel) // 等待新实例真正关闭并读取最终退出码。
		if err != nil {                                                              // 新实例定位、等待或取消失败时不推进队列。
			return fmt.Errorf("BetterGI 提权交接后等待新实例失败: %w", err), 0 // 返回可追踪的等待错误。
		} // 结束新实例等待。
		if relaunchedCode == 0 { // 新实例正常关闭后才允许队列继续。
			return nil, 0 // 返回真正完成的执行结果。
		} // 结束新实例零退出码处理。
		if isAllowedExitCode(item, relaunchedCode) { // 额外允许码同样适用于提权后的真实实例。
			return nil, int(relaunchedCode) // 在日志中保留新实例真实退出码。
		} // 结束新实例额外允许码处理。
		return fmt.Errorf("BetterGI 提权后新实例返回退出码 %d，请检查程序自身日志", relaunchedCode), 0 // 保留真正的失败码。
	} // 结束 BetterGI 提权交接处理。
	if isAllowedExitCode(item, uint32(code)) { // 检查当前脚本显式允许的额外退出码。
		return nil, code // 返回已允许的非零退出码供日志说明。
	} // 结束普通程序额外允许码处理。
	return fmt.Errorf("目标程序返回退出码 %d，请检查程序自身日志", code), 0 // 提供比 exit status 更明确的失败原因。
} // 结束脚本退出结果评估方法。

func isAllowedExitCode(item models.ScriptEntry, code uint32) bool { // 判断非零退出码是否已在脚本配置中明确允许。
	for _, text := range strings.Split(item.SuccessExitCodes, ",") { // 遍历已保存的十进制退出码。
		parsed, err := strconv.ParseUint(strings.TrimSpace(text), 10, 32) // 将保存的十进制文本转换为退出码。
		if err == nil && code == uint32(parsed) {                         // 仅接受完全匹配的配置项。
			return true // 当前脚本明确允许该退出码。
		} // 结束允许码匹配。
	} // 结束允许码遍历。
	return false // 未配置的非零退出码仍按失败处理。
} // 结束允许退出码判断方法。

func logEntryResult(item models.ScriptEntry, err error, acceptedCode int) { // 统一记录异步和队列脚本的退出结果。
	if autoLog.Sugar == nil { // 日志尚未初始化时跳过退出日志。
		return // 避免后台执行路径引发空指针异常。
	} // 结束日志初始化检查。
	if errors.Is(err, ErrQueueAborted) { // 用户主动中止不属于程序退出失败。
		autoLog.Sugar.Infof("脚本[%s]已中止: %v", item.Nickname, err) // 保留可能仍在运行的提示。
		return                                                   // 中止状态已经记录完成。
	} // 结束中止日志处理。
	if err != nil { // 记录非零退出或进程回收错误。
		autoLog.Sugar.Errorf("脚本[%s]退出失败: %v", item.Nickname, err) // 写入脚本退出错误。
		return                                                     // 失败日志记录完成后结束方法。
	} // 结束失败退出处理。
	if acceptedCode != 0 { // 非零退出码经过用户显式允许后提示其真实值。
		autoLog.Sugar.Infof("脚本[%s]以允许的退出码 %d 完成", item.Nickname, acceptedCode) // 避免误以为程序返回零。
		return                                                                  // 结束额外允许码的日志记录。
	} // 结束额外允许码处理。
	autoLog.Sugar.Infof("脚本[%s]执行完成", item.Nickname) // 记录脚本正常退出。
} // 结束脚本退出日志方法。

func Enqueue(ids []uint) (QueueStatus, error) { // 沿用默认零间隔创建临时工坊队列。
	return EnqueueWithDelay(ids, 0) // 保持旧调用方立即运行下一项的行为。
} // 结束兼容临时队列入队方法。

func EnqueueWithDelay(ids []uint, delaySeconds int) (QueueStatus, error) { // 创建带指定脚本间隔的临时工坊队列。
	if err := validateQueueDelaySeconds(delaySeconds); err != nil { // 启动前检查间隔范围。
		return QueueStatus{}, err // 返回非法间隔配置。
	} // 结束间隔校验。
	items := make([]models.ScriptEntry, 0, len(ids)) // 保存按顺序读取的脚本记录。
	seen := make(map[uint]struct{}, len(ids))        // 保存已经加入的脚本编号。
	for _, id := range ids {                         // 按前端提供的顺序读取每个脚本。
		if _, exists := seen[id]; exists { // 拒绝临时队列中的重复脚本。
			return QueueStatus{}, fmt.Errorf("%w: 队列不能重复选择同一个脚本", ErrInvalidScript) // 返回重复脚本错误。
		} // 结束重复脚本检查。
		seen[id] = struct{}{} // 记录当前脚本编号。
		item, err := Get(id)  // 校验脚本记录仍然存在。
		if err != nil {       // 任意脚本无效时不创建队列。
			return QueueStatus{}, err // 返回对应脚本的读取错误。
		} // 结束脚本读取检查。
		if _, err := prepareCommand(item); err != nil { // 入队前检查路径和解释器可用性。
			return QueueStatus{}, fmt.Errorf("脚本[%s]无法入队: %w", item.Nickname, err) // 返回可读的入队错误。
		} // 结束脚本可执行性检查。
		items = append(items, item) // 保存已经验证的脚本记录。
	} // 结束脚本列表校验。
	if len(items) < 2 { // 临时队列至少需要两个脚本。
		return QueueStatus{}, fmt.Errorf("%w: 队列至少需要两个脚本", ErrInvalidScript) // 返回队列长度错误。
	} // 结束临时队列长度校验。
	return enqueueItems("临时队列", items, delaySeconds) // 使用统一运行入口启动临时队列。
} // 结束临时队列入队方法。

func StartQueueByID(id uint) (QueueStatus, error) { // 按持久化队列编号启动队列。
	record, err := GetQueue(id) // 读取队列名称和脚本顺序。
	if err != nil {             // 队列读取失败时不启动脚本。
		return QueueStatus{}, err // 返回队列读取错误。
	} // 结束队列读取检查。
	return enqueueItems(record.Name, record.Scripts, record.DelaySeconds) // 使用持久化名称和间隔启动队列。
} // 结束按编号启动队列方法。

func StartQueueByName(name string) (QueueStatus, error) { // 按队列名称启动队列。
	record, err := GetQueueByName(name) // 按唯一名称读取队列。
	if err != nil {                     // 队列读取失败时不启动脚本。
		return QueueStatus{}, err // 返回队列读取错误。
	} // 结束队列读取检查。
	return enqueueItems(record.Name, record.Scripts, record.DelaySeconds) // 使用持久化名称和间隔启动队列。
} // 结束按名称启动队列方法。

func enqueueItems(name string, items []models.ScriptEntry, delaySeconds int) (QueueStatus, error) { // 创建后台串行运行任务。
	if err := validateQueueDelaySeconds(delaySeconds); err != nil { // 历史数据或其他调用方也须遵守间隔范围。
		return QueueStatus{}, err // 阻止异常队列进入运行循环。
	} // 结束间隔校验。
	queueID := fmt.Sprintf("script-queue-%d", atomic.AddUint64(&queueSequence, 1))                                                          // 生成本次运行任务编号。
	status := &QueueStatus{ID: queueID, Name: name, Status: "queued", Total: len(items), DelaySeconds: delaySeconds, StartedAt: time.Now()} // 创建初始运行状态。
	cancel := make(chan struct{})                                                                                                           // 创建本次运行任务的中止信号。
	queueMutex.Lock()                                                                                                                       // 进入队列状态写锁。
	for _, existing := range queueStatuses {                                                                                                // 检查跨页面和跨客户端已经运行的队列。
		if existing != nil && (existing.Status == "queued" || existing.Status == "running") { // 同时运行会让 GUI 进程和后续脚本互相干扰。
			queueMutex.Unlock()                // 拒绝本次队列并释放状态写锁。
			return QueueStatus{}, ErrQueueBusy // 明确要求等待旧队列结束。
		} // 结束活动队列检查。
	} // 结束队列互斥检查。
	queueStatuses[queueID] = status                         // 保存状态供前端轮询。
	queueCancels[queueID] = cancel                          // 保存中止信号供接口调用。
	initialStatus := cloneQueueStatus(status)               // 在锁内复制初始状态，避免与后台 goroutine 并发读写。
	queueMutex.Unlock()                                     // 释放队列状态写锁。
	go runQueue(queueID, name, items, delaySeconds, cancel) // 在后台串行运行队列，不阻塞 HTTP 请求。
	return initialStatus, nil                               // 返回可供前端跟踪的队列信息。
} // 结束后台队列创建方法。

func queueScriptDisplayName(item models.ScriptEntry) string { // 获取队列通知和状态展示使用的脚本名称。
	if nickname := strings.TrimSpace(item.Nickname); nickname != "" { // 优先使用脚本管理中配置的昵称。
		return nickname // 返回用户可识别的脚本昵称。
	} // 结束昵称优先处理。
	path := strings.TrimRight(strings.TrimSpace(item.Path), `/\\`) // 清理脚本路径尾部的目录分隔符。
	if index := strings.LastIndexAny(path, `/\\`); index >= 0 {    // 提取 Windows 或 Unix 路径中的文件名。
		path = path[index+1:] // 保留最后一个分隔符后的文件名。
	} // 结束路径文件名提取。
	if path != "" { // 历史数据没有昵称但有脚本路径时使用文件名兼容展示。
		return path // 返回脚本文件名作为合理默认值。
	} // 结束文件名回退处理。
	if item.ID > 0 { // 路径也为空时使用脚本编号避免通知末尾为空。
		return fmt.Sprintf("脚本%d", item.ID) // 返回稳定的编号名称。
	} // 结束编号回退处理。
	return "未命名脚本" // 兼容完全缺少昵称和路径的历史数据。
} // 结束脚本展示名称方法。

func formatQueueProgressNotice(queueName string, index, total int, item models.ScriptEntry, state string, detail string) string { // 统一生成包含脚本昵称的队列通知。
	nickname := queueScriptDisplayName(item) // 确保通知始终包含昵称或兼容回退名称。
	if state == "completed" {                // 生成脚本成功完成的标准通知。
		return fmt.Sprintf("%s-第 %d/%d 个运行完成-%s", queueName, index, total, nickname) // 使用新的中文间隔和脚本昵称格式。
	} // 结束完成通知处理。
	if state == "failed" { // 生成脚本失败通知并携带脚本昵称。
		return fmt.Sprintf("%s-第 %d/%d 个运行失败-%s：%s", queueName, index, total, nickname, detail) // 保留失败原因便于定位。
	} // 结束失败通知处理。
	if detail != "" && detail != ErrQueueAborted.Error() { // 无法终止程序时告知远程通知接收方。
		return fmt.Sprintf("%s-第 %d/%d 个运行中止-%s：%s", queueName, index, total, nickname, detail) // 附带异常中止详情。
	} // 结束中止详情处理。
	return fmt.Sprintf("%s-第 %d/%d 个运行中止-%s", queueName, index, total, nickname) // 为普通中止通知保留当前脚本名称。
} // 结束队列通知生成方法。

func runQueue(queueID, queueName string, items []models.ScriptEntry, delaySeconds int, cancel <-chan struct{}) { // 按顺序执行队列中的脚本。
	for index, item := range items { // 只有当前脚本完成后才进入下一个脚本。
		select { // 在启动下一个脚本前检查队列是否已中止。
		case <-cancel: // 用户已请求中止队列。
			finishQueue(queueID, "aborted", ErrQueueAborted.Error()) // 更新中止状态并记录错误。
			if index < len(items) {                                  // 当前索引仍指向待运行脚本时附带其名称。
				sendQueueNotice(formatQueueProgressNotice(queueName, index+1, len(items), items[index], "aborted", "")) // 发送包含脚本昵称的中止通知。
			} else { // 兼容队列为空或索引异常的历史状态。
				sendQueueNotice(fmt.Sprintf("%s-已中止", queueName)) // 发送不带脚本名称的兼容通知。
			} // 结束中止通知分支。
			return // 确保后续脚本不会被启动。
		default: // 队列仍可继续执行。
		} // 结束中止信号检查。
		updateQueueStatus(queueID, func(status *QueueStatus) { // 标记当前脚本开始运行。
			status.Status = "running"                             // 更新队列为运行中。
			status.CurrentIndex = index + 1                       // 使用从一开始的脚本序号。
			status.CurrentID = item.ID                            // 记录当前脚本编号。
			status.CurrentNickname = queueScriptDisplayName(item) // 记录当前脚本昵称。
		}) // 完成当前脚本状态更新。
		if err := runEntryWithCancel(item, cancel); err != nil { // 同步执行当前脚本直到退出或中止。
			if errors.Is(err, ErrQueueAborted) { // 区分主动中止和普通脚本失败。
				finishQueue(queueID, "aborted", err.Error())                                                             // 保存队列中止状态。
				sendQueueNotice(formatQueueProgressNotice(queueName, index+1, len(items), item, "aborted", err.Error())) // 发送包含当前脚本昵称和异常中止详情的通知。
				return                                                                                                   // 中止后不再启动后续脚本。
			} // 结束中止错误处理。
			finishQueue(queueID, "failed", err.Error())                                                             // 失败时停止队列并保留错误原因。
			sendQueueNotice(formatQueueProgressNotice(queueName, index+1, len(items), item, "failed", err.Error())) // 发送包含失败脚本昵称的通知。
			return                                                                                                  // 确保失败脚本之后的任务不会被启动。
		} // 结束当前脚本执行。
		completedAt := time.Now()                     // 在通知发送前记录脚本完成时刻，避免通知耗时累加到间隔。
		var nextStartAt *time.Time                    // 仅在尚有后续脚本且间隔大于零时暴露预计启动时间。
		if index+1 < len(items) && delaySeconds > 0 { // 末项完成后无需再等待。
			startAt := completedAt.Add(time.Duration(delaySeconds) * time.Second) // 计算下一脚本最早启动时间。
			nextStartAt = &startAt                                                // 保存等待阶段的状态快照。
		} // 结束下一项启动时间计算。
		updateQueueStatus(queueID, func(status *QueueStatus) { // 记录当前脚本已经完成。
			status.Completed++                                          // 增加已完成脚本数量。
			status.LastCompletedNickname = queueScriptDisplayName(item) // 保存最近完成脚本昵称供接口和页面展示。
			status.CurrentID = 0                                        // 完成后清除当前运行脚本编号。
			status.CurrentNickname = ""                                 // 完成后清除当前运行脚本昵称。
			status.NextStartAt = nextStartAt                            // 等待期间向前端提供下一项启动时间。
		}) // 完成脚本计数更新。
		sendQueueNotice(formatQueueProgressNotice(queueName, index+1, len(items), item, "completed", "")) // 发送包含脚本昵称的完成通知。
		if nextStartAt != nil {                                                                           // 只在后续脚本存在时执行可取消的间隔等待。
			timer := time.NewTimer(time.Until(*nextStartAt)) // 从脚本实际完成时刻计算剩余等待时间。
			select {                                         // 在计时结束与用户中止之间选择先发生的事件。
			case <-timer.C: // 间隔时间已经结束。
				updateQueueStatus(queueID, func(status *QueueStatus) { // 清除页面上的等待倒计时。
					status.NextStartAt = nil // 下一项即将进入运行状态。
				}) // 结束等待状态清理。
			case <-cancel: // 用户在相邻脚本间隔期间中止队列。
				timer.Stop()                                                                                              // 释放尚未触发的计时器资源。
				finishQueue(queueID, "aborted", ErrQueueAborted.Error())                                                  // 清除等待状态并标记中止。
				sendQueueNotice(formatQueueProgressNotice(queueName, index+2, len(items), items[index+1], "aborted", "")) // 通知下一待运行脚本已中止。
				return                                                                                                    // 不启动下一项脚本。
			} // 结束间隔等待分支。
		} // 结束可取消间隔等待。
	} // 结束队列脚本遍历。
	finishQueue(queueID, "completed", "") // 全部脚本完成后标记队列结束。
} // 结束队列执行方法。

func AbortQueue(queueID string) error { // 请求中止一个正在运行的队列。
	queueID = strings.TrimSpace(queueID)     // 清理运行任务编号。
	queueMutex.Lock()                        // 进入队列状态写锁，确保重复中止请求安全。
	cancel, ok := queueCancels[queueID]      // 查找对应的中止信号。
	status, exists := queueStatuses[queueID] // 读取当前状态用于判断是否已结束。
	if !ok || !exists || status == nil {     // 运行任务不存在时返回统一错误。
		queueMutex.Unlock()     // 释放队列状态写锁。
		return ErrQueueNotFound // 返回队列不存在错误。
	} // 结束运行任务查找。
	if status.Status == "completed" || status.Status == "failed" || status.Status == "aborted" { // 已结束队列无需重复中止。
		queueMutex.Unlock()                               // 释放队列状态写锁。
		return fmt.Errorf("%w: 队列已经结束", ErrInvalidScript) // 返回状态错误。
	} // 结束队列结束状态检查。
	delete(queueCancels, queueID) // 先移除中止信号，避免并发请求重复关闭通道。
	queueMutex.Unlock()           // 释放队列状态写锁。
	close(cancel)                 // 发送中止信号，运行协程会终止当前进程。
	return nil                    // 返回中止请求已受理。
} // 结束队列中止方法。

func GetQueueStatus(queueID string) (QueueStatus, error) { // 读取指定队列的当前状态。
	queueID = strings.TrimSpace(queueID) // 清理前端传入的队列编号。
	queueMutex.RLock()                   // 进入队列状态读锁。
	status, ok := queueStatuses[queueID] // 查找队列状态。
	if !ok {                             // 不存在的队列编号不能返回空状态。
		queueMutex.RUnlock()                   // 释放队列状态读锁。
		return QueueStatus{}, ErrQueueNotFound // 返回队列不存在错误。
	} // 结束队列查找。
	result := cloneQueueStatus(status) // 在读锁内复制状态，避免与后台更新并发读写。
	queueMutex.RUnlock()               // 释放队列状态读锁。
	return result, nil                 // 返回状态副本，避免泄露内部指针。
} // 结束队列状态读取方法。

func updateQueueStatus(queueID string, update func(*QueueStatus)) { // 在写锁保护下修改队列状态。
	queueMutex.Lock()                             // 进入队列状态写锁。
	if status, ok := queueStatuses[queueID]; ok { // 确认队列仍然存在。
		update(status) // 应用本次状态更新。
	} // 结束队列存在性检查。
	queueMutex.Unlock() // 释放队列状态写锁。
} // 结束队列状态更新方法。

func finishQueue(queueID, state, errorText string) { // 记录队列成功、失败或中止的最终状态。
	updateQueueStatus(queueID, func(status *QueueStatus) { // 在统一更新入口中写入结束信息。
		status.Status = state                   // 保存最终队列状态。
		status.Error = errorText                // 保存失败或中止原因。
		status.FinishedAt = timePtr(time.Now()) // 保存队列结束时间。
		status.CurrentID = 0                    // 清除当前运行脚本编号。
		status.CurrentNickname = ""             // 清除当前运行脚本昵称。
		status.NextStartAt = nil                // 队列结束后清除尚未到期的等待时间。
	}) // 完成最终状态更新。
	queueMutex.Lock()             // 进入队列状态写锁。
	delete(queueCancels, queueID) // 清理已经结束任务的中止信号。
	queueMutex.Unlock()           // 释放队列状态写锁。
} // 结束队列完成方法。

func sendQueueNotice(text string) { // 发送队列进度通知并保留统一日志。
	if autoLog.Sugar != nil { // 日志初始化后才写入本地日志。
		autoLog.Sugar.Infof("脚本队列通知：%s", text) // 保留历史日志前缀，避免影响现有日志关键字规则。
	} // 结束日志初始化检查。
	Notice.SentText(text, config.Cfg.Notice.Type) // 使用当前通知配置发送消息。
} // 结束队列通知方法。

func cloneQueueStatus(status *QueueStatus) QueueStatus { // 创建队列状态副本供接口返回。
	copyStatus := *status          // 复制值字段，避免调用方修改内部状态。
	if status.NextStartAt != nil { // 复制可选的下一项启动时间指针。
		nextStartAt := *status.NextStartAt    // 复制下一项启动时间值。
		copyStatus.NextStartAt = &nextStartAt // 保存独立时间指针。
	} // 结束等待时间复制。
	if status.FinishedAt != nil { // 复制可选的结束时间指针。
		finishedAt := *status.FinishedAt    // 复制时间值。
		copyStatus.FinishedAt = &finishedAt // 保存独立的结束时间指针。
	} // 结束结束时间复制。
	return copyStatus // 返回状态副本。
} // 结束队列状态复制方法。

func timePtr(value time.Time) *time.Time { // 返回时间指针以便省略未结束队列的字段。
	return &value // 返回局部时间值的地址。
} // 结束时间指针辅助方法。

func normalizeSuccessExitCodes(value string) (string, error) { // 校验并规范化用户额外允许的退出码。
	value = strings.TrimSpace(value) // 清理输入两端的空白。
	if value == "" {                 // 空配置表示仅接受默认的零退出码。
		return "", nil // 保持历史脚本记录的成功语义。
	} // 结束空配置处理。
	if len(value) > 256 { // 限制配置文本长度，避免异常输入进入数据库。
		return "", fmt.Errorf("%w: 允许的退出码不能超过256个字符", ErrInvalidScript) // 返回长度错误。
	} // 结束长度检查。
	seen := make(map[uint32]struct{})                // 记录已经出现的退出码。
	normalized := make([]string, 0)                  // 保留去重后的输入顺序。
	for _, part := range strings.Split(value, ",") { // 按英文逗号解析各个退出码。
		part = strings.TrimSpace(part) // 允许逗号两侧有空格。
		if part == "" {                // 连续逗号和尾随逗号无法表示退出码。
			return "", fmt.Errorf("%w: 允许的退出码须用英文逗号分隔，不能留空", ErrInvalidScript) // 返回格式错误。
		} // 结束空项检查。
		for _, char := range part { // 只接受无符号十进制数字。
			if char < '0' || char > '9' { // 拒绝负号、加号和其他字符。
				return "", fmt.Errorf("%w: 退出码必须是0到4294967295之间的整数", ErrInvalidScript) // 返回字符错误。
			} // 结束数字检查。
		} // 结束字符遍历。
		parsed, err := strconv.ParseUint(part, 10, 32) // 按 Windows 32 位退出码范围解析。
		if err != nil {                                // 超出范围的退出码无效。
			return "", fmt.Errorf("%w: 退出码必须是0到4294967295之间的整数", ErrInvalidScript) // 返回范围错误。
		} // 结束范围检查。
		code := uint32(parsed) // 转换为固定宽度的退出码。
		if code == 0 {         // 零退出码始终默认视为成功。
			continue // 不重复存储默认值。
		} // 结束默认退出码处理。
		if _, exists := seen[code]; exists { // 重复退出码无需重复保存。
			continue // 保留首次出现的位置。
		} // 结束重复检查。
		seen[code] = struct{}{}                                         // 记录首次出现的退出码。
		normalized = append(normalized, strconv.FormatUint(parsed, 10)) // 保存统一十进制形式。
		if len(normalized) > 16 {                                       // 限制额外成功码数量。
			return "", fmt.Errorf("%w: 最多只能配置16个额外退出码", ErrInvalidScript) // 返回数量错误。
		} // 结束数量检查。
	} // 结束退出码解析。
	return strings.Join(normalized, ","), nil // 返回去重后的配置文本。
} // 结束退出码规范化方法。

func normalizeQueueMode(value string) (string, error) { // 校验脚本在队列里的完成条件。
	value = strings.TrimSpace(value)         // 清理接口传入的空白。
	if value == "" || value == "wait_exit" { // 兼容旧记录及默认等待退出行为。
		return "wait_exit", nil // 返回默认的严格顺序模式。
	} // 结束等待退出模式处理。
	if value == "after_start" { // 允许在进程成功创建后推进队列。
		return value, nil // 返回启动后继续模式。
	} // 结束启动后继续模式处理。
	return "", fmt.Errorf("%w: 队列执行方式无效", ErrInvalidScript) // 拒绝未知模式。
} // 结束队列执行方式规范化方法。

func normalizeEntry(nickname, path, arguments string) (string, string, string, error) { // 同时规范化脚本昵称、路径和启动参数。
	nickname = strings.TrimSpace(nickname)                                                 // 清理昵称两侧空白。
	if nickname == "" || strings.HasPrefix(nickname, "+") || len([]rune(nickname)) > 128 { // 拒绝空昵称、加号前缀和过长昵称。
		return "", "", "", fmt.Errorf("%w: 昵称不能为空、不能以加号开头且长度不能超过128个字符", ErrInvalidScript) // 返回昵称校验错误。
	} // 结束昵称长度和前缀校验。
	for _, char := range nickname { // 遍历昵称中的每个字符。
		if unicode.IsControl(char) { // 控制字符会破坏命令和页面显示。
			return "", "", "", fmt.Errorf("%w: 昵称不能包含控制字符", ErrInvalidScript) // 返回昵称字符错误。
		} // 结束控制字符检查。
	} // 结束昵称字符遍历。
	normalizedPath, err := normalizeScriptPath(path) // 校验并规范化脚本路径。
	if err != nil {                                  // 路径校验失败时拒绝保存。
		return "", "", "", err // 返回具体路径错误。
	} // 结束路径校验。
	normalizedArguments, err := normalizeScriptArguments(arguments) // 校验启动参数文本。
	if err != nil {                                                 // 参数校验失败时拒绝保存。
		return "", "", "", err // 返回具体参数错误。
	} // 结束参数校验。
	return nickname, normalizedPath, normalizedArguments, nil // 返回规范化后的字段。
} // 结束输入规范化方法。

func normalizeScriptArguments(arguments string) (string, error) { // 校验脚本启动参数文本的安全边界。
	arguments = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(strings.TrimSpace(arguments)) // 将文本框换行统一为参数分隔空格。
	if len([]rune(arguments)) > 4096 {                                                                       // 限制参数长度，避免异常命令行输入。
		return "", fmt.Errorf("%w: 启动参数不能超过4096个字符", ErrInvalidScript) // 返回长度校验错误。
	} // 结束参数长度校验。
	for _, char := range arguments { // 遍历参数文本中的每个字符。
		if char == 0 || char == '\r' || char == '\n' || (unicode.IsControl(char) && char != '\t') { // 拒绝会改变命令边界的控制字符。
			return "", fmt.Errorf("%w: 启动参数不能包含换行、NUL或其他控制字符", ErrInvalidScript) // 返回字符校验错误。
		} // 结束控制字符检查。
	} // 结束参数字符遍历。
	if _, err := parseCommandArguments(arguments); err != nil { // 提前检查引号是否完整。
		return "", err // 返回参数解析错误。
	} // 结束参数解析检查。
	return arguments, nil // 返回可安全解析的参数文本。
} // 结束启动参数校验方法。

func parseCommandArguments(raw string) ([]string, error) { // 按 Windows 命令行规则将参数文本拆分为独立参数。
	args := make([]string, 0)   // 使用空切片保证无参数时返回稳定结果。
	var current strings.Builder // 保存当前正在解析的参数内容。
	inQuotes := false           // 记录当前是否位于双引号包裹区域。
	argumentStarted := false    // 记录当前参数是否已经开始，兼容空字符串参数。
	flush := func() {           // 将当前参数加入结果并重置解析状态。
		if !argumentStarted { // 连续空白不产生空参数。
			return // 没有参数内容时直接结束刷新。
		} // 结束空参数判断。
		args = append(args, current.String()) // 保存当前参数文本。
		current.Reset()                       // 清空参数构建器。
		argumentStarted = false               // 标记下一段参数尚未开始。
	} // 结束参数刷新函数。
	for index := 0; index < len(raw); { // 按字节遍历 UTF-8 文本，非 ASCII 字节按普通字符保留。
		char := raw[index]               // 读取当前字节。
		if char == ' ' || char == '\t' { // 未加引号的空格和制表符分隔参数。
			if inQuotes { // 引号内的空白属于参数内容。
				current.WriteByte(char) // 保留引号内空白。
				argumentStarted = true  // 标记当前参数已经开始。
				index++                 // 移动到下一个字节。
				continue                // 继续解析当前参数。
			} // 结束引号内空白处理。
			flush()  // 引号外空白结束当前参数。
			index++  // 跳过分隔空白。
			continue // 继续解析下一段参数。
		} // 结束空白处理。
		if char == '\\' { // 连续反斜杠需要结合后面的引号判断转义数量。
			start := index                               // 保存反斜杠序列的起点。
			for index < len(raw) && raw[index] == '\\' { // 统计连续反斜杠数量。
				index++ // 向后扫描反斜杠。
			} // 结束反斜杠计数。
			count := index - start                     // 计算本次反斜杠数量。
			if index < len(raw) && raw[index] == '"' { // 反斜杠后紧跟引号时使用 Windows 转义规则。
				for slash := 0; slash < count/2; slash++ { // 偶数反斜杠每两条保留一条。
					current.WriteByte('\\') // 写入还原后的反斜杠。
				} // 结束偶数反斜杠处理。
				if count%2 == 1 { // 奇数反斜杠会转义后面的引号。
					current.WriteByte('"') // 将引号作为字面量写入参数。
					index++                // 消耗被转义的引号。
				} else { // 偶数反斜杠保留引号的控制语义。
					inQuotes = !inQuotes // 切换引号包裹状态。
					index++              // 消耗控制引号。
				} // 结束反斜杠后引号处理。
				argumentStarted = true // 反斜杠或引号已经开始当前参数。
				continue               // 继续解析参数剩余内容。
			} // 结束反斜杠后非引号处理。
			for slash := 0; slash < count; slash++ { // 后面不是引号时保留全部反斜杠。
				current.WriteByte('\\') // 写入字面量反斜杠。
			} // 结束普通反斜杠处理。
			argumentStarted = true // 标记当前参数已经开始。
			continue               // 继续解析参数剩余内容。
		} // 结束反斜杠处理。
		if char == '"' { // 普通双引号切换参数包裹状态。
			inQuotes = !inQuotes   // 切换引号状态并不把引号本身传给进程。
			argumentStarted = true // 即使是空引号也代表一个参数。
			index++                // 消耗当前引号。
			continue               // 继续解析参数内容。
		} // 结束双引号处理。
		current.WriteByte(char) // 普通字节直接写入当前参数。
		argumentStarted = true  // 标记当前参数已经开始。
		index++                 // 移动到下一个字节。
	} // 结束参数文本遍历。
	if inQuotes { // 未闭合引号会导致参数边界不明确。
		return nil, fmt.Errorf("%w: 启动参数包含未闭合的双引号", ErrInvalidScript) // 返回参数格式错误。
	} // 结束引号完整性检查。
	flush()          // 保存最后一个参数。
	return args, nil // 返回拆分后的参数数组。
} // 结束 Windows 参数解析方法。

func validateScriptArgumentList(arguments []string) error { // 校验已经拆分的单次启动参数列表。
	totalLength := 0                     // 累计参数长度，限制一次启动的命令行规模。
	for _, argument := range arguments { // 逐项检查调用方传入的参数。
		totalLength += len([]rune(argument)) + 1 // 为参数分隔符预留一个字符。
		if len([]rune(argument)) > 4096 {        // 单项参数不能超过持久化参数的最大长度。
			return fmt.Errorf("%w: 单个启动参数不能超过4096个字符", ErrInvalidScript) // 返回长度校验错误。
		} // 结束单项长度检查。
		for _, char := range argument { // 遍历参数中的每个字符。
			if char == 0 || char == '\r' || char == '\n' || (unicode.IsControl(char) && char != '\t') { // 拒绝会改变进程边界的控制字符。
				return fmt.Errorf("%w: 启动参数不能包含换行、NUL或其他控制字符", ErrInvalidScript) // 返回字符校验错误。
			} // 结束控制字符检查。
		} // 结束参数字符遍历。
	} // 结束参数列表遍历。
	if totalLength > 4096 { // 限制所有参数的总长度，避免异常命令行输入。
		return fmt.Errorf("%w: 启动参数总长度不能超过4096个字符", ErrInvalidScript) // 返回总长度校验错误。
	} // 结束总长度检查。
	return nil // 返回参数校验成功。
} // 结束拆分参数校验方法。

func normalizeScriptPath(path string) (string, error) { // 校验脚本是本地绝对普通文件。
	path = strings.TrimSpace(path)                                                  // 清理路径两侧空白。
	if path == "" || strings.ContainsRune(path, 0) || strings.Contains(path, "%") { // 拒绝空路径、NUL 和环境变量展开语法。
		return "", fmt.Errorf("%w: 路径不能为空且不能包含NUL或环境变量语法", ErrInvalidScript) // 返回路径格式错误。
	} // 结束特殊字符校验。
	lowerPath := strings.ToLower(path)                                                                                 // 使用小写副本检查 Windows 特殊前缀。
	if strings.HasPrefix(path, `\\`) || strings.HasPrefix(lowerPath, `\\?\`) || strings.HasPrefix(lowerPath, `\\.\`) { // 拒绝 UNC 和设备路径。
		return "", fmt.Errorf("%w: 不允许使用UNC或设备路径", ErrInvalidScript) // 返回路径安全错误。
	} // 结束特殊路径检查。
	if !filepath.IsAbs(path) || filepath.VolumeName(path) == "" { // 要求带盘符的绝对本地路径。
		return "", fmt.Errorf("%w: 必须使用绝对本地路径", ErrInvalidScript) // 返回绝对路径错误。
	} // 结束绝对路径检查。
	path = filepath.Clean(path) // 清理重复分隔符和相对目录片段。
	info, err := os.Stat(path)  // 检查目标文件当前存在。
	if err != nil {             // 文件不存在或无法访问时拒绝保存和启动。
		return "", fmt.Errorf("%w: 脚本文件不可访问", ErrInvalidScript) // 返回文件访问错误。
	} // 结束文件访问检查。
	if !info.Mode().IsRegular() { // 目录、设备和其他特殊文件不能作为脚本。
		return "", fmt.Errorf("%w: 脚本路径必须是普通文件", ErrInvalidScript) // 返回文件类型错误。
	} // 结束普通文件检查。
	switch strings.ToLower(filepath.Ext(path)) { // 按扩展名限制脚本类型。
	case ".bat", ".vbs", ".py", ".exe": // 接受批处理、VBS、Python 和 Windows 可执行文件。
		return path, nil // 返回已验证的脚本路径。
	default: // 其他扩展名不属于脚本管理范围。
		return "", fmt.Errorf("%w: 只支持bat、vbs、py和exe脚本", ErrInvalidScript) // 返回扩展名错误。
	} // 结束扩展名检查。
} // 结束脚本路径校验方法。

func buildCommand(path string, arguments []string) (*exec.Cmd, error) { // 根据扩展名构造带参数的启动命令。
	switch strings.ToLower(filepath.Ext(path)) { // 读取已经校验的脚本扩展名。
	case ".bat": // 使用 Windows 命令解释器启动批处理文件。
		base := []string{"cmd.exe", "/D", "/S", "/C", "call", path}          // 将批处理路径作为独立命令参数。
		return exec.Command(base[0], append(base[1:], arguments...)...), nil // 将用户参数追加到批处理调用之后。
	case ".vbs": // 使用无控制台窗口的 Windows Script Host 启动 VBS。
		base := []string{"wscript.exe", "//B", "//NoLogo", path}             // 将 VBS 路径放在解释器参数之后。
		return exec.Command(base[0], append(base[1:], arguments...)...), nil // 将用户参数追加到脚本路径之后。
	case ".py": // 使用系统 PATH 中的 Python 解释器启动 Python 文件。
		if python, err := exec.LookPath("python"); err == nil { // 优先查找常见的 python 命令。
			base := []string{python, path}                                       // 将 Python 解释器和脚本路径组成基础命令。
			return exec.Command(base[0], append(base[1:], arguments...)...), nil // 将用户参数追加到脚本路径之后。
		} // 结束 python 查找。
		if launcher, err := exec.LookPath("py"); err == nil { // 回退查找 Windows Python Launcher。
			base := []string{launcher, "-3", path}                               // 将 Python Launcher、版本和脚本路径组成基础命令。
			return exec.Command(base[0], append(base[1:], arguments...)...), nil // 将用户参数追加到脚本路径之后。
		} // 结束 py 查找。
		return nil, errors.New("未找到系统Python解释器") // 返回明确的环境配置错误。
	case ".exe": // 直接启动 Windows 可执行文件，进程退出后队列才会进入下一项。
		return exec.Command(path, arguments...), nil // 将可执行文件路径和用户参数独立传递。
	default: // buildCommand 也独立保护不支持的扩展名。
		return nil, fmt.Errorf("%w: 只支持bat、vbs、py和exe脚本", ErrInvalidScript) // 返回扩展名错误。
	} // 结束命令构造分支。
} // 结束启动命令构造方法。

func isUniqueError(err error) bool { // 判断数据库是否返回唯一索引冲突。
	text := strings.ToLower(err.Error())                                            // 使用小写文本兼容 SQLite 错误信息。
	return strings.Contains(text, "unique") || strings.Contains(text, "constraint") // 返回是否属于约束冲突。
} // 结束唯一错误判断。

func gormErrRecordNotFound() error { // 延迟返回 GORM 的未找到错误以减少公共导入暴露。
	return gorm.ErrRecordNotFound // 返回 GORM 标准未找到错误。
} // 结束 GORM 错误适配方法。
