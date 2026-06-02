package api

import (
	"net/http"
	"strconv"

	"github.com/cicd/cicd/internal/middleware"
	"github.com/cicd/cicd/internal/pkg/logger"
	"github.com/cicd/cicd/internal/pkg/response"
	"github.com/cicd/cicd/internal/service"
	"github.com/gin-gonic/gin"
)

// JarHandler Jar包部署API处理器，提供Jar包上传、启动、停止等RESTful接口
// 所有接口都需要认证后才能访问
type JarHandler struct {
	jarService *service.JarService // Jar部署服务实例
}

// NewJarHandler 创建Jar包部署API处理器实例
// 初始化JarService服务
//
// 返回:
//   - *JarHandler: Jar处理器实例
func NewJarHandler() *JarHandler {
	return &JarHandler{
		jarService: service.NewJarService(),
	}
}

// UploadJarRequest Jar包上传请求参数（表单字段）
// 文件通过 multipart/form-data 上传，字段名为 "file"
type UploadJarRequest struct {
	AppName     string `form:"app_name" binding:"required"`    // 应用名称，必填
	ProjectID   uint   `form:"project_id"`                     // 关联项目ID（可选）
	ProjectName string `form:"project_name"`                   // 项目名称
	Port        int    `form:"port"`                           // 应用监听端口
	JVMOptions  string `form:"jvm_options"`                    // JVM启动参数，如 -Xmx512m -Xms256m
	ProgramArgs string `form:"program_args"`                   // 程序启动参数
	Profile     string `form:"profile"`                        // Spring Profile，如 dev/test/prod
	HealthCheck string `form:"health_check"`                   // 健康检查路径，如 /actuator/health 或 /health
	Remark      string `form:"remark"`                         // 备注信息
}

// Upload 处理Jar包上传请求
// 接收 multipart/form-data 格式的文件上传，保存文件并创建部署记录
//
// API路径: POST /api/v1/jars/upload
//
// 参数:
//   - c: Gin上下文，包含上传的文件和表单参数
//
// 响应:
//   - 200 OK: 上传成功，返回部署记录
//   - 400 Bad Request: 参数错误或文件格式不正确
//   - 500 Internal Server Error: 服务器内部错误
func (h *JarHandler) Upload(c *gin.Context) {
	logger.L.Info("[API][Jar] 收到Jar包上传请求")

	// 1. 解析表单参数
	var req UploadJarRequest
	if err := c.ShouldBind(&req); err != nil {
		logger.L.Warnf("[API][Jar] 上传参数解析失败: %v", err)
		response.Fail(c, http.StatusBadRequest, "invalid request: "+err.Error())
		return
	}

	// 2. 获取上传的文件
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		logger.L.Warnf("[API][Jar] 获取上传文件失败: %v", err)
		response.Fail(c, http.StatusBadRequest, "get file failed: "+err.Error())
		return
	}
	defer file.Close()

	logger.L.Infof("[API][Jar] 接收到文件: filename=%s, size=%d, appName=%s",
		header.Filename, header.Size, req.AppName)

	// 3. 调用服务层执行上传
	params := service.UploadParams{
		FileName:    header.Filename,
		FileSize:    header.Size,
		FileContent: file,
		AppName:     req.AppName,
		ProjectID:   req.ProjectID,
		ProjectName: req.ProjectName,
		Port:        req.Port,
		JVMOptions:  req.JVMOptions,
		ProgramArgs: req.ProgramArgs,
		Profile:     req.Profile,
		HealthCheck: req.HealthCheck,
		Remark:      req.Remark,
		UserID:      middleware.GetUserID(c),
	}

	deployment, err := h.jarService.Upload(params)
	if err != nil {
		logger.L.Errorf("[API][Jar] Jar包上传失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "upload failed: "+err.Error())
		return
	}

	logger.L.Infof("[API][Jar] Jar包上传成功: deployID=%d, appName=%s", deployment.ID, deployment.AppName)
	response.OK(c, deployment)
}

// StartJarRequest 启动Jar包请求参数
type StartJarRequest struct {
	Port        int    `json:"port"`          // 应用端口（覆盖上传时的配置）
	JVMOptions  string `json:"jvm_options"`   // JVM启动参数（覆盖）
	ProgramArgs string `json:"program_args"`  // 程序启动参数（覆盖）
	Profile     string `json:"profile"`       // Spring Profile（覆盖）
}

