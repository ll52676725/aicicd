// Package ai 提供 AI 服务客户端封装，支持 OpenAI 兼容 API（如 DeepSeek）。
// 提供 Chat 对话、Docker 配置生成、配置解释、故障排查、部署方案生成等功能。
package ai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/cicd/cicd/internal/config"
	"github.com/cicd/cicd/internal/pkg/logger"
)

// DeepSeekClient OpenAI 兼容 API 客户端（支持 DeepSeek 等服务）。
type DeepSeekClient struct {
	apiKey      string
	baseURL     string
	model       string
	temperature float64
	client      *http.Client
}

// ChatMessage 聊天消息结构。
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatRequest 聊天请求结构。
type ChatRequest struct {
	Model       string        `json:"model"`
	Messages    []ChatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	Stream      bool          `json:"stream"`
}

// ChatResponse 聊天响应结构。
type ChatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// NewDeepSeekClient 创建新的 DeepSeek/OpenAI 兼容 API 客户端。
// 从全局配置中读取 API Key、Base URL、Model 和 Temperature。
func NewDeepSeekClient() *DeepSeekClient {
	if config.GlobalConfig == nil {
		return &DeepSeekClient{
			temperature: 0.7,
			client:      &http.Client{Timeout: 120 * time.Second},
		}
	}
	ai := config.GlobalConfig.AI.OpenAI
	model := ai.Chat.Options.Model
	if model == "" {
		model = "deepseek-chat"
	}
	temp := ai.Chat.Options.Temperature
	if temp <= 0 {
		temp = 0.7
	}
	return &DeepSeekClient{
		apiKey:      ai.APIKey,
		baseURL:     ai.BaseURL,
		model:       model,
		temperature: temp,
		client:      &http.Client{Timeout: 120 * time.Second},
	}
}

// IsEnabled 检查 AI 服务是否已启用（API Key 已配置）。
func (c *DeepSeekClient) IsEnabled() bool {
	return c.apiKey != ""
}

// Chat 发送聊天请求到 OpenAI 兼容 API。
// 参数：
//   - systemPrompt: 系统提示词，定义 AI 的角色和行为
//   - userPrompt: 用户消息
// 返回值：
//   - string: AI 的回复内容
//   - error: 请求过程中的错误
func (c *DeepSeekClient) Chat(systemPrompt, userPrompt string) (string, error) {
	if !c.IsEnabled() {
		return "", fmt.Errorf("AI API key not configured, please set ai.openai.api-key in config.yaml")
	}

	messages := []ChatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	}

	reqBody := ChatRequest{
		Model:       c.model,
		Messages:    messages,
		Temperature: c.temperature,
		Stream:      false,
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/chat/completions", strings.TrimRight(c.baseURL, "/"))
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonBody))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	logger.L.Infof("[AI] 发送请求: model=%s, temperature=%.1f", c.model, c.temperature)

	resp, err := c.client.Do(req)
	if err != nil {
		logger.L.Errorf("[AI] 请求失败: %v", err)
		return "", fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		logger.L.Errorf("[AI] API 返回错误: status=%d", resp.StatusCode)
		return "", fmt.Errorf("API error: %s", string(body))
	}

	var chatResp ChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&chatResp); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}

	if len(chatResp.Choices) == 0 {
		return "", fmt.Errorf("no response from AI")
	}

	return chatResp.Choices[0].Message.Content, nil
}

