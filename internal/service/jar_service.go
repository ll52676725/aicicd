// Package service 提供 CI/CD 系统的核心业务逻辑，
// 包括Jar包上传、启动、停止和状态监控等功能。
// Jar部署功能提供简单的一键式部署方式，用户只需上传Jar包并配置启动参数，
// 系统即可自动完成部署和进程管理。
package service

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cicd/cicd/internal/config"
	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/logger"
)

// processInfo 保存运行中进程的信息，用于管理和监控
type processInfo struct {
	cmd      *exec.Cmd    // 执行命令对象
	cancel   context.CancelFunc // 取消函数，用于停止进程
	outputWg sync.WaitGroup     // 等待输出收集完成
}

// JarService Jar包部署管理服务，提供Jar包的上传、启动、停止和状态监控功能
// 使用 sync.Map 跟踪正在运行的Jar进程，支持并发安全的操作
type JarService struct {
	running sync.Map // 存储正在运行的Jar进程，key为部署ID，value为 *processInfo
}

// NewJarService 创建并返回一个新的 JarService 实例
// 同时启动后台健康检查协程，定期检查运行中进程的状态
func NewJarService() *JarService {
	svc := &JarService{}
	// 启动后台健康检查协程
	go svc.healthCheckLoop()
	logger.L.Info("[Jar服务] Jar部署服务已启动，健康检查协程已运行")
	return svc
}

// UploadParams Jar包上传参数
type UploadParams struct {
	FileName     string // 原始文件名
	FileSize     int64  // 文件大小
	FileContent  io.Reader // 文件内容流
	AppName      string // 应用名称
	ProjectID    uint   // 关联项目ID（可选）
	ProjectName  string // 项目名称
	Port         int    // 应用端口
	JVMOptions   string // JVM启动参数
	ProgramArgs  string // 程序启动参数
	Profile      string // Spring Profile
	HealthCheck  string // 健康检查URL路径，如 /actuator/health
	Remark       string // 备注
	UserID       uint   // 上传用户ID
}

