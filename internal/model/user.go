// Package model 提供数据模型定义和数据库操作相关功能。
// 包含用户、项目、流水线、构建、部署等核心业务实体的定义，
// 以及数据库初始化、迁移和默认数据创建等功能。
package model

import (
	"time"

	"gorm.io/gorm"
)

// User 用户模型，存储系统用户的基本信息。
type User struct {
	ID        uint           `gorm:"primarykey" json:"id"`                    // 用户ID，主键
	CreatedAt time.Time      `json:"created_at"`                              // 创建时间
	UpdatedAt time.Time      `json:"updated_at"`                              // 更新时间
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`                         // 删除时间，用于软删除
	Username  string         `gorm:"uniqueIndex;size:64;not null" json:"username"` // 用户名，唯一索引
	Password  string         `gorm:"size:256;not null" json:"-"`             // 密码哈希，不序列化到JSON
	Nickname  string         `gorm:"size:64" json:"nickname"`                // 用户昵称
	Email     string         `gorm:"size:128" json:"email"`                  // 邮箱地址
	Role      string         `gorm:"size:32;default:viewer" json:"role"`     // 用户角色：admin/editor/viewer
	Status    int            `gorm:"default:1" json:"status"`                // 状态：1-启用，0-禁用
}

// TableName 指定 User 模型对应的数据库表名。
// 返回值：表名字符串 "users"。
func (User) TableName() string {
	return "users"
}
