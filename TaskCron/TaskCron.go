package TaskCron

import (
	"auto-bgi/AbgiBot"
	"auto-bgi/MaaRuntime"
	"auto-bgi/Notice"
	"auto-bgi/OneLong"
	"auto-bgi/OneRemote"
	"auto-bgi/ScriptManagement" // 复用脚本管理服务按昵称启动脚本。
	"auto-bgi/SessionActions"
	"auto-bgi/abgiAi"
	"auto-bgi/abgiAi/monitor" // 定时入口只检查当前前台的游戏。
	"auto-bgi/abgiObs"
	"auto-bgi/abgiSSE"
	"auto-bgi/autoLog"
	"auto-bgi/backupmanager"
	"auto-bgi/bgiStatus"
	"auto-bgi/config"
	"auto-bgi/control"
	"auto-bgi/genshin/maintenance"
	"auto-bgi/macro"
	"auto-bgi/models"
	taskTask "auto-bgi/task"
	"auto-bgi/warehouse"
	"auto-bgi/webdavbackup"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/getlantern/systray"
	"github.com/go-co-op/gocron/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type TaskManager struct {
	c    gocron.Scheduler
	jobs map[uuid.UUID]models.TaskCron
	// jobHandles 保存 UUID 到 gocron Job 的映射，用于读取下一次执行时间和移除任务。
	jobHandles map[uuid.UUID]gocron.Job
	db         *gorm.DB

	// mu 保护任务索引、运行状态和停止流程，任务函数执行期间不会持有该锁。
	mu               sync.RWMutex
	opMu             sync.Mutex
	versionAdvanceMu sync.Mutex // 串行化版本更新日期顺延，避免多个同名任务同时覆盖数据库参数。
	ctx              context.Context
	cancel           context.CancelFunc
	started          bool
	stopping         bool
	stopDone         chan struct{} // 所有停止调用等待同一次资源释放完成。
	running          map[uuid.UUID]struct{}
	runStop          map[uuid.UUID]context.CancelFunc
	runWg            sync.WaitGroup
	// 所有监控排班共享一个本地桌面，定时和手动触发均在 mu 保护下登记当前操作者。
	monitorTaskID int
	monitorCancel context.CancelFunc
}

func NewTaskManager(db *gorm.DB) (*TaskManager, error) {
	// 每个管理器拥有独立的生命周期上下文，避免重载时复用已取消的全局上下文。
	ctx, cancel := context.WithCancel(context.Background())
	scheduler, err := gocron.NewScheduler()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("创建定时任务调度器失败: %w", err)
	}
	return &TaskManager{
		c:          scheduler,
		jobs:       make(map[uuid.UUID]models.TaskCron),
		jobHandles: make(map[uuid.UUID]gocron.Job),
		db:         db,
		ctx:        ctx,
		cancel:     cancel,
		stopDone:   make(chan struct{}),
		running:    make(map[uuid.UUID]struct{}),
		runStop:    make(map[uuid.UUID]context.CancelFunc),
	}, nil
}

// 启动调度器
func (tm *TaskManager) Start() {
	// 启停与配置变更串行化，避免关闭期间启动调度循环。
	tm.opMu.Lock()
	defer tm.opMu.Unlock()
	// Start 只负责启动一次 cron，重复调用不会产生额外调度器。
	tm.mu.Lock()
	if tm.started || tm.stopping {
		tm.mu.Unlock()
		return
	}
	tm.started = true
	tm.mu.Unlock()
	tm.c.Start()
}

// Stop 停止后续调度并等待已经进入任务函数的 goroutine 退出。
func (tm *TaskManager) Stop() {
	// 仅在切换状态时持有操作锁，等待任务退出时允许任务内部操作及时失败。
	tm.opMu.Lock()
	tm.mu.Lock()
	if tm.stopping {
		tm.mu.Unlock()
		tm.opMu.Unlock()
		<-tm.stopDone
		return
	}
	tm.stopping = true
	tm.cancel()
	for _, cancel := range tm.runStop {
		cancel()
	}
	tm.mu.Unlock()
	tm.opMu.Unlock()
	defer close(tm.stopDone)
	// NewScheduler 在 Start 前已经创建后台循环，因此未启动也必须 Shutdown。
	// gocron Shutdown 会停止新的触发；自有等待组继续保证包装器任务全部退出。
	if err := tm.c.Shutdown(); err != nil {
		autoLog.Sugar.Errorf("关闭定时任务调度器失败: %v", err)
	}
	tm.runWg.Wait()
}

// lookupJob 在锁内读取任务，调用方得到的是副本，不可直接修改共享 map。
func (tm *TaskManager) lookupJob(id uuid.UUID) (models.TaskCron, bool) {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	task, ok := tm.jobs[id]
	return task, ok
}

// lookupJobByEntryID 按数据库保存的 UUID 文本读取任务。
func (tm *TaskManager) lookupJobByEntryID(entryID string) (models.TaskCron, bool) {
	id, err := parseTaskEntryID(entryID)
	if err != nil {
		return models.TaskCron{}, false
	}
	return tm.lookupJob(id)
}

// executeTask 统一约束定时任务的并发：同一 EntryID 同时只运行一次。
func (tm *TaskManager) executeTask(id uuid.UUID, fn func(string), data string) {
	// 等待本次配置操作提交，再检查索引，拒绝暂停、删除或回滚后的旧回调。
	tm.opMu.Lock()
	tm.mu.RLock()
	job, exists := tm.jobs[id]
	if tm.stopping || !exists {
		tm.mu.RUnlock()
		tm.opMu.Unlock()
		return
	}
	tm.mu.RUnlock()
	// 数据库状态是跨进程调度的最终依据，内存中仍存在的旧任务不能直接执行。
	valid, found, persisted, err := tm.validateTaskExecution(job, id)
	if err != nil {
		autoLog.Sugar.Errorf("校验定时任务状态失败，跳过本次执行: DBID=%d, EntryID=%s, error=%v", job.ID, id.String(), err)
		tm.opMu.Unlock()
		return
	}
	if !valid {
		// 状态已暂停、记录已删除或 EntryID 已被替换时，清理当前进程的陈旧调度索引。
		tm.mu.Lock()
		if current, ok := tm.jobs[id]; ok && current.ID == job.ID {
			tm.removeScheduledJobLocked(id)
		}
		tm.mu.Unlock()
		if !found {
			autoLog.Sugar.Warnf("跳过已删除的定时任务回调: DBID=%d, EntryID=%s, Name=%s", job.ID, id.String(), job.Name)
		} else {
			autoLog.Sugar.Warnf("跳过已失效的定时任务回调: DBID=%d, EntryID=%s, Name=%s, DBStatus=%d, DBEntryID=%s", job.ID, id.String(), job.Name, persisted.Status, persisted.EntryID)
		}
		tm.opMu.Unlock()
		return
	}
	tm.mu.Lock()
	// 数据库校验期间仍由本管理器的操作锁保护；再次确认索引，避免停止流程修改后继续执行。
	if tm.stopping {
		tm.mu.Unlock()
		tm.opMu.Unlock()
		return
	}
	if _, exists := tm.running[id]; exists {
		autoLog.Sugar.Warnf("跳过重复触发的定时任务: EntryID=%s", id.String())
		tm.mu.Unlock()
		tm.opMu.Unlock()
		return
	}
	runCtx, runCancel := context.WithCancel(tm.ctx)
	tm.running[id] = struct{}{}
	tm.runStop[id] = runCancel
	tm.runWg.Add(1)
	// 在放开配置锁前登记监控，暂停与删除可以立即撤销本次识图和输入。
	monitorAccepted := job.Name == aiMonitorTaskName && tm.reserveMonitorLocked(job.ID, runCancel)
	tm.mu.Unlock()
	tm.opMu.Unlock()

	executionStarted := false
	defer func() {
		// 先恢复 panic，再让一次性任务记录执行结果并从数据库删除。
		recovered := recover()
		if executionStarted && job.ScheduleType == ScheduleTypeDaily {
			if err := tm.advanceDailySchedule(id, job); err != nil {
				autoLog.Sugar.Errorf("每日任务顺延失败: EntryID=%s, error=%v", id.String(), err)
			}
		}
		// 正常执行后消费一次性排班。正在取消的监控由暂停、删除或退出流程决定其状态。
		if job.ScheduleType == ScheduleTypeOnce && (job.Name != aiMonitorTaskName || runCtx.Err() == nil) {
			tm.finishOneTimeTask(id, job, recovered)
		}
		// 包括异常日志在内的收尾完成后才通知 Stop，避免退出时仍有任务清理。
		defer tm.runWg.Done()
		runCancel()
		tm.mu.Lock()
		// 即使在开始前被暂停，也会在这里释放已占用的桌面。
		if monitorAccepted {
			tm.releaseMonitorLocked()
		}
		delete(tm.running, id)
		delete(tm.runStop, id)
		tm.mu.Unlock()
		if recovered != nil {
			autoLog.Sugar.Errorf("定时任务异常: EntryID=%s, error=%v", id.String(), recovered)
		}
	}()

	// 任务函数暂时仍采用旧签名，因此只能在启动前检查取消信号。
	select {
	case <-runCtx.Done():
		return
	default:
	}
	executionStarted = true
	// 在校验通过后记录实际调度来源，方便区分同名任务的立即执行请求。
	autoLog.Sugar.Infof("值班表触发: trigger=schedule, DBID=%d, EntryID=%s, Name=%s", job.ID, id, job.Name)
	// 监控必须使用已保存的本条配置与可取消上下文，多个排班共用一个桌面操作资格。
	if job.Name == aiMonitorTaskName {
		if monitorAccepted {
			runSavedMonitor(runCtx, job, monitor.Run)
		} else {
			autoLog.Sugar.Infof("AI监控[%d] 本次跳过，另一轮监控仍在运行", job.ID)
		}
		return
	}
	// 版本任务读取数据库中的当前日期，避免顺延后继续使用旧闭包参数。
	if job.Name == versionUpdateTaskName {
		if err := tm.processVersionUpdateTask(id.String(), time.Now(), nil); err != nil {
			autoLog.Sugar.Errorf("定时任务启动：版本更新失败: %v", err)
		}
		return
	}
	fn(data)
}