// Upload 上传并保存Jar包文件，计算文件哈希，并创建部署记录
// 文件会被保存到配置的artifacts目录下的jars子目录中，
// 文件名格式为：{时间戳}_{原文件名}
//
// 参数:
//   - params: 上传参数，包含文件信息和配置
//
// 返回:
//   - *model.JarDeployment: 创建的部署记录
//   - error: 上传失败时返回错误
func (s *JarService) Upload(params UploadParams) (*model.JarDeployment, error) {
	logger.L.Infof("[Jar服务] 开始上传Jar包: appName=%s, fileName=%s, fileSize=%d",
		params.AppName, params.FileName, params.FileSize)

	// 1. 校验文件是否为Jar包
	if !strings.HasSuffix(strings.ToLower(params.FileName), ".jar") {
		logger.L.Warnf("[Jar服务] 上传的文件不是Jar包: %s", params.FileName)
		return nil, fmt.Errorf("only .jar files are allowed")
	}

	// 2. 确保存储目录存在
	jarsDir := filepath.Join(config.GlobalConfig.Storage.Artifacts, "jars")
	if err := os.MkdirAll(jarsDir, 0755); err != nil {
		logger.L.Errorf("[Jar服务] 创建存储目录失败: dir=%s, err=%v", jarsDir, err)
		return nil, fmt.Errorf("create storage directory: %w", err)
	}

	// 3. 生成保存文件名，添加时间戳避免重名
	timestamp := time.Now().Unix()
	savedFileName := fmt.Sprintf("%d_%s", timestamp, params.FileName)
	savedFilePath := filepath.Join(jarsDir, savedFileName)

	// 4. 保存文件并计算MD5哈希
	hash := md5.New()
	outFile, err := os.Create(savedFilePath)
	if err != nil {
		logger.L.Errorf("[Jar服务] 创建文件失败: path=%s, err=%v", savedFilePath, err)
		return nil, fmt.Errorf("create file: %w", err)
	}
	defer outFile.Close()

	// 使用MultiWriter同时写入文件和计算哈希
	writer := io.MultiWriter(outFile, hash)
	written, err := io.Copy(writer, params.FileContent)
	if err != nil {
		// 失败时清理已创建的文件
		os.Remove(savedFilePath)
		logger.L.Errorf("[Jar服务] 保存文件失败: err=%v", err)
		return nil, fmt.Errorf("save file: %w", err)
	}

	if written != params.FileSize {
		os.Remove(savedFilePath)
		logger.L.Errorf("[Jar服务] 文件大小不匹配: expected=%d, actual=%d", params.FileSize, written)
		return nil, fmt.Errorf("file size mismatch")
	}

	fileHash := hex.EncodeToString(hash.Sum(nil))
	logger.L.Infof("[Jar服务] 文件保存成功: path=%s, hash=%s, size=%d",
		savedFilePath, fileHash, written)

	// 5. 创建日志目录
	logsDir := filepath.Join(config.GlobalConfig.Storage.Logs, "jars")
	if err := os.MkdirAll(logsDir, 0755); err != nil {
		logger.L.Warnf("[Jar服务] 创建日志目录失败: dir=%s, err=%v", logsDir, err)
	}
	logFileName := fmt.Sprintf("%s_%d.log", params.AppName, timestamp)
	logPath := filepath.Join(logsDir, logFileName)

	// 6. 创建部署记录
	deployment := &model.JarDeployment{
		AppName:     params.AppName,
		ProjectID:   params.ProjectID,
		ProjectName: params.ProjectName,
		FileName:    params.FileName,
		FilePath:    savedFilePath,
		FileSize:    written,
		FileHash:    fileHash,
		Status:      model.JarStatusUploaded,
		Port:        params.Port,
		JVMOptions:  params.JVMOptions,
		ProgramArgs: params.ProgramArgs,
		Profile:     params.Profile,
		HealthCheck: params.HealthCheck,
		LogPath:     logPath,
		UserID:      params.UserID,
		Remark:      params.Remark,
	}

	if err := model.DB.Create(deployment).Error; err != nil {
		// 数据库创建失败时清理文件
		os.Remove(savedFilePath)
		logger.L.Errorf("[Jar服务] 创建部署记录失败: err=%v", err)
		return nil, fmt.Errorf("create deployment record: %w", err)
	}

	logger.L.Infof("[Jar服务] Jar包上传完成: deployID=%d, appName=%s", deployment.ID, deployment.AppName)
	s.appendLog(deployment.ID, "system", fmt.Sprintf("✅ Jar包上传成功: %s (大小: %d bytes)", params.FileName, written))
	s.appendLog(deployment.ID, "system", fmt.Sprintf("📁 文件路径: %s", savedFilePath))
	s.appendLog(deployment.ID, "system", fmt.Sprintf("🔐 文件哈希: %s", fileHash))

	return deployment, nil
}

// StartParams Jar包启动参数
type StartParams struct {
	DeployID    uint   // 部署ID
	Port        int    // 应用端口（覆盖原配置）
	JVMOptions  string // JVM启动参数（覆盖原配置）
	ProgramArgs string // 程序启动参数（覆盖原配置）
	Profile     string // Spring Profile（覆盖原配置）
}

