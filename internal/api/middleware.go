// Package api 提供CICD系统的HTTP API接口层
// MiddlewareHandler 提供中间件（JDK、Redis、MySQL等）管理的RESTful接口
package api

import (
	"net/http"
	"strconv"

	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/logger"
	"github.com/cicd/cicd/internal/pkg/response"
	"github.com/cicd/cicd/internal/service"
	"github.com/gin-gonic/gin"
)

// MiddlewareHandler 中间件管理API处理器
// 提供中间件的检测、安装、卸载和版本管理接口
type MiddlewareHandler struct {
	middlewareService *service.MiddlewareService // 中间件服务实例
}

// NewMiddlewareHandler 创建中间件管理API处理器实例
//
// 返回:
//   - *MiddlewareHandler: 中间件处理器实例
func NewMiddlewareHandler() *MiddlewareHandler {
	return &MiddlewareHandler{
		middlewareService: service.NewMiddlewareService(),
	}
}

// DetectJDKRequest 检测JDK请求参数
type DetectJDKRequest struct {
	AutoSave bool `json:"auto_save"` // 是否自动保存到数据库
	ServerID uint `json:"server_id"` // 目标服务器ID，0表示检测本地
}

// DetectJDK 检测系统已安装的JDK环境
// 扫描JAVA_HOME、PATH和常见安装目录，返回所有找到的JDK版本
//
// API路径: POST /api/v1/middlewares/jdk/detect
//
// 参数:
//   - c: Gin上下文
//
// 响应:
//   - 200 OK: 返回检测到的JDK列表
func (h *MiddlewareHandler) DetectJDK(c *gin.Context) {
	logger.L.Info("[API][中间件] 收到JDK环境检测请求")

	var req DetectJDKRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		req.AutoSave = false
		req.ServerID = 0
	}

	// 执行检测
	jdks, err := h.middlewareService.DetectJDK(req.ServerID)
	if err != nil {
		logger.L.Errorf("[API][中间件] JDK检测失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "检测失败: "+err.Error())
		return
	}

	// 如果需要自动保存
	if req.AutoSave {
		for i := range jdks {
			h.middlewareService.SaveDetectedMiddleware(&jdks[i])
		}
	}

	logger.L.Infof("[API][中间件] JDK检测完成，共找到 %d 个JDK", len(jdks))
	response.OK(c, gin.H{
		"count": len(jdks),
		"list":  jdks,
	})
}

// GetAvailableJDKVersions 获取可安装的JDK版本列表
// 返回支持的JDK版本信息，包括版本号、发行版和下载地址
//
// API路径: GET /api/v1/middlewares/jdk/versions
//
// 参数:
//   - c: Gin上下文
//
// 响应:
//   - 200 OK: 返回可用版本列表
func (h *MiddlewareHandler) GetAvailableJDKVersions(c *gin.Context) {
	logger.L.Info("[API][中间件] 获取可安装的JDK版本列表")

	versions := h.middlewareService.GetAvailableJDKVersions()

	logger.L.Infof("[API][中间件] 获取到 %d 个可用JDK版本", len(versions))
	response.OK(c, gin.H{
		"count": len(versions),
		"list":  versions,
	})
}

// InstallJDKRequest 安装JDK请求参数
type InstallJDKRequest struct {
	Version      string `json:"version" binding:"required"`       // JDK版本号
	Distribution string `json:"distribution" binding:"required"` // 发行版：temurin/corretto/zulu
	InstallPath  string `json:"install_path"`                    // 安装路径，可选
	ServerID     uint   `json:"server_id"`                       // 目标服务器ID，0表示安装到本地
}

