package zzz // 定义独立的一条龙运行服务。

import ( // 引入服务生命周期及持久化工具。
	"encoding/json"          // 编解码独立保存的配置和运行记录。
	"errors"                 // 构造可读的操作错误。
	"fmt"                    // 格式化运行结果。
	"github.com/google/uuid" // 生成独立运行编号。
	"io"                     // 接收启动器输出。
	"maps"                   // 比较日志偏移以减少无变化的数据库写入。
	"path/filepath"          // 构造官方启动器路径。
	"reflect"                // 比较有界日志检查点中的内容指纹。
	"strings"                // 处理输出行和空白。
	"sync"                   // 串行保护配置及运行状态。
	"time"                   // 管理监控轮询及时间戳。
) // 结束依赖声明。

const configKey = "zzz_one_dragon_config_v1" // 独立配置的数据库键。
const runKey = "zzz_one_dragon_run_v1"       // 最近受管运行的数据库键。
const skipKey = "zzz_one_dragon_skip_v1"     // 最近被跳过的定时运行键。
const maxLogEntries = 1500                   // 限制运行日志在内存和数据库中的数量。

type Store interface { // 定义可替换的存储边界以隔离测试与真实数据库。
	Load(string) (string, error) // 读取独立键，缺失时返回空串。
	Save(string, string) error   // 原子保存一个独立键的完整值。
} // 结束存储边界定义。

type processHooks struct { // 定义可替换的操作系统边界。
	admin     func() error                                                                 // 检查当前服务权限。
	conflicts func(string) error                                                           // 检查同会话中的运行冲突。
	launch    func(string, string, []string, io.Writer, io.Writer) (managedProcess, error) // 启动受管程序。
	alive     func(ProcessIdentity) (bool, error)                                          // 核对原受管进程是否仍然存活。
	stop      func(ProcessIdentity) error                                                  // 仅停止身份匹配的受管程序。
} // 结束操作系统边界定义。

type Service struct { // 管理单个安装目录的一次运行及其恢复。
	mu              sync.Mutex     // 保护配置、运行记录和关闭状态。
	store           Store          // 独立配置存储。
	notify          func(string)   // 注入已有通知渠道，测试时使用替身。
	hooks           processHooks   // 受管进程操作边界。
	config          Config         // 当前已保存配置。
	run             *RunRecord     // 最近一次受管运行。
	done            chan struct{}  // 通知监控退出而不主动终止游戏流程。
	wg              sync.WaitGroup // 等待监控保存退出时的最终快照。
	closed          bool           // 防止退出时继续发起运行。
	storageError    string         // 暴露最新的持久化错误。
	persistedCursor uint64         // 记录已持久化的日志游标以避免空轮询写入。
	monitoring      string         // 防止重复恢复同一运行的监控协程。
} // 结束运行服务定义。

func NewService(store Store, notify func(string)) (*Service, error) { // 加载独立配置并恢复已有运行监控。
	s := &Service{store: store, notify: notify, config: Config{Notify: true, InstanceIDs: []int{}}, done: make(chan struct{})}                          // 默认启用现有渠道通知。
	s.hooks = processHooks{admin: ensureAdministrator, conflicts: checkProcessConflicts, launch: launchProcess, alive: processAlive, stop: stopProcess} // 安装真实进程适配器。
	if err := s.load(configKey, &s.config); err != nil {                                                                                                // 检查当前条件并执行对应的处理分支。
		return nil, fmt.Errorf("读取 ZZZ 配置失败：%w", err) // 返回当前操作的结果或错误。
	} // 损坏配置不覆盖为默认值。
	if err := s.load(runKey, &s.run); err != nil { // 检查当前条件并执行对应的处理分支。
		return nil, fmt.Errorf("读取 ZZZ 运行记录失败：%w", err) // 返回当前操作的结果或错误。
	} // 保留无法读取的运行证据。
	if s.run != nil { // 检查当前条件并执行对应的处理分支。
		s.persistedCursor = s.run.LogCursor // 维护本轮受管进程及日志的状态。
	} // 恢复已成功保存的日志边界。
	return s, nil // 恢复动作由显式初始化入口调用以便安全测试。
} // 结束服务创建。

func (s *Service) load(key string, target any) error { // 读取可选的独立存储项。
	value, err := s.store.Load(key) // 使用注入存储读取数据。
	if err != nil {                 // 检查当前条件并执行对应的处理分支。
		return err // 返回当前操作的结果或错误。
	} // 传递真实存储错误。
	if strings.TrimSpace(value) == "" { // 检查当前条件并执行对应的处理分支。
		return nil // 返回当前操作的结果或错误。
	} // 首次使用时沿用默认值。
	return json.Unmarshal([]byte(value), target) // 检查保存的 JSON 是否完整。
} // 结束独立存储读取。

