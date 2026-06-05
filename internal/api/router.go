// Package api 提供了CICD系统的HTTP API接口层，包含路由注册和各模块的请求处理器
package api

import (
	"github.com/cicd/cicd/internal/middleware"
	"github.com/cicd/cicd/internal/service"
	"github.com/gin-gonic/gin"
)

// SetupRouter 初始化并配置所有API路由
// engine: Gin引擎实例
// 配置了认证、项目、流水线、构建、部署、仪表盘、WebSocket等模块的路由
func SetupRouter(engine *gin.Engine) {
	service.BroadcastLogFunc = BroadcastBuildLog

	engine.Use(middleware.CORS())

	api := engine.Group("/api/v1")

	authHandler := NewAuthHandler()
	{
		auth := api.Group("/auth")
		{
			auth.POST("/login", authHandler.Login)
			auth.POST("/register", authHandler.Register)
		}
	}

	authorized := api.Group("")
	authorized.Use(middleware.Auth())
	{
		projectHandler := NewProjectHandler()
		{
			projects := authorized.Group("/projects")
			{
				projects.GET("", projectHandler.List)
				projects.GET("/:id", projectHandler.Get)
				projects.POST("", projectHandler.Create)
				projects.PUT("/:id", projectHandler.Update)
				projects.DELETE("/:id", projectHandler.Delete)
			}
		}

		pipelineHandler := NewPipelineHandler()
		{
			pipelines := authorized.Group("/pipelines")
			{
				pipelines.GET("", pipelineHandler.List)
				pipelines.GET("/:id", pipelineHandler.Get)
				pipelines.POST("", pipelineHandler.Create)
				pipelines.PUT("/:id", pipelineHandler.Update)
				pipelines.DELETE("/:id", pipelineHandler.Delete)
			}
		}

		buildHandler := NewBuildHandler()
		{
			builds := authorized.Group("/builds")
			{
				builds.GET("", buildHandler.List)
				builds.GET("/:id", buildHandler.Get)
				builds.POST("", buildHandler.Trigger)
				builds.POST("/:id/cancel", buildHandler.Cancel)
				builds.GET("/:id/logs", buildHandler.GetLogs)
			}
		}

		deployHandler := NewDeployHandler()
		{
			deploys := authorized.Group("/deploys")
			{
				deploys.GET("", deployHandler.List)
				deploys.GET("/:id", deployHandler.Get)
				deploys.POST("", deployHandler.Trigger)
				deploys.POST("/:id/rollback", deployHandler.Rollback)
			}

			deployHelper := authorized.Group("/deploy-helper")
			{
				deployHelper.GET("/templates", deployHelperHandler.GetTemplates)
				deployHelper.GET("/templates/:id", deployHelperHandler.GetTemplate)
				deployHelper.GET("/templates/recommended", deployHelperHandler.GetRecommendedTemplate)
				deployHelper.POST("/generate-config", deployHelperHandler.GenerateConfig)
				deployHelper.POST("/explain-config", deployHelperHandler.ExplainConfig)
				deployHelper.POST("/troubleshoot", deployHelperHandler.Troubleshoot)
				deployHelper.GET("/ai-status", deployHelperHandler.GetAIStatus)
				deployHelper.POST("/analyze-repo", deployHelperHandler.AnalyzeRepo)
				deployHelper.POST("/generate-deploy-plan", deployHelperHandler.GenerateDeployPlan)
				deployHelper.POST("/apply-deploy-plan", deployHelperHandler.ApplyDeployPlan)
				deployHelper.POST("/analyze-build-error", deployHelperHandler.AnalyzeBuildError)
				deployHelper.GET("/docker-env", deployHelperHandler.GetDockerEnvironment)
				deployHelper.POST("/docker-pull", deployHelperHandler.PullDockerImage)
				deployHelper.GET("/docker-recommendations", deployHelperHandler.GetDockerRecommendations)
			}
		}

		userHandler := NewAuthHandler()
		{
			users := authorized.Group("/users")
			{
				users.GET("/profile", userHandler.Profile)
				users.PUT("/password", userHandler.ChangePassword)
			}
		}

		wsHandler := NewWSHandler()
		{
			ws := authorized.Group("/ws")
			{
				ws.GET("/builds/:id/logs", wsHandler.BuildLogs)
			}
		}

		dashboardHandler := NewDashboardHandler()
		{
			dashboard := authorized.Group("/dashboard")
			{
				dashboard.GET("/stats", dashboardHandler.Stats)
			}
		}

		servers := authorized.Group("/servers")
		{
			servers.GET("", serverAPI.ListServers)
			servers.GET("/by-type/:type", serverAPI.ListServersByType)
			servers.GET("/:id", serverAPI.GetServer)
			servers.POST("", serverAPI.CreateServer)
			servers.PUT("/:id", serverAPI.UpdateServer)
			servers.DELETE("/:id", serverAPI.DeleteServer)
			servers.POST("/:id/test", serverAPI.TestConnection)
		}

		jarHandler := NewJarHandler()
		{
			jars := authorized.Group("/jars")
			{
				jars.GET("", jarHandler.List)
				jars.GET("/:id", jarHandler.Get)
				jars.POST("/upload", jarHandler.Upload)
				jars.POST("/:id/start", jarHandler.Start)
				jars.POST("/:id/stop", jarHandler.Stop)
				jars.POST("/:id/restart", jarHandler.Restart)
				jars.POST("/:id/health-check", jarHandler.HealthCheck)
				jars.GET("/:id/logs", jarHandler.GetLogs)
				jars.DELETE("/:id", jarHandler.Delete)
			}
		}

		middlewareHandler := NewMiddlewareHandler()
		{
			middlewares := authorized.Group("/middlewares")
				{
					middlewares.GET("", middlewareHandler.ListMiddlewares)
					middlewares.GET("/versions", middlewareHandler.GetMiddlewareVersions)
					middlewares.GET("/:id", middlewareHandler.GetMiddleware)
					middlewares.POST("", middlewareHandler.SaveMiddleware)
					middlewares.DELETE("/:id", middlewareHandler.DeleteMiddleware)
					middlewares.POST("/:id/default", middlewareHandler.SetDefaultMiddleware)
					middlewares.GET("/:id/logs", middlewareHandler.GetInstallLogs)

					jdk := middlewares.Group("/jdk")
					{
						jdk.POST("/detect", middlewareHandler.DetectJDK)
						jdk.GET("/versions", middlewareHandler.GetAvailableJDKVersions)
						jdk.POST("/install", middlewareHandler.InstallJDK)
					}

					redis := middlewares.Group("/redis")
					{
						redis.POST("/detect", middlewareHandler.DetectRedis)
						redis.GET("/versions", middlewareHandler.GetAvailableRedisVersions)
						redis.POST("/install", middlewareHandler.InstallRedis)
					}
				}

				gameHandler := NewGameHandler()
				{
					game := authorized.Group("/game")
					{
						game.GET("/player", gameHandler.GetPlayer)
						game.GET("/player/stats", gameHandler.GetPlayerStats)
						game.GET("/achievements", gameHandler.ListAchievements)
						game.GET("/player/achievements", gameHandler.GetPlayerAchievements)
						game.GET("/quests", gameHandler.ListQuests)
						game.GET("/player/quests", gameHandler.GetPlayerQuests)
						game.POST("/quests/:id/claim", gameHandler.ClaimQuestReward)
						game.POST("/quests/refresh", gameHandler.RefreshDailyQuests)
						game.GET("/items", gameHandler.ListItems)
						game.GET("/player/inventory", gameHandler.GetPlayerInventory)
						game.POST("/items/buy", gameHandler.BuyItem)
						game.POST("/items/:id/use", gameHandler.UseItem)
						game.GET("/bosses", gameHandler.ListBosses)
						game.POST("/bosses/battle", gameHandler.StartBossBattle)
						game.POST("/bosses/battle/:id/attack", gameHandler.AttackBoss)
						game.POST("/bosses/battle/:id/claim", gameHandler.ClaimBossReward)
						game.GET("/player/battles", gameHandler.GetPlayerBattles)
						game.GET("/skills", gameHandler.ListSkills)
						game.GET("/player/skills", gameHandler.GetPlayerSkills)
						game.GET("/logs", gameHandler.GetGameLogs)
						game.GET("/leaderboard", gameHandler.GetLeaderboard)
					}
				}
			}
		}
	}