// addScheduledFunc 注册统一包装器，所有入口都经过 executeTask。
func (tm *TaskManager) addScheduledFunc(task models.TaskCron, fn func(string)) (gocron.Job, error) {
	// 统一从任务的调度类型构建 gocron 定义，旧任务的空类型会自动按 Cron 处理。
	schedule, err := normalizeTaskSchedule(&task)
	if err != nil {
		return nil, err
	}
	// 注册前确定 UUID，避免回调读取尚未赋值的共享闭包变量。
	id := uuid.New()
	// 新增、修改、恢复都在此应用周期起点，确保固定间隔重建后仍按原周期执行。
	options := append(schedule.Options, gocron.WithIdentifier(id))
	job, err := tm.c.NewJob(
		schedule.Definition,
		gocron.NewTask(func() {
			tm.executeTask(id, fn, task.Data)
		}),
		options...,
	)
	if err != nil {
		return nil, err
	}
	return job, nil
}

// validateTaskCronSpec 保留旧 cron.WithSeconds 的严格六段表达式约束。
func validateTaskCronSpec(spec string) error {
	trimmed := strings.TrimSpace(spec)
	if trimmed == "" {
		return errors.New("cron 表达式不能为空")
	}
	if strings.HasPrefix(trimmed, "@") {
		return nil
	}
	fields := strings.Fields(trimmed)
	if len(fields) > 0 && (strings.HasPrefix(fields[0], "TZ=") || strings.HasPrefix(fields[0], "CRON_TZ=")) {
		fields = fields[1:]
	}
	// 带时区的 @daily、@every 等预定义表达式同样沿用原有支持。
	if len(fields) > 0 && strings.HasPrefix(fields[0], "@") {
		return nil
	}
	if len(fields) != 6 {
		return fmt.Errorf("cron 表达式必须包含秒、分、时、日、月、周 6 段")
	}
	return nil
}

// parseTaskEntryID 将 API/数据库中的 UUID 文本转换为 gocron 使用的 UUID。
func parseTaskEntryID(value string) (uuid.UUID, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return uuid.Nil, errors.New("任务 EntryID 不能为空")
	}
	id, err := uuid.Parse(trimmed)
	if err != nil {
		return uuid.Nil, fmt.Errorf("任务 EntryID 不是有效 UUID: %w", err)
	}
	return id, nil
}

var Task = make(map[string]func(string))

// managedLocalBackupConfig 将定时任务使用的运行目录和备份配置集中转换为服务参数。
func managedLocalBackupConfig() backupmanager.Config {
	return backupmanager.Config{
		RuntimeRoot:     ".",
		BetterGIAddress: config.Cfg.BetterGIAddress,
		LocalPath:       config.Cfg.Backup.LocalPath,
		MaxBGICount:     config.Cfg.Backup.MaxBGICount,
		MaxABGICount:    config.Cfg.Backup.MaxABGICount,
		WebDAV: webdavbackup.Config{
			URL:        config.Cfg.WebDAV.URL,
			Username:   config.Cfg.WebDAV.Username,
			Password:   config.Cfg.WebDAV.Password,
			RemotePath: config.Cfg.WebDAV.RemotePath,
		},
		Nutstore: webdavbackup.Config{
			URL:        config.Cfg.Backup.Nutstore.URL,
			Username:   config.Cfg.Backup.Nutstore.Username,
			Password:   config.Cfg.Backup.Nutstore.Password,
			RemotePath: config.Cfg.Backup.Nutstore.RemotePath,
		},
	}
}

// managedBackupDestinations 读取备份管理页面保存的定时任务目标。
func managedBackupDestinations() []backupmanager.Destination {
	return backupmanager.ConfiguredDestinations(config.Cfg.Backup.Destinations)
}

// runManagedBackup 让凯瑟琳值班表的 BGI 和 ABGI 任务共用已保存目标及保留策略。
func runManagedBackup(kind backupmanager.Kind) error {
	backupConfig := managedLocalBackupConfig()
	destinations := managedBackupDestinations()
	maxKeep := backupConfig.MaxBGICount
	label := "BGI"
	if kind == backupmanager.KindABGI {
		maxKeep = backupConfig.MaxABGICount
		label = "ABGI"
	}
	autoLog.Sugar.Infof("定时 %s 备份开始: destinations=%v localPath=%s maxKeep=%d", label, destinations, backupConfig.LocalPath, maxKeep)
	result, err := backupmanager.DefaultService().RunKind(context.Background(), backupConfig, destinations, kind)
	for _, item := range result.Items {
		autoLog.Sugar.Infof("定时 %s 备份目标完成: destination=%s file=%s createdAt=%s bytes=%d", label, item.Destination, item.Name, item.CreatedAt.Format(time.RFC3339), item.Bytes)
	}
	for _, item := range result.Errors {
		autoLog.Sugar.Errorf("定时 %s 备份目标失败: destination=%s error=%s", label, item.Destination, item.Message)
	}
	Notice.SendBackupResultNotification(kind, destinations, result, err, config.Cfg.Backup.NotificationType)
	if err != nil {
		autoLog.Sugar.Errorf("定时 %s 备份失败: destinations=%v localPath=%s maxKeep=%d error=%v", label, destinations, backupConfig.LocalPath, maxKeep, err)
		return err
	}
	if len(result.Errors) > 0 {
		autoLog.Sugar.Warnf("定时 %s 备份部分完成: success=%d failed=%d", label, len(result.Items), len(result.Errors))
	}
	autoLog.Sugar.Infof("定时 %s 备份完成: success=%d failed=%d destinations=%v", label, len(result.Items), len(result.Errors), destinations)
	return nil
}

// runManagedLocalBGIBackup 保留原调用名，实际使用备份管理页面保存的全部目标。
func runManagedLocalBGIBackup() error {
	return runManagedBackup(backupmanager.KindBGI)
}

// BackupBeforeOneDragonMutation 为自动化等外部调用方提供统一的配置修改前备份入口。
func BackupBeforeOneDragonMutation() error {
	return runManagedLocalBGIBackup()
}

// runManagedLocalABGIBackup 保留原调用名，实际使用备份管理页面保存的全部目标。
func runManagedLocalABGIBackup() error {
	return runManagedBackup(backupmanager.KindABGI)
}

type TaskCronParamMeta struct {
	Name             string `json:"name"`
	ParamRequired    bool   `json:"param_required"`
	ParamPlaceholder string `json:"param_placeholder"`
	ParamFormat      string `json:"param_format"`
	ParamExample     string `json:"param_example"`
	ParamTip         string `json:"param_tip"`
}

