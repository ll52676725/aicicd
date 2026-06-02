package model

import (
	"time"

	"gorm.io/gorm"
)

// JarDeployment Jar包部署记录模型，记录每次Jar包上传和启动的完整信息
// 包括Jar包基本信息、运行状态、启动参数、端口号等关键信息
type JarDeployment struct {
	ID            uint           `gorm:"primarykey" json:"id"`                           // 部署ID，主键
	CreatedAt     time.Time      `json:"created_at"`                                     // 创建时间
	UpdatedAt     time.Time      `json:"updated_at"`                                     // 更新时间
	DeletedAt     gorm.DeletedAt `gorm:"index" json:"-"`                                // 删除时间，用于软删除
	ProjectID     uint           `gorm:"index" json:"project_id"`                        // 关联项目ID（可选）
	ProjectName   string         `gorm:"size:128" json:"project_name"`                   // 项目名称
	AppName       string         `gorm:"size:128;not null;index" json:"app_name"`        // 应用名称，用于标识不同的Jar应用
	FileName      string         `gorm:"size:256;not null" json:"file_name"`             // 原始文件名
	FilePath      string         `gorm:"size:512;not null" json:"file_path"`             // 文件存储路径
	FileSize      int64          `json:"file_size"`                                      // 文件大小（字节）
	FileHash      string         `gorm:"size:64" json:"file_hash"`                       // 文件MD5哈希值，用于校验
	Status        string         `gorm:"size:32;index;not null" json:"status"`           // 运行状态：stopped/running/failed/restarting
	PID           int            `json:"pid"`                                            // 进程ID，运行时有效
	Port          int            `json:"port"`                                           // 应用监听端口
	JVMOptions    string         `gorm:"type:text" json:"jvm_options"`                   // JVM启动参数，如 -Xmx512m -Xms256m
	ProgramArgs   string         `gorm:"type:text" json:"program_args"`                  // 程序启动参数
	Profile       string         `gorm:"size:64" json:"profile"`                         // Spring Profile配置
	LogPath       string         `gorm:"size:512" json:"log_path"`                       // 应用日志输出路径
	HealthCheck   string         `gorm:"size:512" json:"health_check"`                   // 健康检查URL，如 http://localhost:8080/actuator/health
	StartedAt     *time.Time     `json:"started_at"`                                     // 最近一次启动时间
	StopedAt      *time.Time     `json:"stoped_at"`                                      // 最近一次停止时间
	LastHeartbeat *time.Time     `json:"last_heartbeat"`                                 // 最后一次心跳检测时间
	UserID        uint           `json:"user_id"`                                        // 上传者用户ID
	Remark        string         `gorm:"size:512" json:"remark"`                         // 备注信息
}

// TableName 指定 JarDeployment 模型对应的数据库表名
func (JarDeployment) TableName() string {
	return "jar_deployments"
}

// JarDeployment 状态常量定义
const (
	// JarStatusStopped 已停止 - 应用已停止或未启动
	JarStatusStopped = "stopped"
	// JarStatusRunning 运行中 - 应用正常运行
	JarStatusRunning = "running"
	// JarStatusFailed 启动失败 - 应用启动失败或异常退出
	JarStatusFailed = "failed"
	// JarStatusRestarting 重启中 - 应用正在重启
	JarStatusRestarting = "restarting"
	// JarStatusUploaded 已上传 - 文件已上传但未启动
	JarStatusUploaded = "uploaded"
)

// JarLog Jar包运行日志模型，记录应用的标准输出和错误输出
type JarLog struct {
	ID        uint      `gorm:"primarykey" json:"id"`               // 日志ID，主键
	CreatedAt time.Time `json:"created_at"`                         // 日志时间
	DeployID  uint      `gorm:"index;not null" json:"deploy_id"`    // 关联部署ID
	LogType   string    `gorm:"size:16;not null" json:"log_type"`   // 日志类型：stdout/stderr/system
	Content   string    `gorm:"type:text" json:"content"`           // 日志内容
}

// TableName 指定 JarLog 模型对应的数据库表名
func (JarLog) TableName() string {
	return "jar_logs"
}
