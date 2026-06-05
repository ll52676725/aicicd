// Package service 提供CI/CD系统的核心业务逻辑
// MiddlewareService 提供中间件（JDK、Redis、MySQL等）的环境检测、安装和管理功能
package service

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/cicd/cicd/internal/config"
	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/logger"
	sshclient "github.com/cicd/cicd/internal/pkg/ssh"
)

// JDKVersion JDK可用版本信息
type JDKVersion struct {
	Version      string `json:"version"`       // 版本号，如 17.0.9
	Distribution string `json:"distribution"`  // 发行版：temurin/corretto/zulu
	URL          string `json:"url"`          // 下载URL
	Checksum     string `json:"checksum"`     // 校验和
}

// RedisVersion Redis可用版本信息
type RedisVersion struct {
	Version  string `json:"version"`  // 版本号，如 7.2.5
	URL      string `json:"url"`      // 下载URL
	Checksum string `json:"checksum"` // 校验和
}

// MiddlewareVersionOption 中间件版本选项
type MiddlewareVersionOption struct {
	Version      string `json:"version"`       // 版本号
	Distribution string `json:"distribution"`  // 发行版（JDK专用）
	Name         string `json:"name"`          // 显示名称
	InstallPath  string `json:"install_path"`  // 建议安装路径
	Source       string `json:"source"`        // 来源：available(可用版本)/installed(已安装)
}

// MiddlewareService 中间件管理服务
// 提供中间件的检测、安装、卸载和版本管理功能
type MiddlewareService struct {
	installing sync.Map // 记录正在安装的中间件，key为中间件ID
}

// NewMiddlewareService 创建中间件管理服务实例
//
// 返回:
//   - *MiddlewareService: 中间件服务实例
func NewMiddlewareService() *MiddlewareService {
	svc := &MiddlewareService{}
	logger.L.Info("[中间件服务] 中间件管理服务已启动")
	return svc
}

// ==================== JDK 相关功能 ====================

// DetectJDK 检测系统中已安装的JDK环境
// 扫描常见的JDK安装路径和环境变量，返回所有找到的JDK版本
//
// 参数:
//   - serverID: 目标服务器ID，0表示检测本地
//
// 返回:
//   - []model.Middleware: 检测到的JDK列表
//   - error: 检测过程中的错误
func (s *MiddlewareService) DetectJDK(serverID uint) ([]model.Middleware, error) {
	logger.L.Infof("[中间件服务] 开始检测JDK环境: serverID=%d", serverID)

	var jdks []model.Middleware

	if serverID > 0 {
		// 远程检测
		server := &model.Server{}
		if err := model.DB.Where("id = ? AND type = ?", serverID, model.ServerTypeSSH).First(server).Error; err != nil {
			logger.L.Errorf("[中间件服务] 目标服务器不存在: serverID=%d, err=%v", serverID, err)
			return nil, fmt.Errorf("target server not found: %w", err)
		}

		ssh, err := s.getSSHClient(server)
		if err != nil {
			logger.L.Errorf("[中间件服务] SSH连接失败: err=%v", err)
			return nil, fmt.Errorf("ssh connect: %w", err)
		}
		defer ssh.Close()

		// 检测 java 命令
		if output, code, err := ssh.RunCommand("which java"); err == nil && code == 0 {
			javaPath := strings.TrimSpace(output)
			if javaPath != "" {
				// 获取版本
				if verOutput, verCode, verErr := ssh.RunCommand("java -version"); verErr == nil && verCode == 0 {
					version := s.parseJavaVersion(verOutput)
					if version != "" {
						installPath := filepath.Dir(filepath.Dir(javaPath))
						jdkInfo := model.JDKInfo{
							Architecture: "x64",
							JavaHome:     installPath,
						}
						infoJSON, _ := json.Marshal(jdkInfo)
						jdk := model.Middleware{
							ServerID:    serverID,
							Type:        model.MiddlewareTypeJDK,
							Name:        fmt.Sprintf("JDK %s", version),
							Version:     version,
							InstallPath: installPath,
							SourceType:  "system",
							Status:      model.MiddlewareStatusReferenced,
							Environment: string(infoJSON),
							Remark:      fmt.Sprintf("从服务器 %s PATH检测到", server.Name),
						}
						jdks = append(jdks, jdk)
					}
				}
			}
		}

		// 扫描常见安装目录
		commonPaths := []string{"/usr/lib/jvm", "/usr/java", "/opt/jdk", "/opt/java"}
		for _, path := range commonPaths {
			if listOutput, code, err := ssh.RunCommand(fmt.Sprintf("ls -d %s/*/bin/java 2>/dev/null | head -5", path)); err == nil && code == 0 {
				lines := strings.Split(strings.TrimSpace(listOutput), "\n")
				for _, line := range lines {
					line = strings.TrimSpace(line)
					if line != "" {
						installPath := filepath.Dir(filepath.Dir(line))
						jdkInfo := model.JDKInfo{
							Architecture: "x64",
							JavaHome:     installPath,
						}
						infoJSON, _ := json.Marshal(jdkInfo)
						jdk := model.Middleware{
							ServerID:    serverID,
							Type:        model.MiddlewareTypeJDK,
							Name:        fmt.Sprintf("JDK (%s)", filepath.Base(installPath)),
							Version:     "unknown",
							InstallPath: installPath,
							SourceType:  "system",
							Status:      model.MiddlewareStatusReferenced,
							Environment: string(infoJSON),
							Remark:      fmt.Sprintf("从服务器 %s 常见目录检测到", server.Name),
						}
						jdks = append(jdks, jdk)
					}
				}
			}
		}
	} else {
		// 本地检测
		foundPaths := make(map[string]bool)

		// 1. 从 PATH 环境变量检测
		if javaHome := os.Getenv("JAVA_HOME"); javaHome != "" {
			logger.L.Infof("[中间件服务] 检测到 JAVA_HOME: %s", javaHome)
			if jdk, err := s.checkJDKPath(javaHome); err == nil {
				if !foundPaths[jdk.InstallPath] {
					jdk.SourceType = "system"
					jdk.Status = model.MiddlewareStatusReferenced
					jdk.Remark = "从 JAVA_HOME 环境变量检测到"
					jdks = append(jdks, *jdk)
					foundPaths[jdk.InstallPath] = true
				}
			}
		}

		// 2. 从 java 命令所在路径检测
		if javaPath, err := exec.LookPath("java"); err == nil {
			logger.L.Infof("[中间件服务] 检测到 java 命令路径: %s", javaPath)
			javaHome := filepath.Dir(filepath.Dir(javaPath))
			if jdk, err := s.checkJDKPath(javaHome); err == nil {
				if !foundPaths[jdk.InstallPath] {
					jdk.SourceType = "system"
					jdk.Status = model.MiddlewareStatusReferenced
					jdk.Remark = "从系统 PATH 检测到"
					jdks = append(jdks, *jdk)
					foundPaths[jdk.InstallPath] = true
				}
			}
		}

		// 3. 扫描常见的JDK安装目录
		commonPaths := s.getCommonJDKPaths()
		for _, path := range commonPaths {
			if _, err := os.Stat(path); err == nil {
				if jdk, err := s.checkJDKPath(path); err == nil {
					if !foundPaths[jdk.InstallPath] {
						jdk.SourceType = "system"
						jdk.Status = model.MiddlewareStatusReferenced
						jdk.Remark = "从常见安装目录检测到"
						jdks = append(jdks, *jdk)
						foundPaths[jdk.InstallPath] = true
					}
				}
			}
		}
	}

	logger.L.Infof("[中间件服务] JDK环境检测完成，共找到 %d 个JDK", len(jdks))
	return jdks, nil
}

