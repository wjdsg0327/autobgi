package models // 定义脚本队列及其脚本顺序的持久化模型。

import "time" // 引入队列创建和更新时间字段类型。

type ScriptQueue struct { // 保存一个可复用的脚本队列。
	ID           uint              `gorm:"primaryKey" json:"id"`                                    // 保存队列主键。
	Name         string            `gorm:"size:128;uniqueIndex;not null" json:"name"`               // 保存队列名称。
	DelaySeconds int               `gorm:"not null;default:0" json:"delaySeconds"`                  // 保存相邻脚本之间等待的秒数。
	CreatedAt    time.Time         `json:"createdAt"`                                               // 保存队列创建时间。
	UpdatedAt    time.Time         `json:"updatedAt"`                                               // 保存队列更新时间。
	Items        []ScriptQueueItem `gorm:"foreignKey:QueueID;constraint:OnDelete:CASCADE" json:"-"` // 保存队列脚本顺序，接口由服务层展开。
} // 结束脚本队列模型。

func (ScriptQueue) TableName() string { // 固定脚本队列表名称。
	return "script_queues" // 返回队列表名称。
} // 结束脚本队列表名称方法。

type ScriptQueueItem struct { // 保存队列中的一个脚本及其顺序。
	ID        uint      `gorm:"primaryKey" json:"id"`                                                                // 保存队列项主键。
	QueueID   uint      `gorm:"not null;uniqueIndex:idx_queue_script;uniqueIndex:idx_queue_position" json:"queueId"` // 保存所属队列编号。
	ScriptID  uint      `gorm:"not null;uniqueIndex:idx_queue_script" json:"scriptId"`                               // 保存脚本编号。
	Position  int       `gorm:"not null;uniqueIndex:idx_queue_position" json:"position"`                             // 保存从零开始的执行顺序。
	CreatedAt time.Time `json:"createdAt"`                                                                           // 保存队列项创建时间。
} // 结束脚本队列项模型。

func (ScriptQueueItem) TableName() string { // 固定脚本队列项表名称。
	return "script_queue_items" // 返回脚本队列项表名称。
} // 结束脚本队列项表名称方法。
