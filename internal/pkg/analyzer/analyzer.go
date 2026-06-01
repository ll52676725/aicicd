package analyzer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/cicd/cicd/internal/pkg/docker"
	"github.com/cicd/cicd/internal/pkg/git"
	"github.com/cicd/cicd/internal/pkg/logger"
)

type RepoAnalysis struct {
	RepoURL       string            `json:"repo_url"`
	Branch        string            `json:"branch"`
	ProjectType   string            `json:"project_type"`
	Language       string            `json:"language"`
	Framework     string            `json:"framework"`
	BuildTool     string            `json:"build_tool"`
	BuildCommands []string          `json:"build_commands"`
	RunCommands   []string          `json:"run_commands"`
	Port          string            `json:"port"`
	OutputDir     string            `json:"output_dir"`
	Dockerfile    bool              `json:"dockerfile"`
	DockerCompose bool              `json:"docker_compose"`
	CICDConfig    bool              `json:"cicd_config"`
	Dependencies  []string          `json:"dependencies"`
	EnvVars       map[string]string `json:"env_vars"`
	SubProjects   []SubProject      `json:"sub_projects"`
	FileTree      []string          `json:"file_tree"`
	Summary       string            `json:"summary"`

	JavaVersion    string `json:"java_version,omitempty"`
	NodeVersion    string `json:"node_version,omitempty"`
	PythonVersion  string `json:"python_version,omitempty"`
	GoVersion      string `json:"go_version,omitempty"`

	BuildRequirements *BuildRequirements          `json:"build_requirements,omitempty"`
	PotentialIssues   []string                     `json:"potential_issues,omitempty"`
	MultiModule       bool                         `json:"multi_module,omitempty"`

	DockerEnvironment  *docker.DockerInfo           `json:"docker_environment,omitempty"`
	ImageRecommendations []docker.ImageRecommendation `json:"image_recommendations,omitempty"`
	RecommendedImage   string                       `json:"recommended_image,omitempty"`
}

type BuildRequirements struct {
	JDKVersion      string   `json:"jdk_version,omitempty"`
	MavenVersion    string   `json:"maven_version,omitempty"`
	NodeVersion     string   `json:"node_version,omitempty"`
	GoVersion       string   `json:"go_version,omitempty"`
	PythonVersion   string   `json:"python_version,omitempty"`
	SystemPackages  []string `json:"system_packages,omitempty"`
	MemoryRequired  string   `json:"memory_required,omitempty"`
	DiskRequired    string   `json:"disk_required,omitempty"`
	SpecialFlags    []string `json:"special_flags,omitempty"`
}

type SubProject struct {
	Name          string   `json:"name"`
	Path          string   `json:"path"`
	ProjectType   string   `json:"project_type"`
	Language      string   `json:"language"`
	Framework     string   `json:"framework"`
	BuildTool     string   `json:"build_tool"`
	Port          string   `json:"port"`
	OutputDir     string   `json:"output_dir"`
	BuildCommands []string `json:"build_commands"`
}

type Analyzer struct {
	workspace string
}

func NewAnalyzer(workspace string) *Analyzer {
	return &Analyzer{workspace: workspace}
}

func (a *Analyzer) Analyze(repoURL, branch string, depth int) (*RepoAnalysis, error) {
	if depth <= 0 {
		depth = 1
	}
	if branch == "" {
		branch = "main"
	}

	cloneDir := filepath.Join(a.workspace, fmt.Sprintf("analyze-%d", os.Getpid()))
	os.RemoveAll(cloneDir)

	result := git.Clone(repoURL, branch, cloneDir, depth)
	if result.Err != nil {
		logger.L.Errorf("[分析器] 克隆仓库失败: %s, err=%v", repoURL, result.Err)
		return nil, fmt.Errorf("克隆仓库失败: %s", result.Output)
	}
	defer os.RemoveAll(cloneDir)

	analysis := &RepoAnalysis{
		RepoURL: repoURL,
		Branch:  branch,
		EnvVars: make(map[string]string),
	}

	a.scanFileTree(cloneDir, analysis)
	a.detectProject(cloneDir, analysis)
	a.detectSubProjects(cloneDir, analysis)
	a.analyzeDockerEnvironment(analysis)
	a.generateSummary(analysis)

	logger.L.Infof("[分析器] 仓库分析完成: repo=%s, type=%s, language=%s, framework=%s", repoURL, analysis.ProjectType, analysis.Language, analysis.Framework)
	return analysis, nil
}

