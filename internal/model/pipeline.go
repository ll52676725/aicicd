package model

import (
	"time"

	"gorm.io/gorm"
	"gopkg.in/yaml.v3"
)

// Pipeline 流水线模型，定义项目的构建和部署流程
// 包含流水线的配置信息、触发方式和管理状态
type Pipeline struct {
	ID          uint           `gorm:"primarykey" json:"id"`                                    // 流水线ID，主键
	CreatedAt   time.Time      `json:"created_at"`                                              // 创建时间
	UpdatedAt   time.Time      `json:"updated_at"`                                              // 更新时间
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`                                         // 删除时间，用于软删除
	Name        string         `gorm:"size:128;not null" json:"name"`                           // 流水线名称
	Description string         `gorm:"size:512" json:"description"`                             // 流水线描述
	ProjectID   uint           `gorm:"index;not null" json:"project_id"`                        // 所属项目ID
	Config      string         `gorm:"type:text;not null" json:"config"`                        // 流水线配置（YAML格式）
	TriggerType string         `gorm:"size:64;default:manual" json:"trigger_type"`              // 触发方式：manual/push/schedule/webhook
	Status      int            `gorm:"default:1" json:"status"`                                 // 状态：1-启用，0-禁用
	UserID      uint           `json:"user_id"`                                                 // 创建者用户ID
}

// TableName 指定 Pipeline 模型对应的数据库表名
func (Pipeline) TableName() string {
	return "pipelines"
}

// PipelineConfig 流水线配置结构，对应 YAML 配置文件的解析结果
// 定义了流水线的名称、触发条件和构建阶段
type PipelineConfig struct {
	Name     string          `yaml:"name"`      // 流水线名称
	Triggers []TriggerConfig `yaml:"triggers"`  // 触发器配置列表
	Stages   []StageConfig   `yaml:"stages"`    // 构建阶段配置列表
}

// TriggerConfig 触发器配置，支持推送、定时和Webhook三种触发方式
type TriggerConfig struct {
	Push     *PushTrigger     `yaml:"push,omitempty"`     // Git推送触发配置
	Schedule *ScheduleTrigger `yaml:"schedule,omitempty"` // 定时触发配置
	Webhook  *WebhookTrigger  `yaml:"webhook,omitempty"`  // Webhook触发配置
}

// PushTrigger Git推送触发配置
// 指定哪些分支的推送会触发流水线
type PushTrigger struct {
	Branches []string `yaml:"branches"` // 触发的分支列表
}

// ScheduleTrigger 定时触发配置
// 使用cron表达式定义触发周期
type ScheduleTrigger struct {
	Cron string `yaml:"cron"` // Cron表达式，如 "0 0 * * *"
}

// WebhookTrigger Webhook触发配置
// 指定哪些事件会触发流水线
type WebhookTrigger struct {
	Events []string `yaml:"events"` // 触发事件列表，如 push、merge_request
}

// StageConfig 构建阶段配置
// 定义流水线中每个阶段的类型、参数和执行命令
type StageConfig struct {
	Name      string                 `yaml:"name"`                   // 阶段名称
	Type      string                 `yaml:"type"`                   // 阶段类型：git/script/deploy/docker/k8s
	Params    map[string]interface{} `yaml:"params"`                 // 阶段参数
	Commands  []string               `yaml:"commands,omitempty"`     // 要执行的命令列表（script类型）
	Artifacts []string               `yaml:"artifacts,omitempty"`    // 产物路径列表
	Strategy  string                 `yaml:"strategy,omitempty"`     // 部署策略（deploy类型）
	Target    *DeployTarget          `yaml:"target,omitempty"`       // 部署目标配置（deploy类型）
}

// DeployTarget 部署目标配置
// 定义部署的目标主机和认证信息
type DeployTarget struct {
	Hosts    []string               `yaml:"hosts"`                    // 目标主机地址列表
	Username string                 `yaml:"username"`                 // SSH登录用户名
	Password string                 `yaml:"password,omitempty"`       // SSH登录密码
	KeyPath  string                 `yaml:"key_path,omitempty"`       // SSH私钥文件路径
	Params   map[string]interface{} `yaml:"params"`                   // 额外部署参数
}

// ParsePipelineConfig 解析 YAML 格式的流水线配置
//
// 参数:
//   - data: YAML格式的配置字符串
//
// 返回:
//   - *PipelineConfig: 解析后的流水线配置
//   - error: 解析失败时返回错误信息
func ParsePipelineConfig(data string) (*PipelineConfig, error) {
	var cfg PipelineConfig
	if err := yaml.Unmarshal([]byte(data), &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// ToYAML 将流水线配置转换为 YAML 格式字符串
//
// 返回:
//   - string: YAML格式的配置字符串
//   - error: 转换失败时返回错误信息
func (c *PipelineConfig) ToYAML() (string, error) {
	data, err := yaml.Marshal(c)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

const (
	// TriggerManual 手动触发
	TriggerManual = "manual"
	// TriggerPush Git推送触发
	TriggerPush = "push"
	// TriggerSchedule 定时触发
	TriggerSchedule = "schedule"
	// TriggerWebhook Webhook触发
	TriggerWebhook = "webhook"

	// StageTypeGit Git操作阶段
	StageTypeGit = "git"
	// StageTypeScript 脚本执行阶段
	StageTypeScript = "script"
	// StageTypeDeploy 部署阶段
	StageTypeDeploy = "deploy"
	// StageTypeDocker Docker构建阶段
	StageTypeDocker = "docker"
	// StageTypeK8s Kubernetes部署阶段
	StageTypeK8s = "k8s"
)
