# API 参考文档

**版本**: 1.0.0
**更新日期**: 2026-05-26

---

## 1. 管理面板 API

### 1.1 认证接口

#### 登录

```
POST /api/auth/login
```

**请求**

```json
{
  "username": "admin",
  "password": "Admin@2024!Proxy",
  "verify_token": "abc123xyz..."
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| username | string | 是 | 用户名 |
| password | string | 是 | 密码 |
| verify_token | string | 是 | 滑动验证Token（从 `/api/auth/verify` 获取） |

**响应 (200 OK)**

```json
{
  "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."
}
```

**响应 (401 Unauthorized)**

```json
{
  "error": "Invalid credentials"
}
```

**响应 (429 Too Many Requests)**

```json
{
  "error": "Account locked due to too many failed login attempts"
}
```

---

#### 获取滑动验证Token

```
GET /api/auth/verify
```

**响应 (200 OK)**

```json
{
  "token": "abc123xyz..."
}
```

**说明**: 此 Token 有效期为 5 分钟，只能使用一次。用户完成滑动验证后，此 Token 会被标记为已使用。

---

#### 登出

```
POST /api/auth/logout
```

**请求 Header**

```
Authorization: Bearer <token>
```

**响应 (200 OK)**

```json
{
  "message": "logged out"
}
```

---

### 1.2 用户管理接口

#### 获取用户列表

```
GET /api/users
```

**请求 Header**

```
Authorization: Bearer <token>
```

**响应 (200 OK)**

```json
[
  {
    "username": "user1",
    "created_at": "2026-01-01T00:00:00Z",
    "expires_at": null,
    "traffic_limit": 10737418240,
    "stream_limit": 10,
    "enabled": true
  },
  {
    "username": "user2",
    "created_at": "2026-01-15T00:00:00Z",
    "expires_at": "2026-12-31T23:59:59Z",
    "traffic_limit": 5368709120,
    "stream_limit": 5,
    "enabled": false
  }
]
```

---

#### 创建用户

```
POST /api/users
```

**请求 Header**

```
Authorization: Bearer <token>
Content-Type: application/json
```

**请求 Body**

```json
{
  "username": "newuser",
  "password": "password123"
}
```

**响应 (201 Created)**

```json
{
  "message": "user created"
}
```

**响应 (400 Bad Request)**

```json
{
  "error": "user already exists"
}
```

---

#### 删除用户

```
DELETE /api/users?username={username}
```

**请求 Header**

```
Authorization: Bearer <token>
```

**参数**

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| username | string | 是 | 要删除的用户名 |

**响应 (200 OK)**

```json
{
  "message": "user deleted"
}
```

**响应 (404 Not Found)**

```json
{
  "error": "user not found"
}
```

---

#### 更新用户

```
PUT /api/users
```

**请求 Header**

```
Authorization: Bearer <token>
Content-Type: application/json
```

**请求 Body**

```json
{
  "username": "user1",
  "enabled": false,
  "traffic_limit": 10737418240,
  "expires_at": 1735689600
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| username | string | 必填，用户名 |
| enabled | boolean | 可选，启用/禁用用户 |
| traffic_limit | int64 | 可选，流量限制（字节） |
| expires_at | int64 | 可选，过期时间戳（秒） |

**响应 (200 OK)**

```json
{
  "message": "user updated"
}
```

---

### 1.3 监控接口

#### 获取统计信息

```
GET /api/stats
```

**请求 Header**

```
Authorization: Bearer <token>
```

**响应 (200 OK)**

```json
{
  "uptime": 3600000000000,
  "online_users": 5,
  "total_traffic": 107374182400,
  "active_streams": 12,
  "cpu_usage": 0.15,
  "memory_usage": 52428800
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| uptime | int64 | 运行时间（纳秒） |
| online_users | int | 当前在线用户数 |
| total_traffic | int64 | 总流量（字节） |
| active_streams | int | 当前活跃连接数 |
| cpu_usage | float64 | CPU 使用率 (0.0-1.0) |
| memory_usage | uint64 | 内存使用（字节） |

---

#### 获取在线用户

```
GET /api/online
```

**请求 Header**

```
Authorization: Bearer <token>
```

**响应 (200 OK)**

```json
[
  {
    "username": "user1",
    "ip": "192.168.1.100",
    "login_time": "2026-05-22T10:00:00Z",
    "traffic": 1073741824,
    "streams": 3,
    "last_active": "2026-05-22T10:30:00Z"
  },
  {
    "username": "user2",
    "ip": "192.168.1.101",
    "login_time": "2026-05-22T09:00:00Z",
    "traffic": 536870912,
    "streams": 1,
    "last_active": "2026-05-22T10:29:00Z"
  }
]
```

---

#### 踢出用户

```
POST /api/kick
```

**请求 Header**

```
Authorization: Bearer <token>
Content-Type: application/json
```

**请求 Body**

```json
{
  "username": "user1"
}
```

**响应 (200 OK)**

```json
{
  "message": "user kicked"
}
```

**响应 (404 Not Found)**

```json
{
  "error": "user not found"
}
```

---

### 1.4 日志接口

#### 获取日志

```
GET /api/logs
```

**请求 Header**

```
Authorization: Bearer <token>
```

**响应 (200 OK)**

```json
[
  {
    "timestamp": "2026-05-22T10:00:00Z",
    "username": "user1",
    "user_ip": "192.168.1.100",
    "target_hmac": "VHJ1c3RlZCBhZGRyZXNzIGhhc2hlZA==",
    "traffic": 65536,
    "reason": "completed"
  },
  {
    "timestamp": "2026-05-22T09:55:00Z",
    "username": "user2",
    "user_ip": "192.168.1.101",
    "target_hmac": "T25saW5lIGdhbWluZyB0YXJnZXQ=",
    "traffic": 0,
    "reason": "disconnected"
  }
]
```

**注意**: `target_hmac` 是 HMAC-SHA256 哈希值，原始目标地址不存储。

---

#### 清空日志

```
DELETE /api/logs
```

**请求 Header**

```
Authorization: Bearer <token>
```

**响应 (200 OK)**

```json
{
  "message": "logs cleared"
}
```

---

### 1.5 查询日志

```
POST /api/logs/query
```

**请求 Header**

```
Authorization: Bearer <token>
Content-Type: application/json
```

**请求 Body**

```json
{
  "username": "user1",
  "start_time": 1716403200,
  "end_time": 1716489600
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| username | string | 否 | 按用户名过滤 |
| start_time | int64 | 否 | 开始时间戳（秒） |
| end_time | int64 | 否 | 结束时间戳（秒） |

**响应 (200 OK)**

```json
[
  {
    "timestamp": "2026-05-22T10:00:00Z",
    "username": "user1",
    "user_ip": "192.168.1.100",
    "target_hmac": "VHJ1c3RlZCBhZGRyZXNzIGhhc2hlZA==",
    "traffic": 65536,
    "reason": "completed"
  }
]
```

---

## 2. 内部 API

这些 API 主要用于服务端内部模块间通信。

### 2.1 密钥交换 API

#### 客户端密钥交换请求

```go
type KeyExchangeRequest struct {
    EphemeralPubKey []byte `json:"ephemeral_pubkey"`
    Username        string `json:"username"`
    Timestamp      int64  `json:"timestamp"`
}
```

#### 服务端密钥交换响应

```go
type KeyExchangeResponse struct {
    Status       byte   `json:"status"`
    ServerPubKey []byte `json:"server_pubkey"`
    SessionID    string `json:"session_id"`
}
```

---

### 2.2 认证 API

#### 认证帧

```go
type AuthFrame struct {
    Type      byte   `json:"type"`
    Username  string `json:"username"`
    Password  string `json:"password"`
    Timestamp uint64 `json:"timestamp"`
}
```

**帧类型**

| Type | 说明 |
|------|------|
| 0x01 | 登录 |
| 0x02 | 响应 |
| 0x03 | 登出 |

---

### 2.3 配置 API

#### 获取配置

```go
type Config struct {
    Username    string   `json:"username"`
    Servers     []Server `json:"servers"`
    SocksAddr   string   `json:"socks_addr"`
    HttpAddr    string   `json:"http_addr"`
    Cipher      string   `json:"cipher"`
    AutoStart   bool     `json:"auto_start"`
    KillSwitch  bool     `json:"kill_switch"`
    RemoteDNS   bool     `json:"remote_dns"`
}

type Server struct {
    Address string `json:"address"`
    Port    int    `json:"port"`
    Remark  string `json:"remark"`
}
```

---

## 3. 状态码

### 3.1 HTTP 状态码

| 状态码 | 说明 |
|--------|------|
| 200 | 成功 |
| 201 | 创建成功 |
| 400 | 请求格式错误 |
| 401 | 未授权（需要登录） |
| 403 | 禁止访问 |
| 404 | 资源不存在 |
| 500 | 服务器内部错误 |

### 3.2 应用错误码

| 错误码 | 说明 |
|--------|------|
| 0 | 成功 |
| 1 | 认证失败 |
| 2 | 用户名无效 |
| 3 | 密码无效 |
| 4 | 用户已禁用 |
| 5 | 认证超时 |
| 100 | 网络错误 |
| 101 | 连接超时 |
| 102 | 服务不可用 |

---

## 4. 认证

### 4.1 JWT Token

管理面板 API 使用 JWT Token 进行认证。

**Token 格式**

```
Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...
```

**Token 有效期**: 24 小时

**Token 结构**

```json
{
  "username": "admin",
  "exp": 1735689600,
  "iat": 1716403200
}
```

---

## 5. 速率限制

管理面板 API 没有公开的速率限制，但建议：

- 正常操作：每秒 10 次请求
- 登录尝试：每秒 5 次
- 大数据查询：每秒 1 次

---

## 6. 错误处理

所有 API 错误响应格式：

```json
{
  "error": "错误描述"
}
```

或者：

```json
{
  "errors": [
    "错误1",
    "错误2"
  ]
}
```
