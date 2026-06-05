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
		&Player{},
		&Achievement{},
		&PlayerAchievement{},
		&Quest{},
		&PlayerQuest{},
		&Item{},
		&PlayerInventory{},
		&Boss{},
		&PlayerBossBattle{},
		&Skill{},
		&PlayerSkill{},
		&GameLog{},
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

	if err := InitGameDefaultData(); err != nil {
		return fmt.Errorf("init game default data: %w", err)
	}

	return nil
}

func InitGameDefaultData() error {
	var achievementCount int64
	DB.Model(&Achievement{}).Count(&achievementCount)
	if achievementCount == 0 {
		achievements := []Achievement{
			{Name: "初出茅庐", Code: "first_build", Description: "完成第一次代码构建", Icon: "🏆", Type: "build", Rarity: "common", RewardExp: 50, RewardGold: 20, Condition: "build_count >= 1"},
			{Name: "构建达人", Code: "build_10", Description: "成功完成10次构建", Icon: "⚒️", Type: "build", Rarity: "uncommon", RewardExp: 100, RewardGold: 50, Condition: "build_success >= 10"},
			{Name: "构建大师", Code: "build_100", Description: "成功完成100次构建", Icon: "🔨", Type: "build", Rarity: "rare", RewardExp: 500, RewardGold: 200, Condition: "build_success >= 100"},
			{Name: "部署新兵", Code: "first_deploy", Description: "完成第一次部署", Icon: "🚀", Type: "deploy", Rarity: "common", RewardExp: 50, RewardGold: 30, Condition: "deploy_count >= 1"},
			{Name: "部署专家", Code: "deploy_10", Description: "成功完成10次部署", Icon: "🎯", Type: "deploy", Rarity: "uncommon", RewardExp: 150, RewardGold: 80, Condition: "deploy_success >= 10"},
			{Name: "运维之王", Code: "deploy_100", Description: "成功完成100次部署", Icon: "👑", Type: "deploy", Rarity: "epic", RewardExp: 800, RewardGold: 500, Condition: "deploy_success >= 100"},
			{Name: "开拓者", Code: "first_project", Description: "创建第一个项目", Icon: "📁", Type: "project", Rarity: "common", RewardExp: 30, RewardGold: 15, Condition: "project_count >= 1"},
			{Name: "项目总管", Code: "project_5", Description: "创建5个项目", Icon: "📋", Type: "project", Rarity: "uncommon", RewardExp: 100, RewardGold: 50, Condition: "project_count >= 5"},
			{Name: "完美主义者", Code: "perfect_deploy", Description: "完成一次无报错的完美部署", Icon: "✨", Type: "deploy", Rarity: "rare", RewardExp: 200, RewardGold: 100, Condition: "deploy_perfect >= 1"},
			{Name: "光速部署", Code: "fast_deploy", Description: "在30秒内完成部署", Icon: "⚡", Type: "deploy", Rarity: "rare", RewardExp: 150, RewardGold: 80, Condition: "deploy_fast >= 1"},
			{Name: "百战百胜", Code: "no_fail_week", Description: "连续7天部署无失败", Icon: "🏅", Type: "deploy", Rarity: "epic", RewardExp: 500, RewardGold: 300, Condition: "deploy_no_fail_days >= 7"},
			{Name: "传奇开发者", Code: "legend_dev", Description: "达到30级", Icon: "🌟", Type: "level", Rarity: "legendary", RewardExp: 1000, RewardGold: 1000, Condition: "level >= 30"},
		}
		if err := DB.Create(&achievements).Error; err != nil {
			return fmt.Errorf("create achievements: %w", err)
		}
		logger.L.Info("默认成就数据创建成功")
	}

	var questCount int64
	DB.Model(&Quest{}).Count(&questCount)
	if questCount == 0 {
		quests := []Quest{
			{Name: "日常构建", Description: "完成3次成功的代码构建", Type: "daily", Rarity: "common", TargetType: "build_success", TargetValue: 3, RewardExp: 30, RewardGold: 15, IsDaily: true, Active: true},
			{Name: "日常部署", Description: "完成2次成功的部署", Type: "daily", Rarity: "common", TargetType: "deploy_success", TargetValue: 2, RewardExp: 40, RewardGold: 20, IsDaily: true, Active: true},
			{Name: "构建达人", Description: "完成20次成功构建", Type: "main", Rarity: "uncommon", TargetType: "build_success", TargetValue: 20, RewardExp: 150, RewardGold: 80, IsDaily: false, Active: true},
			{Name: "部署先锋", Description: "完成15次成功部署", Type: "main", Rarity: "uncommon", TargetType: "deploy_success", TargetValue: 15, RewardExp: 200, RewardGold: 100, IsDaily: false, Active: true},
			{Name: "项目大师", Description: "创建10个项目", Type: "main", Rarity: "rare", TargetType: "project_count", TargetValue: 10, RewardExp: 300, RewardGold: 200, IsDaily: false, Active: true},
		}
		if err := DB.Create(&quests).Error; err != nil {
			return fmt.Errorf("create quests: %w", err)
		}
		logger.L.Info("默认任务数据创建成功")
	}

	var itemCount int64
	DB.Model(&Item{}).Count(&itemCount)
	if itemCount == 0 {
		items := []Item{
			{Name: "新手构建加速卡", Code: "build_speed_1", Description: "减少下一次构建时间10%", Icon: "⚡", Type: "consumable", Rarity: "common", Effect: `{"type":"build_speed","value":0.1}`, Price: 50, CanBuy: true, CanSell: true, SellPrice: 20},
			{Name: "构建加速卡", Code: "build_speed_2", Description: "减少下一次构建时间20%", Icon: "⚡⚡", Type: "consumable", Rarity: "uncommon", Effect: `{"type":"build_speed","value":0.2}`, Price: 150, CanBuy: true, CanSell: true, SellPrice: 60},
			{Name: "部署护盾", Code: "deploy_shield", Description: "部署失败时不扣经验", Icon: "🛡️", Type: "consumable", Rarity: "rare", Effect: `{"type":"no_penalty"}`, Price: 300, CanBuy: true, CanSell: true, SellPrice: 120},
			{Name: "双倍经验卡", Code: "double_exp", Description: "下次成功操作获得双倍经验", Icon: "✨", Type: "consumable", Rarity: "rare", Effect: `{"type":"double_exp"}`, Price: 400, CanBuy: true, CanSell: true, SellPrice: 160},
			{Name: "幸运符", Code: "lucky_charm", Description: "提高获得稀有物品几率", Icon: "🍀", Type: "consumable", Rarity: "epic", Effect: `{"type":"luck_boost","value":0.5}`, Price: 800, CanBuy: true, CanSell: true, SellPrice: 300},
			{Name: "新手之剑", Code: "sword_1", Description: "增加5点攻击力", Icon: "🗡️", Type: "equipment", Rarity: "common", Slot: "weapon", Stats: `{"attack":5}`, Price: 200, CanBuy: true, CanSell: true, SellPrice: 80},
			{Name: "开发者之刃", Code: "sword_2", Description: "增加15点攻击力", Icon: "⚔️", Type: "equipment", Rarity: "uncommon", Slot: "weapon", Stats: `{"attack":15}`, Price: 600, CanBuy: true, CanSell: true, SellPrice: 240},
			{Name: "运维之盾", Code: "shield_1", Description: "增加10点防御力", Icon: "🛡️", Type: "equipment", Rarity: "common", Slot: "offhand", Stats: `{"defense":10}`, Price: 200, CanBuy: true, CanSell: true, SellPrice: 80},
			{Name: "CI战甲", Code: "armor_1", Description: "增加20点防御力和100点生命值", Icon: "🥋", Type: "equipment", Rarity: "uncommon", Slot: "armor", Stats: `{"defense":20,"max_hp":100}`, Price: 800, CanBuy: true, CanSell: true, SellPrice: 320},
			{Name: "敏捷靴", Code: "boots_1", Description: "增加10%构建速度", Icon: "👢", Type: "equipment", Rarity: "uncommon", Slot: "boots", Stats: `{"build_speed":0.1}`, Price: 500, CanBuy: true, CanSell: true, SellPrice: 200},
		}
		if err := DB.Create(&items).Error; err != nil {
			return fmt.Errorf("create items: %w", err)
		}
		logger.L.Info("默认道具数据创建成功")
	}

	var bossCount int64
	DB.Model(&Boss{}).Count(&bossCount)
	if bossCount == 0 {
		bosses := []Boss{
			{Name: "测试环境守卫", Code: "test_guardian", Description: "守护测试环境的初级Boss，击败它可获得部署权限", Avatar: "👹", Level: 5, Hp: 500, MaxHp: 500, Attack: 20, Defense: 10, RewardExp: 200, RewardGold: 150, RewardItems: `["build_speed_1"]`, Difficulty: "easy", DeployEnv: "test", Active: true},
			{Name: "预发布巨龙", Code: "staging_dragon", Description: "盘踞在预发布环境的强大Boss", Avatar: "🐉", Level: 15, Hp: 1500, MaxHp: 1500, Attack: 50, Defense: 30, RewardExp: 500, RewardGold: 400, RewardItems: `["build_speed_2","deploy_shield"]`, Difficulty: "normal", DeployEnv: "staging", Active: true},
			{Name: "生产环境霸主", Code: "prod_overlord", Description: "生产环境的最终Boss，击败它证明你是真正的运维大师", Avatar: "👿", Level: 30, Hp: 3000, MaxHp: 3000, Attack: 100, Defense: 60, RewardExp: 1500, RewardGold: 1200, RewardItems: `["double_exp","lucky_charm","sword_2"]`, Difficulty: "hard", DeployEnv: "prod", Active: true},
			{Name: "技术债务魔王", Code: "tech_debt_lord", Description: "由无数技术债务凝聚而成的恐怖存在", Avatar: "💀", Level: 50, Hp: 10000, MaxHp: 10000, Attack: 200, Defense: 100, RewardExp: 5000, RewardGold: 5000, RewardItems: `["sword_2","armor_1","lucky_charm"]`, Difficulty: "legendary", DeployEnv: "all", Active: true},
		}
		if err := DB.Create(&bosses).Error; err != nil {
			return fmt.Errorf("create bosses: %w", err)
		}
		logger.L.Info("默认Boss数据创建成功")
	}

	var skillCount int64
	DB.Model(&Skill{}).Count(&skillCount)
	if skillCount == 0 {
		skills := []Skill{
			{Name: "快速构建", Code: "fast_build", Description: "永久提升5%构建速度", Icon: "⚡", Class: "all", Level: 1, Cost: 1, Effect: `{"type":"passive","build_speed":0.05}`},
			{Name: "高效部署", Code: "efficient_deploy", Description: "永久提升5%部署速度", Icon: "🚀", Class: "all", Level: 1, Cost: 1, Effect: `{"type":"passive","deploy_speed":0.05}`},
			{Name: "经验加成", Code: "exp_boost", Description: "永久获得10%额外经验", Icon: "✨", Class: "all", Level: 1, Cost: 2, Effect: `{"type":"passive","exp_bonus":0.1}`},
			{Name: "金币加成", Code: "gold_boost", Description: "永久获得10%额外金币", Icon: "💰", Class: "all", Level: 1, Cost: 2, Effect: `{"type":"passive","gold_bonus":0.1}`},
			{Name: "故障自愈", Code: "self_heal", Description: "部署失败时有20%几率不扣除经验", Icon: "💚", Class: "all", Level: 1, Cost: 3, Effect: `{"type":"passive","fail_protect":0.2}`},
		}
		if err := DB.Create(&skills).Error; err != nil {
			return fmt.Errorf("create skills: %w", err)
		}
		logger.L.Info("默认技能数据创建成功")
	}

	return nil
}
