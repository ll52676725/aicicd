// Package middleware 提供 HTTP 中间件功能
// 包含 JWT 认证中间件、管理员权限中间件和 CORS 跨域中间件，
// 以及从 Gin 上下文中提取用户信息的辅助函数。
package middleware

import (
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// CORS 跨域资源共享中间件
// 允许所有来源的跨域请求，适用于开发环境和API服务场景
// 配置了常用的HTTP方法和请求头，预检请求缓存12小时
func CORS() gin.HandlerFunc {
	return cors.New(cors.Config{
		AllowOrigins:     []string{"*"},                                                          // 允许所有来源
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS", "PATCH"},         // 允许的HTTP方法
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization", "Accept"},        // 允许的请求头
		ExposeHeaders:    []string{"Content-Length"},                                            // 暴露给前端的响应头
		AllowCredentials: true,                                                                  // 允许携带认证信息
		MaxAge:           12 * time.Hour,                                                        // 预检请求缓存时间
	})
}