// Start 启动指定的Jar包应用
// 构建启动命令，创建子进程运行Jar包，并实时收集标准输出和错误输出
// 如果应用已有运行实例，会先停止旧实例再启动新实例
//
// 参数:
//   - params: 启动参数
//
// 返回:
//   - *model.JarDeployment: 更新后的部署记录
//   - error: 启动失败时返回错误
func (s *JarService) Start(params StartParams) (*model.JarDeployment, error) {
	logger.L.Infof("[Jar服务] 准备启动Jar应用: deployID=%d", params.DeployID)

	// 1. 查询部署记录
	var deployment model.JarDeployment
	if err := model.DB.First(&deployment, params.DeployID).Error; err != nil {
		logger.L.Errorf("[Jar服务] 部署记录不存在: deployID=%d, err=%v", params.DeployID, err)
		return nil, fmt.Errorf("deployment not found: %w", err)
	}

	// 2. 检查文件是否存在
	if _, err := os.Stat(deployment.FilePath); os.IsNotExist(err) {
		logger.L.Errorf("[Jar服务] Jar文件不存在: path=%s", deployment.FilePath)
		s.appendLog(deployment.ID, "system", "❌ Jar文件不存在，无法启动")
		return nil, fmt.Errorf("jar file not found: %s", deployment.FilePath)
	}

	// 2.5 检查Java环境是否可用
	if !s.checkJavaAvailable() {
		logger.L.Errorf("[Jar服务] Java环境不可用，无法启动Jar应用")
		s.appendLog(deployment.ID, "system", "❌ Java环境不可用，请先安装JDK")
		return nil, fmt.Errorf("java not available, please install JDK first")
	}
	s.appendLog(deployment.ID, "system", "✅ Java环境检查通过")

	// 3. 如果已有运行实例，先停止
	if deployment.Status == model.JarStatusRunning {
		logger.L.Infof("[Jar服务] 应用已在运行，先停止旧实例: deployID=%d, pid=%d", deployment.ID, deployment.PID)
		s.appendLog(deployment.ID, "system", "🔄 检测到运行中的实例，正在停止旧实例...")
		if _, err := s.Stop(deployment.ID); err != nil {
			logger.L.Warnf("[Jar服务] 停止旧实例失败: err=%v", err)
		}
	}

	// 4. 合并启动参数（优先使用传入的参数）
	port := deployment.Port
	if params.Port > 0 {
		port = params.Port
	}
	jvmOpts := deployment.JVMOptions
	if params.JVMOptions != "" {
		jvmOpts = params.JVMOptions
	}
	progArgs := deployment.ProgramArgs
	if params.ProgramArgs != "" {
		progArgs = params.ProgramArgs
	}
	profile := deployment.Profile
	if params.Profile != "" {
		profile = params.Profile
	}

	// 5. 构建启动命令
	cmdArgs := s.buildCommandArgs(deployment.FilePath, port, jvmOpts, progArgs, profile)

	logger.L.Infof("[Jar服务] 构建启动命令: deployID=%d, cmd=java %s", deployment.ID, strings.Join(cmdArgs, " "))
	s.appendLog(deployment.ID, "system", fmt.Sprintf("🚀 启动命令: java %s", strings.Join(cmdArgs, " ")))

	// 6. 创建上下文和取消函数
	ctx, cancel := context.WithCancel(context.Background())

	// 7. 执行命令
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		// Windows环境下使用cmd执行
		cmdStr := "java " + strings.Join(cmdArgs, " ")
		cmd = exec.CommandContext(ctx, "cmd", "/c", cmdStr)
	} else {
		// Linux/Unix环境下直接执行
		cmd = exec.CommandContext(ctx, "java", cmdArgs...)
	}

	// 8. 创建日志文件
	logFile, err := os.OpenFile(deployment.LogPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		logger.L.Warnf("[Jar服务] 打开日志文件失败: path=%s, err=%v", deployment.LogPath, err)
	}

	// 9. 设置输出重定向
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		logger.L.Errorf("[Jar服务] 创建标准输出管道失败: err=%v", err)
		return nil, fmt.Errorf("create stdout pipe: %w", err)
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		logger.L.Errorf("[Jar服务] 创建标准错误管道失败: err=%v", err)
		return nil, fmt.Errorf("create stderr pipe: %w", err)
	}

	// 10. 启动进程
	if err := cmd.Start(); err != nil {
		cancel()
		if logFile != nil {
			logFile.Close()
		}
		logger.L.Errorf("[Jar服务] 启动Jar应用失败: deployID=%d, err=%v", deployment.ID, err)
		s.appendLog(deployment.ID, "system", fmt.Sprintf("❌ 启动失败: %v", err))
		return nil, fmt.Errorf("start jar: %w", err)
	}

	pid := cmd.Process.Pid
	logger.L.Infof("[Jar服务] Jar进程已启动，等待确认存活: deployID=%d, pid=%d", deployment.ID, pid)
	s.appendLog(deployment.ID, "system", fmt.Sprintf("⏳ 进程已启动，PID: %d，等待应用就绪...", pid))

	// 10.5 等待2秒后检查进程是否真的在运行
	time.Sleep(2 * time.Second)
	if !s.isProcessAlive(pid) {
		cancel()
		if logFile != nil {
			logFile.Close()
		}
		logger.L.Errorf("[Jar服务] 进程启动后立即退出: deployID=%d, pid=%d", deployment.ID, pid)
		s.appendLog(deployment.ID, "system", "❌ 进程启动后立即退出，请检查JAR包是否正确")
		return nil, fmt.Errorf("process exited immediately after start")
	}

	// 11. 进程存活，更新状态为运行中
	now := time.Now()
	updates := map[string]interface{}{
		"status":     model.JarStatusRunning,
		"started_at": now,
		"port":       port,
		"pid":        pid,
	}
	if params.JVMOptions != "" {
		updates["jvm_options"] = jvmOpts
	}
	if params.ProgramArgs != "" {
		updates["program_args"] = progArgs
	}
	if params.Profile != "" {
		updates["profile"] = profile
	}
	model.DB.Model(&deployment).Updates(updates)
	deployment.Status = model.JarStatusRunning
	deployment.StartedAt = &now
	deployment.PID = pid

	logger.L.Infof("[Jar服务] Jar应用启动成功: deployID=%d, pid=%d, port=%d", deployment.ID, pid, port)
	s.appendLog(deployment.ID, "system", fmt.Sprintf("✅ 应用启动成功，进程ID: %d，端口: %d", pid, port))

	// 12. 保存进程信息
	procInfo := &processInfo{
		cmd:    cmd,
		cancel: cancel,
	}
	s.running.Store(deployment.ID, procInfo)

	// 13. 启动协程收集输出
	procInfo.outputWg.Add(2)
	go s.collectOutput(deployment.ID, stdoutPipe, "stdout", logFile, &procInfo.outputWg)
	go s.collectOutput(deployment.ID, stderrPipe, "stderr", logFile, &procInfo.outputWg)

	// 14. 启动协程等待进程退出
	go s.waitForProcess(deployment.ID, cmd, logFile, procInfo)

	return &deployment, nil
}

