// Package model 定义CI/CD系统的数据模型
// Middleware 相关模型用于管理中间件（如JDK、Redis、MySQL等）的安装和配置
package model

import (
	"time"
)

// MiddlewareType 中间件类型枚举
// 定义系统支持的中间件类型
const (
	MiddlewareTypeJDK   = "jdk"   // JDK中间件
	MiddlewareTypeRedis = "redis" // Redis中间件
	MiddlewareTypeMySQL = "mysql" // MySQL中间件
	MiddlewareTypeNginx = "nginx" // Nginx中间件
)

// MiddlewareStatus 中间件安装状态枚举
const (
	MiddlewareStatusNotInstalled = "not_installed" // 未安装
	MiddlewareStatusInstalling   = "installing"   // 安装中
	MiddlewareStatusInstalled    = "installed"    // 已安装
	MiddlewareStatusFailed       = "failed"       // 安装失败
	MiddlewareStatusReferenced   = "referenced"   // 引用系统已存在的
)

// Middleware 中间件安装记录模型
// 存储中间件的安装配置、版本、状态和安装路径等信息
type Middleware struct {
	ID          uint      `gorm:"primaryKey" json:"id"`                    // 主键ID
	ServerID    uint      `gorm:"index" json:"server_id"`                  // 目标服务器ID，0表示安装到本地
	Type        string    `gorm:"size:50;not null;index" json:"type"`      // 中间件类型：jdk/redis/mysql/nginx
	Name        string    `gorm:"size:100;not null" json:"name"`           // 中间件名称，用于显示
	Version     string    `gorm:"size:50;not null" json:"version"`         // 版本号，如 17.0.9、7.2.0
	Status      string    `gorm:"size:30;not null" json:"status"`          // 安装状态：not_installed/installing/installed/failed/referenced
	InstallPath string    `gorm:"size:500" json:"install_path"`            // 安装路径
	IsDefault   bool      `gorm:"default:false" json:"is_default"`         // 是否为默认版本
	SourceType  string    `gorm:"size:20;default:'auto'" json:"source_type"` // 安装来源：auto(自动下载)/manual(手动指定)/system(系统已有)
	SourceURL   string    `gorm:"size:500" json:"source_url"`              // 下载URL或手动上传的文件路径
	Environment string    `gorm:"type:text" json:"environment"`            // 环境变量配置，JSON格式
	Config      string    `gorm:"type:text" json:"config"`                 // 配置信息，JSON格式
	Remark      string    `gorm:"size:500" json:"remark"`                  // 备注信息
	CreatedAt   time.Time `json:"created_at"`                              // 创建时间
	UpdatedAt   time.Time `json:"updated_at"`                              // 更新时间
}

// TableName 指定中间件表名
func (Middleware) TableName() string {
	return "middlewares"
}

// MiddlewareInstallLog 中间件安装日志模型
// 记录中间件安装过程中的详细日志信息
type MiddlewareInstallLog struct {
	ID           uint      `gorm:"primaryKey" json:"id"`           // 主键ID
	MiddlewareID uint      `gorm:"not null;index" json:"middleware_id"` // 关联的中间件ID
	LogType      string    `gorm:"size:20;not null" json:"log_type"` // 日志类型：system/stdout/stderr
	Content      string    `gorm:"type:text" json:"content"`        // 日志内容
	CreatedAt    time.Time `json:"created_at"`                      // 创建时间
}

// TableName 指定中间件安装日志表名
func (MiddlewareInstallLog) TableName() string {
	return "middleware_install_logs"
}

// JDKInfo JDK特定信息结构
// 用于存储JDK的详细信息，如架构、发行版等
type JDKInfo struct {
	Architecture string `json:"architecture"` // 架构：x64/aarch64等
	Distribution string `json:"distribution"` // 发行版：temurin/corretto/zulu等
	JavaHome     string `json:"java_home"`    // JAVA_HOME路径
}

// RedisInfo Redis特定信息结构
// 用于存储Redis的详细信息，如端口、密码、持久化配置等
type RedisInfo struct {
	Port        int    `json:"port"`         // 监听端口，默认6379
	Password    string `json:"password"`     // 认证密码
	BindAddress string `json:"bind_address"` // 绑定地址，默认127.0.0.1
	DataDir     string `json:"data_dir"`     // 数据目录
	LogFile     string `json:"log_file"`     // 日志文件路径
	MaxMemory   string `json:"max_memory"`   // 最大内存限制
	Daemonize   bool   `json:"daemonize"`    // 是否后台运行
	PIDFile     string `json:"pid_file"`     // PID文件路径
}
