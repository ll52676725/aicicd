package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/cicd/cicd/internal/config"
	"github.com/cicd/cicd/internal/middleware"
	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/ai"
	"github.com/cicd/cicd/internal/pkg/analyzer"
	"github.com/cicd/cicd/internal/pkg/docker"
	"github.com/cicd/cicd/internal/pkg/logger"
	"github.com/cicd/cicd/internal/pkg/response"
	"github.com/cicd/cicd/internal/service"
	"github.com/cicd/cicd/internal/service/deploy"
	"github.com/gin-gonic/gin"
)

type DeployHelperHandler struct{}

func NewDeployHelperHandler() *DeployHelperHandler {
	return &DeployHelperHandler{}
}

type GenerateConfigRequest struct {
	ProjectName string `json:"project_name"`
	ProjectType string `json:"project_type"`
	Port        string `json:"port"`
	TemplateID  string `json:"template_id"`
	TechStack   string `json:"tech_stack"`
	UseAI       bool   `json:"use_ai"`
}

type ExplainConfigRequest struct {
	Config string `json:"config" binding:"required"`
}

type TroubleshootRequest struct {
	Logs string `json:"logs" binding:"required"`
}

func (h *DeployHelperHandler) GetTemplates(c *gin.Context) {
	projectType := c.Query("type")

	var templates []deploy.DeployTemplate
	if projectType != "" {
		templates = deploy.GetDockerTemplatesByType(projectType)
	} else {
		templates = deploy.GetDockerTemplates()
	}

	logger.L.Infof("[API][部署助手] 获取模板列表: type=%s, count=%d", projectType, len(templates))
	response.OK(c, templates)
}

func (h *DeployHelperHandler) GetTemplate(c *gin.Context) {
	id := c.Param("id")

	template := deploy.GetDockerTemplateByID(id)
	if template == nil {
		logger.L.Warnf("[API][部署助手] 模板不存在: id=%s", id)
		response.Fail(c, http.StatusNotFound, "模板不存在")
		return
	}

	logger.L.Infof("[API][部署助手] 获取模板详情: id=%s", id)
	response.OK(c, template)
}

func (h *DeployHelperHandler) GetRecommendedTemplate(c *gin.Context) {
	projectType := c.Query("type")
	if projectType == "" {
		projectType = "static"
	}

	template := deploy.GetRecommendedTemplate(projectType)
	logger.L.Infof("[API][部署助手] 获取推荐模板: type=%s", projectType)
	response.OK(c, template)
}

func (h *DeployHelperHandler) GenerateConfig(c *gin.Context) {
	var req GenerateConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][部署助手] 生成配置参数错误: %v", err)
		response.Fail(c, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}

	logger.L.Infof("[API][部署助手] 生成配置: project=%s, type=%s, useAI=%v",
		req.ProjectName, req.ProjectType, req.UseAI)

	var configYAML string

	if req.UseAI {
		aiClient := ai.NewDeepSeekClient()
		if aiClient.IsEnabled() {
			var err error
			configYAML, err = aiClient.GenerateDockerConfig(
				req.ProjectType,
				req.ProjectName,
				req.TechStack,
			)
			if err != nil {
				logger.L.Warnf("[API][部署助手] AI生成失败，使用模板: %v", err)
				configYAML = deploy.GenerateSimpleConfig(deploy.SimpleDeployConfig{
					ProjectName: req.ProjectName,
					ProjectType: req.ProjectType,
					Port:        req.Port,
					TemplateID:  req.TemplateID,
				})
			}
		} else {
			configYAML = deploy.GenerateSimpleConfig(deploy.SimpleDeployConfig{
				ProjectName: req.ProjectName,
				ProjectType: req.ProjectType,
				Port:        req.Port,
				TemplateID:  req.TemplateID,
			})
		}
	} else {
		configYAML = deploy.GenerateSimpleConfig(deploy.SimpleDeployConfig{
			ProjectName: req.ProjectName,
			ProjectType: req.ProjectType,
			Port:        req.Port,
			TemplateID:  req.TemplateID,
		})
	}

	response.OK(c, gin.H{
		"config": configYAML,
		"source": map[bool]string{true: "ai", false: "template"}[req.UseAI],
	})
}

