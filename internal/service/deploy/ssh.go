package deploy

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/cicd/cicd/internal/config"
	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/logger"
	"github.com/cicd/cicd/internal/pkg/ssh"
	"gopkg.in/yaml.v3"
)

// SSHDeployer 通过 SSH 协议将构建产物部署到远程主机。
// 支持并行和串行两种部署模式，可在部署前后执行自定义命令。
type SSHDeployer struct {
	deploy  *model.Deploy    // 关联的部署记录
	project *model.Project   // 关联的项目信息
	config  *SSHDeployConfig // SSH 部署配置
}

// SSHDeployConfig 定义 SSH 部署的配置参数。
type SSHDeployConfig struct {
	Hosts        []string `yaml:"hosts"`         // 目标主机地址列表，格式为 host 或 host:port
	Username     string   `yaml:"username"`      // SSH 登录用户名
	Password     string   `yaml:"password"`      // SSH 登录密码
	KeyPath      string   `yaml:"key_path"`      // SSH 私钥文件路径
	Source       string   `yaml:"source"`        // 产物源目录，为空则使用构建产物目录
	Target       string   `yaml:"target"`        // 远程目标目录，为空则使用 /opt/deploy/{项目名}
	PreCommands  []string `yaml:"pre_commands"`  // 部署前执行的命令列表
	PostCommands []string `yaml:"post_commands"` // 部署后执行的命令列表
	Parallel     bool     `yaml:"parallel"`      // 是否并行部署到所有主机
}

// NewSSHDeployer 创建一个新的 SSH 部署器。
// 从部署记录和项目配置中解析 SSH 部署参数。
//
// 参数:
//   - d: 部署记录
//
// 返回:
//   - *SSHDeployer: 创建的 SSH 部署器
//   - error: 项目不存在或配置解析失败时返回错误
func NewSSHDeployer(d *model.Deploy) (*SSHDeployer, error) {
	var project model.Project
	if err := model.DB.First(&project, d.ProjectID).Error; err != nil {
		logger.L.Errorf("[SSH部署] 查询项目失败: projectID=%d, err=%v", d.ProjectID, err)
		return nil, fmt.Errorf("project not found: %w", err)
	}

	cfg := &SSHDeployConfig{}
	if d.Config != "" {
		if err := yaml.Unmarshal([]byte(d.Config), cfg); err != nil {
			logger.L.Errorf("[SSH部署] 解析部署配置失败: deployID=%d, err=%v", d.ID, err)
			return nil, fmt.Errorf("parse ssh deploy config: %w", err)
		}
	}

	if project.DeployCfg != "" && len(cfg.Hosts) == 0 {
		if err := yaml.Unmarshal([]byte(project.DeployCfg), cfg); err != nil {
			logger.L.Errorf("[SSH部署] 解析项目部署配置失败: projectID=%d, err=%v", d.ProjectID, err)
			return nil, fmt.Errorf("parse project deploy config: %w", err)
		}
	}

	logger.L.Infof("[SSH部署] 部署器初始化完成: deployID=%d, hosts=%v", d.ID, cfg.Hosts)

	return &SSHDeployer{
		deploy:  d,
		project: &project,
		config:  cfg,
	}, nil
}

// Name 返回部署器的名称标识。
func (s *SSHDeployer) Name() string {
	return "SSH集群部署"
}

// Deploy 执行 SSH 部署操作。
// 根据配置选择并行或串行模式将产物部署到所有目标主机。
//
// 返回:
//   - error: 无目标主机或部署失败时返回错误
func (s *SSHDeployer) Deploy() error {
	if len(s.config.Hosts) == 0 {
		logger.L.Warnf("[SSH部署] 未配置目标主机: deployID=%d", s.deploy.ID)
		return fmt.Errorf("no target hosts configured")
	}

	artifactsDir := filepath.Join(config.GlobalConfig.Storage.Artifacts, fmt.Sprintf("project-%d-build-%d", s.project.ID, s.deploy.BuildID))
	sourceDir := s.config.Source
	if sourceDir == "" {
		sourceDir = artifactsDir
	}

	logger.L.Infof("[SSH部署] 开始部署: deployID=%d, sourceDir=%s, parallel=%v, hostCount=%d",
		s.deploy.ID, sourceDir, s.config.Parallel, len(s.config.Hosts))

	if s.config.Parallel {
		return s.deployParallel(sourceDir)
	}
	return s.deploySequential(sourceDir)
}