// GenerateDockerConfig 使用 AI 生成 Docker 部署配置。
func (c *DeepSeekClient) GenerateDockerConfig(projectType, projectName, techStack string) (string, error) {
	systemPrompt := `你是一个专业的Docker配置专家。请根据用户提供的项目信息，生成一个完整的Docker部署配置。
输出格式必须是纯YAML，不要包含任何其他说明文字或markdown格式。配置应包含以下字段：
- image_name: 镜像名称
- image_tag: 镜像标签
- ports: 端口映射数组
- env_vars: 环境变量对象
- volumes: 卷挂载数组
- restart_policy: 重启策略
- dockerfile: Dockerfile内容（仅当需要自定义时）

根据项目类型推荐合理的默认值：
- frontend: 使用nginx，暴露80端口
- backend: 暴露8080端口
- static: 使用nginx，暴露80端口`

	userPrompt := fmt.Sprintf(`项目名称: %s
项目类型: %s
技术栈: %s

请生成适合该项目的Docker部署配置。`, projectName, projectType, techStack)

	logger.L.Infof("[AI] 生成Docker配置: project=%s, type=%s", projectName, projectType)

	response, err := c.Chat(systemPrompt, userPrompt)
	if err != nil {
		logger.L.Errorf("[AI] 生成Docker配置失败: %v", err)
		return "", err
	}

	return response, nil
}

// ExplainDockerConfig 使用 AI 解释 Docker 部署配置。
func (c *DeepSeekClient) ExplainDockerConfig(config string) (string, error) {
	systemPrompt := `你是一个友好的技术顾问，擅长用简单易懂的语言解释技术配置。
请用中文解释这个Docker部署配置，面向非技术人员，避免使用过多专业术语。
使用简单的语言，分点说明每个配置的作用。`

	userPrompt := fmt.Sprintf("请解释以下Docker部署配置：\n%s", config)

	logger.L.Infof("[AI] 解释Docker配置")

	response, err := c.Chat(systemPrompt, userPrompt)
	if err != nil {
		logger.L.Errorf("[AI] 解释Docker配置失败: %v", err)
		return "", err
	}

	return response, nil
}

// TroubleshootDocker 使用 AI 排查 Docker 部署问题。
func (c *DeepSeekClient) TroubleshootDocker(logs string) (string, error) {
	systemPrompt := `你是一个Docker故障排除专家。请根据提供的部署日志，分析可能的问题并给出解决方案。
用中文回答，分点说明：
1. 可能的问题原因
2. 具体的解决步骤
3. 预防建议

语言要通俗易懂，让非技术人员也能理解。`

	userPrompt := fmt.Sprintf("Docker部署失败日志：\n%s", logs)

	logger.L.Infof("[AI] 排查Docker问题")

	response, err := c.Chat(systemPrompt, userPrompt)
	if err != nil {
		logger.L.Errorf("[AI] 排查Docker问题失败: %v", err)
		return "", err
	}

	return response, nil
}

// DeployPlan AI 生成的部署方案结构。
type DeployPlan struct {
	ProjectName string          `json:"project_name"`
	ProjectType string          `json:"project_type"`
	Language    string          `json:"language"`
	Framework   string          `json:"framework"`
	BuildTool   string          `json:"build_tool"`
	DeployType  string          `json:"deploy_type"`
	BuildStage  DeployPlanStage `json:"build_stage"`
	DeployStage DeployPlanStage `json:"deploy_stage"`
	Explanation string          `json:"explanation"`
	Warnings    []string        `json:"warnings"`
	Suggestions []string        `json:"suggestions"`
}

// DeployPlanStage 部署方案阶段结构。
type DeployPlanStage struct {
	Commands []string `json:"commands"`
}