func (s *Service) saveLocked(key string, value any) error { // 在服务锁内保存一致的数据快照。
	data, err := json.Marshal(value) // 编码待保存状态。
	if err == nil {                  // 检查当前条件并执行对应的处理分支。
		err = s.store.Save(key, string(data)) // 完成当前步骤的数据处理。
	} // 仅保存成功编码的数据。
	if err != nil { // 检查当前条件并执行对应的处理分支。
		s.storageError = "ZZZ 状态保存失败：" + err.Error() // 完成当前步骤的数据处理。
		return err                                   // 返回当前操作的结果或错误。
	} // 向状态接口保留错误信息。
	s.storageError = ""                // 成功保存后清除旧错误。
	if key == runKey && s.run != nil { // 检查当前条件并执行对应的处理分支。
		s.persistedCursor = s.run.LogCursor // 维护本轮受管进程及日志的状态。
	} // 跟踪当前运行最后成功持久化的位置。
	return nil // 返回保存成功。
} // 结束一致快照保存。

func (s *Service) Config() Config { // 返回可安全交给调用方的配置副本。
	s.mu.Lock()                                           // 防止读取时配置被修改。
	defer s.mu.Unlock()                                   // 完成后释放服务锁。
	cfg := s.config                                       // 复制配置字段。
	cfg.InstanceIDs = append([]int{}, cfg.InstanceIDs...) // 隔离实例列表的底层数组。
	return cfg                                            // 返回配置副本。
} // 结束配置查询。

func (s *Service) SaveConfig(cfg Config) (Config, error) { // 校验安装环境后保存模块设置。
	s.mu.Lock()         // 与启动和停止操作串行执行。
	defer s.mu.Unlock() // 返回前释放服务锁。
	if s.closed {       // 检查当前条件并执行对应的处理分支。
		return Config{}, errors.New("ZZZ 模块正在退出") // 返回当前操作的结果或错误。
	} // 拒绝退出中的修改。
	if s.run != nil && isBusy(s.run.Status) { // 检查当前条件并执行对应的处理分支。
		return Config{}, errors.New("请先结束当前 ZZZ 运行再修改配置") // 返回当前操作的结果或错误。
	} // 防止运行目录中途发生变化。
	detection, err := detectInstallation(cfg.InstallDir, cfg.Launcher) // 校验官方安装和账号配置。
	if err != nil {                                                    // 检查当前条件并执行对应的处理分支。
		return Config{}, err // 返回当前操作的结果或错误。
	} // 不保存无法使用的安装目录。
	options, err := validateRunOptions(cfg.options(), detection.Instances) // 检查默认账号选择。
	if err != nil {                                                        // 检查当前条件并执行对应的处理分支。
		return Config{}, err // 返回当前操作的结果或错误。
	} // 不保存不存在的实例。
	cfg.InstallDir = detection.InstallDir                // 使用规范化后的安装目录。
	cfg.InstanceIDs = options.InstanceIDs                // 保存去重后的实例编号。
	if err := s.saveLocked(configKey, cfg); err != nil { // 检查当前条件并执行对应的处理分支。
		return Config{}, err // 返回当前操作的结果或错误。
	} // 持久化成功后才更新运行配置。
	s.config = cfg  // 原子替换当前配置。
	return cfg, nil // 返回保存后的配置。
} // 结束配置保存。

func cloneRun(record *RunRecord, withLogs bool) *RunRecord { // 复制运行状态避免向调用方暴露内部切片。
	if record == nil { // 检查当前条件并执行对应的处理分支。
		return nil // 返回当前操作的结果或错误。
	} // 尚未运行时保持空记录。
	result := *record                                                           // 复制普通字段。
	result.Options.InstanceIDs = append([]int{}, record.Options.InstanceIDs...) // 复制本轮实例选择。
	result.FailedTasks = append([]TaskFailure{}, record.FailedTasks...)         // 复制失败任务列表。
	result.Logs = nil                                                           // 普通状态响应不传输完整日志。
	result.LogCheckpoints = nil                                                 // 文件身份仅供内部恢复使用。
	result.LogOffsets = nil                                                     // 日志偏移仅供内部恢复使用。
	if withLogs {                                                               // 检查当前条件并执行对应的处理分支。
		result.Logs = append([]LogEntry{}, record.Logs...) // 完成当前步骤的数据处理。
	} // 按需复制有界日志。
	return &result // 返回独立快照。
} // 结束运行状态复制。

func (s *Service) Status() (bool, *RunRecord, string) { // 查询当前忙碌状态及最近运行。
	s.mu.Lock()                                                                         // 与后台日志和进程监控保持一致。
	defer s.mu.Unlock()                                                                 // 查询完成后释放服务锁。
	return s.run != nil && isBusy(s.run.Status), cloneRun(s.run, false), s.storageError // 单次查询返回一致快照。
} // 结束状态查询。

