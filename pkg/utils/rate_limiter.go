package utils

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// ConnectionLimiter 连接数限制器
type ConnectionLimiter struct {
	maxConnections int
	connections    map[string]int
	mu             sync.RWMutex
}

// NewConnectionLimiter 创建连接数限制器
func NewConnectionLimiter(maxConnections int) *ConnectionLimiter {
	return &ConnectionLimiter{
		maxConnections: maxConnections,
		connections:    make(map[string]int),
	}
}

// TryAccept 尝试接受连接
func (cl *ConnectionLimiter) TryAccept(userID string) bool {
	cl.mu.Lock()
	defer cl.mu.Unlock()

	if cl.maxConnections <= 0 {
		return true
	}

	current := cl.connections[userID]
	if current >= cl.maxConnections {
		return false
	}
	cl.connections[userID] = current + 1
	return true
}

// Release 释放连接
func (cl *ConnectionLimiter) Release(userID string) {
	cl.mu.Lock()
	defer cl.mu.Unlock()

	if current, exists := cl.connections[userID]; exists && current > 0 {
		cl.connections[userID] = current - 1
	}
}

// GetConnectionCount 获取用户当前连接数
func (cl *ConnectionLimiter) GetConnectionCount(userID string) int {
	cl.mu.RLock()
	defer cl.mu.RUnlock()
	return cl.connections[userID]
}

// BandwidthLimiter 带宽限制器
type BandwidthLimiter struct {
	uploadLimiter   *rate.Limiter
	downloadLimiter *rate.Limiter
	uploadLimit     int64
	downloadLimit   int64
}

// NewBandwidthLimiter 创建带宽限制器
func NewBandwidthLimiter(uploadBytesPerSec, downloadBytesPerSec int64) *BandwidthLimiter {
	bl := &BandwidthLimiter{
		uploadLimit:   uploadBytesPerSec,
		downloadLimit: downloadBytesPerSec,
	}

	if uploadBytesPerSec > 0 {
		bl.uploadLimiter = rate.NewLimiter(rate.Limit(uploadBytesPerSec), int(uploadBytesPerSec))
	}
	if downloadBytesPerSec > 0 {
		bl.downloadLimiter = rate.NewLimiter(rate.Limit(downloadBytesPerSec), int(downloadBytesPerSec))
	}

	return bl
}

// WaitUpload 等待上传带宽
func (bl *BandwidthLimiter) WaitUpload(bytes int) bool {
	if bl.uploadLimiter == nil {
		return true
	}
	return bl.uploadLimiter.WaitN(nil, bytes) == nil
}

// WaitDownload 等待下载带宽
func (bl *BandwidthLimiter) WaitDownload(bytes int) bool {
	if bl.downloadLimiter == nil {
		return true
	}
	return bl.downloadLimiter.WaitN(nil, bytes) == nil
}

// SetLimits 更新带宽限制
func (bl *BandwidthLimiter) SetLimits(uploadBytesPerSec, downloadBytesPerSec int64) {
	if uploadBytesPerSec != bl.uploadLimit {
		bl.uploadLimit = uploadBytesPerSec
		if uploadBytesPerSec > 0 {
			bl.uploadLimiter = rate.NewLimiter(rate.Limit(uploadBytesPerSec), int(uploadBytesPerSec))
		} else {
			bl.uploadLimiter = nil
		}
	}

	if downloadBytesPerSec != bl.downloadLimit {
		bl.downloadLimit = downloadBytesPerSec
		if downloadBytesPerSec > 0 {
			bl.downloadLimiter = rate.NewLimiter(rate.Limit(downloadBytesPerSec), int(downloadBytesPerSec))
		} else {
			bl.downloadLimiter = nil
		}
	}
}

// UserLimiter 用户级别的限速管理器
type UserLimiter struct {
	connectionLimiter *ConnectionLimiter
	bandwidthLimiters map[string]*BandwidthLimiter
	defaultUpload     int64
	defaultDownload   int64
	mu                sync.RWMutex
}

// NewUserLimiter 创建用户限速管理器
func NewUserLimiter(maxConnections int, defaultUpload, defaultDownload int64) *UserLimiter {
	return &UserLimiter{
		connectionLimiter: NewConnectionLimiter(maxConnections),
		bandwidthLimiters: make(map[string]*BandwidthLimiter),
		defaultUpload:     defaultUpload,
		defaultDownload:   defaultDownload,
	}
}

// GetBandwidthLimiter 获取用户带宽限制器
func (ul *UserLimiter) GetBandwidthLimiter(userID string) *BandwidthLimiter {
	ul.mu.RLock()
	limiter, exists := ul.bandwidthLimiters[userID]
	ul.mu.RUnlock()

	if exists {
		return limiter
	}

	ul.mu.Lock()
	defer ul.mu.Unlock()

	if limiter, exists := ul.bandwidthLimiters[userID]; exists {
		return limiter
	}

	limiter = NewBandwidthLimiter(ul.defaultUpload, ul.defaultDownload)
	ul.bandwidthLimiters[userID] = limiter
	return limiter
}

// SetUserBandwidth 设置用户带宽限制
func (ul *UserLimiter) SetUserBandwidth(userID string, uploadBytesPerSec, downloadBytesPerSec int64) {
	ul.mu.Lock()
	defer ul.mu.Unlock()

	if limiter, exists := ul.bandwidthLimiters[userID]; exists {
		limiter.SetLimits(uploadBytesPerSec, downloadBytesPerSec)
	} else {
		ul.bandwidthLimiters[userID] = NewBandwidthLimiter(uploadBytesPerSec, downloadBytesPerSec)
	}
}

// TryAcceptConnection 尝试接受用户连接
func (ul *UserLimiter) TryAcceptConnection(userID string) bool {
	return ul.connectionLimiter.TryAccept(userID)
}

// ReleaseConnection 释放用户连接
func (ul *UserLimiter) ReleaseConnection(userID string) {
	ul.connectionLimiter.Release(userID)
}

// GetUserConnections 获取用户连接数
func (ul *UserLimiter) GetUserConnections(userID string) int {
	return ul.connectionLimiter.GetConnectionCount(userID)
}

// CleanupIdle 清理空闲用户的限速器
func (ul *UserLimiter) CleanupIdle(idleDuration time.Duration) {
	// 可以基于最后使用时间清理，这里简化实现
}
