package service

import "errors"

// 服务层哨兵错误。API 层用 errors.Is 判定后映射为对应的 HTTP 状态码，
// 从而不必依赖 ORM 或内部错误文本。
var (
	// ErrTokenBlacklisted 令牌已登出/被拉黑。
	ErrTokenBlacklisted = errors.New("token is blacklisted")
	// ErrSessionNotFound 目标会话不存在。
	ErrSessionNotFound = errors.New("session not found")
	// ErrSessionNotOwned 目标会话不属于当前用户（越权访问）。
	ErrSessionNotOwned = errors.New("session does not belong to current user")
)