// InstallJDK 安装指定版本的JDK
// 异步执行下载和安装，返回安装任务ID，可通过日志接口查看安装进度
//
// API路径: POST /api/v1/middlewares/jdk/install
//
// 参数:
//   - c: Gin上下文
//
// 响应:
//   - 200 OK: 安装任务已启动，返回中间件ID
func (h *MiddlewareHandler) InstallJDK(c *gin.Context) {
	logger.L.Info("[API][中间件] 收到JDK安装请求")

	var req InstallJDKRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][中间件] 安装参数解析失败: %v", err)
		response.Fail(c, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}

	// 获取版本信息
	versions := h.middlewareService.GetAvailableJDKVersions()
	var targetVersion *service.JDKVersion
	for i := range versions {
		if versions[i].Version == req.Version && versions[i].Distribution == req.Distribution {
			targetVersion = &versions[i]
			break
		}
	}

	if targetVersion == nil {
		logger.L.Warnf("[API][中间件] 不支持的JDK版本: version=%s, distribution=%s", req.Version, req.Distribution)
		response.Fail(c, http.StatusBadRequest, "不支持的JDK版本")
		return
	}

	// 启动安装
	middleware, err := h.middlewareService.InstallJDK(*targetVersion, req.InstallPath, req.ServerID)
	if err != nil {
		logger.L.Errorf("[API][中间件] 启动JDK安装失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "启动安装失败: "+err.Error())
		return
	}

	logger.L.Infof("[API][中间件] JDK安装任务已启动: middlewareID=%d, version=%s, serverID=%d", middleware.ID, req.Version, req.ServerID)
	response.OK(c, middleware)
}

// ListMiddlewares 获取中间件列表
// 支持按类型筛选，返回所有中间件的安装信息和状态
//
// API路径: GET /api/v1/middlewares
//
// Query参数:
//   - type: 中间件类型，如 jdk/redis/mysql，为空则返回所有
//
// 参数:
//   - c: Gin上下文
//
// 响应:
//   - 200 OK: 返回中间件列表
func (h *MiddlewareHandler) ListMiddlewares(c *gin.Context) {
	mwType := c.Query("type")

	logger.L.Infof("[API][中间件] 获取中间件列表: type=%s", mwType)

	middlewares, err := h.middlewareService.ListMiddlewares(mwType)
	if err != nil {
		logger.L.Errorf("[API][中间件] 获取中间件列表失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "查询失败: "+err.Error())
		return
	}

	logger.L.Infof("[API][中间件] 获取到 %d 个中间件", len(middlewares))
	response.OK(c, gin.H{
		"count": len(middlewares),
		"list":  middlewares,
	})
}

// GetMiddleware 获取单个中间件详情
//
// API路径: GET /api/v1/middlewares/:id
//
// 参数:
//   - c: Gin上下文，路径参数id为中间件ID
//
// 响应:
//   - 200 OK: 返回中间件详情
//   - 404 Not Found: 中间件不存在
func (h *MiddlewareHandler) GetMiddleware(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][中间件] 无效的中间件ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "无效的ID")
		return
	}

	logger.L.Infof("[API][中间件] 获取中间件详情: id=%d", id)

	middleware, err := h.middlewareService.GetMiddleware(uint(id))
	if err != nil {
		logger.L.Warnf("[API][中间件] 中间件不存在: id=%d, err=%v", id, err)
		response.Fail(c, http.StatusNotFound, "中间件不存在")
		return
	}

	logger.L.Infof("[API][中间件] 获取中间件详情成功: id=%d, name=%s", id, middleware.Name)
	response.OK(c, middleware)
}

// GetInstallLogs 获取中间件安装日志
//
// API路径: GET /api/v1/middlewares/:id/logs
//
// 参数:
//   - c: Gin上下文，路径参数id为中间件ID
//
// 响应:
//   - 200 OK: 返回日志列表
func (h *MiddlewareHandler) GetInstallLogs(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][中间件] 无效的中间件ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "无效的ID")
		return
	}

	logger.L.Infof("[API][中间件] 获取安装日志: middlewareID=%d", id)

	logs, err := h.middlewareService.GetInstallLogs(uint(id))
	if err != nil {
		logger.L.Errorf("[API][中间件] 获取安装日志失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "获取日志失败: "+err.Error())
		return
	}

	logger.L.Infof("[API][中间件] 获取到 %d 条安装日志", len(logs))
	response.OK(c, gin.H{
		"count": len(logs),
		"list":  logs,
	})
}

// SaveMiddlewareRequest 保存中间件请求参数
type SaveMiddlewareRequest struct {
	Type        string `json:"type" binding:"required"`
	Name        string `json:"name" binding:"required"`
	Version     string `json:"version" binding:"required"`
	InstallPath string `json:"install_path" binding:"required"`
	Remark      string `json:"remark"`
}

