//go:build ignore

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"time"
)

const baseURL = "http://localhost:8081/api/v1"

var token string

type Response struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
	Total   int64           `json:"total"`
}

type JarDeployment struct {
	ID         uint      `json:"id"`
	AppName    string    `json:"app_name"`
	FileName   string    `json:"file_name"`
	FileSize   int64     `json:"file_size"`
	FileHash   string    `json:"file_hash"`
	Status     string    `json:"status"`
	PID        int       `json:"pid"`
	Port       int       `json:"port"`
	JVMOptions string    `json:"jvm_options"`
	Profile    string    `json:"profile"`
	Remark     string    `json:"remark"`
	CreatedAt  time.Time `json:"created_at"`
}

func main() {
	fmt.Println("========================================")
	fmt.Println("  Jar包部署API基本功能测试")
	fmt.Println("========================================")
	fmt.Println()

	// 1. 登录
	fmt.Println("[1/6] 用户登录...")
	if err := login(); err != nil {
		fmt.Printf("❌ 登录失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("✅ 登录成功，获取到Token")
	fmt.Println()

	// 2. 创建测试文件
	fmt.Println("[2/6] 创建测试Jar文件...")
	jarPath := createDummyJar()
	defer os.Remove(jarPath)
	fmt.Printf("✅ 测试文件已创建: %s\n", jarPath)
	fmt.Println()

	// 3. 上传Jar包
	fmt.Println("[3/6] 上传Jar包...")
	deployID, err := uploadJar(jarPath)
	if err != nil {
		fmt.Printf("❌ 上传失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✅ 上传成功，部署ID: %d\n", deployID)
	fmt.Println()

	// 4. 获取部署列表
	fmt.Println("[4/6] 获取部署列表...")
	if err := listJars(); err != nil {
		fmt.Printf("❌ 获取列表失败: %v\n", err)
	}
	fmt.Println()

	// 5. 获取部署详情
	fmt.Println("[5/6] 获取部署详情...")
	if err := getJar(deployID); err != nil {
		fmt.Printf("❌ 获取详情失败: %v\n", err)
	}
	fmt.Println()

	// 6. 获取部署日志
	fmt.Println("[6/6] 获取部署日志...")
	if err := getLogs(deployID); err != nil {
		fmt.Printf("❌ 获取日志失败: %v\n", err)
	}
	fmt.Println()

	fmt.Println("========================================")
	fmt.Println("  基本功能测试完成！")
	fmt.Println("========================================")
	fmt.Println()
	fmt.Println("由于当前环境未安装JDK，跳过实际启动Jar包的测试。")
	fmt.Println("以下是完整的API接口说明：")
	fmt.Println()
	fmt.Println("📋 API接口列表:")
	fmt.Println("  ┌─────────────────────────────────────────────────────────┐")
	fmt.Println("  │  POST   /api/v1/jars/upload          上传Jar包          │")
	fmt.Println("  │  GET    /api/v1/jars                 获取部署列表        │")
	fmt.Println("  │  GET    /api/v1/jars/:id             获取部署详情        │")
	fmt.Println("  │  POST   /api/v1/jars/:id/start       启动应用            │")
	fmt.Println("  │  POST   /api/v1/jars/:id/stop        停止应用            │")
	fmt.Println("  │  POST   /api/v1/jars/:id/restart     重启应用            │")
	fmt.Println("  │  POST   /api/v1/jars/:id/health-check 健康检查          │")
	fmt.Println("  │  GET    /api/v1/jars/:id/logs        获取运行日志        │")
	fmt.Println("  │  DELETE /api/v1/jars/:id             删除部署            │")
	fmt.Println("  └─────────────────────────────────────────────────────────┘")
	fmt.Println()
	fmt.Println("📝 上传请求参数 (multipart/form-data):")
	fmt.Println("  ┌─────────────────────────────────────────────────────────┐")
	fmt.Println("  │  file         Jar包文件          (必填)                  │")
	fmt.Println("  │  app_name     应用名称            (必填)                  │")
	fmt.Println("  │  port         应用端口            (可选)                  │")
	fmt.Println("  │  jvm_options  JVM启动参数         (可选, 如: -Xmx512m)   │")
	fmt.Println("  │  program_args 程序启动参数        (可选)                  │")
	fmt.Println("  │  profile      Spring Profile      (可选, 如: dev)       │")
	fmt.Println("  │  project_id   关联项目ID          (可选)                  │")
	fmt.Println("  │  remark       备注信息            (可选)                  │")
	fmt.Println("  └─────────────────────────────────────────────────────────┘")
	fmt.Println()
	fmt.Println("📡 启动请求参数 (application/json):")
	fmt.Println("  ┌─────────────────────────────────────────────────────────┐")
	fmt.Println("  │  port         应用端口            (可选，覆盖上传配置)    │")
	fmt.Println("  │  jvm_options  JVM启动参数         (可选，覆盖上传配置)    │")
	fmt.Println("  │  program_args 程序启动参数        (可选，覆盖上传配置)    │")
	fmt.Println("  │  profile      Spring Profile      (可选，覆盖上传配置)    │")
	fmt.Println("  └─────────────────────────────────────────────────────────┘")
	fmt.Println()
	fmt.Println("💡 部署状态说明:")
	fmt.Println("  uploaded  - 已上传，未启动")
	fmt.Println("  running   - 运行中")
	fmt.Println("  stopped   - 已停止")
	fmt.Println("  failed    - 启动失败或异常退出")
	fmt.Println("  restarting - 重启中")
	fmt.Println()
	fmt.Println("📁 文件存储位置:")
	fmt.Println("  Jar包:  data/artifacts/jars/")
	fmt.Println("  日志:   data/logs/jars/")
}

func login() error {
	body := map[string]string{
		"username": "admin",
		"password": "admin123",
	}
	jsonBody, _ := json.Marshal(body)

	resp, err := http.Post(baseURL+"/auth/login", "application/json", bytes.NewBuffer(jsonBody))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	var result struct {
		Code int `json:"code"`
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return err
	}
	if result.Code != 0 {
		return fmt.Errorf("code: %d, msg: %s", result.Code, result.Message)
	}
	token = result.Data.Token
	return nil
}

func createDummyJar() string {
	// 创建一个简单的测试文件（模拟Jar包）
	content := strings.Repeat("0", 1024) // 1KB的测试数据
	os.WriteFile("test-dummy.jar", []byte(content), 0644)
	return "test-dummy.jar"
}

func uploadJar(jarPath string) (uint, error) {
	file, err := os.Open(jarPath)
	if err != nil {
		return 0, err
	}
	defer file.Close()

	fileInfo, _ := file.Stat()

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// 写入表单字段
	writer.WriteField("app_name", "test-application")
	writer.WriteField("port", "8090")
	writer.WriteField("jvm_options", "-Xmx512m -Xms256m")
	writer.WriteField("profile", "dev")
	writer.WriteField("remark", "API测试上传")

	// 写入文件
	part, err := writer.CreateFormFile("file", fileInfo.Name())
	if err != nil {
		return 0, err
	}
	io.Copy(part, file)
	writer.Close()

	req, _ := http.NewRequest("POST", baseURL+"/jars/upload", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	var result Response
	if err := json.Unmarshal(respBody, &result); err != nil {
		return 0, fmt.Errorf("解析响应失败: %v, 响应内容: %s", err, string(respBody))
	}
	if result.Code != 0 {
		return 0, fmt.Errorf("code: %d, msg: %s", result.Code, result.Message)
	}

	var deployment JarDeployment
	json.Unmarshal(result.Data, &deployment)

	fmt.Printf("  ┌───────────────────────────────────────────────────────┐\n")
	fmt.Printf("  │  部署ID:    %-36d │\n", deployment.ID)
	fmt.Printf("  │  应用名称:  %-36s │\n", deployment.AppName)
	fmt.Printf("  │  文件名称:  %-36s │\n", deployment.FileName)
	fmt.Printf("  │  文件大小:  %-36d bytes │\n", deployment.FileSize)
	fmt.Printf("  │  文件哈希:  %-36s │\n", deployment.FileHash)
	fmt.Printf("  │  运行状态:  %-36s │\n", deployment.Status)
	fmt.Printf("  │  端口:      %-36d │\n", deployment.Port)
	fmt.Printf("  │  JVM参数:   %-36s │\n", deployment.JVMOptions)
	fmt.Printf("  │  Profile:   %-36s │\n", deployment.Profile)
	fmt.Printf("  │  备注:      %-36s │\n", deployment.Remark)
	fmt.Printf("  └───────────────────────────────────────────────────────┘\n")

	return deployment.ID, nil
}

func listJars() error {
	req, _ := http.NewRequest("GET", baseURL+"/jars?page=1&size=10", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var result struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			List  json.RawMessage `json:"list"`
			Total int64           `json:"total"`
			Page  int             `json:"page"`
			Size  int             `json:"size"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return err
	}
	if result.Code != 0 {
		return fmt.Errorf("code: %d, msg: %s", result.Code, result.Message)
	}

	var deployments []JarDeployment
	if len(result.Data.List) > 0 {
		json.Unmarshal(result.Data.List, &deployments)
	}

	fmt.Printf("✅ 共查询到 %d 条部署记录\n", result.Data.Total)
	for _, d := range deployments {
		statusIcon := "⏹️"
		switch d.Status {
		case "running":
			statusIcon = "▶️"
		case "failed":
			statusIcon = "❌"
		case "uploaded":
			statusIcon = "📦"
		case "restarting":
			statusIcon = "🔄"
		}
		fmt.Printf("  %s ID:%d | %s | 状态:%s | 端口:%d\n",
			statusIcon, d.ID, d.AppName, d.Status, d.Port)
	}
	return nil
}

func getJar(deployID uint) error {
	req, _ := http.NewRequest("GET", fmt.Sprintf(baseURL+"/jars/%d", deployID), nil)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var result Response
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return err
	}
	if result.Code != 0 {
		return fmt.Errorf("code: %d, msg: %s", result.Code, result.Message)
	}

	var d JarDeployment
	json.Unmarshal(result.Data, &d)

	fmt.Printf("✅ 获取部署详情成功\n")
	fmt.Printf("  ┌───────────────────────────────────────────────────────┐\n")
	fmt.Printf("  │  应用名称:  %-36s │\n", d.AppName)
	fmt.Printf("  │  运行状态:  %-36s │\n", d.Status)
	fmt.Printf("  │  进程ID:    %-36d │\n", d.PID)
	fmt.Printf("  │  监听端口:  %-36d │\n", d.Port)
	fmt.Printf("  │  JVM参数:   %-36s │\n", d.JVMOptions)
	fmt.Printf("  │  环境:      %-36s │\n", d.Profile)
	fmt.Printf("  │  创建时间:  %-36s │\n", d.CreatedAt.Format("2006-01-02 15:04:05"))
	fmt.Printf("  └───────────────────────────────────────────────────────┘\n")

	return nil
}

func getLogs(deployID uint) error {
	req, _ := http.NewRequest("GET", fmt.Sprintf(baseURL+"/jars/%d/logs?tail=50", deployID), nil)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var result Response
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return err
	}
	if result.Code != 0 {
		return fmt.Errorf("code: %d, msg: %s", result.Code, result.Message)
	}

	type JarLog struct {
		ID        uint      `json:"id"`
		CreatedAt time.Time `json:"created_at"`
		LogType   string    `json:"log_type"`
		Content   string    `json:"content"`
	}
	var logs []JarLog
	json.Unmarshal(result.Data, &logs)

	fmt.Printf("✅ 共查询到 %d 条日志记录\n", len(logs))
	if len(logs) > 0 {
		fmt.Println("  最近日志:")
		for _, log := range logs {
			typeIcon := "📄"
			switch log.LogType {
			case "stdout":
				typeIcon = "💬"
			case "stderr":
				typeIcon = "⚠️"
			case "system":
				typeIcon = "ℹ️"
			}
			fmt.Printf("  %s [%s] %s\n", typeIcon, log.LogType, log.Content)
		}
	}
	return nil
}
