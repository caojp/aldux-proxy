-- Aldux Proxy Manager 数据库初始化脚本
-- 创建时间: 2026-05-31

-- 创建数据库
CREATE DATABASE IF NOT EXISTS aldux_proxy DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

USE aldux_proxy;

-- 用户表
CREATE TABLE IF NOT EXISTS users (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    username VARCHAR(64) NOT NULL UNIQUE,
    password_hash VARCHAR(255) NOT NULL,
    email VARCHAR(128),
    traffic_total BIGINT DEFAULT 0 COMMENT '总流量配额 (字节)',
    traffic_used BIGINT DEFAULT 0 COMMENT '已用流量 (字节)',
    enabled BOOLEAN DEFAULT TRUE,
    expires_at DATETIME,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_username (username),
    INDEX idx_enabled (enabled),
    INDEX idx_expires_at (expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 节点表
CREATE TABLE IF NOT EXISTS nodes (
    id VARCHAR(64) PRIMARY KEY,
    name VARCHAR(128) NOT NULL,
    address VARCHAR(128) NOT NULL,
    port INT NOT NULL,
    location VARCHAR(64),
    node_secret VARCHAR(255) NOT NULL,
    max_connections BIGINT DEFAULT 1000,
    max_bandwidth BIGINT DEFAULT 0 COMMENT '0 表示不限制',
    status VARCHAR(32) DEFAULT 'offline',
    cpu_usage BIGINT DEFAULT 0,
    memory_usage BIGINT DEFAULT 0,
    network_rx BIGINT DEFAULT 0,
    network_tx BIGINT DEFAULT 0,
    load_average DOUBLE DEFAULT 0,
    active_connections BIGINT DEFAULT 0,
    last_heartbeat DATETIME,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    metadata TEXT,
    INDEX idx_status (status),
    INDEX idx_location (location),
    INDEX idx_last_heartbeat (last_heartbeat)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 用户连接记录表
CREATE TABLE IF NOT EXISTS user_connections (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    connection_id VARCHAR(64) NOT NULL UNIQUE,
    username VARCHAR(64) NOT NULL,
    node_id VARCHAR(64) NOT NULL,
    remote_addr VARCHAR(64),
    bytes_upload BIGINT DEFAULT 0,
    bytes_download BIGINT DEFAULT 0,
    connect_time DATETIME,
    disconnect_time DATETIME,
    is_active BOOLEAN DEFAULT TRUE,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_connection_id (connection_id),
    INDEX idx_username (username),
    INDEX idx_node_id (node_id),
    INDEX idx_is_active (is_active)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 流量日志表
CREATE TABLE IF NOT EXISTS traffic_logs (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    username VARCHAR(64) NOT NULL,
    node_id VARCHAR(64) NOT NULL,
    bytes_upload BIGINT DEFAULT 0,
    bytes_download BIGINT DEFAULT 0,
    period_start DATETIME NOT NULL,
    period_end DATETIME NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_username (username),
    INDEX idx_node_id (node_id),
    INDEX idx_period_start (period_start),
    INDEX idx_period_end (period_end)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 错误日志表
CREATE TABLE IF NOT EXISTS error_logs (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    level VARCHAR(16) NOT NULL,
    message TEXT NOT NULL,
    username VARCHAR(64),
    node_id VARCHAR(64),
    connection_id VARCHAR(64),
    module VARCHAR(64),
    metadata TEXT,
    timestamp DATETIME NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_level (level),
    INDEX idx_username (username),
    INDEX idx_node_id (node_id),
    INDEX idx_timestamp (timestamp)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 系统配置表
CREATE TABLE IF NOT EXISTS system_configs (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    config_key VARCHAR(128) NOT NULL UNIQUE,
    config_value TEXT,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_config_key (config_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 登录日志表
CREATE TABLE IF NOT EXISTS login_logs (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    username VARCHAR(64) NOT NULL,
    ip_address VARCHAR(64),
    user_agent VARCHAR(512),
    success BOOLEAN DEFAULT FALSE,
    reason VARCHAR(256),
    timestamp DATETIME NOT NULL,
    INDEX idx_username (username),
    INDEX idx_ip_address (ip_address),
    INDEX idx_success (success),
    INDEX idx_timestamp (timestamp)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 插入默认系统配置
INSERT INTO system_configs (config_key, config_value) VALUES
('jwt_secret', 'change-this-secret-in-production-please'),
('jwt_expire_hours', '24'),
('default_traffic_limit', '53687091200'),
('default_expire_days', '365'),
('max_connections_per_user', '10'),
('session_timeout_seconds', '86400'),
('heartbeat_interval_seconds', '30'),
('traffic_report_interval_seconds', '30'),
('log_report_interval_seconds', '10')
ON DUPLICATE KEY UPDATE updated_at = CURRENT_TIMESTAMP;

-- 插入默认管理员用户 (密码: admin123)
INSERT INTO users (username, password_hash, email, traffic_total, enabled, expires_at) VALUES
('admin', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', 'admin@aldux-proxy.com', 0, TRUE, DATE_ADD(NOW(), INTERVAL 10 YEAR))
ON DUPLICATE KEY UPDATE updated_at = CURRENT_TIMESTAMP;

-- 插入默认测试用户 (密码: test123)
INSERT INTO users (username, password_hash, email, traffic_total, enabled, expires_at) VALUES
('test', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', 'test@aldux-proxy.com', 10737418240, TRUE, DATE_ADD(NOW(), INTERVAL 30 DAY))
ON DUPLICATE KEY UPDATE updated_at = CURRENT_TIMESTAMP;

-- 插入默认节点
INSERT INTO nodes (id, name, address, port, location, node_secret, max_connections, status) VALUES
('node-001', 'Default Node', '127.0.0.1', 8443, 'Local', 'node-secret-001-change-me', 1000, 'offline'),
('node-002', 'US Node', '192.168.1.100', 8443, 'US', 'node-secret-002-change-me', 1000, 'offline')
ON DUPLICATE KEY UPDATE updated_at = CURRENT_TIMESTAMP;

-- 显示创建结果
SELECT 'Database initialization completed successfully!' AS message;
SELECT COUNT(*) AS user_count FROM users;
SELECT COUNT(*) AS node_count FROM nodes;
SELECT COUNT(*) AS system_config_count FROM system_configs;
