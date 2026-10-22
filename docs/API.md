# API 参考文档

**版本**: 1.0.1
**更新日期**: 2026-10-22（**以代码为准**：路由清单来源 `manager/internal/api/routes.go`，2026-10-22 复核）
**说明**: 本文件记录 Manager HTTP API（管理面板 + 桌面/CLI 客户端共用）。内部模块间通信（gRPC / 隧道协议）见 `PROTOCOL.md`。

---

## 1. 通用约定

### 1.1 Base URL

```
http://<manager-host>:8090        # manager HTTP 端口（配置 server.http_addr）
```

### 1.2 响应包装

除健康检查外，所有接口统一使用 `{ success, message, data }` 包装：

```json
// 成功
{ "success": true, "data": { ... } }
// 失败
{ "success": false, "message": "错误描述" }
// 分页列表
{ "success": true, "data": { "list": [...], "total": 123, "page": 1, "page_size": 20 } }
```

### 1.3 认证

- 除健康检查、验证码、登录外，所有接口要求 `Authorization: Bearer <JWT>`。
- JWT 支持 HS256（默认）与 RS256（配置 `jwt.rsa_private_key_file` 后自动切换）。
- 权限模型：`PermUserManage`（用户管理）、`PermNodeManage`（节点管理）、`PermLogView`（日志查看）、`PermAuditView`（审计查看）、`PermStatsView`（统计查看）、`PermSystemConfig`（系统配置，管理端专属）。无权限返回 403。

### 1.4 分页参数

列表接口统一支持 `page`（默认 1）与 `page_size`（默认 20，最大 100）。

---

## 2. 认证接口

### 2.1 获取滑块验证码

```
GET /api/v1/captcha/slider
```

**响应 (200 OK)**

```json
{ "success": true, "data": { "captcha_id": "...", "image_base64": "...", "expires_at": 1735689600 } }
```

### 2.2 验证滑块

```
POST /api/v1/captcha/slider/verify
```

**请求 Body**

```json
{ "captcha_id": "...", "slider_x": 128 }
```

**响应 (200 OK)** — 返回一次性验证 token（HMAC 签名，登录时提交）

```json
{ "success": true, "data": { "verified": "true", "token": "<captcha_token>" } }
```

> 说明（2026-10-19 加固）：验证 token 为 `captchaID.HMAC-SHA256(captchaID)`，进程级随机密钥签名，**一次性消费**，伪造/复用均被拒绝。

### 2.3 登录

```
POST /api/v1/auth/login
```

**请求 Body** — 验证码二选一：`captcha_id + captcha_slider_x`（滑块位置）或 `captcha_token`（预验证 token）