// GenerateDeployPlan 使用 AI 根据代码分析结果生成部署方案。
func (c *DeepSeekClient) GenerateDeployPlan(analysisJSON string) (*DeployPlan, error) {
	systemPrompt := `你是一个资深的DevOps和构建专家，拥有10年以上的项目部署经验。

你的任务是：根据提供的仓库分析结果，生成一个可落地执行、考虑周全的部署方案。

重要原则：
1. 仔细阅读分析结果中的 potential_issues 字段，这是预检测到的构建风险，必须在方案中处理
2. 阅读 build_requirements 字段，了解项目对 JDK/Node/Python 版本的具体要求
3. 如果项目是多模块项目（multi_module=true），需要设计分模块的构建策略
4. 对于 Java 项目，特别注意 maven-compiler-plugin 版本与 JDK 版本的兼容性：
   - JDK 8-11: maven-compiler-plugin 3.5+ 即可
   - JDK 16+: 必须使用 maven-compiler-plugin 3.8+，建议 3.11.0+
   - JDK 17+ 且使用 Lombok/MapStruct: 需要添加 --add-opens 参数
5. 对于使用 Lombok、MapStruct、AspectJ 等注解处理器的 Java 项目，如果 JDK >= 16，必须在构建前设置 MAVEN_OPTS 环境变量
6. 构建命令必须是可执行的完整序列，不能省略依赖安装步骤

JSON结构（必须严格遵守，纯JSON，不要markdown）：
{
  "project_name": "项目名称（英文小写，用连字符连接）",
  "project_type": "frontend/backend/fullstack/static",
  "language": "主要编程语言",
  "framework": "使用的框架",
  "build_tool": "构建工具",
  "deploy_type": "docker/ssh/k8s",
  "build_stage": {
    "commands": [
      "如果是高版本JDK+Lombok，这里需要先设置 MAVEN_OPTS 环境变量",
      "然后是完整的构建命令序列",
      "多模块项目需要先 install 父项目，再 package 子模块"
    ]
  },
  "deploy_stage": {
    "commands": ["部署相关命令"]
  },
  "explanation": "用中文详细说明部署方案，包括：项目特点分析、为什么选择这种部署方式、关键注意事项",
  "warnings": [
    "检测到的所有风险，每条一行",
    "必须包含 potential_issues 中提到的所有问题",
    "如果没有检测到问题，也要说明构建环境要求"
  ],
  "suggestions": [
    "具体的优化建议",
    "例如：升级 maven-compiler-plugin 到 3.11.0 以支持 JDK 17",
    "或：建议使用 .mvn/jvm.config 配置 JVM 参数而不是环境变量"
  ]
}

部署方式选择原则：
- 项目已有 Dockerfile 或 docker-compose → 优先 docker
- 前端/静态网站 → docker + nginx
- 后端 Go/Java/Python → docker
- 多模块项目 → docker 或根据实际需求

特别注意 Java Maven 项目的构建命令：
- 单模块: mvn clean package -DskipTests
- 多模块: 先 mvn clean install -DskipTests，再针对指定模块 mvn package -DskipTests -pl <module> -am
- 如果 JDK >= 16 且有 Lombok/MapStruct，必须先执行:
  export MAVEN_OPTS="--add-opens jdk.compiler/com.sun.tools.javac.processing=ALL-UNNAMED --add-opens jdk.compiler/com.sun.tools.javac.util=ALL-UNNAMED --add-opens jdk.compiler/com.sun.tools.javac.tree=ALL-UNNAMED --add-opens jdk.compiler/com.sun.tools.javac.comp=ALL-UNNAMED"

请确保生成的构建命令可以直接复制执行，不要使用占位符（除非是需要用户替换的模块名，用 <和> 包裹）。`

	userPrompt := fmt.Sprintf("以下是代码仓库的分析结果，请生成完整的部署方案：\n\n%s\n\n请特别注意 potential_issues 中提到的构建问题，并在方案中给出解决方案。", analysisJSON)

	logger.L.Infof("[AI] 生成部署方案")

	response, err := c.Chat(systemPrompt, userPrompt)
	if err != nil {
		logger.L.Errorf("[AI] 生成部署方案失败: %v", err)
		return nil, err
	}

	cleanJSON := response
	if idx := strings.Index(cleanJSON, "{"); idx > 0 {
		cleanJSON = cleanJSON[idx:]
	}
	if idx := strings.LastIndex(cleanJSON, "}"); idx >= 0 && idx < len(cleanJSON)-1 {
		cleanJSON = cleanJSON[:idx+1]
	}

	var plan DeployPlan
	if err := json.Unmarshal([]byte(cleanJSON), &plan); err != nil {
		logger.L.Warnf("[AI] 解析部署方案JSON失败，返回原始文本: %v", err)
		return &DeployPlan{
			ProjectName: "unknown",
			ProjectType: "static",
			DeployType:  "docker",
			Explanation: response,
		}, nil
	}

	return &plan, nil
}
