package api

import (
	"net/http"
	"strconv"

	"github.com/cicd/cicd/internal/middleware"
	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/logger"
	"github.com/cicd/cicd/internal/pkg/response"
	"github.com/cicd/cicd/internal/service"
	"github.com/gin-gonic/gin"
)

// BuildHandler 处理构建相关的 HTTP 请求
type BuildHandler struct{}

// NewBuildHandler 创建构建处理器实例
//
// 返回:
//   - *BuildHandler: 构建处理器实例
func NewBuildHandler() *BuildHandler {
	return &BuildHandler{}
}

// TriggerBuildRequest 触发构建的请求参数
type TriggerBuildRequest struct {
	ProjectID   uint   `json:"project_id" binding:"required"` // 项目 ID
	PipelineID  uint   `json:"pipeline_id"`                   // 流水线 ID（可选）
	Branch      string `json:"branch"`                        // 构建分支，默认使用项目配置分支
	TriggerType string `json:"trigger_type"`                  // 触发类型：manual/webhook/schedule
}

// List 获取构建列表，支持分页、项目 ID 和状态筛选
//
// 参数:
//   - c: Gin 上下文，支持 query 参数 page/size/project_id/status
func (h *BuildHandler) List(c *gin.Context) {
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

	db := model.DB.Model(&model.Build{})
	if projectID != "" {
		db = db.Where("project_id = ?", projectID)
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}

	var total int64
	db.Count(&total)

	var builds []model.Build
	db.Offset((page - 1) * size).Limit(size).Order("id DESC").Find(&builds)

	logger.L.Infof("[API][Build] 查询构建列表: page=%d, size=%d, project_id=%s, status=%s, total=%d", page, size, projectID, status, total)
	response.OKPage(c, builds, total, page, size)
}

// Get 获取单条构建详情
//
// 参数:
//   - c: Gin 上下文，路径参数 id 为构建 ID
func (h *BuildHandler) Get(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][Build] 获取构建失败，无效ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	var build model.Build
	if err := model.DB.First(&build, id).Error; err != nil {
		logger.L.Warnf("[API][Build] 构建不存在: id=%d", id)
		response.Fail(c, http.StatusNotFound, "build not found")
		return
	}

	logger.L.Infof("[API][Build] 获取构建详情: id=%d, project_id=%d", id, build.ProjectID)
	response.OK(c, build)
}

// Trigger 触发新的构建任务
//
// 参数:
//   - c: Gin 上下文，请求体为 TriggerBuildRequest
func (h *BuildHandler) Trigger(c *gin.Context) {
	var req TriggerBuildRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][Build] 触发构建失败，参数错误: %v", err)
		response.Fail(c, http.StatusBadRequest, "invalid request: "+err.Error())
		return
	}

	var project model.Project
	if err := model.DB.First(&project, req.ProjectID).Error; err != nil {
		logger.L.Warnf("[API][Build] 触发构建失败，项目不存在: project_id=%d", req.ProjectID)
		response.Fail(c, http.StatusNotFound, "project not found")
		return
	}

	branch := req.Branch
	if branch == "" {
		branch = project.GitBranch
	}

	triggerType := req.TriggerType
	if triggerType == "" {
		triggerType = model.TriggerManual
	}

	buildSvc := service.NewBuildService()
	build, err := buildSvc.Trigger(service.TriggerParams{
		ProjectID:   req.ProjectID,
		PipelineID:  req.PipelineID,
		Branch:      branch,
		TriggerType: triggerType,
		UserID:      middleware.GetUserID(c),
	})
	if err != nil {
		logger.L.Errorf("[API][Build] 触发构建失败: project_id=%d, branch=%s, err=%v", req.ProjectID, branch, err)
		response.Fail(c, http.StatusInternalServerError, "trigger build failed: "+err.Error())
		return
	}

	logger.L.Infof("[API][Build] 触发构建成功: id=%d, project_id=%d, branch=%s", build.ID, req.ProjectID, branch)
	response.OK(c, build)
}

// Cancel 取消正在执行的构建
//
// 参数:
//   - c: Gin 上下文，路径参数 id 为构建 ID
func (h *BuildHandler) Cancel(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][Build] 取消构建失败，无效ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	buildSvc := service.NewBuildService()
	if err := buildSvc.Cancel(uint(id)); err != nil {
		logger.L.Errorf("[API][Build] 取消构建失败: id=%d, err=%v", id, err)
		response.Fail(c, http.StatusInternalServerError, "cancel build failed: "+err.Error())
		return
	}

	logger.L.Infof("[API][Build] 取消构建成功: id=%d", id)
	response.OK(c, nil)
}

// GetLogs 获取构建的日志记录
//
// 参数:
//   - c: Gin 上下文，路径参数 id 为构建 ID
func (h *BuildHandler) GetLogs(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][Build] 获取构建日志失败，无效ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	var logs []model.BuildLog
	model.DB.Where("build_id = ?", id).Order("timestamp ASC").Find(&logs)

	logger.L.Infof("[API][Build] 获取构建日志: build_id=%d, count=%d", id, len(logs))
	response.OK(c, logs)
}
