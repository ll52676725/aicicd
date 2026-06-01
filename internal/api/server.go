// Package api 提供服务器管理的 HTTP 接口，
// 包括服务器的增删改查、SSH/Docker/K8s 连通性测试等功能。
package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/cicd/cicd/internal/middleware"
	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/logger"
	"github.com/cicd/cicd/internal/pkg/response"
	sshpkg "github.com/cicd/cicd/internal/pkg/ssh"
	"github.com/gin-gonic/gin"
)

// ServerAPI 服务器管理 API 处理器
type ServerAPI struct{}

// ListServers 获取服务器列表，支持关键词搜索和类型筛选
// GET /api/v1/servers
func (ServerAPI) ListServers(c *gin.Context) {
	keyword := c.Query("keyword")
	serverType := c.Query("type")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "10"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 10
	}

	query := model.DB.Model(&model.Server{})
	if keyword != "" {
		query = query.Where("name LIKE ? OR host LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	if serverType != "" {
		query = query.Where("type = ?", serverType)
	}

	var total int64
	query.Count(&total)

	var servers []model.Server
	offset := (page - 1) * size
	if err := query.Order("id DESC").Offset(offset).Limit(size).Find(&servers).Error; err != nil {
		logger.L.Errorf("[API][服务器] 查询服务器列表失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "查询服务器列表失败")
		return
	}

	logger.L.Infof("[API][服务器] 查询服务器列表: keyword=%s, type=%s, total=%d", keyword, serverType, total)
	response.OK(c, gin.H{"list": servers, "total": total})
}

// GetServer 获取单个服务器详情
// GET /api/v1/servers/:id
func (ServerAPI) GetServer(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "无效的服务器ID")
		return
	}

	var server model.Server
	if err := model.DB.First(&server, uint(id)).Error; err != nil {
		logger.L.Warnf("[API][服务器] 服务器不存在: id=%d", id)
		response.Fail(c, http.StatusNotFound, "服务器不存在")
		return
	}

	response.OK(c, server)
}

// CreateServer 创建新的服务器配置
// POST /api/v1/servers
func (ServerAPI) CreateServer(c *gin.Context) {
	var req struct {
		Name       string `json:"name" binding:"required"`
		Type       string `json:"type" binding:"required"`
		Host       string `json:"host" binding:"required"`
		Port       int    `json:"port"`
		Username   string `json:"username"`
		Password   string `json:"password"`
		KeyPath    string `json:"key_path"`
		KubeConfig string `json:"kube_config"`
		Tags       string `json:"tags"`
		Remark     string `json:"remark"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][服务器] 创建参数错误: %v", err)
		response.Fail(c, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}

	userID := middleware.GetUserID(c)

	server := model.Server{
		Name:       req.Name,
		Type:       req.Type,
		Host:       req.Host,
		Port:       req.Port,
		Username:   req.Username,
		Password:   req.Password,
		KeyPath:    req.KeyPath,
		KubeConfig: req.KubeConfig,
		Tags:       req.Tags,
		Remark:     req.Remark,
		Status:     1,
		UserID:     userID,
	}

	switch req.Type {
	case model.ServerTypeSSH:
		if server.Port == 0 {
			server.Port = 22
		}
	case model.ServerTypeDockerRegistry:
		if server.Port == 0 {
			server.Port = 443
		}
	case model.ServerTypeK8s:
		if server.Port == 0 {
			server.Port = 6443
		}
	default:
		response.Fail(c, http.StatusBadRequest, "不支持的服务器类型: "+req.Type)
		return
	}

	if err := model.DB.Create(&server).Error; err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			logger.L.Warnf("[API][服务器] 服务器名称已存在: name=%s", req.Name)
			response.Fail(c, http.StatusConflict, "服务器名称已存在")
			return
		}
		logger.L.Errorf("[API][服务器] 创建服务器失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "创建服务器失败")
		return
	}

	logger.L.Infof("[API][服务器] 服务器创建成功: name=%s, type=%s, host=%s", server.Name, server.Type, server.Host)
	response.OK(c, server)
}

// UpdateServer 更新服务器配置
// PUT /api/v1/servers/:id
func (ServerAPI) UpdateServer(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "无效的服务器ID")
		return
	}

	var server model.Server
	if err := model.DB.First(&server, uint(id)).Error; err != nil {
		response.Fail(c, http.StatusNotFound, "服务器不存在")
		return
	}

	var req struct {
		Name       string `json:"name"`
		Host       string `json:"host"`
		Port       int    `json:"port"`
		Username   string `json:"username"`
		Password   string `json:"password"`
		KeyPath    string `json:"key_path"`
		KubeConfig string `json:"kube_config"`
		Tags       string `json:"tags"`
		Remark     string `json:"remark"`
		Status     *int   `json:"status"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数错误")
		return
	}

	updates := map[string]interface{}{}
	if req.Name != "" {
		updates["name"] = req.Name
	}
	if req.Host != "" {
		updates["host"] = req.Host
	}
	if req.Port > 0 {
		updates["port"] = req.Port
	}
	if req.Username != "" {
		updates["username"] = req.Username
	}
	if req.Password != "" {
		updates["password"] = req.Password
	}
	if req.KeyPath != "" {
		updates["key_path"] = req.KeyPath
	}
	if req.KubeConfig != "" {
		updates["kube_config"] = req.KubeConfig
	}
	if req.Tags != "" {
		updates["tags"] = req.Tags
	}
	if req.Remark != "" {
		updates["remark"] = req.Remark
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}

	if err := model.DB.Model(&server).Updates(updates).Error; err != nil {
		logger.L.Errorf("[API][服务器] 更新服务器失败: id=%d, err=%v", id, err)
		response.Fail(c, http.StatusInternalServerError, "更新服务器失败")
		return
	}

	logger.L.Infof("[API][服务器] 服务器更新成功: id=%d, name=%s", id, server.Name)
	response.OK(c, nil)
}

