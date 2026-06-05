package model

import (
	"time"

	"gorm.io/gorm"
)

// Player 玩家游戏信息模型，存储用户的游戏化数据
type Player struct {
	ID        uint           `gorm:"primarykey" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
	UserID    uint           `gorm:"uniqueIndex;not null" json:"user_id"`
	Level     int            `gorm:"default:1;not null" json:"level"`
	Exp       int            `gorm:"default:0;not null" json:"exp"`
	MaxExp    int            `gorm:"default:100;not null" json:"max_exp"`
	Gold      int            `gorm:"default:0;not null" json:"gold"`
	Class     string         `gorm:"size:32;default:warrior" json:"class"`
	Title     string         `gorm:"size:64" json:"title"`
	Avatar    string         `gorm:"size:256" json:"avatar"`
	Stats     string         `gorm:"type:text" json:"stats"`
	SkillPoints int          `gorm:"default:0" json:"skill_points"`
}

func (Player) TableName() string {
	return "game_players"
}

// Achievement 成就模型，定义系统中的所有成就
type Achievement struct {
	ID          uint           `gorm:"primarykey" json:"id"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
	Name        string         `gorm:"size:64;not null" json:"name"`
	Code        string         `gorm:"uniqueIndex;size:64;not null" json:"code"`
	Description string         `gorm:"size:256;not null" json:"description"`
	Icon        string         `gorm:"size:128" json:"icon"`
	Type        string         `gorm:"size:32;not null" json:"type"`
	Rarity      string         `gorm:"size:32;default:common" json:"rarity"`
	RewardExp   int            `gorm:"default:0" json:"reward_exp"`
	RewardGold  int            `gorm:"default:0" json:"reward_gold"`
	RewardItem  string         `gorm:"size:64" json:"reward_item"`
	Condition   string         `gorm:"type:text;not null" json:"condition"`
}

func (Achievement) TableName() string {
	return "game_achievements"
}

// PlayerAchievement 玩家成就关联模型，记录玩家获得的成就
type PlayerAchievement struct {
	ID            uint           `gorm:"primarykey" json:"id"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	DeletedAt     gorm.DeletedAt `gorm:"index" json:"-"`
	PlayerID      uint           `gorm:"index;not null" json:"player_id"`
	AchievementID uint           `gorm:"index;not null" json:"achievement_id"`
	UnlockedAt    time.Time      `json:"unlocked_at"`
}

func (PlayerAchievement) TableName() string {
	return "game_player_achievements"
}

// Quest 任务模型，定义日常任务和主线任务
type Quest struct {
	ID          uint           `gorm:"primarykey" json:"id"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
	Name        string         `gorm:"size:64;not null" json:"name"`
	Description string         `gorm:"size:256;not null" json:"description"`
	Type        string         `gorm:"size:32;not null" json:"type"`
	Rarity      string         `gorm:"size:32;default:common" json:"rarity"`
	TargetType  string         `gorm:"size:32;not null" json:"target_type"`
	TargetValue int            `gorm:"default:1;not null" json:"target_value"`
	RewardExp   int            `gorm:"default:0" json:"reward_exp"`
	RewardGold  int            `gorm:"default:0" json:"reward_gold"`
	IsDaily     bool           `gorm:"default:false" json:"is_daily"`
	Active      bool           `gorm:"default:true" json:"active"`
}

func (Quest) TableName() string {
	return "game_quests"
}

// PlayerQuest 玩家任务进度模型
type PlayerQuest struct {
	ID          uint           `gorm:"primarykey" json:"id"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
	PlayerID    uint           `gorm:"index;not null" json:"player_id"`
	QuestID     uint           `gorm:"index;not null" json:"quest_id"`
	Progress    int            `gorm:"default:0" json:"progress"`
	Status      string         `gorm:"size:32;default:active" json:"status"`
	CompletedAt *time.Time     `json:"completed_at"`
	ClaimedAt   *time.Time     `json:"claimed_at"`
}

func (PlayerQuest) TableName() string {
	return "game_player_quests"
}

// Item 道具/装备模型
type Item struct {
	ID          uint           `gorm:"primarykey" json:"id"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
	Name        string         `gorm:"size:64;not null" json:"name"`
	Code        string         `gorm:"uniqueIndex;size:64;not null" json:"code"`
	Description string         `gorm:"size:256" json:"description"`
	Icon        string         `gorm:"size:128" json:"icon"`
	Type        string         `gorm:"size:32;not null" json:"type"`
	Rarity      string         `gorm:"size:32;default:common" json:"rarity"`
	Slot        string         `gorm:"size:32" json:"slot"`
	Stats       string         `gorm:"type:text" json:"stats"`
	Effect      string         `gorm:"type:text" json:"effect"`
	Price       int            `gorm:"default:0" json:"price"`
	CanBuy      bool           `gorm:"default:true" json:"can_buy"`
	CanSell     bool           `gorm:"default:true" json:"can_sell"`
	SellPrice   int            `gorm:"default:0" json:"sell_price"`
}

func (Item) TableName() string {
	return "game_items"
}

