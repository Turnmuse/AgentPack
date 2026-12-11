package logger

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	defaultLogger *slog.Logger
	logFilePath   string
	logFileHandle *os.File
)

// Init 初始化 AgentPack 开发者侧结构化日志（支持终端调试输出 + 本地日志文件落盘排障）
func Init(verbose bool) {
	level := slog.LevelInfo
	if verbose || strings.EqualFold(os.Getenv("AGENTPACK_LOG_LEVEL"), "debug") {
		level = slog.LevelDebug
	}

	logDir := resolveLogDir()
	_ = os.MkdirAll(logDir, 0755)
	logFilePath = filepath.Join(logDir, fmt.Sprintf("agentpack-%s.log", time.Now().Format("2006-01-02")))

	f, err := os.OpenFile(logFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	var writer io.Writer
	if err == nil {
		logFileHandle = f
		if verbose {
			writer = io.MultiWriter(f, os.Stderr)
		} else {
			writer = f
		}
	} else {
		logFilePath = ""
		if verbose {
			writer = os.Stderr
		} else {
			writer = io.Discard
		}
	}

	handler := slog.NewTextHandler(writer, &slog.HandlerOptions{Level: level})
	defaultLogger = slog.New(handler)
}

func resolveLogDir() string {
	if custom := strings.TrimSpace(os.Getenv("AGENTPACK_LOG_DIR")); custom != "" {
		return custom
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".agentpack", "logs")
	}
	return filepath.Join(os.TempDir(), "agentpack-logs")
}

func Close() {
	if logFileHandle != nil {
		_ = logFileHandle.Close()
		logFileHandle = nil
	}
}

func LogPath() string {
	return logFilePath
}

func Info(msg string, args ...any) {
	if defaultLogger != nil {
		defaultLogger.Info(msg, args...)
	}
}

func Debug(msg string, args ...any) {
	if defaultLogger != nil {
		defaultLogger.Debug(msg, args...)
	}
}

func Warn(msg string, args ...any) {
	if defaultLogger != nil {
		defaultLogger.Warn(msg, args...)
	}
}

func Error(msg string, args ...any) {
	if defaultLogger != nil {
		defaultLogger.Error(msg, args...)
	}
}