// Stop 停止指定的Jar包应用
// 先发送SIGTERM信号优雅停止，如果超时则强制终止
//
// 参数:
//   - deployID: 部署ID
//
// 返回:
//   - *model.JarDeployment: 更新后的部署记录
//   - error: 停止失败时返回错误
func (s *JarService) Stop(deployID uint) (*model.JarDeployment, error) {
	logger.L.Infof("[Jar服务] 准备停止Jar应用: deployID=%d", deployID)

	// 1. 查询部署记录
	var deployment model.JarDeployment
	if err := model.DB.First(&deployment, deployID).Error; err != nil {
		logger.L.Errorf("[Jar服务] 部署记录不存在: deployID=%d, err=%v", deployID, err)
		return nil, fmt.Errorf("deployment not found: %w", err)
	}

	// 2. 检查是否在运行
	if deployment.Status != model.JarStatusRunning && deployment.Status != model.JarStatusRestarting {
		logger.L.Warnf("[Jar服务] 应用未在运行: deployID=%d, status=%s", deployID, deployment.Status)
		return &deployment, nil
	}

	// 3. 从运行列表中获取进程信息
	procInfoVal, ok := s.running.Load(deployID)
	if !ok {
		// 进程信息不存在，但数据库显示运行中，可能是系统重启后丢失的进程
		logger.L.Warnf("[Jar服务] 进程信息不存在，尝试通过PID停止: deployID=%d, pid=%d", deployID, deployment.PID)
		s.appendLog(deployID, "system", "⚠️  进程信息丢失，尝试通过PID停止")

		// 尝试通过操作系统命令停止进程
		if err := s.killProcessByPID(deployment.PID); err != nil {
			logger.L.Warnf("[Jar服务] 通过PID停止进程失败: pid=%d, err=%v", deployment.PID, err)
		}
	} else {
		// 调用取消函数停止进程
		procInfo := procInfoVal.(*processInfo)
		procInfo.cancel()

		// 等待输出收集完成
		procInfo.outputWg.Wait()

		// 从运行列表中移除
		s.running.Delete(deployID)
	}

	// 4. 更新状态
	now := time.Now()
	model.DB.Model(&deployment).Updates(map[string]interface{}{
		"status":    model.JarStatusStopped,
		"stoped_at": now,
		"pid":       0,
	})
	deployment.Status = model.JarStatusStopped
	deployment.StopedAt = &now
	deployment.PID = 0

	logger.L.Infof("[Jar服务] Jar应用已停止: deployID=%d", deployID)
	s.appendLog(deployID, "system", "⏹️  应用已停止")

	return &deployment, nil
}

