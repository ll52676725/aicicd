// Package service 提供 CI/CD 系统的核心业务逻辑，
// 包括构建触发、执行、取消以及构建产物的收集等功能。
// 构建流程涵盖代码拉取、编译执行和产物归档三个阶段，
// 支持基于流水线配置和项目类型的自动化构建。
package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cicd/cicd/internal/config"
	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/docker"
	"github.com/cicd/cicd/internal/pkg/git"
	"github.com/cicd/cicd/internal/pkg/logger"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

// BroadcastLogFunc 构建日志广播函数，由 api 包在初始化时注入。
// 使用回调模式避免 service 包对 api 包的循环依赖。
var BroadcastLogFunc func(buildID uint, stage, content string)

// BuildService 管理构建任务的生命周期，包括触发、执行和取消构建。
// 使用 sync.Map 跟踪正在运行的构建，以支持构建取消操作。
type BuildService struct {
	running sync.Map // 存储正在运行的构建，key 为构建ID，value 为 context.CancelFunc
}

// NewBuildService 创建并返回一个新的 BuildService 实例。
func NewBuildService() *BuildService {
	return &BuildService{}
}

// TriggerParams 是触发构建时所需的参数集合。
type TriggerParams struct {
	ProjectID   uint   // 项目ID，关联要构建的项目
	PipelineID  uint   // 流水线ID，关联要使用的流水线配置
	Branch      string // 分支名称，指定要构建的代码分支
	TriggerType string // 触发类型，如手动触发、Webhook触发等
	UserID      uint   // 触发用户ID，记录是谁触发了此次构建
}

// Trigger 触发一次新的构建任务。
// 根据参数创建构建记录，递增构建编号，并在后台异步执行构建流程。
//
// 参数:
//   - params: 构建触发参数，包含项目ID、流水线ID、分支等信息
//
// 返回:
//   - *model.Build: 创建的构建记录
//   - error: 项目不存在或创建记录失败时返回错误
func (s *BuildService) Trigger(params TriggerParams) (*model.Build, error) {
	var project model.Project
	if err := model.DB.First(&project, params.ProjectID).Error; err != nil {
		logger.L.Errorf("[构建] 查询项目失败: projectID=%d, err=%v", params.ProjectID, err)
		return nil, fmt.Errorf("project not found: %w", err)
	}

	var maxNum struct {
		MaxNum int
	}
	model.DB.Model(&model.Build{}).Where("project_id = ?", params.ProjectID).Select("COALESCE(MAX(build_number), 0) as max_num").Scan(&maxNum)
	buildNumber := maxNum.MaxNum + 1

	now := time.Now()
	build := model.Build{
		BuildNumber: buildNumber,
		ProjectID:   params.ProjectID,
		PipelineID:  params.PipelineID,
		Status:      model.BuildStatusPending,
		Branch:      params.Branch,
		TriggerType: params.TriggerType,
		UserID:      params.UserID,
		StartedAt:   &now,
	}

	if err := model.DB.Create(&build).Error; err != nil {
		logger.L.Errorf("[构建] 创建构建记录失败: projectID=%d, err=%v", params.ProjectID, err)
		return nil, fmt.Errorf("create build: %w", err)
	}

	logger.L.Infof("[构建] 构建已触发: buildID=%d, projectID=%d, branch=%s, buildNumber=%d", build.ID, params.ProjectID, params.Branch, buildNumber)

	go s.execute(&build, &project)

	return &build, nil
}

// Cancel 取消正在运行的构建任务。
// 通过调用存储的 context.CancelFunc 来中断正在执行的构建流程，
// 并将构建状态更新为已取消。
//
// 参数:
//   - buildID: 要取消的构建ID
//
// 返回:
//   - error: 构建不存在或未在运行时返回错误
func (s *BuildService) Cancel(buildID uint) error {
	cancelFunc, ok := s.running.Load(buildID)
	if !ok {
		logger.L.Warnf("[构建] 尝试取消不存在的构建: buildID=%d", buildID)
		return fmt.Errorf("build %d is not running", buildID)
	}

	if cancel, ok := cancelFunc.(context.CancelFunc); ok {
		cancel()
	}

	model.DB.Model(&model.Build{}).Where("id = ?", buildID).Updates(map[string]interface{}{
		"status":      model.BuildStatusCancelled,
		"finished_at": time.Now(),
	})

	logger.L.Infof("[构建] 构建已取消: buildID=%d", buildID)
	return nil
}

// execute 执行构建流程的主入口。
// 按顺序执行代码拉取、编译构建和产物收集三个阶段，
// 任一阶段失败则终止后续阶段并将构建标记为失败。
//
// 参数:
//   - build: 构建记录
//   - project: 关联的项目信息
func (s *BuildService) execute(build *model.Build, project *model.Project) {
	ctx, cancel := context.WithCancel(context.Background())
	s.running.Store(build.ID, cancel)
	defer func() {
		s.running.Delete(build.ID)
		cancel()
	}()

	model.DB.Model(build).Update("status", model.BuildStatusRunning)
	logger.L.Infof("[构建] 构建开始执行: buildID=%d, project=%s, branch=%s", build.ID, project.Name, build.Branch)

	workspace := filepath.Join(config.GlobalConfig.Storage.Workspace, fmt.Sprintf("project-%d-build-%d", project.ID, build.ID))
	os.MkdirAll(workspace, 0755)
	defer os.RemoveAll(workspace)

	success := true
	stages := []struct {
		name string
		fn   func() error
	}{
		{"代码拉取", func() error { return s.cloneRepo(ctx, build, project, workspace) }},
		{"执行构建", func() error { return s.runBuild(ctx, build, project, workspace) }},
		{"收集产物", func() error { return s.collectArtifacts(build, project, workspace) }},
	}

	for _, stage := range stages {
		s.appendLog(build.ID, stage.name, fmt.Sprintf("开始执行: %s", stage.name))
		BroadcastLogFunc(build.ID, stage.name, fmt.Sprintf("开始执行: %s", stage.name))
		if err := stage.fn(); err != nil {
			s.appendLog(build.ID, stage.name, fmt.Sprintf("失败: %s", err.Error()))
			BroadcastLogFunc(build.ID, stage.name, fmt.Sprintf("失败: %s", err.Error()))
			logger.L.Errorf("[构建] 阶段失败: buildID=%d, stage=%s, err=%v", build.ID, stage.name, err)
			success = false
			break
		}
		s.appendLog(build.ID, stage.name, fmt.Sprintf("完成: %s", stage.name))
		BroadcastLogFunc(build.ID, stage.name, fmt.Sprintf("完成: %s", stage.name))
	}

	now := time.Now()
	status := model.BuildStatusSuccess
	if !success {
		status = model.BuildStatusFailed
	}

	duration := int64(0)
	if build.StartedAt != nil {
		duration = int64(now.Sub(*build.StartedAt).Seconds())
	}

	model.DB.Model(build).Updates(map[string]interface{}{
		"status":      status,
		"finished_at": now,
		"duration":    duration,
	})

	logger.L.Infof("[构建] 构建完成: buildID=%d, status=%s, duration=%ds", build.ID, status, duration)
	BroadcastLogFunc(build.ID, "完成", fmt.Sprintf("构建%s，耗时%d秒", status, duration))

	OnBuildComplete(build.UserID, build.ID, status == model.BuildStatusSuccess, duration)
}

