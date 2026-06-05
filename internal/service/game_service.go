package service

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/cicd/cicd/internal/model"
)

type GameService struct{}

var GameLogFunc func(playerID uint, actionType, action string, expChange, goldChange int, detail string)

func NewGameService() *GameService {
	return &GameService{}
}

func (s *GameService) GetOrCreatePlayer(userID uint) (*model.Player, error) {
	var player model.Player
	result := model.DB.Where("user_id = ?", userID).First(&player)
	if result.Error == nil {
		return &player, nil
	}

	player = model.Player{
		UserID:  userID,
		Level:   1,
		Exp:     0,
		MaxExp:  model.GetLevelExp(1),
		Gold:    100,
		Class:   "warrior",
		Title:   "代码王国新兵",
		Avatar:  "🧙",
		Stats:   `{"max_hp":100,"current_hp":100,"attack":10,"defense":5,"crit_rate":0.05,"crit_damage":1.5}`,
		SkillPoints: 3,
	}

	if err := model.DB.Create(&player).Error; err != nil {
		return nil, fmt.Errorf("create player: %w", err)
	}

	var quests []model.Quest
	model.DB.Where("active = ? AND is_daily = ?", true, false).Find(&quests)
	for _, quest := range quests {
		playerQuest := model.PlayerQuest{
			PlayerID: player.ID,
			QuestID:  quest.ID,
			Progress: 0,
			Status:   "active",
		}
		model.DB.Create(&playerQuest)
	}

	s.RefreshDailyQuests(player.ID)

	return &player, nil
}

func (s *GameService) AddExp(playerID uint, exp int, actionType, action, detail string) (int, bool, error) {
	player, err := s.GetOrCreatePlayer(playerID)
	if err != nil {
		return 0, false, err
	}

	player.Exp += exp
	leveledUp := false
	levelsGained := 0

	for player.Exp >= player.MaxExp {
		player.Exp -= player.MaxExp
		player.Level++
		player.MaxExp = model.GetLevelExp(player.Level)
		player.SkillPoints++
		leveledUp = true
		levelsGained++
	}

	if err := model.DB.Save(player).Error; err != nil {
		return 0, false, fmt.Errorf("save player: %w", err)
	}

	s.LogGameAction(player.ID, actionType, action, exp, 0, detail)

	if leveledUp {
		s.CheckLevelAchievements(player)
	}

	return levelsGained, leveledUp, nil
}

func (s *GameService) AddGold(playerID uint, gold int, actionType, action, detail string) error {
	player, err := s.GetOrCreatePlayer(playerID)
	if err != nil {
		return err
	}

	player.Gold += gold
	if player.Gold < 0 {
		player.Gold = 0
	}

	if err := model.DB.Save(player).Error; err != nil {
		return fmt.Errorf("save player: %w", err)
	}

	s.LogGameAction(player.ID, actionType, action, 0, gold, detail)
	return nil
}

func (s *GameService) UpdateQuestProgress(playerID uint, targetType string, value int) error {
	player, err := s.GetOrCreatePlayer(playerID)
	if err != nil {
		return err
	}

	var playerQuests []model.PlayerQuest
	model.DB.Where("player_id = ? AND status = ?", player.ID, "active").
		Joins("JOIN game_quests ON game_quests.id = game_player_quests.quest_id").
		Where("game_quests.target_type = ?", targetType).
		Find(&playerQuests)

	for _, pq := range playerQuests {
		pq.Progress += value
		var quest model.Quest
		model.DB.First(&quest, pq.QuestID)

		if pq.Progress >= quest.TargetValue {
			pq.Progress = quest.TargetValue
			pq.Status = "completed"
			now := time.Now()
			pq.CompletedAt = &now
		}

		model.DB.Save(&pq)
	}

	return nil
}

func (s *GameService) ClaimQuestReward(playerQuestID uint) (int, int, error) {
	var pq model.PlayerQuest
	if err := model.DB.First(&pq, playerQuestID).Error; err != nil {
		return 0, 0, fmt.Errorf("quest not found: %w", err)
	}

	if pq.Status != "completed" {
		return 0, 0, fmt.Errorf("quest not completed")
	}

	if pq.ClaimedAt != nil {
		return 0, 0, fmt.Errorf("reward already claimed")
	}

	var quest model.Quest
	model.DB.First(&quest, pq.QuestID)

	player, err := s.GetOrCreatePlayer(pq.PlayerID)
	if err != nil {
		return 0, 0, err
	}

	_, _, _ = s.AddExp(player.ID, quest.RewardExp, "quest", fmt.Sprintf("完成任务: %s", quest.Name), "")
	_ = s.AddGold(player.ID, quest.RewardGold, "quest", fmt.Sprintf("完成任务: %s", quest.Name), "")

	now := time.Now()
	pq.ClaimedAt = &now
	pq.Status = "claimed"
	model.DB.Save(&pq)

	return quest.RewardExp, quest.RewardGold, nil
}