// Restart 重启指定的Jar包应用
// 先执行停止操作，等待几秒后再执行启动操作
//
// 参数:
//   - deployID: 部署ID
//
// 返回:
//   - *model.JarDeployment: 更新后的部署记录
//   - error: 重启失败时返回错误
func (s *JarService) Restart(deployID uint) (*model.JarDeployment, error) {
	logger.L.Infof("[Jar服务] 准备重启Jar应用: deployID=%d", deployID)

	// 1. 查询部署记录
	var deployment model.JarDeployment
	if err := model.DB.First(&deployment, deployID).Error; err != nil {
		logger.L.Errorf("[Jar服务] 部署记录不存在: deployID=%d, err=%v", deployID, err)
		return nil, fmt.Errorf("deployment not found: %w", err)
	}

	// 2. 更新状态为重启中
	model.DB.Model(&deployment).Update("status", model.JarStatusRestarting)
	deployment.Status = model.JarStatusRestarting
	s.appendLog(deployID, "system", "🔄 正在重启应用...")

	// 3. 如果正在运行，先停止
	if deployment.PID > 0 {
		if _, err := s.Stop(deployID); err != nil {
			logger.L.Warnf("[Jar服务] 重启前停止应用失败: err=%v", err)
		}
		// 等待2秒确保进程完全退出
		time.Sleep(2 * time.Second)
	}

	// 4. 启动应用
	return s.Start(StartParams{DeployID: deployID})
}

// GetStatus 获取指定Jar应用的运行状态
// 会检查进程是否真实存活，并更新状态
//
// 参数:
//   - deployID: 部署ID
//
// 返回:
//   - *model.JarDeployment: 最新的部署记录
//   - error: 查询失败时返回错误
func (s *JarService) GetStatus(deployID uint) (*model.JarDeployment, error) {
	var deployment model.JarDeployment
	if err := model.DB.First(&deployment, deployID).Error; err != nil {
		return nil, fmt.Errorf("deployment not found: %w", err)
	}

	// 检查进程是否存活
	if deployment.Status == model.JarStatusRunning && deployment.PID > 0 {
		if !s.isProcessAlive(deployment.PID) {
			// 进程已退出，更新状态
			now := time.Now()
			model.DB.Model(&deployment).Updates(map[string]interface{}{
				"status":    model.JarStatusFailed,
				"stoped_at": now,
				"pid":       0,
			})
			deployment.Status = model.JarStatusFailed
			logger.L.Warnf("[Jar服务] 检测到应用异常退出: deployID=%d", deployID)
			s.appendLog(deployID, "system", "⚠️  检测到应用异常退出")
		} else {
			// 更新心跳时间
			now := time.Now()
			model.DB.Model(&deployment).Update("last_heartbeat", now)
			deployment.LastHeartbeat = &now
		}
	}

	return &deployment, nil
}

// List 获取Jar部署列表，支持分页和状态筛选
//
// 参数:
//   - page: 页码，从1开始
//   - size: 每页大小
//   - status: 状态筛选，为空则不筛选
//   - appName: 应用名称筛选，支持模糊查询
//
// 返回:
//   - []model.JarDeployment: 部署列表
//   - int64: 总记录数
//   - error: 查询失败时返回错误
func (s *JarService) List(page, size int, status, appName string) ([]model.JarDeployment, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}

	db := model.DB.Model(&model.JarDeployment{})
	if status != "" {
		db = db.Where("status = ?", status)
	}
	if appName != "" {
		db = db.Where("app_name LIKE ?", "%"+appName+"%")
	}

	var total int64
	db.Count(&total)

	var deployments []model.JarDeployment
	db.Offset((page - 1) * size).Limit(size).Order("id DESC").Find(&deployments)

	// 批量检查运行状态
	for i := range deployments {
		if deployments[i].Status == model.JarStatusRunning && deployments[i].PID > 0 {
			if !s.isProcessAlive(deployments[i].PID) {
				deployments[i].Status = model.JarStatusFailed
				// 异步更新数据库
				go model.DB.Model(&model.JarDeployment{}).
					Where("id = ?", deployments[i].ID).
					Update("status", model.JarStatusFailed)
			}
		}
	}

	return deployments, total, nil
}

