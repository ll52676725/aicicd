package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/cicd/cicd/internal/api"
	"github.com/cicd/cicd/internal/config"
	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/jwt"
	"github.com/cicd/cicd/internal/pkg/logger"
	"github.com/gin-gonic/gin"
)

func main() {
	configPath := flag.String("config", "configs/config.yaml", "配置文件路径")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Printf("加载配置失败: %v\n", err)
		os.Exit(1)
	}

	if err := logger.Init(cfg.Logger.Level, cfg.Logger.Format, cfg.Storage.Logs); err != nil {
		fmt.Printf("初始化日志失败: %v\n", err)
		os.Exit(1)
	}
	defer logger.Sync()

	logger.L.Info("CI/CD 服务启动中...")

	if err := model.InitDB(cfg.Database.Driver, cfg.Database.DSN); err != nil {
		logger.L.Fatalf("初始化数据库失败: %v", err)
	}

	if err := model.InitDefaultData(); err != nil {
		logger.L.Fatalf("初始化默认数据失败: %v", err)
	}

	jwt.Init(cfg.Security.JWTSecret)

	gin.SetMode(cfg.Server.Mode)
	engine := gin.New()
	engine.Use(gin.Recovery())
	engine.Use(gin.Logger())

	api.SetupRouter(engine)

	staticDir := "web/dist"
	if _, err := os.Stat(staticDir); err == nil {
		engine.Static("/assets", staticDir+"/assets")
		engine.StaticFile("/", staticDir+"/index.html")
		engine.NoRoute(func(c *gin.Context) {
			c.File(staticDir + "/index.html")
		})
		logger.L.Info("Web UI 已加载")
	}

	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	logger.L.Infof("服务监听: %s", addr)

	go func() {
		if err := engine.Run(addr); err != nil {
			logger.L.Fatalf("服务启动失败: %v", err)
		}
	}()

	logger.L.Info("CI/CD 服务启动成功")
	fmt.Printf("\n  CI/CD 服务已启动\n  地址: http://%s\n  账号: admin / admin123\n\n", addr)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.L.Info("CI/CD 服务关闭中...")
	logger.L.Info("服务已停止")
}
