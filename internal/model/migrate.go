package model

import (
	"fmt"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	gormlogger "gorm.io/gorm/logger"

	"github.com/cicd/cicd/internal/pkg/logger"
	"gorm.io/gorm"
)

// DB 全局数据库实例，应用启动时初始化，各模块通过此实例访问数据库
var DB *gorm.DB

// InitDB 初始化数据库连接并执行自动迁移
// 根据配置的驱动类型（sqlite/mysql）创建连接，并自动创建或更新数据表结构
//
// 参数:
//   - driver: 数据库驱动类型，支持 "sqlite" 和 "mysql"
//   - dsn: 数据源名称，sqlite为文件路径，mysql为连接字符串
//
// 返回:
//   - error: 初始化失败时返回错误信息
func InitDB(driver, dsn string) error {
	var err error

	// 设置 GORM 日志级别为 Info，方便开发调试
	logLevel := gormlogger.Info
	gormLogger := gormlogger.Default.LogMode(logLevel)

	// 根据驱动类型创建数据库连接
	switch driver {
	case "mysql":
		DB, err = gorm.Open(mysql.Open(dsn), &gorm.Config{
			Logger: gormLogger,
		})
	case "sqlite":
		DB, err = gorm.Open(sqlite.Open(dsn), &gorm.Config{
			Logger: gormLogger,
		})
	default:
		// 未识别的驱动默认使用 SQLite
		DB, err = gorm.Open(sqlite.Open(dsn), &gorm.Config{
			Logger: gormLogger,
		})
	}

	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}

	// 执行自动迁移，创建或更新数据表
	if err := autoMigrate(); err != nil {
		return fmt.Errorf("auto migrate: %w", err)
	}

	logger.L.Info("数据库初始化完成")
	return nil
}

// autoMigrate 自动迁移所有数据模型
// 将模型结构体映射为数据库表，如果表不存在则创建，如果字段变更则更新
//
// 返回:
//   - error: 迁移失败时返回错误信息
func autoMigrate() error {
	return DB.AutoMigrate(
		&User{},
		&Project{},
		&Pipeline{},
		&Build{},
		&BuildLog{},
		&Deploy{},
		&DeployHost{},
		&Server{},
		&JarDeployment{},
		&JarLog{},
		&Middleware{},
		&MiddlewareInstallLog{},
	)
}

// InitDefaultData 初始化系统默认数据
// 当数据库中无用户数据时，创建默认管理员账户
// 默认账号: admin，密码: admin123
//
// 返回:
//   - error: 初始化失败时返回错误信息
func InitDefaultData() error {
	// 检查是否已有用户数据
	var count int64
	DB.Model(&User{}).Count(&count)
	if count > 0 {
		logger.L.Info("数据库已有用户数据，跳过默认数据初始化")
		return nil
	}

	// 创建默认管理员用户
	admin := User{
		Username: "admin",
		Nickname: "管理员",
		Role:     "admin",
		Status:   1,
	}
	if err := admin.SetPassword("admin123"); err != nil {
		return fmt.Errorf("set admin password: %w", err)
	}

	if err := DB.Create(&admin).Error; err != nil {
		return fmt.Errorf("create admin user: %w", err)
	}

	logger.L.Info("默认管理员用户创建成功 (admin/admin123)")
	return nil
}