// checkJDKPath 检查指定路径是否为有效的JDK安装目录
// 并获取JDK版本信息
//
// 参数:
//   - path: 待检查的路径
//
// 返回:
//   - *model.Middleware: JDK信息
//   - error: 检查失败时返回错误
func (s *MiddlewareService) checkJDKPath(path string) (*model.Middleware, error) {
	javaExe := "java"
	if runtime.GOOS == "windows" {
		javaExe = "java.exe"
	}

	javaBin := filepath.Join(path, "bin", javaExe)
	if _, err := os.Stat(javaBin); err != nil {
		return nil, fmt.Errorf("java executable not found at %s", javaBin)
	}

	// 执行 java -version 获取版本信息
	cmd := exec.Command(javaBin, "-version")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("execute java -version failed: %w", err)
	}

	// 解析版本信息
	version := s.parseJavaVersion(string(output))
	if version == "" {
		version = "unknown"
	}

	// 构建JDK信息
	jdkInfo := model.JDKInfo{
		Architecture: runtime.GOARCH,
		Distribution: s.detectJDKDistribution(path),
		JavaHome:     path,
	}
	infoJSON, _ := json.Marshal(jdkInfo)

	middleware := &model.Middleware{
		Type:        model.MiddlewareTypeJDK,
		Name:        fmt.Sprintf("JDK %s", version),
		Version:     version,
		InstallPath: path,
		Environment: string(infoJSON),
	}

	return middleware, nil
}

// parseJavaVersion 解析 java -version 的输出
// 提取版本号信息
func (s *MiddlewareService) parseJavaVersion(output string) string {
	// 典型输出格式:
	// openjdk version "17.0.9" 2023-10-17
	// OpenJDK Runtime Environment Temurin-17.0.9+9 (build 17.0.9+9)
	// OpenJDK 64-Bit Server VM Temurin-17.0.9+9 (build 17.0.9+9, mixed mode, sharing)

	lines := strings.Split(output, "\n")
	for _, line := range lines {
		if strings.Contains(line, "version") {
			// 提取引号中的版本号
			start := strings.Index(line, "\"")
			end := strings.LastIndex(line, "\"")
			if start > 0 && end > start {
				version := line[start+1 : end]
				// 可能包含 LTS 等信息，取主要版本部分
				parts := strings.Fields(version)
				return parts[0]
			}
		}
	}
	return ""
}

// detectJDKDistribution 检测JDK发行版
func (s *MiddlewareService) detectJDKDistribution(path string) string {
	// 检查 release 文件
	releaseFile := filepath.Join(path, "release")
	if data, err := os.ReadFile(releaseFile); err == nil {
		content := string(data)
		if strings.Contains(content, "Temurin") || strings.Contains(content, "Adoptium") {
			return "temurin"
		}
		if strings.Contains(content, "Corretto") {
			return "corretto"
		}
		if strings.Contains(content, "Zulu") {
			return "zulu"
		}
		if strings.Contains(content, "Oracle") {
			return "oracle"
		}
	}
	return "unknown"
}

// getCommonJDKPaths 获取常见的JDK安装路径
// 根据操作系统返回不同的路径列表
func (s *MiddlewareService) getCommonJDKPaths() []string {
	var paths []string

	if runtime.GOOS == "windows" {
		// Windows 常见路径
		paths = []string{
			`C:\Program Files\Java\jdk-17`,
			`C:\Program Files\Java\jdk-11`,
			`C:\Program Files\Java\jdk-8`,
			`C:\Program Files\Eclipse Adoptium\jdk-17`,
			`C:\Program Files\Eclipse Adoptium\jdk-11`,
			`C:\Program Files\Amazon Corretto\jdk-17`,
			`C:\Program Files\Amazon Corretto\jdk-11`,
		}
		// 扫描 C:\Program Files\Java 目录
		if entries, err := os.ReadDir(`C:\Program Files\Java`); err == nil {
			for _, entry := range entries {
				if entry.IsDir() && (strings.HasPrefix(entry.Name(), "jdk") || strings.HasPrefix(entry.Name(), "jre")) {
					paths = append(paths, filepath.Join(`C:\Program Files\Java`, entry.Name()))
				}
			}
		}
	} else if runtime.GOOS == "darwin" {
		// macOS 常见路径
		paths = []string{
			"/Library/Java/JavaVirtualMachines/jdk-17.jdk/Contents/Home",
			"/Library/Java/JavaVirtualMachines/jdk-11.jdk/Contents/Home",
			"/Library/Java/JavaVirtualMachines/jdk1.8.0_291.jdk/Contents/Home",
		}
		// 扫描 /Library/Java/JavaVirtualMachines 目录
		if entries, err := os.ReadDir("/Library/Java/JavaVirtualMachines"); err == nil {
			for _, entry := range entries {
				if entry.IsDir() && strings.HasSuffix(entry.Name(), ".jdk") {
					paths = append(paths, filepath.Join("/Library/Java/JavaVirtualMachines", entry.Name(), "Contents/Home"))
				}
			}
		}
	} else {
		// Linux 常见路径
		paths = []string{
			"/usr/lib/jvm/java-17-openjdk-amd64",
			"/usr/lib/jvm/java-11-openjdk-amd64",
			"/usr/lib/jvm/java-8-openjdk-amd64",
			"/usr/java/jdk-17",
			"/opt/jdk-17",
		}
		// 扫描 /usr/lib/jvm 目录
		if entries, err := os.ReadDir("/usr/lib/jvm"); err == nil {
			for _, entry := range entries {
				if entry.IsDir() {
					paths = append(paths, filepath.Join("/usr/lib/jvm", entry.Name()))
				}
			}
		}
	}

	return paths
}

// GetAvailableJDKVersions 获取可安装的JDK版本列表
// 返回支持的JDK版本信息
//
// 返回:
//   - []JDKVersion: 可用JDK版本列表
func (s *MiddlewareService) GetAvailableJDKVersions() []JDKVersion {
	// 根据操作系统和架构提供不同的下载链接
	osType := runtime.GOOS
	arch := runtime.GOARCH

	// 将 Go 的架构名称映射为下载链接使用的架构名称
	if arch == "amd64" {
		arch = "x64"
	}

	versions := []JDKVersion{
		{
			Version:      "17.0.9",
			Distribution: "temurin",
			URL:          s.getJDKDownloadURL("temurin", "17.0.9", osType, arch),
		},
		{
			Version:      "11.0.21",
			Distribution: "temurin",
			URL:          s.getJDKDownloadURL("temurin", "11.0.21", osType, arch),
		},
		{
			Version:      "21.0.1",
			Distribution: "temurin",
			URL:          s.getJDKDownloadURL("temurin", "21.0.1", osType, arch),
		},
		{
			Version:      "8.0.392",
			Distribution: "temurin",
			URL:          s.getJDKDownloadURL("temurin", "8.0.392", osType, arch),
		},
	}

	return versions
}

