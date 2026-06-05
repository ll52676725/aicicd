package service

import (
	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/logger"
)

var gameService = NewGameService()

func OnBuildComplete(userID uint, buildID uint, success bool, duration int64) {
	if userID == 0 {
		return
	}

	player, err := gameService.GetOrCreatePlayer(userID)
	if err != nil {
		logger.L.Errorf("[游戏化] 获取玩家信息失败: userID=%d, err=%v", userID, err)
		return
	}

	exp := model.CalculateExpReward("build", success, duration)
	gold := model.CalculateGoldReward("build", success, "common")

	if success {
		_, leveledUp, _ := gameService.AddExp(player.ID, exp, "build", "构建完成", "")
		_ = gameService.AddGold(player.ID, gold, "build", "构建完成", "")
		_ = gameService.UpdateQuestProgress(player.ID, "build_success", 1)

		if leveledUp {
			logger.L.Infof("[游戏化] 玩家升级: playerID=%d", player.ID)
		}

		var buildCount int64
		model.DB.Model(&model.Build{}).Where("user_id = ?", userID).Count(&buildCount)

		var buildSuccess int64
		model.DB.Model(&model.Build{}).Where("user_id = ? AND status = ?", userID, "success").Count(&buildSuccess)

		gameService.CheckBuildAchievements(player.ID, int(buildCount), int(buildSuccess))

		logger.L.Infof("[游戏化] 构建完成奖励: playerID=%d, exp=%d, gold=%d", player.ID, exp, gold)
	} else {
		penaltyExp := exp / 2
		_, _, _ = gameService.AddExp(player.ID, -penaltyExp, "build", "构建失败", "")
		logger.L.Infof("[游戏化] 构建失败惩罚: playerID=%d, exp=-%d", player.ID, penaltyExp)
	}
}

func OnDeployComplete(userID uint, deployID uint, success bool, duration int64) {
	if userID == 0 {
		return
	}

	player, err := gameService.GetOrCreatePlayer(userID)
	if err != nil {
		logger.L.Errorf("[游戏化] 获取玩家信息失败: userID=%d, err=%v", userID, err)
		return
	}

	exp := model.CalculateExpReward("deploy", success, duration)
	gold := model.CalculateGoldReward("deploy", success, "common")

	if success {
		_, leveledUp, _ := gameService.AddExp(player.ID, exp, "deploy", "部署完成", "")
		_ = gameService.AddGold(player.ID, gold, "deploy", "部署完成", "")
		_ = gameService.UpdateQuestProgress(player.ID, "deploy_success", 1)

		if leveledUp {
			logger.L.Infof("[游戏化] 玩家升级: playerID=%d", player.ID)
		}

		var deployCount int64
		model.DB.Model(&model.Deploy{}).Where("user_id = ?", userID).Count(&deployCount)

		var deploySuccess int64
		model.DB.Model(&model.Deploy{}).Where("user_id = ? AND status = ?", userID, "success").Count(&deploySuccess)

		gameService.CheckDeployAchievements(player.ID, int(deployCount), int(deploySuccess), duration)

		logger.L.Infof("[游戏化] 部署完成奖励: playerID=%d, exp=%d, gold=%d", player.ID, exp, gold)
	} else {
		penaltyExp := exp / 2
		_, _, _ = gameService.AddExp(player.ID, -penaltyExp, "deploy", "部署失败", "")
		logger.L.Infof("[游戏化] 部署失败惩罚: playerID=%d, exp=-%d", player.ID, penaltyExp)
	}
}

func OnProjectCreate(userID uint, projectID uint) {
	if userID == 0 {
		return
	}

	player, err := gameService.GetOrCreatePlayer(userID)
	if err != nil {
		logger.L.Errorf("[游戏化] 获取玩家信息失败: userID=%d, err=%v", userID, err)
		return
	}

	exp := model.CalculateExpReward("project", true, 0)
	gold := model.CalculateGoldReward("project", true, "common")

	_, _, _ = gameService.AddExp(player.ID, exp, "project", "创建项目", "")
	_ = gameService.AddGold(player.ID, gold, "project", "创建项目", "")
	_ = gameService.UpdateQuestProgress(player.ID, "project_count", 1)

	var projectCount int64
	model.DB.Model(&model.Project{}).Where("created_by = ?", userID).Count(&projectCount)

	gameService.CheckProjectAchievements(player.ID, int(projectCount))

	logger.L.Infof("[游戏化] 创建项目奖励: playerID=%d, exp=%d, gold=%d", player.ID, exp, gold)
}
