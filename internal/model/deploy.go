package model

import (
	"time"

	"gorm.io/gorm"
)

// Deploy 部署记录模型，记录每次部署的完整信息
// 包括部署策略、状态、耗时等关键信息
type Deploy struct {
	ID         uint           `gorm:"primarykey" json:"id"`                          // 部署ID，主键
	CreatedAt  time.Time      `json:"created_at"`                                    // 创建时间
	UpdatedAt  time.Time      `json:"updated_at"`                                    // 更新时间
	DeletedAt  gorm.DeletedAt `gorm:"index" json:"-"`                               // 删除时间，用于软删除
	BuildID    uint           `gorm:"index;not null" json:"build_id"`                // 关联构建ID
	ProjectID  uint           `gorm:"index;not null" json:"project_id"`              // 所属项目ID
	Strategy   string         `gorm:"size:32;not null" json:"strategy"`              // 部署策略：ssh/docker/k8s
	Status     string         `gorm:"size:32;index;not null" json:"status"`          // 部署状态：pending/running/success/failed/rollback
	Config     string         `gorm:"type:text" json:"config"`                       // 部署配置（YAML格式）
	Log        string         `gorm:"type:text" json:"-"`                            // 部署日志，不序列化到JSON
	Duration   int64          `json:"duration"`                                      // 部署耗时（秒）
	UserID     uint           `json:"user_id"`                                       // 触发者用户ID
	StartedAt  *time.Time     `json:"started_at"`                                    // 部署开始时间
	FinishedAt *time.Time     `json:"finished_at"`                                   // 部署结束时间
}

// TableName 指定 Deploy 模型对应的数据库表名
func (Deploy) TableName() string {
	return "deploys"
}

const (
	// DeployStatusPending 等待中
	DeployStatusPending = "pending"
	// DeployStatusRunning 部署中
	DeployStatusRunning = "running"
	// DeployStatusSuccess 部署成功
	DeployStatusSuccess = "success"
	// DeployStatusFailed 部署失败
	DeployStatusFailed = "failed"
	// DeployStatusRollback 已回滚
	DeployStatusRollback = "rollback"
)

// DeployHost 部署主机记录模型，记录每个目标主机的部署状态
// 用于SSH集群部署时跟踪每台主机的部署结果
type DeployHost struct {
	ID       uint   `gorm:"primarykey" json:"id"`                    // 记录ID，主键
	DeployID uint   `gorm:"index;not null" json:"deploy_id"`         // 所属部署ID
	Host     string `gorm:"size:256;not null" json:"host"`           // 主机地址（host:port）
	Status   string `gorm:"size:32;not null" json:"status"`          // 主机部署状态
	Log      string `gorm:"type:text" json:"log"`                    // 主机部署日志
}

// TableName 指定 DeployHost 模型对应的数据库表名
func (DeployHost) TableName() string {
	return "deploy_hosts"
}