func (s *Service) Start(options *RunOptions, source string) (*RunRecord, error) { // 使用相同流程处理手动和定时启动。
	s.mu.Lock()         // 保证并发请求最多启动一个进程。
	defer s.mu.Unlock() // 完成启动接收后释放服务锁。
	if s.closed {       // 检查当前条件并执行对应的处理分支。
		return nil, errors.New("ZZZ 模块正在退出") // 返回当前操作的结果或错误。
	} // 不在退出阶段拉起新程序。
	if s.run != nil && isBusy(s.run.Status) { // 检查当前条件并执行对应的处理分支。
		return nil, errors.New("ZZZ 一条龙已有运行，请等待结束") // 返回当前操作的结果或错误。
	} // 保留现有受管运行。
	detection, err := detectInstallation(s.config.InstallDir, s.config.Launcher) // 每次启动重新校验安装状态。
	if err != nil {                                                              // 检查当前条件并执行对应的处理分支。
		return nil, err // 返回当前操作的结果或错误。
	} // 拒绝已移动或损坏的安装。
	selected := s.config.options() // 未传选项时使用当前默认配置。
	if options != nil {            // 检查当前条件并执行对应的处理分支。
		selected = *options // 处理当前到达的异步事件。
	} // 显式本次选项覆盖默认选项。
	selected, err = validateRunOptions(selected, detection.Instances) // 再次检查可能已被官方删除的账号。
	if err != nil {                                                   // 检查当前条件并执行对应的处理分支。
		return nil, err // 返回当前操作的结果或错误。
	} // 拒绝无效账号或运行参数。
	if err := s.hooks.admin(); err != nil { // 检查当前条件并执行对应的处理分支。
		return nil, err // 返回当前操作的结果或错误。
	} // 避免上游提权脱离导致 PID 无法跟踪。
	if err := s.hooks.conflicts(detection.InstallDir); err != nil { // 检查当前条件并执行对应的处理分支。
		return nil, err // 返回当前操作的结果或错误。
	} // 拒绝 BGI 和同目录 ZZZ 冲突。
	reader, err := initializeLogReader(detection.InstallDir, nil) // 在启动前记录官方日志末尾。
	if err != nil {                                               // 检查当前条件并执行对应的处理分支。
		return nil, err // 返回当前操作的结果或错误。
	} // 无法界定本轮日志时拒绝启动。
	previous := s.run                                                                                                                                                                                                                                                                                                                                              // 保留上一次记录以便启动登记失败时回滚内存状态。
	s.run = &RunRecord{ID: uuid.NewString(), Status: "starting", Source: source, StartedAt: time.Now(), InstallDir: detection.InstallDir, Launcher: detection.Launcher, Options: selected, Notify: s.config.Notify, FailedTasks: []TaskFailure{}, Logs: []LogEntry{}, LogOffsets: reader.Offsets(), LogCheckpoints: reader.Checkpoints(), Message: "正在启动 ZZZ 一条龙"} // 保存不可变的本轮运行条件。
	if err := s.saveLocked(runKey, s.run); err != nil {                                                                                                                                                                                                                                                                                                            // 检查当前条件并执行对应的处理分支。
		reader.Close()   // 登记失败时释放日志快照。
		s.run = previous // 完成当前步骤的数据处理。
		return nil, err  // 返回当前操作的结果或错误。
	} // 必须先保存运行编号再拉起进程。
	id := s.run.ID                                                                                                                                           // 固定输出和监控所属运行。
	stdout := &lineWriter{emit: func(line string) { s.appendLog(id, "stdout", line) }}                                                                       // 按行处理启动器标准输出。
	stderr := &lineWriter{emit: func(line string) { s.appendLog(id, "stderr", line) }}                                                                       // 按行处理启动器错误输出。
	s.wg.Add(1)                                                                                                                                              // 服务退出时也要等待尚未登记进程身份的启动操作。
	defer s.wg.Done()                                                                                                                                        // 进程创建和后台监控接线完成后结束启动生命周期。
	s.mu.Unlock()                                                                                                                                            // 允许启动阶段的同步输出进入日志缓冲，避免输出排空死锁。
	process, err := s.hooks.launch(filepath.Join(detection.InstallDir, detection.Launcher), detection.InstallDir, buildLaunchArgs(selected), stdout, stderr) // 使用结构化参数启动官方 EXE。
	s.mu.Lock()                                                                                                                                              // 继续串行保存本次运行的进程身份和状态。
	if err != nil {                                                                                                                                          // 检查当前条件并执行对应的处理分支。
		reader.Close()                                          // 进程创建失败后释放日志快照。
		s.finishLocked(nil, "failed", "启动 ZZZ 失败："+err.Error()) // 完成当前步骤的数据处理。
		return cloneRun(s.run, false), err                      // 返回当前操作的结果或错误。
	} // 明确记录启动失败。
	s.run.Process = process.Identity()                  // 保存用于停止和恢复的进程身份。
	s.run.Status = "running"                            // 进程拉起后进入运行监控。
	s.run.Message = "ZZZ 一条龙已启动，等待流程结果"                 // 不把进程创建等同于流程完成。
	if err := s.saveLocked(runKey, s.run); err != nil { // 处理进程身份无法持久化的异常。
		stopErr := s.hooks.stop(s.run.Process) // 尝试结束尚未可靠登记的进程。
		if stopErr == nil {                    // 检查当前条件并执行对应的处理分支。
			s.run.StopRequested = true // 维护本轮受管进程及日志的状态。
			s.run.Status = "stopping"  // 维护本轮受管进程及日志的状态。
		} // 等待真实退出后再进入终态。
		s.run.Message = "进程身份保存失败：" + err.Error()                 // 保留具体存储错误。
		s.startMonitorLocked(id, reader, process, stdout, stderr) // 即使存储异常也继续跟踪进程，防止重复启动。
		return cloneRun(s.run, false), err                        // 返回异常并保留受管状态。
	} // 结束身份持久化异常处理。
	s.startMonitorLocked(id, reader, process, stdout, stderr) // 在后台等待进程和读取日志。
	return cloneRun(s.run, false), nil                        // 立即返回运行编号供页面轮询。
} // 结束统一启动处理。

