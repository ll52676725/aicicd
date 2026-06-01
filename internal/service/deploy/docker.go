package deploy

import (
	"archive/tar"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/cicd/cicd/internal/config"
	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/logger"
	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/registry"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"gopkg.in/yaml.v3"
)

// DockerDeployer 通过 Docker 容器化方式部署应用。
// 支持镜像构建、推送和容器运行，也可使用 docker-compose 部署。
type DockerDeployer struct {
	deploy  *model.Deploy       // 关联的部署记录
	project *model.Project      // 关联的项目信息
	config  *DockerDeployConfig // Docker 部署配置
	cli     *client.Client      // Docker 客户端连接
}

// DockerDeployConfig 定义 Docker 部署的配置参数。
type DockerDeployConfig struct {
	Dockerfile    string            `yaml:"dockerfile"`     // Dockerfile 路径，为空则使用项目根目录的 Dockerfile 或自动生成
	Context       string            `yaml:"context"`        // Docker 构建上下文路径，为空则使用构建产物目录
	ImageName     string            `yaml:"image_name"`     // 镜像名称，为空则使用项目名称
	ImageTag      string            `yaml:"image_tag"`      // 镜像标签，为空则使用 latest
	Registry      string            `yaml:"registry"`       // 镜像仓库地址，为空则不推送
	RegistryUser  string            `yaml:"registry_user"`  // 镜像仓库用户名
	RegistryPass  string            `yaml:"registry_pass"`  // 镜像仓库密码
	ContainerName string            `yaml:"container_name"` // 容器名称，为空则使用 {项目名}-{部署ID}
	Ports         []string          `yaml:"ports"`          // 端口映射列表，格式为 "宿主端口:容器端口"
	EnvVars       map[string]string `yaml:"env_vars"`       // 环境变量键值对
	Volumes       []string          `yaml:"volumes"`        // 卷挂载列表
	Network       string            `yaml:"network"`        // 容器网络名称
	RestartPolicy string            `yaml:"restart_policy"` // 重启策略，为空则使用 unless-stopped
	PreCommands   []string          `yaml:"pre_commands"`   // 部署前执行的命令列表
	PostCommands  []string          `yaml:"post_commands"`  // 部署后执行的命令列表
	ComposeFile   string            `yaml:"compose_file"`   // docker-compose 文件路径，设置后使用 compose 部署
}

// NewDockerDeployer 创建一个新的 Docker 部署器。
// 从部署记录和项目配置中解析 Docker 部署参数，并初始化 Docker 客户端。
//
// 参数:
//   - d: 部署记录
//
// 返回:
//   - *DockerDeployer: 创建的 Docker 部署器
//   - error: 项目不存在、配置解析失败或 Docker 客户端创建失败时返回错误
func NewDockerDeployer(d *model.Deploy) (*DockerDeployer, error) {
	var project model.Project
	if err := model.DB.First(&project, d.ProjectID).Error; err != nil {
		logger.L.Errorf("[Docker部署] 查询项目失败: projectID=%d, err=%v", d.ProjectID, err)
		return nil, fmt.Errorf("project not found: %w", err)
	}

	cfg := &DockerDeployConfig{}
	if d.Config != "" {
		if err := yaml.Unmarshal([]byte(d.Config), cfg); err != nil {
			logger.L.Errorf("[Docker部署] 解析部署配置失败: deployID=%d, err=%v", d.ID, err)
			return nil, fmt.Errorf("parse docker deploy config: %w", err)
		}
	}

	if project.DeployCfg != "" && cfg.ImageName == "" {
		if err := yaml.Unmarshal([]byte(project.DeployCfg), cfg); err != nil {
			logger.L.Errorf("[Docker部署] 解析项目部署配置失败: projectID=%d, err=%v", d.ProjectID, err)
			return nil, fmt.Errorf("parse project deploy config: %w", err)
		}
	}

	dockerHost := "unix:///var/run/docker.sock"
	if config.GlobalConfig != nil && config.GlobalConfig.Integrations.Docker.Host != "" {
		dockerHost = config.GlobalConfig.Integrations.Docker.Host
	}

	cli, err := client.NewClientWithOpts(client.WithHost(dockerHost), client.WithAPIVersionNegotiation())
	if err != nil {
		logger.L.Errorf("[Docker部署] 创建Docker客户端失败: dockerHost=%s, err=%v", dockerHost, err)
		return nil, fmt.Errorf("create docker client: %w", err)
	}

	logger.L.Infof("[Docker部署] 部署器初始化完成: deployID=%d, dockerHost=%s", d.ID, dockerHost)

	return &DockerDeployer{
		deploy:  d,
		project: &project,
		config:  cfg,
		cli:     cli,
	}, nil
}