// SaveMiddleware 手动添加/保存中间件信息
// 用于用户手动添加系统中已存在的中间件
//
// API路径: POST /api/v1/middlewares
//
// 参数:
//   - c: Gin上下文
//
// 响应:
//   - 200 OK: 保存成功
func (h *MiddlewareHandler) SaveMiddleware(c *gin.Context) {
	logger.L.Info("[API][中间件] 收到保存中间件请求")

	var req SaveMiddlewareRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][中间件] 保存参数解析失败: %v", err)
		response.Fail(c, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}

	// 创建中间件记录
	middleware := &model.Middleware{
		Type:        req.Type,
		Name:        req.Name,
		Version:     req.Version,
		Status:      "referenced",
		InstallPath: req.InstallPath,
		SourceType:  "manual",
		Remark:      req.Remark,
	}

	// 检查并保存
	saved, created := h.middlewareService.SaveDetectedMiddleware(middleware)
	if saved == nil {
		logger.L.Errorf("[API][中间件] 保存中间件失败")
		response.Fail(c, http.StatusInternalServerError, "保存失败")
		return
	}

	logger.L.Infof("[API][中间件] 中间件保存成功: id=%d, name=%s, created=%v", saved.ID, saved.Name, created)
	response.OK(c, gin.H{
		"middleware": saved,
		"created":    created,
	})
}

// DeleteMiddleware 删除中间件
//
// API路径: DELETE /api/v1/middlewares/:id
//
// 参数:
//   - c: Gin上下文，路径参数id为中间件ID
//
// 响应:
//   - 200 OK: 删除成功
func (h *MiddlewareHandler) DeleteMiddleware(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][中间件] 无效的中间件ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "无效的ID")
		return
	}

	logger.L.Infof("[API][中间件] 删除中间件: id=%d", id)

	if err := h.middlewareService.DeleteMiddleware(uint(id)); err != nil {
		logger.L.Errorf("[API][中间件] 删除中间件失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "删除失败: "+err.Error())
		return
	}

	logger.L.Infof("[API][中间件] 中间件已删除: id=%d", id)
	response.OK(c, gin.H{"message": "deleted successfully"})
}

// SetDefaultMiddleware 设置默认版本
//
// API路径: POST /api/v1/middlewares/:id/default
//
// 参数:
//   - c: Gin上下文，路径参数id为中间件ID
//
// 响应:
//   - 200 OK: 设置成功
func (h *MiddlewareHandler) SetDefaultMiddleware(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][中间件] 无效的中间件ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "无效的ID")
		return
	}

	logger.L.Infof("[API][中间件] 设置默认版本: id=%d", id)

	if err := h.middlewareService.SetDefaultMiddleware(uint(id)); err != nil {
		logger.L.Errorf("[API][中间件] 设置默认版本失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "设置失败: "+err.Error())
		return
	}

	logger.L.Infof("[API][中间件] 已设置为默认版本: id=%d", id)
	response.OK(c, gin.H{"message": "set default successfully"})
}

// ==================== Redis 相关 API ====================

// DetectRedisRequest 检测Redis请求参数
type DetectRedisRequest struct {
	AutoSave bool `json:"auto_save"` // 是否自动保存到数据库
	ServerID uint `json:"server_id"` // 目标服务器ID，0表示检测本地
}

// DetectRedis 检测系统已安装的Redis环境
// 扫描常见安装目录，返回所有找到的Redis版本
//
// API路径: POST /api/v1/middlewares/redis/detect
//
// 参数:
//   - c: Gin上下文
//
// 响应:
//   - 200 OK: 返回检测到的Redis列表
func (h *MiddlewareHandler) DetectRedis(c *gin.Context) {
	logger.L.Info("[API][中间件] 收到Redis环境检测请求")

	var req DetectRedisRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		req.AutoSave = false
		req.ServerID = 0
	}

	// 执行检测
	redises, err := h.middlewareService.DetectRedis(req.ServerID)
	if err != nil {
		logger.L.Errorf("[API][中间件] Redis检测失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "检测失败: "+err.Error())
		return
	}

	// 如果需要自动保存
	if req.AutoSave {
		for i := range redises {
			h.middlewareService.SaveDetectedMiddleware(&redises[i])
		}
	}

	logger.L.Infof("[API][中间件] Redis检测完成，共找到 %d 个Redis", len(redises))
	response.OK(c, gin.H{
		"count": len(redises),
		"list":  redises,
	})
}