// getJDKDownloadURL 获取JDK下载链接
func (s *MiddlewareService) getJDKDownloadURL(distribution, version, osType, arch string) string {
	// Eclipse Temurin 下载链接格式示例
	// https://github.com/adoptium/temurin17-binaries/releases/download/jdk-17.0.9%2B9/OpenJDK17U-jdk_x64_windows_hotspot_17.0.9_9.zip

	majorVersion := strings.Split(version, ".")[0]
	if majorVersion == "8" {
		return fmt.Sprintf("https://github.com/adoptium/temurin8-binaries/releases/download/jdk8u392-b08/OpenJDK8U-jdk_%s_%s_hotspot_8u392b08.%s",
			arch, osType, s.getArchiveExt(osType))
	}

	return fmt.Sprintf("https://github.com/adoptium/temurin%s-binaries/releases/download/jdk-%s%%2B9/OpenJDK%sU-jdk_%s_%s_hotspot_%s_9.%s",
		majorVersion, version, majorVersion, arch, osType, strings.ReplaceAll(version, ".", "_"), s.getArchiveExt(osType))
}

// getArchiveExt 根据操作系统获取归档文件扩展名
func (s *MiddlewareService) getArchiveExt(osType string) string {
	if osType == "windows" {
		return "zip"
	}
	return "tar.gz"
}

// InstallJDK 安装指定版本的JDK
//
// 参数:
//   - version: JDK版本信息
//   - installPath: 安装路径，为空则使用默认路径
//   - serverID: 目标服务器ID，0表示安装到本地
//
// 返回:
//   - *model.Middleware: 创建的中间件记录
//   - error: 安装失败时返回错误
func (s *MiddlewareService) InstallJDK(version JDKVersion, installPath string, serverID uint) (*model.Middleware, error) {
	logger.L.Infof("[中间件服务] 开始安装JDK: version=%s, distribution=%s, serverID=%d", version.Version, version.Distribution, serverID)

	// 1. 获取目标服务器信息
	var server *model.Server
	if serverID > 0 {
		server = &model.Server{}
		if err := model.DB.Where("id = ? AND type = ?", serverID, model.ServerTypeSSH).First(server).Error; err != nil {
			logger.L.Errorf("[中间件服务] 目标服务器不存在: serverID=%d, err=%v", serverID, err)
			return nil, fmt.Errorf("target server not found: %w", err)
		}
		if server.Status != 1 {
			logger.L.Errorf("[中间件服务] 目标服务器已禁用: serverID=%d", serverID)
			return nil, fmt.Errorf("target server is disabled")
		}
	}

	// 2. 创建安装记录
	if installPath == "" {
		if serverID > 0 {
			installPath = fmt.Sprintf("/opt/middlewares/jdk/%s-%s", version.Distribution, version.Version)
		} else {
			installPath = filepath.Join(config.GlobalConfig.Storage.Artifacts, "middlewares", "jdk",
				fmt.Sprintf("%s-%s", version.Distribution, version.Version))
		}
	}

	middleware := &model.Middleware{
		ServerID:    serverID,
		Type:        model.MiddlewareTypeJDK,
		Name:        fmt.Sprintf("JDK %s", version.Version),
		Version:     version.Version,
		Status:      model.MiddlewareStatusInstalling,
		InstallPath: installPath,
		SourceType:  "auto",
		SourceURL:   version.URL,
	}

	if server != nil {
		middleware.Remark = fmt.Sprintf("安装到服务器: %s (%s:%d)", server.Name, server.Host, server.Port)
	}

	jdkInfo := model.JDKInfo{
		Architecture: runtime.GOARCH,
		Distribution: version.Distribution,
		JavaHome:     installPath,
	}
	infoJSON, _ := json.Marshal(jdkInfo)
	middleware.Environment = string(infoJSON)

	if err := model.DB.Create(middleware).Error; err != nil {
		logger.L.Errorf("[中间件服务] 创建JDK安装记录失败: %v", err)
		return nil, fmt.Errorf("create middleware record: %w", err)
	}

	// 3. 记录正在安装
	s.installing.Store(middleware.ID, true)

	// 4. 异步执行安装
	go s.installJDKAsync(middleware.ID, version, installPath, server)

	logger.L.Infof("[中间件服务] JDK安装任务已启动: middlewareID=%d, serverID=%d", middleware.ID, serverID)
	return middleware, nil
}

