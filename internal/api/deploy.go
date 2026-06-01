package api

import (
	"net/http"
	"strconv"

	"github.com/cicd/cicd/internal/middleware"
	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/logger"
	"github.com/cicd/cicd/internal/pkg/response"
	"github.com/cicd/cicd/internal/service/deploy"
	"github.com/gin-gonic/gin"
)

// DeployHandler 处理部署相关的 HTTP 请求
type DeployHandler struct{}

// NewDeployHandler 创建部署处理器实例
//
// 返回:
//   - *DeployHandler: 部署处理器实例
func NewDeployHandler() *DeployHandler {
	return &DeployHandler{}
}

// TriggerDeployRequest 触发部署的请求参数
type TriggerDeployRequest struct {
	BuildID   uint   `json:"build_id" binding:"required"`   // 构建 ID
	ProjectID uint   `json:"project_id" binding:"required"` // 项目 ID
	Strategy  string `json:"strategy" binding:"required"`   // 部署策略：rolling/bluegreen/canary
	Config    string `json:"config"`                        // 部署配置
}

// List 获取部署列表，支持分页、项目 ID 和状态筛选
//
// 参数:
//   - c: Gin 上下文，支持 query 参数 page/size/project_id/status
func (h *DeployHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	projectID := c.Query("project_id")
	status := c.Query("status")

	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}

	db := model.DB.Model(&model.Deploy{})
	if projectID != "" {
		db = db.Where("project_id = ?", projectID)
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}

	var total int64
	db.Count(&total)

	var deploys []model.Deploy
	db.Offset((page - 1) * size).Limit(size).Order("id DESC").Find(&deploys)

	logger.L.Infof("[API][Deploy] 查询部署列表: page=%d, size=%d, project_id=%s, status=%s, total=%d", page, size, projectID, status, total)
	response.OKPage(c, deploys, total, page, size)
}

// Get 获取单条部署详情，包含部署主机信息
//
// 参数:
//   - c: Gin 上下文，路径参数 id 为部署 ID
func (h *DeployHandler) Get(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][Deploy] 获取部署失败，无效ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	var d model.Deploy
	if err := model.DB.First(&d, id).Error; err != nil {
		logger.L.Warnf("[API][Deploy] 部署不存在: id=%d", id)
		response.Fail(c, http.StatusNotFound, "deploy not found")
		return
	}

	var hosts []model.DeployHost
	model.DB.Where("deploy_id = ?", id).Find(&hosts)

	logger.L.Infof("[API][Deploy] 获取部署详情: id=%d, project_id=%d, hosts=%d", id, d.ProjectID, len(hosts))
	response.OK(c, gin.H{
		"deploy": d,
		"hosts":  hosts,
	})
}

// Trigger 触发新的部署任务，创建部署记录后异步执行部署
//
// 参数:
//   - c: Gin 上下文，请求体为 TriggerDeployRequest
func (h *DeployHandler) Trigger(c *gin.Context) {
	var req TriggerDeployRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][Deploy] 触发部署失败，参数错误: %v", err)
		response.Fail(c, http.StatusBadRequest, "invalid request: "+err.Error())
		return
	}

	d := model.Deploy{
		BuildID:   req.BuildID,
		ProjectID: req.ProjectID,
		Strategy:  req.Strategy,
		Config:    req.Config,
		Status:    model.DeployStatusPending,
		UserID:    middleware.GetUserID(c),
	}
	if err := model.DB.Create(&d).Error; err != nil {
		logger.L.Errorf("[API][Deploy] 触发部署失败，创建记录失败: project_id=%d, build_id=%d, err=%v", req.ProjectID, req.BuildID, err)
		response.Fail(c, http.StatusInternalServerError, "create deploy record failed")
		return
	}

	go func() {
		deploySvc := deploy.NewDeployService()
		deploySvc.Execute(&d)
	}()

	logger.L.Infof("[API][Deploy] 触发部署成功: id=%d, project_id=%d, build_id=%d, strategy=%s", d.ID, req.ProjectID, req.BuildID, req.Strategy)
	response.OK(c, d)
}

// Rollback 回滚部署到上一个版本
//
// 参数:
//   - c: Gin 上下文，路径参数 id 为部署 ID
func (h *DeployHandler) Rollback(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][Deploy] 回滚部署失败，无效ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	var d model.Deploy
	if err := model.DB.First(&d, id).Error; err != nil {
		logger.L.Warnf("[API][Deploy] 回滚部署失败，部署不存在: id=%d", id)
		response.Fail(c, http.StatusNotFound, "deploy not found")
		return
	}

	deploySvc := deploy.NewDeployService()
	if err := deploySvc.Rollback(&d); err != nil {
		logger.L.Errorf("[API][Deploy] 回滚部署失败: id=%d, err=%v", id, err)
		response.Fail(c, http.StatusInternalServerError, "rollback failed: "+err.Error())
		return
	}

	logger.L.Infof("[API][Deploy] 回滚部署成功: id=%d, project_id=%d", id, d.ProjectID)
	response.OK(c, d)
}