var TaskCronParamMetas = map[string]TaskCronParamMeta{
	// 监控配置由专用输入框收集，普通参数始终为空。
	aiMonitorTaskName: {ParamTip: "使用本条排班的视觉模型检查原神，发现异常时通知并按画面尝试补救。"},
	// 自动化流程由值班表选择已启用规则，每次触发读取该规则的最新保存版本。
	automationRuleTaskName: {
		ParamRequired: true, ParamPlaceholder: "选择已启用的自动化流程", ParamFormat: "流程 ID",
		ParamTip: "按所选时间启动一次，条件和分支以自动化管理中已保存的流程为准。",
	},
	"一条龙": {
		ParamRequired:    true,
		ParamPlaceholder: "填写 BetterGI 中的一条龙配置名称",
		ParamFormat:      "一条龙名称",
		ParamExample:     "每日一条龙",
		ParamTip:         "只填名称，不需要带 .json。",
	},
	"计划表(茶包)": {
		ParamRequired:    true,
		ParamPlaceholder: "填写计划表名称",
		ParamFormat:      "计划表名称",
		ParamExample:     "日常计划",
		ParamTip:         "会按这个计划表启动一条龙计划。",
	},
	"配置组": {
		ParamRequired:    true,
		ParamPlaceholder: "多个配置组用空格隔开",
		ParamFormat:      "配置组A 配置组B",
		ParamExample:     "每日委托 清体力",
		ParamTip:         "会按填写顺序依次启动配置组。",
	},
	"米游社签到": {
		ParamRequired:    true,
		ParamPlaceholder: "请在页面选择一个或多个米游社账号",
		ParamTip:         "请直接选择一个或多个已启用的米游社账号。",
	},
	"关闭原神和关闭bgi": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后关闭 BetterGI 和原神。",
	},
	"备份user": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后备份 BetterGI 的 User 目录。",
	},
	// 提醒用户准备群文件 DLL，并说明它必须位于 ABGI 程序目录的 bin 文件夹。
	bgiDesktopAvatarTaskName: {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发时启动 BetterGI 并连接桌面分身。首次使用前请去群里下载 BgiDesktopAvatar.dll，放到 ABGI 程序目录下的 bin 文件夹中。",
	},
	// 清理 BetterGI 日志任务的参数说明。
	bgiLogCleanupTaskName: {
		ParamRequired:    true,
		ParamPlaceholder: "填写保留天数，只能是正整数",
		ParamFormat:      "保留天数",
		ParamExample:     "7",
		ParamTip:         "例如 7 表示删除修改时间早于 7 天前的 BetterGI .log 日志。",
	},
	"备份ABGI": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后备份 ABGI 的 main.json 和 archive.db。",
	},
	"定时关机": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后会先关闭相关软件，然后 60 秒后关机。",
	},
	"定时重启": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后会先关闭相关软件，然后 60 秒后重启。",
	},
	"退出程序": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后退出 aBgi。",
	},
	"狗粮联机上线": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后执行联机上线。",
	},
	"狗粮联机调试上线": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后执行联机调试上线。",
	},
	"联机下线": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后关闭联机连接。",
	},
	"联机更换房间": {
		ParamRequired:    true,
		ParamPlaceholder: "原房间-新房间",
		ParamFormat:      "原房间-新房间",
		ParamExample:     "默认房间-刷狗粮房间",
		ParamTip:         "中间用英文横杠 - 分隔。",
	},
	"电脑静音": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后将电脑静音。",
	},
	"脚本自动更新": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后批量更新脚本。",
	},
	"指定脚本更新": {
		ParamRequired:    true,
		ParamPlaceholder: "多个脚本文件夹名用空格隔开",
		ParamFormat:      "脚本文件夹A 脚本文件夹B",
		ParamExample:     "AutoPathA AutoPathB",
		ParamTip:         "填写脚本目录名，不是完整文件路径。",
	},
	"启动脚本": { // 定义脚本管理任务的参数说明。
		ParamRequired:    true,                           // 必须提供脚本管理中的昵称。
		ParamPlaceholder: "填写凯瑟琳工坊中的昵称",                  // 提示使用已登记的脚本昵称。
		ParamFormat:      "脚本昵称",                         // 明确参数格式为单个完整昵称。
		ParamExample:     "每日签到",                         // 提供脚本昵称示例。
		ParamTip:         "请先在凯瑟琳工坊中添加脚本；启动后不会等待脚本执行结束。", // 说明配置前提和异步启动行为。
	}, // 结束脚本管理任务的参数说明。
	"启动脚本队列": { // 保留历史任务标识，仅将参数提示中的功能名称统一为工坊队列。
		ParamRequired:    true,                          // 必须提供已保存的工坊队列名称。
		ParamPlaceholder: "请选择凯瑟琳工坊中的队列",                // 提示定时任务使用持久化队列。
		ParamFormat:      "工坊队列名称",                      // 明确参数格式为队列名称。
		ParamExample:     "每日任务链",                       // 提供队列名称示例。
		ParamTip:         "请先在凯瑟琳工坊中保存队列；触发后按保存顺序后台执行。", // 说明队列配置前提和执行方式。
	}, // 结束脚本队列任务的参数说明。
	"启动bat脚本": {
		ParamRequired:    true,
		ParamPlaceholder: "填写 bat 文件完整路径",
		ParamFormat:      "bat 文件完整路径",
		ParamExample:     "D:\\scripts\\start.bat",
		ParamTip:         "路径里有空格也可以直接填写完整路径。",
	},
	"今日配置组执行情况通知": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后发送今日配置组执行情况。",
	},
	"每日汇报": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后分段发送今日配置组、摩拉收益、吃药统计和关注材料。",
	},
	"开始obs录制": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后开始 OBS 录制。",
	},
	"结束obs录制": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后结束 OBS 录制。",
	},
	"暂停obs录制": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后暂停当前 OBS 录制。",
	},
	"恢复obs录制": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后恢复已暂停的 OBS 录制。",
	},
	"分段obs录制": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "不中断录制并开始新的输出文件。",
	},
	"添加obs章节": {
		ParamRequired:    true,
		ParamPlaceholder: "填写章节名称",
		ParamFormat:      "章节名称",
		ParamExample:     "战斗开始",
		ParamTip:         "仅 Hybrid MP4 支持章节标记。",
	},
	"保存obs回放缓存": {
		ParamPlaceholder: "填写保存名称，留空使用定时回放",
		ParamTip:         "保存当前回放缓冲并按参数重命名。",
	},
	"开始obs推流": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "使用 OBS 已配置的推流服务开始推流。",
	},
	"结束obs推流": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "停止当前 OBS 推流。",
	},
	"切换obs场景": {
		ParamRequired:    true,
		ParamPlaceholder: "填写或选择场景名称",
		ParamFormat:      "场景名称",
		ParamExample:     "原神",
		ParamTip:         "切换 OBS 当前节目场景。",
	},
	"设置obs来源显隐": {
		ParamRequired:    true,
		ParamPlaceholder: `{"sceneName":"原神","sceneItemId":1,"enabled":true}`,
		ParamFormat:      "JSON: sceneName, sceneItemId, enabled",
		ParamExample:     `{"sceneName":"原神","sceneItemId":1,"enabled":true}`,
		ParamTip:         "建议使用页面中的场景和来源选择器生成。",
	},
	"设置obs输入静音": {
		ParamRequired:    true,
		ParamPlaceholder: `{"inputName":"桌面音频","muted":true}`,
		ParamFormat:      "JSON: inputName, muted",
		ParamExample:     `{"inputName":"桌面音频","muted":true}`,
		ParamTip:         "muted 为 true 时静音。",
	},
	"设置obs输入音量": {
		ParamRequired:    true,
		ParamPlaceholder: `{"inputName":"桌面音频","volumePercent":80}`,
		ParamFormat:      "JSON: inputName, volumePercent",
		ParamExample:     `{"inputName":"桌面音频","volumePercent":80}`,
		ParamTip:         "volumePercent 必须在 0-100 之间。",
	},
	"保存obs来源截图": {
		ParamRequired:    true,
		ParamPlaceholder: "填写或选择来源名称",
		ParamFormat:      "来源名称",
		ParamExample:     "游戏捕获",
		ParamTip:         "截图保存到 OBS 录制目录下的 screenshots 文件夹。",
	},
	"删除obs视频": {
		ParamRequired:    true,
		ParamPlaceholder: "填写保留天数，只能是数字",
		ParamFormat:      "保留天数",
		ParamExample:     "7",
		ParamTip:         "例如 7 表示删除 7 天以前的视频。",
	},
	"键鼠操作": {
		ParamRequired:    true,
		ParamPlaceholder: "Mouse-x-y-left/right-true/false-延迟毫秒*Keyboard-按键-延迟毫秒",
		ParamFormat:      "多个动作使用 * 分隔；鼠标格式为 Mouse-x-y-left/right-是否双击-延迟毫秒；键盘格式为 Keyboard-按键-延迟毫秒",
		ParamExample:     "Mouse-1005-528-left-false-500*Keyboard-f-300",
		ParamTip:         "鼠标按钮请用 left 或 right；是否双击请用 true 或 false。",
	},
	"运行宏": {
		ParamRequired:    true,
		ParamPlaceholder: "选择宏，或填写宏 ID/名称",
		ParamFormat:      "宏 ID/宏名称",
		ParamExample:     "我的桌面宏",
		ParamTip:         "会回放宏录制页面保存的桌面鼠标和键盘动作；回放期间 Esc 或 Ctrl+Alt+F12 可急停。",
	},
	"关闭obs": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后关闭 OBS。",
	},
	"开启obs回放缓存": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后开启 OBS 回放缓存。",
	},
	"关闭obs回放缓存": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后关闭 OBS 回放缓存。",
	},
	"一条龙全部开启/关闭": {
		ParamRequired:    true,
		ParamPlaceholder: "一条龙名称-开启 或 一条龙名称-关闭",
		ParamFormat:      "一条龙名称-开启/关闭",
		ParamExample:     "每日一条龙-开启",
		ParamTip:         "会先备份 User 目录，再批量修改对应一条龙里的任务状态。",
	},
	"一条龙配置组开启/关闭": {
		ParamRequired:    true,
		ParamPlaceholder: "选择一条龙、多个配置组和开启/关闭状态",
		ParamFormat:      `JSON：{"config":"一条龙名称","groups":["配置组A","配置组B"],"enabled":true}`,
		ParamExample:     `{"config":"每日一条龙","groups":["每日委托","清体力"],"enabled":true}`,
		ParamTip:         "只修改指定一条龙中的配置组，可同时选择多个配置组。",
	},
	"启动1Remote多用户": {
		ParamRequired:    true,
		ParamPlaceholder: "多个用户名用英文横杠 - 分隔",
		ParamFormat:      "用户名A-用户名B",
		ParamExample:     "user1-user2",
		ParamTip:         "会按填写顺序依次启动用户。",
	},
	"启动RDP档案": {
		ParamRequired:    true,
		ParamPlaceholder: "选择 RDP 档案，或填写档案 ID、显示名称、Windows 用户名",
		ParamFormat:      "单个 RDP 档案 ID/显示名称/Windows 用户名",
		ParamExample:     "本地用户1",
		ParamTip:         "内置 RDP 档案启动后会运行绑定的会话程序。已连接时再次启动或自动重连均不重复运行。外部 1Remote 请使用“启动1Remote多用户”。",
	},
	"启动会话程序": {
		ParamRequired:    true,
		ParamPlaceholder: `{"profileId":"RDP档案ID","actionId":"动作模板ID"}`,
		ParamFormat:      "JSON: profileId, actionId",
		ParamTip:         "选择要启动的 RDP 档案和会话动作模板；触发后后台异步执行。",
	},
	"注销RDP档案": {
		ParamRequired:    true,
		ParamPlaceholder: "选择 RDP 档案，或填写档案 ID、显示名称、Windows 用户名",
		ParamFormat:      "单个 RDP 档案 ID/显示名称/Windows 用户名",
		ParamExample:     "本地用户1",
		ParamTip:         "停止内置档案自动重连后注销 Windows 会话；外部 1Remote 请使用“注销1Remote多用户”。",
	},
	"注销1Remote多用户": {
		ParamRequired:    true,
		ParamPlaceholder: "多个用户名用英文横杠 - 分隔",
		ParamFormat:      "用户名A-用户名B",
		ParamExample:     "user1-user2",
		ParamTip:         "会按填写顺序查找会话并注销。",
	},
	"AI-微信": {
		ParamRequired:    true,
		ParamPlaceholder: "填写要发送给 AI 的提示词",
		ParamFormat:      "一段自然语言提示词",
		ParamExample:     "总结今天的运行状态，并给出异常提醒",
		ParamTip:         "AI 回复会发送到微信通知。",
	},
	"AI-TG": {
		ParamRequired:    true,
		ParamPlaceholder: "填写要发送给 AI 的提示词",
		ParamFormat:      "一段自然语言提示词",
		ParamExample:     "总结今天的运行状态，并给出异常提醒",
		ParamTip:         "AI 回复会发送到 TG 通知。",
	},
	"AI-飞书": {
		ParamRequired:    true,
		ParamPlaceholder: "填写要发送给 AI 的提示词",
		ParamFormat:      "一段自然语言提示词",
		ParamExample:     "总结今天的运行状态，并给出异常提醒",
		ParamTip:         "AI 回复会发送到飞书通知。",
	},
	"AI-OneBot": {
		ParamRequired:    true,
		ParamPlaceholder: "填写要发送给 AI 的提示词",
		ParamFormat:      "一段自然语言提示词",
		ParamExample:     "总结今天的运行状态，并给出异常提醒",
		ParamTip:         "AI 回复会发送到 OneBot 通知。",
	},
	// 四种规范参数在保存和运行时均完整校验。
	"版本更新": {
		ParamRequired:    true,
		ParamPlaceholder: "填写日期，可追加 更新、关机",
		ParamFormat:      "YYYY-MM-DD [更新] [关机]",
		ParamExample:     "2026-07-01 更新 关机",
		ParamTip:         "当天正常关闭原神和 BGI；更新失败记录错误，仍执行所选关机。过去日期顺延 42 天，未来日期保持不变。",
	},
	// 更新原神不需要安装目录，更新服务会自动读取默认配置。
	"更新原神": {
		ParamPlaceholder: "可选：通知 关机",
		ParamFormat:      "[通知] [关机]",
		ParamExample:     "通知 关机",
		ParamTip:         "自动读取默认配置执行原神更新；可选择发送结果通知和完成后关机。",
	},
	// 预下载任务沿用原神更新任务的通知与关机选项。
	genshinPreloadTaskName: {
		ParamPlaceholder: "可选：通知 关机",
		ParamFormat:      "[通知] [关机]",
		ParamExample:     "通知 关机",
		ParamTip:         "自动读取默认配置执行原神预下载；可选择发送结果通知和完成后关机。",
	},
	"检查画面变化": {
		ParamPlaceholder: "可留空；需要连带执行命令时用 - 分隔",
		ParamFormat:      "Bot 命令A-Bot 命令B",
		ParamExample:     "截图-电脑性能",
		ParamTip:         "会对比两次截图，画面没变化时发送通知并执行命令；命令可填“帮助”里列出的 Bot 指令。",
	},
	"Maa Pipeline": {
		ParamRequired:    true,
		ParamPlaceholder: "请在当前页面选择 Pipeline 和入口；仅外部目标模式需要选择窗口或设备",
		ParamFormat:      "推荐结构化 JSON；兼容旧格式：窗口标题|Pipeline文件|Entry（Entry 可省略）",
		ParamExample:     `{"controller":"win32","target":"微信","pipeline":"visual_pipeline","entry":"open_wechat"}`,
		ParamTip:         "包含“获取窗口”的桌面流程会自行管理目标；纯启动或纯流程控制脚本也不需要目标。旧任务仍兼容“窗口标题|Pipeline文件|Entry”。",
	},
	"更新aBgi": {
		ParamPlaceholder: "通常留空",
		ParamTip:         "触发后执行 aBgi 更新任务。",
	},
}

