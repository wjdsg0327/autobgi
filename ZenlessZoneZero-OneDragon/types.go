package zzz // 定义绝区零一条龙辅助模块。

import "time" // 引入运行时间类型。

type RunOptions struct { // 定义一次运行的官方启动选项。
	InstanceIDs []int `json:"instanceIds"` // 空列表表示沿用官方账号配置。
	CloseGame   bool  `json:"closeGame"`   // 完成流程后通过官方参数关闭游戏。
} // 结束运行选项定义。

type Config struct { // 定义独立保存的模块配置。
	InstallDir  string `json:"installDir"`  // 官方程序安装目录。
	Launcher    string `json:"launcher"`    // 启动器文件名，空值表示自动选择。
	InstanceIDs []int  `json:"instanceIds"` // 默认指定的账号实例。
	CloseGame   bool   `json:"closeGame"`   // 默认关闭游戏选项。
	Notify      bool   `json:"notify"`      // 是否使用现有通知渠道。
} // 结束模块配置定义。

type Instance struct { // 定义只读的官方账号实例。
	ID         int    `json:"id"`         // 官方实例编号。
	Name       string `json:"name"`       // 官方实例名称。
	Active     bool   `json:"active"`     // 是否为当前实例。
	ActiveInOD bool   `json:"activeInOd"` // 是否参与默认一条龙。
} // 结束账号实例定义。

type Detection struct { // 定义安装环境检测结果。
	InstallDir string     `json:"installDir"` // 规范化后的安装目录。
	Launcher   string     `json:"launcher"`   // 当前选中的启动器文件名。
	Launchers  []string   `json:"launchers"`  // 实际存在的官方启动器。
	Instances  []Instance `json:"instances"`  // 安装目录中配置的账号实例。
} // 结束检测结果定义。

type TaskFailure struct { // 定义本轮账号任务失败记录。
	InstanceID int    `json:"instanceId"` // 失败记录所属实例。
	Task       string `json:"task"`       // 官方任务记录文件名。
} // 结束任务失败记录定义。

type RunRecord struct { // 定义最近一次受管运行的持久化状态。
	ID             string                   `json:"id"`                       // 关联启动、停止、日志和通知的运行编号。
	Status         string                   `json:"status"`                   // 当前运行阶段或最终状态。
	Source         string                   `json:"source"`                   // 手动或定时任务触发来源。
	StartedAt      time.Time                `json:"startedAt"`                // 本轮运行开始时间。
	EndedAt        *time.Time               `json:"endedAt,omitempty"`        // 本轮运行结束时间。
	InstallDir     string                   `json:"installDir"`               // 本轮固定使用的安装目录。
	Launcher       string                   `json:"launcher"`                 // 本轮固定使用的启动器。
	Options        RunOptions               `json:"options"`                  // 本轮启动参数快照。
	Process        ProcessIdentity          `json:"process"`                  // 核对和恢复受管进程所需的身份。
	ExitCode       *int                     `json:"exitCode,omitempty"`       // 已知的受管进程退出码。
	CompletionSeen bool                     `json:"completionSeen"`           // 是否看到本轮顶层完整结束信号。
	FailureSeen    bool                     `json:"failureSeen"`              // 是否看到本轮顶层失败信号。
	StopRequested  bool                     `json:"stopRequested"`            // 是否已请求停止本轮运行。
	Message        string                   `json:"message"`                  // 面向用户展示的状态说明。
	FailedTasks    []TaskFailure            `json:"failedTasks"`              // 本轮更新的失败任务。
	Notified       bool                     `json:"notified"`                 // 是否已登记本轮最终通知。
	Notify         bool                     `json:"notify"`                   // 本轮通知开关快照。
	Logs           []LogEntry               `json:"logs,omitempty"`           // 有界保存日志以支持服务恢复。
	LogCursor      uint64                   `json:"logCursor"`                // 已分配的最后一个日志游标。
	LogOffsets     map[string]int64         `json:"logOffsets,omitempty"`     // 恢复时继续读取官方日志的位置。
	LogCheckpoints map[string]LogCheckpoint `json:"logCheckpoints,omitempty"` // 跨重启保存日志文件身份与内容指纹。
} // 结束运行记录定义。

type LogEntry struct { // 定义一条带游标的运行日志。
	Cursor uint64    `json:"cursor"` // 单次运行内递增的日志序号。
	Time   time.Time `json:"time"`   // 接收到该日志的时间。
	Source string    `json:"source"` // 日志来源。
	Text   string    `json:"text"`   // UTF-8 日志文本。
} // 结束日志项定义。

func (c Config) options() RunOptions { // 复制配置中的默认运行选项。
	return RunOptions{InstanceIDs: append([]int{}, c.InstanceIDs...), CloseGame: c.CloseGame} // 避免共享实例切片。
} // 结束默认选项复制。

func isBusy(status string) bool { // 判断当前状态是否占用受管运行位置。
	return status == "starting" || status == "running" || status == "stopping" // 终态允许下一次运行。
} // 结束忙碌状态判断。