// PlayerInventory 玩家背包模型
type PlayerInventory struct {
	ID        uint           `gorm:"primarykey" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
	PlayerID  uint           `gorm:"index;not null" json:"player_id"`
	ItemID    uint           `gorm:"index;not null" json:"item_id"`
	Quantity  int            `gorm:"default:1" json:"quantity"`
	Equipped  bool           `gorm:"default:false" json:"equipped"`
}

func (PlayerInventory) TableName() string {
	return "game_player_inventories"
}

// Boss Boss模型，用于Boss战系统
type Boss struct {
	ID          uint           `gorm:"primarykey" json:"id"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
	Name        string         `gorm:"size:64;not null" json:"name"`
	Code        string         `gorm:"uniqueIndex;size:64;not null" json:"code"`
	Description string         `gorm:"size:256" json:"description"`
	Avatar      string         `gorm:"size:256" json:"avatar"`
	Level       int            `gorm:"default:1;not null" json:"level"`
	Hp          int            `gorm:"default:100;not null" json:"hp"`
	MaxHp       int            `gorm:"default:100;not null" json:"max_hp"`
	Attack      int            `gorm:"default:10;not null" json:"attack"`
	Defense     int            `gorm:"default:5;not null" json:"defense"`
	RewardExp   int            `gorm:"default:0" json:"reward_exp"`
	RewardGold  int            `gorm:"default:0" json:"reward_gold"`
	RewardItems string         `gorm:"type:text" json:"reward_items"`
	Difficulty  string         `gorm:"size:32;default:normal" json:"difficulty"`
	DeployEnv   string         `gorm:"size:32" json:"deploy_env"`
	Active      bool           `gorm:"default:true" json:"active"`
}

func (Boss) TableName() string {
	return "game_bosses"
}

// PlayerBossBattle 玩家Boss战记录
type PlayerBossBattle struct {
	ID             uint           `gorm:"primarykey" json:"id"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"`
	PlayerID       uint           `gorm:"index;not null" json:"player_id"`
	BossID         uint           `gorm:"index;not null" json:"boss_id"`
	DeployID       uint           `gorm:"index" json:"deploy_id"`
	PlayerDamage   int            `gorm:"default:0" json:"player_damage"`
	BossDamage     int            `gorm:"default:0" json:"boss_damage"`
	PlayerHpLeft   int            `gorm:"default:100" json:"player_hp_left"`
	BossHpLeft     int            `gorm:"default:100" json:"boss_hp_left"`
	Status         string         `gorm:"size:32;default:active" json:"status"`
	CompletedAt    *time.Time     `json:"completed_at"`
	RewardClaimed  bool           `gorm:"default:false" json:"reward_claimed"`
}

func (PlayerBossBattle) TableName() string {
	return "game_player_boss_battles"
}

// Skill 技能模型
type Skill struct {
	ID          uint           `gorm:"primarykey" json:"id"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
	Name        string         `gorm:"size:64;not null" json:"name"`
	Code        string         `gorm:"uniqueIndex;size:64;not null" json:"code"`
	Description string         `gorm:"size:256" json:"description"`
	Icon        string         `gorm:"size:128" json:"icon"`
	Class       string         `gorm:"size:32;not null" json:"class"`
	Level       int            `gorm:"default:1;not null" json:"level"`
	Cost        int            `gorm:"default:1" json:"cost"`
	Effect      string         `gorm:"type:text" json:"effect"`
}

func (Skill) TableName() string {
	return "game_skills"
}

// PlayerSkill 玩家技能模型
type PlayerSkill struct {
	ID        uint           `gorm:"primarykey" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
	PlayerID  uint           `gorm:"index;not null" json:"player_id"`
	SkillID   uint           `gorm:"index;not null" json:"skill_id"`
	Level     int            `gorm:"default:1" json:"level"`
	Unlocked  bool           `gorm:"default:false" json:"unlocked"`
}

func (PlayerSkill) TableName() string {
	return "game_player_skills"
}

// GameLog 游戏日志模型，记录玩家的游戏行为
type GameLog struct {
	ID         uint           `gorm:"primarykey" json:"id"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
	DeletedAt  gorm.DeletedAt `gorm:"index" json:"-"`
	PlayerID   uint           `gorm:"index;not null" json:"player_id"`
	ActionType string         `gorm:"size:32;not null" json:"action_type"`
	Action     string         `gorm:"size:256;not null" json:"action"`
	ExpChange  int            `gorm:"default:0" json:"exp_change"`
	GoldChange int            `gorm:"default:0" json:"gold_change"`
	Detail     string         `gorm:"type:text" json:"detail"`
}

func (GameLog) TableName() string {
	return "game_logs"
}

func GetLevelExp(level int) int {
	if level <= 1 {
		return 100
	}
	return int(float64(level*level) * 50 * (1 + float64(level)*0.1))
}

func CalculateExpReward(actionType string, success bool, duration int64) int {
	baseExp := map[string]int{
		"build":   10,
		"deploy":  20,
		"project": 15,
		"pipeline": 12,
		"jar":     18,
	}

	exp := baseExp[actionType]
	if !success {
		exp = exp / 3
	}

	if duration > 60 {
		exp += int(duration / 60)
	}

	return exp
}

func CalculateGoldReward(actionType string, success bool, rarity string) int {
	if !success {
		return 0
	}

	baseGold := map[string]int{
		"build":   5,
		"deploy":  15,
		"project": 10,
		"pipeline": 8,
		"jar":     12,
	}

	rarityMultiplier := map[string]float64{
		"common":    1.0,
		"uncommon":  1.5,
		"rare":      2.0,
		"epic":      3.0,
		"legendary": 5.0,
	}

	gold := float64(baseGold[actionType]) * rarityMultiplier[rarity]
	return int(gold)
}