// installJDKAsync 异步执行JDK安装
// 参数server: 目标服务器信息，nil表示安装到本地
func (s *MiddlewareService) installJDKAsync(middlewareID uint, version JDKVersion, installPath string, server *model.Server) {
	defer s.installing.Delete(middlewareID)

	logID := middlewareID
	if server != nil {
		s.appendLog(logID, "system", fmt.Sprintf("🌐 目标服务器: %s (%s:%d)", server.Name, server.Host, server.Port))
	}
	s.appendLog(logID, "system", fmt.Sprintf("🚀 开始安装 JDK %s (%s)", version.Version, version.Distribution))
	s.appendLog(logID, "system", fmt.Sprintf("📥 下载地址: %s", version.URL))

	var ssh *sshclient.Client
	var err error

	// 1. 建立SSH连接（远程安装时）
	if server != nil {
		s.appendLog(logID, "system", "🔌 正在建立SSH连接...")
		ssh, err = s.getSSHClient(server)
		if err != nil {
			logger.L.Errorf("[中间件服务] SSH连接失败: server=%s, err=%v", server.Host, err)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ SSH连接失败: %v", err))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
		defer ssh.Close()
		s.appendLog(logID, "system", "✅ SSH连接成功")
	}

	// 2. 创建安装目录
	s.appendLog(logID, "system", "📁 正在创建安装目录...")
	if ssh != nil {
		if _, code, err := ssh.RunCommand(fmt.Sprintf("mkdir -p %s", installPath)); err != nil || code != 0 {
			logger.L.Errorf("[中间件服务] 远程创建安装目录失败: path=%s, err=%v, code=%d", installPath, err, code)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 创建安装目录失败: %v", err))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
	} else {
		if err := os.MkdirAll(installPath, 0755); err != nil {
			logger.L.Errorf("[中间件服务] 创建安装目录失败: path=%s, err=%v", installPath, err)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 创建安装目录失败: %v", err))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
	}
	s.appendLog(logID, "system", "✅ 安装目录创建完成")

	// 3. 下载JDK
	s.appendLog(logID, "system", "📥 正在下载JDK...")
	archiveExt := s.getArchiveExt(runtime.GOOS)
	if ssh != nil {
		archiveExt = "tar.gz" // 远程服务器默认Linux
	}
	downloadPath := filepath.Join(os.TempDir(), fmt.Sprintf("jdk-%s.%s", version.Version, archiveExt))
	if err := s.downloadFile(version.URL, downloadPath); err != nil {
		logger.L.Errorf("[中间件服务] 下载JDK失败: %v", err)
		s.appendLog(logID, "stderr", fmt.Sprintf("❌ 下载失败: %v", err))
		s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
		return
	}
	defer os.Remove(downloadPath)
	s.appendLog(logID, "system", "✅ 下载完成")

	// 4. 解压安装
	s.appendLog(logID, "system", "📦 正在解压安装...")
	if ssh != nil {
		// 远程安装：上传文件后解压
		remoteArchive := fmt.Sprintf("/tmp/jdk-%s.%s", version.Version, archiveExt)
		s.appendLog(logID, "system", "📤 正在上传到远程服务器...")
		if err := ssh.UploadFile(downloadPath, remoteArchive); err != nil {
			logger.L.Errorf("[中间件服务] 上传JDK到远程服务器失败: err=%v", err)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 上传失败: %v", err))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
		s.appendLog(logID, "system", "✅ 上传完成")

		// 远程解压
		s.appendLog(logID, "system", "🔧 正在远程解压...")
		extractCmd := fmt.Sprintf("tar -xzf %s -C %s --strip-components=1", remoteArchive, installPath)
		if _, code, err := ssh.RunCommand(extractCmd); err != nil || code != 0 {
			logger.L.Errorf("[中间件服务] 远程解压失败: err=%v, code=%d", err, code)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 远程解压失败: %v", err))
			ssh.RunCommand(fmt.Sprintf("rm -f %s", remoteArchive))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
		// 清理远程临时文件
		ssh.RunCommand(fmt.Sprintf("rm -f %s", remoteArchive))
		s.appendLog(logID, "system", "✅ 远程解压完成")
	} else {
		// 本地安装
		if err := s.extractArchive(downloadPath, installPath); err != nil {
			logger.L.Errorf("[中间件服务] 解压JDK失败: %v", err)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 解压失败: %v", err))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
	}
	s.appendLog(logID, "system", "✅ 解压完成")

	// 5. 验证安装
	s.appendLog(logID, "system", "🔍 验证安装...")
	if ssh != nil {
		// 远程验证
		verifyCmd := fmt.Sprintf("%s/bin/java -version", installPath)
		output, code, err := ssh.RunCommand(verifyCmd)
		if err != nil || code != 0 {
			logger.L.Errorf("[中间件服务] 远程JDK验证失败: output=%s, code=%d, err=%v", output, code, err)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 验证失败: %v", err))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
		s.appendLog(logID, "system", fmt.Sprintf("✅ 验证成功: %s", strings.Split(strings.TrimSpace(output), "\n")[0]))
	} else {
		// 本地验证
		if jdk, err := s.checkJDKPath(installPath); err != nil {
			logger.L.Errorf("[中间件服务] JDK安装验证失败: %v", err)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 验证失败: %v", err))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		} else {
			s.appendLog(logID, "system", fmt.Sprintf("✅ 验证成功: %s", jdk.Name))
		}
	}

	// 6. 更新状态为已安装
	s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusInstalled, installPath)
	s.appendLog(logID, "system", fmt.Sprintf("🎉 JDK %s 安装完成！", version.Version))

	logger.L.Infof("[中间件服务] JDK安装完成: middlewareID=%d, version=%s, serverID=%d", middlewareID, version.Version, s.getServerID(server))
}

// downloadFile 下载文件
func (s *MiddlewareService) downloadFile(url, destPath string) error {
	resp, err := http.Get(url)
	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed with status: %d", resp.StatusCode)
	}

	out, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	defer out.Close()

	_, err = io.Copy(out, resp.Body)
	if err != nil {
		return fmt.Errorf("write file: %w", err)
	}

	return nil
}

// extractArchive 解压归档文件
func (s *MiddlewareService) extractArchive(archivePath, destDir string) error {
	if strings.HasSuffix(archivePath, ".zip") {
		return s.extractZip(archivePath, destDir)
	}
	return s.extractTarGz(archivePath, destDir)
}

// extractZip 解压 ZIP 文件
func (s *MiddlewareService) extractZip(archivePath, destDir string) error {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		fpath := filepath.Join(destDir, f.Name)

		if f.FileInfo().IsDir() {
			os.MkdirAll(fpath, 0755)
			continue
		}

		if err := os.MkdirAll(filepath.Dir(fpath), 0755); err != nil {
			return err
		}

		srcFile, err := f.Open()
		if err != nil {
			return err
		}

		dstFile, err := os.Create(fpath)
		if err != nil {
			srcFile.Close()
			return err
		}

		_, err = io.Copy(dstFile, srcFile)
		srcFile.Close()
		dstFile.Close()

		if err != nil {
			return err
		}

		// 设置执行权限
		os.Chmod(fpath, 0755)
	}

	return nil
}

// extractTarGz 解压 tar.gz 文件
func (s *MiddlewareService) extractTarGz(archivePath, destDir string) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()

	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gzipReader.Close()

	tarReader := tar.NewReader(gzipReader)

	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		fpath := filepath.Join(destDir, header.Name)

		switch header.Typeflag {
		case tar.TypeDir:
			os.MkdirAll(fpath, 0755)
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(fpath), 0755); err != nil {
				return err
			}

			dstFile, err := os.Create(fpath)
			if err != nil {
				return err
			}

			_, err = io.Copy(dstFile, tarReader)
			dstFile.Close()

			if err != nil {
				return err
			}

			os.Chmod(fpath, 0755)
		}
	}

	return nil
}

// updateMiddlewareStatus 更新中间件状态
func (s *MiddlewareService) updateMiddlewareStatus(id uint, status, installPath string) {
	updates := map[string]interface{}{
		"status": status,
	}
	if installPath != "" {
		updates["install_path"] = installPath
	}
	model.DB.Model(&model.Middleware{}).Where("id = ?", id).Updates(updates)
}

// appendLog 添加安装日志
func (s *MiddlewareService) appendLog(middlewareID uint, logType, content string) {
	log := &model.MiddlewareInstallLog{
		MiddlewareID: middlewareID,
		LogType:      logType,
		Content:      content,
	}
	model.DB.Create(log)
}

// ==================== 通用中间件功能 ====================

// GetMiddlewareVersionOptions 获取中间件版本选项列表
// 汇总可安装版本和已安装版本，供手动添加时选择
//
// 参数:
//   - mwType: 中间件类型
//   - serverID: 目标服务器ID
//
// 返回:
//   - []MiddlewareVersionOption: 版本选项列表
func (s *MiddlewareService) GetMiddlewareVersionOptions(mwType string, serverID uint) []MiddlewareVersionOption {
	versionMap := make(map[string]MiddlewareVersionOption)

	// 1. 从可安装版本中获取
	if mwType == model.MiddlewareTypeJDK {
		jdks := s.GetAvailableJDKVersions()
		for _, jdk := range jdks {
			key := jdk.Version + "-" + jdk.Distribution
			versionMap[key] = MiddlewareVersionOption{
				Version:      jdk.Version,
				Distribution: jdk.Distribution,
				Name:         fmt.Sprintf("JDK %s (%s)", jdk.Version, jdk.Distribution),
				InstallPath:  fmt.Sprintf("/opt/middlewares/jdk/%s-%s", jdk.Distribution, jdk.Version),
				Source:       "available",
			}
		}
	} else if mwType == model.MiddlewareTypeRedis {
		redises := s.GetAvailableRedisVersions()
		for _, redis := range redises {
			versionMap[redis.Version] = MiddlewareVersionOption{
				Version:     redis.Version,
				Name:        fmt.Sprintf("Redis %s", redis.Version),
				InstallPath: fmt.Sprintf("/opt/middlewares/redis/%s", redis.Version),
				Source:      "available",
			}
		}
	}

	// 2. 从已安装的中间件中获取（补充）
	var installed []model.Middleware
	db := model.DB.Model(&model.Middleware{}).Where("type = ?", mwType)
	if serverID > 0 {
		db = db.Where("server_id = ?", serverID)
	}
	if err := db.Find(&installed).Error; err != nil {
		logger.L.Errorf("[中间件服务] 查询已安装中间件失败: %v", err)
	}

	for _, item := range installed {
		key := item.Version
		if mwType == model.MiddlewareTypeJDK {
			// 解析JDK的distribution
			var jdkInfo model.JDKInfo
			if item.Environment != "" {
				json.Unmarshal([]byte(item.Environment), &jdkInfo)
			}
			key = item.Version + "-" + jdkInfo.Distribution
		}

		// 如果已存在，保留available来源；不存在则添加installed来源
		if _, exists := versionMap[key]; !exists {
			option := MiddlewareVersionOption{
				Version:     item.Version,
				Name:        item.Name,
				InstallPath: item.InstallPath,
				Source:      "installed",
			}
			if mwType == model.MiddlewareTypeJDK {
				var jdkInfo model.JDKInfo
				if item.Environment != "" {
					json.Unmarshal([]byte(item.Environment), &jdkInfo)
				}
				option.Distribution = jdkInfo.Distribution
			}
			versionMap[key] = option
		}
	}

	// 转换为列表
	result := make([]MiddlewareVersionOption, 0, len(versionMap))
	for _, v := range versionMap {
		result = append(result, v)
	}

	return result
}

// ListMiddlewares 获取中间件列表
//
// 参数:
//   - mwType: 中间件类型，为空则获取所有类型
//
// 返回:
//   - []model.Middleware: 中间件列表
//   - error: 查询失败时返回错误
func (s *MiddlewareService) ListMiddlewares(mwType string) ([]model.Middleware, error) {
	var middlewares []model.Middleware

	db := model.DB.Model(&model.Middleware{})
	if mwType != "" {
		db = db.Where("type = ?", mwType)
	}

	if err := db.Order("id DESC").Find(&middlewares).Error; err != nil {
		return nil, fmt.Errorf("query middlewares: %w", err)
	}

	return middlewares, nil
}

// GetMiddleware 获取单个中间件详情
func (s *MiddlewareService) GetMiddleware(id uint) (*model.Middleware, error) {
	var middleware model.Middleware
	if err := model.DB.First(&middleware, id).Error; err != nil {
		return nil, fmt.Errorf("middleware not found: %w", err)
	}
	return &middleware, nil
}

// GetInstallLogs 获取安装日志
func (s *MiddlewareService) GetInstallLogs(middlewareID uint) ([]model.MiddlewareInstallLog, error) {
	var logs []model.MiddlewareInstallLog
	if err := model.DB.Where("middleware_id = ?", middlewareID).Order("id ASC").Find(&logs).Error; err != nil {
		return nil, fmt.Errorf("query logs: %w", err)
	}
	return logs, nil
}

// SaveDetectedMiddleware 保存检测到的中间件到数据库
// 如果已存在相同路径的中间件则跳过
//
// 参数:
//   - middleware: 中间件信息
//
// 返回:
//   - *model.Middleware: 保存的中间件记录
//   - bool: 是否为新创建的记录
func (s *MiddlewareService) SaveDetectedMiddleware(middleware *model.Middleware) (*model.Middleware, bool) {
	// 检查是否已存在相同路径的中间件
	var existing model.Middleware
	if err := model.DB.Where("install_path = ?", middleware.InstallPath).First(&existing).Error; err == nil {
		logger.L.Infof("[中间件服务] 中间件已存在，跳过保存: path=%s", middleware.InstallPath)
		return &existing, false
	}

	// 保存到数据库
	if err := model.DB.Create(middleware).Error; err != nil {
		logger.L.Errorf("[中间件服务] 保存中间件失败: %v", err)
		return nil, false
	}

	logger.L.Infof("[中间件服务] 中间件已保存: id=%d, name=%s, path=%s", middleware.ID, middleware.Name, middleware.InstallPath)
	return middleware, true
}

// DeleteMiddleware 删除中间件
func (s *MiddlewareService) DeleteMiddleware(id uint) error {
	var middleware model.Middleware
	if err := model.DB.First(&middleware, id).Error; err != nil {
		return fmt.Errorf("middleware not found: %w", err)
	}

	// 删除安装目录（仅删除自动安装的）
	if middleware.SourceType == "auto" && middleware.InstallPath != "" {
		if err := os.RemoveAll(middleware.InstallPath); err != nil {
			logger.L.Warnf("[中间件服务] 删除安装目录失败: path=%s, err=%v", middleware.InstallPath, err)
		}
	}

	// 删除日志
	model.DB.Where("middleware_id = ?", id).Delete(&model.MiddlewareInstallLog{})

	// 删除记录
	model.DB.Delete(&middleware)

	logger.L.Infof("[中间件服务] 中间件已删除: id=%d, name=%s", id, middleware.Name)
	return nil
}

// SetDefaultMiddleware 设置默认版本
func (s *MiddlewareService) SetDefaultMiddleware(id uint) error {
	var middleware model.Middleware
	if err := model.DB.First(&middleware, id).Error; err != nil {
		return fmt.Errorf("middleware not found: %w", err)
	}

	// 取消同类型其他中间件的默认状态
	model.DB.Model(&model.Middleware{}).
		Where("type = ?", middleware.Type).
		Update("is_default", false)

	// 设置为默认
	model.DB.Model(&middleware).Update("is_default", true)

	logger.L.Infof("[中间件服务] 已设置为默认版本: id=%d, name=%s", id, middleware.Name)
	return nil
}

// ==================== SSH 远程执行辅助方法 ====================

// getSSHClient 根据服务器信息创建SSH客户端
//
// 参数:
//   - server: 服务器信息
//
// 返回:
//   - *sshclient.Client: SSH客户端实例
//   - error: 连接失败时返回错误
func (s *MiddlewareService) getSSHClient(server *model.Server) (*sshclient.Client, error) {
	if server == nil {
		return nil, fmt.Errorf("server info is nil")
	}

	cfg := sshclient.SSHConfig{
		Host:     server.Host,
		Port:     server.Port,
		Username: server.Username,
		Password: server.Password,
		KeyPath:  server.KeyPath,
	}

	logger.L.Infof("[中间件服务] 正在建立SSH连接: host=%s:%d, user=%s", server.Host, server.Port, server.Username)
	return sshclient.NewClient(cfg)
}

// getServerID 获取服务器ID，处理nil情况
func (s *MiddlewareService) getServerID(server *model.Server) uint {
	if server == nil {
		return 0
	}
	return server.ID
}

// ==================== Redis 相关功能 ====================

// GetAvailableRedisVersions 获取可安装的Redis版本列表
// 返回支持的Redis版本信息
//
// 返回:
//   - []RedisVersion: 可用Redis版本列表
func (s *MiddlewareService) GetAvailableRedisVersions() []RedisVersion {
	versions := []RedisVersion{
		{
			Version: "7.2.5",
			URL:     "https://download.redis.io/releases/redis-7.2.5.tar.gz",
		},
		{
			Version: "7.0.15",
			URL:     "https://download.redis.io/releases/redis-7.0.15.tar.gz",
		},
		{
			Version: "6.2.14",
			URL:     "https://download.redis.io/releases/redis-6.2.14.tar.gz",
		},
		{
			Version: "5.0.14",
			URL:     "https://download.redis.io/releases/redis-5.0.14.tar.gz",
		},
	}

	return versions
}

// DetectRedis 检测系统中已安装的Redis环境
// 扫描常见的Redis安装路径，返回所有找到的Redis版本
//
// 参数:
//   - serverID: 目标服务器ID，0表示检测本地
//
// 返回:
//   - []model.Middleware: 检测到的Redis列表
//   - error: 检测过程中的错误
func (s *MiddlewareService) DetectRedis(serverID uint) ([]model.Middleware, error) {
	logger.L.Infof("[中间件服务] 开始检测Redis环境: serverID=%d", serverID)

	var redises []model.Middleware

	if serverID > 0 {
		// 远程检测
		server := &model.Server{}
		if err := model.DB.Where("id = ? AND type = ?", serverID, model.ServerTypeSSH).First(server).Error; err != nil {
			logger.L.Errorf("[中间件服务] 目标服务器不存在: serverID=%d, err=%v", serverID, err)
			return nil, fmt.Errorf("target server not found: %w", err)
		}

		ssh, err := s.getSSHClient(server)
		if err != nil {
			logger.L.Errorf("[中间件服务] SSH连接失败: err=%v", err)
			return nil, fmt.Errorf("ssh connect: %w", err)
		}
		defer ssh.Close()

		// 检测redis-server命令
		if output, code, err := ssh.RunCommand("which redis-server"); err == nil && code == 0 {
			redisPath := strings.TrimSpace(output)
			if redisPath != "" {
				// 获取版本
				if verOutput, verCode, verErr := ssh.RunCommand("redis-server --version"); verErr == nil && verCode == 0 {
					version := s.parseRedisVersion(verOutput)
					if version != "" {
						installPath := filepath.Dir(filepath.Dir(redisPath))
						redis := model.Middleware{
							ServerID:    serverID,
							Type:        model.MiddlewareTypeRedis,
							Name:        fmt.Sprintf("Redis %s", version),
							Version:     version,
							InstallPath: installPath,
							SourceType:  "system",
							Status:      model.MiddlewareStatusReferenced,
							Remark:      fmt.Sprintf("从服务器 %s PATH检测到", server.Name),
						}
						redises = append(redises, redis)
					}
				}
			}
		}

		// 扫描常见安装目录
		commonPaths := []string{"/usr/local/redis", "/opt/redis", "/etc/redis"}
		for _, path := range commonPaths {
			if _, code, err := ssh.RunCommand(fmt.Sprintf("ls %s/bin/redis-server 2>/dev/null", path)); err == nil && code == 0 {
				redisInfo := model.RedisInfo{
					Port: 6379,
				}
				infoJSON, _ := json.Marshal(redisInfo)
				redis := model.Middleware{
					ServerID:    serverID,
					Type:        model.MiddlewareTypeRedis,
					Name:        fmt.Sprintf("Redis (%s)", path),
					Version:     "unknown",
					InstallPath: path,
					SourceType:  "system",
					Status:      model.MiddlewareStatusReferenced,
					Environment: string(infoJSON),
					Remark:      fmt.Sprintf("从服务器 %s 常见目录检测到", server.Name),
				}
				redises = append(redises, redis)
			}
		}
	} else {
		// 本地检测
		// 1. 从 PATH 环境变量检测
		if redisPath, err := exec.LookPath("redis-server"); err == nil {
			logger.L.Infof("[中间件服务] 检测到 redis-server 命令路径: %s", redisPath)
			if redis, err := s.checkRedisPath(filepath.Dir(filepath.Dir(redisPath))); err == nil {
				redis.SourceType = "system"
				redis.Status = model.MiddlewareStatusReferenced
				redis.Remark = "从系统 PATH 检测到"
				redises = append(redises, *redis)
			}
		}

		// 2. 扫描常见的Redis安装目录
		commonPaths := []string{"/usr/local/redis", "/opt/redis", "/etc/redis"}
		for _, path := range commonPaths {
			if _, err := os.Stat(path); err == nil {
				if redis, err := s.checkRedisPath(path); err == nil {
					redis.SourceType = "system"
					redis.Status = model.MiddlewareStatusReferenced
					redis.Remark = "从常见安装目录检测到"
					redises = append(redises, *redis)
				}
			}
		}
	}

	logger.L.Infof("[中间件服务] Redis环境检测完成，共找到 %d 个Redis", len(redises))
	return redises, nil
}

// checkRedisPath 检查指定路径是否为有效的Redis安装目录
func (s *MiddlewareService) checkRedisPath(path string) (*model.Middleware, error) {
	redisServer := filepath.Join(path, "bin", "redis-server")
	if _, err := os.Stat(redisServer); err != nil {
		return nil, fmt.Errorf("redis-server not found at %s", redisServer)
	}

	// 执行 redis-server --version 获取版本信息
	cmd := exec.Command(redisServer, "--version")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("execute redis-server --version failed: %w", err)
	}

	version := s.parseRedisVersion(string(output))
	if version == "" {
		version = "unknown"
	}

	redisInfo := model.RedisInfo{
		Port: 6379,
	}
	infoJSON, _ := json.Marshal(redisInfo)

	middleware := &model.Middleware{
		Type:        model.MiddlewareTypeRedis,
		Name:        fmt.Sprintf("Redis %s", version),
		Version:     version,
		InstallPath: path,
		Environment: string(infoJSON),
	}

	return middleware, nil
}