type exitResult struct { // 在监控协程间传递一次进程退出结果。
	code *int  // 无法恢复退出码时保持空值。
	err  error // 保存等待时的异常。
} // 结束退出结果定义。

func (s *Service) startMonitorLocked(id string, reader *logReader, process managedProcess, writers ...*lineWriter) { // 注册需要在关闭时等待的监控协程。
	if s.monitoring == id { // 检查当前条件并执行对应的处理分支。
		reader.Close() // 完成当前步骤的数据处理。
		return         // 完成当前步骤的数据处理。
	} // 同一运行的重复恢复不会启动第二个监控。
	s.monitoring = id // 登记本次唯一监控所属运行。
	s.wg.Add(1)       // 在启动协程前登记生命周期。
	go func() {       // 在独立协程中处理受管运行的生命周期。
		defer s.wg.Done() // 在当前操作结束时执行资源清理。
		defer func() {    // 在当前操作结束时执行资源清理。
			s.mu.Lock()             // 加锁保护共享状态的一致性。
			if s.monitoring == id { // 检查当前条件并执行对应的处理分支。
				s.monitoring = "" // 完成当前步骤的数据处理。
			} // 结束当前处理分支或回调。
			s.mu.Unlock() // 释放共享状态锁以允许其他操作继续。
		}() // 结束当前处理分支或回调。
		s.monitor(id, reader, process, writers...) // 完成当前步骤的数据处理。
	}() // 在后台监控并仅清理本轮的监控标记。
} // 结束后台监控启动。

func (s *Service) monitor(id string, reader *logReader, process managedProcess, writers ...*lineWriter) { // 合并进程结束和增量日志信号。
	defer reader.Close()         // 监控结束后释放本轮日志读取状态。
	var exited <-chan exitResult // 恢复的进程改由身份核对判断是否退出。
	if process != nil {          // 新启动进程拥有可等待的进程句柄。
		results := make(chan exitResult, 1) // 防止关闭服务后等待协程阻塞发送。
		exited = results                    // 将退出通知接入监控选择器。
		go func() {                         // 在独立协程中处理受管运行的生命周期。
			code, err := process.Wait()      // 完成当前步骤的数据处理。
			for _, writer := range writers { // 依次处理当前集合中的项目。
				writer.Flush() // 完成当前步骤的数据处理。
			} // 结束当前处理分支或回调。
			results <- exitResult{code: &code, err: err} // 完成当前步骤的数据处理。
		}() // 等待输出排空后报告退出。
	} // 结束新进程等待设置。
	ticker := time.NewTicker(time.Second) // 每秒读取有界日志和检查恢复进程。
	defer ticker.Stop()                   // 退出监控时释放定时器。
	for {                                 // 持续监控直到本轮结束或服务退出。
		select { // 响应退出、轮询与服务关闭。
		case <-s.done: // 服务退出时保存偏移而不主动结束流程。
			s.pollLogs(id, reader, false) // 保存退出前可用的日志证据。
			return                        // 释放监控协程。
		case result := <-exited: // 官方进程已经实际退出。
			s.pollLogs(id, reader, true)          // 排空官方文件中超过单轮读取预算的全部末尾日志。
			s.finish(id, result.code, result.err) // 结合日志和进程结果确定终态。
			return                                // 本轮监控结束。
		case <-ticker.C: // 定期读取日志和恢复状态。
			s.pollLogs(id, reader, false) // 增量读取并保存有界恢复信息。
			if process == nil {           // 重启后的监控没有原始等待句柄。
				s.mu.Lock()                           // 读取恢复进程的身份快照。
				identity := s.run.Process             // 复制原受管进程身份。
				s.mu.Unlock()                         // 调用系统接口前释放服务锁。
				alive, err := s.hooks.alive(identity) // 同时核对 PID、创建时间及路径。
				if err != nil {                       // 检查当前条件并执行对应的处理分支。
					s.monitorError(id, "进程状态暂时无法确认："+err.Error()) // 完成当前步骤的数据处理。
					continue                                      // 根据当前处理结果调整遍历流程。
				} // 不因权限或探测错误释放运行位置。
				if !alive { // 检查当前条件并执行对应的处理分支。
					s.pollLogs(id, reader, true) // 完成当前步骤的数据处理。
					s.finish(id, nil, nil)       // 完成当前步骤的数据处理。
					return                       // 完成当前步骤的数据处理。
				} // 已退出时排空本轮日志并确定结果。
			} // 结束恢复进程检查。
		} // 结束一次监控选择。
	} // 结束监控循环。
} // 结束进程与日志监控。