// cloneRepo 从远程仓库克隆代码到本地工作空间。
// 支持密码认证和密钥认证，克隆成功后会记录最新的提交哈希。
//
// 参数:
//   - ctx: 上下文，用于支持取消操作
//   - build: 构建记录
//   - project: 关联的项目信息
//   - workspace: 本地工作空间路径
//
// 返回:
//   - error: 克隆失败时返回错误
func (s *BuildService) cloneRepo(ctx context.Context, build *model.Build, project *model.Project, workspace string) error {
	repoURL := project.GitURL
	if project.GitAuthType == model.GitAuthPassword && project.GitUsername != "" {
		repoURL = fmt.Sprintf("https://%s:%s@%s", project.GitUsername, project.GitPassword, project.GitURL)
	}

	logger.L.Infof("[构建] 开始拉取代码: buildID=%d, branch=%s, workspace=%s", build.ID, build.Branch, workspace)
	s.appendLog(build.ID, "代码拉取", fmt.Sprintf("仓库: %s", project.GitURL))
	s.appendLog(build.ID, "代码拉取", fmt.Sprintf("分支: %s", build.Branch))

	result := git.Clone(repoURL, build.Branch, workspace, 1)
	if result.Err != nil {
		errMsg := result.Output
		if errMsg == "" {
			errMsg = result.Err.Error()
		}
		detailedErr := fmt.Sprintf("git clone 失败（退出码 %d）: %s", result.ExitCode, errMsg)
		logger.L.Errorf("[构建] 代码拉取失败: buildID=%d, err=%s", build.ID, detailedErr)

		if strings.Contains(errMsg, "not found") || strings.Contains(errMsg, "does not exist") {
			detailedErr += "\n\n💡 可能的原因：\n1. 仓库地址不正确\n2. 仓库是私有的，需要配置认证信息\n3. 分支名称不存在"
		} else if strings.Contains(errMsg, "timed out") || strings.Contains(errMsg, "could not connect") || strings.Contains(errMsg, "refused") {
			detailedErr += "\n\n💡 可能的原因：\n1. 网络无法访问 GitHub，请检查网络连接\n2. 如果在国内，可能需要配置代理"
		} else if strings.Contains(errMsg, "Authentication failed") || strings.Contains(errMsg, "Permission denied") {
			detailedErr += "\n\n💡 可能的原因：\n1. 仓库需要认证，请配置 Git 用户名和密码\n2. 认证信息不正确"
		}

		return fmt.Errorf("%s", detailedErr)
	}

	commitHash, err := git.GetCommitHash(workspace)
	if err == nil {
		model.DB.Model(build).Update("commit", commitHash)
		s.appendLog(build.ID, "代码拉取", fmt.Sprintf("提交: %s", commitHash))
		logger.L.Infof("[构建] 代码拉取完成: buildID=%d, commit=%s", build.ID, commitHash)
	} else {
		logger.L.Warnf("[构建] 获取提交哈希失败: buildID=%d, err=%v", build.ID, err)
	}

	return nil
}

// runBuild 执行构建过程。
// 优先使用流水线配置执行构建，其次尝试读取项目根目录的 .cicd.yaml，
// 如果都不存在则使用基于项目类型的默认构建命令。
//
// 参数:
//   - ctx: 上下文，用于支持取消操作
//   - build: 构建记录
//   - project: 关联的项目信息
//   - workspace: 本地工作空间路径
//
// 返回:
//   - error: 构建失败时返回错误
func (s *BuildService) runBuild(ctx context.Context, build *model.Build, project *model.Project, workspace string) error {
	if build.PipelineID > 0 {
		var pipeline model.Pipeline
		if dbErr := model.DB.First(&pipeline, build.PipelineID).Error; dbErr == nil {
			logger.L.Infof("[构建] 使用流水线配置构建: buildID=%d, pipelineID=%d", build.ID, build.PipelineID)
			return s.runPipelineBuild(ctx, build, &pipeline, workspace)
		} else {
			logger.L.Warnf("[构建] 流水线查询失败，回退到默认构建: pipelineID=%d, err=%v", build.PipelineID, dbErr)
		}
	}

	cicdYaml := filepath.Join(workspace, ".cicd.yaml")
	if _, err := os.Stat(cicdYaml); err == nil {
		data, err := os.ReadFile(cicdYaml)
		if err != nil {
			logger.L.Errorf("[构建] 读取.cicd.yaml失败: buildID=%d, err=%v", build.ID, err)
			return fmt.Errorf("read .cicd.yaml: %w", err)
		}
		pipeline := &model.Pipeline{Config: string(data)}
		logger.L.Infof("[构建] 使用.cicd.yaml配置构建: buildID=%d", build.ID)
		return s.runPipelineBuild(ctx, build, pipeline, workspace)
	}

	logger.L.Infof("[构建] 使用默认构建命令: buildID=%d, projectType=%s", build.ID, project.Type)
	return s.runDefaultBuild(ctx, build, project, workspace)
}

// isWindows 判断当前操作系统是否为 Windows
func isWindows() bool {
	return runtime.GOOS == "windows"
}

// isPowerShellCommand 检测命令是否包含 PowerShell/bash 特有的语法
func isPowerShellCommand(cmdStr string) bool {
	shellPatterns := []string{
		`if \[`,
		`\$\(`,
		`awk '{`,
		`grep `,
		`sed `,
		`export \w+=`,
		`\[\[`,
		`for .*in.*do`,
		`while .*do`,
		`case .*in`,
		`;\s*then`,
		`\|\s*xargs`,
		`\|\s*head`,
		`\|\s*tail`,
		`\|\s*cut`,
		`\|\s*sort`,
		`\|\s*uniq`,
		`\|\s*wc`,
		`-ge\s+\d+`,
		`-le\s+\d+`,
		`-eq\s+\d+`,
		`-ne\s+\d+`,
		`-gt\s+\d+`,
		`-lt\s+\d+`,
	}

	cmdLower := strings.ToLower(cmdStr)
	for _, pattern := range shellPatterns {
		matched, _ := regexp.MatchString(pattern, cmdLower)
		if matched {
			return true
		}
	}
	return false
}

// runCommand 在工作目录中执行命令，自动适配操作系统
// 支持以 # 开头的注释命令（不执行，仅记录日志）
// 支持 mkdir、echo 等基础文件操作命令
// 自动清理命令中的占位符路径（如 /path/to/）
// Windows 系统自动处理 GBK 编码转换为 UTF-8
// Windows 下优先使用 PowerShell 以支持 bash 风格的命令语法
func runCommand(ctx context.Context, cmdStr, workDir string) ([]byte, error) {
	cmdStr = strings.TrimSpace(cmdStr)

	if strings.HasPrefix(cmdStr, "#") {
		return []byte(cmdStr), nil
	}

	cmdStr = cleanCommandPath(cmdStr)

	if cmdStr == "" {
		return []byte{}, nil
	}

	var cmd *exec.Cmd

	if isWindows() {
		if isPowerShellCommand(cmdStr) {
			cmdStr = convertShellToPowerShell(cmdStr)
			cmd = exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-Command", cmdStr)
		} else {
			cmd = exec.CommandContext(ctx, "cmd", "/c", cmdStr)
		}
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", cmdStr)
	}
	cmd.Dir = workDir
	cmd.Env = os.Environ()

	output, err := cmd.CombinedOutput()

	if isWindows() && len(output) > 0 {
		output = []byte(decodeGBK(output))
	}

	if err != nil {
		errMsg := err.Error()
		if isWindows() {
			errMsg = decodeGBK([]byte(errMsg))
		}
		if len(output) > 0 {
			return output, fmt.Errorf("退出码 %d: %s\n输出: %s",
				cmd.ProcessState.ExitCode(), errMsg, string(output))
		}
		return output, fmt.Errorf("退出码 %d: %s",
			cmd.ProcessState.ExitCode(), errMsg)
	}

	return output, nil
}

// decodeGBK 将 GBK 编码的字节转换为 UTF-8
func decodeGBK(data []byte) string {
	if len(data) == 0 {
		return ""
	}

	reader := transform.NewReader(bytes.NewReader(data), simplifiedchinese.GBK.NewDecoder())
	result, err := io.ReadAll(reader)
	if err != nil {
		return string(data)
	}

	result = bytes.TrimPrefix(result, []byte{0xEF, 0xBB, 0xBF})

	return string(result)
}

