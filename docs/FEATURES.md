# Aldux Proxy 功能清单

> 最后更新: 2026-09-07
> 状态说明: ✅ 已实现 | ⚠️ 部分实现 | ❌ 未开发

---

## 一、桌面客户端 (desktop/)

### 1.1 用户认证

| 功能 | 状态 | 实现位置 | 说明 |
|------|------|----------|------|
| 用户登录 | ✅ | Login.tsx + Manager API `/api/v1/auth/login` | 支持滑块验证码 |
| 滑块验证码 | ✅ | Login.tsx | 登录前必须完成滑块验证 |
| 记住密码 | ✅ | store/index.ts + Login.tsx | 密码保存在 localStorage（勾选后） |
| 自动登录 | ✅ | Login.tsx `useEffect` | autoLogin && username && password 时自动登录 |
| 登出 | ✅ | store/index.ts logout() | 清除 localStorage 状态 |
| Token 刷新 | ✅ | api.ts `getRefreshedToken` | 定时刷新 JWT Token |
| 修改密码 | ✅ | Settings.tsx + Manager API `/api/v1/user/password` | 需提供旧密码+新密码，直接调用远程 Manager API |

### 1.2 代理连接

| 功能 | 状态 | 实现位置 | 说明 |
|------|------|----------|------|
| 节点列表 | ✅ | Dashboard.tsx | 从管理服务器获取可用节点 |
| 连接代理 | ✅ | go-backend `/api/connect` | 启动 aldux-proxy-client |
| 断开代理 | ✅ | go-backend `/api/disconnect` | 终止代理进程 |
| 连接状态查询 | ✅ | go-backend `/api/status` | 返回 connected + serverName |
| 连接日志 | ✅ | go-backend `/api/logs` | 返回日志缓冲区 |
| 清空日志 | ✅ | go-backend `/api/logs/clear` | 清空日志缓冲区 |
| SOCKS5 代理 | ✅ | aldux-proxy-client | 默认端口 7891 |
| HTTP 代理 | ✅ | aldux-proxy-client | 默认端口 7890 |
| 系统代理设置 | ✅ | main/index.ts + preload.ts | IPC 调用系统代理 |
| 自动连接 | ✅ | Dashboard.tsx 自动连接 useEffect | 登录后若 autoConnect=true，自动连接首选节点 |
| 首选节点 | ✅ | Settings.tsx 保存 + Dashboard.tsx 加载 | 登录后自动选中 preferred_node |

### 1.3 实时推送

| 功能 | 状态 | 实现位置 | 说明 |
|------|------|----------|------|
| SSE 实时推送 | ✅ | go-backend `/api/events` + Dashboard EventSource | 实时推送连接状态变更和新增日志，替代原 2s 轮询 |

### 1.4 用户设置

| 功能 | 状态 | 实现位置 | 说明 |
|------|------|----------|------|
| 用户偏好设置 | ✅ | Settings.tsx + Manager API `/api/v1/user/preferences` | 记住密码/自动登录/自动连接/首选节点 |
| 后端 API 端口配置 | ✅ | Settings.tsx + main/index.ts | 修改后需重启 |
| SOCKS5/HTTP 端口配置 | ✅ | Settings.tsx | 修改后立即生效（需重连） |
| 关闭到托盘 | ✅ | store/index.ts | closeToTray 配置 |

### 1.5 其他

| 功能 | 状态 | 实现位置 | 说明 |
|------|------|----------|------|
| 系统托盘 | ✅ | main/index.ts | 托盘图标 + 菜单 |
| 网络诊断工具 | ✅ | main/index.ts + NetworkDiagnoseModal.tsx | 一键诊断+修复 |
| 自动更新 | ✅ | main/auto-updater.ts + About.tsx | 基于 electron-updater，支持检查/下载进度/安装重启 |
| 关于页面 | ✅ | About.tsx | 版本信息 + 自动更新 UI |

---

## 二、管理后台服务 (manager/)

### 2.1 认证 API

| 功能 | 状态 | 路由 |
|------|------|------|
| 用户登录 | ✅ | POST `/api/v1/auth/login` |
| Token 验证 | ✅ | GET `/api/v1/auth/verify` |
| 修改密码 | ✅ | POST `/api/v1/user/password` |
| 滑块验证码 | ✅ | GET/POST `/api/v1/captcha/*` |

### 2.2 管理 API

| 功能 | 状态 | 路由 |
|------|------|------|
| 仪表盘统计 | ✅ | GET `/api/v1/admin/dashboard` |
| 用户管理 | ✅ | `/api/v1/admin/users/*` |
| 节点管理 | ✅ | `/api/v1/admin/nodes/*` |
| 用户偏好 | ✅ | GET/POST `/api/v1/user/preferences` |
| 连接日志 | ✅ | GET `/api/v1/admin/logs` |
| 系统配置 | ✅ | GET/POST `/api/v1/admin/config` |
| 健康检查 | ✅ | GET `/api/health` |

### 2.3 gRPC 服务

| 功能 | 状态 | 说明 |
|------|------|------|
| 节点注册/心跳 | ✅ | Node ↔ Manager gRPC 通信 |
| 流量统计上报 | ✅ | 节点上报流量数据 |
| 在线用户管理 | ✅ | 节点上报在线用户 |

---

## 三、节点服务 (node/)

| 功能 | 状态 | 说明 |
|------|------|------|
| WebSocket 服务 | ✅ | 监听客户端连接 |
| gRPC 客户端 | ✅ | 连接 Manager 注册/心跳 |
| 多路复用 | ✅ | smux 多路复用连接 |
| 加密隧道 | ✅ | WebSocket + 加密 |
| 流量统计 | ✅ | 上报到 Manager |
| 会话管理 | ✅ | 在线会话维护 |
| ACL/限流 | ✅ | pkg/security 模块 |

---

## 四、客户端核心 (client/)

| 功能 | 状态 | 说明 |
|------|------|------|
| SOCKS5 代理 | ✅ | 本地 SOCKS5 服务 |
| HTTP 代理 | ✅ | 本地 HTTP 代理 |
| WebSocket 连接 | ✅ | 连接节点服务器 |
| 多路复用 | ✅ | smux 多路复用 |
| 加密通信 | ✅ | 隧道加密 |
| 配置加载 | ✅ | YAML 配置文件 |

---

## 五、公共库 (pkg/)

| 模块 | 状态 | 说明 |
|------|------|------|
| auth | ✅ | JWT + bcrypt 认证 |
| config | ✅ | 配置加载 |
| crypto | ✅ | 加密工具 |
| kex | ✅ | 密钥交换 |
| logger | ✅ | 日志 |
| mux | ✅ | smux 多路复用封装 |
| proto | ✅ | 协议定义 |
| proxy | ✅ | SOCKS5/HTTP 代理协议 |
| security | ✅ | ACL/限流/配额 |
| tunnel | ✅ | WebSocket 加密隧道 |
| utils | ✅ | 通用工具 |

---

## 六、待开发功能

| # | 功能 | 优先级 | 说明 |
|---|------|--------|------|
| - | - | - | 暂无待开发功能 |