func (h *DeployHelperHandler) ExplainConfig(c *gin.Context) {
	var req ExplainConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][部署助手] 解释配置参数错误: %v", err)
		response.Fail(c, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}

	aiClient := ai.NewDeepSeekClient()
	if !aiClient.IsEnabled() {
		response.OK(c, gin.H{
			"explanation": "💡 AI 助手未配置，请在 config.yaml 中配置 DeepSeek API Key 以启用智能解释功能。\n\n当前配置已生成，您可以直接使用或手动调整参数。",
		})
		return
	}

	explanation, err := aiClient.ExplainDockerConfig(req.Config)
	if err != nil {
		logger.L.Errorf("[API][部署助手] 解释配置失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "解释配置失败")
		return
	}

	logger.L.Infof("[API][部署助手] 配置解释完成")
	response.OK(c, gin.H{
		"explanation": explanation,
	})
}

func (h *DeployHelperHandler) Troubleshoot(c *gin.Context) {
	var req TroubleshootRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][部署助手] 排查问题参数错误: %v", err)
		response.Fail(c, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}

	aiClient := ai.NewDeepSeekClient()
	if !aiClient.IsEnabled() {
		response.OK(c, gin.H{
			"suggestion": "💡 AI 助手未配置，请在 config.yaml 中配置 DeepSeek API Key 以启用智能排障功能。\n\n建议您：\n1. 检查端口是否被占用\n2. 确认Docker服务是否正常运行\n3. 查看详细日志找出具体错误",
		})
		return
	}

	suggestion, err := aiClient.TroubleshootDocker(req.Logs)
	if err != nil {
		logger.L.Errorf("[API][部署助手] 排障失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "排障失败")
		return
	}

	logger.L.Infof("[API][部署助手] 排障建议生成完成")
	response.OK(c, gin.H{
		"suggestion": suggestion,
	})
}

func (h *DeployHelperHandler) GetAIStatus(c *gin.Context) {
	aiClient := ai.NewDeepSeekClient()
	enabled := aiClient.IsEnabled()

	logger.L.Infof("[API][部署助手] AI状态检查: enabled=%v", enabled)
	response.OK(c, gin.H{
		"enabled": enabled,
	})
}

type AnalyzeRepoRequest struct {
	GitURL      string `json:"git_url" binding:"required"`
	GitBranch   string `json:"git_branch"`
	GitAuthType string `json:"git_auth_type"`
	GitUsername string `json:"git_username"`
	GitPassword string `json:"git_password"`
	GitKeyPath  string `json:"git_key_path"`
}

func (h *DeployHelperHandler) AnalyzeRepo(c *gin.Context) {
	var req AnalyzeRepoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][智能部署] 分析仓库参数错误: %v", err)
		response.Fail(c, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}

	repoURL := req.GitURL
	if req.GitAuthType == "password" && req.GitUsername != "" && req.GitPassword != "" {
		repoURL = fmt.Sprintf("https://%s:%s@%s", req.GitUsername, req.GitPassword, req.GitURL)
	}

	workspace := "data/workspace"
	if config.GlobalConfig != nil {
		workspace = config.GlobalConfig.Storage.Workspace
	}

	a := analyzer.NewAnalyzer(workspace)
	analysis, err := a.Analyze(repoURL, req.GitBranch, 1)
	if err != nil {
		logger.L.Errorf("[API][智能部署] 分析仓库失败: %s, err=%v", req.GitURL, err)
		response.Fail(c, http.StatusInternalServerError, "分析仓库失败: "+err.Error())
		return
	}

	analysis.RepoURL = req.GitURL

	logger.L.Infof("[API][智能部署] 仓库分析完成: repo=%s, type=%s, lang=%s", req.GitURL, analysis.ProjectType, analysis.Language)
	response.OK(c, analysis)
}

type GenerateDeployPlanRequest struct {
	Analysis     json.RawMessage `json:"analysis" binding:"required"`
	Description  string          `json:"description"`
}