// isUselessShellCommand 判断是否为不必要的 shell 检查命令
// 这些命令通常是 AI 生成的环境检查，在我们的环境中可以跳过
func isUselessShellCommand(cmdStr string) bool {
	cmdLower := strings.ToLower(cmdStr)

	uselessPatterns := []string{
		`javac -version`,
		`java -version`,
		`awk.*print.*\$\d+`,
		`awk\s+-f`,
		`cut -d.*-f`,
		`if.*-ge\s+\d+`,
		`if.*-le\s+\d+`,
		`if.*-eq\s+\d+`,
		`if.*jdk.*version`,
		`check.*jdk`,
		`check.*java`,
		`which javac`,
		`which java`,
		`echo.*java_version.*\|`,
		`echo.*\$.*\|.*awk`,
		`\w+_version=\$`,
		`\w+_version=\$\(`,
		`major_version=`,
		`java_version=`,
		`jdk_version=`,
		`\$\(echo`,
		`\$\(java`,
		`\$\(javac`,
		`\$\(which`,
		`print\s+\$\d+`,
		`awk.*\|\|.*exit`,
		`if\s+\[.*\];\s*then`,
		`if\s+\[\[`,
		`fi\s*$`,
		`then\s*$`,
		`else\s*$`,
		`readlink\s+-f`,
		`dirname\s+\$`,
		`basename\s+\$`,
		`uname\s+-`,
		`getconf\s+`,
		`command\s+-v\s+`,
		`type\s+-p\s+`,
		`hash\s+`,
		`\[\s+-[fdexs]\s+`,
		`\[\[\s+-`,
		`echo\s+"jdk`,
		`echo\s+"java`,
		`echo\s+"maven`,
		`echo\s+"detected`,
		`echo\s+"checking`,
		`echo\s+"installing`,
		`echo\s+"downloading`,
		`echo\s+"building`,
		`echo\s+"compiling`,
		`echo\s+"running`,
		`echo\s+"starting`,
		`echo\s+"configuring`,
		`echo\s+"setting\s+up`,
		`echo\s+"required`,
		`echo\s+"found`,
		`echo\s+"not\s+found`,
		`echo\s+"using\s+jdk`,
		`echo\s+"using\s+java`,
		`echo\s+"using\s+maven`,
		`printf\s+.*jdk`,
		`printf\s+.*java`,
		`printf\s+.*version`,
		`mkdir\s+-p\s+/opt`,
		`mkdir\s+-p\s+/usr`,
		`mkdir\s+-p\s+/tmp`,
		`curl\s+-[fsS].*jdk`,
		`curl\s+-[fsS].*java`,
		`curl\s+-[fsS].*maven`,
		`wget\s+.*jdk`,
		`wget\s+.*java`,
		`wget\s+.*maven`,
		`tar\s+-xzf\s+.*jdk`,
		`tar\s+-xzf\s+.*java`,
		`rm\s+-rf\s+/tmp`,
		`update-alternatives`,
		`apt-get\s+install.*jdk`,
		`apt-get\s+install.*java`,
		`yum\s+install.*jdk`,
		`yum\s+install.*java`,
	}

	for _, pattern := range uselessPatterns {
		matched, _ := regexp.MatchString(pattern, cmdLower)
		if matched {
			return true
		}
	}
	return false
}

// convertShellToPowerShell 将 Linux shell 命令转换为 PowerShell 语法
// 支持 export、&& 等语法转换
func convertShellToPowerShell(cmdStr string) string {
	if !isWindows() {
		return cmdStr
	}

	parts := strings.Split(cmdStr, " && ")
	var convertedParts []string

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		if isUselessShellCommand(part) {
			continue
		}

		exportRegex := regexp.MustCompile(`^export\s+(\w+)\s*=\s*(.+)$`)
		if matches := exportRegex.FindStringSubmatch(part); len(matches) == 3 {
			varName := matches[1]
			varValue := strings.Trim(matches[2], "'\"")
			convertedParts = append(convertedParts,
				fmt.Sprintf(`$env:%s = "%s"`, varName, varValue))
			continue
		}

		varAssignRegex := regexp.MustCompile(`^(\w+)\s*=\s*\$\((.+)\)$`)
		if matches := varAssignRegex.FindStringSubmatch(part); len(matches) == 3 {
			continue
		}

		varAssignSimpleRegex := regexp.MustCompile(`^(\w+)\s*=\s*(.+)$`)
		if matches := varAssignSimpleRegex.FindStringSubmatch(part); len(matches) == 3 {
			if strings.Contains(matches[2], "$") || strings.Contains(matches[2], "`") {
				continue
			}
		}

		if strings.HasPrefix(part, "if ") || strings.HasPrefix(part, "fi") ||
			strings.HasPrefix(part, "then") || strings.HasPrefix(part, "else") ||
			strings.HasPrefix(part, "elif") || strings.HasPrefix(part, "do") ||
			strings.HasPrefix(part, "done") || strings.HasPrefix(part, "while ") ||
			strings.HasPrefix(part, "for ") || strings.HasPrefix(part, "case ") {
			continue
		}

		convertedParts = append(convertedParts, part)
	}

	if len(convertedParts) == 0 {
		return ""
	}

	return strings.Join(convertedParts, "; ")
}

// simplifyCommand 简化复杂的 shell 命令
// 移除不必要的环境检查，简化为直接的构建命令
func simplifyCommand(cmdStr string) string {
	if isUselessShellCommand(cmdStr) {
		return ""
	}

	sep := "\n"
	if strings.Contains(cmdStr, " && ") && !strings.Contains(cmdStr, "\n") {
		sep = " && "
	}

	parts := strings.Split(cmdStr, sep)
	var validParts []string

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" || strings.HasPrefix(part, "#") {
			continue
		}
		if isUselessShellCommand(part) {
			continue
		}
		if isWindows() {
			varAssignRegex := regexp.MustCompile(`^\w+\s*=\s*\$`)
			if varAssignRegex.MatchString(part) {
				continue
			}
		}
		validParts = append(validParts, part)
	}

	if len(validParts) == 0 {
		return ""
	}

	return strings.Join(validParts, " && ")
}

// cleanCommandPath 清理命令中的占位符路径
// 移除 cd /path/to/xxx 中的路径占位符，或替换为相对路径
func cleanCommandPath(cmdStr string) string {
	placeholderPatterns := []string{
		`cd\s+/path/to/[\w-]+\s*&&\s*`,
		`cd\s+/path/to/[\w-]+\s*&\s*`,
		`cd\s+/path/to/[\w-]+\s*;`,
		`cd\s+/path/to/[\w-]+`,
		`/path/to/[\w-]+/`,
		`/path/to/[\w-]+`,
	}

	for _, pattern := range placeholderPatterns {
		re := regexp.MustCompile(pattern)
		cmdStr = re.ReplaceAllString(cmdStr, "")
	}

	cmdStr = strings.TrimSpace(cmdStr)

	cmdStr = strings.TrimLeft(cmdStr, "&; ")

	cmdStr = strings.TrimSpace(cmdStr)

	cmdStr = simplifyCommand(cmdStr)

	return cmdStr
}

// detectBuildType 自动检测项目的构建方式
func detectBuildType(workspace string) string {
	if _, err := os.Stat(filepath.Join(workspace, "pom.xml")); err == nil {
		return "maven"
	}
	if _, err := os.Stat(filepath.Join(workspace, "build.gradle")); err == nil {
		return "gradle"
	}
	if _, err := os.Stat(filepath.Join(workspace, "package.json")); err == nil {
		if _, err := os.Stat(filepath.Join(workspace, "nuxt.config.js")); err == nil {
			return "nuxt"
		}
		if _, err := os.Stat(filepath.Join(workspace, "nuxt.config.ts")); err == nil {
			return "nuxt"
		}
		return "node"
	}
	if _, err := os.Stat(filepath.Join(workspace, "go.mod")); err == nil {
		return "go"
	}
	if _, err := os.Stat(filepath.Join(workspace, "Dockerfile")); err == nil {
		return "docker"
	}
	return "unknown"
}