// Name 返回部署器的名称标识。
func (d *DockerDeployer) Name() string {
	return "Docker部署"
}

// Deploy 执行 Docker 部署操作。
// 如果配置了 docker-compose 文件则使用 compose 部署，
// 否则依次执行：构建镜像 → 推送镜像（可选） → 运行容器。
//
// 返回:
//   - error: 任一步骤失败时返回错误
func (d *DockerDeployer) Deploy() error {
	if d.config.ComposeFile != "" {
		return d.deployWithCompose()
	}

	artifactsDir := filepath.Join(config.GlobalConfig.Storage.Artifacts, fmt.Sprintf("project-%d-build-%d", d.project.ID, d.deploy.BuildID))

	logger.L.Infof("[Docker部署] 开始Docker部署: deployID=%d, project=%s", d.deploy.ID, d.project.Name)

	if err := d.buildImage(artifactsDir); err != nil {
		return fmt.Errorf("build image: %w", err)
	}

	if d.config.Registry != "" {
		if err := d.pushImage(); err != nil {
			return fmt.Errorf("push image: %w", err)
		}
	}

	if err := d.runContainer(); err != nil {
		return fmt.Errorf("run container: %w", err)
	}

	logger.L.Infof("[Docker部署] Docker部署完成: deployID=%d", d.deploy.ID)
	return nil
}

// buildImage 构建 Docker 镜像。
// 根据配置的构建上下文和 Dockerfile 创建镜像，如果 Dockerfile 不存在则自动生成。
//
// 参数:
//   - artifactsDir: 构建产物目录路径
//
// 返回:
//   - error: 镜像构建失败时返回错误
func (d *DockerDeployer) buildImage(artifactsDir string) error {
	ctx := context.Background()

	buildCtx := d.config.Context
	if buildCtx == "" {
		buildCtx = artifactsDir
	}

	dockerfile := d.config.Dockerfile
	if dockerfile == "" {
		dockerfile = "Dockerfile"
	}

	buildCtxReader, err := d.createBuildContext(buildCtx, dockerfile)
	if err != nil {
		logger.L.Errorf("[Docker部署] 创建构建上下文失败: deployID=%d, err=%v", d.deploy.ID, err)
		return err
	}
	defer buildCtxReader.Close()

	imageTag := d.getImageTag()
	logger.L.Infof("[Docker部署] 构建Docker镜像: %s", imageTag)

	resp, err := d.cli.ImageBuild(ctx, buildCtxReader, types.ImageBuildOptions{
		Dockerfile: dockerfile,
		Tags:       []string{imageTag},
		Remove:     true,
	})
	if err != nil {
		logger.L.Errorf("[Docker部署] Docker镜像构建失败: imageTag=%s, err=%v", imageTag, err)
		return fmt.Errorf("image build: %w", err)
	}
	defer resp.Body.Close()

	io.Copy(io.Discard, resp.Body)

	logger.L.Infof("[Docker部署] Docker镜像构建完成: %s", imageTag)
	return nil
}

