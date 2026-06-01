package docker

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cicd/cicd/internal/pkg/logger"
)

type DockerInfo struct {
	Available       bool              `json:"available"`
	Version         string            `json:"version,omitempty"`
	Images          []DockerImage     `json:"images"`
	BuildKitEnabled bool             `json:"buildkit_enabled"`
	TotalImages     int               `json:"total_images"`
	DiskUsage       string            `json:"disk_usage,omitempty"`
	LastScanned     time.Time         `json:"last_scanned"`
}

type DockerImage struct {
	Repository string   `json:"repository"`
	Tag        string   `json:"tag"`
	ImageID    string   `json:"image_id"`
	Size       string   `json:"size"`
	Created    string   `json:"created"`
	Versions   []string `json:"versions,omitempty"`
}

type ImageRecommendation struct {
	Image          string   `json:"image"`
	Tag            string   `json:"tag"`
	FullImage      string   `json:"full_image"`
	MatchScore     int      `json:"match_score"`
	MatchReason    string   `json:"match_reason"`
	Available      bool     `json:"available"`
	NeedPull       bool     `json:"need_pull"`
	PullCommand    string   `json:"pull_command,omitempty"`
	BuildArgs      []string `json:"build_args,omitempty"`
	ExtraPackages  []string `json:"extra_packages,omitempty"`
}

type BuildEnvProfile struct {
	Language       string `json:"language"`
	RequiredJDK    string `json:"required_jdk,omitempty"`
	RequiredNode   string `json:"required_node,omitempty"`
	RequiredGo     string `json:"required_go,omitempty"`
	RequiredPython string `json:"required_python,omitempty"`
	Framework      string `json:"framework,omitempty"`
	BuildTool      string `json:"build_tool,omitempty"`
}

var (
	dockerInfoCache     *DockerInfo
	dockerInfoCacheTime time.Time
	dockerInfoCacheMu   sync.RWMutex
	cacheTTL            = 5 * time.Minute
)

func IsDockerAvailable() bool {
	cmd := exec.Command("docker", "info")
	err := cmd.Run()
	return err == nil
}

func GetDockerInfo() *DockerInfo {
	dockerInfoCacheMu.RLock()
	if dockerInfoCache != nil && time.Since(dockerInfoCacheTime) < cacheTTL {
		info := dockerInfoCache
		dockerInfoCacheMu.RUnlock()
		return info
	}
	dockerInfoCacheMu.RUnlock()

	info := &DockerInfo{
		Available:   IsDockerAvailable(),
		LastScanned: time.Now(),
	}

	if !info.Available {
		logger.L.Warnf("[Docker] Docker 不可用")
		return info
	}

	info.Version = getDockerVersion()
	info.BuildKitEnabled = isBuildKitEnabled()
	info.Images = listDockerImages()
	info.TotalImages = len(info.Images)
	info.DiskUsage = getDockerDiskUsage()

	dockerInfoCacheMu.Lock()
	dockerInfoCache = info
	dockerInfoCacheTime = time.Now()
	dockerInfoCacheMu.Unlock()

	return info
}

func InvalidateCache() {
	dockerInfoCacheMu.Lock()
	dockerInfoCache = nil
	dockerInfoCacheTime = time.Time{}
	dockerInfoCacheMu.Unlock()
}