func (a *Analyzer) scanFileTree(root string, analysis *RepoAnalysis) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}

	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") && name != ".env.example" && name != ".env" {
			continue
		}
		analysis.FileTree = append(analysis.FileTree, name)

		switch name {
		case "Dockerfile":
			analysis.Dockerfile = true
		case "docker-compose.yml", "docker-compose.yaml":
			analysis.DockerCompose = true
		case ".cicd.yaml", ".cicd.yml":
			analysis.CICDConfig = true
		}
	}

	subDirs, _ := filepath.Glob(filepath.Join(root, "*"))
	for _, subDir := range subDirs {
		info, err := os.Stat(subDir)
		if err != nil || !info.IsDir() {
			continue
		}
		dirName := filepath.Base(subDir)
		if strings.HasPrefix(dirName, ".") || dirName == "node_modules" || dirName == "vendor" {
			continue
		}

		matches, _ := filepath.Glob(filepath.Join(subDir, "*"))
		for _, f := range matches {
			rel, _ := filepath.Rel(root, f)
			analysis.FileTree = append(analysis.FileTree, rel)
		}
	}

	if len(analysis.FileTree) > 50 {
		analysis.FileTree = analysis.FileTree[:50]
	}
}

func (a *Analyzer) detectProject(root string, analysis *RepoAnalysis) {
	if a.detectGo(root, analysis) {
		return
	}
	if a.detectNode(root, analysis) {
		return
	}
	if a.detectJava(root, analysis) {
		return
	}
	if a.detectPython(root, analysis) {
		return
	}
	if a.detectDotNet(root, analysis) {
		return
	}
	if a.detectRust(root, analysis) {
		return
	}
	if a.detectStatic(root, analysis) {
		return
	}

	analysis.ProjectType = "static"
	analysis.Language = "html"
	analysis.BuildTool = "none"
	analysis.OutputDir = "."
}

func (a *Analyzer) detectGo(root string, analysis *RepoAnalysis) bool {
	goMod := filepath.Join(root, "go.mod")
	if _, err := os.Stat(goMod); err != nil {
		return false
	}

	analysis.Language = "go"
	analysis.BuildTool = "go"
	analysis.ProjectType = "backend"
	analysis.BuildCommands = []string{"go build -o app ."}
	analysis.RunCommands = []string{"./app"}
	analysis.Port = "8080"
	analysis.OutputDir = "app"
	analysis.BuildRequirements = &BuildRequirements{}

	content, err := os.ReadFile(goMod)
	if err == nil {
		lines := strings.Split(string(content), "\n")
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "module ") {
				moduleName := strings.TrimPrefix(line, "module ")
				analysis.Dependencies = append(analysis.Dependencies, "module: "+moduleName)
			} else if strings.HasPrefix(line, "go ") {
				goVersion := strings.TrimPrefix(line, "go ")
				analysis.GoVersion = goVersion
				analysis.BuildRequirements.GoVersion = goVersion
			}
		}
	}

	mainFiles, _ := filepath.Glob(filepath.Join(root, "main.go"))
	if len(mainFiles) > 0 {
		content, err := os.ReadFile(mainFiles[0])
		if err == nil {
			analysis.Port = extractPortFromCode(string(content), "8080")
		}
	}

	frameworks := []string{"gin", "echo", "fiber", "chi", "mux"}
	detectFrameworksFromFiles(root, frameworks, analysis, "go")

	return true
}