func (h *DeployHelperHandler) GenerateDeployPlan(c *gin.Context) {
	var req GenerateDeployPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][智能部署] 生成方案参数错误: %v", err)
		response.Fail(c, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}

	aiClient := ai.NewDeepSeekClient()
	if !aiClient.IsEnabled() {
		logger.L.Warnf("[API][智能部署] AI未配置，使用规则引擎生成方案")
		plan := h.generateRuleBasedPlan(req.Analysis, req.Description)
		response.OK(c, gin.H{
			"plan":   plan,
			"source": "rule",
		})
		return
	}

	analysisJSON := string(req.Analysis)
	if req.Description != "" {
		analysisJSON = fmt.Sprintf("%s\n\n用户补充说明: %s", analysisJSON, req.Description)
	}

	plan, err := aiClient.GenerateDeployPlan(analysisJSON)
	if err != nil {
		logger.L.Errorf("[API][智能部署] AI生成方案失败: %v", err)
		rulePlan := h.generateRuleBasedPlan(req.Analysis, req.Description)
		response.OK(c, gin.H{
			"plan":   rulePlan,
			"source": "rule_fallback",
		})
		return
	}

	var rawAnalysis analyzer.RepoAnalysis
	if err := json.Unmarshal(req.Analysis, &rawAnalysis); err == nil {
		if plan.ProjectName == "" || plan.ProjectName == "unknown" {
			plan.ProjectName = rawAnalysis.ProjectType
		}
		if plan.ProjectType == "" {
			plan.ProjectType = rawAnalysis.ProjectType
		}
		if plan.Language == "" {
			plan.Language = rawAnalysis.Language
		}
		if plan.Framework == "" {
			plan.Framework = rawAnalysis.Framework
		}
		if plan.BuildTool == "" {
			plan.BuildTool = rawAnalysis.BuildTool
		}
		if plan.DeployType == "" {
			plan.DeployType = "docker"
		}
		if len(plan.BuildStage.Commands) == 0 {
			plan.BuildStage.Commands = rawAnalysis.BuildCommands
		}
	}

	logger.L.Infof("[API][智能部署] 方案生成完成: name=%s, type=%s, deploy=%s", plan.ProjectName, plan.ProjectType, plan.DeployType)
	response.OK(c, gin.H{
		"plan":   plan,
		"source": "ai",
	})
}

