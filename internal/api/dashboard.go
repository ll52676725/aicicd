package api

import (
	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/logger"
	"github.com/cicd/cicd/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// DashboardHandler 处理仪表盘相关的 HTTP 请求
type DashboardHandler struct{}

// NewDashboardHandler 创建仪表盘处理器实例
//
// 返回:
//   - *DashboardHandler: 仪表盘处理器实例
func NewDashboardHandler() *DashboardHandler {
	return &DashboardHandler{}
}

// Stats 获取仪表盘统计数据，包括项目、流水线、构建、部署数量及最近构建信息
//
// 参数:
//   - c: Gin 上下文
//
// 返回:
//   - project_count: 项目总数
//   - pipeline_count: 流水线总数
//   - build_count: 构建总数
//   - deploy_count: 部署总数
//   - success_builds: 成功构建数
//   - failed_builds: 失败构建数
//   - recent_builds: 最近10条构建记录
func (h *DashboardHandler) Stats(c *gin.Context) {
	var projectCount, pipelineCount, buildCount, deployCount int64

	model.DB.Model(&model.Project{}).Count(&projectCount)
	model.DB.Model(&model.Pipeline{}).Count(&pipelineCount)
	model.DB.Model(&model.Build{}).Count(&buildCount)
	model.DB.Model(&model.Deploy{}).Count(&deployCount)

	var recentBuilds []model.Build
	model.DB.Order("id DESC").Limit(10).Find(&recentBuilds)

	var successBuilds, failedBuilds int64
	model.DB.Model(&model.Build{}).Where("status = ?", model.BuildStatusSuccess).Count(&successBuilds)
	model.DB.Model(&model.Build{}).Where("status = ?", model.BuildStatusFailed).Count(&failedBuilds)

	logger.L.Infof("[API][Dashboard] 获取统计数据: projects=%d, pipelines=%d, builds=%d, deploys=%d, success=%d, failed=%d",
		projectCount, pipelineCount, buildCount, deployCount, successBuilds, failedBuilds)

	response.OK(c, gin.H{
		"project_count":  projectCount,
		"pipeline_count": pipelineCount,
		"build_count":    buildCount,
		"deploy_count":   deployCount,
		"success_builds": successBuilds,
		"failed_builds":  failedBuilds,
		"recent_builds":  recentBuilds,
	})
}