func (a *Analyzer) detectNode(root string, analysis *RepoAnalysis) bool {
	pkgJSON := filepath.Join(root, "package.json")
	if _, err := os.Stat(pkgJSON); err != nil {
		return false
	}

	analysis.Language = "javascript"
	analysis.BuildTool = "npm"
	analysis.ProjectType = "frontend"
	analysis.BuildRequirements = &BuildRequirements{}

	content, err := os.ReadFile(pkgJSON)
	if err != nil {
		return true
	}

	nodeVersion := extractNodeVersionFromPackage(string(content))
	if nodeVersion != "" {
		analysis.NodeVersion = nodeVersion
		analysis.BuildRequirements.NodeVersion = nodeVersion
	}

	var pkg map[string]interface{}
	if err := json.Unmarshal(content, &pkg); err != nil {
		return true
	}

	deps := make(map[string]bool)
	if d, ok := pkg["dependencies"].(map[string]interface{}); ok {
		for k := range d {
			deps[k] = true
		}
	}
	if d, ok := pkg["devDependencies"].(map[string]interface{}); ok {
		for k := range d {
			deps[k] = true
		}
	}

	for dep := range deps {
		analysis.Dependencies = append(analysis.Dependencies, dep)
	}

	scripts, _ := pkg["scripts"].(map[string]interface{})

	if deps["next"] {
		analysis.Framework = "next.js"
		analysis.ProjectType = "fullstack"
		analysis.Language = "typescript"
		analysis.Port = "3000"
		analysis.OutputDir = ".next"
		analysis.BuildCommands = []string{"npm install", "npm run build"}
		analysis.RunCommands = []string{"npm run start"}
	} else if deps["nuxt"] || deps["nuxt3"] {
		analysis.Framework = "nuxt"
		analysis.ProjectType = "fullstack"
		analysis.Language = "typescript"
		analysis.Port = "3000"
		analysis.OutputDir = ".output"
		analysis.BuildCommands = []string{"npm install", "npm run build"}
		analysis.RunCommands = []string{"npm run start"}
	} else if deps["@nestjs/core"] {
		analysis.Framework = "nestjs"
		analysis.ProjectType = "backend"
		analysis.Port = "3000"
		analysis.BuildCommands = []string{"npm install", "npm run build"}
		analysis.RunCommands = []string{"npm run start:prod"}
	} else if deps["express"] {
		analysis.Framework = "express"
		analysis.ProjectType = "backend"
		analysis.Port = "3000"
		analysis.BuildCommands = []string{"npm install"}
		analysis.RunCommands = []string{"node server.js"}
	} else if deps["koa"] {
		analysis.Framework = "koa"
		analysis.ProjectType = "backend"
		analysis.Port = "3000"
		analysis.BuildCommands = []string{"npm install"}
		analysis.RunCommands = []string{"node app.js"}
	} else if deps["vue"] || deps["@vue/cli-service"] {
		analysis.Framework = "vue"
		analysis.ProjectType = "frontend"
		analysis.Port = "80"
		analysis.OutputDir = "dist"
		analysis.BuildCommands = []string{"npm install", "npm run build"}
	} else if deps["react"] || deps["@react-scripts"] {
		analysis.Framework = "react"
		analysis.ProjectType = "frontend"
		analysis.Port = "80"
		analysis.OutputDir = "build"
		analysis.BuildCommands = []string{"npm install", "npm run build"}
	} else if deps["@angular/core"] {
		analysis.Framework = "angular"
		analysis.ProjectType = "frontend"
		analysis.Port = "80"
		analysis.OutputDir = "dist"
		analysis.BuildCommands = []string{"npm install", "npm run build"}
	} else if deps["vite"] || deps["@vitejs/plugin-vue"] || deps["@vitejs/plugin-react"] {
		analysis.Framework = "vite"
		analysis.ProjectType = "frontend"
		analysis.Port = "80"
		analysis.OutputDir = "dist"
		analysis.BuildCommands = []string{"npm install", "npm run build"}
	} else {
		if _, hasBuild := scripts["build"]; hasBuild {
			analysis.BuildCommands = []string{"npm install", "npm run build"}
			if strings.Contains(strings.ToLower(pkgJSONContent(content)), "dist") {
				analysis.OutputDir = "dist"
			}
		} else {
			analysis.BuildCommands = []string{"npm install"}
			analysis.ProjectType = "backend"
			analysis.Port = "3000"
		}
	}

	if tsconfig := filepath.Join(root, "tsconfig.json"); fileExists(tsconfig) {
		analysis.Language = "typescript"
	}

	if pnpmLock := filepath.Join(root, "pnpm-lock.yaml"); fileExists(pnpmLock) {
		analysis.BuildTool = "pnpm"
		for i, cmd := range analysis.BuildCommands {
			analysis.BuildCommands[i] = strings.ReplaceAll(cmd, "npm ", "pnpm ")
		}
	} else if yarnLock := filepath.Join(root, "yarn.lock"); fileExists(yarnLock) {
		analysis.BuildTool = "yarn"
		for i, cmd := range analysis.BuildCommands {
			analysis.BuildCommands[i] = strings.ReplaceAll(cmd, "npm ", "yarn ")
		}
	}

	return true
}