func (s *GameService) RefreshDailyQuests(playerID uint) error {
	today := time.Now().Format("2006-01-02")

	var dailyQuests []model.Quest
	model.DB.Where("active = ? AND is_daily = ?", true, true).Find(&dailyQuests)

	for _, quest := range dailyQuests {
		var count int64
		model.DB.Model(&model.PlayerQuest{}).
			Where("player_id = ? AND quest_id = ? AND DATE(created_at) = ?", playerID, quest.ID, today).
			Count(&count)

		if count == 0 {
			playerQuest := model.PlayerQuest{
				PlayerID: playerID,
				QuestID:  quest.ID,
				Progress: 0,
				Status:   "active",
			}
			model.DB.Create(&playerQuest)
		}
	}

	return nil
}

func (s *GameService) CheckBuildAchievements(playerID uint, buildCount, buildSuccess int) {
	player, _ := s.GetOrCreatePlayer(playerID)

	achievements := []struct {
		code     string
		condition func() bool
	}{
		{"first_build", func() bool { return buildCount >= 1 }},
		{"build_10", func() bool { return buildSuccess >= 10 }},
		{"build_100", func() bool { return buildSuccess >= 100 }},
	}

	for _, a := range achievements {
		if a.condition() {
			s.UnlockAchievement(player.ID, a.code)
		}
	}
}

func (s *GameService) CheckDeployAchievements(playerID uint, deployCount, deploySuccess int, duration int64) {
	player, _ := s.GetOrCreatePlayer(playerID)

	achievements := []struct {
		code     string
		condition func() bool
	}{
		{"first_deploy", func() bool { return deployCount >= 1 }},
		{"deploy_10", func() bool { return deploySuccess >= 10 }},
		{"deploy_100", func() bool { return deploySuccess >= 100 }},
		{"fast_deploy", func() bool { return duration < 30 }},
	}

	for _, a := range achievements {
		if a.condition() {
			s.UnlockAchievement(player.ID, a.code)
		}
	}
}

func (s *GameService) CheckProjectAchievements(playerID uint, projectCount int) {
	player, _ := s.GetOrCreatePlayer(playerID)

	achievements := []struct {
		code     string
		condition func() bool
	}{
		{"first_project", func() bool { return projectCount >= 1 }},
		{"project_5", func() bool { return projectCount >= 5 }},
	}

	for _, a := range achievements {
		if a.condition() {
			s.UnlockAchievement(player.ID, a.code)
		}
	}
}

func (s *GameService) CheckLevelAchievements(player *model.Player) {
	achievements := []struct {
		code     string
		condition func() bool
	}{
		{"legend_dev", func() bool { return player.Level >= 30 }},
	}

	for _, a := range achievements {
		if a.condition() {
			s.UnlockAchievement(player.ID, a.code)
		}
	}
}

func (s *GameService) UnlockAchievement(playerID uint, achievementCode string) error {
	var achievement model.Achievement
	if err := model.DB.Where("code = ?", achievementCode).First(&achievement).Error; err != nil {
		return err
	}

	var count int64
	model.DB.Model(&model.PlayerAchievement{}).
		Where("player_id = ? AND achievement_id = ?", playerID, achievement.ID).
		Count(&count)

	if count > 0 {
		return nil
	}

	playerAchievement := model.PlayerAchievement{
		PlayerID:      playerID,
		AchievementID: achievement.ID,
		UnlockedAt:    time.Now(),
	}

	if err := model.DB.Create(&playerAchievement).Error; err != nil {
		return fmt.Errorf("create player achievement: %w", err)
	}

	if achievement.RewardExp > 0 {
		_, _, _ = s.AddExp(playerID, achievement.RewardExp, "achievement", fmt.Sprintf("解锁成就: %s", achievement.Name), "")
	}
	if achievement.RewardGold > 0 {
		_ = s.AddGold(playerID, achievement.RewardGold, "achievement", fmt.Sprintf("解锁成就: %s", achievement.Name), "")
	}

	return nil
}