// deployParallel 并行部署到所有目标主机。
// 使用 goroutine 同时向多个主机部署，收集所有失败的主机错误。
//
// 参数:
//   - sourceDir: 产物源目录路径
//
// 返回:
//   - error: 任一主机部署失败时返回聚合错误
func (s *SSHDeployer) deployParallel(sourceDir string) error {
	var wg sync.WaitGroup
	errCh := make(chan error, len(s.config.Hosts))

	for _, hostAddr := range s.config.Hosts {
		wg.Add(1)
		go func(addr string) {
			defer wg.Done()
			if err := s.deployToHost(addr, sourceDir); err != nil {
				errCh <- fmt.Errorf("host %s: %w", addr, err)
			}
		}(hostAddr)
	}

	wg.Wait()
	close(errCh)

	var errs []error
	for err := range errCh {
		errs = append(errs, err)
	}

	if len(errs) > 0 {
		logger.L.Errorf("[SSH部署] 并行部署部分主机失败: deployID=%d, failedCount=%d", s.deploy.ID, len(errs))
		return fmt.Errorf("%d hosts failed: %v", len(errs), errs)
	}

	logger.L.Infof("[SSH部署] 并行部署全部成功: deployID=%d, hostCount=%d", s.deploy.ID, len(s.config.Hosts))
	return nil
}

// deploySequential 串行部署到所有目标主机。
// 按顺序依次向每个主机部署，首个失败即停止。
//
// 参数:
//   - sourceDir: 产物源目录路径
//
// 返回:
//   - error: 任一主机部署失败时返回错误
func (s *SSHDeployer) deploySequential(sourceDir string) error {
	for _, hostAddr := range s.config.Hosts {
		if err := s.deployToHost(hostAddr, sourceDir); err != nil {
			return fmt.Errorf("host %s: %w", hostAddr, err)
		}
		logger.L.Infof("[SSH部署] 主机部署成功: host=%s", hostAddr)
	}
	logger.L.Infof("[SSH部署] 串行部署全部成功: deployID=%d, hostCount=%d", s.deploy.ID, len(s.config.Hosts))
	return nil
}

