// Package config 提供应用程序配置管理功能。
// 负责从 YAML 配置文件加载配置、设置默认值、确保必要目录存在，
// 并通过全局变量 GlobalConfig 提供配置访问。
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/viper"
)

// Config 应用程序主配置结构体，包含所有子配置项。
type Config struct {
	Server       ServerConfig       `mapstructure:"server"`       // 服务器配置
	Database     DatabaseConfig     `mapstructure:"database"`     // 数据库配置
	Security     SecurityConfig     `mapstructure:"security"`     // 安全配置
	Storage      StorageConfig      `mapstructure:"storage"`      // 存储配置
	Logger       LoggerConfig       `mapstructure:"logger"`       // 日志配置
	AI           AIConfig           `mapstructure:"ai"`           // AI 服务配置
	Integrations IntegrationsConfig `mapstructure:"integrations"` // 第三方集成配置
}

// AIConfig AI 服务配置，支持 OpenAI 兼容 API（如 DeepSeek）。
type AIConfig struct {
	OpenAI OpenAIConfig `mapstructure:"openai"` // OpenAI 兼容 API 配置
}

// OpenAIConfig OpenAI 兼容 API 配置（支持 DeepSeek 等兼容接口）。
type OpenAIConfig struct {
	APIKey  string          `mapstructure:"api-key"`  // API 密钥
	BaseURL string          `mapstructure:"base-url"` // API 基础地址
	Chat    OpenAIChatConfig `mapstructure:"chat"`    // 聊天模型配置
}

// OpenAIChatConfig OpenAI 聊天模型配置。
type OpenAIChatConfig struct {
	Options OpenAIChatOptions `mapstructure:"options"` // 模型参数选项
}

// OpenAIChatOptions OpenAI 聊天模型参数选项。
type OpenAIChatOptions struct {
	Model       string  `mapstructure:"model"`       // 模型名称，如 deepseek-chat、deepseek-v4-flash
	Temperature float64 `mapstructure:"temperature"` // 生成温度，0-2，越高越随机
}

// ServerConfig 服务器运行配置。
type ServerConfig struct {
	Host string `mapstructure:"host"` // 服务器监听地址，默认 "0.0.0.0"
	Port int    `mapstructure:"port"` // 服务器监听端口，默认 8080
	Mode string `mapstructure:"mode"` // 运行模式：debug/release，默认 "release"
}

// DatabaseConfig 数据库连接配置。
type DatabaseConfig struct {
	Driver string `mapstructure:"driver"` // 数据库驱动：sqlite/mysql，默认 "sqlite"
	DSN    string `mapstructure:"dsn"`    // 数据源名称，默认 "data/cicd.db"
}

// SecurityConfig 安全相关配置。
type SecurityConfig struct {
	JWTSecret string `mapstructure:"jwt_secret"` // JWT 签名密钥，生产环境必须修改
	TokenTTL  int    `mapstructure:"token_ttl"`  // Token 过期时间（秒），默认 86400（24小时）
}

// StorageConfig 文件存储路径配置。
type StorageConfig struct {
	Workspace string `mapstructure:"workspace"` // 工作区目录，用于存放构建时的源代码
	Artifacts string `mapstructure:"artifacts"` // 构建产物目录
	Logs      string `mapstructure:"logs"`      // 日志文件目录
}

// LoggerConfig 日志系统配置。
type LoggerConfig struct {
	Level  string `mapstructure:"level"`  // 日志级别：debug/info/warn/error，默认 "info"
	Format string `mapstructure:"format"` // 日志格式：json/text，默认 "json"
}

// IntegrationsConfig 第三方服务集成配置。
type IntegrationsConfig struct {
	Docker     DockerIntegration     `mapstructure:"docker"`     // Docker 集成配置
	Kubernetes KubernetesIntegration `mapstructure:"kubernetes"` // Kubernetes 集成配置
	SSH        SSHIntegration        `mapstructure:"ssh"`        // SSH 连接配置
}

// DockerIntegration Docker 守护进程连接配置。
type DockerIntegration struct {
	Host string `mapstructure:"host"` // Docker 守护进程地址，默认 "unix:///var/run/docker.sock"
}

