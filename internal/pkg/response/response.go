// Package response 提供统一的 HTTP 响应封装
// 基于 Gin 框架，规范 API 接口的返回格式，
// 支持成功响应、错误响应和分页响应。
package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// R 统一响应结构
// 所有 API 接口都使用此结构返回数据
type R struct {
	// Code 业务状态码，0 表示成功，非 0 表示失败
	Code int `json:"code"`
	// Message 响应消息
	Message string `json:"message"`
	// Data 响应数据，可选字段
	Data interface{} `json:"data,omitempty"`
}

// OK 返回成功响应
// 使用 HTTP 200 状态码，业务码为 0
//
// 参数:
//   - c: Gin 上下文对象
//   - data: 响应数据
func OK(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, R{
		Code:    0,
		Message: "success",
		Data:    data,
	})
}

// Fail 返回失败响应
// 使用指定的 HTTP 状态码，业务码为 -1
//
// 参数:
//   - c: Gin 上下文对象
//   - httpCode: HTTP 状态码
//   - msg: 错误消息
func Fail(c *gin.Context, httpCode int, msg string) {
	c.JSON(httpCode, R{
		Code:    -1,
		Message: msg,
	})
}

// FailWithCode 返回带自定义业务码的失败响应
// 支持区分不同类型的业务错误
//
// 参数:
//   - c: Gin 上下文对象
//   - httpCode: HTTP 状态码
//   - bizCode: 业务错误码
//   - msg: 错误消息
func FailWithCode(c *gin.Context, httpCode int, bizCode int, msg string) {
	c.JSON(httpCode, R{
		Code:    bizCode,
		Message: msg,
	})
}

// PageResult 分页查询结果结构
// 用于返回列表数据和分页信息
type PageResult struct {
	// List 数据列表
	List interface{} `json:"list"`
	// Total 总记录数
	Total int64 `json:"total"`
	// Page 当前页码
	Page int `json:"page"`
	// Size 每页大小
	Size int `json:"size"`
}

// OKPage 返回分页成功响应
// 封装分页信息并调用 OK 方法返回
//
// 参数:
//   - c: Gin 上下文对象
//   - list: 数据列表
//   - total: 总记录数
//   - page: 当前页码
//   - size: 每页大小
func OKPage(c *gin.Context, list interface{}, total int64, page, size int) {
	OK(c, PageResult{
		List:  list,
		Total: total,
		Page:  page,
		Size:  size,
	})
}