// GetLogs 获取Jar应用的运行日志
//
// 参数:
//   - deployID: 部署ID
//   - tail: 获取最后N行，0表示获取全部
//
// 返回:
//   - []model.JarLog: 日志列表
//   - error: 查询失败时返回错误
func (s *JarService) GetLogs(deployID uint, tail int) ([]model.JarLog, error) {
	db := model.DB.Where("deploy_id = ?", deployID)
	if tail > 0 {
		db = db.Order("id DESC").Limit(tail)
	} else {
		db = db.Order("id ASC")
	}

	var logs []model.JarLog
	if err := db.Find(&logs).Error; err != nil {
		return nil, fmt.Errorf("query logs: %w", err)
	}

	// 如果是倒序查询，需要反转顺序
	if tail > 0 {
		for i, j := 0, len(logs)-1; i < j; i, j = i+1, j-1 {
			logs[i], logs[j] = logs[j], logs[i]
		}
	}

	return logs, nil
}

// Delete 删除Jar部署记录及对应的文件
// 如果应用正在运行，会先停止再删除
//
// 参数:
//   - deployID: 部署ID
//
// 返回:
//   - error: 删除失败时返回错误
func (s *JarService) Delete(deployID uint) error {
	logger.L.Infof("[Jar服务] 准备删除Jar部署: deployID=%d", deployID)

	var deployment model.JarDeployment
	if err := model.DB.First(&deployment, deployID).Error; err != nil {
		return fmt.Errorf("deployment not found: %w", err)
	}

	// 如果正在运行，先停止
	if deployment.Status == model.JarStatusRunning || deployment.Status == model.JarStatusRestarting {
		if _, err := s.Stop(deployID); err != nil {
			logger.L.Warnf("[Jar服务] 删除前停止应用失败: err=%v", err)
		}
	}

	// 删除文件
	if deployment.FilePath != "" {
		if err := os.Remove(deployment.FilePath); err != nil {
			logger.L.Warnf("[Jar服务] 删除Jar文件失败: path=%s, err=%v", deployment.FilePath, err)
		} else {
			logger.L.Infof("[Jar服务] Jar文件已删除: path=%s", deployment.FilePath)
		}
	}

	// 删除日志文件
	if deployment.LogPath != "" {
		os.Remove(deployment.LogPath)
	}

	// 删除数据库记录
	if err := model.DB.Delete(&deployment).Error; err != nil {
		return fmt.Errorf("delete deployment: %w", err)
	}

	// 删除相关日志记录
	model.DB.Where("deploy_id = ?", deployID).Delete(&model.JarLog{})

	logger.L.Infof("[Jar服务] Jar部署已删除: deployID=%d", deployID)
	return nil
}

// ==================== 内部方法 ====================

// buildCommandArgs 构建Java命令行参数
//
// 参数:
//   - jarPath: Jar包路径
//   - port: 应用端口
//   - jvmOpts: JVM参数
//   - progArgs: 程序参数
//   - profile: Spring Profile
//
// 返回:
//   - []string: 命令行参数数组
func (s *JarService) buildCommandArgs(jarPath string, port int, jvmOpts, progArgs, profile string) []string {
	var args []string

	// 添加JVM参数
	if jvmOpts != "" {
		// 分割JVM参数，处理引号内的空格
		parts := s.splitArgs(jvmOpts)
		args = append(args, parts...)
	}

	// 添加端口配置（Spring Boot）
	if port > 0 {
		args = append(args, fmt.Sprintf("-Dserver.port=%d", port))
	}

	// 添加Spring Profile配置
	if profile != "" {
		args = append(args, fmt.Sprintf("-Dspring.profiles.active=%s", profile))
	}

	// 添加-jar参数
	args = append(args, "-jar", jarPath)

	// 添加程序参数
	if progArgs != "" {
		parts := s.splitArgs(progArgs)
		args = append(args, parts...)
	}

	return args
}