func (a *Analyzer) detectJava(root string, analysis *RepoAnalysis) bool {
	pomXML := filepath.Join(root, "pom.xml")
	buildGradle := filepath.Join(root, "build.gradle")
	gradleKts := filepath.Join(root, "build.gradle.kts")

	if fileExists(pomXML) {
		analysis.Language = "java"
		analysis.BuildTool = "maven"
		analysis.ProjectType = "backend"
		analysis.Port = "8080"
		analysis.OutputDir = "target"
		analysis.BuildRequirements = &BuildRequirements{}

		pomStr := ""
		if content, err := os.ReadFile(pomXML); err == nil {
			pomStr = string(content)
		}

		analysis.JavaVersion = extractJavaVersionFromPom(pomStr)
		if analysis.JavaVersion != "" {
			analysis.BuildRequirements.JDKVersion = analysis.JavaVersion
		}

		mavenPluginVersion := extractMavenCompilerPluginVersion(pomStr)
		if mavenPluginVersion != "" {
			analysis.BuildRequirements.MavenVersion = mavenPluginVersion
		}

		if strings.Contains(pomStr, "spring-boot") {
			analysis.Framework = "spring-boot"
		} else if strings.Contains(pomStr, "quarkus") {
			analysis.Framework = "quarkus"
		} else if strings.Contains(pomStr, "micronaut") {
			analysis.Framework = "micronaut"
		}

		hasLombok := strings.Contains(pomStr, "lombok")
		hasMapStruct := strings.Contains(pomStr, "mapstruct")
		hasSpringBootDevTools := strings.Contains(pomStr, "spring-boot-devtools")
		hasAspectJ := strings.Contains(pomStr, "aspectj")

		modules := extractPomModules(pomStr)
		if len(modules) > 0 {
			analysis.MultiModule = true
			for _, mod := range modules {
				analysis.SubProjects = append(analysis.SubProjects, SubProject{
					Name:        mod,
					Path:        mod,
					ProjectType: "backend",
					Language:    "java",
					BuildTool:   "maven",
				})
			}
		}

		fileSetupCommands := []string{}

		if hasLombok || hasMapStruct || hasAspectJ {
			jdkVer := analysis.JavaVersion
			if jdkVer == "" {
				jdkVer = "11"
			}

			if compareVersions(jdkVer, "16") >= 0 {
				jvmArgs := []string{
					"--add-opens jdk.compiler/com.sun.tools.javac.processing=ALL-UNNAMED",
					"--add-opens jdk.compiler/com.sun.tools.javac.util=ALL-UNNAMED",
					"--add-opens jdk.compiler/com.sun.tools.javac.tree=ALL-UNNAMED",
					"--add-opens jdk.compiler/com.sun.tools.javac.comp=ALL-UNNAMED",
				}

				analysis.PotentialIssues = append(analysis.PotentialIssues,
					fmt.Sprintf("JDK %s 与注解处理器（Lombok/MapStruct）存在兼容性问题", jdkVer),
					"需要配置 JVM 参数允许反射访问内部 API")

				fileSetupCommands = append(fileSetupCommands,
					fmt.Sprintf("mkdir -p .mvn && echo '%s' > .mvn/jvm.config", strings.Join(jvmArgs, "\n")))

				analysis.BuildRequirements.SpecialFlags = jvmArgs
			}
		}

		if mavenPluginVersion != "" && compareVersions(mavenPluginVersion, "3.8") < 0 &&
			analysis.JavaVersion != "" && compareVersions(analysis.JavaVersion, "17") >= 0 {
			analysis.PotentialIssues = append(analysis.PotentialIssues,
				fmt.Sprintf("maven-compiler-plugin 版本 %s 过旧，与 JDK %s 不兼容",
					mavenPluginVersion, analysis.JavaVersion),
				"建议升级到 3.11.0+ 或使用 JDK 11")

			fileSetupCommands = append(fileSetupCommands,
				fmt.Sprintf(`# 提示：建议升级 maven-compiler-plugin
# 在 pom.xml 中修改：
# <plugin>
#   <groupId>org.apache.maven.plugins</groupId>
#   <artifactId>maven-compiler-plugin</artifactId>
#   <version>3.11.0</version>
# </plugin>`))
		}

		baseCommands := []string{"mvn clean package -DskipTests -q"}
		if analysis.MultiModule {
			baseCommands = []string{
				"mvn clean install -DskipTests -q",
				"# 多模块项目：请将 <module-name> 替换为实际要部署的模块名称",
				"mvn package -DskipTests -q -pl <module-name> -am",
			}
			analysis.PotentialIssues = append(analysis.PotentialIssues,
				"多模块 Maven 项目，需根据实际部署模块调整构建命令")
		}

		var buildCommands []string

		if len(fileSetupCommands) > 0 {
			buildCommands = append(buildCommands, fileSetupCommands...)
		}

		buildCommands = append(buildCommands, baseCommands...)

		analysis.BuildCommands = buildCommands

		analysis.RunCommands = []string{"java -jar target/*.jar"}

		if hasLombok {
			analysis.Dependencies = append(analysis.Dependencies, "lombok")
		}
		if hasMapStruct {
			analysis.Dependencies = append(analysis.Dependencies, "mapstruct")
		}
		if hasSpringBootDevTools {
			analysis.Dependencies = append(analysis.Dependencies, "spring-boot-devtools")
		}

		return true
	}

	if fileExists(buildGradle) || fileExists(gradleKts) {
		analysis.Language = "java"
		analysis.BuildTool = "gradle"
		analysis.ProjectType = "backend"
		analysis.Port = "8080"
		analysis.OutputDir = "build"
		analysis.BuildRequirements = &BuildRequirements{}

		gradleFile := buildGradle
		if !fileExists(gradleFile) {
			gradleFile = gradleKts
		}

		gradleStr := ""
		if content, err := os.ReadFile(gradleFile); err == nil {
			gradleStr = string(content)
		}

		if strings.Contains(gradleStr, "spring-boot") || strings.Contains(gradleStr, "org.springframework.boot") {
			analysis.Framework = "spring-boot"
		}

		hasLombok := strings.Contains(gradleStr, "lombok")

		if compareGradleJavaVersion(gradleStr, "16") >= 0 {
			if hasLombok {
				analysis.PotentialIssues = append(analysis.PotentialIssues,
					"高版本 JDK 与 Lombok 可能存在兼容性问题")
			}
		}

		analysis.BuildCommands = []string{"./gradlew build -x test"}
		analysis.RunCommands = []string{"java -jar build/libs/*.jar"}

		return true
	}

	return false
}