func (s *GameService) BuyItem(playerID uint, itemID uint) error {
	var item model.Item
	if err := model.DB.First(&item, itemID).Error; err != nil {
		return fmt.Errorf("item not found: %w", err)
	}

	if !item.CanBuy {
		return fmt.Errorf("item cannot be bought")
	}

	player, err := s.GetOrCreatePlayer(playerID)
	if err != nil {
		return err
	}

	if player.Gold < item.Price {
		return fmt.Errorf("not enough gold")
	}

	player.Gold -= item.Price
	if err := model.DB.Save(player).Error; err != nil {
		return fmt.Errorf("save player: %w", err)
	}

	var inventory model.PlayerInventory
	result := model.DB.Where("player_id = ? AND item_id = ?", playerID, itemID).First(&inventory)
	if result.Error == nil {
		inventory.Quantity++
		model.DB.Save(&inventory)
	} else {
		inventory = model.PlayerInventory{
			PlayerID: playerID,
			ItemID:   itemID,
			Quantity: 1,
			Equipped: false,
		}
		model.DB.Create(&inventory)
	}

	s.LogGameAction(playerID, "shop", fmt.Sprintf("购买: %s", item.Name), 0, -item.Price, "")
	return nil
}

func (s *GameService) UseItem(playerID uint, itemID uint) (string, error) {
	var inventory model.PlayerInventory
	if err := model.DB.Where("player_id = ? AND item_id = ?", playerID, itemID).First(&inventory).Error; err != nil {
		return "", fmt.Errorf("item not found in inventory: %w", err)
	}

	if inventory.Quantity <= 0 {
		return "", fmt.Errorf("item quantity is zero")
	}

	var item model.Item
	model.DB.First(&item, itemID)

	if item.Type != "consumable" {
		return "", fmt.Errorf("only consumable items can be used")
	}

	var effect map[string]interface{}
	json.Unmarshal([]byte(item.Effect), &effect)

	inventory.Quantity--
	if inventory.Quantity <= 0 {
		model.DB.Delete(&inventory)
	} else {
		model.DB.Save(&inventory)
	}

	s.LogGameAction(playerID, "item", fmt.Sprintf("使用: %s", item.Name), 0, 0, item.Effect)

	return item.Effect, nil
}

func (s *GameService) StartBossBattle(playerID uint, bossID uint) (*model.PlayerBossBattle, error) {
	var boss model.Boss
	if err := model.DB.First(&boss, bossID).Error; err != nil {
		return nil, fmt.Errorf("boss not found: %w", err)
	}

	if !boss.Active {
		return nil, fmt.Errorf("boss is not active")
	}

	player, err := s.GetOrCreatePlayer(playerID)
	if err != nil {
		return nil, err
	}

	battle := model.PlayerBossBattle{
		PlayerID:     player.ID,
		BossID:       bossID,
		PlayerHpLeft: 100,
		BossHpLeft:   int(boss.Hp),
		Status:       "active",
	}

	if err := model.DB.Create(&battle).Error; err != nil {
		return nil, fmt.Errorf("create battle: %w", err)
	}

	return &battle, nil
}

func (s *GameService) AttackBoss(battleID uint, damage int) (string, error) {
	var battle model.PlayerBossBattle
	if err := model.DB.First(&battle, battleID).Error; err != nil {
		return "", fmt.Errorf("battle not found: %w", err)
	}

	if battle.Status != "active" {
		return "", fmt.Errorf("battle is not active")
	}

	var boss model.Boss
	model.DB.First(&boss, battle.BossID)

	battle.PlayerDamage += damage
	battle.BossHpLeft -= damage

	bossDamage := int(float64(boss.Attack) * (0.8 + 0.4*float64(time.Now().UnixNano()%100)/100))
	battle.BossDamage += bossDamage
	battle.PlayerHpLeft -= bossDamage

	result := "continue"
	if battle.BossHpLeft <= 0 {
		battle.BossHpLeft = 0
		battle.Status = "victory"
		now := time.Now()
		battle.CompletedAt = &now
		result = "victory"
	} else if battle.PlayerHpLeft <= 0 {
		battle.PlayerHpLeft = 0
		battle.Status = "defeat"
		now := time.Now()
		battle.CompletedAt = &now
		result = "defeat"
	}

	model.DB.Save(&battle)
	return result, nil
}

