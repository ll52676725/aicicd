package deploy

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

type DeployTemplate struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Icon        string                 `json:"icon"`
	ProjectType string                 `json:"project_type"`
	Config      map[string]interface{} `json:"-"`
	ConfigYAML  string                 `json:"config_yaml"`
}

var dockerTemplates = []DeployTemplate{
	{
		ID:          "frontend-nginx",
		Name:        "前端网站（Nginx）",
		Description: "适用于 Vue、React、Angular 等前端项目，使用 Nginx 托管静态文件",
		Icon:        "🌐",
		ProjectType: "frontend",
		Config: map[string]interface{}{
			"image_name":     "my-website",
			"image_tag":      "latest",
			"ports":          []string{"80:80"},
			"restart_policy": "unless-stopped",
			"dockerfile": `FROM nginx:alpine
COPY . /usr/share/nginx/html
EXPOSE 80
CMD ["nginx", "-g", "daemon off;"]`,
		},
	},
	{
		ID:          "backend-go",
		Name:        "Go 后端服务",
		Description: "适用于 Go 语言编写的后端服务，自动构建并运行",
		Icon:        "🐹",
		ProjectType: "backend",
		Config: map[string]interface{}{
			"image_name":     "my-go-app",
			"image_tag":      "latest",
			"ports":          []string{"8080:8080"},
			"restart_policy": "unless-stopped",
			"dockerfile": `FROM golang:alpine AS builder
WORKDIR /app
COPY . .
RUN go build -o app .

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/app .
EXPOSE 8080
CMD ["./app"]`,
		},
	},
	{
		ID:          "backend-node",
		Name:        "Node.js 后端服务",
		Description: "适用于 Node.js、Express、Koa 等后端项目",
		Icon:        "🟢",
		ProjectType: "backend",
		Config: map[string]interface{}{
			"image_name": "my-node-app",
			"image_tag":  "latest",
			"ports":      []string{"3000:3000"},
			"env_vars": map[string]string{
				"NODE_ENV": "production",
			},
			"restart_policy": "unless-stopped",
			"dockerfile": `FROM node:18-alpine
WORKDIR /app
COPY package*.json ./
RUN npm install --production
COPY . .
EXPOSE 3000
CMD ["node", "server.js"]`,
		},
	},
	{
		ID:          "python-flask",
		Name:        "Python Flask 应用",
		Description: "适用于 Python Flask 或 Django Web 应用",
		Icon:        "🐍",
		ProjectType: "backend",
		Config: map[string]interface{}{
			"image_name": "my-python-app",
			"image_tag":  "latest",
			"ports":      []string{"5000:5000"},
			"env_vars": map[string]string{
				"FLASK_ENV": "production",
			},
			"restart_policy": "unless-stopped",
			"dockerfile": `FROM python:3.11-slim
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY . .
EXPOSE 5000
CMD ["python", "app.py"]`,
		},
	},
	{
		ID:          "java-spring",
		Name:        "Java Spring Boot",
		Description: "适用于 Java Spring Boot 应用",
		Icon:        "☕",
		ProjectType: "backend",
		Config: map[string]interface{}{
			"image_name":     "my-java-app",
			"image_tag":      "latest",
			"ports":          []string{"8080:8080"},
			"restart_policy": "unless-stopped",
			"dockerfile": `FROM maven:3.8-openjdk-17 AS builder
WORKDIR /app
COPY pom.xml .
COPY src ./src
RUN mvn clean package -DskipTests

FROM openjdk:17-jdk-slim
WORKDIR /app
COPY --from=builder /app/target/*.jar app.jar
EXPOSE 8080
CMD ["java", "-jar", "app.jar"]`,
		},
	},
	{
		ID:          "static-site",
		Name:        "静态网站",
		Description: "纯 HTML/CSS/JS 静态网站，使用 Nginx 托管",
		Icon:        "📄",
		ProjectType: "static",
		Config: map[string]interface{}{
			"image_name":     "static-site",
			"image_tag":      "latest",
			"ports":          []string{"80:80"},
			"restart_policy": "unless-stopped",
			"dockerfile": `FROM nginx:alpine
COPY . /usr/share/nginx/html
EXPOSE 80
CMD ["nginx", "-g", "daemon off;"]`,
		},
	},
	{
		ID:          "mysql-db",
		Name:        "MySQL 数据库",
		Description: "MySQL 数据库服务，带数据持久化",
		Icon:        "🗄️",
		ProjectType: "database",
		Config: map[string]interface{}{
			"image_name": "mysql",
			"image_tag":  "8.0",
			"ports":      []string{"3306:3306"},
			"env_vars": map[string]string{
				"MYSQL_ROOT_PASSWORD": "root123",
				"MYSQL_DATABASE":      "mydb",
				"MYSQL_USER":          "user",
				"MYSQL_PASSWORD":      "password123",
			},
			"volumes":        []string{"mysql-data:/var/lib/mysql"},
			"restart_policy": "unless-stopped",
		},
	},
	{
		ID:          "redis-cache",
		Name:        "Redis 缓存",
		Description: "Redis 缓存服务，可选持久化",
		Icon:        "🔴",
		ProjectType: "database",
		Config: map[string]interface{}{
			"image_name":     "redis",
			"image_tag":      "alpine",
			"ports":          []string{"6379:6379"},
			"volumes":        []string{"redis-data:/data"},
			"restart_policy": "unless-stopped",
			"dockerfile":     `FROM redis:alpine
CMD ["redis-server", "--appendonly", "yes"]`,
		},
	},
}