func (a *Analyzer) detectPython(root string, analysis *RepoAnalysis) bool {
	requirements := filepath.Join(root, "requirements.txt")
	pyproject := filepath.Join(root, "pyproject.toml")
	setupPy := filepath.Join(root, "setup.py")
	pipfile := filepath.Join(root, "Pipfile")

	if !fileExists(requirements) && !fileExists(pyproject) && !fileExists(setupPy) && !fileExists(pipfile) {
		return false
	}

	analysis.Language = "python"
	analysis.BuildTool = "pip"
	analysis.ProjectType = "backend"
	analysis.Port = "5000"

	if fileExists(requirements) {
		content, _ := os.ReadFile(requirements)
		deps := strings.Split(string(content), "\n")
		for _, dep := range deps {
			dep = strings.TrimSpace(dep)
			if dep != "" && !strings.HasPrefix(dep, "#") {
				analysis.Dependencies = append(analysis.Dependencies, dep)
			}
		}
	}

	appFiles := []string{"app.py", "main.py", "wsgi.py", "asgi.py", "manage.py"}
	for _, f := range appFiles {
		path := filepath.Join(root, f)
		if fileExists(path) {
			content, _ := os.ReadFile(path)
			c := string(content)

			if strings.Contains(c, "flask") || strings.Contains(c, "Flask") {
				analysis.Framework = "flask"
				analysis.Port = "5000"
			} else if strings.Contains(c, "django") || strings.Contains(c, "Django") {
				analysis.Framework = "django"
				analysis.Port = "8000"
			} else if strings.Contains(c, "fastapi") || strings.Contains(c, "FastAPI") {
				analysis.Framework = "fastapi"
				analysis.Port = "8000"
			}
			break
		}
	}

	if analysis.Framework == "django" {
		analysis.BuildCommands = []string{"pip install -r requirements.txt", "python manage.py collectstatic --noinput"}
		analysis.RunCommands = []string{"python manage.py runserver 0.0.0.0:8000"}
	} else if analysis.Framework == "flask" {
		analysis.BuildCommands = []string{"pip install -r requirements.txt"}
		analysis.RunCommands = []string{"flask run --host=0.0.0.0"}
	} else if analysis.Framework == "fastapi" {
		analysis.BuildCommands = []string{"pip install -r requirements.txt"}
		analysis.RunCommands = []string{"uvicorn main:app --host 0.0.0.0"}
	} else {
		analysis.BuildCommands = []string{"pip install -r requirements.txt"}
		analysis.RunCommands = []string{"python main.py"}
	}

	if fileExists(pyproject) {
		analysis.BuildTool = "poetry"
		analysis.BuildCommands = []string{"poetry install", "poetry build"}
	}

	return true
}