// splitArgs 按空格分割参数字符串，支持引号
func (s *JarService) splitArgs(cmd string) []string {
	var args []string
	var current string
	var inQuote bool
	var quoteChar rune

	for _, r := range cmd {
		if (r == '"' || r == '\'') && !inQuote {
			inQuote = true
			quoteChar = r
		} else if r == quoteChar && inQuote {
			inQuote = false
		} else if r == ' ' && !inQuote {
			if current != "" {
				args = append(args, current)
				current = ""
			}
		} else {
			current += string(r)
		}
	}
	if current != "" {
		args = append(args, current)
	}
	return args
}

// collectOutput 收集进程的标准输出或错误输出
// 将输出同时写入日志文件和数据库
func (s *JarService) collectOutput(deployID uint, pipe io.ReadCloser, logType string, logFile *os.File, wg *sync.WaitGroup) {
	defer wg.Done()
	defer pipe.Close()

	buf := make([]byte, 4096)
	for {
		n, err := pipe.Read(buf)
		if n > 0 {
			line := string(buf[:n])
			// 写入日志文件
			if logFile != nil {
				logFile.WriteString(line)
			}
			// 写入数据库
			s.appendLog(deployID, logType, strings.TrimRight(line, "\n"))
		}
		if err != nil {
			if err != io.EOF {
				logger.L.Warnf("[Jar服务] 读取输出失败: deployID=%d, type=%s, err=%v", deployID, logType, err)
			}
			break
		}
	}
}

// waitForProcess 等待进程退出，处理退出状态
func (s *JarService) waitForProcess(deployID uint, cmd *exec.Cmd, logFile *os.File, procInfo *processInfo) {
	// 等待输出收集完成
	procInfo.outputWg.Wait()

	// 等待进程退出
	err := cmd.Wait()

	// 关闭日志文件
	if logFile != nil {
		logFile.Close()
	}

	// 从运行列表中移除
	s.running.Delete(deployID)

	// 检查是否是主动取消
	if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == -1 {
		logger.L.Infof("[Jar服务] 进程已被主动停止: deployID=%d", deployID)
		return
	}

	// 更新状态
	now := time.Now()
	if err != nil {
		logger.L.Errorf("[Jar服务] 进程异常退出: deployID=%d, exitCode=%d, err=%v",
			deployID, cmd.ProcessState.ExitCode(), err)
		model.DB.Model(&model.JarDeployment{}).
			Where("id = ?", deployID).
			Updates(map[string]interface{}{
				"status":    model.JarStatusFailed,
				"stoped_at": now,
				"pid":       0,
			})
		s.appendLog(deployID, "system", fmt.Sprintf("❌ 应用异常退出，退出码: %d", cmd.ProcessState.ExitCode()))
	} else {
		logger.L.Infof("[Jar服务] 进程正常退出: deployID=%d, exitCode=%d",
			deployID, cmd.ProcessState.ExitCode())
		model.DB.Model(&model.JarDeployment{}).
			Where("id = ?", deployID).
			Updates(map[string]interface{}{
				"status":    model.JarStatusStopped,
				"stoped_at": now,
				"pid":       0,
			})
		s.appendLog(deployID, "system", "⏹️  应用已退出")
	}
}

// checkJavaAvailable 检查Java环境是否可用
// 通过执行 java -version 命令来判断
//
// 返回:
//   - bool: Java可用返回true，否则返回false
func (s *JarService) checkJavaAvailable() bool {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/c", "java -version")
	} else {
		cmd = exec.Command("sh", "-c", "java -version")
	}

	if err := cmd.Run(); err != nil {
		logger.L.Warnf("[Jar服务] Java环境检查失败: %v", err)
		return false
	}
	return true
}

// isProcessAlive 检查进程是否存活
//
// 参数:
//   - pid: 进程ID
//
// 返回:
//   - bool: 进程存活返回true，否则返回false
func (s *JarService) isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}

	if runtime.GOOS == "windows" {
		// Windows下使用tasklist命令检查
		cmd := exec.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/NH")
		output, err := cmd.CombinedOutput()
		if err != nil {
			return false
		}
		return strings.Contains(string(output), strconv.Itoa(pid))
	} else {
		// Linux/Unix下使用kill -0检查
		process, err := os.FindProcess(pid)
		if err != nil {
			return false
		}
		err = process.Signal(os.Signal(nil))
		return err == nil
	}
}

