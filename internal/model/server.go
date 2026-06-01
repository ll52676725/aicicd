package model

import (
	"time"

	"gorm.io/gorm"
)

// Server 部署目标服务器/集群模型，统一管理 SSH 主机、Docker 仓库、K8s 集群。
type Server struct {
	ID          uint           `gorm:"primarykey" json:"id"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
	Name        string         `gorm:"uniqueIndex;size:128;not null" json:"name"`   // 服务器/集群名称，唯一
	Type        string         `gorm:"size:32;not null" json:"type"`                // 类型：ssh/docker_registry/k8s
	Host        string         `gorm:"size:256;not null" json:"host"`               // 主机地址或 API Server URL
	Port        int            `gorm:"default:22" json:"port"`                      // 端口号
	Username    string         `gorm:"size:128" json:"username"`                    // 用户名
	Password    string         `gorm:"size:256" json:"-"`                           // 密码，不序列化到 JSON
	PasswordEnc string         `gorm:"size:512" json:"-"`                           // 加密后的密码
	KeyPath     string         `gorm:"size:512" json:"key_path"`                    // SSH 私钥路径
	KubeConfig  string         `gorm:"type:text" json:"-"`                          // K8s kubeconfig 内容
	Tags        string         `gorm:"size:256" json:"tags"`                        // 标签，逗号分隔，用于分组筛选
	Status      int            `gorm:"default:1" json:"status"`                     // 状态：1-启用，0-禁用
	Remark      string         `gorm:"size:512" json:"remark"`                      // 备注信息
	UserID      uint           `json:"user_id"`                                     // 创建者用户ID
}

// TableName 指定 Server 模型对应的数据库表名。
func (Server) TableName() string {
	return "servers"
}

const (
	// ServerTypeSSH SSH 主机类型
	ServerTypeSSH = "ssh"
	// ServerTypeDockerRegistry Docker 仓库类型
	ServerTypeDockerRegistry = "docker_registry"
	// ServerTypeK8s Kubernetes 集群类型
	ServerTypeK8s = "k8s"
)

// ServerQueryParams 服务器查询参数
type ServerQueryParams struct {
	Keyword string `form:"keyword"`
	Type    string `form:"type"`
	Page    int    `form:"page"`
	Size    int    `form:"size"`
}