func GetTaskCronParamMeta(name string) TaskCronParamMeta {
	meta, ok := TaskCronParamMetas[name]
	if !ok {
		meta = TaskCronParamMeta{
			ParamPlaceholder: "通常留空",
			ParamTip:         "这个任务暂时没有额外参数说明。",
		}
	}
	meta.Name = name
	if meta.ParamPlaceholder == "" {
		if meta.ParamRequired {
			meta.ParamPlaceholder = "按下方格式填写任务参数"
		} else {
			meta.ParamPlaceholder = "通常留空"
		}
	}
	return meta
}

var Tm *TaskManager

var taskOneLong OneLong.OneLong
var AudioService control.Audio
var runMacroFunc = macro.Run
var startRDPProfileFunc = OneRemote.StartRDPProfile
var logoffRDPProfileFunc = OneRemote.LogoffRDPProfile
var quitProgramFunc = systray.Quit

const (
	screenChangeScreenshotPath        = "CronJt.jpg" // 定时画面检测使用独立的截图和基准文件。
	screenChangeCommandIntervalSecond = 2            // 无明显变化后执行配置命令的间隔秒数。
	bgiDesktopAvatarTaskName          = "启动BGI桌面分身"  // 凯瑟琳值班表中启动 BetterGI 桌面分身的任务名称。
)