// deployToHost 将产物部署到单个远程主机。
// 依次执行：SSH连接 → 前置命令 → 创建目标目录 → 上传文件 → 后置命令。
//
// 参数:
//   - hostAddr: 主机地址，格式为 host 或 host:port
//   - sourceDir: 产物源目录路径
//
// 返回:
//   - error: 任一步骤失败时返回错误
func (s *SSHDeployer) deployToHost(hostAddr, sourceDir string) error {
	defaultTimeout, defaultPort := getGlobalSSHConfig()

	host := hostAddr
	port := defaultPort
	if parts := strings.Split(hostAddr, ":"); len(parts) == 2 {
		host = parts[0]
		fmt.Sscanf(parts[1], "%d", &port)
	}

	logger.L.Infof("[SSH部署] 开始部署到主机: host=%s, port=%d", host, port)

	deployHost := model.DeployHost{
		DeployID: s.deploy.ID,
		Host:     hostAddr,
		Status:   model.DeployStatusRunning,
	}
	model.DB.Create(&deployHost)

	client, err := ssh.NewClient(ssh.SSHConfig{
		Host:     host,
		Port:     port,
		Username: s.config.Username,
		Password: s.config.Password,
		KeyPath:  s.config.KeyPath,
		Timeout:  defaultTimeout,
	})
	if err != nil {
		s.updateHostStatus(deployHost.ID, model.DeployStatusFailed, err.Error())
		logger.L.Errorf("[SSH部署] SSH连接失败: host=%s, err=%v", hostAddr, err)
		return err
	}
	defer client.Close()

	for _, cmd := range s.config.PreCommands {
		output, exitCode, err := client.RunCommand(cmd)
		if err != nil || exitCode != 0 {
			s.updateHostStatus(deployHost.ID, model.DeployStatusFailed, output)
			logger.L.Errorf("[SSH部署] 前置命令执行失败: host=%s, cmd=%s, exitCode=%d", hostAddr, cmd, exitCode)
			return fmt.Errorf("pre command %q failed: %s", cmd, output)
		}
		logger.L.Infof("[SSH部署] 前置命令执行成功: host=%s, cmd=%s", hostAddr, cmd)
	}

	targetDir := s.config.Target
	if targetDir == "" {
		targetDir = "/opt/deploy/" + s.project.Name
	}

	mkdirCmd := fmt.Sprintf("mkdir -p %s", targetDir)
	if _, _, err := client.RunCommand(mkdirCmd); err != nil {
		s.updateHostStatus(deployHost.ID, model.DeployStatusFailed, err.Error())
		logger.L.Errorf("[SSH部署] 创建目标目录失败: host=%s, targetDir=%s, err=%v", hostAddr, targetDir, err)
		return fmt.Errorf("create target dir: %w", err)
	}

	if err := s.uploadDirectory(client, sourceDir, targetDir); err != nil {
		s.updateHostStatus(deployHost.ID, model.DeployStatusFailed, err.Error())
		logger.L.Errorf("[SSH部署] 文件上传失败: host=%s, sourceDir=%s, targetDir=%s, err=%v", hostAddr, sourceDir, targetDir, err)
		return fmt.Errorf("upload files: %w", err)
	}

	for _, cmd := range s.config.PostCommands {
		output, exitCode, err := client.RunCommand(cmd)
		if err != nil || exitCode != 0 {
			fixed, fixInfo, retryCmd := analyzeAndFixDeployError(client, cmd, output)
			if fixed {
				logger.L.Infof("[SSH部署] 部署自愈: host=%s, fix=%s", hostAddr, fixInfo)
				s.appendDeployLog(deployHost.ID, fmt.Sprintf("🔧 %s", fixInfo))

				if retryCmd != "" {
					s.appendDeployLog(deployHost.ID, fmt.Sprintf("重试命令: %s", retryCmd))
					output, exitCode, err = client.RunCommand(retryCmd)
					if err == nil && exitCode == 0 {
						s.appendDeployLog(deployHost.ID, "✅ 自动修复后启动成功")
						logger.L.Infof("[SSH部署] 主机部署自愈成功: host=%s", hostAddr)
						continue
					}
				} else {
					s.appendDeployLog(deployHost.ID, fmt.Sprintf("重试命令: %s", cmd))
					output, exitCode, err = client.RunCommand(cmd)
					if err == nil && exitCode == 0 {
						s.appendDeployLog(deployHost.ID, "✅ 自动修复后启动成功")
						logger.L.Infof("[SSH部署] 主机部署自愈成功: host=%s", hostAddr)
						continue
					}
				}

				s.appendDeployLog(deployHost.ID, "❌ 自动修复后重试仍失败")
				logger.L.Errorf("[SSH部署] 主机部署自愈失败: host=%s", hostAddr)
			}

			s.updateHostStatus(deployHost.ID, model.DeployStatusFailed, output)
			logger.L.Errorf("[SSH部署] 后置命令执行失败: host=%s, cmd=%s, exitCode=%d", hostAddr, cmd, exitCode)
			return fmt.Errorf("post command %q failed: %s", cmd, output)
		}
		logger.L.Infof("[SSH部署] 后置命令执行成功: host=%s, cmd=%s", hostAddr, cmd)
	}

	s.updateHostStatus(deployHost.ID, model.DeployStatusSuccess, "")
	logger.L.Infof("[SSH部署] 主机部署完成: host=%s, targetDir=%s", hostAddr, targetDir)
	return nil
}