func (a *Analyzer) detectDotNet(root string, analysis *RepoAnalysis) bool {
	csprojFiles, _ := filepath.Glob(filepath.Join(root, "*.csproj"))
	slnFiles, _ := filepath.Glob(filepath.Join(root, "*.sln"))

	if len(csprojFiles) == 0 && len(slnFiles) == 0 {
		return false
	}

	analysis.Language = "csharp"
	analysis.BuildTool = "dotnet"
	analysis.ProjectType = "backend"
	analysis.Port = "5000"
	analysis.BuildCommands = []string{"dotnet publish -c Release -o out"}
	analysis.RunCommands = []string{"dotnet out/*.dll"}

	for _, csproj := range csprojFiles {
		content, err := os.ReadFile(csproj)
		if err != nil {
			continue
		}
		c := string(content)
		if strings.Contains(c, "Microsoft.AspNetCore") {
			analysis.Framework = "aspnet"
		}
	}

	return true
}

func (a *Analyzer) detectRust(root string, analysis *RepoAnalysis) bool {
	cargoToml := filepath.Join(root, "Cargo.toml")
	if !fileExists(cargoToml) {
		return false
	}

	analysis.Language = "rust"
	analysis.BuildTool = "cargo"
	analysis.ProjectType = "backend"
	analysis.Port = "8080"
	analysis.BuildCommands = []string{"cargo build --release"}
	analysis.RunCommands = []string{"./target/release/app"}

	if content, err := os.ReadFile(cargoToml); err == nil {
		c := string(content)
		if strings.Contains(c, "actix-web") {
			analysis.Framework = "actix"
		} else if strings.Contains(c, "rocket") {
			analysis.Framework = "rocket"
		} else if strings.Contains(c, "axum") {
			analysis.Framework = "axum"
		}
	}

	return true
}

func (a *Analyzer) detectStatic(root string, analysis *RepoAnalysis) bool {
	htmlFiles, _ := filepath.Glob(filepath.Join(root, "*.html"))
	cssFiles, _ := filepath.Glob(filepath.Join(root, "*.css"))

	if len(htmlFiles) > 0 || len(cssFiles) > 0 {
		analysis.Language = "html"
		analysis.BuildTool = "none"
		analysis.ProjectType = "static"
		analysis.Port = "80"
		analysis.OutputDir = "."
		return true
	}

	return false
}

func (a *Analyzer) detectSubProjects(root string, analysis *RepoAnalysis) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		lower := strings.ToLower(name)

		if strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" ||
			name == "target" || name == "build" || name == "dist" || name == "out" ||
			name == "data" || name == "scripts" || name == "docs" || name == "config" ||
			name == "configs" || name == "internal" || name == "pkg" || name == "cmd" {
			continue
		}

		subDir := filepath.Join(root, name)
		sub := SubProject{Name: name, Path: name}

		if fileExists(filepath.Join(subDir, "package.json")) {
			if strings.Contains(lower, "front") || strings.Contains(lower, "ui") ||
				strings.Contains(lower, "web") || strings.Contains(lower, "admin") ||
				strings.Contains(lower, "view") || strings.Contains(lower, "client") {
				sub.ProjectType = "frontend"
				sub.Language = "javascript"
				sub.OutputDir = "dist"
				sub.Port = "80"
				sub.BuildTool = "npm"
				sub.BuildCommands = []string{fmt.Sprintf("cd %s && npm install", name), fmt.Sprintf("cd %s && npm run build", name)}

				content, _ := os.ReadFile(filepath.Join(subDir, "package.json"))
				var pkg map[string]interface{}
				if json.Unmarshal(content, &pkg) == nil {
					if d, ok := pkg["dependencies"].(map[string]interface{}); ok {
						if _, hasVue := d["vue"]; hasVue {
							sub.Framework = "vue"
						} else if _, hasReact := d["react"]; hasReact {
							sub.Framework = "react"
						}
					}
				}
			} else if strings.Contains(lower, "back") || strings.Contains(lower, "server") ||
				strings.Contains(lower, "api") {
				sub.ProjectType = "backend"
				sub.Language = "javascript"
				sub.Port = "3000"
				sub.BuildTool = "npm"
				sub.BuildCommands = []string{fmt.Sprintf("cd %s && npm install", name)}
			}
		} else if fileExists(filepath.Join(subDir, "go.mod")) {
			sub.ProjectType = "backend"
			sub.Language = "go"
			sub.Port = "8080"
			sub.BuildTool = "go"
			sub.BuildCommands = []string{fmt.Sprintf("cd %s && go build -o app .", name)}
		} else if fileExists(filepath.Join(subDir, "pom.xml")) {
			sub.ProjectType = "backend"
			sub.Language = "java"
			sub.Framework = "spring-boot"
			sub.Port = "8080"
			sub.BuildTool = "maven"
			sub.BuildCommands = []string{fmt.Sprintf("cd %s && mvn clean package -DskipTests", name)}
		} else if fileExists(filepath.Join(subDir, "requirements.txt")) {
			sub.ProjectType = "backend"
			sub.Language = "python"
			sub.Port = "5000"
			sub.BuildTool = "pip"
			sub.BuildCommands = []string{fmt.Sprintf("cd %s && pip install -r requirements.txt", name)}
		} else {
			continue
		}

		analysis.SubProjects = append(analysis.SubProjects, sub)
	}
}

