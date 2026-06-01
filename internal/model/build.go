package model

import (
	"time"

	"gorm.io/gorm"
)

// Build 构建记录模型，记录每次构建的完整信息
// 包括构建状态、耗时、触发方式等关键信息
type Build struct {
	ID          uint           `gorm:"primarykey" json:"id"`                          // 构建ID，主键
	CreatedAt   time.Time      `json:"created_at"`                                    // 创建时间
	UpdatedAt   time.Time      `json:"updated_at"`                                    // 更新时间
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`                               // 删除时间，用于软删除
	BuildNumber int            `gorm:"index;not null" json:"build_number"`            // 构建编号，项目内自增
	ProjectID   uint           `gorm:"index;not null" json:"project_id"`              // 所属项目ID
	PipelineID  uint           `gorm:"index" json:"pipeline_id"`                      // 关联流水线ID，0表示默认构建
	Status      string         `gorm:"size:32;index;not null" json:"status"`          // 构建状态：pending/running/success/failed/cancelled
	Commit      string         `gorm:"size:64" json:"commit"`                         // Git提交哈希
	Branch      string         `gorm:"size:128" json:"branch"`                        // 构建分支
	TriggerType string         `gorm:"size:32" json:"trigger_type"`                   // 触发方式：manual/push/schedule/webhook
	Log         string         `gorm:"type:text" json:"-"`                            // 构建日志，不序列化到JSON（通过BuildLog表查询）
	Duration    int64          `json:"duration"`                                      // 构建耗时（秒）
	UserID      uint           `json:"user_id"`                                       // 触发者用户ID
	StartedAt   *time.Time     `json:"started_at"`                                    // 构建开始时间
	FinishedAt  *time.Time     `json:"finished_at"`                                   // 构建结束时间
}

// TableName 指定 Build 模型对应的数据库表名
func (Build) TableName() string {
	return "builds"
}

const (
	// BuildStatusPending 等待中
	BuildStatusPending = "pending"
	// BuildStatusRunning 构建中
	BuildStatusRunning = "running"
	// BuildStatusSuccess 构建成功
	BuildStatusSuccess = "success"
	// BuildStatusFailed 构建失败
	BuildStatusFailed = "failed"
	// BuildStatusCancelled 已取消
	BuildStatusCancelled = "cancelled"
)

// BuildLog 构建日志模型，按阶段记录构建过程中的详细日志
// 每条日志关联一个构建记录和一个执行阶段
type BuildLog struct {
	ID        uint      `gorm:"primarykey" json:"id"`                 // 日志ID，主键
	BuildID   uint      `gorm:"index;not null" json:"build_id"`       // 所属构建ID
	Stage     string    `gorm:"size:128" json:"stage"`                // 阶段名称，如"代码拉取"、"执行构建"
	Content   string    `gorm:"type:text" json:"content"`             // 日志内容
	Timestamp time.Time `json:"timestamp"`                            // 日志时间戳
}

// TableName 指定 BuildLog 模型对应的数据库表名
func (BuildLog) TableName() string {
	return "build_logs"
}