// uploadDirectory 将本地目录递归上传到远程主机。
// 先创建远程目录结构，再逐个上传文件内容。
//
// 参数:
//   - client: SSH 客户端连接
//   - localDir: 本地目录路径
//   - remoteDir: 远程目录路径
//
// 返回:
//   - error: 目录遍历或文件上传失败时返回错误
func (s *SSHDeployer) uploadDirectory(client *ssh.Client, localDir, remoteDir string) error {
	logger.L.Infof("[SSH部署] 开始上传目录: localDir=%s, remoteDir=%s", localDir, remoteDir)
	return filepath.Walk(localDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relPath, _ := filepath.Rel(localDir, path)
		remotePath := filepath.Join(remoteDir, relPath)

		if info.IsDir() {
			cmd := fmt.Sprintf("mkdir -p %s", remotePath)
			_, _, err := client.RunCommand(cmd)
			return err
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read file %s: %w", path, err)
		}

		return client.UploadContent(content, remotePath)
	})
}

// Rollback 执行 SSH 部署的回滚操作。
// 将备份目录中的文件恢复到目标目录，如果备份不存在则跳过。
//
// 返回:
//   - error: SSH 连接或回滚命令执行失败时返回错误
func (s *SSHDeployer) Rollback() error {
	backupDir := fmt.Sprintf("/opt/deploy/%s/backup/%d", s.project.Name, s.deploy.ID)
	targetDir := s.config.Target
	if targetDir == "" {
		targetDir = "/opt/deploy/" + s.project.Name
	}

	logger.L.Infof("[SSH部署] 开始回滚: backupDir=%s, targetDir=%s, hostCount=%d", backupDir, targetDir, len(s.config.Hosts))

	for _, hostAddr := range s.config.Hosts {
		host := hostAddr
		port := 22
		if parts := strings.Split(hostAddr, ":"); len(parts) == 2 {
			host = parts[0]
			fmt.Sscanf(parts[1], "%d", &port)
		}

		client, err := ssh.NewClient(ssh.SSHConfig{
			Host:     host,
			Port:     port,
			Username: s.config.Username,
			Password: s.config.Password,
			KeyPath:  s.config.KeyPath,
		})
		if err != nil {
			logger.L.Errorf("[SSH部署] 回滚SSH连接失败: host=%s, err=%v", hostAddr, err)
			return fmt.Errorf("connect %s: %w", hostAddr, err)
		}

		cmd := fmt.Sprintf("cp -r %s/. %s/ 2>/dev/null || echo 'no backup found'", backupDir, targetDir)
		if _, _, err := client.RunCommand(cmd); err != nil {
			client.Close()
			logger.L.Errorf("[SSH部署] 回滚命令执行失败: host=%s, err=%v", hostAddr, err)
			return fmt.Errorf("rollback on %s: %w", hostAddr, err)
		}
		client.Close()
		logger.L.Infof("[SSH部署] 主机回滚完成: host=%s", hostAddr)
	}

	model.DB.Model(s.deploy).Update("status", model.DeployStatusRollback)
	logger.L.Infof("[SSH部署] 回滚完成: deployID=%d", s.deploy.ID)
	return nil
}

// updateHostStatus 更新部署主机记录的状态和日志。
//
// 参数:
//   - hostID: 部署主机记录ID
//   - status: 目标状态
//   - log: 日志信息，为空则不更新
func (s *SSHDeployer) updateHostStatus(hostID uint, status, log string) {
	updates := map[string]interface{}{"status": status}
	if log != "" {
		updates["log"] = log
	}
	model.DB.Model(&model.DeployHost{}).Where("id = ?", hostID).Updates(updates)
}

func (s *SSHDeployer) appendDeployLog(hostID uint, log string) {
	var host model.DeployHost
	if err := model.DB.First(&host, hostID).Error; err != nil {
		return
	}
	existingLog := host.Log
	if existingLog != "" {
		existingLog += "\n"
	}
	model.DB.Model(&host).Update("log", existingLog+log)
}