// KubernetesIntegration Kubernetes 集群连接配置。
type KubernetesIntegration struct {
	Kubeconfig string `mapstructure:"kubeconfig"` // kubeconfig 文件路径，默认为空使用系统默认配置
}

// SSHIntegration SSH 连接默认配置。
type SSHIntegration struct {
	DefaultTimeout string `mapstructure:"default_timeout"` // 默认连接超时时间，默认 "30s"
	DefaultPort    int    `mapstructure:"default_port"`    // 默认 SSH 端口，默认 22
}

// GetTimeout 将默认超时时间字符串解析为 time.Duration。
// 如果解析失败，返回 30 秒作为默认值。
// 返回值：解析后的超时时间 duration。
func (s *SSHIntegration) GetTimeout() time.Duration {
	// 尝试解析用户配置的超时时间
	d, err := time.ParseDuration(s.DefaultTimeout)
	if err != nil {
		// 解析失败时使用 30 秒作为安全默认值
		return 30 * time.Second
	}
	return d
}

// GlobalConfig 全局配置实例，加载后可在应用各处访问。
var GlobalConfig *Config

// Load 从指定路径加载 YAML 配置文件。
// 该方法会先设置所有配置项的默认值，然后读取配置文件覆盖默认值，
// 最后确保必要的存储目录存在。
// 参数：
//   - configPath: 配置文件路径
// 返回值：
//   - *Config: 加载后的配置对象
//   - error: 加载过程中发生的错误
func Load(configPath string) (*Config, error) {
	// 创建新的 viper 实例，避免与其他配置冲突
	v := viper.New()

	// 设置配置文件信息
	v.SetConfigFile(configPath)
	v.SetConfigType("yaml")

	// 设置各配置项的默认值
	v.SetDefault("server.host", "0.0.0.0")
	v.SetDefault("server.port", 8080)
	v.SetDefault("server.mode", "release")
	v.SetDefault("database.driver", "sqlite")
	v.SetDefault("database.dsn", "data/cicd.db")
	v.SetDefault("security.jwt_secret", "change-me-in-production")
	v.SetDefault("security.token_ttl", 86400)
	v.SetDefault("storage.workspace", "data/workspace")
	v.SetDefault("storage.artifacts", "data/artifacts")
	v.SetDefault("storage.logs", "data/logs")
	v.SetDefault("logger.level", "info")
	v.SetDefault("logger.format", "json")
	v.SetDefault("integrations.docker.host", "unix:///var/run/docker.sock")
	v.SetDefault("integrations.kubernetes.kubeconfig", "")
	v.SetDefault("integrations.ssh.default_timeout", "30s")
	v.SetDefault("integrations.ssh.default_port", 22)
	v.SetDefault("ai.openai.api-key", "")
	v.SetDefault("ai.openai.base-url", "https://api.deepseek.com")
	v.SetDefault("ai.openai.chat.options.model", "deepseek-chat")
	v.SetDefault("ai.openai.chat.options.temperature", 0.7)

	// 读取配置文件
	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	// 将配置反序列化为 Config 结构体
	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}

	// 确保存储目录存在
	if err := ensureDirs(&cfg); err != nil {
		return nil, fmt.Errorf("ensure directories: %w", err)
	}

	// 设置全局配置实例
	GlobalConfig = &cfg
	return &cfg, nil
}

// ensureDirs 确保配置中指定的所有目录都存在。
// 如果目录不存在则递归创建，权限设置为 0755。
// 参数：
//   - cfg: 配置对象指针
// 返回值：
//   - error: 创建目录时发生的错误
func ensureDirs(cfg *Config) error {
	// 需要确保存在的目录列表
	dirs := []string{
		filepath.Dir(cfg.Database.DSN), // 数据库文件所在目录
		cfg.Storage.Workspace,          // 工作区目录
		cfg.Storage.Artifacts,          // 构建产物目录
		cfg.Storage.Logs,               // 日志目录
	}
	// 遍历创建所有目录
	for _, dir := range dirs {
		// 跳过空目录路径
		if dir == "" {
			continue
		}
		// 递归创建目录，权限为所有者可读写执行，其他用户可读执行
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("create dir %s: %w", dir, err)
		}
	}
	return nil
}