func (h *DeployHelperHandler) generateRuleBasedPlan(analysisJSON json.RawMessage, description string) *ai.DeployPlan {
	var a analyzer.RepoAnalysis
	if err := json.Unmarshal(analysisJSON, &a); err != nil {
		return &ai.DeployPlan{
			ProjectName: "unknown",
			ProjectType: "static",
			DeployType:  "docker",
			BuildStage:  ai.DeployPlanStage{Commands: []string{}},
			DeployStage: ai.DeployPlanStage{Commands: []string{}},
			Explanation: "无法解析仓库分析结果，请手动配置部署",
		}
	}

	plan := &ai.DeployPlan{
		ProjectName: a.ProjectType,
		ProjectType: a.ProjectType,
		Language:    a.Language,
		Framework:   a.Framework,
		BuildTool:   a.BuildTool,
		DeployType:  "docker",
		BuildStage:  ai.DeployPlanStage{Commands: a.BuildCommands},
		DeployStage: ai.DeployPlanStage{Commands: []string{}},
		Explanation: a.Summary,
	}

	if a.BuildRequirements != nil && a.BuildRequirements.JDKVersion != "" {
		plan.Explanation += fmt.Sprintf("\n\n📋 构建环境要求：\n- JDK 版本: %s", a.BuildRequirements.JDKVersion)
		if a.BuildRequirements.MavenVersion != "" {
			plan.Explanation += fmt.Sprintf("\n- Maven 插件版本: %s", a.BuildRequirements.MavenVersion)
		}
	}
	if a.BuildRequirements != nil && a.BuildRequirements.NodeVersion != "" {
		plan.Explanation += fmt.Sprintf("\n- Node.js 版本: %s", a.BuildRequirements.NodeVersion)
	}
	if a.BuildRequirements != nil && a.BuildRequirements.GoVersion != "" {
		plan.Explanation += fmt.Sprintf("\n- Go 版本: %s", a.BuildRequirements.GoVersion)
	}

	if a.DockerCompose {
		plan.DeployType = "docker"
		plan.Warnings = append(plan.Warnings, "项目已包含 docker-compose 配置，可直接使用")
	}
	if a.Dockerfile {
		plan.DeployType = "docker"
		plan.Warnings = append(plan.Warnings, "项目已包含 Dockerfile，建议优先使用")
	}

	if len(a.PotentialIssues) > 0 {
		plan.Warnings = append(plan.Warnings, a.PotentialIssues...)
	}

	if a.BuildRequirements != nil && len(a.BuildRequirements.SpecialFlags) > 0 {
		plan.Suggestions = append(plan.Suggestions,
			"已自动在构建命令中添加必要的 JVM 参数以解决兼容性问题",
			"建议在项目根目录创建 .mvn/jvm.config 文件来持久化这些参数")
	}

	if a.Language == "java" {
		if a.JavaVersion != "" && compareVersions(a.JavaVersion, "17") >= 0 {
			plan.Suggestions = append(plan.Suggestions,
				fmt.Sprintf("项目使用 JDK %s，建议使用 eclipse-temurin:%s-jre 作为基础镜像", a.JavaVersion, a.JavaVersion))
		} else if a.JavaVersion != "" {
			plan.Suggestions = append(plan.Suggestions,
				fmt.Sprintf("建议使用 eclipse-temurin:%s-jre 作为基础镜像", a.JavaVersion))
		}
		if a.BuildRequirements != nil && a.BuildRequirements.MavenVersion != "" {
			if compareVersions(a.BuildRequirements.MavenVersion, "3.8") < 0 {
				plan.Suggestions = append(plan.Suggestions,
					fmt.Sprintf("建议升级 maven-compiler-plugin 从 %s 到 3.11.0 以获得更好的 JDK 兼容性",
						a.BuildRequirements.MavenVersion))
			}
		}
	}

	if a.MultiModule {
		plan.Warnings = append(plan.Warnings,
			"这是一个多模块 Maven 项目",
			"构建命令中 <module-name> 为占位符，请替换为实际要部署的模块名称")
	}

	if a.ProjectType == "frontend" || a.ProjectType == "static" {
		plan.DeployType = "docker"
		plan.DeployStage.Commands = []string{"使用 Nginx 托管静态文件"}
		plan.Suggestions = append(plan.Suggestions, "建议使用 Nginx 镜像托管前端静态文件")
	}

	if len(a.SubProjects) > 0 {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("检测到 %d 个子项目，可能需要分别部署", len(a.SubProjects)))
	}

	if description != "" {
		plan.Explanation = fmt.Sprintf("%s\n\n📝 用户说明：%s", plan.Explanation, description)
	}

	return plan
}

type ApplyDeployPlanRequest struct {
	Plan         json.RawMessage     `json:"plan" binding:"required"`
	Analysis     json.RawMessage     `json:"analysis" binding:"required"`
	GitURL       string              `json:"git_url" binding:"required"`
	GitBranch    string              `json:"git_branch"`
	GitAuthType  string              `json:"git_auth_type"`
	GitUsername  string              `json:"git_username"`
	GitPassword  string              `json:"git_password"`
	GitKeyPath   string              `json:"git_key_path"`
	EnvConfig    *BuildEnvConfig     `json:"env_config"`
}

type BuildEnvConfig struct {
	JDKVersion   string `json:"jdk_version"`
	NodeVersion  string `json:"node_version"`
	GoVersion    string `json:"go_version"`
	AddJvmOpts   bool   `json:"add_jvm_opts"`
}