// autoFixMavenEnvironment 自动修复 Maven 构建环境问题
// 检测 JDK 版本和 Lombok 等注解处理器，自动创建 .mvn/jvm.config 解决兼容性问题
func autoFixMavenEnvironment(buildID uint, workspace string, projectJDKVersion string) (bool, string) {
	pomPath := filepath.Join(workspace, "pom.xml")
	if _, err := os.Stat(pomPath); err != nil {
		return false, ""
	}

	pomContent, err := os.ReadFile(pomPath)
	if err != nil {
		return false, ""
	}

	pomStr := string(pomContent)

	hasLombok := strings.Contains(pomStr, "lombok")
	hasMapStruct := strings.Contains(pomStr, "mapstruct")
	hasAspectJ := strings.Contains(pomStr, "aspectj")

	if !hasLombok && !hasMapStruct && !hasAspectJ {
		return false, ""
	}

	systemJDKVersion := detectJDKVersion()
	systemJDKMajor, _ := parseJDKVersion(systemJDKVersion)

	if systemJDKMajor == 0 {
		return false, "无法检测系统 JDK 版本"
	}

	if systemJDKMajor < 16 {
		return false, fmt.Sprintf("系统 JDK 版本为 %d，不需要修复", systemJDKMajor)
	}

	mvnDir := filepath.Join(workspace, ".mvn")
	if err := os.MkdirAll(mvnDir, 0755); err != nil {
		return false, fmt.Sprintf("创建 .mvn 目录失败: %v", err)
	}

	jvmConfigPath := filepath.Join(mvnDir, "jvm.config")
	existingContent := ""
	if content, err := os.ReadFile(jvmConfigPath); err == nil {
		existingContent = string(content)
	}

	requiredOpens := []string{
		"--add-opens jdk.compiler/com.sun.tools.javac.processing=ALL-UNNAMED",
		"--add-opens jdk.compiler/com.sun.tools.javac.util=ALL-UNNAMED",
		"--add-opens jdk.compiler/com.sun.tools.javac.tree=ALL-UNNAMED",
		"--add-opens jdk.compiler/com.sun.tools.javac.comp=ALL-UNNAMED",
		"--add-opens jdk.compiler/com.sun.tools.javac.code=ALL-UNNAMED",
		"--add-opens jdk.compiler/com.sun.tools.javac.jvm=ALL-UNNAMED",
		"--add-opens jdk.compiler/com.sun.tools.javac.parser=ALL-UNNAMED",
		"--add-opens jdk.compiler/com.sun.tools.javac.main=ALL-UNNAMED",
		"--add-opens jdk.compiler/com.sun.tools.javac.model=ALL-UNNAMED",
		"--add-opens jdk.compiler/com.sun.tools.javac.api=ALL-UNNAMED",
		"--add-opens jdk.compiler/com.sun.tools.javac.file=ALL-UNNAMED",
	}

	var missingOpens []string
	for _, open := range requiredOpens {
		if !strings.Contains(existingContent, open) {
			missingOpens = append(missingOpens, open)
		}
	}

	if len(missingOpens) > 0 {
		var jvmConfigContent string
		if existingContent == "" {
			jvmConfigContent = strings.Join(requiredOpens, "\n") + "\n"
		} else {
			jvmConfigContent = existingContent
			if !strings.HasSuffix(jvmConfigContent, "\n") {
				jvmConfigContent += "\n"
			}
			jvmConfigContent += strings.Join(missingOpens, "\n") + "\n"
		}

		if err := os.WriteFile(jvmConfigPath, []byte(jvmConfigContent), 0644); err != nil {
			return false, fmt.Sprintf("写入 jvm.config 失败: %v", err)
		}
	}

	compilerArgs := []string{
		"-J--add-opens=jdk.compiler/com.sun.tools.javac.processing=ALL-UNNAMED",
		"-J--add-opens=jdk.compiler/com.sun.tools.javac.util=ALL-UNNAMED",
		"-J--add-opens=jdk.compiler/com.sun.tools.javac.tree=ALL-UNNAMED",
		"-J--add-opens=jdk.compiler/com.sun.tools.javac.comp=ALL-UNNAMED",
		"-J--add-opens=jdk.compiler/com.sun.tools.javac.code=ALL-UNNAMED",
		"-J--add-opens=jdk.compiler/com.sun.tools.javac.jvm=ALL-UNNAMED",
		"-J--add-opens=jdk.compiler/com.sun.tools.javac.parser=ALL-UNNAMED",
		"-J--add-opens=jdk.compiler/com.sun.tools.javac.main=ALL-UNNAMED",
		"-J--add-opens=jdk.compiler/com.sun.tools.javac.model=ALL-UNNAMED",
		"-J--add-opens=jdk.compiler/com.sun.tools.javac.api=ALL-UNNAMED",
		"-J--add-opens=jdk.compiler/com.sun.tools.javac.file=ALL-UNNAMED",
	}

	pomModified := false

	if !strings.Contains(pomStr, "maven-compiler-plugin") {
		compilerPlugin := fmt.Sprintf(`
  <build>
    <plugins>
      <plugin>
        <groupId>org.apache.maven.plugins</groupId>
        <artifactId>maven-compiler-plugin</artifactId>
        <version>3.11.0</version>
        <configuration>
          <source>1.8</source>
          <target>1.8</target>
          <encoding>UTF-8</encoding>
          <fork>true</fork>
          <compilerArgs>
%s
          </compilerArgs>
        </configuration>
      </plugin>
    </plugins>
  </build>
`, strings.Join(func() []string {
			var lines []string
			for _, arg := range compilerArgs {
				lines = append(lines, fmt.Sprintf("            <arg>%s</arg>", arg))
			}
			return lines
		}(), "\n"))

		insertPos := strings.LastIndex(pomStr, "</project>")
		if insertPos == -1 {
			insertPos = len(pomStr)
		}
		newPomContent := pomStr[:insertPos] + compilerPlugin + pomStr[insertPos:]
		if err := os.WriteFile(pomPath, []byte(newPomContent), 0644); err != nil {
			return false, fmt.Sprintf("修改 pom.xml 失败: %v", err)
		}
		pomModified = true
	} else {
		re := regexp.MustCompile(`(?s)(<artifactId>maven-compiler-plugin</artifactId>)(.*?)(</plugin>)`)
		matches := re.FindStringSubmatch(pomStr)
		if len(matches) >= 3 {
			pluginBlock := matches[0]

			if !strings.Contains(pluginBlock, "<fork>true</fork>") {
				pluginBlock = strings.Replace(pluginBlock, "</configuration>", "<fork>true</fork>\n        </configuration>", 1)
			}

			if !strings.Contains(pluginBlock, "<version>") {
				pluginBlock = strings.Replace(pluginBlock, "</artifactId>", "</artifactId>\n        <version>3.11.0</version>", 1)
			} else {
				versionRe := regexp.MustCompile(`<version>\s*\d+\.\d+[^<]*\s*</version>`)
				pluginBlock = versionRe.ReplaceAllString(pluginBlock, "<version>3.11.0</version>")
			}

			if !strings.Contains(pluginBlock, "<compilerArgs>") {
				compilerArgsBlock := fmt.Sprintf(`<fork>true</fork>
          <compilerArgs>
%s
          </compilerArgs>`, strings.Join(func() []string {
					var lines []string
					for _, arg := range compilerArgs {
						lines = append(lines, fmt.Sprintf("            <arg>%s</arg>", arg))
					}
					return lines
				}(), "\n"))

				if strings.Contains(pluginBlock, "<configuration>") {
					pluginBlock = strings.Replace(pluginBlock, "</configuration>",
						compilerArgsBlock+"\n        </configuration>", 1)
				} else {
					pluginBlock = strings.Replace(pluginBlock, "</plugin>",
						fmt.Sprintf("      <configuration>\n        %s\n      </configuration>\n    </plugin>", compilerArgsBlock), 1)
				}
			}

			newPomContent := strings.Replace(pomStr, matches[0], pluginBlock, 1)
			if newPomContent != pomStr {
				if err := os.WriteFile(pomPath, []byte(newPomContent), 0644); err != nil {
					return false, fmt.Sprintf("修改 pom.xml 失败: %v", err)
				}
				pomModified = true
			}
		}
	}

	versionInfo := fmt.Sprintf("JDK %d", systemJDKMajor)
	if projectJDKVersion != "" {
		projectJDKMajor, _ := parseJDKVersion(projectJDKVersion)
		if projectJDKMajor != systemJDKMajor {
			versionInfo = fmt.Sprintf("项目要求 JDK %s，但系统 JDK 为 %d", projectJDKVersion, systemJDKMajor)
		}
	}

	var fixDetails []string
	if len(missingOpens) > 0 {
		fixDetails = append(fixDetails, fmt.Sprintf("创建 .mvn/jvm.config（%d 个 --add-opens）", len(requiredOpens)))
	}
	if pomModified {
		fixDetails = append(fixDetails, "修改 pom.xml（升级 compiler 到 3.11.0 + 添加 -J--add-opens 编译参数 + fork=true）")
	}

	if len(fixDetails) == 0 {
		return false, "无需修复"
	}

	info := fmt.Sprintf("自动修复: %s + Lombok/MapStruct 兼容性问题 → %s",
		versionInfo, strings.Join(fixDetails, "；"))
	logger.L.Infof("[构建] %s: buildID=%d", info, buildID)
	return true, info
}

// detectJDKVersion 检测系统安装的 JDK 版本
func detectJDKVersion() string {
	cmd := exec.Command("java", "-version")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return ""
	}

	re := regexp.MustCompile(`version\s+"([^"]+)"`)
	matches := re.FindStringSubmatch(string(output))
	if len(matches) >= 2 {
		return matches[1]
	}
	return ""
}

