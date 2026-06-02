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
	"os/exec"
	"path/filepath"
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
	StartedAt  time.Time `json:"started_at"`
}

func main() {
	fmt.Println("=== Jar包部署API测试 ===")
	fmt.Println()

	// 1. 登录
	fmt.Println("[1/8] 登录...")
	if err := login(); err != nil {
		fmt.Printf("❌ 登录失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("✅ 登录成功")
	fmt.Println()

	// 2. 获取部署列表
	fmt.Println("[2/8] 获取部署列表...")
	if err := listJars(); err != nil {
		fmt.Printf("❌ 获取列表失败: %v\n", err)
	}
	fmt.Println()

	// 3. 创建测试Jar包
	fmt.Println("[3/8] 创建测试Jar包...")
	jarPath, err := createTestJar()
	if err != nil {
		fmt.Printf("❌ 创建测试Jar包失败: %v\n", err)
		os.Exit(1)
	}
	defer os.Remove(jarPath)
	fmt.Printf("✅ 测试Jar包已创建: %s\n", jarPath)
	fmt.Println()

	// 4. 上传Jar包
	fmt.Println("[4/8] 上传Jar包...")
	deployID, err := uploadJar(jarPath)
	if err != nil {
		fmt.Printf("❌ 上传失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✅ 上传成功, 部署ID: %d\n", deployID)
	fmt.Println()

	// 5. 获取部署详情
	fmt.Println("[5/8] 获取部署详情...")
	if err := getJar(deployID); err != nil {
		fmt.Printf("❌ 获取详情失败: %v\n", err)
	}
	fmt.Println()

	// 6. 启动Jar包
	fmt.Println("[6/8] 启动Jar包...")
	if err := startJar(deployID); err != nil {
		fmt.Printf("❌ 启动失败: %v\n", err)
	} else {
		fmt.Println("✅ 启动命令已执行")
		fmt.Println("等待3秒...")
		time.Sleep(3 * time.Second)
	}
	fmt.Println()

	// 7. 获取状态和日志
	fmt.Println("[7/8] 获取运行状态和日志...")
	if err := getJar(deployID); err != nil {
		fmt.Printf("❌ 获取状态失败: %v\n", err)
	}
	fmt.Println()
	if err := getLogs(deployID); err != nil {
		fmt.Printf("❌ 获取日志失败: %v\n", err)
	}
	fmt.Println()

	// 8. 停止并删除
	fmt.Println("[8/8] 停止并删除...")
	if err := stopJar(deployID); err != nil {
		fmt.Printf("❌ 停止失败: %v\n", err)
	} else {
		fmt.Println("✅ 已停止")
	}
	fmt.Println()
	if err := deleteJar(deployID); err != nil {
		fmt.Printf("❌ 删除失败: %v\n", err)
	} else {
		fmt.Println("✅ 已删除")
	}
	fmt.Println()

	fmt.Println("=== 测试完成 ===")
	fmt.Println()
	fmt.Println("API接口列表:")
	fmt.Println("  POST   /api/v1/jars/upload          - 上传Jar包")
	fmt.Println("  GET    /api/v1/jars                 - 部署列表")
	fmt.Println("  GET    /api/v1/jars/:id             - 部署详情")
	fmt.Println("  POST   /api/v1/jars/:id/start       - 启动应用")
	fmt.Println("  POST   /api/v1/jars/:id/stop        - 停止应用")
	fmt.Println("  POST   /api/v1/jars/:id/restart     - 重启应用")
	fmt.Println("  POST   /api/v1/jars/:id/health-check - 健康检查")
	fmt.Println("  GET    /api/v1/jars/:id/logs        - 运行日志")
	fmt.Println("  DELETE /api/v1/jars/:id             - 删除部署")
	fmt.Println()
	fmt.Println("上传参数 (multipart/form-data):")
	fmt.Println("  file        - Jar包文件 (必填)")
	fmt.Println("  app_name    - 应用名称 (必填)")
	fmt.Println("  port        - 应用端口 (可选)")
	fmt.Println("  jvm_options - JVM参数 (可选, 如 -Xmx512m)")
	fmt.Println("  program_args - 程序参数 (可选)")
	fmt.Println("  profile     - Spring Profile (可选, 如 dev)")
	fmt.Println("  project_id  - 关联项目ID (可选)")
	fmt.Println("  remark      - 备注 (可选)")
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

	var result struct {
		Code int `json:"code"`
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return err
	}
	if result.Code != 0 {
		return fmt.Errorf("code: %d", result.Code)
	}
	token = result.Data.Token
	return nil
}

func listJars() error {
	req, _ := http.NewRequest("GET", baseURL+"/jars?page=1&size=10", nil)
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

	var deployments []JarDeployment
	if len(result.Data) > 0 {
		json.Unmarshal(result.Data, &deployments)
	}
	fmt.Printf("✅ 共 %d 条记录\n", result.Total)
	for _, d := range deployments {
		fmt.Printf("  ID: %d, 应用: %s, 状态: %s\n", d.ID, d.AppName, d.Status)
	}
	return nil
}

func createTestJar() (string, error) {
	// 检查java和jar命令
	if _, err := execLookPath("java"); err != nil {
		return "", fmt.Errorf("未找到java命令，请安装JDK")
	}
	if _, err := execLookPath("jar"); err != nil {
		return "", fmt.Errorf("未找到jar命令，请安装JDK")
	}
	if _, err := execLookPath("javac"); err != nil {
		return "", fmt.Errorf("未找到javac命令，请安装JDK")
	}

	// 创建临时目录
	tmpDir, err := os.MkdirTemp("", "jar-test-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmpDir)

	// 创建MANIFEST.MF
	manifestDir := filepath.Join(tmpDir, "META-INF")
	os.MkdirAll(manifestDir, 0755)
	manifestContent := "Manifest-Version: 1.0\nMain-Class: Test\n"
	os.WriteFile(filepath.Join(manifestDir, "MANIFEST.MF"), []byte(manifestContent), 0644)

	// 创建Java类
	javaCode := `
public class Test {
    public static void main(String[] args) throws Exception {
        System.out.println("Test app started!");
        String port = System.getProperty("server.port", "8080");
        System.out.println("Port: " + port);
        String profile = System.getProperty("spring.profiles.active", "default");
        System.out.println("Profile: " + profile);
        for (int i = 0; i < 5; i++) {
            Thread.sleep(1000);
            System.out.println("Running... " + i);
        }
    }
}
`
	os.WriteFile(filepath.Join(tmpDir, "Test.java"), []byte(javaCode), 0644)

	// 编译
	cmd := execCommand("javac", "Test.java")
	cmd.Dir = tmpDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("编译失败: %v", err)
	}

	// 打包
	jarPath := "test-app.jar"
	cmd = execCommand("jar", "cvf", jarPath, ".")
	cmd.Dir = tmpDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("打包失败: %v", err)
	}

	// 复制到当前目录
	src := filepath.Join(tmpDir, jarPath)
	dst := filepath.Join(".", jarPath)
	data, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(dst, data, 0644); err != nil {
		return "", err
	}

	return dst, nil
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
	writer.WriteField("jvm_options", "-Xmx256m -Xms128m")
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

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		return 0, fmt.Errorf("status: %d, body: %s", resp.StatusCode, string(body))
	}

	var result Response
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return 0, err
	}
	if result.Code != 0 {
		return 0, fmt.Errorf("code: %d, msg: %s", result.Code, result.Message)
	}

	var deployment JarDeployment
	json.Unmarshal(result.Data, &deployment)

	fmt.Printf("  应用: %s\n", deployment.AppName)
	fmt.Printf("  文件: %s (%d bytes)\n", deployment.FileName, deployment.FileSize)
	fmt.Printf("  哈希: %s\n", deployment.FileHash)
	fmt.Printf("  状态: %s\n", deployment.Status)

	return deployment.ID, nil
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

	var deployment JarDeployment
	json.Unmarshal(result.Data, &deployment)

	fmt.Printf("✅ 应用: %s\n", deployment.AppName)
	fmt.Printf("  状态: %s\n", deployment.Status)
	fmt.Printf("  PID: %d\n", deployment.PID)
	fmt.Printf("  端口: %d\n", deployment.Port)
	fmt.Printf("  JVM参数: %s\n", deployment.JVMOptions)
	fmt.Printf("  Profile: %s\n", deployment.Profile)
	if !deployment.StartedAt.IsZero() {
		fmt.Printf("  启动时间: %s\n", deployment.StartedAt.Format("2006-01-02 15:04:05"))
	}

	return nil
}

