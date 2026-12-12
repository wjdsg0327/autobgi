package models

import "time"

// Skill 技能定义
type Skill struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Name        string    `gorm:"size:128;uniqueIndex" json:"name"`
	Description string    `gorm:"size:512" json:"description"`
	// skill 类型: user=用户自建, imported=导入, system=内置
	Type string `gorm:"size:32;default:user" json:"type"`
	// 触发方式: manual=手动触发, keyword=关键词触发
	TriggerType string `gorm:"size:32;default:manual" json:"triggerType"`
	// 关键词触发时的匹配词，逗号分隔
	Keywords string `gorm:"size:512" json:"keywords"`
	// AI 模式: chat=普通聊天, tool=工具智能体
	AIMode string `gorm:"size:32;default:tool" json:"aiMode"`
	// 技能的系统提示词（用于增强 AI 行为）
	SystemPrompt string `gorm:"type:text" json:"systemPrompt"`
	// 技能的用户提示词模板，支持 {{input}} 占位符
	UserPromptTemplate string `gorm:"type:text" json:"userPromptTemplate"`
	// 是否启用
	Enabled bool `gorm:"default:true" json:"enabled"`
	// 排序权重
	Sort int `gorm:"default:0" json:"sort"`
	// 图标 emoji
	Icon string `gorm:"size:16" json:"icon"`
	// 导入来源标识
	Source string `gorm:"size:256" json:"source"`

	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (Skill) TableName() string {
	return "skills"
}

// SkillRunLog 技能运行记录
type SkillRunLog struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	SkillID   uint      `gorm:"index" json:"skillId"`
	SkillName string    `gorm:"size:128" json:"skillName"`
	Input     string    `gorm:"type:text" json:"input"`
	Output    string    `gorm:"type:text" json:"output"`
	Mode      string    `gorm:"size:32" json:"mode"`
	Duration  int64     `json:"duration"` // 毫秒
	Success   bool      `gorm:"default:true" json:"success"`
	ErrorMsg  string    `gorm:"type:text" json:"errorMsg"`
	CreatedAt time.Time `json:"createdAt"`
}

func (SkillRunLog) TableName() string {
	return "skill_run_logs"
}