// parseJDKVersion 解析 JDK 版本号，返回主版本号
// 例如: "1.8.0_291" -> 8, "17.0.1" -> 17
func parseJDKVersion(version string) (int, string) {
	parts := strings.Split(version, ".")
	if len(parts) == 0 {
		return 0, ""
	}

	if parts[0] == "1" && len(parts) > 1 {
		major, _ := strconv.Atoi(parts[1])
		return major, version
	}

	major, _ := strconv.Atoi(parts[0])
	return major, version
}

func shouldUseDockerBuild(workspace string, buildID uint, userConfig *ProjectEnvConfig) (string, bool) {
	dockerInfo := docker.GetDockerInfo()
	if !dockerInfo.Available {
		return "", false
	}

	profile := detectBuildEnvProfile(workspace, userConfig)
	if profile == nil {
		return "", false
	}

	recommendations := docker.RecommendImages(profile)
	for _, rec := range recommendations {
		if rec.Available && rec.MatchScore >= 90 {
			logger.L.Infof("[构建] 匹配到 Docker 镜像: %s (score=%d)", rec.FullImage, rec.MatchScore)
			return rec.FullImage, true
		}
	}

	if len(recommendations) > 0 {
		best := recommendations[0]
		if best.NeedPull {
			logger.L.Infof("[构建] 推荐 Docker 镜像 %s 但未安装，尝试自动拉取", best.FullImage)
			if err := docker.PullImage(best.FullImage); err != nil {
				logger.L.Warnf("[构建] 自动拉取镜像失败: %v", err)
				return "", false
			}
			return best.FullImage, true
		}
	}

	return "", false
}

func detectBuildEnvProfile(workspace string, userConfig *ProjectEnvConfig) *docker.BuildEnvProfile {
	buildType := detectBuildType(workspace)
	profile := &docker.BuildEnvProfile{}

	switch buildType {
	case "maven":
		profile.Language = "java"
		profile.BuildTool = "maven"
		pomContent, err := os.ReadFile(filepath.Join(workspace, "pom.xml"))
		if err == nil {
			pomStr := string(pomContent)
			profile.RequiredJDK = extractJDKVersionFromPom(pomStr)
			if strings.Contains(pomStr, "spring-boot") {
				profile.Framework = "spring-boot"
			}
		}
		if userConfig != nil && userConfig.JDKVersion != "" {
			profile.RequiredJDK = userConfig.JDKVersion
		}
		if profile.RequiredJDK == "" {
			profile.RequiredJDK = detectJDKVersionFromSystem()
		}
	case "gradle":
		profile.Language = "java"
		profile.BuildTool = "gradle"
		gradleFile := filepath.Join(workspace, "build.gradle")
		if _, err := os.Stat(gradleFile); os.IsNotExist(err) {
			gradleFile = filepath.Join(workspace, "build.gradle.kts")
		}
		if content, err := os.ReadFile(gradleFile); err == nil {
			profile.RequiredJDK = extractJDKVersionFromGradle(string(content))
		}
		if userConfig != nil && userConfig.JDKVersion != "" {
			profile.RequiredJDK = userConfig.JDKVersion
		}
		if profile.RequiredJDK == "" {
			profile.RequiredJDK = detectJDKVersionFromSystem()
		}
	case "node", "nuxt":
		profile.Language = "javascript"
		profile.BuildTool = "npm"
		pkgContent, err := os.ReadFile(filepath.Join(workspace, "package.json"))
		if err == nil {
			var pkg map[string]interface{}
			if jsonErr := jsonUnmarshal(pkgContent, &pkg); jsonErr == nil {
				if deps, ok := pkg["dependencies"].(map[string]interface{}); ok {
					if _, hasVue := deps["vue"]; hasVue {
						profile.Framework = "vue"
					} else if _, hasReact := deps["react"]; hasReact {
						profile.Framework = "react"
					} else if _, hasNext := deps["next"]; hasNext {
						profile.Framework = "next.js"
					}
				}
				if engines, ok := pkg["engines"].(map[string]interface{}); ok {
					if node, ok := engines["node"].(string); ok {
						profile.RequiredNode = node
					}
				}
			}
		}
		if userConfig != nil && userConfig.NodeVersion != "" {
			profile.RequiredNode = userConfig.NodeVersion
		}
		if fileExistsInWorkspace(workspace, "pnpm-lock.yaml") {
			profile.BuildTool = "pnpm"
		} else if fileExistsInWorkspace(workspace, "yarn.lock") {
			profile.BuildTool = "yarn"
		}
		if fileExistsInWorkspace(workspace, "tsconfig.json") {
			profile.Language = "typescript"
		}
	case "go":
		profile.Language = "go"
		profile.BuildTool = "go"
		goModContent, err := os.ReadFile(filepath.Join(workspace, "go.mod"))
		if err == nil {
			for _, line := range strings.Split(string(goModContent), "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "go ") {
					profile.RequiredGo = strings.TrimPrefix(line, "go ")
					break
				}
			}
		}
		if userConfig != nil && userConfig.GoVersion != "" {
			profile.RequiredGo = userConfig.GoVersion
		}
	default:
		return nil
	}

	if profile.RequiredJDK == "" {
		profile.RequiredJDK = detectJDKVersionFromSystem()
	}
	if profile.RequiredNode == "" {
		profile.RequiredNode = detectNodeVersionFromSystem()
		if profile.RequiredNode == "" {
			profile.RequiredNode = "18"
		}
	}
	if profile.RequiredGo == "" {
		profile.RequiredGo = "1.21"
	}

	return profile
}

func extractJDKVersionFromPom(pomStr string) string {
	patterns := []string{
		`<maven.compiler.source>([^<]+)</maven.compiler.source>`,
		`<maven.compiler.target>([^<]+)</maven.compiler.target>`,
		`<java.version>([^<]+)</java.version>`,
	}
	for _, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		matches := re.FindStringSubmatch(pomStr)
		if len(matches) >= 2 {
			v := strings.TrimSpace(matches[1])
			if strings.HasPrefix(v, "1.") {
				return strings.TrimPrefix(v, "1.")
			}
			return v
		}
	}
	return ""
}

func extractJDKVersionFromGradle(gradleStr string) string {
	patterns := []string{
		`sourceCompatibility\s*=\s*['"]?JavaVersion\.VERSION_([\d_]+)['"]?`,
		`sourceCompatibility\s*=\s*['"]([\d.]+)['"]`,
		`targetCompatibility\s*=\s*['"]?JavaVersion\.VERSION_([\d_]+)['"]?`,
		`targetCompatibility\s*=\s*['"]([\d.]+)['"]`,
	}
	for _, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		matches := re.FindStringSubmatch(gradleStr)
		if len(matches) >= 2 {
			v := strings.TrimSpace(strings.ReplaceAll(matches[1], "_", "."))
			if strings.HasPrefix(v, "1.") {
				return strings.TrimPrefix(v, "1.")
			}
			return v
		}
	}
	return ""
}

func detectJDKVersionFromSystem() string {
	cmd := exec.Command("java", "-version")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return ""
	}
	re := regexp.MustCompile(`version\s+"([^"]+)"`)
	matches := re.FindStringSubmatch(string(output))
	if len(matches) >= 2 {
		version := matches[1]
		parts := strings.Split(version, ".")
		if len(parts) > 0 {
			if parts[0] == "1" && len(parts) > 1 {
				return parts[1]
			}
			return parts[0]
		}
	}
	return ""
}

func detectNodeVersionFromSystem() string {
	cmd := exec.Command("node", "--version")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return ""
	}
	re := regexp.MustCompile(`v?(\d+)`)
	matches := re.FindStringSubmatch(string(output))
	if len(matches) >= 2 {
		return matches[1]
	}
	return ""
}

func parseProjectEnvConfig(envVars string) *ProjectEnvConfig {
	if envVars == "" || envVars == "{}" {
		return nil
	}
	var config ProjectEnvConfig
	if err := json.Unmarshal([]byte(envVars), &config); err != nil {
		return nil
	}
	if config.JDKVersion == "" && config.NodeVersion == "" && config.GoVersion == "" {
		return nil
	}
	return &config
}

type ProjectEnvConfig struct {
	JDKVersion  string `json:"JDK_VERSION"`
	NodeVersion string `json:"NODE_VERSION"`
	GoVersion   string `json:"GO_VERSION"`
	AddJvmOpts  bool   `json:"ADD_JVM_OPTS"`
}

