// Package logger 提供统一的日志管理功能
// 基于 zap 日志库实现，支持控制台和文件输出，
// 可配置日志级别、输出格式和日志文件目录。
package logger

import (
	"os"
	"path/filepath"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// L 全局日志实例，提供便捷的日志访问入口
var L *zap.SugaredLogger

// Init 初始化日志系统
//
// 参数:
//   - level: 日志级别，支持 debug/info/warn/error/dpanic/panic/fatal
//   - format: 输出格式，"console" 为控制台格式，其他值为 JSON 格式
//   - logDir: 日志文件目录，为空则不输出到文件
//
// 返回:
//   - error: 初始化失败时返回错误信息
func Init(level, format, logDir string) error {
	// 解析日志级别，解析失败则默认使用 Info 级别
	var zapLevel zapcore.Level
	if err := zapLevel.UnmarshalText([]byte(level)); err != nil {
		zapLevel = zapcore.InfoLevel
	}

	// 配置日志编码器
	var encoder zapcore.Encoder
	encoderConfig := zap.NewProductionEncoderConfig()
	encoderConfig.TimeKey = "ts"
	encoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder

	// 根据格式选择编码器类型
	if format == "console" {
		encoder = zapcore.NewConsoleEncoder(encoderConfig)
	} else {
		encoder = zapcore.NewJSONEncoder(encoderConfig)
	}

	// 初始化核心日志输出列表，默认输出到控制台
	cores := []zapcore.Core{
		zapcore.NewCore(encoder, zapcore.AddSync(os.Stdout), zapLevel),
	}

	// 如果配置了日志目录，则添加文件输出
	if logDir != "" {
		// 确保日志目录存在
		if err := os.MkdirAll(logDir, 0755); err != nil {
			return err
		}
		// 打开日志文件，以追加模式写入
		logFile := filepath.Join(logDir, "cicd.log")
		f, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		// 将文件输出添加到核心列表
		cores = append(cores, zapcore.NewCore(encoder, zapcore.AddSync(f), zapLevel))
	}

	// 合并多个输出核心
	core := zapcore.NewTee(cores...)
	// 创建日志实例，添加调用者信息和错误级别的堆栈跟踪
	logger := zap.New(core, zap.AddCaller(), zap.AddStacktrace(zapcore.ErrorLevel))
	// 转换为 SugaredLogger 以支持更便捷的 API
	L = logger.Sugar()

	return nil
}

// Sync 刷新日志缓冲区，确保所有日志都被写入输出
// 应在程序退出前调用以避免日志丢失
func Sync() {
	if L != nil {
		// 忽略同步错误，通常是由于标准输出无法同步导致的
		_ = L.Sync()
	}
}
