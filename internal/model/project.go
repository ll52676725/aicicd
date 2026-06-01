// Package model 提供数据模型定义和数据库操作相关功能。
// 包含用户、项目、流水线、构建、部署等核心业务实体的定义，
// 以及数据库初始化、迁移和默认数据创建等功能。
package model

import (
	"time"

	"gorm.io/gorm"
)

// Project 项目模型，存储 CI/CD 项目的基本配置信息。
type Project struct {
	ID          uint           `gorm:"primarykey" json:"id"`                 // 项目ID，主键
	CreatedAt   time.Time      `json:"created_at"`                           // 创建时间
	UpdatedAt   time.Time      `json:"updated_at"`                           // 更新时间
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`                       // 删除时间，用于软删除
	Name        string         `gorm:"uniqueIndex;size:128;not null" json:"name"` // 项目名称，唯一索引
	Description string         `gorm:"size:512" json:"description"`          // 项目描述
	Type        string         `gorm:"size:32;not null" json:"type"`         // 项目类型：frontend/backend/fullstack
	GitURL      string         `gorm:"size:512;not null" json:"git_url"`     // Git 仓库地址
	GitBranch   string         `gorm:"size:128;default:main" json:"git_branch"` // 默认 Git 分支
	GitAuthType string         `gorm:"size:32;default:none" json:"git_auth_type"` // Git 认证方式：none/password/ssh_key
	GitUsername string         `gorm:"size:128" json:"git_username"`         // Git 用户名（密码认证时使用）
	GitPassword string         `gorm:"size:256" json:"-"`                    // Git 密码或令牌，不序列化到JSON
	GitKeyPath  string         `gorm:"size:512" json:"git_key_path"`         // SSH 私钥文件路径（SSH密钥认证时使用）
	DeployType  string         `gorm:"size:32;not null" json:"deploy_type"`  // 部署类型：ssh/docker/k8s
	DeployCfg   string         `gorm:"type:text" json:"deploy_config"`       // 部署配置（JSON格式）
	EnvVars     string         `gorm:"type:text" json:"env_vars"`            // 环境变量（JSON格式）
	Status      int            `gorm:"default:1" json:"status"`              // 状态：1-启用，0-禁用
	UserID      uint           `json:"user_id"`                              // 创建者用户ID
}

// TableName 指定 Project 模型对应的数据库表名。
// 返回值：表名字符串 "projects"。
func (Project) TableName() string {
	return "projects"
}

const (
	// ProjectTypeFrontend 前端项目类型
	ProjectTypeFrontend = "frontend"
	// ProjectTypeBackend 后端项目类型
	ProjectTypeBackend = "backend"
	// ProjectTypeFullstack 全栈项目类型
	ProjectTypeFullstack = "fullstack"

	// DeployTypeSSH SSH 部署方式
	DeployTypeSSH = "ssh"
	// DeployTypeDocker Docker 部署方式
	DeployTypeDocker = "docker"
	// DeployTypeK8s Kubernetes 部署方式
	DeployTypeK8s = "k8s"

	// GitAuthNone 无 Git 认证
	GitAuthNone = "none"
	// GitAuthPassword 用户名密码认证方式
	GitAuthPassword = "password"
	// GitAuthSSHKey SSH 密钥认证方式
	GitAuthSSHKey = "ssh_key"
)