// GetAvailableRedisVersions 获取可安装的Redis版本列表
// 返回支持的Redis版本信息，包括版本号和下载地址
//
// API路径: GET /api/v1/middlewares/redis/versions
//
// 参数:
//   - c: Gin上下文
//
// 响应:
//   - 200 OK: 返回可用版本列表
func (h *MiddlewareHandler) GetAvailableRedisVersions(c *gin.Context) {
	logger.L.Info("[API][中间件] 获取可安装的Redis版本列表")

	versions := h.middlewareService.GetAvailableRedisVersions()

	logger.L.Infof("[API][中间件] 获取到 %d 个可用Redis版本", len(versions))
	response.OK(c, gin.H{
		"count": len(versions),
		"list":  versions,
	})
}

// InstallRedisRequest 安装Redis请求参数
type InstallRedisRequest struct {
	Version     string `json:"version" binding:"required"`     // Redis版本号
	InstallPath string `json:"install_path"`                   // 安装路径，可选
	ServerID    uint   `json:"server_id"`                      // 目标服务器ID，0表示安装到本地
	Port        int    `json:"port"`                           // 监听端口，默认6379
	Password    string `json:"password"`                       // 认证密码，可选
}

// GetMiddlewareVersionsRequest 获取中间件版本列表请求参数
type GetMiddlewareVersionsRequest struct {
	Type     string `form:"type" binding:"required"` // 中间件类型：jdk/redis
	ServerID *uint  `form:"server_id"`               // 目标服务器ID，用于筛选已安装版本
}

// GetMiddlewareVersions 获取中间件可用版本列表
// 汇总可安装版本和已安装版本，供手动添加时选择
//
// API路径: GET /api/v1/middlewares/versions
//
// Query参数:
//   - type: 中间件类型，如 jdk/redis
//   - server_id: 目标服务器ID（可选）
//
// 响应:
//   - 200 OK: 返回版本选项列表
func (h *MiddlewareHandler) GetMiddlewareVersions(c *gin.Context) {
	var req GetMiddlewareVersionsRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		logger.L.Warnf("[API][中间件] 获取版本列表参数解析失败: %v", err)
		response.Fail(c, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}

	serverID := uint(0)
	if req.ServerID != nil {
		serverID = *req.ServerID
	}

	logger.L.Infof("[API][中间件] 获取中间件版本列表: type=%s, serverID=%d", req.Type, serverID)

	versions := h.middlewareService.GetMiddlewareVersionOptions(req.Type, serverID)

	logger.L.Infof("[API][中间件] 获取到 %d 个版本选项", len(versions))
	response.OK(c, gin.H{
		"count": len(versions),
		"list":  versions,
	})
}

// InstallRedis 安装指定版本的Redis
// 异步执行下载和安装，返回安装任务ID，可通过日志接口查看安装进度
//
// API路径: POST /api/v1/middlewares/redis/install
//
// 参数:
//   - c: Gin上下文
//
// 响应:
//   - 200 OK: 安装任务已启动，返回中间件ID
func (h *MiddlewareHandler) InstallRedis(c *gin.Context) {
	logger.L.Info("[API][中间件] 收到Redis安装请求")

	var req InstallRedisRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][中间件] 安装参数解析失败: %v", err)
		response.Fail(c, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}

	// 获取版本信息
	versions := h.middlewareService.GetAvailableRedisVersions()
	var targetVersion *service.RedisVersion
	for i := range versions {
		if versions[i].Version == req.Version {
			targetVersion = &versions[i]
			break
		}
	}

	if targetVersion == nil {
		logger.L.Warnf("[API][中间件] 不支持的Redis版本: version=%s", req.Version)
		response.Fail(c, http.StatusBadRequest, "不支持的Redis版本")
		return
	}

	// 启动安装
	middleware, err := h.middlewareService.InstallRedis(*targetVersion, req.InstallPath, req.ServerID, req.Port, req.Password)
	if err != nil {
		logger.L.Errorf("[API][中间件] 启动Redis安装失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "启动安装失败: "+err.Error())
		return
	}

	logger.L.Infof("[API][中间件] Redis安装任务已启动: middlewareID=%d, version=%s, serverID=%d", middleware.ID, req.Version, req.ServerID)
	response.OK(c, middleware)
}

