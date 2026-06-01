package api

import (
	"net/http"
	"strconv"

	"github.com/cicd/cicd/internal/middleware"
	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/logger"
	"github.com/cicd/cicd/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// PipelineHandler 处理流水线相关的 HTTP 请求
type PipelineHandler struct{}

// NewPipelineHandler 创建流水线处理器实例
//
// 返回:
//   - *PipelineHandler: 流水线处理器实例
func NewPipelineHandler() *PipelineHandler {
	return &PipelineHandler{}
}

// CreatePipelineRequest 创建流水线的请求参数
type CreatePipelineRequest struct {
	Name        string `json:"name" binding:"required"` // 流水线名称
	Description string `json:"description"`              // 流水线描述
	ProjectID   uint   `json:"project_id" binding:"required"` // 所属项目 ID
	Config      string `json:"config" binding:"required"`    // 流水线配置（YAML 格式）
	TriggerType string `json:"trigger_type"`              // 触发类型：manual/webhook/schedule
}

// List 获取流水线列表，支持分页和项目 ID 筛选
//
// 参数:
//   - c: Gin 上下文，支持 query 参数 page/size/project_id
func (h *PipelineHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	projectID := c.Query("project_id")

	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}

	db := model.DB.Model(&model.Pipeline{})
	if projectID != "" {
		db = db.Where("project_id = ?", projectID)
	}

	var total int64
	db.Count(&total)

	var pipelines []model.Pipeline
	db.Offset((page - 1) * size).Limit(size).Order("id DESC").Find(&pipelines)

	logger.L.Infof("[API][Pipeline] 查询流水线列表: page=%d, size=%d, project_id=%s, total=%d", page, size, projectID, total)
	response.OKPage(c, pipelines, total, page, size)
}

// Get 获取单条流水线详情
//
// 参数:
//   - c: Gin 上下文，路径参数 id 为流水线 ID
func (h *PipelineHandler) Get(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][Pipeline] 获取流水线失败，无效ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	var pipeline model.Pipeline
	if err := model.DB.First(&pipeline, id).Error; err != nil {
		logger.L.Warnf("[API][Pipeline] 流水线不存在: id=%d", id)
		response.Fail(c, http.StatusNotFound, "pipeline not found")
		return
	}

	logger.L.Infof("[API][Pipeline] 获取流水线详情: id=%d, name=%s", id, pipeline.Name)
	response.OK(c, pipeline)
}

// Create 创建新流水线，会先校验流水线配置格式
//
// 参数:
//   - c: Gin 上下文，请求体为 CreatePipelineRequest
func (h *PipelineHandler) Create(c *gin.Context) {
	var req CreatePipelineRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][Pipeline] 创建流水线失败，参数错误: %v", err)
		response.Fail(c, http.StatusBadRequest, "invalid request: "+err.Error())
		return
	}

	if _, err := model.ParsePipelineConfig(req.Config); err != nil {
		logger.L.Warnf("[API][Pipeline] 创建流水线失败，配置格式错误: project_id=%d, err=%v", req.ProjectID, err)
		response.Fail(c, http.StatusBadRequest, "invalid pipeline config: "+err.Error())
		return
	}

	triggerType := req.TriggerType
	if triggerType == "" {
		triggerType = model.TriggerManual
	}

	pipeline := model.Pipeline{
		Name:        req.Name,
		Description: req.Description,
		ProjectID:   req.ProjectID,
		Config:      req.Config,
		TriggerType: triggerType,
		UserID:      middleware.GetUserID(c),
		Status:      1,
	}

	if err := model.DB.Create(&pipeline).Error; err != nil {
		logger.L.Errorf("[API][Pipeline] 创建流水线失败，数据库错误: name=%s, err=%v", req.Name, err)
		response.Fail(c, http.StatusInternalServerError, "create pipeline failed")
		return
	}

	logger.L.Infof("[API][Pipeline] 创建流水线成功: id=%d, name=%s, project_id=%d", pipeline.ID, pipeline.Name, pipeline.ProjectID)
	response.OK(c, pipeline)
}

// Update 更新流水线信息，会校验新配置格式
//
// 参数:
//   - c: Gin 上下文，路径参数 id 为流水线 ID，请求体为 CreatePipelineRequest
func (h *PipelineHandler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][Pipeline] 更新流水线失败，无效ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	var pipeline model.Pipeline
	if err := model.DB.First(&pipeline, id).Error; err != nil {
		logger.L.Warnf("[API][Pipeline] 更新流水线失败，流水线不存在: id=%d", id)
		response.Fail(c, http.StatusNotFound, "pipeline not found")
		return
	}

	var req CreatePipelineRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][Pipeline] 更新流水线失败，参数错误: id=%d, err=%v", id, err)
		response.Fail(c, http.StatusBadRequest, "invalid request")
		return
	}

	if req.Config != "" {
		if _, err := model.ParsePipelineConfig(req.Config); err != nil {
			logger.L.Warnf("[API][Pipeline] 更新流水线失败，配置格式错误: id=%d, err=%v", id, err)
			response.Fail(c, http.StatusBadRequest, "invalid pipeline config: "+err.Error())
			return
		}
	}

	updates := map[string]interface{}{
		"name":        req.Name,
		"description": req.Description,
		"config":      req.Config,
	}
	if req.TriggerType != "" {
		updates["trigger_type"] = req.TriggerType
	}

	model.DB.Model(&pipeline).Updates(updates)
	model.DB.First(&pipeline, id)
	logger.L.Infof("[API][Pipeline] 更新流水线成功: id=%d, name=%s", id, pipeline.Name)
	response.OK(c, pipeline)
}

// Delete 删除流水线
//
// 参数:
//   - c: Gin 上下文，路径参数 id 为流水线 ID
func (h *PipelineHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][Pipeline] 删除流水线失败，无效ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	if err := model.DB.Delete(&model.Pipeline{}, id).Error; err != nil {
		logger.L.Errorf("[API][Pipeline] 删除流水线失败，数据库错误: id=%d, err=%v", id, err)
		response.Fail(c, http.StatusInternalServerError, "delete pipeline failed")
		return
	}

	logger.L.Infof("[API][Pipeline] 删除流水线成功: id=%d", id)
	response.OK(c, nil)
}