func (s *BuildService) getUserEnvConfig(projectID uint) *ProjectEnvConfig {
	var project model.Project
	if err := model.DB.First(&project, projectID).Error; err != nil {
		return nil
	}
	return parseProjectEnvConfig(project.EnvVars)
}

func fileExistsInWorkspace(workspace, name string) bool {
	_, err := os.Stat(filepath.Join(workspace, name))
	return err == nil
}

func jsonUnmarshal(data []byte, v interface{}) error {
	return json.Unmarshal(data, v)
}

func runDockerCommand(ctx context.Context, image, cmdStr, workspace string) ([]byte, error) {
	absWorkspace, _ := filepath.Abs(workspace)
	dockerCmd := fmt.Sprintf(
		"docker run --rm -v %s:/app -w /app %s sh -c '%s'",
		absWorkspace, image, cmdStr,
	)

	if runtime.GOOS == "windows" {
		dockerCmd = fmt.Sprintf(
			"docker run --rm -v %s:/app -w /app %s cmd /c %s",
			absWorkspace, image, cmdStr,
		)
	}

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/c", dockerCmd)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", dockerCmd)
	}
	cmd.Dir = workspace
	cmd.Env = os.Environ()
	return cmd.CombinedOutput()
}

// detectSubProjects 检测子目录中的前端/后端项目
func detectSubProjects(workspace string) (frontendDir, backendDir string) {
	entries, err := os.ReadDir(workspace)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		subDir := filepath.Join(workspace, entry.Name())
		name := strings.ToLower(entry.Name())

		if frontendDir == "" {
			if _, err := os.Stat(filepath.Join(subDir, "package.json")); err == nil {
				if strings.Contains(name, "front") || strings.Contains(name, "ui") ||
					strings.Contains(name, "web") || strings.Contains(name, "admin") ||
					strings.Contains(name, "view") || strings.Contains(name, "wx") {
					frontendDir = entry.Name()
				}
			}
		}

		if backendDir == "" {
			if _, err := os.Stat(filepath.Join(subDir, "pom.xml")); err == nil {
				backendDir = entry.Name()
			} else if _, err := os.Stat(filepath.Join(subDir, "go.mod")); err == nil {
				backendDir = entry.Name()
			} else if _, err := os.Stat(filepath.Join(subDir, "package.json")); err == nil {
				pkgContent, _ := os.ReadFile(filepath.Join(subDir, "package.json"))
				if strings.Contains(string(pkgContent), "express") ||
					strings.Contains(string(pkgContent), "koa") ||
					strings.Contains(string(pkgContent), "nest") ||
					strings.Contains(string(pkgContent), "egg") {
					if !strings.Contains(name, "front") && !strings.Contains(name, "ui") {
						backendDir = entry.Name()
					}
				}
			}
		}
	}
	return
}

// runPipelineBuild 按照流水线配置依次执行各个构建阶段。
// 跳过 Git 类型的阶段，执行脚本和部署类型的阶段命令。
//
// 参数:
//   - ctx: 上下文，用于支持取消操作
//   - build: 构建记录
//   - pipeline: 流水线配置
//   - workspace: 本地工作空间路径
//
// 返回:
//   - error: 命令执行失败时返回错误
func (s *BuildService) runPipelineBuild(ctx context.Context, build *model.Build, pipeline *model.Pipeline, workspace string) error {
	pipelineCfg, err := model.ParsePipelineConfig(pipeline.Config)
	if err != nil {
		logger.L.Errorf("[构建] 解析流水线配置失败: buildID=%d, err=%v", build.ID, err)
		return fmt.Errorf("parse pipeline config: %w", err)
	}

	userConfig := s.getUserEnvConfig(build.ProjectID)

	buildType := detectBuildType(workspace)
	if buildType == "maven" && userConfig != nil && userConfig.JDKVersion != "" {
		systemJDK := detectJDKVersion()
		systemJDKMajor, _ := parseJDKVersion(systemJDK)
		userJDKMajor, _ := parseJDKVersion(userConfig.JDKVersion)
		if systemJDKMajor != 0 && userJDKMajor != 0 && systemJDKMajor != userJDKMajor {
			warning := fmt.Sprintf("⚠️  版本不匹配警告：您选择了 JDK %s，但系统实际 JDK 版本为 %s",
				userConfig.JDKVersion, systemJDK)
			warning += "。建议使用 Docker 构建以确保版本正确。"
			s.appendLog(build.ID, "执行构建", warning)
			BroadcastLogFunc(build.ID, "执行构建", warning)
			logger.L.Warnf("[构建] %s: buildID=%d", warning, build.ID)
		}
	}

	if buildType == "maven" {
		profile := detectBuildEnvProfile(workspace, userConfig)
		projectJDK := ""
		if profile != nil {
			projectJDK = profile.RequiredJDK
			if userConfig != nil && userConfig.JDKVersion != "" {
				projectJDK = userConfig.JDKVersion
			}
		}
		fixed, fixInfo := autoFixMavenEnvironment(build.ID, workspace, projectJDK)
		if fixed {
			s.appendLog(build.ID, "执行构建", fmt.Sprintf("✅ %s", fixInfo))
			BroadcastLogFunc(build.ID, "执行构建", fmt.Sprintf("✅ %s", fixInfo))
		}
	}

	if dockerImage, ok := shouldUseDockerBuild(workspace, build.ID, userConfig); ok {
		s.appendLog(build.ID, "执行构建", fmt.Sprintf("🐳 使用 Docker 镜像构建: %s", dockerImage))
		BroadcastLogFunc(build.ID, "执行构建", fmt.Sprintf("🐳 使用 Docker 镜像构建: %s", dockerImage))
		return s.runDockerBuild(ctx, build, workspace, dockerImage, buildType)
	}

	for _, stage := range pipelineCfg.Stages {
		select {
		case <-ctx.Done():
			logger.L.Warnf("[构建] 流水线执行被取消: buildID=%d, stage=%s", build.ID, stage.Name)
			return ctx.Err()
		default:
		}

		if stage.Type == model.StageTypeGit {
			continue
		}

		if stage.Type == model.StageTypeScript || stage.Type == model.StageTypeDeploy {
			for _, cmd := range stage.Commands {
				cleanedCmd := cleanCommandPath(cmd)
				if cleanedCmd == "" {
					s.appendLog(build.ID, stage.Name, fmt.Sprintf("跳过命令（已自动过滤）: %s", cmd))
					BroadcastLogFunc(build.ID, stage.Name, fmt.Sprintf("⏭️  跳过: %s", cmd))
					continue
				}

				s.appendLog(build.ID, stage.Name, fmt.Sprintf("执行: %s", cleanedCmd))
				BroadcastLogFunc(build.ID, stage.Name, fmt.Sprintf("$ %s", cleanedCmd))

				output, err := runCommand(ctx, cleanedCmd, workspace)
				if len(output) > 0 {
					s.appendLog(build.ID, stage.Name, string(output))
					BroadcastLogFunc(build.ID, stage.Name, string(output))
				}

				if err != nil {
					logger.L.Errorf("[构建] 流水线命令执行失败: buildID=%d, stage=%s, cmd=%s, err=%v", build.ID, stage.Name, cleanedCmd, err)

					fixed, fixInfo := analyzeAndFixBuildError(build.ID, workspace, buildType, string(output), 1)
					if fixed {
						s.appendLog(build.ID, stage.Name, fmt.Sprintf("🔧 %s", fixInfo))
						BroadcastLogFunc(build.ID, stage.Name, fmt.Sprintf("🔧 %s", fixInfo))
						s.appendLog(build.ID, stage.Name, fmt.Sprintf("重试命令: %s", cleanedCmd))
						BroadcastLogFunc(build.ID, stage.Name, fmt.Sprintf("$ (重试) %s", cleanedCmd))

						output, retryErr := runCommand(ctx, cleanedCmd, workspace)
						if len(output) > 0 {
							s.appendLog(build.ID, stage.Name, string(output))
							BroadcastLogFunc(build.ID, stage.Name, string(output))
						}
						if retryErr != nil {
							s.appendLog(build.ID, stage.Name, "❌ 自动修复后重试仍失败")
							BroadcastLogFunc(build.ID, stage.Name, "❌ 自动修复后重试仍失败")
							return fmt.Errorf("command %q failed (even after auto-fix): %w", cleanedCmd, retryErr)
						}
						s.appendLog(build.ID, stage.Name, "✅ 自动修复后构建成功")
						BroadcastLogFunc(build.ID, stage.Name, "✅ 自动修复后构建成功")
						continue
					}

					return fmt.Errorf("command %q failed: %w", cleanedCmd, err)
				}
			}
		}
	}

	return nil
}

