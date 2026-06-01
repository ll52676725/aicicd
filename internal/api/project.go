// Package api 提供 CI/CD 平台的 HTTP API 处理器，
// 涵盖项目、流水线、构建、部署、仪表盘和 WebSocket 等模块的接口实现。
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

// ProjectHandler 处理项目相关的 HTTP 请求
type ProjectHandler struct{}

// NewProjectHandler 创建项目处理器实例
//
// 返回:
//   - *ProjectHandler: 项目处理器实例
func NewProjectHandler() *ProjectHandler {
	return &ProjectHandler{}
}

// CreateProjectRequest 创建项目的请求参数
type CreateProjectRequest struct {
	Name        string `json:"name" binding:"required"`        // 项目名称
	Description string `json:"description"`                     // 项目描述
	Type        string `json:"type" binding:"required"`        // 项目类型
	GitURL      string `json:"git_url" binding:"required"`     // Git 仓库地址
	GitBranch   string `json:"git_branch"`                      // Git 分支，默认 main
	GitAuthType string `json:"git_auth_type"`                   // Git 认证类型：none/ssh/password
	GitUsername string `json:"git_username"`                    // Git 用户名（密码认证时使用）
	GitPassword string `json:"git_password"`                    // Git 密码（密码认证时使用）
	GitKeyPath  string `json:"git_key_path"`                    // SSH 私钥路径（SSH 认证时使用）
	DeployType  string `json:"deploy_type" binding:"required"` // 部署类型
	DeployCfg   string `json:"deploy_config"`                   // 部署配置
	EnvVars     string `json:"env_vars"`                        // 环境变量
}

// UpdateProjectRequest 更新项目的请求参数，所有字段均为指针类型以支持部分更新
type UpdateProjectRequest struct {
	Name        *string `json:"name"`         // 项目名称
	Description *string `json:"description"`  // 项目描述
	Type        *string `json:"type"`         // 项目类型
	GitURL      *string `json:"git_url"`      // Git 仓库地址
	GitBranch   *string `json:"git_branch"`   // Git 分支
	GitAuthType *string `json:"git_auth_type"` // Git 认证类型
	GitUsername *string `json:"git_username"` // Git 用户名
	GitPassword *string `json:"git_password"` // Git 密码
	GitKeyPath  *string `json:"git_key_path"` // SSH 私钥路径
	DeployType  *string `json:"deploy_type"`  // 部署类型
	DeployCfg   *string `json:"deploy_config"` // 部署配置
	EnvVars     *string `json:"env_vars"`     // 环境变量
	Status      *int    `json:"status"`       // 项目状态
}

// List 获取项目列表，支持分页、关键词搜索和类型筛选
//
// 参数:
//   - c: Gin 上下文，支持 query 参数 page/size/keyword/type
func (h *ProjectHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	keyword := c.Query("keyword")
	projectType := c.Query("type")

	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}

	db := model.DB.Model(&model.Project{})
	if keyword != "" {
		db = db.Where("name LIKE ?", "%"+keyword+"%")
	}
	if projectType != "" {
		db = db.Where("type = ?", projectType)
	}

	var total int64
	db.Count(&total)

	var projects []model.Project
	db.Offset((page - 1) * size).Limit(size).Order("id DESC").Find(&projects)

	logger.L.Infof("[API][Project] 查询项目列表: page=%d, size=%d, keyword=%s, type=%s, total=%d", page, size, keyword, projectType, total)
	response.OKPage(c, projects, total, page, size)
}

// Get 获取单个项目详情
//
// 参数:
//   - c: Gin 上下文，路径参数 id 为项目 ID
func (h *ProjectHandler) Get(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][Project] 获取项目失败，无效ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	var project model.Project
	if err := model.DB.First(&project, id).Error; err != nil {
		logger.L.Warnf("[API][Project] 项目不存在: id=%d", id)
		response.Fail(c, http.StatusNotFound, "project not found")
		return
	}

	logger.L.Infof("[API][Project] 获取项目详情: id=%d, name=%s", id, project.Name)
	response.OK(c, project)
}

