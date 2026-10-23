package utils

import (
	"sync"
	"time"
)

// CircuitState 熔断器状态。
type CircuitState int

const (
	// CircuitClosed 闭合：允许所有请求。
	CircuitClosed CircuitState = iota
	// CircuitOpen 打开：拒绝请求，等待恢复期。
	CircuitOpen
	// CircuitHalfOpen 半开：放行一个探测请求，成功则闭合，失败则重新打开。
	CircuitHalfOpen
)

// CircuitBreaker 通用熔断器（架构评审 1.2 遗留项）。
//
// 语义：连续失败达到阈值后打开熔断（拒绝后续调用，防止对已故障依赖反复发起
// 无意义请求）；经过恢复期进入半开，放行单个探测请求；探测成功则闭合，
// 失败则重新打开并重置恢复计时。
//
// 线程安全，可被多个 goroutine 并发使用。
type CircuitBreaker struct {
	mu              sync.Mutex
	state           CircuitState
	failures        int
	threshold       int
	recoveryTimeout time.Duration
	lastFailureAt   time.Time
}

// NewCircuitBreaker 创建熔断器。
//
//	threshold       连续失败阈值，达到后开路（<=0 时默认 5）
//	recoveryTimeout 开路后进入半开的等待时长（<=0 时默认 30s）
func NewCircuitBreaker(threshold int, recoveryTimeout time.Duration) *CircuitBreaker {
	if threshold <= 0 {
		threshold = 5
	}
	if recoveryTimeout <= 0 {
		recoveryTimeout = 30 * time.Second
	}
	return &CircuitBreaker{
		state:           CircuitClosed,
		threshold:       threshold,
		recoveryTimeout: recoveryTimeout,
	}
}

// Allow 判断本次调用是否放行。开路且已过恢复期时进入半开并放行一个探测请求。
func (cb *CircuitBreaker) Allow() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {
	case CircuitClosed:
		return true
	case CircuitOpen:
		if time.Since(cb.lastFailureAt) >= cb.recoveryTimeout {
			cb.state = CircuitHalfOpen
			return true
		}
		return false
	case CircuitHalfOpen:
		return true
	}
	return true
}

// Success 记录一次成功：清空连续失败计数；半开时闭合。
func (cb *CircuitBreaker) Success() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.failures = 0
	if cb.state == CircuitHalfOpen {
		cb.state = CircuitClosed
	}
}

// Failure 记录一次失败：失败计数递增，达到阈值时开路。
func (cb *CircuitBreaker) Failure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.failures++
	cb.lastFailureAt = time.Now()
	if cb.failures >= cb.threshold {
		cb.state = CircuitOpen
	}
}

// State 返回当前状态。
func (cb *CircuitBreaker) State() CircuitState {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.state
}

// FailureCount 返回当前连续失败次数。
func (cb *CircuitBreaker) FailureCount() int {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.failures
}

// StateName 返回状态的可读名称，便于日志与监控。
func (cb *CircuitBreaker) StateName() string {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	switch cb.state {
	case CircuitClosed:
		return "closed"
	case CircuitOpen:
		return "open"
	case CircuitHalfOpen:
		return "half-open"
	}
	return "unknown"
}