func (h *DeployHelperHandler) ApplyDeployPlan(c *gin.Context) {
	var req ApplyDeployPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][智能部署] 应用方案参数错误: %v", err)
		response.Fail(c, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}

	var plan ai.DeployPlan
	if err := json.Unmarshal(req.Plan, &plan); err != nil {
		logger.L.Errorf("[API][智能部署] 解析方案失败: %v", err)
		response.Fail(c, http.StatusBadRequest, "方案数据格式错误")
		return
	}

	var analysis analyzer.RepoAnalysis
	if err := json.Unmarshal(req.Analysis, &analysis); err != nil {
		logger.L.Errorf("[API][智能部署] 解析分析结果失败: %v", err)
		response.Fail(c, http.StatusBadRequest, "分析结果格式错误")
		return
	}

	branch := req.GitBranch
	if branch == "" {
		branch = "main"
	}
	authType := req.GitAuthType
	if authType == "" {
		authType = "none"
	}

	projectName := h.generateUniqueProjectName(plan.ProjectName)

	description := fmt.Sprintf("由智能部署创建 - %s", plan.Explanation)
	if len(description) > 512 {
		description = description[:509] + "..."
	}

	envVarsJSON := "{}"
	if req.EnvConfig != nil {
		envConfig := map[string]interface{}{}
		if req.EnvConfig.JDKVersion != "" {
			envConfig["JDK_VERSION"] = req.EnvConfig.JDKVersion
		}
		if req.EnvConfig.NodeVersion != "" {
			envConfig["NODE_VERSION"] = req.EnvConfig.NodeVersion
		}
		if req.EnvConfig.GoVersion != "" {
			envConfig["GO_VERSION"] = req.EnvConfig.GoVersion
		}
		envConfig["ADD_JVM_OPTS"] = req.EnvConfig.AddJvmOpts
		if data, err := json.Marshal(envConfig); err == nil {
			envVarsJSON = string(data)
		}
	}

	project := model.Project{
		Name:        projectName,
		Description: description,
		Type:        plan.ProjectType,
		GitURL:      req.GitURL,
		GitBranch:   branch,
		GitAuthType: authType,
		GitUsername: req.GitUsername,
		GitPassword: req.GitPassword,
		GitKeyPath:  req.GitKeyPath,
		DeployType:  plan.DeployType,
		EnvVars:     envVarsJSON,
		UserID:      middleware.GetUserID(c),
		Status:      1,
	}

	if err := model.DB.Create(&project).Error; err != nil {
		logger.L.Errorf("[API][智能部署] 创建项目失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "创建项目失败: "+err.Error())
		return
	}

	pipelineStages := []model.StageConfig{
		{
			Name:     "代码拉取",
			Type:     model.StageTypeGit,
			Commands: []string{},
		},
	}

	if len(plan.BuildStage.Commands) > 0 {
		pipelineStages = append(pipelineStages, model.StageConfig{
			Name:     "构建",
			Type:     model.StageTypeScript,
			Commands: plan.BuildStage.Commands,
		})
	}

	pipelineConfig := model.PipelineConfig{
		Name:   fmt.Sprintf("%s-部署流水线", plan.ProjectName),
		Stages: pipelineStages,
	}
	pipelineYAML, _ := pipelineConfig.ToYAML()

	pipeline := model.Pipeline{
		Name:        fmt.Sprintf("%s-部署流水线", plan.ProjectName),
		Description: "由智能部署自动创建",
		ProjectID:   project.ID,
		Config:      pipelineYAML,
		TriggerType: model.TriggerManual,
		Status:      1,
		UserID:      middleware.GetUserID(c),
	}
	if err := model.DB.Create(&pipeline).Error; err != nil {
		logger.L.Warnf("[API][智能部署] 创建流水线失败（继续）: %v", err)
	}

	deployConfig := h.generateDeployConfigFromPlan(&plan)

	buildSvc := service.NewBuildService()
	build, err := buildSvc.Trigger(service.TriggerParams{
		ProjectID:   project.ID,
		PipelineID:  pipeline.ID,
		Branch:      branch,
		TriggerType: "smart_deploy",
		UserID:      middleware.GetUserID(c),
	})
	if err != nil {
		logger.L.Errorf("[API][智能部署] 触发构建失败: %v", err)
		response.OK(c, gin.H{
			"project":       project,
			"pipeline":      pipeline,
			"build":         nil,
			"deploy_config": deployConfig,
			"message":       "项目已创建，但构建触发失败，请手动触发",
		})
		return
	}

	logger.L.Infof("[API][智能部署] 方案应用成功: project=%d, build=%d", project.ID, build.ID)
	response.OK(c, gin.H{
		"project":       project,
		"pipeline":      pipeline,
		"build":         build,
		"deploy_config": deployConfig,
		"message":       "部署方案已应用，构建已触发",
	})
}