func (a *Analyzer) analyzeDockerEnvironment(analysis *RepoAnalysis) {
	dockerInfo := docker.GetDockerInfo()
	analysis.DockerEnvironment = dockerInfo

	if !dockerInfo.Available {
		analysis.PotentialIssues = append(analysis.PotentialIssues,
			"当前环境 Docker 不可用，建议安装 Docker 以获得更好的构建环境隔离")
		return
	}

	profile := &docker.BuildEnvProfile{
		Language:       analysis.Language,
		RequiredJDK:    analysis.JavaVersion,
		RequiredNode:   analysis.NodeVersion,
		RequiredGo:     analysis.GoVersion,
		RequiredPython: analysis.PythonVersion,
		Framework:      analysis.Framework,
		BuildTool:      analysis.BuildTool,
	}

	recommendations := docker.RecommendImages(profile)
	analysis.ImageRecommendations = recommendations

	if len(recommendations) > 0 {
		best := recommendations[0]
		analysis.RecommendedImage = best.FullImage

		if best.Available {
			logger.L.Infof("[分析器] 推荐 Docker 镜像: %s (本地可用)", best.FullImage)
		} else {
			logger.L.Infof("[分析器] 推荐 Docker 镜像: %s (需要拉取)", best.FullImage)
			analysis.PotentialIssues = append(analysis.PotentialIssues,
				fmt.Sprintf("推荐镜像 %s 未在本地找到，构建前需要执行: %s", best.FullImage, best.PullCommand))
		}
	}
}

func (a *Analyzer) generateSummary(analysis *RepoAnalysis) {
	var parts []string

	typeMap := map[string]string{
		"frontend":  "前端项目",
		"backend":   "后端项目",
		"fullstack": "全栈项目",
		"static":    "静态网站",
	}
	langMap := map[string]string{
		"go":         "Go",
		"javascript": "JavaScript",
		"typescript": "TypeScript",
		"java":       "Java",
		"python":     "Python",
		"csharp":     "C#",
		"rust":       "Rust",
		"html":       "HTML",
	}

	typeName := typeMap[analysis.ProjectType]
	if typeName == "" {
		typeName = analysis.ProjectType
	}
	langName := langMap[analysis.Language]
	if langName == "" {
		langName = analysis.Language
	}

	parts = append(parts, fmt.Sprintf("这是一个%s，使用 %s 语言开发", typeName, langName))
	if analysis.Framework != "" {
		parts = append(parts, fmt.Sprintf("，基于 %s 框架", analysis.Framework))
	}
	parts = append(parts, fmt.Sprintf("。构建工具为 %s", analysis.BuildTool))

	if analysis.JavaVersion != "" {
		parts = append(parts, fmt.Sprintf("，需要 JDK %s", analysis.JavaVersion))
	}
	if analysis.NodeVersion != "" {
		parts = append(parts, fmt.Sprintf("，需要 Node.js %s", analysis.NodeVersion))
	}
	if analysis.GoVersion != "" {
		parts = append(parts, fmt.Sprintf("，需要 Go %s", analysis.GoVersion))
	}

	if analysis.Port != "" {
		parts = append(parts, fmt.Sprintf("，默认端口 %s", analysis.Port))
	}
	if analysis.Dockerfile {
		parts = append(parts, "，项目已包含 Dockerfile")
	}
	if analysis.DockerCompose {
		parts = append(parts, "，项目已包含 docker-compose 配置")
	}
	if len(analysis.SubProjects) > 0 {
		parts = append(parts, fmt.Sprintf("，包含 %d 个子项目", len(analysis.SubProjects)))
	}
	if analysis.MultiModule {
		parts = append(parts, "，多模块项目")
	}

	analysis.Summary = strings.Join(parts, "")

	if len(analysis.PotentialIssues) > 0 {
		analysis.Summary += fmt.Sprintf("\n\n⚠️ 注意事项：\n%s", strings.Join(analysis.PotentialIssues, "\n"))
	}
}