func startJar(deployID uint) error {
	body := "{}"
	req, _ := http.NewRequest("POST", fmt.Sprintf(baseURL+"/jars/%d/start", deployID), bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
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

	var deployment JarDeployment
	json.Unmarshal(result.Data, &deployment)

	fmt.Printf("  PID: %d\n", deployment.PID)
	fmt.Printf("  端口: %d\n", deployment.Port)
	fmt.Printf("  状态: %s\n", deployment.Status)

	return nil
}

func stopJar(deployID uint) error {
	req, _ := http.NewRequest("POST", fmt.Sprintf(baseURL+"/jars/%d/stop", deployID), nil)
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

	return nil
}

func deleteJar(deployID uint) error {
	req, _ := http.NewRequest("DELETE", fmt.Sprintf(baseURL+"/jars/%d", deployID), nil)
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
		LogType string `json:"log_type"`
		Content string `json:"content"`
	}
	var logs []JarLog
	json.Unmarshal(result.Data, &logs)

	fmt.Printf("✅ 共 %d 条日志\n", len(logs))
	for _, log := range logs {
		fmt.Printf("  [%s] %s\n", log.LogType, log.Content)
	}

	return nil
}

func execLookPath(cmd string) (string, error) {
	return exec.LookPath(cmd)
}

func execCommand(name string, args ...string) *exec.Cmd {
	return exec.Command(name, args...)
}
