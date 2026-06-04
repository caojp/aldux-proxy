package repository

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	blacklistKeyPrefix = "token_blacklist:"
)

// BlacklistRepositoryInterface Token黑名单仓库接口
type BlacklistRepositoryInterface interface {
	Add(tokenID string, expireTime time.Time) error
	Remove(tokenID string) error
	Exists(tokenID string) (bool, error)
	CleanupExpired() error
}

// MemoryBlacklistRepository 内存黑名单仓库（默认实现）
type MemoryBlacklistRepository struct {
	blacklist map[string]time.Time
}

// NewMemoryBlacklistRepository 创建内存黑名单仓库
func NewMemoryBlacklistRepository() *MemoryBlacklistRepository {
	return &MemoryBlacklistRepository{
		blacklist: make(map[string]time.Time),
	}
}

// Add 添加Token到黑名单
func (r *MemoryBlacklistRepository) Add(tokenID string, expireTime time.Time) error {
	r.blacklist[tokenID] = expireTime
	return nil
}

// Remove 从黑名单移除Token
func (r *MemoryBlacklistRepository) Remove(tokenID string) error {
	delete(r.blacklist, tokenID)
	return nil
}

// Exists 检查Token是否在黑名单中
func (r *MemoryBlacklistRepository) Exists(tokenID string) (bool, error) {
	expireTime, exists := r.blacklist[tokenID]
	if !exists {
		return false, nil
	}
	// 如果已过期，自动清理
	if time.Now().After(expireTime) {
		delete(r.blacklist, tokenID)
		return false, nil
	}
	return true, nil
}

// CleanupExpired 清理过期的Token
func (r *MemoryBlacklistRepository) CleanupExpired() error {
	now := time.Now()
	for tokenID, expireTime := range r.blacklist {
		if now.After(expireTime) {
			delete(r.blacklist, tokenID)
		}
	}
	return nil
}

// RedisBlacklistRepository Redis黑名单仓库
type RedisBlacklistRepository struct {
	client *redis.Client
	ctx    context.Context
}

// NewRedisBlacklistRepository 创建Redis黑名单仓库
func NewRedisBlacklistRepository(redisClient *redis.Client) *RedisBlacklistRepository {
	return &RedisBlacklistRepository{
		client: redisClient,
		ctx:    context.Background(),
	}
}

// Add 添加Token到黑名单（Redis实现）
func (r *RedisBlacklistRepository) Add(tokenID string, expireTime time.Time) error {
	key := blacklistKeyPrefix + tokenID
	ttl := time.Until(expireTime)
	if ttl <= 0 {
		return nil
	}
	return r.client.Set(r.ctx, key, "1", ttl).Err()
}

// Remove 从黑名单移除Token（Redis实现）
func (r *RedisBlacklistRepository) Remove(tokenID string) error {
	key := blacklistKeyPrefix + tokenID
	return r.client.Del(r.ctx, key).Err()
}

// Exists 检查Token是否在黑名单中（Redis实现）
func (r *RedisBlacklistRepository) Exists(tokenID string) (bool, error) {
	key := blacklistKeyPrefix + tokenID
	result, err := r.client.Exists(r.ctx, key).Result()
	if err != nil {
		return false, err
	}
	return result > 0, nil
}

// CleanupExpired 清理过期的Token（Redis自动处理，无需手动清理）
func (r *RedisBlacklistRepository) CleanupExpired() error {
	// Redis自动过期，无需手动清理
	return nil
}
