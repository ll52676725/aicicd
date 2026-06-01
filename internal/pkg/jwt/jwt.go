// Package jwt 提供 JSON Web Token 的生成与解析功能
// 用于用户身份认证和授权，支持自定义声明信息。
package jwt

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// jwtSecret JWT 签名密钥，用于生成和验证 token
var jwtSecret []byte

// Claims JWT 自定义声明结构
// 包含用户基本信息和标准 JWT 声明
type Claims struct {
	// UserID 用户唯一标识
	UserID uint `json:"user_id"`
	// Username 用户名
	Username string `json:"username"`
	// Role 用户角色，用于权限控制
	Role string `json:"role"`
	// RegisteredClaims 标准 JWT 声明（过期时间、签发时间等）
	jwt.RegisteredClaims
}

// Init 初始化 JWT 密钥
//
// 参数:
//   - secret: 用于签名的密钥字符串
func Init(secret string) {
	jwtSecret = []byte(secret)
}

// GenerateToken 生成 JWT 令牌
//
// 参数:
//   - userID: 用户ID
//   - username: 用户名
//   - role: 用户角色
//   - ttlHours: 令牌有效期（小时）
//
// 返回:
//   - string: 生成的 JWT 令牌字符串
//   - error: 生成失败时返回错误信息
func GenerateToken(userID uint, username, role string, ttlHours int) (string, error) {
	now := time.Now()
	// 构建 JWT 声明
	claims := Claims{
		UserID:   userID,
		Username: username,
		Role:     role,
		RegisteredClaims: jwt.RegisteredClaims{
			// 设置过期时间
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(ttlHours) * time.Hour)),
			// 设置签发时间
			IssuedAt: jwt.NewNumericDate(now),
			// 设置生效时间
			NotBefore: jwt.NewNumericDate(now),
		},
	}
	// 使用 HS256 算法创建 token
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	// 使用密钥签名并返回 token 字符串
	return token.SignedString(jwtSecret)
}

// ParseToken 解析并验证 JWT 令牌
//
// 参数:
//   - tokenStr: JWT 令牌字符串
//
// 返回:
//   - *Claims: 解析成功时返回声明信息
//   - error: 解析失败或 token 无效时返回错误信息
func ParseToken(tokenStr string) (*Claims, error) {
	// 解析 token 并验证签名
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		// 验证签名算法是否为 HMAC 类型
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		// 返回用于验证签名的密钥
		return jwtSecret, nil
	})
	if err != nil {
		return nil, err
	}
	// 转换为自定义声明类型并验证 token 有效性
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}
