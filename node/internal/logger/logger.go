package logger

import (
	"aldux-proxy/node/internal/manager"
	"fmt"
	"sync"
	"time"
)

// NodeLogger 节点日志管理器
type NodeLogger struct {
	managerClient *manager.ManagerClient
	logBuffer     []*manager.LogEntry
	bufferSize    int
	mu            sync.Mutex

	reportInterval time.Duration
}

// NewNodeLogger 创建日志管理器
func NewNodeLogger(managerClient *manager.ManagerClient, reportInterval time.Duration, bufferSize int) *NodeLogger {
	return &NodeLogger{
		managerClient:  managerClient,
		logBuffer:      make([]*manager.LogEntry, 0, bufferSize),
		bufferSize:     bufferSize,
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

	fmt.Printf("[%s] %s: %s\n", level, module, message)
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
			fmt.Printf("Failed to report logs: %v\n", err)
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
