package api

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/cicd/cicd/internal/model"
	"github.com/cicd/cicd/internal/pkg/logger"
	"github.com/cicd/cicd/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

// wsUpgrader WebSocket 升级器，允许所有来源的跨域连接
var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

// WSHandler 处理 WebSocket 连接请求，管理构建日志的实时推送
type WSHandler struct {
	hubMap sync.Map // buildID -> *buildLogHub，按构建 ID 管理日志推送中心
}

// NewWSHandler 创建 WebSocket 处理器实例
//
// 返回:
//   - *WSHandler: WebSocket 处理器实例
func NewWSHandler() *WSHandler {
	return &WSHandler{}
}

// buildLogHub 构建日志的 WebSocket 推送中心，管理同一构建的所有客户端连接
type buildLogHub struct {
	clients map[*websocket.Conn]bool // 当前连接的客户端集合
	mu      sync.RWMutex             // 读写锁，保护 clients 并发访问
}

// getHub 获取或创建指定构建 ID 的日志推送中心
//
// 参数:
//   - buildID: 构建 ID
//
// 返回:
//   - *buildLogHub: 日志推送中心实例
func (h *WSHandler) getHub(buildID uint) *buildLogHub {
	val, _ := h.hubMap.LoadOrStore(buildID, &buildLogHub{
		clients: make(map[*websocket.Conn]bool),
	})
	return val.(*buildLogHub)
}

// BuildLogs 处理构建日志的 WebSocket 连接，先推送历史日志，再保持连接等待实时日志
//
// 参数:
//   - c: Gin 上下文，路径参数 id 为构建 ID
func (h *WSHandler) BuildLogs(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		logger.L.Warnf("[API][WS] 建立WebSocket失败，无效构建ID: %s", c.Param("id"))
		response.Fail(c, http.StatusBadRequest, "invalid id")
		return
	}

	conn, err := wsUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		logger.L.Errorf("[API][WS] WebSocket升级失败: build_id=%d, err=%v", id, err)
		return
	}
	defer conn.Close()

	logger.L.Infof("[API][WS] WebSocket连接建立: build_id=%d, remote=%s", id, conn.RemoteAddr())

	hub := h.getHub(uint(id))
	hub.mu.Lock()
	hub.clients[conn] = true
	hub.mu.Unlock()

	defer func() {
		hub.mu.Lock()
		delete(hub.clients, conn)
		hub.mu.Unlock()
	}()

	var logs []model.BuildLog
	model.DB.Where("build_id = ?", id).Order("timestamp ASC").Find(&logs)
	for _, log := range logs {
		if err := conn.WriteJSON(gin.H{
			"stage":     log.Stage,
			"content":   log.Content,
			"timestamp": log.Timestamp,
		}); err != nil {
			return
		}
	}

	for {
		_, _, err := conn.ReadMessage()
		if err != nil {
			break
		}
	}

	logger.L.Infof("[API][WS] WebSocket连接断开: build_id=%d", id)
}

// BroadcastBuildLog 向所有订阅指定构建的 WebSocket 客户端广播日志消息
//
// 参数:
//   - buildID: 构建 ID
//   - stage: 构建阶段名称
//   - content: 日志内容
func BroadcastBuildLog(buildID uint, stage, content string) {
	val, ok := globalWSHub.hubMap.Load(buildID)
	if !ok {
		return
	}
	hub := val.(*buildLogHub)
	msg := gin.H{
		"stage":     stage,
		"content":   content,
		"timestamp": time.Now(),
	}
	hub.mu.RLock()
	defer hub.mu.RUnlock()
	for conn := range hub.clients {
		if err := conn.WriteJSON(msg); err != nil {
			logger.L.Warnf("[API][WS] 广播日志失败: build_id=%d, err=%v", buildID, err)
		}
	}
}

// globalWSHub 全局 WebSocket 中心实例，用于广播构建日志
var globalWSHub = &WSHandler{}

func init() {
	globalWSHub = &WSHandler{}
}