func extractPortFromCode(content, defaultPort string) string {
	portPatterns := []string{
		`:":%s"`,
		`:"%s"`,
		`= "%s"`,
		`= '%s'`,
		`:%s,`,
	}
	for _, p := range portPatterns {
		for port := 3000; port <= 9999; port++ {
			if strings.Contains(content, fmt.Sprintf(p, fmt.Sprintf("%d", port))) {
				return fmt.Sprintf("%d", port)
			}
		}
	}
	return defaultPort
}

func pkgJSONContent(content []byte) string {
	return string(content)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func detectFrameworksFromFiles(root string, frameworks []string, analysis *RepoAnalysis, lang string) {
	pattern := filepath.Join(root, "*.go")
	matches, _ := filepath.Glob(pattern)
	matches = append(matches, filepath.Join(root, "go.sum"))

	for _, f := range matches {
		content, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		c := string(content)
		for _, fw := range frameworks {
			if strings.Contains(c, fw) {
				analysis.Framework = fw
				return
			}
		}
	}
}

func extractJavaVersionFromPom(pomStr string) string {
	patterns := []string{
		`<maven.compiler.source>([^<]+)</maven.compiler.source>`,
		`<maven.compiler.target>([^<]+)</maven.compiler.target>`,
		`<java.version>([^<]+)</java.version>`,
		`<javaVersion>([^<]+)</javaVersion>`,
		`<source>([^<]+)</source>`,
		`<target>([^<]+)</target>`,
	}

	for _, pattern := range patterns {
		if match := extractFirstMatch(pomStr, pattern); match != "" {
			if strings.HasPrefix(match, "1.") {
				return strings.TrimPrefix(match, "1.")
			}
			return match
		}
	}
	return ""
}

func extractMavenCompilerPluginVersion(pomStr string) string {
	pattern := `<maven-compiler-plugin>(?:[\s\S]*?)<version>([^<]+)</version>`
	return extractFirstMatch(pomStr, pattern)
}

func extractPomModules(pomStr string) []string {
	pattern := `<module>([^<]+)</module>`
	matches := extractAllMatches(pomStr, pattern)
	return matches
}

func extractFirstMatch(content, pattern string) string {
	re := regexp.MustCompile(pattern)
	matches := re.FindStringSubmatch(content)
	if len(matches) >= 2 {
		return strings.TrimSpace(matches[1])
	}
	return ""
}

func extractAllMatches(content, pattern string) []string {
	re := regexp.MustCompile(pattern)
	matches := re.FindAllStringSubmatch(content, -1)
	var result []string
	for _, m := range matches {
		if len(m) >= 2 {
			result = append(result, strings.TrimSpace(m[1]))
		}
	}
	return result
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

func compareGradleJavaVersion(gradleStr, threshold string) int {
	pattern := `sourceCompatibility\s*=\s*['"]?(?:JavaVersion\.VERSION_)?([\d.]+)['"]?`
	version := extractFirstMatch(gradleStr, pattern)
	if version == "" {
		pattern = `targetCompatibility\s*=\s*['"]?(?:JavaVersion\.VERSION_)?([\d.]+)['"]?`
		version = extractFirstMatch(gradleStr, pattern)
	}
	if version == "" {
		return 0
	}
	return compareVersions(version, threshold)
}

func extractNodeVersionFromPackage(pkgStr string) string {
	var pkg map[string]interface{}
	if err := json.Unmarshal([]byte(pkgStr), &pkg); err != nil {
		return ""
	}
	if engines, ok := pkg["engines"].(map[string]interface{}); ok {
		if node, ok := engines["node"].(string); ok {
			return node
		}
	}
	return ""
}