// parseRedisVersion 解析 redis-server --version 的输出
func (s *MiddlewareService) parseRedisVersion(output string) string {
	// 典型输出格式:
	// Redis server v=7.2.5 sha=00000000:0 malloc=jemalloc-5.3.0 bits=64 build=1234567890abcdef
	parts := strings.Fields(output)
	for _, part := range parts {
		if strings.HasPrefix(part, "v=") {
			return strings.TrimPrefix(part, "v=")
		}
	}
	return ""
}

// InstallRedis 安装指定版本的Redis
//
// 参数:
//   - version: Redis版本信息
//   - installPath: 安装路径，为空则使用默认路径
//   - serverID: 目标服务器ID，0表示安装到本地
//   - port: Redis监听端口，默认6379
//   - password: Redis认证密码，可选
//
// 返回:
//   - *model.Middleware: 创建的中间件记录
//   - error: 安装失败时返回错误
func (s *MiddlewareService) InstallRedis(version RedisVersion, installPath string, serverID uint, port int, password string) (*model.Middleware, error) {
	logger.L.Infof("[中间件服务] 开始安装Redis: version=%s, serverID=%d, port=%d", version.Version, serverID, port)

	if port <= 0 {
		port = 6379
	}

	// 1. 获取目标服务器信息
	var server *model.Server
	if serverID > 0 {
		server = &model.Server{}
		if err := model.DB.Where("id = ? AND type = ?", serverID, model.ServerTypeSSH).First(server).Error; err != nil {
			logger.L.Errorf("[中间件服务] 目标服务器不存在: serverID=%d, err=%v", serverID, err)
			return nil, fmt.Errorf("target server not found: %w", err)
		}
		if server.Status != 1 {
			logger.L.Errorf("[中间件服务] 目标服务器已禁用: serverID=%d", serverID)
			return nil, fmt.Errorf("target server is disabled")
		}
	}

	// 2. 创建安装记录
	if installPath == "" {
		if serverID > 0 {
			installPath = fmt.Sprintf("/opt/middlewares/redis/%s", version.Version)
		} else {
			installPath = filepath.Join(config.GlobalConfig.Storage.Artifacts, "middlewares", "redis", version.Version)
		}
	}

	middleware := &model.Middleware{
		ServerID:    serverID,
		Type:        model.MiddlewareTypeRedis,
		Name:        fmt.Sprintf("Redis %s", version.Version),
		Version:     version.Version,
		Status:      model.MiddlewareStatusInstalling,
		InstallPath: installPath,
		SourceType:  "auto",
		SourceURL:   version.URL,
	}

	if server != nil {
		middleware.Remark = fmt.Sprintf("安装到服务器: %s (%s:%d), 端口: %d", server.Name, server.Host, server.Port, port)
	}

	redisInfo := model.RedisInfo{
		Port:        port,
		Password:    password,
		BindAddress: "0.0.0.0",
		DataDir:     filepath.Join(installPath, "data"),
		LogFile:     filepath.Join(installPath, "logs", "redis.log"),
		MaxMemory:   "1gb",
		Daemonize:   true,
		PIDFile:     filepath.Join(installPath, "redis.pid"),
	}
	infoJSON, _ := json.Marshal(redisInfo)
	middleware.Environment = string(infoJSON)

	if err := model.DB.Create(middleware).Error; err != nil {
		logger.L.Errorf("[中间件服务] 创建Redis安装记录失败: %v", err)
		return nil, fmt.Errorf("create middleware record: %w", err)
	}

	// 3. 记录正在安装
	s.installing.Store(middleware.ID, true)

	// 4. 异步执行安装
	go s.installRedisAsync(middleware.ID, version, installPath, server, port, password)

	logger.L.Infof("[中间件服务] Redis安装任务已启动: middlewareID=%d, serverID=%d", middleware.ID, serverID)
	return middleware, nil
}

