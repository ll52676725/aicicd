package api

import (
	"net/http"

	"github.com/cicd/cicd/internal/middleware"
	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/jwt"
	"github.com/cicd/cicd/internal/pkg/logger"
	"github.com/cicd/cicd/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// AuthHandler 认证相关API处理器
type AuthHandler struct{}

// NewAuthHandler 创建认证处理器实例
func NewAuthHandler() *AuthHandler {
	return &AuthHandler{}
}

// LoginRequest 登录请求参数
type LoginRequest struct {
	Username string `json:"username" binding:"required"` // 用户名
	Password string `json:"password" binding:"required"` // 密码
}

// LoginResponse 登录成功响应数据
type LoginResponse struct {
	Token    string     `json:"token"`     // JWT令牌
	UserInfo model.User `json:"user_info"` // 用户信息
}

// Login 用户登录接口
// POST /api/v1/auth/login
// 验证用户名和密码，返回JWT令牌和用户信息
func (h *AuthHandler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][登录] 请求参数错误: %v", err)
		response.Fail(c, http.StatusBadRequest, "invalid request")
		return
	}

	// 查询用户，同时检查用户状态是否启用
	var user model.User
	if err := model.DB.Where("username = ? AND status = 1", req.Username).First(&user).Error; err != nil {
		logger.L.Warnf("[API][登录] 用户不存在或已禁用: %s", req.Username)
		response.Fail(c, http.StatusUnauthorized, "invalid username or password")
		return
	}

	// 验证密码
	if !user.CheckPassword(req.Password) {
		logger.L.Warnf("[API][登录] 密码错误: %s", req.Username)
		response.Fail(c, http.StatusUnauthorized, "invalid username or password")
		return
	}

	// 生成JWT令牌，有效期24小时
	token, err := jwt.GenerateToken(user.ID, user.Username, user.Role, 24)
	if err != nil {
		logger.L.Errorf("[API][登录] 生成Token失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "generate token failed")
		return
	}

	logger.L.Infof("[API][登录] 用户登录成功: %s (ID:%d)", user.Username, user.ID)
	response.OK(c, LoginResponse{
		Token:    token,
		UserInfo: user,
	})
}

// RegisterRequest 注册请求参数
type RegisterRequest struct {
	Username string `json:"username" binding:"required,min=3,max=64"` // 用户名，3-64个字符
	Password string `json:"password" binding:"required,min=6"`       // 密码，至少6个字符
	Nickname string `json:"nickname"`                                 // 昵称
	Email    string `json:"email"`                                    // 邮箱
}

// Register 用户注册接口
// POST /api/v1/auth/register
// 创建新用户，默认角色为viewer
func (h *AuthHandler) Register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][注册] 请求参数错误: %v", err)
		response.Fail(c, http.StatusBadRequest, "invalid request: "+err.Error())
		return
	}

	// 检查用户名是否已存在
	var count int64
	model.DB.Model(&model.User{}).Where("username = ?", req.Username).Count(&count)
	if count > 0 {
		logger.L.Warnf("[API][注册] 用户名已存在: %s", req.Username)
		response.Fail(c, http.StatusConflict, "username already exists")
		return
	}

	// 创建新用户，默认角色为viewer
	user := model.User{
		Username: req.Username,
		Nickname: req.Nickname,
		Email:    req.Email,
		Role:     "viewer",
		Status:   1,
	}
	if err := user.SetPassword(req.Password); err != nil {
		logger.L.Errorf("[API][注册] 密码加密失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "set password failed")
		return
	}

	if err := model.DB.Create(&user).Error; err != nil {
		logger.L.Errorf("[API][注册] 创建用户失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "create user failed")
		return
	}

	logger.L.Infof("[API][注册] 用户注册成功: %s (ID:%d)", user.Username, user.ID)
	response.OK(c, user)
}

// Profile 获取当前用户信息接口
// GET /api/v1/users/profile
func (h *AuthHandler) Profile(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var user model.User
	if err := model.DB.First(&user, userID).Error; err != nil {
		logger.L.Warnf("[API][用户] 用户不存在: ID=%d", userID)
		response.Fail(c, http.StatusNotFound, "user not found")
		return
	}
	response.OK(c, user)
}

// ChangePasswordRequest 修改密码请求参数
type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" binding:"required"` // 旧密码
	NewPassword string `json:"new_password" binding:"required,min=6"` // 新密码，至少6个字符
}

// ChangePassword 修改密码接口
// PUT /api/v1/users/password
func (h *AuthHandler) ChangePassword(c *gin.Context) {
	var req ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.L.Warnf("[API][密码] 请求参数错误: %v", err)
		response.Fail(c, http.StatusBadRequest, "invalid request")
		return
	}

	userID := middleware.GetUserID(c)
	var user model.User
	if err := model.DB.First(&user, userID).Error; err != nil {
		logger.L.Warnf("[API][密码] 用户不存在: ID=%d", userID)
		response.Fail(c, http.StatusNotFound, "user not found")
		return
	}

	// 验证旧密码
	if !user.CheckPassword(req.OldPassword) {
		logger.L.Warnf("[API][密码] 旧密码错误: ID=%d", userID)
		response.Fail(c, http.StatusBadRequest, "old password incorrect")
		return
	}

	// 设置新密码
	if err := user.SetPassword(req.NewPassword); err != nil {
		logger.L.Errorf("[API][密码] 密码加密失败: %v", err)
		response.Fail(c, http.StatusInternalServerError, "set password failed")
		return
	}

	model.DB.Save(&user)
	logger.L.Infof("[API][密码] 密码修改成功: ID=%d", userID)
	response.OK(c, nil)
}