func (s *Service) pollLogs(id string, reader *logReader, drain bool) { // 读取本轮官方文件并持久化游标。
	emit := func(source, text string) { s.appendLog(id, source, text) } // 将文件日志送入统一有界缓冲。
	var err error                                                       // 保存本轮日志读取结果。
	if drain {                                                          // 检查当前条件并执行对应的处理分支。
		err = reader.Drain(emit) // 完成当前步骤的数据处理。
	} else { // 结束当前处理分支或回调。
		err = reader.Poll(emit) // 完成当前步骤的数据处理。
	} // 实际退出后才排空全部剩余日志。
	s.mu.Lock()                         // 保护偏移和运行记录的一致性。
	defer s.mu.Unlock()                 // 完成后释放服务锁。
	if s.run == nil || s.run.ID != id { // 检查当前条件并执行对应的处理分支。
		return // 完成当前步骤的数据处理。
	} // 忽略已经过期的监控结果。
	offsets := reader.Offsets()                                                                                                                                                // 获取完整行边界处的恢复位置。
	checkpoints := reader.Checkpoints()                                                                                                                                        // 保存与当前偏移一致的文件身份与短内容指纹。
	changed := !reflect.DeepEqual(checkpoints, s.run.LogCheckpoints) || !maps.Equal(offsets, s.run.LogOffsets) || s.persistedCursor != s.run.LogCursor || s.storageError != "" // 只在状态变化或需要重试存储时写入数据库。
	s.run.LogCheckpoints = checkpoints                                                                                                                                         // 与运行状态一起原子持久化恢复证据。
	s.run.LogOffsets = offsets                                                                                                                                                 // 保存完整行偏移以便恢复。
	if err != nil {                                                                                                                                                            // 检查当前条件并执行对应的处理分支。
		message := "日志暂时无法读取：" + err.Error()          // 完成当前步骤的数据处理。
		changed = changed || s.run.Message != message // 维护本轮受管进程及日志的状态。
		s.run.Message = message                       // 维护本轮受管进程及日志的状态。
	} // 文件被短暂占用时保留运行状态。
	if changed { // 检查当前条件并执行对应的处理分支。
		_ = s.saveLocked(runKey, s.run) // 完成当前步骤的数据处理。
	} // 无变化的轮询不反复写入 SQLite。
} // 结束日志轮询处理。

func (s *Service) monitorError(id, message string) { // 保留恢复探测中的可读错误。
	s.mu.Lock()                         // 防止覆盖其他运行的状态。
	defer s.mu.Unlock()                 // 完成后释放服务锁。
	if s.run != nil && s.run.ID == id { // 检查当前条件并执行对应的处理分支。
		s.run.Message = message // 维护本轮受管进程及日志的状态。
	} // 只更新仍然匹配的运行。
} // 结束监控错误记录。

func (s *Service) appendLog(id, source, text string) { // 合并标准输出和官方日志中的本轮内容。
	s.mu.Lock()                         // 与状态查询和最终保存保持同步。
	defer s.mu.Unlock()                 // 处理完该行后释放服务锁。
	if s.run == nil || s.run.ID != id { // 检查当前条件并执行对应的处理分支。
		return // 完成当前步骤的数据处理。
	} // 丢弃过期运行的异步输出。
	text = strings.TrimSpace(strings.ToValidUTF8(text, "�")) // 确保接口始终输出合法 UTF-8。
	if text == "" {                                          // 检查当前条件并执行对应的处理分支。
		return // 完成当前步骤的数据处理。
	} // 忽略空白输出。
	if len(text) > 16384 { // 检查当前条件并执行对应的处理分支。
		text = strings.ToValidUTF8(text[:16384], "�") + "（日志已截断）" // 完成当前步骤的数据处理。
	} // 限制异常超长日志行。
	for index := len(s.run.Logs) - 1; index >= 0 && index >= len(s.run.Logs)-128; index-- { // 检查近期跨来源重复行。
		entry := s.run.Logs[index]                        // 读取已保留的日志行。
		if entry.Text == text && entry.Source != source { // 检查当前条件并执行对应的处理分支。
			return // 完成当前步骤的数据处理。
		} // 避免标准输出与文件重复显示同一条日志。
	} // 结束近期日志去重。
	completed, failed := classifyLogLine(text)                                                                       // 仅识别顶层一条龙的完成或失败信号。
	s.run.CompletionSeen = s.run.CompletionSeen || completed                                                         // 保存本轮明确的完整结束证据。
	s.run.FailureSeen = s.run.FailureSeen || failed                                                                  // 保存本轮顶层失败证据。
	s.run.LogCursor++                                                                                                // 给本轮日志分配稳定递增游标。
	s.run.Logs = append(s.run.Logs, LogEntry{Cursor: s.run.LogCursor, Time: time.Now(), Source: source, Text: text}) // 写入有界日志缓冲。
	if len(s.run.Logs) > maxLogEntries {                                                                             // 检查当前条件并执行对应的处理分支。
		s.run.Logs[0] = LogEntry{}                              // 释放最旧文本引用，避免每条新日志都复制整个缓冲。
		s.run.Logs = s.run.Logs[len(s.run.Logs)-maxLogEntries:] // 保持有界窗口并复用切片容量。
	} // 丢弃最旧行控制内存和数据库大小。
} // 结束统一日志追加。