// pushImage 将构建好的镜像推送到远程镜像仓库。
// 如果配置了仓库认证信息，会先进行登录操作。
//
// 返回:
//   - error: 仓库登录或镜像推送失败时返回错误
func (d *DockerDeployer) pushImage() error {
	ctx := context.Background()

	if d.config.RegistryUser != "" {
		_, err := d.cli.RegistryLogin(ctx, registry.AuthConfig{
			Username:      d.config.RegistryUser,
			Password:      d.config.RegistryPass,
			ServerAddress: d.config.Registry,
		})
		if err != nil {
			logger.L.Errorf("[Docker部署] 镜像仓库登录失败: registry=%s, err=%v", d.config.Registry, err)
			return fmt.Errorf("registry login: %w", err)
		}
		logger.L.Infof("[Docker部署] 镜像仓库登录成功: registry=%s", d.config.Registry)
	}

	imageTag := d.getImageTag()
	if d.config.Registry != "" {
		fullTag := fmt.Sprintf("%s/%s", d.config.Registry, imageTag)
		if err := d.cli.ImageTag(ctx, imageTag, fullTag); err != nil {
			logger.L.Errorf("[Docker部署] 镜像打标签失败: imageTag=%s, fullTag=%s, err=%v", imageTag, fullTag, err)
			return fmt.Errorf("image tag: %w", err)
		}

		logger.L.Infof("[Docker部署] 开始推送镜像: %s", fullTag)
		pushResp, err := d.cli.ImagePush(ctx, fullTag, types.ImagePushOptions{
			RegistryAuth: fmt.Sprintf(`{"username":"%s","password":"%s"}`, d.config.RegistryUser, d.config.RegistryPass),
		})
		if err != nil {
			logger.L.Errorf("[Docker部署] 镜像推送失败: fullTag=%s, err=%v", fullTag, err)
			return fmt.Errorf("image push: %w", err)
		}
		defer pushResp.Close()
		io.Copy(io.Discard, pushResp)

		logger.L.Infof("[Docker部署] Docker镜像推送完成: %s", fullTag)
	}

	return nil
}

// runContainer 创建并启动 Docker 容器。
// 先移除同名旧容器，再创建新容器并启动。
//
// 返回:
//   - error: 容器创建或启动失败时返回错误
func (d *DockerDeployer) runContainer() error {
	ctx := context.Background()

	containerName := d.config.ContainerName
	if containerName == "" {
		containerName = fmt.Sprintf("%s-%d", d.project.Name, d.deploy.ID)
	}

	_ = d.cli.ContainerRemove(ctx, containerName, container.RemoveOptions{
		Force: true,
	})

	imageTag := d.getImageTag()
	if d.config.Registry != "" {
		imageTag = fmt.Sprintf("%s/%s", d.config.Registry, imageTag)
	}

	envVars := []string{}
	for k, v := range d.config.EnvVars {
		envVars = append(envVars, fmt.Sprintf("%s=%s", k, v))
	}

	restartPolicy := container.RestartPolicyMode(d.config.RestartPolicy)
	if restartPolicy == "" {
		restartPolicy = container.RestartPolicyUnlessStopped
	}

	logger.L.Infof("[Docker部署] 创建容器: name=%s, image=%s", containerName, imageTag)

	createResp, err := d.cli.ContainerCreate(ctx, &container.Config{
		Image: imageTag,
		Env:   envVars,
	}, &container.HostConfig{
		PortBindings: d.parsePortBindings(),
		Binds:        d.config.Volumes,
		RestartPolicy: container.RestartPolicy{
			Name: restartPolicy,
		},
	}, nil, nil, containerName)
	if err != nil {
		logger.L.Errorf("[Docker部署] 容器创建失败: name=%s, err=%v", containerName, err)
		return fmt.Errorf("container create: %w", err)
	}

	if err := d.cli.ContainerStart(ctx, createResp.ID, container.StartOptions{}); err != nil {
		logger.L.Errorf("[Docker部署] 容器启动失败: name=%s, containerID=%s, err=%v", containerName, createResp.ID, err)
		return fmt.Errorf("container start: %w", err)
	}

	logger.L.Infof("[Docker部署] 容器启动成功: %s (ID: %s)", containerName, createResp.ID[:12])
	return nil
}

