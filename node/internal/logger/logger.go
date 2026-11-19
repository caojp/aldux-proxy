package logger

import (
	"aldux-proxy/node/internal/manager"
	"aldux-proxy/pkg/console"
	"sync"
	"time"
)

// NodeLogger 节点日志管理器
type NodeLogger struct {
	managerClient *manager.ManagerClient
	logBuffer     []*manager.LogEntry
	bufferSize    int
	mu            sync.Mutex
	log           *console.Logger

	reportInterval time.Duration
}

// NewNodeLogger 创建日志管理器
func NewNodeLogger(managerClient *manager.ManagerClient, reportInterval time.Duration, bufferSize int) *NodeLogger {
	return &NodeLogger{
		managerClient:  managerClient,
		logBuffer:      make([]*manager.LogEntry, 0, bufferSize),
		bufferSize:     bufferSize,
		log:            console.New(""),
		reportInterval: reportInterval,
	}
}

// Log 记录日志
func (nl *NodeLogger) Log(level, message, username, connectionID, module string, metadata map[string]string) {
	entry := &manager.LogEntry{
		Level:        level,
		Message:      message,
		Username:     username,
		ConnectionID: connectionID,
		Timestamp:    time.Now(),
		Module:       module,
		Metadata:     metadata,
	}

	nl.mu.Lock()
	nl.logBuffer = append(nl.logBuffer, entry)
	nl.mu.Unlock()

	// ERROR级别日志立即上报
	if level == "ERROR" || level == "FATAL" {
		go nl.flush()
	}

	// 模块标签交由 console 渲染，用户/连接等上下文以结构化属性追加
	args := make([]any, 0, 4+len(metadata)*2)
	args = append(args, "module", module)
	if username != "" {
		args = append(args, "user", username)
	}
	if connectionID != "" {
		args = append(args, "connection", connectionID)
	}
	for k, v := range metadata {
		args = append(args, k, v)
	}
	nl.log.Log(level, message, args...)
}

// Debug 记录调试日志
func (nl *NodeLogger) Debug(message, username, connectionID, module string) {
	nl.Log("DEBUG", message, username, connectionID, module, nil)
}

// Info 记录信息日志
func (nl *NodeLogger) Info(message, username, connectionID, module string) {
	nl.Log("INFO", message, username, connectionID, module, nil)
}

// Warn 记录警告日志
func (nl *NodeLogger) Warn(message, username, connectionID, module string) {
	nl.Log("WARN", message, username, connectionID, module, nil)
}

// Error 记录错误日志
func (nl *NodeLogger) Error(message, username, connectionID, module string, err error) {
	metadata := map[string]string{}
	if err != nil {
		metadata["error"] = err.Error()
	}
	nl.Log("ERROR", message, username, connectionID, module, metadata)
}

// Fatal 记录致命错误日志
func (nl *NodeLogger) Fatal(message, username, connectionID, module string, err error) {
	metadata := map[string]string{}
	if err != nil {
		metadata["error"] = err.Error()
	}
	nl.Log("FATAL", message, username, connectionID, module, metadata)
}

// flush 上报日志到Manager
func (nl *NodeLogger) flush() {
	nl.mu.Lock()
	if len(nl.logBuffer) == 0 {
		nl.mu.Unlock()
		return
	}

	logsToSend := nl.logBuffer
	nl.logBuffer = make([]*manager.LogEntry, 0, nl.bufferSize)
	nl.mu.Unlock()

	// 过滤出需要上报的日志（DEBUG不上报）
	logsToReport := make([]*manager.LogEntry, 0, len(logsToSend))
	for _, log := range logsToSend {
		if log.Level != "DEBUG" {
			logsToReport = append(logsToReport, log)
		}
	}

	if len(logsToReport) > 0 {
		if err := nl.managerClient.ReportLogs(logsToReport); err != nil {
			nl.log.Warn("failed to report logs", "module", "Logger", "error", err)
			// 失败时放回缓冲区
			nl.mu.Lock()
			nl.logBuffer = append(logsToSend, nl.logBuffer...)
			nl.mu.Unlock()
		}
	}
}

// StartReportLoop 开始日志上报循环
func (nl *NodeLogger) StartReportLoop() {
	ticker := time.NewTicker(nl.reportInterval)
	go func() {
		for range ticker.C {
			nl.flush()
		}
	}()
}

// Flush 强制上报所有日志
func (nl *NodeLogger) Flush() {
	nl.flush()
}

// ScopedLogger 绑定了模块名与用户上下文的日志器。
//
// Log 系列方法的签名是 (message, username, connectionID, module, ...)，而绝大多数
// 调用点都属于某个固定模块、且没有用户上下文，于是全仓出现了 30 多处
// `logger.Info(msg, "", "", "NodeServer")` —— 两个空串参数纯粹是噪音，还容易写错位置。
// 把作用域一次性绑定好，调用点只需关心消息本身。
type ScopedLogger struct {
	nl           *NodeLogger
	module       string
	username     string
	connectionID string
}

// Module 返回绑定到指定模块名的日志器。
func (nl *NodeLogger) Module(module string) *ScopedLogger {
	return &ScopedLogger{nl: nl, module: module}
}

// Module 在保留用户上下文的前提下切换到另一个模块名。
func (s *ScopedLogger) Module(module string) *ScopedLogger {
	return &ScopedLogger{nl: s.nl, module: module, username: s.username, connectionID: s.connectionID}
}

// ForUser 附加用户与连接上下文，便于日志按会话检索。
func (s *ScopedLogger) ForUser(username, connectionID string) *ScopedLogger {
	return &ScopedLogger{nl: s.nl, module: s.module, username: username, connectionID: connectionID}
}

// Debug 记录调试日志
func (s *ScopedLogger) Debug(message string) {
	s.nl.Debug(message, s.username, s.connectionID, s.module)
}

// Info 记录信息日志
func (s *ScopedLogger) Info(message string) {
	s.nl.Info(message, s.username, s.connectionID, s.module)
}

// Warn 记录警告日志
func (s *ScopedLogger) Warn(message string) {
	s.nl.Warn(message, s.username, s.connectionID, s.module)
}

// Error 记录错误日志
func (s *ScopedLogger) Error(message string, err error) {
	s.nl.Error(message, s.username, s.connectionID, s.module, err)
}

// Fatal 记录致命错误日志
func (s *ScopedLogger) Fatal(message string, err error) {
	s.nl.Fatal(message, s.username, s.connectionID, s.module, err)
}