func GetDockerTemplates() []DeployTemplate {
	templates := make([]DeployTemplate, len(dockerTemplates))
	for i, t := range dockerTemplates {
		yamlBytes, _ := yaml.Marshal(t.Config)
		templates[i] = DeployTemplate{
			ID:          t.ID,
			Name:        t.Name,
			Description: t.Description,
			Icon:        t.Icon,
			ProjectType: t.ProjectType,
			ConfigYAML:  string(yamlBytes),
		}
	}
	return templates
}

func GetDockerTemplateByID(id string) *DeployTemplate {
	for _, t := range dockerTemplates {
		if t.ID == id {
			yamlBytes, _ := yaml.Marshal(t.Config)
			return &DeployTemplate{
				ID:          t.ID,
				Name:        t.Name,
				Description: t.Description,
				Icon:        t.Icon,
				ProjectType: t.ProjectType,
				ConfigYAML:  string(yamlBytes),
			}
		}
	}
	return nil
}

func GetDockerTemplatesByType(projectType string) []DeployTemplate {
	var result []DeployTemplate
	for _, t := range dockerTemplates {
		if t.ProjectType == projectType || t.ProjectType == "all" {
			yamlBytes, _ := yaml.Marshal(t.Config)
			result = append(result, DeployTemplate{
				ID:          t.ID,
				Name:        t.Name,
				Description: t.Description,
				Icon:        t.Icon,
				ProjectType: t.ProjectType,
				ConfigYAML:  string(yamlBytes),
			})
		}
	}
	return result
}

func GetRecommendedTemplate(projectType string) *DeployTemplate {
	typeMap := map[string]string{
		"frontend": "frontend-nginx",
		"backend":  "backend-go",
		"static":   "static-site",
		"database": "mysql-db",
	}
	if templateID, ok := typeMap[projectType]; ok {
		return GetDockerTemplateByID(templateID)
	}
	return GetDockerTemplateByID("static-site")
}

func CustomizeTemplate(templateID, projectName, customPort string) string {
	template := GetDockerTemplateByID(templateID)
	if template == nil {
		return ""
	}

	var config map[string]interface{}
	if err := yaml.Unmarshal([]byte(template.ConfigYAML), &config); err != nil {
		return template.ConfigYAML
	}

	if projectName != "" {
		if imageName, ok := config["image_name"].(string); ok {
			config["image_name"] = strings.ReplaceAll(imageName, "my-", projectName+"-")
		}
		if containerName, ok := config["container_name"].(string); ok {
			config["container_name"] = strings.ReplaceAll(containerName, "my-", projectName+"-")
		}
	}

	if customPort != "" {
		if ports, ok := config["ports"].([]interface{}); ok && len(ports) > 0 {
			if portStr, ok := ports[0].(string); ok {
				parts := strings.Split(portStr, ":")
				if len(parts) == 2 {
					config["ports"] = []string{fmt.Sprintf("%s:%s", customPort, parts[1])}
				}
			}
		}
	}

	yamlBytes, _ := yaml.Marshal(config)
	return string(yamlBytes)
}

type SimpleDeployConfig struct {
	ProjectName string `json:"project_name"`
	ProjectType string `json:"project_type"`
	Port        string `json:"port"`
	TemplateID  string `json:"template_id"`
}

func GenerateSimpleConfig(simple SimpleDeployConfig) string {
	if simple.TemplateID != "" {
		return CustomizeTemplate(simple.TemplateID, simple.ProjectName, simple.Port)
	}

	template := GetRecommendedTemplate(simple.ProjectType)
	if template == nil {
		return ""
	}

	var config map[string]interface{}
	if err := yaml.Unmarshal([]byte(template.ConfigYAML), &config); err != nil {
		return template.ConfigYAML
	}

	if simple.ProjectName != "" {
		if imageName, ok := config["image_name"].(string); ok {
			config["image_name"] = strings.ReplaceAll(imageName, "my-", simple.ProjectName+"-")
		}
	}

	if simple.Port != "" {
		if ports, ok := config["ports"].([]interface{}); ok && len(ports) > 0 {
			if portStr, ok := ports[0].(string); ok {
				parts := strings.Split(portStr, ":")
				if len(parts) == 2 {
					config["ports"] = []string{fmt.Sprintf("%s:%s", simple.Port, parts[1])}
				}
			}
		}
	}

	yamlBytes, _ := yaml.Marshal(config)
	return string(yamlBytes)
}