func getDockerVersion() string {
	cmd := exec.Command("docker", "version", "-f", "{{.Client.Version}}")
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

func isBuildKitEnabled() bool {
	cmd := exec.Command("docker", "buildx", "version")
	err := cmd.Run()
	return err == nil
}

func getDockerDiskUsage() string {
	cmd := exec.Command("docker", "system", "df", "-f", "{{.Size}}")
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

func listDockerImages() []DockerImage {
	cmd := exec.Command("docker", "images", "--format", `{{.Repository}}|{{.Tag}}|{{.ID}}|{{.Size}}|{{.CreatedAt}}`)
	output, err := cmd.Output()
	if err != nil {
		logger.L.Warnf("[Docker] 列出镜像失败: %v", err)
		return nil
	}

	var images []DockerImage
	imageMap := make(map[string]*DockerImage)

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		parts := strings.Split(line, "|")
		if len(parts) < 5 {
			continue
		}

		repo := parts[0]
		tag := parts[1]

		if repo == "<none>" || tag == "<none>" {
			continue
		}

		img := DockerImage{
			Repository: repo,
			Tag:        tag,
			ImageID:    parts[2],
			Size:       parts[3],
			Created:    parts[4],
		}

		key := repo
		if existing, ok := imageMap[key]; ok {
			existing.Versions = append(existing.Versions, tag)
		} else {
			img.Versions = []string{tag}
			images = append(images, img)
			imageMap[key] = &images[len(images)-1]
		}
	}

	return images
}

func RecommendImages(profile *BuildEnvProfile) []ImageRecommendation {
	var recommendations []ImageRecommendation

	switch profile.Language {
	case "java":
		recommendations = recommendJavaImages(profile)
	case "javascript", "typescript":
		recommendations = recommendNodeImages(profile)
	case "go":
		recommendations = recommendGoImages(profile)
	case "python":
		recommendations = recommendPythonImages(profile)
	case "csharp":
		recommendations = recommendDotNetImages(profile)
	case "rust":
		recommendations = recommendRustImages(profile)
	default:
		recommendations = recommendStaticImages()
	}

	dockerInfo := GetDockerInfo()
	if dockerInfo.Available {
		for i := range recommendations {
			rec := &recommendations[i]
			rec.Available = isImageAvailableLocally(dockerInfo.Images, rec.Image, rec.Tag)
			rec.NeedPull = !rec.Available
			if rec.NeedPull {
				rec.PullCommand = fmt.Sprintf("docker pull %s:%s", rec.Image, rec.Tag)
			}
		}
	} else {
		for i := range recommendations {
			recommendations[i].Available = false
			recommendations[i].NeedPull = true
			recommendations[i].PullCommand = fmt.Sprintf("docker pull %s:%s", recommendations[i].Image, recommendations[i].Tag)
		}
	}

	sort.Slice(recommendations, func(i, j int) bool {
		if recommendations[i].Available != recommendations[j].Available {
			return recommendations[i].Available
		}
		return recommendations[i].MatchScore > recommendations[j].MatchScore
	})

	return recommendations
}

func recommendJavaImages(profile *BuildEnvProfile) []ImageRecommendation {
	var recs []ImageRecommendation
	jdkVersion := profile.RequiredJDK
	if jdkVersion == "" {
		jdkVersion = "17"
	}

	jdkMajor := parseMajorVersion(jdkVersion)

	type jdkImage struct {
		tag        string
		score      int
		buildTool  string
	}

	images := []jdkImage{}

	if profile.BuildTool == "maven" {
		images = append(images,
			jdkImage{fmt.Sprintf("jdk%d", jdkMajor), 100, "maven"},
			jdkImage{fmt.Sprintf("%d-jdk", jdkMajor), 90, "maven"},
			jdkImage{fmt.Sprintf("%d-jdk-focal", jdkMajor), 85, "maven"},
			jdkImage{fmt.Sprintf("%d-jdk-jammy", jdkMajor), 85, "maven"},
		)
	} else if profile.BuildTool == "gradle" {
		images = append(images,
			jdkImage{fmt.Sprintf("jdk%d", jdkMajor), 100, "gradle"},
			jdkImage{fmt.Sprintf("%d-jdk", jdkMajor), 90, "gradle"},
		)
	}

	for _, img := range images {
		repo := "eclipse-temurin"
		if img.buildTool == "maven" {
			repo = "maven"
		}

		reason := fmt.Sprintf("JDK %d 构建%s项目", jdkMajor, img.buildTool)
		if profile.Framework == "spring-boot" {
			reason += " (Spring Boot)"
		}

		recs = append(recs, ImageRecommendation{
			Image:       repo,
			Tag:         img.tag,
			FullImage:   fmt.Sprintf("%s:%s", repo, img.tag),
			MatchScore:  img.score,
			MatchReason: reason,
		})
	}

	if jdkMajor >= 16 {
		recs = append(recs, ImageRecommendation{
			Image:       "eclipse-temurin",
			Tag:         fmt.Sprintf("%d-jdk", jdkMajor),
			FullImage:   fmt.Sprintf("eclipse-temurin:%d-jdk", jdkMajor),
			MatchScore:  95,
			MatchReason: fmt.Sprintf("JDK %d 运行时环境", jdkMajor),
		})
	}

	recs = append(recs, ImageRecommendation{
		Image:       "eclipse-temurin",
		Tag:         fmt.Sprintf("%d-jre", jdkMajor),
		FullImage:   fmt.Sprintf("eclipse-temurin:%d-jre", jdkMajor),
		MatchScore:  70,
		MatchReason: fmt.Sprintf("JDK %d 运行时（仅 JRE，体积更小）", jdkMajor),
	})

	return recs
}

func recommendNodeImages(profile *BuildEnvProfile) []ImageRecommendation {
	var recs []ImageRecommendation
	nodeVersion := profile.RequiredNode
	if nodeVersion == "" {
		nodeVersion = "18"
	}

	nodeMajor := parseMajorVersion(nodeVersion)

	type nodeImage struct {
		tag   string
		score int
	}

	var images []nodeImage
	if profile.Framework == "next.js" || profile.Framework == "nuxt" {
		images = []nodeImage{
			{fmt.Sprintf("%d-alpine", nodeMajor), 100},
			{fmt.Sprintf("%d", nodeMajor), 95},
			{fmt.Sprintf("%d-slim", nodeMajor), 90},
		}
	} else if profile.Framework == "vue" || profile.Framework == "react" || profile.Framework == "angular" || profile.Framework == "vite" {
		images = []nodeImage{
			{fmt.Sprintf("%d-alpine", nodeMajor), 100},
			{fmt.Sprintf("%d-slim", nodeMajor), 95},
			{fmt.Sprintf("%d", nodeMajor), 90},
		}
	} else {
		images = []nodeImage{
			{fmt.Sprintf("%d", nodeMajor), 100},
			{fmt.Sprintf("%d-alpine", nodeMajor), 95},
			{fmt.Sprintf("%d-slim", nodeMajor), 90},
		}
	}

	for _, img := range images {
		reason := fmt.Sprintf("Node.js %d", nodeMajor)
		if profile.Framework != "" {
			reason += fmt.Sprintf(" + %s", profile.Framework)
		}
		if strings.Contains(img.tag, "alpine") {
			reason += " (Alpine 轻量镜像)"
		}

		buildArgs := []string{}
		if profile.BuildTool == "pnpm" {
			buildArgs = append(buildArgs, "RUN npm install -g pnpm")
		} else if profile.BuildTool == "yarn" {
			buildArgs = append(buildArgs, "RUN corepack enable")
		}

		recs = append(recs, ImageRecommendation{
			Image:       "node",
			Tag:         img.tag,
			FullImage:   fmt.Sprintf("node:%s", img.tag),
			MatchScore:  img.score,
			MatchReason: reason,
			BuildArgs:   buildArgs,
		})
	}

	if profile.ProjectType() == "frontend" || profile.Framework == "vue" || profile.Framework == "react" {
		recs = append(recs, ImageRecommendation{
			Image:       "nginx",
			Tag:         "alpine",
			FullImage:   "nginx:alpine",
			MatchScore:  80,
			MatchReason: "Nginx 用于托管前端静态文件",
		})
	}

	return recs
}

func recommendGoImages(profile *BuildEnvProfile) []ImageRecommendation {
	var recs []ImageRecommendation
	goVersion := profile.RequiredGo
	if goVersion == "" {
		goVersion = "1.21"
	}

	goMajorMinor := goVersion
	parts := strings.Split(goVersion, ".")
	if len(parts) >= 2 {
		goMajorMinor = parts[0] + "." + parts[1]
	}

	type goImage struct {
		tag   string
		score int
	}

	images := []goImage{
		{fmt.Sprintf("%s-alpine", goMajorMinor), 100},
		{goMajorMinor, 95},
		{fmt.Sprintf("%s-bookworm", goMajorMinor), 90},
	}

	for _, img := range images {
		reason := fmt.Sprintf("Go %s 构建", goMajorMinor)
		if strings.Contains(img.tag, "alpine") {
			reason += " (Alpine 静态编译)"
		}
		if profile.Framework != "" {
			reason += fmt.Sprintf(" + %s", profile.Framework)
		}

		recs = append(recs, ImageRecommendation{
			Image:       "golang",
			Tag:         img.tag,
			FullImage:   fmt.Sprintf("golang:%s", img.tag),
			MatchScore:  img.score,
			MatchReason: reason,
		})
	}

	recs = append(recs, ImageRecommendation{
		Image:       "alpine",
		Tag:         "latest",
		FullImage:   "alpine:latest",
		MatchScore:  70,
		MatchReason: "Alpine 运行时（Go 编译后无需运行时依赖）",
	})

	return recs
}

func recommendPythonImages(profile *BuildEnvProfile) []ImageRecommendation {
	var recs []ImageRecommendation
	pyVersion := profile.RequiredPython
	if pyVersion == "" {
		pyVersion = "3.11"
	}

	pyMajorMinor := pyVersion
	parts := strings.Split(pyVersion, ".")
	if len(parts) >= 2 {
		pyMajorMinor = parts[0] + "." + parts[1]
	}

	type pyImage struct {
		tag   string
		score int
	}

	images := []pyImage{
		{fmt.Sprintf("%s-slim", pyMajorMinor), 100},
		{pyMajorMinor, 95},
		{fmt.Sprintf("%s-alpine", pyMajorMinor), 90},
	}

	for _, img := range images {
		reason := fmt.Sprintf("Python %s", pyMajorMinor)
		if profile.Framework != "" {
			reason += fmt.Sprintf(" + %s", profile.Framework)
		}
		if strings.Contains(img.tag, "slim") {
			reason += " (精简镜像)"
		} else if strings.Contains(img.tag, "alpine") {
			reason += " (Alpine 轻量镜像)"
		}

		extraPkgs := []string{}
		if profile.Framework == "django" {
			extraPkgs = append(extraPkgs, "libpq-dev", "gcc")
		}

		recs = append(recs, ImageRecommendation{
			Image:         "python",
			Tag:           img.tag,
			FullImage:     fmt.Sprintf("python:%s", img.tag),
			MatchScore:    img.score,
			MatchReason:   reason,
			ExtraPackages: extraPkgs,
		})
	}

	return recs
}

func recommendDotNetImages(profile *BuildEnvProfile) []ImageRecommendation {
	return []ImageRecommendation{
		{
			Image:       "mcr.microsoft.com/dotnet/sdk",
			Tag:         "8.0",
			FullImage:   "mcr.microsoft.com/dotnet/sdk:8.0",
			MatchScore:  100,
			MatchReason: ".NET 8.0 SDK 构建",
		},
		{
			Image:       "mcr.microsoft.com/dotnet/aspnet",
			Tag:         "8.0",
			FullImage:   "mcr.microsoft.com/dotnet/aspnet:8.0",
			MatchScore:  80,
			MatchReason: ".NET 8.0 运行时",
		},
	}
}

func recommendRustImages(profile *BuildEnvProfile) []ImageRecommendation {
	return []ImageRecommendation{
		{
			Image:       "rust",
			Tag:         "latest",
			FullImage:   "rust:latest",
			MatchScore:  100,
			MatchReason: "Rust 官方镜像",
		},
		{
			Image:       "rust",
			Tag:         "alpine",
			FullImage:   "rust:alpine",
			MatchScore:  90,
			MatchReason: "Rust Alpine 静态编译",
		},
	}
}

func recommendStaticImages() []ImageRecommendation {
	return []ImageRecommendation{
		{
			Image:       "nginx",
			Tag:         "alpine",
			FullImage:   "nginx:alpine",
			MatchScore:  100,
			MatchReason: "Nginx 托管静态文件",
		},
	}
}

func isImageAvailableLocally(images []DockerImage, repo, tag string) bool {
	for _, img := range images {
		if img.Repository == repo {
			for _, v := range img.Versions {
				if v == tag {
					return true
				}
			}
		}
	}
	return false
}

func parseMajorVersion(version string) int {
	if version == "" {
		return 0
	}

	version = strings.TrimSpace(version)

	re := regexp.MustCompile(`^(\d+)`)
	matches := re.FindStringSubmatch(version)
	if len(matches) >= 2 {
		major, _ := strconv.Atoi(matches[1])
		return major
	}

	return 0
}

func PullImage(image string) error {
	logger.L.Infof("[Docker] 拉取镜像: %s", image)
	cmd := exec.Command("docker", "pull", image)
	output, err := cmd.CombinedOutput()
	if err != nil {
		logger.L.Errorf("[Docker] 拉取镜像失败: %s, err=%v, output=%s", image, err, string(output))
		return fmt.Errorf("docker pull %s failed: %v", image, err)
	}

	InvalidateCache()
	logger.L.Infof("[Docker] 镜像拉取完成: %s", image)
	return nil
}

func GenerateDockerfile(profile *BuildEnvProfile, recommendation *ImageRecommendation, buildCommands []string, outputDir string, port string) string {
	var buf strings.Builder

	buf.WriteString(fmt.Sprintf("FROM %s AS builder\n", recommendation.FullImage))
	buf.WriteString("WORKDIR /app\n")

	if len(recommendation.ExtraPackages) > 0 {
		buf.WriteString("RUN apt-get update && apt-get install -y --no-install-recommends \\\n")
		for i, pkg := range recommendation.ExtraPackages {
			if i < len(recommendation.ExtraPackages)-1 {
				buf.WriteString(fmt.Sprintf("    %s \\\n", pkg))
			} else {
				buf.WriteString(fmt.Sprintf("    %s && rm -rf /var/lib/apt/lists/*\n", pkg))
			}
		}
	}

	if len(recommendation.BuildArgs) > 0 {
		for _, arg := range recommendation.BuildArgs {
			buf.WriteString(arg + "\n")
		}
	}

	buf.WriteString("COPY . .\n")

	for _, cmd := range buildCommands {
		if strings.HasPrefix(cmd, "#") {
			continue
		}
		if strings.HasPrefix(cmd, "export ") || strings.HasPrefix(cmd, "mkdir ") {
			continue
		}
		buf.WriteString(fmt.Sprintf("RUN %s\n", cmd))
	}

	if profile.Language == "java" {
		buf.WriteString("\nFROM eclipse-temurin:" + profile.RequiredJDK + "-jre AS runtime\n")
		buf.WriteString("WORKDIR /app\n")
		buf.WriteString("COPY --from=builder /app/target/*.jar app.jar\n")
		if port != "" {
			buf.WriteString(fmt.Sprintf("EXPOSE %s\n", port))
		}
		buf.WriteString("ENTRYPOINT [\"java\", \"-jar\", \"app.jar\"]\n")
	} else if profile.Language == "go" {
		buf.WriteString("\nFROM alpine:latest AS runtime\n")
		buf.WriteString("WORKDIR /app\n")
		buf.WriteString("COPY --from=builder /app/app .\n")
		if port != "" {
			buf.WriteString(fmt.Sprintf("EXPOSE %s\n", port))
		}
		buf.WriteString("ENTRYPOINT [\"./app\"]\n")
	} else if profile.Language == "javascript" || profile.Language == "typescript" {
		if outputDir != "" {
			buf.WriteString("\nFROM nginx:alpine AS runtime\n")
			buf.WriteString("COPY --from=builder /app/" + outputDir + " /usr/share/nginx/html/\n")
			if port != "" {
				buf.WriteString(fmt.Sprintf("EXPOSE %s\n", port))
			}
		} else {
			if port != "" {
				buf.WriteString(fmt.Sprintf("EXPOSE %s\n", port))
			}
			buf.WriteString("CMD [\"npm\", \"start\"]\n")
		}
	} else if profile.Language == "python" {
		if port != "" {
			buf.WriteString(fmt.Sprintf("EXPOSE %s\n", port))
		}
		buf.WriteString("CMD [\"python\", \"main.py\"]\n")
	}

	return buf.String()
}

func (p *BuildEnvProfile) ProjectType() string {
	if p.Framework == "vue" || p.Framework == "react" || p.Framework == "angular" || p.Framework == "vite" {
		return "frontend"
	}
	if p.Framework == "next.js" || p.Framework == "nuxt" {
		return "fullstack"
	}
	return "backend"
}

func GetDockerImagesJSON() string {
	info := GetDockerInfo()
	if !info.Available {
		return `{"available": false}`
	}
	data, _ := json.MarshalIndent(info, "", "  ")
	return string(data)
}