func analyzeAndFixDeployError(client *ssh.Client, failedCmd string, errorOutput string) (bool, string, string) {
	errorLower := strings.ToLower(errorOutput)
	cmdLower := strings.ToLower(failedCmd)

	if strings.Contains(errorLower, "address already in use") || strings.Contains(errorLower, "端口已被占用") {
		portRegex := regexp.MustCompile(`(\d+)`)
		matches := portRegex.FindAllString(errorOutput, -1)
		for _, match := range matches {
			port := match
			killCmd := fmt.Sprintf("fuser -k %s/tcp 2>/dev/null || lsof -ti:%s | xargs kill -9 2>/dev/null || netstat -tlnp 2>/dev/null | grep :%s | awk '{print $7}' | cut -d'/' -f1 | xargs kill -9 2>/dev/null || true", port, port, port)
			_, _, err := client.RunCommand(killCmd)
			if err == nil {
				return true, fmt.Sprintf("检测到端口 %s 被占用，已尝试杀掉占用进程", port), failedCmd
			}
		}
		return true, "检测到端口被占用，已尝试杀掉占用进程", failedCmd
	}

	if strings.Contains(errorLower, "permission denied") || strings.Contains(errorLower, "权限不够") {
		if strings.Contains(cmdLower, "java") || strings.Contains(cmdLower, "jar") || strings.Contains(cmdLower, "python") || strings.Contains(cmdLower, "node") {
			chmodCmd := fmt.Sprintf("chmod +x %s 2>/dev/null || true", strings.Join(strings.Fields(failedCmd)[:1], " "))
			targetPath := ""
			for _, field := range strings.Fields(failedCmd) {
				if strings.HasSuffix(field, ".jar") || strings.HasSuffix(field, ".sh") || strings.HasSuffix(field, ".py") {
					targetPath = field
					break
				}
			}
			if targetPath != "" {
				chmodCmd = fmt.Sprintf("chmod +x %s && chmod -R 755 $(dirname %s) 2>/dev/null || true", targetPath, targetPath)
			}
			_, _, err := client.RunCommand(chmodCmd)
			if err == nil {
				return true, "检测到权限不足，已尝试添加执行权限", failedCmd
			}
		}
		return true, "检测到权限不足，已尝试添加执行权限", failedCmd
	}

	if (strings.Contains(cmdLower, "java") || strings.Contains(cmdLower, "-jar")) && (strings.Contains(errorLower, "outofmemory") || strings.Contains(errorLower, "内存不足")) {
		if !strings.Contains(failedCmd, "-Xmx") && !strings.Contains(failedCmd, "-Xms") {
			fields := strings.Fields(failedCmd)
			var newCmd []string
			for i, field := range fields {
				newCmd = append(newCmd, field)
				if i == 0 && (field == "java" || strings.HasSuffix(field, "java")) {
					newCmd = append(newCmd, "-Xmx4g", "-Xms1g")
				}
			}
			if len(newCmd) > len(fields) {
				return true, "检测到内存不足，已自动增加 JVM 内存参数: -Xmx4g -Xms1g", strings.Join(newCmd, " ")
			}
		}
	}

	if strings.Contains(errorLower, "no such file or directory") || strings.Contains(errorLower, "没有那个文件或目录") {
		fields := strings.Fields(failedCmd)
		for _, field := range fields {
			if strings.HasPrefix(field, "/") || strings.Contains(field, "./") || strings.HasSuffix(field, ".jar") || strings.HasSuffix(field, ".sh") {
				mkdirCmd := fmt.Sprintf("mkdir -p $(dirname %s) 2>/dev/null || true", field)
				client.RunCommand(mkdirCmd)
				return true, fmt.Sprintf("检测到路径不存在: %s，已尝试创建目录", field), failedCmd
			}
		}
	}

	if strings.Contains(errorLower, "connection refused") || strings.Contains(errorLower, "connect") {
		return false, "检测到网络连接问题，请检查目标服务是否正常运行", ""
	}

	if strings.Contains(errorLower, "classnotfound") || strings.Contains(errorLower, "找不到类") {
		return false, "检测到类缺失错误，可能是依赖打包不完整，请检查构建配置", ""
	}

	if strings.Contains(errorLower, "syntax error") || strings.Contains(errorLower, "语法错误") {
		return false, "检测到命令语法错误，请检查命令配置", ""
	}

	return false, "未识别的错误类型，无法自动修复", ""
}