func (h *DeployHelperHandler) generateDeployConfigFromPlan(plan *ai.DeployPlan) string {
	switch plan.DeployType {
	case "docker":
		port := "8080"
		if plan.ProjectType == "frontend" || plan.ProjectType == "static" {
			port = "80"
		}

		type dockerConfig struct {
			ImageName     string            `json:"image_name"`
			ImageTag      string            `json:"image_tag"`
			Ports         []string          `json:"ports"`
			EnvVars       map[string]string `json:"env_vars"`
			RestartPolicy string            `json:"restart_policy"`
		}

		cfg := dockerConfig{
			ImageName:     plan.ProjectName,
			ImageTag:      "latest",
			Ports:         []string{fmt.Sprintf("%s:%s", port, port)},
			EnvVars:       map[string]string{},
			RestartPolicy: "unless-stopped",
		}
		data, _ := json.Marshal(cfg)
		return string(data)

	case "ssh":
		type sshConfig struct {
			Hosts    []string `json:"hosts"`
			Source   string   `json:"source"`
			Target   string   `json:"target"`
			Parallel bool     `json:"parallel"`
		}
		cfg := sshConfig{
			Hosts:    []string{},
			Source:   "dist",
			Target:   "/var/www/html",
			Parallel: true,
		}
		data, _ := json.Marshal(cfg)
		return string(data)

	default:
		return "{}"
	}
}

func compareVersions(v1, v2 string) int {
	v1Parts := strings.Split(strings.TrimSpace(v1), ".")
	v2Parts := strings.Split(strings.TrimSpace(v2), ".")

	if strings.HasPrefix(v1, "1.") {
		v1Parts = v1Parts[1:]
	}
	if strings.HasPrefix(v2, "1.") {
		v2Parts = v2Parts[1:]
	}

	maxLen := len(v1Parts)
	if len(v2Parts) > maxLen {
		maxLen = len(v2Parts)
	}

	for i := 0; i < maxLen; i++ {
		num1 := 0
		num2 := 0
		if i < len(v1Parts) {
			fmt.Sscanf(v1Parts[i], "%d", &num1)
		}
		if i < len(v2Parts) {
			fmt.Sscanf(v2Parts[i], "%d", &num2)
		}
		if num1 > num2 {
			return 1
		}
		if num1 < num2 {
			return -1
		}
	}
	return 0
}

type AnalyzeBuildErrorRequest struct {
	Logs     string          `json:"logs" binding:"required"`
	Analysis json.RawMessage `json:"analysis"`
}

func (h *DeployHelperHandler) AnalyzeBuildError(c *gin.Context) {
	var req AnalyzeBuildErrorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][智能部署] 分析构建错误参数错误: %v", err)
		response.Fail(c, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}

	analysis := ruleBasedBuildErrorAnalysis(req.Logs)

	aiClient := ai.NewDeepSeekClient()
	if !aiClient.IsEnabled() {
		response.OK(c, gin.H{
			"analysis": analysis,
			"source":   "rule",
		})
		return
	}

	var contextInfo string
	if len(req.Analysis) > 0 {
		var a analyzer.RepoAnalysis
		if err := json.Unmarshal(req.Analysis, &a); err == nil {
			contextInfo = fmt.Sprintf("\n\n项目背景信息：\n- 语言: %s\n- 框架: %s\n- 构建工具: %s", a.Language, a.Framework, a.BuildTool)
			if a.JavaVersion != "" {
				contextInfo += fmt.Sprintf("\n- JDK 版本: %s", a.JavaVersion)
			}
			if len(a.PotentialIssues) > 0 {
				contextInfo += fmt.Sprintf("\n- 已知潜在问题: %v", a.PotentialIssues)
			}
		}
	}

	aiAnalysis, err := aiClient.TroubleshootDocker(req.Logs + contextInfo)
	if err != nil {
		logger.L.Warnf("[API][智能部署] AI 分析构建错误失败，使用规则引擎结果: %v", err)
		response.OK(c, gin.H{
			"analysis": analysis,
			"source":   "rule_fallback",
		})
		return
	}

	mergedAnalysis := fmt.Sprintf("%s\n\n🤖 AI 分析结果：\n\n%s", analysis, aiAnalysis)

	response.OK(c, gin.H{
		"analysis": mergedAnalysis,
		"source":   "ai",
	})
}