func (s *Service) finish(id string, exitCode *int, waitErr error) { // 在进程退出后读取本轮任务失败记录。
	s.mu.Lock()                                                  // 保护最终状态只被确定一次。
	defer s.mu.Unlock()                                          // 返回前释放服务锁。
	if s.run == nil || s.run.ID != id || !isBusy(s.run.Status) { // 检查当前条件并执行对应的处理分支。
		return // 完成当前步骤的数据处理。
	} // 忽略过期或重复结束通知。
	failures, err := readTaskFailures(s.run.InstallDir, s.run.Options.InstanceIDs, s.run.StartedAt) // 只读本轮更新的官方账号任务记录。
	s.run.FailedTasks = failures                                                                    // 将细项失败补充到流程结果。
	status, message := "unknown", "进程已退出，未确认一条龙流程完成"                                                // 缺少完成证据时保持结果未确认。
	if s.run.StopRequested {                                                                        // 检查当前条件并执行对应的处理分支。
		status, message = "stopped", "本次 ZZZ 一条龙已停止" // 完成当前步骤的数据处理。
	} else if s.run.FailureSeen || (exitCode != nil && *exitCode != 0) { // 结束当前处理分支或回调。
		status, message = "failed", "ZZZ 一条龙运行失败，请查看日志" // 完成当前步骤的数据处理。
	} else if s.run.CompletionSeen { // 结束当前处理分支或回调。
		status, message = "completed", "ZZZ 一条龙流程完成" // 完成当前步骤的数据处理。
	} // 以停止意图、失败证据及完整结束信号依次确定终态。
	if waitErr != nil && status == "unknown" { // 检查当前条件并执行对应的处理分支。
		message += "：" + waitErr.Error() // 完成当前步骤的数据处理。
	} // 保留进程等待失败原因。
	if len(failures) > 0 { // 检查当前条件并执行对应的处理分支。
		message += fmt.Sprintf("，本轮有 %d 项任务失败记录", len(failures)) // 完成当前步骤的数据处理。
	} // 流程完成也展示未成功的日常任务。
	if err != nil { // 检查当前条件并执行对应的处理分支。
		message += "；部分任务记录无法读取：" + err.Error() // 完成当前步骤的数据处理。
	} // 不把读取失败解释为全部任务成功。
	s.finishLocked(exitCode, status, message) // 保存终态并登记唯一一次通知。
} // 结束运行结果归并。

func (s *Service) finishLocked(exitCode *int, status, message string) { // 在服务锁内持久化确定的终态。
	now := time.Now()                                                                            // 记录最终状态确定时间。
	s.run.Status, s.run.Message, s.run.EndedAt, s.run.ExitCode = status, message, &now, exitCode // 一次性更新最终状态字段。
	if err := s.saveLocked(runKey, s.run); err != nil {                                          // 检查当前条件并执行对应的处理分支。
		return // 完成当前步骤的数据处理。
	} // 先保存结果，再进行通知去重登记。
	s.notifyRecordLocked(runKey, s.run) // 根据本轮开关发送至注入渠道。
} // 结束最终状态保存。

