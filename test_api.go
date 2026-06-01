package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

const baseURL = "http://localhost:8080/api/v1"

var token string

type APIResponse struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data"`
}

func main() {
	fmt.Println("\n" + string([]byte{61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61}))
	fmt.Println("  CI/CD API 自动化测试")
	fmt.Println(string([]byte{61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61}) + "\n")

	// 1. 登录
	fmt.Println("[1/9] 登录测试")
	loginBody := map[string]string{"username": "admin", "password": "admin123"}
	res := post("/auth/login", loginBody)
	if data, ok := res.Data.(map[string]interface{}); ok && data["token"] != nil {
		token = data["token"].(string)
		fmt.Printf("  \u2705 登录成功，Token长度: %d\n", len(token))
	} else {
		fmt.Printf("  \u274c 登录失败: %+v\n", res)
		return
	}

	// 2. 仪表盘
	fmt.Println("[2/9] 仪表盘统计")
	res = get("/dashboard/stats")
	if data, ok := res.Data.(map[string]interface{}); ok {
		fmt.Printf("  \u2705 项目=%.0f, 构建=%.0f, 部署=%.0f\n",
			data["project_count"].(float64),
			data["build_count"].(float64),
			data["deploy_count"].(float64))
	} else {
		fmt.Println("  \u26a0  统计返回异常")
	}

	// 3. 服务器列表
	fmt.Println("[3/9] 服务器列表")
	res = get("/servers")
	if data, ok := res.Data.(map[string]interface{}); ok {
		fmt.Printf("  \u2705 查询成功，共 %.0f 台服务器\n", data["total"].(float64))
	} else {
		fmt.Println("  \u274c 查询失败")
	}

	// 4. 新增 SSH 服务器
	fmt.Println("[4/9] 新增 SSH 服务器")
	serverBody := map[string]interface{}{
		"name":     "测试服务器",
		"type":     "ssh",
		"host":     "192.168.1.100",
		"port":     22,
		"username": "root",
		"password": "test123",
		"tags":     "测试",
		"remark":   "自动化测试",
	}
	res = post("/servers", serverBody)
	var serverID float64
	if data, ok := res.Data.(map[string]interface{}); ok && data["id"] != nil {
		serverID = data["id"].(float64)
		fmt.Printf("  \u2705 创建成功，ID=%.0f\n", serverID)
	} else {
		fmt.Printf("  \u274c 创建失败: %+v\n", res)
	}

	// 5. 按类型查询服务器（下拉）
	fmt.Println("[5/9] 按类型查询服务器(下拉)")
	res = get("/servers/by-type/ssh")
	if list, ok := res.Data.([]interface{}); ok {
		fmt.Printf("  \u2705 查询成功，共 %d 台 SSH 主机\n", len(list))
	} else {
		fmt.Println("  \u26a0  查询结果格式异常")
	}

	// 6. SSH 连通性测试
	fmt.Println("[6/9] SSH 连通性测试")
	if serverID > 0 {
		res = post(fmt.Sprintf("/servers/%.0f/test", serverID), nil)
		if data, ok := res.Data.(map[string]interface{}); ok {
			fmt.Printf("  \u2705 测试完成: %v\n", data["message"])
		} else {
			fmt.Println("  \u274c 测试失败")
		}
	} else {
		fmt.Println("  \u26a0  跳过（无服务器ID）")
	}

	// 7. 新增项目
	fmt.Println("[7/9] 新增项目")
	deployCfg, _ := json.Marshal(map[string]interface{}{
		"hosts":     []string{"192.168.1.100:22"},
		"username":  "deploy",
		"password":  "deploy123",
		"source":    "dist",
		"target":    "/var/www/html",
		"parallel":  true,
	})
	projectBody := map[string]interface{}{
		"name":          "测试项目",
		"type":          "frontend",
		"git_url":       "https://github.com/test/test.git",
		"git_branch":    "main",
		"deploy_type":   "ssh",
		"deploy_config": string(deployCfg),
	}
	res = post("/projects", projectBody)
	var projectID float64
	if data, ok := res.Data.(map[string]interface{}); ok && data["id"] != nil {
		projectID = data["id"].(float64)
		fmt.Printf("  \u2705 创建成功，ID=%.0f\n", projectID)
	} else {
		fmt.Printf("  \u274c 创建失败: %+v\n", res)
	}

	// 8. 项目列表
	fmt.Println("[8/9] 项目列表")
	res = get("/projects")
	if data, ok := res.Data.(map[string]interface{}); ok {
		fmt.Printf("  \u2705 查询成功，共 %.0f 个项目\n", data["total"].(float64))
	} else {
		fmt.Println("  \u274c 查询失败")
	}

	// 9. 流水线/构建/部署 接口连通性
	fmt.Println("[9/9] 流水线/构建/部署 接口连通性")
	r1 := get("/pipelines")
	r2 := get("/builds")
	r3 := get("/deploys")
	if r1.Code == 0 && r2.Code == 0 && r3.Code == 0 {
		fmt.Println("  \u2705 所有接口连通正常")
	} else {
		fmt.Println("  \u274c 部分接口异常")
	}

	// 清理
	fmt.Println("\n[清理] 删除测试数据...")
	if projectID > 0 {
		delete(fmt.Sprintf("/projects/%.0f", projectID))
		fmt.Println("  \u2705 测试项目已删除")
	}
	if serverID > 0 {
		delete(fmt.Sprintf("/servers/%.0f", serverID))
		fmt.Println("  \u2705 测试服务器已删除")
	}

	fmt.Println("\n" + string([]byte{61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61}))
	fmt.Println("  \u2705 全部测试完成！")
	fmt.Println(string([]byte{61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61, 61}) + "\n")
}

func post(path string, body interface{}) APIResponse {
	var bodyReader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		bodyReader = bytes.NewReader(b)
	}
	req, _ := http.NewRequest("POST", baseURL+path, bodyReader)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return APIResponse{Code: -1, Message: err.Error()}
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var r APIResponse
	json.Unmarshal(b, &r)
	return r
}

func get(path string) APIResponse {
	req, _ := http.NewRequest("GET", baseURL+path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return APIResponse{Code: -1, Message: err.Error()}
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var r APIResponse
	json.Unmarshal(b, &r)
	return r
}

func delete(path string) APIResponse {
	req, _ := http.NewRequest("DELETE", baseURL+path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return APIResponse{Code: -1, Message: err.Error()}
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var r APIResponse
	json.Unmarshal(b, &r)
	return r
}