// Create 创建新项目
//
// 参数:
//   - c: Gin 上下文，请求体为 CreateProjectRequest
func (h *ProjectHandler) Create(c *gin.Context) {
	var req CreateProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][Project] 创建项目失败，参数错误: %v", err)
		response.Fail(c, http.StatusBadRequest, "invalid request: "+err.Error())
		return
	}

	project := model.Project{
		Name:        req.Name,
		Description: req.Description,
		Type:        req.Type,
		GitURL:      req.GitURL,
		GitBranch:   req.GitBranch,
		GitAuthType: req.GitAuthType,
		GitUsername: req.GitUsername,
		GitPassword: req.GitPassword,
		GitKeyPath:  req.GitKeyPath,
		DeployType:  req.DeployType,
		DeployCfg:   req.DeployCfg,
		EnvVars:     req.EnvVars,
		UserID:      middleware.GetUserID(c),
		Status:      1,
	}

	if project.GitBranch == "" {
		project.GitBranch = "main"
	}
	if project.GitAuthType == "" {
		project.GitAuthType = model.GitAuthNone
	}

	if err := model.DB.Create(&project).Error; err != nil {
		logger.L.Errorf("[API][Project] 创建项目失败，数据库错误: name=%s, err=%v", req.Name, err)
		response.Fail(c, http.StatusInternalServerError, "create project failed")
		return
	}

	logger.L.Infof("[API][Project] 创建项目成功: id=%d, name=%s", project.ID, project.Name)
	response.OK(c, project)
}

// Update 更新项目信息，支持部分字段更新
//
// 参数:
//   - c: Gin 上下文，路径参数 id 为项目 ID，请求体为 UpdateProjectRequest
func (h *ProjectHandler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][Project] 更新项目失败，无效ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	var project model.Project
	if err := model.DB.First(&project, id).Error; err != nil {
		logger.L.Warnf("[API][Project] 更新项目失败，项目不存在: id=%d", id)
		response.Fail(c, http.StatusNotFound, "project not found")
		return
	}

	var req UpdateProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][Project] 更新项目失败，参数错误: id=%d, err=%v", id, err)
		response.Fail(c, http.StatusBadRequest, "invalid request")
		return
	}

	updates := map[string]interface{}{}
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.Type != nil {
		updates["type"] = *req.Type
	}
	if req.GitURL != nil {
		updates["git_url"] = *req.GitURL
	}
	if req.GitBranch != nil {
		updates["git_branch"] = *req.GitBranch
	}
	if req.GitAuthType != nil {
		updates["git_auth_type"] = *req.GitAuthType
	}
	if req.GitUsername != nil {
		updates["git_username"] = *req.GitUsername
	}
	if req.GitPassword != nil {
		updates["git_password"] = *req.GitPassword
	}
	if req.GitKeyPath != nil {
		updates["git_key_path"] = *req.GitKeyPath
	}
	if req.DeployType != nil {
		updates["deploy_type"] = *req.DeployType
	}
	if req.DeployCfg != nil {
		updates["deploy_config"] = *req.DeployCfg
	}
	if req.EnvVars != nil {
		updates["env_vars"] = *req.EnvVars
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}

	if len(updates) > 0 {
		model.DB.Model(&project).Updates(updates)
	}

	model.DB.First(&project, id)
	logger.L.Infof("[API][Project] 更新项目成功: id=%d, fields=%v", id, updates)
	response.OK(c, project)
}

// Delete 删除项目
//
// 参数:
//   - c: Gin 上下文，路径参数 id 为项目 ID
func (h *ProjectHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][Project] 删除项目失败，无效ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	if err := model.DB.Delete(&model.Project{}, id).Error; err != nil {
		logger.L.Errorf("[API][Project] 删除项目失败，数据库错误: id=%d, err=%v", id, err)
		response.Fail(c, http.StatusInternalServerError, "delete project failed")
		return
	}

	logger.L.Infof("[API][Project] 删除项目成功: id=%d", id)
	response.OK(c, nil)
}