// runDefaultBuild 使用基于项目类型的默认命令执行构建。
// 前端项目执行 npm install 和 npm run build，
// 后端项目执行 go build，全栈项目依次执行前后端构建。
//
// 参数:
//   - ctx: 上下文，用于支持取消操作
//   - build: 构建记录
//   - project: 关联的项目信息
//   - workspace: 本地工作空间路径
//
// 返回:
//   - error: 不支持的项目类型或命令执行失败时返回错误
func (s *BuildService) runDefaultBuild(ctx context.Context, build *model.Build, project *model.Project, workspace string) error {
	buildType := detectBuildType(workspace)
	s.appendLog(build.ID, "执行构建", fmt.Sprintf("检测到项目构建方式: %s", buildType))
	BroadcastLogFunc(build.ID, "执行构建", fmt.Sprintf("🔍 自动检测项目构建方式: %s", buildType))

	userConfig := s.getUserEnvConfig(build.ProjectID)

	var profile *docker.BuildEnvProfile
	if buildType == "maven" || buildType == "node" || buildType == "nuxt" || buildType == "go" {
		profile = detectBuildEnvProfile(workspace, userConfig)
	}

	if buildType == "maven" && userConfig != nil && userConfig.JDKVersion != "" {
		systemJDK := detectJDKVersion()
		systemJDKMajor, _ := parseJDKVersion(systemJDK)
		userJDKMajor, _ := parseJDKVersion(userConfig.JDKVersion)
		if systemJDKMajor != 0 && userJDKMajor != 0 && systemJDKMajor != userJDKMajor {
			warning := fmt.Sprintf("⚠️  版本不匹配警告：您选择了 JDK %s，但系统实际 JDK 版本为 %s",
				userConfig.JDKVersion, systemJDK)
			if profile != nil && profile.RequiredJDK != "" {
				projectJDKMajor, _ := parseJDKVersion(profile.RequiredJDK)
				if projectJDKMajor != systemJDKMajor {
					warning += fmt.Sprintf("，项目要求 JDK %s", profile.RequiredJDK)
				}
			}
			warning += "。建议使用 Docker 构建以确保版本正确。"
			s.appendLog(build.ID, "执行构建", warning)
			BroadcastLogFunc(build.ID, "执行构建", warning)
			logger.L.Warnf("[构建] %s: buildID=%d", warning, build.ID)
		}
	}

	if dockerImage, ok := shouldUseDockerBuild(workspace, build.ID, userConfig); ok {
		s.appendLog(build.ID, "执行构建", fmt.Sprintf("🐳 使用 Docker 镜像构建: %s", dockerImage))
		BroadcastLogFunc(build.ID, "执行构建", fmt.Sprintf("🐳 使用 Docker 镜像构建: %s", dockerImage))

		if buildType == "maven" {
			projectJDK := ""
			if profile != nil {
				projectJDK = profile.RequiredJDK
				if userConfig != nil && userConfig.JDKVersion != "" {
					projectJDK = userConfig.JDKVersion
				}
			}
			fixed, fixInfo := autoFixMavenEnvironment(build.ID, workspace, projectJDK)
			if fixed {
				s.appendLog(build.ID, "执行构建", fmt.Sprintf("✅ %s", fixInfo))
			}
		}

		return s.runDockerBuild(ctx, build, workspace, dockerImage, buildType)
	}

	projectJDK := ""
	if buildType == "maven" {
		if profile != nil {
			projectJDK = profile.RequiredJDK
			if userConfig != nil && userConfig.JDKVersion != "" {
				projectJDK = userConfig.JDKVersion
			}
		}
		fixed, fixInfo := autoFixMavenEnvironment(build.ID, workspace, projectJDK)
		if fixed {
			s.appendLog(build.ID, "执行构建", fmt.Sprintf("✅ %s", fixInfo))
			BroadcastLogFunc(build.ID, "执行构建", fmt.Sprintf("✅ %s", fixInfo))
		}
	}

	var commands []string

	switch buildType {
	case "maven":
		commands = []string{
			"mvn clean package -DskipTests -q",
		}
		s.appendLog(build.ID, "执行构建", "Java Maven 项目，执行 mvn package")
	case "gradle":
		commands = []string{
			"gradle build -x test",
		}
		s.appendLog(build.ID, "执行构建", "Java Gradle 项目，执行 gradle build")
	case "node", "nuxt":
		commands = []string{
			"npm install --registry=https://registry.npmmirror.com",
			"npm run build",
		}
		s.appendLog(build.ID, "执行构建", "Node.js 项目，执行 npm install && npm run build")
	case "go":
		commands = []string{
			"go build -o app .",
		}
		s.appendLog(build.ID, "执行构建", "Go 项目，执行 go build")
	default:
		frontendDir, backendDir := detectSubProjects(workspace)
		if frontendDir != "" || backendDir != "" {
			s.appendLog(build.ID, "执行构建", fmt.Sprintf("检测到子项目: 前端=%s, 后端=%s", frontendDir, backendDir))
			BroadcastLogFunc(build.ID, "执行构建", fmt.Sprintf("📁 检测到子项目: 前端=%s, 后端=%s", frontendDir, backendDir))

			if frontendDir != "" {
				feBuildType := detectBuildType(filepath.Join(workspace, frontendDir))
				switch feBuildType {
				case "node", "nuxt":
					commands = append(commands,
						fmt.Sprintf("cd %s && npm install --registry=https://registry.npmmirror.com", frontendDir),
						fmt.Sprintf("cd %s && npm run build", frontendDir),
					)
				}
			}
			if backendDir != "" {
				beBuildType := detectBuildType(filepath.Join(workspace, backendDir))
				switch beBuildType {
				case "maven":
					commands = append(commands,
						fmt.Sprintf("cd %s && mvn clean package -DskipTests -q", backendDir),
					)
				case "gradle":
					commands = append(commands,
						fmt.Sprintf("cd %s && gradle build -x test", backendDir),
					)
				case "node":
					commands = append(commands,
						fmt.Sprintf("cd %s && npm install --registry=https://registry.npmmirror.com", backendDir),
					)
				case "go":
					commands = append(commands,
						fmt.Sprintf("cd %s && go build -o app .", backendDir),
					)
				}
			}

			if len(commands) == 0 {
				return fmt.Errorf("无法识别项目的构建方式，请配置流水线或添加 .cicd.yaml 文件")
			}
		} else {
			switch project.Type {
			case model.ProjectTypeFrontend:
				commands = []string{
					"npm install --registry=https://registry.npmmirror.com",
					"npm run build",
				}
			case model.ProjectTypeBackend:
				commands = []string{
					"go build -o app .",
				}
			case model.ProjectTypeFullstack:
				commands = []string{
					"cd frontend && npm install --registry=https://registry.npmmirror.com && npm run build",
					"cd backend && go build -o app .",
				}
			default:
				return fmt.Errorf("无法识别项目的构建方式，请配置流水线或添加 .cicd.yaml 文件")
			}
		}
	}

	for _, cmd := range commands {
		select {
		case <-ctx.Done():
			logger.L.Warnf("[构建] 默认构建被取消: buildID=%d", build.ID)
			return ctx.Err()
		default:
		}

		s.appendLog(build.ID, "执行构建", fmt.Sprintf("执行: %s", cmd))
		BroadcastLogFunc(build.ID, "执行构建", fmt.Sprintf("$ %s", cmd))

		output, err := runCommand(ctx, cmd, workspace)
		if len(output) > 0 {
			s.appendLog(build.ID, "执行构建", string(output))
			BroadcastLogFunc(build.ID, "执行构建", string(output))
		}
		if err != nil {
			logger.L.Errorf("[构建] 默认构建命令失败: buildID=%d, cmd=%s, err=%v", build.ID, cmd, err)

			fixed, fixInfo := analyzeAndFixBuildError(build.ID, workspace, buildType, string(output), 1)
			if fixed {
				s.appendLog(build.ID, "执行构建", fmt.Sprintf("🔧 %s", fixInfo))
				BroadcastLogFunc(build.ID, "执行构建", fmt.Sprintf("🔧 %s", fixInfo))
				s.appendLog(build.ID, "执行构建", fmt.Sprintf("重试命令: %s", cmd))
				BroadcastLogFunc(build.ID, "执行构建", fmt.Sprintf("$ (重试) %s", cmd))

				output, retryErr := runCommand(ctx, cmd, workspace)
				if len(output) > 0 {
					s.appendLog(build.ID, "执行构建", string(output))
					BroadcastLogFunc(build.ID, "执行构建", string(output))
				}
				if retryErr != nil {
					s.appendLog(build.ID, "执行构建", "❌ 自动修复后重试仍失败")
					BroadcastLogFunc(build.ID, "执行构建", "❌ 自动修复后重试仍失败")
					return fmt.Errorf("command %q failed (even after auto-fix): %w", cmd, retryErr)
				}
				s.appendLog(build.ID, "执行构建", "✅ 自动修复后构建成功")
				BroadcastLogFunc(build.ID, "执行构建", "✅ 自动修复后构建成功")
				continue
			}

			return fmt.Errorf("command %q failed: %w", cmd, err)
		}
	}

	return nil
}