func ruleBasedBuildErrorAnalysis(logs string) string {
	var analysis []string
	var solutions []string

	logsLower := strings.ToLower(logs)

	if strings.Contains(logs, "does not \"opens com.sun.tools.javac.processing\"") ||
		strings.Contains(logs, "Unable to make field private com.sun.tools.javac.processing") {
		analysis = append(analysis, "❌ 问题：JDK 16+ 模块系统与注解处理器（Lombok/MapStruct）的兼容性问题")
		solutions = append(solutions,
			"方案 1：在构建前设置 MAVEN_OPTS 环境变量：\nexport MAVEN_OPTS=\"--add-opens jdk.compiler/com.sun.tools.javac.processing=ALL-UNNAMED --add-opens jdk.compiler/com.sun.tools.javac.util=ALL-UNNAMED --add-opens jdk.compiler/com.sun.tools.javac.tree=ALL-UNNAMED --add-opens jdk.compiler/com.sun.tools.javac.comp=ALL-UNNAMED\"",
			"方案 2：创建 .mvn/jvm.config 文件，内容如下：\n--add-opens jdk.compiler/com.sun.tools.javac.processing=ALL-UNNAMED\n--add-opens jdk.compiler/com.sun.tools.javac.util=ALL-UNNAMED\n--add-opens jdk.compiler/com.sun.tools.javac.tree=ALL-UNNAMED\n--add-opens jdk.compiler/com.sun.tools.javac.comp=ALL-UNNAMED",
			"方案 3：升级 maven-compiler-plugin 到 3.11.0 或更高版本",
			"方案 4：降级 JDK 到 11 或 8（如果项目允许）")
	}

	if strings.Contains(logsLower, "maven-compiler-plugin") && strings.Contains(logsLower, "fatal error compiling") {
		analysis = append(analysis, "❌ 问题：Maven 编译器插件版本与 JDK 版本不兼容")
		solutions = append(solutions,
			"在 pom.xml 中升级 maven-compiler-plugin 版本：\n<plugin>\n  <groupId>org.apache.maven.plugins</groupId>\n  <artifactId>maven-compiler-plugin</artifactId>\n  <version>3.11.0</version>\n  <configuration>\n    <source>17</source>\n    <target>17</target>\n  </configuration>\n</plugin>")
	}

	if strings.Contains(logsLower, "lombok") && strings.Contains(logsLower, "error") {
		analysis = append(analysis, "❌ 问题：Lombok 与当前 JDK 版本不兼容")
		solutions = append(solutions,
			"升级 Lombok 到最新版本（至少 1.18.30+）",
			"在 pom.xml 中检查 Lombok 版本：\n<dependency>\n  <groupId>org.projectlombok</groupId>\n  <artifactId>lombok</artifactId>\n  <version>1.18.30</version>\n  <scope>provided</scope>\n</dependency>")
	}

	if strings.Contains(logsLower, "cannot find symbol") {
		analysis = append(analysis, "❌ 问题：代码编译失败，找不到符号")
		solutions = append(solutions,
			"检查是否缺少依赖包",
			"检查 Lombok/MapStruct 等注解处理器是否正确配置",
			"运行 mvn clean install -U 强制更新依赖")
	}

	if strings.Contains(logsLower, "out of memory") || strings.Contains(logsLower, "OutOfMemoryError") {
		analysis = append(analysis, "❌ 问题：构建时内存不足")
		solutions = append(solutions,
			"增加 Maven 内存：export MAVEN_OPTS=\"-Xmx4g -Xms1g\"",
			"或修改 .mvn/jvm.config 添加：-Xmx4g -Xms1g")
	}

	if strings.Contains(logsLower, "connection refused") || strings.Contains(logsLower, "unable to download") {
		analysis = append(analysis, "❌ 问题：网络连接失败，无法下载依赖")
		solutions = append(solutions,
			"检查网络连接是否正常",
			"配置 Maven 镜像源（如阿里云镜像）",
			"检查是否需要配置代理")
	}

	if strings.Contains(logsLower, "node_modules") && strings.Contains(logsLower, "error") {
		analysis = append(analysis, "❌ 问题：Node.js 依赖安装失败")
		solutions = append(solutions,
			"删除 node_modules 和 lock 文件后重试：\nrm -rf node_modules package-lock.json\nnpm install",
			"检查 Node.js 版本是否符合项目要求（查看 package.json 中的 engines 字段）",
			"配置 npm 镜像源：npm config set registry https://registry.npmmirror.com")
	}

	if len(analysis) == 0 {
		analysis = append(analysis, "❓ 未能自动识别具体错误类型")
		solutions = append(solutions,
			"请提供完整的构建日志以便更准确的分析",
			"检查构建环境的 JDK/Node/Python 版本是否符合项目要求",
			"手动运行构建命令查看详细错误信息")
	}

	result := "🔍 构建错误分析报告\n\n" + strings.Join(analysis, "\n") + "\n\n" +
		"🛠️  修复方案：\n\n" + strings.Join(solutions, "\n\n") +
		"\n\n---\n以上是基于常见错误模式的分析。如果问题仍未解决，建议提交完整日志给 AI 进行深度分析。"

	return result
}