func (s *Service) notifyRecordLocked(key string, record *RunRecord) { // 使用持久化标记防止恢复后重复发送。
	if !record.Notify || record.Notified || record.Status == "stopped" || s.notify == nil { // 检查当前条件并执行对应的处理分支。
		return // 完成当前步骤的数据处理。
	} // 跳过未启用、已登记和手动停止通知。
	record.Notified = true                            // 在发送前持久化登记，保证至多发送一次。
	if err := s.saveLocked(key, record); err != nil { // 检查当前条件并执行对应的处理分支。
		record.Notified = false // 完成当前步骤的数据处理。
		return                  // 完成当前步骤的数据处理。
	} // 无法持久化时不发送未登记通知。
	source := "手动启动"                  // 默认使用可读的手动触发说明。
	if record.Source == "scheduled" { // 检查当前条件并执行对应的处理分支。
		source = "定时任务" // 完成当前步骤的数据处理。
	} // 将调度来源转换为中文。
	if record.Source == "bot" { // 识别共用机器人指令触发的运行。
		source = "机器人指令" // 在完成通知中显示可读的触发来源。
	} // 结束机器人来源转换。
	duration := time.Since(record.StartedAt) // 兼容缺少结束时间的历史记录。
	if record.EndedAt != nil {               // 检查当前条件并执行对应的处理分支。
		duration = record.EndedAt.Sub(record.StartedAt) // 完成当前步骤的数据处理。
	} // 恢复后补发通知仍使用真实运行耗时。
	text := fmt.Sprintf("【绝区零一条龙】%s\n来源：%s\n运行编号：%s\n耗时：%s", record.Message, source, record.ID, duration.Round(time.Second)) // 生成包含运行身份的通知文本。
	go s.notify(text)                                                                                                        // 通知发送不阻塞启动、轮询和状态查询。
} // 结束通知去重处理。

func (s *Service) Stop(id string) (*RunRecord, error) { // 停止明确指定的受管运行。
	s.mu.Lock()         // 与进程结束回调串行处理。
	defer s.mu.Unlock() // 操作完成后释放服务锁。
	if s.closed {       // 检查当前条件并执行对应的处理分支。
		return nil, errors.New("ZZZ 模块正在退出") // 返回当前操作的结果或错误。
	} // 拒绝关闭中的停止请求。
	if s.run == nil || s.run.ID != id { // 检查当前条件并执行对应的处理分支。
		return nil, errors.New("运行编号已失效，请刷新状态") // 返回当前操作的结果或错误。
	} // 不能停止其他或过期的运行。
	if !isBusy(s.run.Status) || s.run.StopRequested { // 检查当前条件并执行对应的处理分支。
		return cloneRun(s.run, false), nil // 返回当前操作的结果或错误。
	} // 重复停止保持幂等。
	if s.run.Process.PID == 0 { // 检查当前条件并执行对应的处理分支。
		return nil, errors.New("启动器正在创建，请稍后再停止") // 返回当前操作的结果或错误。
	} // 尚未取得真实进程身份时不猜测停止目标。
	if err := s.hooks.stop(s.run.Process); err != nil { // 检查当前条件并执行对应的处理分支。
		return nil, err // 返回当前操作的结果或错误。
	} // 先在同一系统句柄上核对身份再定向结束。
	s.run.StopRequested, s.run.Status, s.run.Message = true, "stopping", "正在等待本次 ZZZ 一条龙退出" // 等待真实退出再报告停止完成。
	err := s.saveLocked(runKey, s.run)                                                      // 保存停止意图以便中途重启恢复。
	return cloneRun(s.run, false), err                                                      // 返回可轮询的停止状态。
} // 结束定向停止处理。

func (s *Service) Recover() { // 显式恢复上次运行而不自动启动新的游戏流程。
	s.mu.Lock()                   // 防止恢复与用户启动同时执行。
	defer s.mu.Unlock()           // 初始化恢复完成后释放服务锁。
	if s.closed || s.run == nil { // 检查当前条件并执行对应的处理分支。
		return // 完成当前步骤的数据处理。
	} // 无记录或已退出时不恢复。
	if !isBusy(s.run.Status) { // 检查当前条件并执行对应的处理分支。
		s.notifyRecordLocked(runKey, s.run) // 完成当前步骤的数据处理。
		return                              // 完成当前步骤的数据处理。
	} // 为已经保存但尚未登记的终态补发一次通知。
	if s.run.Process.PID == 0 { // 检查当前条件并执行对应的处理分支。
		s.finishLocked(nil, "unknown", "上次启动的进程身份未完整保存，请检查官方程序") // 完成当前步骤的数据处理。
		return                                                   // 完成当前步骤的数据处理。
	} // 不猜测无法确定的进程身份。
	s.run.Message = "正在核对并恢复上次 ZZZ 运行监控"                                                                        // 恢复期间仍占用单次运行位置。
	s.startMonitorLocked(s.run.ID, newLogReader(s.run.InstallDir, s.run.LogOffsets, s.run.LogCheckpoints), nil) // 核对创建时间和路径后继续监控或确定终态。
} // 结束上次运行恢复。

