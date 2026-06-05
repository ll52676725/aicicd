package api

import (
	"net/http"
	"strconv"

	"github.com/cicd/cicd/internal/middleware"
	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/response"
	"github.com/cicd/cicd/internal/service"
	"github.com/gin-gonic/gin"
)

type GameHandler struct {
	gameService *service.GameService
}

func NewGameHandler() *GameHandler {
	return &GameHandler{
		gameService: service.NewGameService(),
	}
}

func (h *GameHandler) GetPlayer(c *gin.Context) {
	userID := middleware.GetUserID(c)
	player, err := h.gameService.GetOrCreatePlayer(userID)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "获取玩家信息失败")
		return
	}
	response.OK(c, player)
}

func (h *GameHandler) GetPlayerStats(c *gin.Context) {
	userID := middleware.GetUserID(c)
	stats, err := h.gameService.GetPlayerStats(userID)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "获取玩家统计失败")
		return
	}
	response.OK(c, stats)
}

func (h *GameHandler) ListAchievements(c *gin.Context) {
	var achievements []model.Achievement
	model.DB.Find(&achievements)
	response.OK(c, achievements)
}

func (h *GameHandler) GetPlayerAchievements(c *gin.Context) {
	userID := middleware.GetUserID(c)
	player, _ := h.gameService.GetOrCreatePlayer(userID)

	var playerAchievements []model.PlayerAchievement
	model.DB.Where("player_id = ?", player.ID).Find(&playerAchievements)

	response.OK(c, playerAchievements)
}

func (h *GameHandler) ListQuests(c *gin.Context) {
	var quests []model.Quest
	model.DB.Where("active = ?", true).Find(&quests)
	response.OK(c, quests)
}

func (h *GameHandler) GetPlayerQuests(c *gin.Context) {
	userID := middleware.GetUserID(c)
	player, _ := h.gameService.GetOrCreatePlayer(userID)

	type QuestWithDetail struct {
		model.PlayerQuest
		Quest model.Quest `json:"quest"`
	}

	var playerQuests []QuestWithDetail
	model.DB.Model(&model.PlayerQuest{}).
		Where("player_id = ?", player.ID).
		Joins("JOIN game_quests ON game_quests.id = game_player_quests.quest_id").
		Preload("Quest").
		Find(&playerQuests)

	response.OK(c, playerQuests)
}

func (h *GameHandler) ClaimQuestReward(c *gin.Context) {
	id, _ := strconv.ParseUint(c.Param("id"), 10, 32)
	exp, gold, err := h.gameService.ClaimQuestReward(uint(id))
	if err != nil {
		response.Fail(c, http.StatusBadRequest, err.Error())
		return
	}
	response.OK(c, gin.H{"exp": exp, "gold": gold})
}

func (h *GameHandler) RefreshDailyQuests(c *gin.Context) {
	userID := middleware.GetUserID(c)
	player, _ := h.gameService.GetOrCreatePlayer(userID)
	err := h.gameService.RefreshDailyQuests(player.ID)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "刷新日常任务失败")
		return
	}
	response.OK(c, nil)
}

func (h *GameHandler) ListItems(c *gin.Context) {
	var items []model.Item
	model.DB.Find(&items)
	response.OK(c, items)
}

func (h *GameHandler) GetPlayerInventory(c *gin.Context) {
	userID := middleware.GetUserID(c)
	player, _ := h.gameService.GetOrCreatePlayer(userID)

	type InventoryWithItem struct {
		model.PlayerInventory
		Item model.Item `json:"item"`
	}

	var inventory []InventoryWithItem
	model.DB.Model(&model.PlayerInventory{}).
		Where("player_id = ?", player.ID).
		Joins("JOIN game_items ON game_items.id = game_player_inventories.item_id").
		Preload("Item").
		Find(&inventory)

	response.OK(c, inventory)
}

