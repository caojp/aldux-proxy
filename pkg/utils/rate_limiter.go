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
//
// 未配置的方向（limit <= 0）limiter 为 nil，Wait* 直接放行。
type BandwidthLimiter struct {
	uploadLimiter   *rate.Limiter
	downloadLimiter *rate.Limiter
	uploadLimit     int64
	downloadLimit   int64

	mu       sync.Mutex
	lastUsed time.Time
}

// NewBandwidthLimiter 创建带宽限制器
func NewBandwidthLimiter(uploadBytesPerSec, downloadBytesPerSec int64) *BandwidthLimiter {
	return &BandwidthLimiter{
		uploadLimit:     uploadBytesPerSec,
		downloadLimit:   downloadBytesPerSec,
		uploadLimiter:   newByteLimiter(uploadBytesPerSec),
		downloadLimiter: newByteLimiter(downloadBytesPerSec),
		lastUsed:        time.Now(),
	}
}

// newByteLimiter 按字节速率创建限流桶；rate <= 0 表示不限速，返回 nil。
func newByteLimiter(bytesPerSec int64) *rate.Limiter {
	if bytesPerSec <= 0 {
		return nil
	}
	// 桶容量取一秒的量，允许瞬时突发到一整秒的带宽
	return rate.NewLimiter(rate.Limit(bytesPerSec), int(bytesPerSec))
}

// WaitUpload 等待上传带宽
func (bl *BandwidthLimiter) WaitUpload(bytes int) bool {
	bl.touch()
	if bl.uploadLimiter == nil {
		return true
	}
	return bl.uploadLimiter.WaitN(nil, bytes) == nil
}

// WaitDownload 等待下载带宽
func (bl *BandwidthLimiter) WaitDownload(bytes int) bool {
	bl.touch()
	if bl.downloadLimiter == nil {
		return true
	}
	return bl.downloadLimiter.WaitN(nil, bytes) == nil
}

// SetLimits 更新带宽限制
func (bl *BandwidthLimiter) SetLimits(uploadBytesPerSec, downloadBytesPerSec int64) {
	bl.mu.Lock()
	defer bl.mu.Unlock()

	if uploadBytesPerSec != bl.uploadLimit {
		bl.uploadLimit = uploadBytesPerSec
		bl.uploadLimiter = newByteLimiter(uploadBytesPerSec)
	}

	if downloadBytesPerSec != bl.downloadLimit {
		bl.downloadLimit = downloadBytesPerSec
		bl.downloadLimiter = newByteLimiter(downloadBytesPerSec)
	}
}

// touch 记录最后一次使用时间
func (bl *BandwidthLimiter) touch() {
	bl.mu.Lock()
	bl.lastUsed = time.Now()
	bl.mu.Unlock()
}

// idleFor 返回距最后一次使用的时长
func (bl *BandwidthLimiter) idleFor() time.Duration {
	bl.mu.Lock()
	defer bl.mu.Unlock()
	return time.Since(bl.lastUsed)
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

// GetBandwidthLimiter 获取用户带宽限制器，不存在时按默认带宽创建
func (ul *UserLimiter) GetBandwidthLimiter(userID string) *BandwidthLimiter {
	ul.mu.RLock()
	limiter, exists := ul.bandwidthLimiters[userID]
	ul.mu.RUnlock()

	if exists {
		return limiter
	}

	ul.mu.Lock()
	defer ul.mu.Unlock()

	// 双重检查：加锁期间可能已被其他 goroutine 建好，
	// 直接覆盖会丢掉对方已累积的令牌状态。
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
		return
	}
	ul.bandwidthLimiters[userID] = NewBandwidthLimiter(uploadBytesPerSec, downloadBytesPerSec)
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

// CleanupIdle 清理空闲用户的限速器，返回被清理的数量。
//
// 带宽限速桶是按用户动态创建的，不清理会随历史用户数持续增长。
// 仍有活跃连接的用户不会被清理。
func (ul *UserLimiter) CleanupIdle(idleDuration time.Duration) int {
	ul.mu.Lock()
	defer ul.mu.Unlock()

	removed := 0
	for userID, limiter := range ul.bandwidthLimiters {
		if ul.connectionLimiter.GetConnectionCount(userID) > 0 {
			continue
		}
		if limiter.idleFor() >= idleDuration {
			delete(ul.bandwidthLimiters, userID)
			removed++
		}
	}
	return removed
}