// installRedisAsync 异步执行Redis安装
// 参数server: 目标服务器信息，nil表示安装到本地
func (s *MiddlewareService) installRedisAsync(middlewareID uint, version RedisVersion, installPath string, server *model.Server, port int, password string) {
	defer s.installing.Delete(middlewareID)

	logID := middlewareID
	if server != nil {
		s.appendLog(logID, "system", fmt.Sprintf("🌐 目标服务器: %s (%s:%d)", server.Name, server.Host, server.Port))
	}
	s.appendLog(logID, "system", fmt.Sprintf("🚀 开始安装 Redis %s", version.Version))
	s.appendLog(logID, "system", fmt.Sprintf("📥 下载地址: %s", version.URL))
	s.appendLog(logID, "system", fmt.Sprintf("🔌 监听端口: %d", port))

	var ssh *sshclient.Client
	var err error

	// 1. 建立SSH连接（远程安装时）
	if server != nil {
		s.appendLog(logID, "system", "🔌 正在建立SSH连接...")
		ssh, err = s.getSSHClient(server)
		if err != nil {
			logger.L.Errorf("[中间件服务] SSH连接失败: server=%s, err=%v", server.Host, err)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ SSH连接失败: %v", err))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
		defer ssh.Close()
		s.appendLog(logID, "system", "✅ SSH连接成功")
	}

	// 2. 检查编译环境
	s.appendLog(logID, "system", "🔧 检查编译环境...")
	if ssh != nil {
		checkCmd := "which gcc && which make"
		if _, code, err := ssh.RunCommand(checkCmd); err != nil || code != 0 {
			s.appendLog(logID, "system", "📦 正在安装编译依赖(gcc、make)...")
			installDepsCmd := "yum install -y gcc make 2>/dev/null || apt-get update && apt-get install -y gcc make 2>/dev/null || true"
			if _, code, err := ssh.RunCommand(installDepsCmd); err != nil || code != 0 {
				s.appendLog(logID, "stderr", "⚠️  安装编译依赖失败，可能需要手动安装 gcc 和 make")
			} else {
				s.appendLog(logID, "system", "✅ 编译依赖安装完成")
			}
		}
	}
	s.appendLog(logID, "system", "✅ 编译环境检查完成")

	// 3. 创建安装目录
	s.appendLog(logID, "system", "📁 正在创建安装目录...")
	dataDir := filepath.Join(installPath, "data")
	logDir := filepath.Join(installPath, "logs")
	if ssh != nil {
		mkdirCmd := fmt.Sprintf("mkdir -p %s %s %s", installPath, dataDir, logDir)
		if _, code, err := ssh.RunCommand(mkdirCmd); err != nil || code != 0 {
			logger.L.Errorf("[中间件服务] 远程创建安装目录失败: path=%s, err=%v, code=%d", installPath, err, code)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 创建安装目录失败: %v", err))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
	} else {
		if err := os.MkdirAll(dataDir, 0755); err != nil {
			logger.L.Errorf("[中间件服务] 创建数据目录失败: err=%v", err)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 创建数据目录失败: %v", err))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
		if err := os.MkdirAll(logDir, 0755); err != nil {
			logger.L.Errorf("[中间件服务] 创建日志目录失败: err=%v", err)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 创建日志目录失败: %v", err))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
	}
	s.appendLog(logID, "system", "✅ 安装目录创建完成")

	// 4. 下载Redis源码
	s.appendLog(logID, "system", "📥 正在下载Redis源码...")
	downloadPath := filepath.Join(os.TempDir(), fmt.Sprintf("redis-%s.tar.gz", version.Version))
	if err := s.downloadFile(version.URL, downloadPath); err != nil {
		logger.L.Errorf("[中间件服务] 下载Redis失败: %v", err)
		s.appendLog(logID, "stderr", fmt.Sprintf("❌ 下载失败: %v", err))
		s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
		return
	}
	defer os.Remove(downloadPath)
	s.appendLog(logID, "system", "✅ 下载完成")

	// 5. 上传并解压安装
	s.appendLog(logID, "system", "📦 正在解压并编译安装...")
	if ssh != nil {
		// 远程安装
		remoteArchive := fmt.Sprintf("/tmp/redis-%s.tar.gz", version.Version)
		remoteSrcDir := fmt.Sprintf("/tmp/redis-%s", version.Version)

		s.appendLog(logID, "system", "📤 正在上传到远程服务器...")
		if err := ssh.UploadFile(downloadPath, remoteArchive); err != nil {
			logger.L.Errorf("[中间件服务] 上传Redis到远程服务器失败: err=%v", err)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 上传失败: %v", err))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
		s.appendLog(logID, "system", "✅ 上传完成")

		// 解压
		s.appendLog(logID, "system", "🔧 正在远程解压...")
		extractCmd := fmt.Sprintf("tar -xzf %s -C /tmp", remoteArchive)
		if _, code, err := ssh.RunCommand(extractCmd); err != nil || code != 0 {
			logger.L.Errorf("[中间件服务] 远程解压失败: err=%v, code=%d", err, code)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 远程解压失败: %v", err))
			ssh.RunCommand(fmt.Sprintf("rm -f %s", remoteArchive))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
		s.appendLog(logID, "system", "✅ 解压完成")

		// 编译
		s.appendLog(logID, "system", "⚙️  正在编译(约3-5分钟)...")
		compileCmd := fmt.Sprintf("cd %s && make -j$(nproc)", remoteSrcDir)
		if _, code, err := ssh.RunCommand(compileCmd); err != nil || code != 0 {
			logger.L.Errorf("[中间件服务] 远程编译失败: err=%v, code=%d", err, code)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 编译失败: %v", err))
			ssh.RunCommand(fmt.Sprintf("rm -rf %s %s", remoteArchive, remoteSrcDir))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
		s.appendLog(logID, "system", "✅ 编译完成")

		// 安装二进制文件
		s.appendLog(logID, "system", "📤 正在安装二进制文件...")
		installBinCmd := fmt.Sprintf("mkdir -p %s/bin && cp %s/src/redis-server %s/src/redis-cli %s/bin/ && chmod +x %s/bin/*",
			installPath, remoteSrcDir, remoteSrcDir, installPath, installPath)
		if _, code, err := ssh.RunCommand(installBinCmd); err != nil || code != 0 {
			logger.L.Errorf("[中间件服务] 安装二进制文件失败: err=%v, code=%d", err, code)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 安装二进制文件失败: %v", err))
			ssh.RunCommand(fmt.Sprintf("rm -rf %s %s", remoteArchive, remoteSrcDir))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
		s.appendLog(logID, "system", "✅ 二进制文件安装完成")

		// 清理临时文件
		ssh.RunCommand(fmt.Sprintf("rm -rf %s %s", remoteArchive, remoteSrcDir))
	} else {
		// 本地安装
		srcDir := filepath.Join(os.TempDir(), fmt.Sprintf("redis-%s", version.Version))
		if err := s.extractArchive(downloadPath, os.TempDir()); err != nil {
			logger.L.Errorf("[中间件服务] 解压Redis失败: %v", err)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 解压失败: %v", err))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}

		// 编译
		s.appendLog(logID, "system", "⚙️  正在编译(约3-5分钟)...")
		cmd := exec.Command("make", "-j4")
		cmd.Dir = srcDir
		output, err := cmd.CombinedOutput()
		if err != nil {
			logger.L.Errorf("[中间件服务] 编译Redis失败: output=%s, err=%v", string(output), err)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 编译失败: %v", err))
			os.RemoveAll(srcDir)
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
		s.appendLog(logID, "system", "✅ 编译完成")

		// 安装二进制文件
		binDir := filepath.Join(installPath, "bin")
		os.MkdirAll(binDir, 0755)
		files := []string{"redis-server", "redis-cli"}
		for _, f := range files {
			src := filepath.Join(srcDir, "src", f)
			dst := filepath.Join(binDir, f)
			if data, err := os.ReadFile(src); err == nil {
				os.WriteFile(dst, data, 0755)
			}
		}
		os.RemoveAll(srcDir)
		s.appendLog(logID, "system", "✅ 二进制文件安装完成")
	}

	// 6. 生成配置文件
	s.appendLog(logID, "system", "📝 正在生成配置文件...")
	configContent := s.generateRedisConfig(installPath, port, password)
	configPath := filepath.Join(installPath, "redis.conf")
	if ssh != nil {
		if err := ssh.UploadContent([]byte(configContent), configPath); err != nil {
			logger.L.Errorf("[中间件服务] 上传配置文件失败: err=%v", err)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 生成配置文件失败: %v", err))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
	} else {
		if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
			logger.L.Errorf("[中间件服务] 写入配置文件失败: err=%v", err)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 生成配置文件失败: %v", err))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
	}
	s.appendLog(logID, "system", "✅ 配置文件生成完成")

	// 7. 验证安装
	s.appendLog(logID, "system", "🔍 验证安装...")
	if ssh != nil {
		verifyCmd := fmt.Sprintf("%s/bin/redis-server --version", installPath)
		output, code, err := ssh.RunCommand(verifyCmd)
		if err != nil || code != 0 {
			logger.L.Errorf("[中间件服务] 远程Redis验证失败: output=%s, code=%d, err=%v", output, code, err)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 验证失败: %v", err))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		}
		s.appendLog(logID, "system", fmt.Sprintf("✅ 验证成功: %s", strings.TrimSpace(output)))
	} else {
		if redis, err := s.checkRedisPath(installPath); err != nil {
			logger.L.Errorf("[中间件服务] Redis安装验证失败: %v", err)
			s.appendLog(logID, "stderr", fmt.Sprintf("❌ 验证失败: %v", err))
			s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusFailed, "")
			return
		} else {
			s.appendLog(logID, "system", fmt.Sprintf("✅ 验证成功: %s", redis.Name))
		}
	}

	// 8. 更新状态为已安装
	s.updateMiddlewareStatus(middlewareID, model.MiddlewareStatusInstalled, installPath)
	s.appendLog(logID, "system", fmt.Sprintf("🎉 Redis %s 安装完成！", version.Version))
	s.appendLog(logID, "system", fmt.Sprintf("📌 配置文件: %s/redis.conf", installPath))
	s.appendLog(logID, "system", fmt.Sprintf("🚀 启动命令: %s/bin/redis-server %s/redis.conf", installPath, installPath))

	logger.L.Infof("[中间件服务] Redis安装完成: middlewareID=%d, version=%s, serverID=%d", middlewareID, version.Version, s.getServerID(server))
}

// generateRedisConfig 生成Redis配置文件内容
func (s *MiddlewareService) generateRedisConfig(installPath string, port int, password string) string {
	dataDir := filepath.Join(installPath, "data")
	logFile := filepath.Join(installPath, "logs", "redis.log")
	pidFile := filepath.Join(installPath, "redis.pid")

	config := fmt.Sprintf(`# Redis 配置文件 - 由 CICD 平台自动生成
# 生成路径: %s/redis.conf

# ==================== 网络配置 ====================
bind 0.0.0.0
port %d
tcp-backlog 511
timeout 0
tcp-keepalive 300

# ==================== 通用配置 ====================
daemonize yes
supervised no
pidfile "%s"
loglevel notice
logfile "%s"
databases 16

# ==================== 快照配置 ====================
save 900 1
save 300 10
save 60 10000
stop-writes-on-bgsave-error yes
rdbcompression yes
rdbchecksum yes
dbfilename "dump.rdb"
dir "%s"

# ==================== 复制配置 ====================
replica-serve-stale-data yes
replica-read-only yes

# ==================== 安全配置 ====================
`, installPath, port, pidFile, logFile, dataDir)

	if password != "" {
		config += fmt.Sprintf(`requirepass "%s"
`, password)
	}

	config += `
# ==================== 内存管理 ====================
maxmemory 1gb
maxmemory-policy allkeys-lru

# ==================== AOF 持久化 ====================
appendonly no
appendfilename "appendonly.aof"
appendfsync everysec

# ==================== 慢日志 ====================
slowlog-log-slower-than 10000
slowlog-max-len 128

# ==================== 其他配置 ====================
notify-keyspace-events ""
hash-max-ziplist-entries 512
hash-max-ziplist-value 64
list-max-ziplist-size -2
list-compress-depth 0
set-max-intset-entries 512
zset-max-ziplist-entries 128
zset-max-ziplist-value 64
hll-sparse-max-bytes 3000
stream-node-max-bytes 4096
stream-node-max-entries 100
activerehashing yes
client-output-buffer-limit normal 0 0 0
client-output-buffer-limit replica 256mb 64mb 60
client-output-buffer-limit pubsub 32mb 8mb 60
hz 10
dynamic-hz yes
aof-rewrite-incremental-fsync yes
rdb-save-incremental-fsync yes
`

	return config
}

