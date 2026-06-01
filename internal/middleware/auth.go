// Package middleware 提供 HTTP 中间件功能
// 包含 JWT 认证中间件、管理员权限中间件和 CORS 跨域中间件，
// 以及从 Gin 上下文中提取用户信息的辅助函数。
package middleware

import (
	"net/http"
	"strings"

	"github.com/cicd/cicd/internal/pkg/jwt"
	"github.com/cicd/cicd/internal/pkg/logger"
	"github.com/cicd/cicd/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// Auth JWT 认证中间件
// 从请求头或 URL 参数中提取 Token 并验证其有效性
// 支持两种 Token 传递方式：
//   - Authorization: Bearer <token>（推荐，适用于普通 HTTP 请求）
//   - ?token=<token>（用于 WebSocket 连接，因为 WebSocket 不支持自定义请求头）
//
// 验证成功后，将用户信息（user_id, username, role）写入 Gin 上下文
func Auth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := ""

		// 优先从 Authorization 请求头获取 Token
		authHeader := c.GetHeader("Authorization")
		if authHeader != "" {
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) == 2 && parts[0] == "Bearer" {
				token = parts[1]
			}
		}

		// 如果请求头中没有 Token，尝试从 URL 参数获取（用于 WebSocket 连接）
		if token == "" {
			token = c.Query("token")
		}

		// Token 为空，返回未授权错误
		if token == "" {
			logger.L.Warnf("[认证] 请求缺少认证Token: %s %s", c.Request.Method, c.Request.URL.Path)
			response.Fail(c, http.StatusUnauthorized, "missing authorization token")
			c.Abort()
			return
		}

		// 解析并验证 Token
		claims, err := jwt.ParseToken(token)
		if err != nil {
			logger.L.Warnf("[认证] Token验证失败: %v, 路径: %s", err, c.Request.URL.Path)
			response.Fail(c, http.StatusUnauthorized, "invalid token")
			c.Abort()
			return
		}

		// 将用户信息写入上下文，供后续处理器使用
		c.Set("user_id", claims.UserID)
		c.Set("username", claims.Username)
		c.Set("role", claims.Role)
		c.Next()
	}
}

// AdminOnly 管理员权限中间件
// 检查当前用户是否具有管理员角色
// 必须在 Auth 中间件之后使用，因为依赖上下文中的 role 字段
func AdminOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		role, exists := c.Get("role")
		if !exists || role.(string) != "admin" {
			logger.L.Warnf("[权限] 非管理员访问被拒绝: %s %s", c.Request.Method, c.Request.URL.Path)
			response.Fail(c, http.StatusForbidden, "admin access required")
			c.Abort()
			return
		}
		c.Next()
	}
}

// GetUserID 从 Gin 上下文中获取当前登录用户的 ID
//
// 参数:
//   - c: Gin 上下文对象
//
// 返回:
//   - uint: 用户ID，未登录时返回 0
func GetUserID(c *gin.Context) uint {
	id, _ := c.Get("user_id")
	if id == nil {
		return 0
	}
	return id.(uint)
}

// GetUsername 从 Gin 上下文中获取当前登录用户的用户名
//
// 参数:
//   - c: Gin 上下文对象
//
// 返回:
//   - string: 用户名，未登录时返回空字符串
func GetUsername(c *gin.Context) string {
	name, _ := c.Get("username")
	if name == nil {
		return ""
	}
	return name.(string)
}

// GetRole 从 Gin 上下文中获取当前登录用户的角色
//
// 参数:
//   - c: Gin 上下文对象
//
// 返回:
//   - string: 用户角色，未登录时返回空字符串
func GetRole(c *gin.Context) string {
	role, _ := c.Get("role")
	if role == nil {
		return ""
	}
	return role.(string)
}