func (h *GameHandler) BuyItem(c *gin.Context) {
	var req struct {
		ItemID uint `json:"item_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数错误")
		return
	}

	userID := middleware.GetUserID(c)
	err := h.gameService.BuyItem(userID, req.ItemID)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, err.Error())
		return
	}
	response.OK(c, nil)
}

func (h *GameHandler) UseItem(c *gin.Context) {
	id, _ := strconv.ParseUint(c.Param("id"), 10, 32)
	userID := middleware.GetUserID(c)
	effect, err := h.gameService.UseItem(userID, uint(id))
	if err != nil {
		response.Fail(c, http.StatusBadRequest, err.Error())
		return
	}
	response.OK(c, gin.H{"effect": effect})
}

func (h *GameHandler) ListBosses(c *gin.Context) {
	var bosses []model.Boss
	model.DB.Where("active = ?", true).Find(&bosses)
	response.OK(c, bosses)
}

func (h *GameHandler) StartBossBattle(c *gin.Context) {
	var req struct {
		BossID uint `json:"boss_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数错误")
		return
	}

	userID := middleware.GetUserID(c)
	battle, err := h.gameService.StartBossBattle(userID, req.BossID)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, err.Error())
		return
	}
	response.OK(c, battle)
}

func (h *GameHandler) AttackBoss(c *gin.Context) {
	id, _ := strconv.ParseUint(c.Param("id"), 10, 32)
	var req struct {
		Damage int `json:"damage"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数错误")
		return
	}

	result, err := h.gameService.AttackBoss(uint(id), req.Damage)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, err.Error())
		return
	}
	response.OK(c, gin.H{"result": result})
}

func (h *GameHandler) ClaimBossReward(c *gin.Context) {
	id, _ := strconv.ParseUint(c.Param("id"), 10, 32)
	exp, gold, err := h.gameService.ClaimBossReward(uint(id))
	if err != nil {
		response.Fail(c, http.StatusBadRequest, err.Error())
		return
	}
	response.OK(c, gin.H{"exp": exp, "gold": gold})
}

func (h *GameHandler) GetPlayerBattles(c *gin.Context) {
	userID := middleware.GetUserID(c)
	player, _ := h.gameService.GetOrCreatePlayer(userID)

	type BattleWithBoss struct {
		model.PlayerBossBattle
		Boss model.Boss `json:"boss"`
	}

	var battles []BattleWithBoss
	model.DB.Model(&model.PlayerBossBattle{}).
		Where("player_id = ?", player.ID).
		Joins("JOIN game_bosses ON game_bosses.id = game_player_boss_battles.boss_id").
		Preload("Boss").
		Order("created_at DESC").
		Limit(20).
		Find(&battles)

	response.OK(c, battles)
}

func (h *GameHandler) ListSkills(c *gin.Context) {
	var skills []model.Skill
	model.DB.Find(&skills)
	response.OK(c, skills)
}

func (h *GameHandler) GetPlayerSkills(c *gin.Context) {
	userID := middleware.GetUserID(c)
	player, _ := h.gameService.GetOrCreatePlayer(userID)

	type SkillWithDetail struct {
		model.PlayerSkill
		Skill model.Skill `json:"skill"`
	}

	var playerSkills []SkillWithDetail
	model.DB.Model(&model.PlayerSkill{}).
		Where("player_id = ?", player.ID).
		Joins("JOIN game_skills ON game_skills.id = game_player_skills.skill_id").
		Preload("Skill").
		Find(&playerSkills)

	response.OK(c, playerSkills)
}

func (h *GameHandler) GetGameLogs(c *gin.Context) {
	userID := middleware.GetUserID(c)
	player, _ := h.gameService.GetOrCreatePlayer(userID)

	var logs []model.GameLog
	model.DB.Where("player_id = ?", player.ID).
		Order("created_at DESC").
		Limit(50).
		Find(&logs)

	response.OK(c, logs)
}

func (h *GameHandler) GetLeaderboard(c *gin.Context) {
	limit := 20
	if l := c.Query("limit"); l != "" {
		limit, _ = strconv.Atoi(l)
	}
	leaderboard, err := h.gameService.GetLeaderboard(limit)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "获取排行榜失败")
		return
	}
	response.OK(c, leaderboard)
}