```json
{
  "username": "admin",
  "password": "<密码>",
  "captcha_token": "<验证 token>",
  "totp_code": "<TOTP 验证码，用户启用双因素时必填>",
  "client": "web"
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| username | string | 是 | 用户名 |
| password | string | 是 | 密码 |
| captcha_token | string | 二选一 | 滑块预验证 token |
| captcha_id | string | 二选一 | 滑块 ID（与 captcha_slider_x 组合）|
| captcha_slider_x | int | 二选一 | 滑块 X 坐标 |
| totp_code | string | 条件 | 用户启用 TOTP 时必填 |
| client | string | 否 | 登录来源：`web`（管理端）/ `desktop`（桌面客户端）；空视为 web |

**角色校验（2026-10-19）**: `client=="desktop"` 放行所有启用用户；web/空值要求 `role==admin`，否则 403「普通用户仅支持客户端登录，无法访问管理端」。

**响应 (200 OK)**

```json
{
  "success": true,
  "data": {
    "token": "eyJhbGciOiJIUzI1NiIs...",
    "expires_at": 1735689600,
    "user_info": { "id": 1, "username": "admin", "role": "admin", "traffic_total": 53687091200, "traffic_used": 0 },
    "nodes": [ { "id": "node-001", "name": "Default Node", "address": "www.aldus.cn", "port": 8443 } ]
  }
}
```

**错误响应**：401 密码错误（含剩余尝试次数）/ 403 账户禁用·永久锁定 / 429 临时锁定 / 400 验证码无效。

### 2.4 登出

```
POST /api/v1/auth/logout
Authorization: Bearer <token>
```

**响应 (200 OK)**

```json
{ "success": true, "data": { "message": "logged out successfully" } }
```

### 2.5 刷新 Token

```
POST /api/v1/auth/refresh
Authorization: Bearer <token>
```

**响应 (200 OK)** — 旧 token 加入黑名单，返回新 token

```json
{ "success": true, "data": { "token": "<新 JWT>", "expires_at": 1735689600 } }
```

---

## 3. 用户管理

> 权限：`PermUserManage`（GET /api/v1/users 需要；`/api/v1/users/` 同样需要）。

### 3.1 用户列表

```
GET /api/v1/users?page=1&page_size=20
```

**响应 (200 OK)**

```json
{ "success": true, "data": { "list": [ { "id": 1, "username": "admin", "role": "admin", "enabled": true, "traffic_total": 3000, "traffic_used": 313417778, "expires_at": 1767110400, "created_at": "..." } ], "total": 3 } }
```

> 列表接口 `traffic_total` 单位为 **GB**（管理员配置值）；详情/个人接口统一为 **字节**（见 3.3/4.1）。

### 3.2 创建用户

```
POST /api/v1/users/
```

**请求 Body**

```json
{
  "username": "user1",
  "password": "Password123!",
  "role": "user",
  "traffic_total": 100,
  "expire_days": 30
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| username | string | 是 | 用户名 |
| password | string | 是 | 密码（需通过强度校验）|
| role | string | 否 | `admin` / `user` / `viewer`，空默认 `user` |
| traffic_total | int64 | 否 | 流量配额（GB）|
| expire_days | int | 否 | 过期天数（从当前时间起算）|

**响应 (200 OK)** — 返回创建的完整用户对象（`traffic_total` 为 GB）。

### 3.3 用户详情 / 更新 / 删除

```
GET    /api/v1/users/{id}      # 详情
PUT    /api/v1/users/{id}      # 更新（部分字段）
DELETE /api/v1/users/{id}      # 删除
```

**PUT 请求 Body**（可只传要改的字段）

```json
{
  "enabled": false,
  "traffic_total": 200,
  "expire_days": 60,
  "role": "user",
  "password": "NewPassword123!"
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| enabled | boolean | 启用/禁用 |
| traffic_total | number | 流量配额（GB）|
| expire_days | number | 重置过期时间（从当前起 N 天）|
| role | string | 角色（admin/user/viewer，非法值 400）|
| password | string | **管理员重置密码**（不校验旧密码；空字符串 400）|

> 说明（2026-10-19）：重置密码与本次其他字段统一保存，避免旧哈希覆盖新哈希的 BUG（已修复）。

---

## 4. 当前用户

### 4.1 个人资料

```
GET /api/v1/user/profile
```

**响应 (200 OK)** — `traffic_total`/`traffic_used` 均以**字节**返回（10-19 起统一口径）

```json
{ "success": true, "data": { "id": 1, "username": "admin", "email": "", "role": "admin", "traffic_total": 3221225472000, "traffic_used": 313417778, "enabled": true, "expires_at": 1767110400, "created_at": "..." } }
```

### 4.2 修改密码

```
POST /api/v1/user/password
```

**请求 Body**

```json
{ "old_password": "旧密码", "new_password": "新密码" }
```

**响应 (200 OK)**

```json
{ "success": true }
```

### 4.3 踢出用户（管理员）

```
POST /api/v1/user/kick
```

**请求 Body**

```json
{ "username": "user1", "reason": "违规使用" }
```

**响应 (200 OK)**

```json
{ "success": true, "data": { "kicked_connections": 2 } }
```

---

## 5. 节点管理

> 权限：`PermNodeManage`（`/api/v1/nodes` 与 `/api/v1/nodes/`）；`/api/v1/user/nodes` 为普通用户可用节点（无需管理权限）。

### 5.1 节点列表

```
GET /api/v1/nodes?page=1&page_size=20
```

### 5.2 节点详情 / 删除

```
GET    /api/v1/nodes/{node_id}
DELETE /api/v1/nodes/{node_id}
```

### 5.3 在线节点（管理员）

```
GET /api/v1/nodes/online
```

### 5.4 用户可用节点

```
GET /api/v1/user/nodes
```

**响应示例**（节点对象含 `status: "online" | "offline"`、`last_heartbeat` 等）

```json
{ "success": true, "data": [ { "id": "node-001", "name": "Default Node", "address": "www.aldus.cn", "port": 8443, "status": "online", "active_connections": 1, "last_heartbeat": "2026-10-22T03:00:00Z" } ] }
```

---

## 6. 日志

### 6.1 错误日志

```
GET /api/v1/logs/errors?page=1&page_size=20&level=ERROR&username=user1&node_id=node-001&keyword=conn
```

| 参数 | 说明 |
|------|------|
| level | 日志级别过滤 |
| username / node_id | 按用户/节点过滤 |
| keyword | **后端关键字检索**（message/username/node_id LIKE，10-19 新增）|

> 性能说明：error_logs 可能达百万级，LIKE 检索约 2~3s；数据窗口由每日 03:00 保留清理（90 天）控制，不会无限增长。

### 6.2 最近错误

```
GET /api/v1/logs/recent?limit=20
```

`limit` 1~100，默认 20。

### 6.3 审计日志

```
GET /api/v1/logs/audit?page=1&page_size=20&username=admin&action=login&resource=user&keyword=caojp&start_time=2026-10-13T00:00:00Z&end_time=2026-10-19T23:59:59Z
```

| 参数 | 说明 |
|------|------|
| username / action / resource | 精确过滤 |
| keyword | 关键字检索（username/operator/action/resource/ip LIKE）|
| start_time / end_time | RFC3339 时间范围 |

---

## 7. 安全 / 限流 / 系统配置（管理员）

> 权限：`PermSystemConfig`（`perms`）。

### 7.1 限流状态 / 配置 / 重置

```
GET  /api/v1/admin/rate-limit/status
GET  /api/v1/admin/rate-limit/config
POST /api/v1/admin/rate-limit/config
PUT  /api/v1/admin/rate-limit/config
POST /api/v1/admin/rate-limit/reset
```

### 7.2 安全配置

```
GET  /api/v1/admin/security/config
POST /api/v1/admin/security/config
PUT  /api/v1/admin/security/config
```

### 7.3 配置热加载（10-18 新增）

```
POST /api/v1/admin/config/reload
```

**响应 (200 OK)**

```json
{
  "success": true,
  "data": {
    "reloaded": ["security.login_attempts.max_attempts", "security.login_attempts.lockout_minutes"],
    "restartRequired": ["jwt.secret", "jwt.rsa_private_key_file", "grpc.cert_file", "database.dsn", "redis", "server.http_addr", "server.grpc_addr", "smtp", "logging"],
    "errors": []
  }
}
```

> 仅登录锁定策略热更；其余项需重启生效。默认配置模式（无 -config）返回 `errors: ["no config file to reload"]`。

---

## 8. 会话管理

### 8.1 我的会话

```
GET /api/v1/user/sessions
```

### 8.2 撤销单个会话

```
POST /api/v1/user/sessions/revoke
```

**请求 Body**

```json
{ "session_id": 12 }
```

### 8.3 撤销全部会话

```
POST /api/v1/user/sessions/revoke-all
```

### 8.4 全部会话（管理员）

```
GET /api/v1/admin/sessions?page=1&page_size=20
```

> 权限：`PermUserManage`。

---

## 9. TOTP 双因素

```
GET  /api/v1/user/totp/status       # 查询状态
POST /api/v1/user/totp/generate     # 生成密钥（返回 secret + 二维码数据）
POST /api/v1/user/totp/verify       # 提交验证码完成绑定
POST /api/v1/user/totp/disable      # 禁用
```

---

## 10. 偏好 / 仪表盘 / 菜单 / 通知

### 10.1 用户偏好

```
GET  /api/v1/user/preferences
PUT  /api/v1/user/preferences
POST /api/v1/user/preferences
```

### 10.2 仪表盘统计

```
GET /api/v1/dashboard/stats
```

**管理员响应**（含权限时）：`online_users`、`total_users`、`online_nodes`、`total_nodes`、`server_time`、`is_admin:true`、`traffic_trend`（近 7 天按日分组，真实数据）、`recent_logins`（最近 8 条，真实数据，10-19 起）。

**普通用户响应**：`is_admin:false`、`traffic_total`（字节）、`traffic_used`（字节）、`traffic_remaining`、`traffic_percent`、`active_sessions`、`enabled`、`expires_at`、`totp_enabled`、`server_time`。

### 10.3 菜单

```
GET /api/v1/user/menus
```

按角色/权限返回可见菜单分组。

### 10.4 通知

```
GET /api/v1/user/notifications
```

---

## 11. 健康检查与指标

### 11.1 健康检查（无需认证，裸 JSON）

```
GET /api/health
```

```json
{ "status": "healthy", "timestamp": 1735689600, "service": "aldux-proxy-manager" }
```

### 11.2 Prometheus 指标

```
GET /metrics
```

需指标服务装配（未装配时 404）。

---

## 12. HTTP 状态码

| 状态码 | 说明 |
|--------|------|
| 200 | 成功 |
| 400 | 请求格式错误 / 业务校验失败（验证码无效、密码强度不足等）|
| 401 | 未授权（无 token / token 失效 / 密码错误）|
| 403 | 禁止访问（无权限 / 普通用户访问管理端 / 账户禁用）|
| 404 | 资源不存在 |
| 405 | 方法不允许 |
| 429 | 临时锁定 / 限流 |
| 500 | 服务器内部错误 |

**错误响应统一格式**

```json
{ "success": false, "message": "错误描述" }
```

---

## 13. 与旧文档的差异（2026-10-22 修订说明）

| 旧路径（2026-05-26 版） | 当前路径 | 说明 |
|--------------------------|----------|------|
| `/api/auth/login` | `/api/v1/auth/login` | 增加 `client` 来源字段与角色校验 |
| `/api/auth/verify` | `/api/v1/captcha/slider` + `/verify` | 验证码流程拆分 |
| `/api/auth/logout` | `/api/v1/auth/logout` | |
| `/api/users` | `/api/v1/users`（列表）/ `/api/v1/users/`（创建）/ `/api/v1/users/{id}`（详情/更新/删除）| 按 ID 操作，支持角色与管理员重置密码 |
| `/api/stats` | `/api/v1/dashboard/stats` | 按角色区分系统级/个人统计 |
| `/api/online` | `/api/v1/nodes/online` | |
| `/api/kick` | `/api/v1/user/kick` | |
| `/api/logs` | `/api/v1/logs/errors`（+`/recent`、`/audit`）| 错误/审计分列，支持 keyword 检索 |
| `/api/logs/query` | `/api/v1/logs/audit?start_time=&end_time=` | 查询参数化 |
| `/api/logs`（DELETE 清空） | — | 由每日 03:00 日志保留清理任务取代 |