func (h *DeployHelperHandler) GetDockerEnvironment(c *gin.Context) {
	info := docker.GetDockerInfo()
	response.OK(c, info)
}

type PullImageRequest struct {
	Image string `json:"image" binding:"required"`
}

func (h *DeployHelperHandler) PullDockerImage(c *gin.Context) {
	var req PullImageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}

	logger.L.Infof("[API][Docker] 拉取镜像: %s", req.Image)

	if err := docker.PullImage(req.Image); err != nil {
		response.Fail(c, http.StatusInternalServerError, "拉取镜像失败: "+err.Error())
		return
	}

	docker.InvalidateCache()
	response.OK(c, gin.H{
		"image":   req.Image,
		"message": fmt.Sprintf("镜像 %s 拉取成功", req.Image),
	})
}

func (h *DeployHelperHandler) GetDockerRecommendations(c *gin.Context) {
	profile := &docker.BuildEnvProfile{
		Language:     c.Query("language"),
		RequiredJDK:  c.Query("jdk"),
		RequiredNode: c.Query("node"),
		RequiredGo:   c.Query("go"),
		Framework:    c.Query("framework"),
		BuildTool:    c.Query("build_tool"),
	}

	if profile.Language == "" {
		response.Fail(c, http.StatusBadRequest, "请提供 language 参数")
		return
	}

	recommendations := docker.RecommendImages(profile)
	response.OK(c, gin.H{
		"profile":         profile,
		"recommendations": recommendations,
		"docker_available": docker.IsDockerAvailable(),
	})
}

var deployHelperHandler = NewDeployHelperHandler()

func (h *DeployHelperHandler) generateUniqueProjectName(baseName string) string {
	var count int64
	name := baseName

	for {
		model.DB.Model(&model.Project{}).Where("name = ?", name).Count(&count)
		if count == 0 {
			return name
		}

		suffix := 2
		for {
			name = baseName + "-" + strconv.Itoa(suffix)
			model.DB.Model(&model.Project{}).Where("name = ?", name).Count(&count)
			if count == 0 {
				return name
			}
			suffix++
			if suffix > 100 {
				return baseName + "-" + strconv.Itoa(int(time.Now().Unix()))
			}
		}
	}
}