// Start 启动指定的Jar包应用
// 根据部署ID启动已上传的Jar包，支持临时覆盖启动参数
//
// API路径: POST /api/v1/jars/:id/start
//
// 参数:
//   - c: Gin上下文，路径参数id为部署ID
//
// 响应:
//   - 200 OK: 启动成功，返回更新后的部署记录
//   - 400 Bad Request: 参数错误
//   - 404 Not Found: 部署记录不存在
//   - 500 Internal Server Error: 启动失败
func (h *JarHandler) Start(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][Jar] 启动失败，无效ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	var req StartJarRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		// 请求体为空时使用默认参数
		logger.L.Infof("[API][Jar] 启动参数为空，使用默认配置: deployID=%d", id)
		req = StartJarRequest{}
	}

	logger.L.Infof("[API][Jar] 准备启动Jar应用: deployID=%d, port=%d", id, req.Port)

	params := service.StartParams{
		DeployID:    uint(id),
		Port:        req.Port,
		JVMOptions:  req.JVMOptions,
		ProgramArgs: req.ProgramArgs,
		Profile:     req.Profile,
	}

	deployment, err := h.jarService.Start(params)
	if err != nil {
		logger.L.Errorf("[API][Jar] 启动Jar应用失败: deployID=%d, err=%v", id, err)
		response.Fail(c, http.StatusInternalServerError, "start failed: "+err.Error())
		return
	}

	logger.L.Infof("[API][Jar] Jar应用启动成功: deployID=%d, pid=%d, port=%d",
		deployment.ID, deployment.PID, deployment.Port)
	response.OK(c, deployment)
}

// Stop 停止指定的Jar包应用
// 优雅停止正在运行的Jar包应用
//
// API路径: POST /api/v1/jars/:id/stop
//
// 参数:
//   - c: Gin上下文，路径参数id为部署ID
//
// 响应:
//   - 200 OK: 停止成功，返回更新后的部署记录
//   - 400 Bad Request: 参数错误
//   - 404 Not Found: 部署记录不存在
//   - 500 Internal Server Error: 停止失败
func (h *JarHandler) Stop(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][Jar] 停止失败，无效ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	logger.L.Infof("[API][Jar] 准备停止Jar应用: deployID=%d", id)

	deployment, err := h.jarService.Stop(uint(id))
	if err != nil {
		logger.L.Errorf("[API][Jar] 停止Jar应用失败: deployID=%d, err=%v", id, err)
		response.Fail(c, http.StatusInternalServerError, "stop failed: "+err.Error())
		return
	}

	logger.L.Infof("[API][Jar] Jar应用已停止: deployID=%d, status=%s", id, deployment.Status)
	response.OK(c, deployment)
}

// Restart 重启指定的Jar包应用
// 先停止再启动，实现应用重启
//
// API路径: POST /api/v1/jars/:id/restart
//
// 参数:
//   - c: Gin上下文，路径参数id为部署ID
//
// 响应:
//   - 200 OK: 重启成功，返回更新后的部署记录
//   - 400 Bad Request: 参数错误
//   - 404 Not Found: 部署记录不存在
//   - 500 Internal Server Error: 重启失败
func (h *JarHandler) Restart(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][Jar] 重启失败，无效ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	logger.L.Infof("[API][Jar] 准备重启Jar应用: deployID=%d", id)

	deployment, err := h.jarService.Restart(uint(id))
	if err != nil {
		logger.L.Errorf("[API][Jar] 重启Jar应用失败: deployID=%d, err=%v", id, err)
		response.Fail(c, http.StatusInternalServerError, "restart failed: "+err.Error())
		return
	}

	logger.L.Infof("[API][Jar] Jar应用重启成功: deployID=%d, pid=%d", deployment.ID, deployment.PID)
	response.OK(c, deployment)
}