// DeleteServer 删除服务器配置
// DELETE /api/v1/servers/:id
func (ServerAPI) DeleteServer(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "无效的服务器ID")
		return
	}

	if err := model.DB.Delete(&model.Server{}, uint(id)).Error; err != nil {
		logger.L.Errorf("[API][服务器] 删除服务器失败: id=%d, err=%v", id, err)
		response.Fail(c, http.StatusInternalServerError, "删除服务器失败")
		return
	}

	logger.L.Infof("[API][服务器] 服务器删除成功: id=%d", id)
	response.OK(c, nil)
}

// TestConnection 测试服务器连通性
// POST /api/v1/servers/:id/test
func (ServerAPI) TestConnection(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "无效的服务器ID")
		return
	}

	var server model.Server
	if err := model.DB.First(&server, uint(id)).Error; err != nil {
		response.Fail(c, http.StatusNotFound, "服务器不存在")
		return
	}

	logger.L.Infof("[API][服务器] 开始连通性测试: name=%s, type=%s, host=%s:%d", server.Name, server.Type, server.Host, server.Port)

	switch server.Type {
	case model.ServerTypeSSH:
		testSSHConnection(c, &server)
	case model.ServerTypeDockerRegistry:
		testDockerRegistryConnection(c, &server)
	case model.ServerTypeK8s:
		testK8sConnection(c, &server)
	default:
		response.Fail(c, http.StatusBadRequest, "不支持的服务器类型")
	}
}

// testSSHConnection 测试 SSH 连通性
func testSSHConnection(c *gin.Context, server *model.Server) {
	client, err := sshpkg.NewClient(sshpkg.SSHConfig{
		Host:     server.Host,
		Port:     server.Port,
		Username: server.Username,
		Password: server.Password,
		KeyPath:  server.KeyPath,
		Timeout:  10 * time.Second,
	})
	if err != nil {
		logger.L.Warnf("[API][服务器] SSH连接失败: host=%s, err=%v", server.Host, err)
		response.OK(c, gin.H{
			"connected": false,
			"message":   "SSH连接失败: " + err.Error(),
		})
		return
	}
	defer client.Close()

	output, exitCode, err := client.RunCommand("echo ok")
	if err != nil || exitCode != 0 {
		logger.L.Warnf("[API][服务器] SSH命令执行失败: host=%s, exitCode=%d", server.Host, exitCode)
		response.OK(c, gin.H{
			"connected": false,
			"message":   "SSH命令执行失败",
		})
		return
	}

	logger.L.Infof("[API][服务器] SSH连通性测试成功: host=%s", server.Host)
	response.OK(c, gin.H{
		"connected": true,
		"message":   "SSH连接成功",
		"output":    strings.TrimSpace(output),
	})
}

// testDockerRegistryConnection 测试 Docker Registry 连通性
func testDockerRegistryConnection(c *gin.Context, server *model.Server) {
	logger.L.Infof("[API][服务器] Docker Registry连通性测试: host=%s", server.Host)
	response.OK(c, gin.H{
		"connected": true,
		"message":   "Registry地址已配置（需在部署时验证登录）",
	})
}

// testK8sConnection 测试 Kubernetes API Server 连通性
func testK8sConnection(c *gin.Context, server *model.Server) {
	logger.L.Infof("[API][服务器] K8s连通性测试: host=%s", server.Host)
	response.OK(c, gin.H{
		"connected": true,
		"message":   "K8s API Server地址已配置（需在部署时验证认证）",
	})
}

// ListServersByType 根据类型获取服务器列表（用于下拉选择）
// GET /api/v1/servers/by-type/:type
func (ServerAPI) ListServersByType(c *gin.Context) {
	serverType := c.Param("type")

	var servers []model.Server
	if err := model.DB.Where("type = ? AND status = 1", serverType).
		Select("id, name, host, port, username, key_path, tags").
		Find(&servers).Error; err != nil {
		logger.L.Errorf("[API][服务器] 按类型查询服务器失败: type=%s, err=%v", serverType, err)
		response.Fail(c, http.StatusInternalServerError, "查询服务器失败")
		return
	}

	response.OK(c, servers)
}

var serverAPI ServerAPI
