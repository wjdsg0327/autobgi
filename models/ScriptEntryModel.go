package models // 定义脚本管理持久化模型。

import "time" // 引入时间字段类型。

type ScriptEntry struct { // 保存一个可启动的本地脚本。
	ID               uint      `gorm:"primaryKey" json:"id"`                          // 保存数据库主键。
	Nickname         string    `gorm:"size:128;uniqueIndex;not null" json:"nickname"` // 保存机器人使用的唯一昵称。
	Path             string    `gorm:"size:2048;not null" json:"path"`                // 保存脚本绝对路径。
	Arguments        string    `gorm:"size:4096" json:"arguments"`                    // 保存启动时使用的命令行参数文本。
	SuccessExitCodes string    `gorm:"size:256" json:"successExitCodes"`              // 保存额外视为成功的非零退出码。
	QueueMode        string    `gorm:"size:16;default:wait_exit" json:"queueMode"`    // 保存入队后等待退出或启动后继续的方式。
	CreatedAt        time.Time `json:"createdAt"`                                     // 保存创建时间。
	UpdatedAt        time.Time `json:"updatedAt"`                                     // 保存更新时间。
} // 结束脚本记录定义。

func (ScriptEntry) TableName() string { // 固定脚本记录的数据表名称。
	return "script_entries" // 返回独立的数据表名称。
} // 结束数据表名称方法。