func InitTaskCron() {
	// 通用回调没有任务身份，监控只允许值班表调度或按数据库 ID 立即执行。
	Task[aiMonitorTaskName] = func(string) { autoLog.Sugar.Warn("AI监控需要选择已保存的值班表任务") }
	// 到点时同步等待流程结束，再由统一调度器释放运行标记并处理一次性任务。
	Task[automationRuleTaskName] = func(data string) {
		run, err := prepareAutomationTask(data, "schedule")
		if err != nil {
			autoLog.Sugar.Warnf("值班表跳过自动化流程: trigger=schedule, %v", err)
			return
		}
		run()
	}
	//Task = make(map[string]func(string))
	Task["一条龙"] = func(data string) {
		triggerTime := time.Now()
		message := fmt.Sprintf("定时任务启动：一条龙-触发时间:%s 参数:[%s]", triggerTime.Format("15:04:05"), data)
		autoLog.Sugar.Info(message)

		// 定时任务触发后立即发送文字通知，避免被 BetterGI 启动检查的一分钟等待阻塞。
		go Notice.SentText(message, config.Cfg.Notice.Type)

		taskOneLong.OneLongTask(data)

		// BetterGI 启动检查完成后再截图，确保截图反映启动后的状态。
		go Notice.SendScreenshot()
	}
	Task["计划表(茶包)"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：计划表-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		taskOneLong.StartOneLongPlan(data)
	}

	Task["配置组"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：配置组-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		split := strings.Split(data, " ")
		taskTask.StartGroups(split)
	}
	Task["米游社签到"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：米游社签到-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		batchID, skipped, err := runMysSignInCron(data)
		if len(skipped) > 0 {
			autoLog.Sugar.Warnf("定时米游社签到跳过不可用账号: %s", strings.Join(skipped, "；"))
		}
		if err != nil {
			autoLog.Sugar.Errorf("定时米游社签到启动失败: %v", err)
		} else {
			autoLog.Sugar.Infof("定时米游社签到已启动: batch=%s", batchID)
		}
	}
	Task["关闭原神和关闭bgi"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：关闭原神和关闭bgi-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		control.CloseSoftware()
		control.CloseYuanShen()
	}
	// 注册使用群文件 DLL 启动 BetterGI 桌面分身的无参数任务。
	Task[bgiDesktopAvatarTaskName] = func(string) {
		autoLog.Sugar.Infof("定时任务启动：%s-现在时间:%s", bgiDesktopAvatarTaskName, time.Now().Format("15:04:05"))
		if err := startBgiDesktopAvatar(); err != nil {
			autoLog.Sugar.Errorf("%s失败: %v", bgiDesktopAvatarTaskName, err)
			go Notice.SentText(fmt.Sprintf("%s失败: %v", bgiDesktopAvatarTaskName, err), config.Cfg.Notice.Type)
			return
		}
		autoLog.Sugar.Info("BGI桌面分身已启动并连接")
	}
	Task["备份user"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：备份user-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		if err := runManagedLocalBGIBackup(); err != nil {
			autoLog.Sugar.Errorf("备份失败: %v", err)
			return
		}
		autoLog.Sugar.Info("备份成功")
	}
	// 注册按保留天数清理 BetterGI 日志的定时任务。
	Task[bgiLogCleanupTaskName] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：清理bgi日志-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		days, err := parseBGILogRetentionDays(data)
		if err != nil {
			autoLog.Sugar.Errorf("清理bgi日志参数错误: %v", err)
			return
		}
		if err := cleanBGILogFiles(days); err != nil {
			autoLog.Sugar.Errorf("清理bgi日志失败: %v", err)
		}
	}
	Task["备份ABGI"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：备份ABGI-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		if err := runManagedLocalABGIBackup(); err != nil {
			autoLog.Sugar.Errorf("ABGI备份失败: %v", err)
			return
		}
		autoLog.Sugar.Info("ABGI备份成功")
	}
	Task["定时关机"] = func(data string) {
		release, permitErr := maintenance.AcquirePowerAction()
		if permitErr != nil {
			autoLog.Sugar.Warnf("维护期间跳过定时任务: %v", permitErr)
			return
		}
		defer release()

		autoLog.Sugar.Infof("定时任务启动：定时关机-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		control.CloseSoftware()
		abgiObs.Shutdown()
		cmd := exec.Command("shutdown", "/s", "/t", "60")
		err := maintenance.SchedulePowerAction(cmd.Run)
		if err != nil {
			autoLog.Sugar.Errorf("定时任务启动：定时关机失败:[%s]", err)
		} else {
			autoLog.Sugar.Infof("定时任务启动：定时关机成功:[%s]", err)
		}
	}
	Task["定时重启"] = func(data string) {
		release, permitErr := maintenance.AcquirePowerAction()
		if permitErr != nil {
			autoLog.Sugar.Warnf("维护期间跳过定时任务: %v", permitErr)
			return
		}
		defer release()

		autoLog.Sugar.Infof("定时任务启动：定时重启-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		control.CloseSoftware()
		abgiObs.Shutdown()
		cmd := exec.Command("shutdown", "/r", "/t", "60")
		err := maintenance.SchedulePowerAction(cmd.Run)
		if err != nil {
			autoLog.Sugar.Errorf("定时任务启动：定时重启失败:[%s]", err)
		} else {
			autoLog.Sugar.Infof("定时任务启动：定时重启成功:[%s]", err)
		}
	}
	Task["退出程序"] = func(data string) {
		release, permitErr := maintenance.AcquirePowerAction()
		if permitErr != nil {
			autoLog.Sugar.Warnf("维护期间跳过定时任务: %v", permitErr)
			return
		}
		defer release()

		autoLog.Sugar.Infof("定时任务启动：退出程序-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		quitProgramFunc()
	}
	Task["狗粮联机上线"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：联系上线-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		abgiSSE.OnStart()
	}

	Task["狗粮联机调试上线"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：联系上线-调试-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		abgiSSE.OnStartDebug()
	}
	Task["联机下线"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：联机下线-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		abgiSSE.Close()
	}
	Task["联机更换房间"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：联机更换房间-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		data = strings.ReplaceAll(data, "ABGI启动更换房间：", "")
		split := strings.Split(data, "-")
		if len(split) == 2 {
			abgiSSE.ModifyRoom(split[0], split[1])
		} else {
			autoLog.Sugar.Errorf("更换房间参数错误")
		}
	}
	Task["电脑静音"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：电脑静音-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		AudioService.Mute()
	}
	Task["脚本自动更新"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：脚本自动更新-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		// 保留原定时任务名称，实际更新统一走新脚本屋压缩包服务。
		summary, err := warehouse.BatchUpdateNewScriptHouseScripts()
		if err != nil {
			autoLog.Sugar.Errorf("批量更新脚本失败: %v", err)
		} else {
			autoLog.Sugar.Infof("批量更新脚本完成: %s", summary.SummaryText())
			// 全量排班在所有脚本均无需更新时发送一条检查结果。
			if text := summary.NoticeText(false); text != "" {
				Notice.SentText(text, config.Cfg.Notice.Type)
			}
		}
	}
	Task["指定脚本更新"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：指定脚本更新-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		// 指定脚本仅在检测到新版本时更新，结果中会区分成功、跳过和失败。
		summary, err := warehouse.UpdateSelectedNewScriptHouseScripts(strings.Fields(data))
		if err != nil {
			autoLog.Sugar.Errorf("指定脚本更新失败: %v", err)
			return
		}
		// 指定排班使用统一的通知文案，逐项跳过和失败详情保留在日志里。
		autoLog.Sugar.Infof("指定脚本更新完成: %s", summary.SummaryText())
		if text := summary.NoticeText(true); text != "" {
			Notice.SentText(text, config.Cfg.Notice.Type)
		}

	}
	Task["启动脚本"] = func(data string) { // 注册按脚本管理昵称启动脚本的定时任务。
		nickname := strings.TrimSpace(data)                                                         // 清理昵称两侧空白并保留昵称中的空格。
		autoLog.Sugar.Infof("定时任务启动：启动脚本-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), nickname) // 记录触发时间和目标昵称。
		item, err := ScriptManagement.StartByNickname(nickname)                                     // 复用统一校验并异步启动已登记脚本。
		if err != nil {                                                                             // 记录空昵称、脚本不存在及启动失败的具体原因。
			autoLog.Sugar.Errorf("定时任务启动脚本[%s]失败: %v", nickname, err) // 将启动错误写入统一日志。
			return                                                    // 启动失败后结束当前任务。
		} // 结束启动错误处理。
		autoLog.Sugar.Infof("定时任务：脚本已启动[%s]", item.Nickname) // 记录进程已启动而非脚本已执行完毕。
	} // 结束脚本管理定时任务注册。
	Task["启动脚本队列"] = func(data string) { // 注册按持久化队列名称运行脚本的定时任务。
		name := strings.TrimSpace(data)                                                           // 清理队列名称两侧空白字符。
		autoLog.Sugar.Infof("定时任务启动：启动脚本队列-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), name) // 记录队列触发信息。
		if name == "" {                                                                           // 空队列名称无法定位持久化配置。
			autoLog.Sugar.Error("定时任务启动脚本队列失败: 队列名称不能为空") // 记录参数错误。
			return                                        // 结束无效任务执行。
		} // 结束空名称检查。
		status, err := ScriptManagement.StartQueueByName(name) // 复用脚本管理服务按名称启动队列。
		if err != nil {                                        // 队列不存在或启动失败时记录错误。
			autoLog.Sugar.Errorf("定时任务启动脚本队列[%s]失败: %v", name, err) // 记录底层错误。
			return                                                  // 结束失败任务执行。
		} // 结束队列启动错误处理。
		autoLog.Sugar.Infof("定时任务脚本队列[%s]已启动: %s", status.Name, status.ID) // 记录异步运行任务编号。
	} // 结束脚本队列定时任务注册。
	Task["启动bat脚本"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：启动bat脚本-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		taskTask.CallBat(data)
	}
	Task["今日配置组执行情况通知"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：今日配置组执行情况通知-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		bgiStatus.TodayGroupsInfo()
	}
	Task["每日汇报"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：每日汇报-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		bgiStatus.SendDailyReport()
	}
	Task["开始obs录制"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：开始obs录制-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		err := abgiObs.StartRecording()
		if err != nil {
			autoLog.Sugar.Errorf("启动obs失败: %v", err)
		}
	}
	Task["结束obs录制"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：结束obs录制-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		info := bgiStatus.GetStatusInfoSnapshot()
		_, err := abgiObs.StopRecording(info.Group)
		if err != nil {
			autoLog.Sugar.Errorf("结束obs录制失败: %v", err)
			return
		}
		autoLog.Sugar.Infof("结束obs录制成功,视频:" + info.Group)
	}
	Task["暂停obs录制"] = func(data string) {
		if err := abgiObs.PauseRecording(); err != nil {
			autoLog.Sugar.Errorf("暂停 OBS 录制失败: %v", err)
		}
	}
	Task["恢复obs录制"] = func(data string) {
		if err := abgiObs.ResumeRecording(); err != nil {
			autoLog.Sugar.Errorf("恢复 OBS 录制失败: %v", err)
		}
	}
	Task["分段obs录制"] = func(data string) {
		if err := abgiObs.SplitRecording(); err != nil {
			autoLog.Sugar.Errorf("OBS 分段录制失败: %v", err)
		}
	}
	Task["添加obs章节"] = func(data string) {
		if err := abgiObs.CreateRecordChapter(data); err != nil {
			autoLog.Sugar.Errorf("添加 OBS 章节失败: %v", err)
		}
	}
	Task["保存obs回放缓存"] = func(data string) {
		name := strings.TrimSpace(data)
		if name == "" {
			name = "定时回放"
		}
		if _, err := abgiObs.SaveReplayBufferFile(name); err != nil {
			autoLog.Sugar.Errorf("保存 OBS 回放缓存失败: %v", err)
		}
	}
	Task["开始obs推流"] = func(data string) {
		if err := abgiObs.StartStream(); err != nil {
			autoLog.Sugar.Errorf("开始 OBS 推流失败: %v", err)
		}
	}
	Task["结束obs推流"] = func(data string) {
		if err := abgiObs.StopStream(); err != nil {
			autoLog.Sugar.Errorf("结束 OBS 推流失败: %v", err)
		}
	}
	Task["切换obs场景"] = func(data string) {
		if err := abgiObs.SetProgramScene(data); err != nil {
			autoLog.Sugar.Errorf("切换 OBS 场景失败: %v", err)
		}
	}
	Task["设置obs来源显隐"] = func(data string) {
		if err := runOBSSceneItemTask(data); err != nil {
			autoLog.Sugar.Errorf("设置 OBS 来源显隐失败: %v", err)
		}
	}
	Task["设置obs输入静音"] = func(data string) {
		if err := runOBSInputMuteTask(data); err != nil {
			autoLog.Sugar.Errorf("设置 OBS 输入静音失败: %v", err)
		}
	}
	Task["设置obs输入音量"] = func(data string) {
		if err := runOBSInputVolumeTask(data); err != nil {
			autoLog.Sugar.Errorf("设置 OBS 输入音量失败: %v", err)
		}
	}
	Task["保存obs来源截图"] = func(data string) {
		if err := runOBSScreenshotTask(data); err != nil {
			autoLog.Sugar.Errorf("保存 OBS 来源截图失败: %v", err)
		}
	}
	Task["删除obs视频"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：删除obs视频-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		//转成数字
		num, err := strconv.Atoi(data)
		if err != nil {
			autoLog.Sugar.Errorf("删除obs视频失败: %v", err)
			return
		}
		err = abgiObs.DeleteVideosByAge(num)
		if err != nil {
			autoLog.Sugar.Errorf("删除obs视频失败: %v", err)
		}
	}
	Task["键鼠操作"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：键鼠操作-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		control.MouseAndKeyboardClicks(data)
	}
	Task["运行宏"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：运行宏-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		status, err := runMacroFunc(data)
		if err != nil {
			autoLog.Sugar.Errorf("定时任务启动：运行宏失败: %v", err)
			return
		}
		autoLog.Sugar.Infof("定时任务启动：运行宏已完成: %s", status.MacroName)
	}
	Task["关闭obs"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：关闭obs-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		abgiObs.Shutdown()
	}
	Task["开启obs回放缓存"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：开启obs回放缓存-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		err := abgiObs.StartReplayBuffer()
		if err != nil {
			autoLog.Sugar.Errorf("开启obs回放缓存失败: %v", err)
		}
	}
	Task["关闭obs回放缓存"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：关闭obs回放缓存-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		err := abgiObs.StopReplayBuffer()
		if err != nil {
			autoLog.Sugar.Errorf("关闭obs回放缓存失败: %v", err)
		}
	}
	Task["一条龙全部开启/关闭"] = func(data string) {
		//备份
		if err := runManagedLocalBGIBackup(); err != nil {
			autoLog.Sugar.Errorf("备份失败: %v", err)
			return
		}
		autoLog.Sugar.Info("备份成功")

		autoLog.Sugar.Infof("定时任务启动：一条龙全部开启/关闭-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		split := strings.Split(data, "-")
		if len(split) == 2 {
			bgiStatus.SetOneDragonAllStatus(split[0]+".json", split[1] == "开启")
			autoLog.Sugar.Infof("一条龙全部开启/关闭成功")
		} else {
			autoLog.Sugar.Errorf("一条龙全部开启/关闭参数错误")
		}

	}
	Task["一条龙配置组开启/关闭"] = func(data string) {
		request, err := parseOneDragonGroupStatusCronData(data)
		if err != nil {
			autoLog.Sugar.Errorf("一条龙配置组开启/关闭参数错误: %v", err)
			return
		}
		// 修改前备份 User 目录，避免定时任务误操作后无法恢复。
		if err := runManagedLocalBGIBackup(); err != nil {
			autoLog.Sugar.Errorf("一条龙配置组状态修改前备份失败: %v", err)
			return
		}
		if err := bgiStatus.SetOneDragonGroupsStatus(request.Config+".json", request.Groups, *request.Enabled); err != nil {
			autoLog.Sugar.Errorf("一条龙配置组状态修改失败: %v", err)
			return
		}
		autoLog.Sugar.Infof("一条龙配置组开启/关闭成功: 一条龙=%s 配置组=%v 状态=%t", request.Config, request.Groups, *request.Enabled)
	}
	Task["启动RDP档案"] = func(data string) {
		reference := strings.TrimSpace(data)
		autoLog.Sugar.Infof("定时任务启动：启动RDP档案-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), reference)
		if reference == "" {
			autoLog.Sugar.Errorf("启动RDP档案失败: 档案引用为空")
			return
		}
		if err := startRDPProfileFunc(reference); err != nil {
			autoLog.Sugar.Errorf("定时任务启动RDP档案失败: %v", err)
		}
	}
	Task["启动会话程序"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：启动会话程序-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		run, err := SessionActions.EnqueueFromData(context.Background(), data, "task-cron")
		if errors.Is(err, SessionActions.ErrAlreadyRunning) {
			// A duplicate request points at the existing run. It is accepted as
			// an idempotent trigger and should not be reported as a launch failure.
			autoLog.Sugar.Infof("定时任务启动会话程序已在运行: run=%s profile=%s action=%s", run.ID, run.ProfileID, run.ActionID)
			return
		}
		if err != nil {
			autoLog.Sugar.Errorf("定时任务启动会话程序失败: %v", err)
			return
		}
		autoLog.Sugar.Infof("定时任务启动会话程序已受理: run=%s profile=%s action=%s", run.ID, run.ProfileID, run.ActionID)
	}
	Task["注销RDP档案"] = func(data string) {
		reference := strings.TrimSpace(data)
		autoLog.Sugar.Infof("定时任务启动：注销RDP档案-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), reference)
		if reference == "" {
			autoLog.Sugar.Errorf("注销RDP档案失败: 档案引用为空")
			return
		}
		if err := logoffRDPProfileFunc(reference); err != nil {
			autoLog.Sugar.Errorf("定时任务注销RDP档案失败: %v", err)
		}
	}
	Task["启动1Remote多用户"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：启动1Remote多用户-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		if data == "" {
			autoLog.Sugar.Errorf("启动1Remote多用户失败: 参数为空")
			return
		}
		split := strings.Split(data, "-")
		for _, s := range split {
			err := OneRemote.StartOneRemoteUser(s)
			if err != nil {
				autoLog.Sugar.Errorf("定时任务启动：启动1Remote多用户结果: %v", err)
			}
			//暂停2秒
			time.Sleep(2 * time.Second)
		}
	}
	Task["注销1Remote多用户"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：注销1Remote多用户-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		if data == "" {
			autoLog.Sugar.Errorf("启动1Remote多用户失败: 参数为空")
			return
		}
		split := strings.Split(data, "-")
		for _, s := range split {
			if err := OneRemote.LogoffOneRemoteUser(strings.TrimSpace(s)); err != nil {
				autoLog.Sugar.Errorf("注销1Remote多用户失败结果: %v", err)
				return
			}
			//暂停2秒
			time.Sleep(2 * time.Second)
		}
	}
	Task["AI-微信"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：AI-微信-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		conversation, err := abgiAi.JsConversation(data)
		if err != nil {
			autoLog.Sugar.Errorf("ai定时错误: %v", err)
			Notice.SentText(fmt.Sprintf("ai定时错误: %v", err), "Wechat")
			return
		}
		Notice.SentText(conversation, "Wechat")
	}
	Task["AI-TG"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：AI-TG-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		conversation, err := abgiAi.JsConversation(data)
		if err != nil {
			autoLog.Sugar.Errorf("ai定时错误: %v", err)
			Notice.SentText(fmt.Sprintf("ai定时错误: %v", err), "TG")
			return
		}
		Notice.SentText(conversation, "TG")
	}
	Task["AI-飞书"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：AI-FeiShu-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		conversation, err := abgiAi.JsConversation(data)
		if err != nil {
			autoLog.Sugar.Errorf("ai定时错误: %v", err)
			Notice.SentText(fmt.Sprintf("ai定时错误: %v", err), "FeiShu")
			return
		}
		Notice.SentText(conversation, "FeiShu")
	}
	Task["AI-OneBot"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：AI-OneBot-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		conversation, err := abgiAi.JsConversation(data)
		if err != nil {
			autoLog.Sugar.Errorf("ai定时错误: %v", err)
			Notice.SentText(fmt.Sprintf("ai定时错误: %v", err), "OneBot")
			return
		}
		Notice.SentText(conversation, "OneBot")
	}
	Task["版本更新"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：版本更新-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		if Tm == nil {
			autoLog.Sugar.Errorf("定时任务启动：版本更新失败: TaskManager 未初始化")
			return
		}
		if err := Tm.processVersionUpdateData(data, time.Now(), nil); err != nil {
			autoLog.Sugar.Errorf("定时任务启动：版本更新失败: %v", err)
		}
	}
	Task[genshinUpdateTaskName] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：更新原神-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		runGenshinUpdateTask(data)
	}
	Task[genshinPreloadTaskName] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：预下载原神-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		runGenshinPreloadTask(data)
	}
	Task["检查画面变化"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：检查画面变化-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		if err := runScreenChangeTask(data); err != nil {
			autoLog.Sugar.Errorf("定时任务启动：检查画面变化失败: %v", err)
		}
	}
	Task["Maa Pipeline"] = func(data string) {
		autoLog.Sugar.Infof("定时任务启动：Maa Pipeline-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		result, err := RunMaaPipeline(data)
		if err != nil {
			autoLog.Sugar.Errorf("定时任务启动：Maa Pipeline 执行失败: %v", err)
			return
		}
		autoLog.Sugar.Infof("定时任务启动：Maa Pipeline 执行完成: %s", result)
	}
	Task["更新aBgi"] = func(data string) {

	}

}

// getLastPath 返回上一张图片的备份路径，如 jt.jpg -> jtLast.jpg
func getLastPath(path string) string {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	return base + "Last" + ext
}

type maaPipelineCronConfig struct {
	Controller   string
	WindowName   string
	AdbAddress   string
	AdbPath      string
	AgentPath    string
	PipelineName string
	Entry        string
}

func (cfg maaPipelineCronConfig) target() string {
	if cfg.Controller == "adb" {
		return cfg.AdbAddress
	}
	return cfg.WindowName
}

// RunMaaPipeline 使用定时任务的同一套参数规则同步执行 Maa Pipeline。
func RunMaaPipeline(data string) (string, error) {
	runConfig, err := parseMaaPipelineCronConfig(data)
	if err != nil {
		return "", fmt.Errorf("Maa Pipeline 参数错误: %w", err)
	}
	return runMaaPipelineConfig(runConfig)
}

// QueueMaaPipeline 在校验参数后提交后台执行，避免日志读取循环被长时间阻塞。
func QueueMaaPipeline(data string) (string, error) {
	runConfig, err := parseMaaPipelineCronConfig(data)
	if err != nil {
		return "", fmt.Errorf("Maa Pipeline 参数错误: %w", err)
	}

	description := formatMaaPipelineRunConfig(runConfig)
	go func(cfg maaPipelineCronConfig) {
		defer func() {
			if recovered := recover(); recovered != nil {
				autoLog.Sugar.Errorf("日志自动化 Maa Pipeline 异常: %v", recovered)
			}
		}()
		result, runErr := runMaaPipelineConfig(cfg)
		if runErr != nil {
			autoLog.Sugar.Errorf("日志自动化 Maa Pipeline 执行失败: %v", runErr)
			return
		}
		autoLog.Sugar.Infof("日志自动化 Maa Pipeline 执行完成: %s", result)
	}(runConfig)
	return "Maa Pipeline 已提交后台执行: " + description, nil
}

func runMaaPipelineConfig(runConfig maaPipelineCronConfig) (string, error) {
	result, err := MaaRuntime.RunPipelineWithConfig(MaaRuntime.PipelineRunConfig{
		Controller:   runConfig.Controller,
		WindowName:   runConfig.WindowName,
		AdbAddress:   runConfig.AdbAddress,
		AdbPath:      runConfig.AdbPath,
		AgentPath:    runConfig.AgentPath,
		PipelineName: runConfig.PipelineName,
		Entry:        runConfig.Entry,
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s result=%v", formatMaaPipelineRunConfig(runConfig), result), nil
}

func formatMaaPipelineRunConfig(runConfig maaPipelineCronConfig) string {
	entry := runConfig.Entry
	if entry == "" {
		entry = "自动入口"
	}
	target := runConfig.target()
	if target == "" {
		target = "无需目标"
	}
	return fmt.Sprintf("controller=%s target=%s pipeline=%s entry=%s", runConfig.Controller, target, runConfig.PipelineName, entry)
}

func parseMaaPipelineCronConfig(data string) (maaPipelineCronConfig, error) {
	data = strings.TrimSpace(data)
	if data == "" {
		return maaPipelineCronConfig{}, fmt.Errorf("参数不能为空")
	}

	// 新版支持 JSON 结构化配置，同时保留旧的“窗口|Pipeline|Entry”格式。
	if strings.HasPrefix(data, "{") {
		var raw struct {
			Window     string `json:"window"`
			WindowName string `json:"windowName"`
			Target     string `json:"target"`
			TargetType string `json:"targetType"`
			Controller string `json:"controller"`
			Pipeline   string `json:"pipeline"`
			File       string `json:"file"`
			Entry      string `json:"entry"`
			AdbAddress string `json:"adbAddress"`
			AdbPath    string `json:"adbPath"`
			AgentPath  string `json:"agentPath"`
		}
		if err := json.Unmarshal([]byte(data), &raw); err != nil {
			return maaPipelineCronConfig{}, fmt.Errorf("Maa Pipeline JSON 参数格式错误: %w", err)
		}
		controller := strings.ToLower(strings.TrimSpace(raw.Controller))
		if controller == "" {
			controller = strings.ToLower(strings.TrimSpace(raw.TargetType))
		}
		if controller == "" {
			// 兼容只保存 adbAddress、没有 controller 的早期结构化任务。
			if strings.TrimSpace(raw.AdbAddress) != "" {
				controller = "adb"
			} else {
				controller = "win32"
			}
		}
		cfg := maaPipelineCronConfig{
			Controller:   controller,
			WindowName:   firstMaaCronValue(raw.WindowName, raw.Window, raw.Target),
			AdbAddress:   firstMaaCronValue(raw.AdbAddress, raw.Target),
			AdbPath:      strings.TrimSpace(raw.AdbPath),
			AgentPath:    strings.TrimSpace(raw.AgentPath),
			PipelineName: firstMaaCronValue(raw.Pipeline, raw.File),
			Entry:        strings.TrimSpace(raw.Entry),
		}
		if cfg.Controller != "win32" && cfg.Controller != "adb" {
			return maaPipelineCronConfig{}, fmt.Errorf("不支持的 Maa controller: %s", cfg.Controller)
		}
		if cfg.PipelineName == "" {
			return maaPipelineCronConfig{}, fmt.Errorf("结构化参数至少需要 pipeline/file")
		}
		return cfg, nil
	}

	if strings.Contains(data, "|") {
		parts := strings.Split(data, "|")
		if len(parts) < 2 || len(parts) > 3 {
			return maaPipelineCronConfig{}, fmt.Errorf("格式应为 窗口标题|Pipeline文件|Entry，Entry 可省略")
		}
		windowName := strings.TrimSpace(parts[0])
		pipelineName := strings.TrimSpace(parts[1])
		entry := ""
		if len(parts) == 3 {
			entry = strings.TrimSpace(parts[2])
		}
		if pipelineName == "" {
			return maaPipelineCronConfig{}, fmt.Errorf("Pipeline 文件不能为空")
		}
		// 空窗口占位用于流程内自行获取窗口或完全无需目标的 Pipeline。
		return maaPipelineCronConfig{Controller: "win32", WindowName: windowName, PipelineName: pipelineName, Entry: entry}, nil
	}

	var parts []string
	switch {
	case strings.Contains(data, "，"):
		parts = strings.Split(strings.ReplaceAll(data, "，", ","), ",")
	case strings.Contains(data, ","):
		parts = strings.Split(data, ",")
	default:
		parts = strings.Fields(data)
	}

	cleaned := make([]string, 0, len(parts))
	for _, part := range parts {
		if value := strings.TrimSpace(part); value != "" {
			cleaned = append(cleaned, value)
		}
	}
	if len(cleaned) < 2 || len(cleaned) > 3 {
		return maaPipelineCronConfig{}, fmt.Errorf("格式应为 窗口标题|Pipeline文件|Entry，Entry 可省略")
	}
	entry := ""
	if len(cleaned) == 3 {
		entry = cleaned[2]
	}
	return maaPipelineCronConfig{Controller: "win32", WindowName: cleaned[0], PipelineName: cleaned[1], Entry: entry}, nil
}

func firstMaaCronValue(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func parseMaaPipelineCronParam(data string) (string, string, string, error) {
	cfg, err := parseMaaPipelineCronConfig(data)
	if err != nil {
		return "", "", "", err
	}
	return cfg.target(), cfg.PipelineName, cfg.Entry, nil
}

func runScreenChangeTask(data string) error {
	currentPath := screenChangeScreenshotPath
	lastPath := getLastPath(currentPath)

	if err := control.ScreenShot(currentPath); err != nil {
		return fmt.Errorf("截图失败: %w", err)
	}

	if _, err := os.Stat(lastPath); err != nil {
		if os.IsNotExist(err) {
			if err := replaceScreenChangeSnapshot(currentPath, lastPath); err != nil {
				return fmt.Errorf("保存首次基准截图失败: %w", err)
			}
			autoLog.Sugar.Infof("定时任务启动：检查画面变化-首次运行，已保存基准截图:%s", lastPath)
			return nil
		}
		_ = os.Remove(currentPath)
		return fmt.Errorf("读取基准截图失败: %w", err)
	}

	result, err := Notice.CompareSimilarity(lastPath, currentPath) // 与通知入口使用相同的游戏主体结构判断规则。
	if err != nil {
		if replaceErr := replaceScreenChangeSnapshot(currentPath, lastPath); replaceErr != nil {
			return fmt.Errorf("对比截图失败:%w，重置基准截图失败:%v", err, replaceErr)
		}
		return fmt.Errorf("对比截图失败，已用当前截图重置基准: %w", err)
	}

	if !result.Changed { // 只有成功比较且游戏主体未发生有效变化时才允许提醒和执行配置命令。
		msg := "通知-与上次截图相比未检测到游戏主体有效变化，请检查是否停滞"      // 两张截图提示主体停滞，不直接断言系统卡死。
		autoLog.Sugar.Infof("%s，%s", msg, result)    // 记录主体结构相似度及有效变化区域比例。
		Notice.SentText(msg, config.Cfg.Notice.Type) // 保持原有无明显变化时的通知行为。
		runScreenChangeCommands(data)                // 保持用户配置的后续命令，仅在有效检测后执行。
	} else { // 检测到主体场景或关键界面变化时只记录检测结果。
		autoLog.Sugar.Infof("通知-检测到游戏主体有效变化，%s", result) // 不再把光照、日志和截图尺寸变化当作游戏推进。
	} // 结束画面变化结果处理。

	if err := replaceScreenChangeSnapshot(currentPath, lastPath); err != nil {
		return fmt.Errorf("更新基准截图失败: %w", err)
	}
	return nil
}

func replaceScreenChangeSnapshot(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}

	if err := os.Remove(dst); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Rename(src, dst)
}

func runScreenChangeCommands(data string) {
	commands := parseScreenChangeCommands(data)
	if len(commands) == 0 {
		return
	}

	go func() {
		for _, command := range commands {
			result := AbgiBot.BotCommand(command)
			msg := fmt.Sprintf("定时任务启动：检查画面变化-执行命令[%s]结果: %s", command, result)
			autoLog.Sugar.Info(msg)
			Notice.SentText(msg, config.Cfg.Notice.Type)
			time.Sleep(screenChangeCommandIntervalSecond * time.Second)
		}
	}()
}

func parseScreenChangeCommands(data string) []string {
	var commands []string
	for _, item := range strings.Split(data, "-") {
		command := strings.TrimSpace(item)
		if command == "" {
			continue
		}
		commands = append(commands, command)
	}
	return commands
}

type oneDragonGroupStatusCronData struct {
	Config  string   `json:"config"`
	Groups  []string `json:"groups"`
	Enabled *bool    `json:"enabled"`
	Action  string   `json:"action"`
}

// parseOneDragonGroupStatusCronData 解析配置组状态定时任务的结构化参数。
func parseOneDragonGroupStatusCronData(data string) (oneDragonGroupStatusCronData, error) {
	var result oneDragonGroupStatusCronData
	if err := json.Unmarshal([]byte(strings.TrimSpace(data)), &result); err != nil {
		return result, fmt.Errorf("参数必须是合法 JSON")
	}
	result.Config = strings.TrimSpace(result.Config)
	if result.Config == "" {
		return result, fmt.Errorf("一条龙名称不能为空")
	}
	if result.Enabled == nil {
		switch strings.TrimSpace(result.Action) {
		case "开启", "打开", "enable", "enabled":
			value := true
			result.Enabled = &value
		case "关闭", "禁用", "disable", "disabled":
			value := false
			result.Enabled = &value
		default:
			return result, fmt.Errorf("必须指定 enabled 或 action")
		}
	}
	seen := make(map[string]struct{}, len(result.Groups))
	groups := make([]string, 0, len(result.Groups))
	for _, group := range result.Groups {
		group = strings.TrimSpace(group)
		if group == "" {
			continue
		}
		if _, exists := seen[group]; exists {
			continue
		}
		seen[group] = struct{}{}
		groups = append(groups, group)
	}
	if len(groups) == 0 {
		return result, fmt.Errorf("至少选择一个配置组")
	}
	result.Groups = groups
	return result, nil
}

// 数据库任务初始化；恢复失败时返回错误，避免上层继续启动半初始化调度器。
func TmStart() error {
	manager, err := NewTaskManager(models.DB)
	if err != nil {
		return err
	}
	// 从数据库恢复任务
	if err := manager.loadTasksFromDB(); err != nil {
		manager.Stop() // 恢复失败也释放尚未启动的调度器。
		autoLog.Sugar.Errorf("定时任务恢复失败: %v", err)
		return fmt.Errorf("定时任务恢复失败: %w", err)
	}
	Tm = manager // 完成恢复后才发布可用管理器。
	manager.Start()
	return nil
}