func (s *GameService) ClaimBossReward(battleID uint) (int, int, error) {
	var battle model.PlayerBossBattle
	if err := model.DB.First(&battle, battleID).Error; err != nil {
		return 0, 0, fmt.Errorf("battle not found: %w", err)
	}

	if battle.Status != "victory" {
		return 0, 0, fmt.Errorf("battle not won")
	}

	if battle.RewardClaimed {
		return 0, 0, fmt.Errorf("reward already claimed")
	}

	var boss model.Boss
	model.DB.First(&boss, battle.BossID)

	player, _ := s.GetOrCreatePlayer(battle.PlayerID)

	_, _, _ = s.AddExp(player.ID, boss.RewardExp, "boss", fmt.Sprintf("击败Boss: %s", boss.Name), "")
	_ = s.AddGold(player.ID, boss.RewardGold, "boss", fmt.Sprintf("击败Boss: %s", boss.Name), "")

	var rewardItems []string
	json.Unmarshal([]byte(boss.RewardItems), &rewardItems)
	for _, itemCode := range rewardItems {
		var item model.Item
		if err := model.DB.Where("code = ?", itemCode).First(&item).Error; err == nil {
			var inventory model.PlayerInventory
			result := model.DB.Where("player_id = ? AND item_id = ?", battle.PlayerID, item.ID).First(&inventory)
			if result.Error == nil {
				inventory.Quantity++
				model.DB.Save(&inventory)
			} else {
				model.DB.Create(&model.PlayerInventory{
					PlayerID: battle.PlayerID,
					ItemID:   item.ID,
					Quantity: 1,
					Equipped: false,
				})
			}
		}
	}

	battle.RewardClaimed = true
	model.DB.Save(&battle)

	return boss.RewardExp, boss.RewardGold, nil
}

func (s *GameService) GetPlayerStats(playerID uint) (map[string]interface{}, error) {
	player, err := s.GetOrCreatePlayer(playerID)
	if err != nil {
		return nil, err
	}

	var buildCount int64
	model.DB.Model(&model.Build{}).Where("user_id = ?", playerID).Count(&buildCount)

	var buildSuccess int64
	model.DB.Model(&model.Build{}).Where("user_id = ? AND status = ?", playerID, "success").Count(&buildSuccess)

	var deployCount int64
	model.DB.Model(&model.Deploy{}).Where("user_id = ?", playerID).Count(&deployCount)

	var deploySuccess int64
	model.DB.Model(&model.Deploy{}).Where("user_id = ? AND status = ?", playerID, "success").Count(&deploySuccess)

	var projectCount int64
	model.DB.Model(&model.Project{}).Where("created_by = ?", playerID).Count(&projectCount)

	var achievementCount int64
	model.DB.Model(&model.PlayerAchievement{}).Where("player_id = ?", player.ID).Count(&achievementCount)

	var questCount int64
	model.DB.Model(&model.PlayerQuest{}).Where("player_id = ? AND status = ?", player.ID, "claimed").Count(&questCount)

	return map[string]interface{}{
		"player":         player,
		"build_count":    buildCount,
		"build_success":  buildSuccess,
		"deploy_count":   deployCount,
		"deploy_success": deploySuccess,
		"project_count":  projectCount,
		"achievement_count": achievementCount,
		"quest_completed": questCount,
	}, nil
}

func (s *GameService) LogGameAction(playerID uint, actionType, action string, expChange, goldChange int, detail string) {
	log := model.GameLog{
		PlayerID:   playerID,
		ActionType: actionType,
		Action:     action,
		ExpChange:  expChange,
		GoldChange: goldChange,
		Detail:     detail,
	}
	model.DB.Create(&log)

	if GameLogFunc != nil {
		GameLogFunc(playerID, actionType, action, expChange, goldChange, detail)
	}
}

func (s *GameService) GetLeaderboard(limit int) ([]map[string]interface{}, error) {
	var players []model.Player
	model.DB.Order("level DESC, exp DESC").Limit(limit).Find(&players)

	var result []map[string]interface{}
	for _, player := range players {
		var user model.User
		model.DB.First(&user, player.UserID)

		result = append(result, map[string]interface{}{
			"player":   player,
			"username": user.Username,
			"nickname": user.Nickname,
		})
	}

	return result, nil
}