// List 获取Jar部署列表
// 支持分页查询和按状态、应用名称筛选
//
// API路径: GET /api/v1/jars
//
// Query参数:
//   - page: 页码，默认1
//   - size: 每页大小，默认20，最大100
//   - status: 状态筛选，如 running/stopped/failed
//   - app_name: 应用名称模糊搜索
//
// 参数:
//   - c: Gin上下文
//
// 响应:
//   - 200 OK: 返回部署列表和分页信息
func (h *JarHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	status := c.Query("status")
	appName := c.Query("app_name")

	logger.L.Infof("[API][Jar] 查询Jar部署列表: page=%d, size=%d, status=%s, appName=%s",
		page, size, status, appName)

	deployments, total, err := h.jarService.List(page, size, status, appName)
	if err != nil {
		logger.L.Errorf("[API][Jar] 查询Jar部署列表失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "query failed: "+err.Error())
		return
	}

	logger.L.Infof("[API][Jar] 查询Jar部署列表成功: total=%d, count=%d", total, len(deployments))
	response.OKPage(c, deployments, total, page, size)
}

// Get 获取单个Jar部署详情
// 根据部署ID获取详细信息，包括运行状态
//
// API路径: GET /api/v1/jars/:id
//
// 参数:
//   - c: Gin上下文，路径参数id为部署ID
//
// 响应:
//   - 200 OK: 返回部署详情
//   - 400 Bad Request: 参数错误
//   - 404 Not Found: 部署记录不存在
func (h *JarHandler) Get(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][Jar] 获取详情失败，无效ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	logger.L.Infof("[API][Jar] 获取Jar部署详情: deployID=%d", id)

	deployment, err := h.jarService.GetStatus(uint(id))
	if err != nil {
		logger.L.Warnf("[API][Jar] Jar部署不存在: deployID=%d, err=%v", id, err)
		response.Fail(c, http.StatusNotFound, "deployment not found: "+err.Error())
		return
	}

	logger.L.Infof("[API][Jar] 获取Jar部署详情成功: deployID=%d, status=%s", id, deployment.Status)
	response.OK(c, deployment)
}

// GetLogs 获取Jar应用运行日志
// 获取指定部署的运行日志，支持获取最后N行
//
// API路径: GET /api/v1/jars/:id/logs
//
// Query参数:
//   - tail: 获取最后N行，0表示获取全部，默认100
//
// 参数:
//   - c: Gin上下文，路径参数id为部署ID
//
// 响应:
//   - 200 OK: 返回日志列表
//   - 400 Bad Request: 参数错误
//   - 404 Not Found: 部署记录不存在
func (h *JarHandler) GetLogs(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][Jar] 获取日志失败，无效ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	tail, _ := strconv.Atoi(c.DefaultQuery("tail", "100"))

	logger.L.Infof("[API][Jar] 获取Jar应用日志: deployID=%d, tail=%d", id, tail)

	logs, err := h.jarService.GetLogs(uint(id), tail)
	if err != nil {
		logger.L.Errorf("[API][Jar] 获取日志失败: deployID=%d, err=%v", id, err)
		response.Fail(c, http.StatusInternalServerError, "get logs failed: "+err.Error())
		return
	}

	logger.L.Infof("[API][Jar] 获取日志成功: deployID=%d, count=%d", id, len(logs))
	response.OK(c, logs)
}

// Delete 删除Jar部署记录
// 删除部署记录及对应的Jar包文件，如果应用正在运行会先停止
//
// API路径: DELETE /api/v1/jars/:id
//
// 参数:
//   - c: Gin上下文，路径参数id为部署ID
//
// 响应:
//   - 200 OK: 删除成功
//   - 400 Bad Request: 参数错误
//   - 404 Not Found: 部署记录不存在
//   - 500 Internal Server Error: 删除失败
func (h *JarHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][Jar] 删除失败，无效ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	logger.L.Infof("[API][Jar] 准备删除Jar部署: deployID=%d", id)

	if err := h.jarService.Delete(uint(id)); err != nil {
		logger.L.Errorf("[API][Jar] 删除Jar部署失败: deployID=%d, err=%v", id, err)
		response.Fail(c, http.StatusInternalServerError, "delete failed: "+err.Error())
		return
	}

	logger.L.Infof("[API][Jar] Jar部署已删除: deployID=%d", id)
	response.OK(c, gin.H{"message": "deleted successfully"})
}

// HealthCheck 执行应用健康检查
// 检查应用的HTTP健康检查端点，返回健康状态
//
// API路径: POST /api/v1/jars/:id/health-check
//
// 参数:
//   - c: Gin上下文，路径参数id为部署ID
//
// 响应:
//   - 200 OK: 健康检查完成，返回检查结果
//   - 400 Bad Request: 参数错误
//   - 404 Not Found: 部署记录不存在
func (h *JarHandler) HealthCheck(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][Jar] 健康检查失败，无效ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	logger.L.Infof("[API][Jar] 执行健康检查: deployID=%d", id)

	healthy, message := h.jarService.HealthCheck(uint(id))

	logger.L.Infof("[API][Jar] 健康检查完成: deployID=%d, healthy=%v, message=%s", id, healthy, message)
	response.OK(c, gin.H{
		"healthy": healthy,
		"message": message,
	})
}
