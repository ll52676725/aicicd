//go:build ignore

package main

import (
	"fmt"

	"github.com/cicd/cicd/internal/model"
)

func main() {
	// 初始化数据库
	model.InitDB()

	// 查询所有jar部署
	var deployments []model.JarDeployment
	model.DB.Order("id DESC").Limit(5).Find(&deployments)

	fmt.Println("=== Jar部署记录 ===")
	for _, d := range deployments {
		fmt.Printf("ID: %d\n", d.ID)
		fmt.Printf("  应用名称: %s\n", d.AppName)
		fmt.Printf("  端口: %d\n", d.Port)
		fmt.Printf("  状态: %s\n", d.Status)
		fmt.Printf("  PID: %d\n", d.PID)
		fmt.Printf("  JVM参数: %s\n", d.JVMOptions)
		fmt.Printf("  Profile: %s\n", d.Profile)
		fmt.Printf("  健康检查URL: %s\n", d.HealthCheck)
		fmt.Println()

		// 查询最近日志
		var logs []model.JarLog
		model.DB.Where("deploy_id = ?", d.ID).Order("id DESC").Limit(10).Find(&logs)
		fmt.Println("  最近日志:")
		for _, log := range logs {
			fmt.Printf("    [%s] %s: %s\n", log.CreatedAt.Format("15:04:05"), log.LogType, log.Content)
		}
		fmt.Println("  ---")
		fmt.Println()
	}
}