func (s *Service) Logs(id string, cursor uint64) ([]LogEntry, uint64, bool, error) { // 读取指定运行的有界增量日志。
	s.mu.Lock()                         // 保证日志游标和内容来自同一快照。
	defer s.mu.Unlock()                 // 查询后释放服务锁。
	if s.run == nil || s.run.ID != id { // 检查当前条件并执行对应的处理分支。
		return nil, 0, false, errors.New("运行编号已变化，请刷新状态") // 返回当前操作的结果或错误。
	} // 防止跨运行混合日志。
	reset := cursor > s.run.LogCursor || (len(s.run.Logs) > 0 && cursor+1 < s.run.Logs[0].Cursor) // 标记超出保留窗口的旧游标。
	if reset {                                                                                    // 检查当前条件并执行对应的处理分支。
		cursor = 0 // 完成当前步骤的数据处理。
	} // 使用当前仍保留的日志重新同步页面。
	entries := make([]LogEntry, 0, 500) // 限制单次接口返回量。
	for _, entry := range s.run.Logs {  // 依次处理当前集合中的项目。
		if entry.Cursor > cursor { // 检查当前条件并执行对应的处理分支。
			entries = append(entries, entry) // 完成当前步骤的数据处理。
			if len(entries) == 500 {         // 检查当前条件并执行对应的处理分支。
				break // 根据当前处理结果调整遍历流程。
			} // 结束当前处理分支或回调。
		} // 结束当前处理分支或回调。
	} // 按游标顺序选择下一页日志。
	next := cursor        // 无新增时保持现有游标。
	if len(entries) > 0 { // 检查当前条件并执行对应的处理分支。
		next = entries[len(entries)-1].Cursor // 完成当前步骤的数据处理。
	} // 只推进到实际交付的最后一条。
	return entries, next, reset, nil // 返回增量内容和恢复提示。
} // 结束增量日志查询。

func (s *Service) RecordSkipped(message string) { // 保存和通知被拒绝的定时启动，不覆盖正在运行的记录。
	s.mu.Lock()                                                                                                                                                               // 串行保存独立的跳过记录。
	defer s.mu.Unlock()                                                                                                                                                       // 完成后释放服务锁。
	now := time.Now()                                                                                                                                                         // 为本次调度触发记录独立时间。
	record := &RunRecord{ID: uuid.NewString(), Status: "skipped", Source: "scheduled", StartedAt: now, EndedAt: &now, Message: "定时启动已跳过：" + message, Notify: s.config.Notify} // 为每次真实触发生成唯一记录。
	if err := s.saveLocked(skipKey, record); err == nil {                                                                                                                     // 检查当前条件并执行对应的处理分支。
		s.notifyRecordLocked(skipKey, record) // 完成当前步骤的数据处理。
	} // 成功保存后至多通知一次。
} // 结束定时跳过记录。

func (s *Service) Close() { // 停止模块监控并保存可恢复状态。
	s.mu.Lock()   // 避免重复关闭或关闭后启动。
	if s.closed { // 检查当前条件并执行对应的处理分支。
		s.mu.Unlock() // 释放共享状态锁以允许其他操作继续。
		return        // 完成当前步骤的数据处理。
	} // 多个退出入口可以安全重复调用。
	s.closed = true // 阻止后续启动和配置修改。
	close(s.done)   // 唤醒全部本模块监控。
	s.mu.Unlock()   // 等待监控时不能持有服务锁。
	s.wg.Wait()     // 等待官方日志游标保存完成。
} // 结束服务关闭。

type lineWriter struct { // 将可能拆分 UTF-8 字符的进程输出按完整行提交。
	mu      sync.Mutex   // 保护并发写入与退出排空。
	pending []byte       // 保存尚未完整的输出行。
	emit    func(string) // 向本轮日志缓冲提交完整文本。
} // 结束按行输出适配器定义。

func (w *lineWriter) Write(data []byte) (int, error) { // 接收进程标准输出的任意字节块。
	w.mu.Lock()                            // 与排空操作保持串行。
	defer w.mu.Unlock()                    // 提交完成后释放输出锁。
	w.pending = append(w.pending, data...) // 合并可能被拆分的 UTF-8 字节。
	for {                                  // 依次消费完整换行。
		index := strings.IndexByte(string(w.pending), '\n') // 定位下一条完整输出行。
		if index < 0 {                                      // 检查当前条件并执行对应的处理分支。
			break // 根据当前处理结果调整遍历流程。
		} // 不完整的行留待下一块输出。
		w.emit(strings.TrimSuffix(string(w.pending[:index]), "\r")) // 兼容 Windows 换行。
		w.pending = w.pending[index+1:]                             // 仅保留尚未提交的内容。
	} // 结束完整行消费。
	if len(w.pending) > 32768 { // 检查当前条件并执行对应的处理分支。
		w.emit(strings.ToValidUTF8(string(w.pending[:16384]), "�") + "（日志已截断）") // 完成当前步骤的数据处理。
		w.pending = nil                                                         // 完成当前步骤的数据处理。
	} // 限制没有换行的异常输出。
	return len(data), nil // 告知进程输出写入成功。
} // 结束任意字节块写入。

func (w *lineWriter) Flush() { // 在进程退出时提交最后一条无换行内容。
	w.mu.Lock()             // 防止与最后一次标准输出写入冲突。
	defer w.mu.Unlock()     // 提交完成后释放输出锁。
	if len(w.pending) > 0 { // 检查当前条件并执行对应的处理分支。
		w.emit(string(w.pending)) // 完成当前步骤的数据处理。
		w.pending = nil           // 完成当前步骤的数据处理。
	} // 清空末尾输出避免遗漏异常信息。
} // 结束输出排空。