func analyzeAndFixBuildError(buildID uint, workspace, buildType, errorOutput string, attempt int) (bool, string) {
	if attempt > 2 {
		return false, "已达到最大重试次数"
	}

	errorLower := strings.ToLower(errorOutput)

	if strings.Contains(errorOutput, "does not export com.sun.tools.javac") ||
		strings.Contains(errorOutput, "IllegalAccessError") ||
		strings.Contains(errorOutput, "module jdk.compiler") {
		fixed, info := autoFixMavenEnvironment(buildID, workspace, "")
		if fixed {
			return true, info
		}
		return false, "无法自动修复 JDK 模块兼容性问题"
	}

	if strings.Contains(errorLower, "lombok") && strings.Contains(errorLower, "error") {
		if strings.Contains(errorOutput, "jdk.compiler") {
			fixed, info := autoFixMavenEnvironment(buildID, workspace, "")
			if fixed {
				return true, info
			}
		}
	}

	if strings.Contains(errorLower, "cannot find symbol") || strings.Contains(errorLower, "找不到符号") {
		if buildType == "maven" {
			cmd := exec.Command("mvn", "clean", "install", "-DskipTests", "-q")
			cmd.Dir = workspace
			output, err := cmd.CombinedOutput()
			if err == nil {
				return true, "已执行 mvn install 修复依赖问题"
			}
			logger.L.Warnf("[构建] 自动执行 mvn install 失败: %v, output=%s", err, string(output))
		}
	}

	if strings.Contains(errorLower, "out of memory") || strings.Contains(errorLower, "outofmemoryerror") {
		if buildType == "maven" {
			jvmConfigPath := filepath.Join(workspace, ".mvn", "jvm.config")
			mvnDir := filepath.Join(workspace, ".mvn")
			os.MkdirAll(mvnDir, 0755)

			existingConfig := ""
			if content, err := os.ReadFile(jvmConfigPath); err == nil {
				existingConfig = string(content)
			}

			newConfig := existingConfig
			if !strings.Contains(newConfig, "-Xmx") {
				newConfig += "\n-Xmx4g\n-Xms1g\n"
			}

			if err := os.WriteFile(jvmConfigPath, []byte(newConfig), 0644); err == nil {
				return true, "已增加 Maven 内存配置: -Xmx4g -Xms1g"
			}
		}
	}

	if strings.Contains(errorLower, "node") && strings.Contains(errorLower, "errno") {
		if strings.Contains(errorLower, "econnreset") || strings.Contains(errorLower, "econnrefused") {
			return false, "网络连接问题，建议检查网络或配置国内镜像源"
		}
	}

	return false, "未识别的错误类型，无法自动修复"
}

func (s *BuildService) runDockerBuild(ctx context.Context, build *model.Build, workspace, dockerImage, buildType string) error {
	var commands []string

	switch buildType {
	case "maven":
		commands = []string{"mvn clean package -DskipTests -q"}
	case "gradle":
		commands = []string{"gradle build -x test"}
	case "node", "nuxt":
		commands = []string{
			"npm install --registry=https://registry.npmmirror.com",
			"npm run build",
		}
	case "go":
		commands = []string{"go build -o app ."}
	default:
		return fmt.Errorf("不支持的 Docker 构建类型: %s", buildType)
	}

	for i, cmd := range commands {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		s.appendLog(build.ID, "执行构建", fmt.Sprintf("🐳 Docker> %s", cmd))
		BroadcastLogFunc(build.ID, "执行构建", fmt.Sprintf("🐳 $ %s", cmd))

		output, err := runDockerCommand(ctx, dockerImage, cmd, workspace)
		if len(output) > 0 {
			s.appendLog(build.ID, "执行构建", string(output))
			BroadcastLogFunc(build.ID, "执行构建", string(output))
		}

		if err != nil {
			logger.L.Errorf("[构建] Docker 命令执行失败: buildID=%d, cmd=%s, err=%v", build.ID, cmd, err)
			return fmt.Errorf("docker build command %q failed: %w", cmd, err)
		}

		if i < len(commands)-1 {
			s.appendLog(build.ID, "执行构建", fmt.Sprintf("✅ 步骤 %d/%d 完成", i+1, len(commands)))
		}
	}

	s.appendLog(build.ID, "执行构建", "✅ Docker 构建完成")
	BroadcastLogFunc(build.ID, "执行构建", "✅ Docker 构建完成")
	return nil
}

// collectArtifacts 收集构建产物到归档目录。
// 根据项目类型确定产物来源路径：前端为 dist 目录，
// 后端为编译后的 app 二进制文件，其他类型收集整个工作空间。
//
// 参数:
//   - build: 构建记录
//   - project: 关联的项目信息
//   - workspace: 本地工作空间路径
//
// 返回:
//   - error: 产物收集失败时返回错误
func (s *BuildService) collectArtifacts(build *model.Build, project *model.Project, workspace string) error {
	artifactsDir := filepath.Join(config.GlobalConfig.Storage.Artifacts, fmt.Sprintf("project-%d-build-%d", project.ID, build.ID))
	os.MkdirAll(artifactsDir, 0755)

	sourceDir := ""
	switch project.Type {
	case model.ProjectTypeFrontend:
		sourceDir = filepath.Join(workspace, "dist")
	case model.ProjectTypeBackend:
		sourceDir = filepath.Join(workspace, "app")
	default:
		if _, err := os.Stat(filepath.Join(workspace, "dist")); err == nil {
			sourceDir = filepath.Join(workspace, "dist")
		} else if _, err := os.Stat(filepath.Join(workspace, "target")); err == nil {
			sourceDir = filepath.Join(workspace, "target")
		}
	}

	if sourceDir != "" {
		if _, err := os.Stat(sourceDir); err == nil {
			var copyCmd string
			if isWindows() {
				copyCmd = fmt.Sprintf("xcopy \"%s\\*\" \"%s\\\" /E /I /Y /Q", sourceDir, artifactsDir)
			} else {
				copyCmd = fmt.Sprintf("cp -r %s/. %s/", sourceDir, artifactsDir)
			}
			output, err := runCommand(context.Background(), copyCmd, workspace)
			if err != nil {
				s.appendLog(build.ID, "收集产物", fmt.Sprintf("复制产物失败: %s, %s", string(output), err.Error()))
			} else {
				s.appendLog(build.ID, "收集产物", fmt.Sprintf("产物已保存到: %s", artifactsDir))
				logger.L.Infof("[构建] 产物收集完成: buildID=%d, artifactsDir=%s", build.ID, artifactsDir)
			}
		} else {
			logger.L.Warnf("[构建] 产物源目录不存在: buildID=%d, sourceDir=%s", build.ID, sourceDir)
		}
	}

	return nil
}

// appendLog 追加构建日志到数据库并输出到日志系统。
// 同时将日志内容通过 WebSocket 广播给前端页面。
//
// 参数:
//   - buildID: 构建ID
//   - stage: 当前阶段名称
//   - content: 日志内容
func (s *BuildService) appendLog(buildID uint, stage, content string) {
	log := model.BuildLog{
		BuildID:   buildID,
		Stage:     stage,
		Content:   content,
		Timestamp: time.Now(),
	}
	model.DB.Create(&log)
	logger.L.Infof("[Build:%d][%s] %s", buildID, stage, content)
}