// killProcessByPID 通过PID杀死进程
func (s *JarService) killProcessByPID(pid int) error {
	if pid <= 0 {
		return fmt.Errorf("invalid pid: %d", pid)
	}

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("taskkill", "/F", "/PID", strconv.Itoa(pid))
	} else {
		cmd = exec.Command("kill", "-9", strconv.Itoa(pid))
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("kill process failed: %s, %w", string(output), err)
	}
	return nil
}

// appendLog 写入日志到数据库
func (s *JarService) appendLog(deployID uint, logType, content string) {
	if content == "" {
		return
	}
	log := &model.JarLog{
		DeployID: deployID,
		LogType:  logType,
		Content:  content,
	}
	model.DB.Create(log)
}

// healthCheckLoop 后台健康检查循环，定期检查所有运行中进程的状态
// 每30秒检查一次，确保数据库状态与实际进程状态一致
func (s *JarService) healthCheckLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		s.checkAllRunningProcesses()
	}
}

// checkAllRunningProcesses 检查所有运行中进程的状态
func (s *JarService) checkAllRunningProcesses() {
	var deployments []model.JarDeployment
	model.DB.Where("status = ?", model.JarStatusRunning).Find(&deployments)

	for _, deployment := range deployments {
		if deployment.PID > 0 && !s.isProcessAlive(deployment.PID) {
			logger.L.Warnf("[Jar健康检查] 检测到应用异常退出: deployID=%d, pid=%d",
				deployment.ID, deployment.PID)
			now := time.Now()
			model.DB.Model(&deployment).Updates(map[string]interface{}{
				"status":    model.JarStatusFailed,
				"stoped_at": now,
				"pid":       0,
			})
			s.appendLog(deployment.ID, "system", "⚠️  健康检查检测到应用异常退出")
		} else if deployment.PID > 0 {
			// 更新心跳时间
			now := time.Now()
			model.DB.Model(&deployment).Update("last_heartbeat", now)
		}
	}
}

// HealthCheck 执行健康检查，检查应用的HTTP端点
//
// 参数:
//   - deployID: 部署ID
//
// 返回:
//   - bool: 健康检查通过返回true
//   - string: 健康检查结果消息
func (s *JarService) HealthCheck(deployID uint) (bool, string) {
	var deployment model.JarDeployment
	if err := model.DB.First(&deployment, deployID).Error; err != nil {
		return false, "部署记录不存在"
	}

	if deployment.Status != model.JarStatusRunning {
		return false, fmt.Sprintf("应用未运行，当前状态: %s", deployment.Status)
	}

	// 构建健康检查URL
	checkURL := deployment.HealthCheck
	if checkURL == "" {
		// 默认使用 Spring Boot Actuator 健康检查端点
		checkURL = fmt.Sprintf("http://localhost:%d/actuator/health", deployment.Port)
	} else if !strings.HasPrefix(checkURL, "http://") && !strings.HasPrefix(checkURL, "https://") {
		// 如果是相对路径，拼接主机和端口
		checkURL = fmt.Sprintf("http://localhost:%d%s", deployment.Port, checkURL)
	}

	logger.L.Infof("[Jar服务] 执行健康检查: deployID=%d, url=%s", deployID, checkURL)

	// 设置超时时间
	client := &http.Client{
		Timeout: 5 * time.Second,
	}

	resp, err := client.Get(checkURL)
	if err != nil {
		logger.L.Warnf("[Jar服务] 健康检查请求失败: deployID=%d, err=%v", deployID, err)
		return false, fmt.Sprintf("健康检查请求失败: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	bodyStr := string(body)

	if resp.StatusCode == http.StatusOK {
		logger.L.Infof("[Jar服务] 健康检查通过: deployID=%d, status=%d", deployID, resp.StatusCode)
		return true, fmt.Sprintf("健康检查通过，状态码: %d，响应: %s", resp.StatusCode, bodyStr)
	}

	logger.L.Warnf("[Jar服务] 健康检查失败: deployID=%d, status=%d, body=%s",
		deployID, resp.StatusCode, bodyStr)
	return false, fmt.Sprintf("健康检查失败，状态码: %d，响应: %s", resp.StatusCode, bodyStr)
}