// deployWithCompose 使用 docker-compose 部署应用。
// 目前尚未实现，返回错误提示。
//
// 返回:
//   - error: 始终返回未实现的错误
func (d *DockerDeployer) deployWithCompose() error {
	logger.L.Infof("[Docker部署] 使用docker-compose部署: %s", d.config.ComposeFile)
	logger.L.Warnf("[Docker部署] docker-compose部署方式尚未实现")
	return fmt.Errorf("docker-compose deployment requires docker-compose CLI on the target host")
}

// Rollback 执行 Docker 部署的回滚操作。
// 查找当前运行的容器，使用其镜像重新创建容器以回滚到上一版本。
//
// 返回:
//   - error: 容器查找、删除或重新创建失败时返回错误
func (d *DockerDeployer) Rollback() error {
	ctx := context.Background()

	containerName := d.config.ContainerName
	if containerName == "" {
		containerName = fmt.Sprintf("%s-%d", d.project.Name, d.deploy.ID)
	}

	logger.L.Infof("[Docker部署] 开始回滚容器: name=%s", containerName)

	filterArgs := filters.NewArgs()
	filterArgs.Add("name", containerName)
	containers, err := d.cli.ContainerList(ctx, container.ListOptions{
		All:     true,
		Filters: filterArgs,
	})
	if err != nil {
		logger.L.Errorf("[Docker部署] 查找容器失败: name=%s, err=%v", containerName, err)
		return fmt.Errorf("list containers: %w", err)
	}

	if len(containers) == 0 {
		logger.L.Warnf("[Docker部署] 未找到容器: name=%s", containerName)
		return fmt.Errorf("container %s not found", containerName)
	}

	prevImage := containers[0].Image
	if err := d.cli.ContainerRemove(ctx, containerName, container.RemoveOptions{Force: true}); err != nil {
		logger.L.Errorf("[Docker部署] 删除容器失败: name=%s, err=%v", containerName, err)
		return fmt.Errorf("remove container: %w", err)
	}

	createResp, err := d.cli.ContainerCreate(ctx, &container.Config{
		Image: prevImage,
	}, &container.HostConfig{
		RestartPolicy: container.RestartPolicy{
			Name: container.RestartPolicyUnlessStopped,
		},
	}, nil, nil, containerName)
	if err != nil {
		logger.L.Errorf("[Docker部署] 创建回滚容器失败: name=%s, image=%s, err=%v", containerName, prevImage, err)
		return fmt.Errorf("create rollback container: %w", err)
	}

	if err := d.cli.ContainerStart(ctx, createResp.ID, container.StartOptions{}); err != nil {
		logger.L.Errorf("[Docker部署] 启动回滚容器失败: name=%s, containerID=%s, err=%v", containerName, createResp.ID, err)
		return fmt.Errorf("start rollback container: %w", err)
	}

	model.DB.Model(d.deploy).Update("status", model.DeployStatusRollback)
	logger.L.Infof("[Docker部署] 容器回滚成功: %s, 回滚镜像: %s", containerName, prevImage)
	return nil
}

// getImageTag 获取完整的镜像标签，格式为 {镜像名}:{标签}。
// 如果未配置镜像名则使用项目名称，未配置标签则使用 latest。
func (d *DockerDeployer) getImageTag() string {
	tag := "latest"
	if d.config.ImageTag != "" {
		tag = d.config.ImageTag
	}
	if d.config.ImageName == "" {
		d.config.ImageName = d.project.Name
	}
	return fmt.Sprintf("%s:%s", d.config.ImageName, tag)
}

// parsePortBindings 解析端口映射配置，将字符串格式转换为 Docker 端口绑定格式。
func (d *DockerDeployer) parsePortBindings() nat.PortMap {
	bindings := nat.PortMap{}
	for _, p := range d.config.Ports {
		parts := splitPortMapping(p)
		if len(parts) == 2 {
			bindings[nat.Port(parts[1]+"/tcp")] = []nat.PortBinding{
				{HostIP: "0.0.0.0", HostPort: parts[0]},
			}
		}
	}
	return bindings
}

// splitPortMapping 将端口映射字符串从右侧拆分为宿主端口和容器端口。
// 例如 "8080:80" 拆分为 ["8080", "80"]。
func splitPortMapping(p string) []string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == ':' {
			return []string{p[:i], p[i+1:]}
		}
	}
	return nil
}

// createBuildContext 创建 Docker 构建上下文。
// 如果构建目录中不存在 Dockerfile，则根据项目类型自动生成一个。
//
// 参数:
//   - buildDir: 构建目录路径
//   - dockerfile: Dockerfile 文件名
//
// 返回:
//   - io.ReadCloser: 构建上下文的 tar 归档读取器
//   - error: Dockerfile 生成或归档创建失败时返回错误
func (d *DockerDeployer) createBuildContext(buildDir, dockerfile string) (io.ReadCloser, error) {
	dfPath := filepath.Join(buildDir, "Dockerfile")
	if _, err := os.Stat(dfPath); err != nil {
		defaultDockerfile := d.generateDockerfile()
		logger.L.Infof("[Docker部署] Dockerfile不存在，自动生成: path=%s", dfPath)
		if err := os.WriteFile(dfPath, []byte(defaultDockerfile), 0644); err != nil {
			logger.L.Errorf("[Docker部署] 写入Dockerfile失败: path=%s, err=%v", dfPath, err)
			return nil, fmt.Errorf("write Dockerfile: %w", err)
		}
	}

	pr, pw := io.Pipe()
	go func() {
		defer pw.Close()
		createTarArchive(buildDir, pw)
	}()

	return pr, nil
}

// generateDockerfile 根据项目类型自动生成 Dockerfile 内容。
// 前端项目使用 nginx 镜像，后端项目使用多阶段 Go 构建，其他类型使用 alpine 基础镜像。
func (d *DockerDeployer) generateDockerfile() string {
	switch d.project.Type {
	case model.ProjectTypeFrontend:
		return `FROM nginx:alpine
COPY . /usr/share/nginx/html
EXPOSE 80
CMD ["nginx", "-g", "daemon off;"]`
	case model.ProjectTypeBackend:
		return fmt.Sprintf(`FROM golang:alpine AS builder
WORKDIR /app
COPY . .
RUN go build -o app .

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/app .
EXPOSE 8080
CMD ["./app"]`)
	default:
		return `FROM alpine:latest
COPY . /app
WORKDIR /app
CMD ["./app"]`
	}
}

// createTarArchive 将指定目录创建为 tar 归档并写入到指定的 Writer 中。
// 用于构建 Docker 镜像时提供构建上下文。
//
// 参数:
//   - srcDir: 源目录路径
//   - w: tar 归档写入目标
func createTarArchive(srcDir string, w io.Writer) {
	logger.L.Infof("[Docker部署] 创建构建上下文: %s", srcDir)
	tw := tar.NewWriter(w)
	defer tw.Close()

	filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relPath, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}

		if relPath == "." {
			return nil
		}

		header, err := tar.FileInfoHeader(info, relPath)
		if err != nil {
			return err
		}
		header.Name = relPath

		if err := tw.WriteHeader(header); err != nil {
			return err
		}

		if !info.IsDir() {
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			io.Copy(tw, f)
		}

		return nil
	})
}
