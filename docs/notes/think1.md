# Aldux Proxy 项目完整总结

## 一、项目概述

Aldux Proxy 是一个企业级的安全代理系统，采用现代 Go 语言开发，支持多种代理协议，具有强大的加密、混淆和多路复用功能。系统包含服务端、客户端、Web 管理面板和桌面客户端，为用户提供安全、快速、稳定的网络代理服务。

---

## 二、技术栈

### 2.1 后端核心技术

| 技术领域 | 技术选型 | 说明 |
|---------|---------|------|
| **核心语言** | Go 1.21+ | 高性能并发编程 |
| **Web 框架** | 标准库 `net/http` | 轻量高效的 HTTP 服务 |
| **WebSocket** | `gorilla/websocket` | 双向通信隧道 |
| **多路复用** | `xtaci/smux` | 连接多路复用 |
| **TLS 指纹** | `utls` | 模拟浏览器 TLS 指纹 |
| **加密算法** | AES-256-GCM, ChaCha20-Poly1305 | 对称加密 |
| **密钥交换** | X25519, Ed25519 | 非对称加密 |
| **密钥派生** | HKDF-SHA256 | 密钥派生函数 |
| **数据库** | MySQL, Redis, YAML | 多存储支持 |
| **JWT 认证** | `golang-jwt/jwt` | 身份验证 |
| **2FA** | TOTP (RFC 6238) | 双因素认证 |

### 2.2 桌面客户端技术

| 层级 | 技术选型 | 说明 |
|-----|---------|------|
| **桌面框架** | Electron 28+ | 跨平台桌面应用 |
| **前端框架** | React 18+ | 组件化开发 |
| **构建工具** | Vite 5+ | 快速构建 |
| **语言** | TypeScript 5+ | 类型安全 |
| **样式方案** | TailwindCSS 3+ | 原子化 CSS |
| **状态管理** | Zustand 4+ | 轻量状态管理 |
| **图标库** | Lucide React | 现代化图标 |
| **HTTP 客户端** | Axios | API 请求 |
| **路由** | React Router 6+ | 页面路由 |
| **后端服务** | Go HTTP API | 本地后端服务 |

---

## 三、项目架构

### 3.1 整体架构图

```
┌─────────────────────────────────────────────────────────────────┐
│                        Aldux Proxy 系统                          │
├─────────────────────────────────────────────────────────────────┤
│                                                                 │
│  ┌──────────────┐      ┌──────────────┐      ┌──────────────┐  │
│  │  桌面客户端   │      │  CLI 客户端  │      │ Web 管理面板 │  │
│  │ (Electron)   │◄────►│   (Go)       │◄────►│   (Go+JS)    │  │
│  └──────┬───────┘      └──────┬───────┘      └──────┬───────┘  │
│         │                     │                     │          │
│         └─────────────────────┼─────────────────────┘          │
│                               │                                │
│                    ┌──────────▼──────────┐                     │
│                    │   代理服务端 (Go)    │                     │
│                    │  - TLS 握手          │                     │
│                    │  - WebSocket 隧道    │                     │
│                    │  - 多路复用          │                     │
│                    │  - 加密/解密         │                     │
│                    │  - 流量混淆          │                     │
│                    └──────────┬──────────┘                     │
│                               │                                │
│                    ┌──────────▼──────────┐                     │
│                    │     目标网络        │                     │
│                    │  (Internet/内网)     │                     │
│                    └─────────────────────┘                     │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘
```

### 3.2 目录结构

```
aldux-proxy/
├── 📁 desktop/                    # 桌面客户端
│   ├── 📁 main/                  # Electron 主进程
│   │   ├── index.ts             # 主进程入口
│   │   └── preload.ts           # 预加载脚本
│   ├── 📁 renderer/             # React 渲染进程
│   │   ├── 📁 src/
│   │   │   ├── 📁 pages/        # 页面组件
│   │   │   ├── 📁 store/        # 状态管理
│   │   │   ├── 📁 types/        # TypeScript 类型
│   │   │   └── 📁 utils/        # 工具函数
│   │   └── index.html
│   └── 📁 go-backend/          # Go 后端 API
│       └── main.go             # HTTP API 服务
│
├── 📁 internal/                  # 内部核心模块
│   ├── 📁 server/               # 服务端核心
│   │   └── main.go             # 服务端入口
│   ├── 📁 client/              # 客户端核心
│   │   └── main.go             # 客户端入口
│   ├── 📁 admin/                # 管理面板
│   │   ├── 📁 handler/          # HTTP 处理器
│   │   ├── 📁 manager/          # 业务逻辑
│   │   ├── 📁 model/            # 数据模型
│   │   ├── 📁 storage/          # 数据存储
│   │   └── 📁 static/           # 前端静态资源
│   └── 📁 security/            # 安全模块
│       ├── acme.go             # ACME 证书
│       ├── killswitch.go       #  killswitch
│       └── memguard.go         # 内存保护
│
├── 📁 pkg/                      # 公共库
│   ├── 📁 auth/                # 认证模块
│   ├── 📁 crypto/              # 加密模块
│   ├── 📁 kex/                 # 密钥交换
│   ├── 📁 mux/                 # 多路复用
│   ├── 📁 proxy/               # 代理协议
│   ├── 📁 tunnel/              # 隧道协议
│   ├── 📁 logger/              # 日志模块
│   └── 📁 config/              # 配置模块
│
├── 📁 configs/                  # 配置文件
├── 📁 deploy/                   # 部署脚本
├── 📁 scripts/                  # 构建脚本
└── 📁 dist/                     # 构建输出
```

### 3.3 核心模块分层

```
┌─────────────────────────────────────────────────┐
│                应用层 (Application)              │
│  ┌──────────┐  ┌──────────┐  ┌─────────────┐  │
│  │ 桌面端   │  │ CLI 客户端│  │ Web 管理面板 │  │
│  └────┬─────┘  └────┬─────┘  └──────┬──────┘  │
└───────┼────────────┼────────────────┼──────────┘
        │            │                │
┌───────▼────────────▼────────────────▼──────────┐
│                接口层 (Interface)                │
│  ┌───────────────────────────────────────────┐  │
│  │    HTTP API / CLI / WebSocket Interface    │  │
│  └───────────────────────────────────────────┘  │
└─────────────────────────────────────────────────┘
┌─────────────────────────────────────────────────┐
│                业务层 (Business)                 │
│  ┌──────────┐  ┌──────────┐  ┌─────────────┐  │
│  │ 用户管理 │  │ 流量统计 │  │  认证授权    │  │
│  └────┬─────┘  └────┬─────┘  └──────┬──────┘  │
└───────┼────────────┼────────────────┼──────────┘
        │            │                │
┌───────▼────────────▼────────────────▼──────────┐
│                核心层 (Core)                     │
│  ┌──────────┐  ┌──────────┐  ┌─────────────┐  │
│  │  隧道层  │  │ 多路复用 │  │   加密层     │  │
│  └────┬─────┘  └────┬─────┘  └──────┬──────┘  │
└───────┼────────────┼────────────────┼──────────┘
        │            │                │
┌───────▼────────────▼────────────────▼──────────┐
│                传输层 (Transport)                │
│  ┌──────────┐  ┌──────────┐  ┌─────────────┐  │
│  │ WebSocket│  │  TLS/SSL │  │   TCP/UDP   │  │
│  └──────────┘  └──────────┘  └─────────────┘  │
└─────────────────────────────────────────────────┘
```

---

## 四、核心功能特性

### 4.1 代理协议支持

#### SOCKS5 代理
- **完整 SOCKS5 协议实现**：支持 CONNECT、BIND、UDP ASSOCIATE 命令
- **认证方式**：无认证、用户名密码认证
- **IPv4/IPv6 支持**：双栈网络支持
- **域名解析**：支持远程 DNS 解析
- **UDP 转发**：完整的 UDP 关联和转发功能
- **连接池**：连接复用优化

**代码位置**：[socks5.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/proxy/socks5.go)

#### HTTP/HTTPS 代理
- **HTTP CONNECT 隧道**：HTTPS 透明代理
- **HTTP 转发**：普通 HTTP 请求代理
- **Host 头处理**：正确处理虚拟主机
- **Keep-Alive**：持久连接支持
- **缓存控制**：HTTP 缓存头处理

**代码位置**：[http.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/proxy/http.go)

#### DNS 代理（未实现）
- **DNS 查询拦截**：透明 DNS 代理
- **缓存机制**：DNS 响应缓存
- **DNS over HTTPS**：支持 DoH 加密 DNS

> 原 `pkg/proxy/dns.go` 因全仓库零引用（无生产调用方、无测试）已于代码整洁化中删除，本节仅保留设计意图。

### 4.2 安全加密功能

#### 对称加密算法
- **AES-256-GCM**：NIST 标准，高安全性
- **ChaCha20-Poly1305**：适用于移动设备
- **AEAD 模式**：认证加密，防篡改
- **密钥派生**：HKDF-SHA256 密钥派生

**代码位置**：
- [aesgcm.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/crypto/aesgcm.go)
- [chacha.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/crypto/chacha.go)
- [kdf.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/crypto/kdf.go)

#### 密钥交换协议
- **X25519**：ECDH 密钥交换
- **Ed25519**：数字签名
- **前向保密**：每次会话独立密钥
- **双向认证**：客户端/服务端双向验证

**代码位置**：
- [x25519.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/kex/x25519.go)
- [ed25519.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/kex/ed25519.go)

#### 密钥轮换
- **自动密钥轮换**：定期更新会话密钥
- **无缝切换**：不中断连接的密钥切换
- **可配置间隔**：自定义轮换周期

**代码位置**：[keyrotation.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/tunnel/keyrotation.go)

#### TLS 指纹伪造
- **uTLS 集成**：模拟主流浏览器 TLS 指纹
- **指纹库**：Chrome、Firefox、Safari、Edge
- **Client Hello 伪造**：完整的 TLS 握手模拟
- **SNI 伪装**：Server Name Indication 伪装

**代码位置**：[utls.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/tunnel/utls.go)

#### 证书钉扎
- **证书公钥钉扎**：防止中间人攻击
- **多证书支持**：备份证书配置
- **动态更新**：运行时更新证书

**代码位置**：[certpin.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/security/certpin.go)

### 4.3 流量混淆技术

#### WebSocket 隧道
- **协议伪装**：流量伪装成 WebSocket
- **心跳机制**：连接保活
- **帧加密**：WebSocket 帧内容加密
- **路径自定义**：可配置的 WebSocket 路径

**代码位置**：[tunnel.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/tunnel/tunnel.go)

#### 高级混淆
- **流量填充**：随机长度数据包填充
- **时序混淆**：发送时间随机化
- **包大小随机化**：防御流量分析
- **假数据包**：注入伪造数据包

**代码位置**：
- [obfuscation.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/tunnel/obfuscation.go)

> 「高级混淆」（`advanced_obfuscation.go`）因全仓库零引用已于代码整洁化中删除，上述基础混淆仍然生效。

#### 多路复用
- **smux 协议**：单 TCP 连接承载多数据流
- **流控机制**：滑动窗口流量控制
- **会话管理**：流的创建/销毁管理
- **错误恢复**：连接中断自动重连

**代码位置**：[mux.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/mux/mux.go)

### 4.4 身份认证系统

#### 用户认证
- **用户名密码**：基础认证方式
- **密码哈希**：bcrypt 安全存储
- **会话管理**：JWT Token 认证
- **Token 刷新**：访问令牌自动续期

**代码位置**：
- [auth.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/auth/auth.go)
- [panel.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/manager/panel.go)

#### 双因素认证 (2FA)
- **TOTP 协议**：RFC 6238 标准实现
- **二维码生成**：便捷的密钥添加
- **备用码**：紧急访问备用代码
- **设备管理**：多设备绑定

**代码位置**：[totp.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/auth/totp.go)

### 4.5 用户管理功能

#### 用户生命周期管理
- **用户创建**：管理员添加用户
- **用户编辑**：修改用户信息
- **用户删除**：删除用户账号
- **用户禁用/启用**：账号状态控制
- **批量操作**：批量导入导出

**代码位置**：
- [user.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/handler/user.go)
- [panel.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/manager/panel.go)

#### 流量限制与统计
- **流量配额**：用户总流量限制
- **实时统计**：流量使用实时监控
- **周期重置**：按月/按周流量重置
- **超额处理**：流量超额自动限速/断网

**代码位置**：
- [stats.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/manager/stats.go)
- [panel.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/manager/panel.go#L220-L280)

#### 账户过期管理
- **到期时间设置**：用户有效期设置
- **到期提醒**：过期前邮件通知
- **自动禁用**：过期用户自动停用
- **续费功能**：账户续费延期

**代码位置**：[panel.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/manager/panel.go)

### 4.6 数据持久化

#### 多存储后端支持
- **MySQL**：生产环境推荐
- **Redis**：缓存和会话存储
- **YAML 文件**：单机部署便捷
- **可扩展接口**：Storage 抽象接口

**代码位置**：
- [mysql.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/storage/mysql.go)
- [redis.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/storage/redis.go)
- [yaml.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/storage/yaml.go)
- [storage.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/storage/storage.go)

#### 数据同步机制
- **内存缓存**：高性能内存存储
- **异步持久化**：批量写入数据库
- **定时同步**：10秒间隔自动同步
- **断电保护**：数据一致性保证

**代码位置**：[panel.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/manager/panel.go#L110-L160)

### 4.7 Web 管理面板

#### 仪表盘
- **实时概览**：在线用户数、总流量、今日流量
- **图表展示**：流量趋势图、用户增长图
- **系统状态**：CPU、内存、磁盘使用
- **连接监控**：实时连接数、带宽占用

**代码位置**：
- [dashboard.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/handler/dashboard.go)
- [dashboard.js](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/static/dashboard.js)

#### 用户管理界面
- **用户列表**：分页展示所有用户
- **搜索筛选**：按用户名、状态筛选
- **用户详情**：用户信息完整展示
- **操作按钮**：编辑、删除、禁用等操作

**代码位置**：
- [users.js](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/static/users.js)
- [user.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/handler/user.go)

#### 在线用户监控
- **实时在线列表**：当前在线用户
- **连接详情**：连接时间、IP 地址
- **流量实时**：当前会话流量
- **强制下线**：管理员踢人功能

**代码位置**：[online.js](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/static/online.js)

#### 日志系统
- **访问日志**：管理员操作记录
- **连接日志**：用户连接记录
- **错误日志**：系统错误日志
- **日志查询**：按时间、级别、用户筛选
- **日志导出**：CSV/JSON 格式导出

**代码位置**：
- [logger.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/manager/logger.go)
- [logs.js](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/static/logs.js)

### 4.8 服务器选择与负载均衡

#### 服务器列表管理
- **多节点支持**：配置多个服务器节点
- **健康检查**：服务器状态自动检测
- **节点信息**：延迟、负载、地理位置
- **优先级配置**：节点优先级设置

**代码位置**：[server_selector.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/proxy/server_selector.go)

#### 负载均衡策略
- **轮询模式**：Round Robin
- **加权轮询**：Weighted Round Robin
- **最小连接**：Least Connections
- **最快响应**：Fastest Response
- **地理位置**：GeoIP 就近选择

**代码位置**：[server_selector.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/proxy/server_selector.go)

#### 自动故障转移
- **故障检测**：节点健康状态监控
- **自动切换**：故障节点自动旁路
- **重试机制**：失败请求自动重试
- **恢复检测**：节点恢复自动回流

### 4.9 自动更新系统

#### 客户端更新
- **版本检测**：自动检查新版本
- **增量更新**：差分下载减少流量
- **静默更新**：后台自动更新
- **回滚支持**：更新失败自动回滚

**代码位置**：[autoupdate.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/proxy/autoupdate.go)

#### 签名验证
- **数字签名**：更新包完整性校验
- **公钥验证**：防止篡改和伪造
- **哈希校验**：SHA-256 完整性验证

### 4.10 高级安全功能

#### Kill Switch
- **网络锁定**：代理断开时阻断所有流量
- **白名单模式**：仅允许特定 IP 绕过
- **进程监控**：监控代理进程状态
- **自动恢复**：代理恢复自动解锁

**代码位置**：[killswitch.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/security/killswitch.go)

#### 内存保护
- **敏感数据加密**：内存中密码加密存储
- **自动清零**：使用后自动清零敏感内存
- **内存锁定**：防止敏感数据被交换到磁盘
- **防护等级**：支持不同安全级别配置

**代码位置**：[memguard.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/security/memguard.go)

#### ACME 证书自动化
- **Let's Encrypt**：免费 SSL 证书
- **自动续期**：证书到期前自动续期
- **HTTP 验证**：HTTP-01 域名验证
- **证书存储**：安全的证书存储

**代码位置**：[acme.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/security/acme.go)

#### 流量中继
- **多级代理**：支持代理链配置
- **中继节点**：流量多次转发
- **路径选择**：最优路径自动选择
- **动态路由**：根据网络状况调整路径

**代码位置**：[relay.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/security/relay.go)

---

## 五、桌面客户端功能

### 5.1 用户界面

#### 登录页面
- **用户名密码输入**：表单验证
- **记住密码**：本地加密存储
- **自动登录**：启动时自动登录
- **高级选项**：管理面板地址配置
- **错误提示**：友好的错误信息展示

**代码位置**：[Login.tsx](file:///d:/project/GoLandProjects/src/aldux-proxy/desktop/renderer/src/pages/Login.tsx)

#### 主面板 (Dashboard)
- **账户信息展示**：用户名、头像、过期时间
- **流量统计卡片**：已用流量、剩余流量、使用百分比
- **服务器选择**：下拉框选择节点
- **连接控制按钮**：一键连接/断开
- **连接状态指示**：实时状态显示
- **连接时长统计**：已连接时间
- **服务器信息卡片**：节点详情
- **代理配置信息**：端口、协议信息
- **使用说明指引**：新手引导
- **概览/日志标签页**：功能切换

**代码位置**：[Dashboard.tsx](file:///d:/project/GoLandProjects/src/aldux-proxy/desktop/renderer/src/pages/Dashboard.tsx)

#### 设置页面
- **网络设置**：SOCKS5/HTTP 端口配置
- **自动连接**：启动自动连接开关
- **管理面板地址**：API 端点配置
- **密码修改**：旧密码验证、新密码设置
- **通知设置**：连接/断开/流量预警通知

**代码位置**：[Settings.tsx](file:///d:/project/GoLandProjects/src/aldux-proxy/desktop/renderer/src/pages/Settings.tsx)

#### 关于页面
- **版本信息**：版本号、构建日期
- **更新检查**：手动检查新版本
- **下载进度**：更新下载进度条
- **功能特性展示**：产品亮点介绍
- **联系方式**：官网、GitHub、技术支持
- **版权声明**：法律信息

**代码位置**：[About.tsx](file:///d:/project/GoLandProjects/src/aldux-proxy/desktop/renderer/src/pages/About.tsx)

### 5.2 实时日志系统

#### 日志采集
- **后端日志**：Go 后端服务日志
- **客户端日志**：代理客户端输出
- **UI 操作日志**：用户操作记录
- **系统日志**：Electron 主进程日志

#### 日志展示
- **实时刷新**：1秒轮询更新
- **自动滚动**：底部自动滚动
- **颜色区分**：不同级别不同颜色
  - INFO：蓝色
  - WARN：黄色
  - ERROR：红色
  - DEBUG：紫色
- **时间戳**：精确到秒的时间戳

#### 日志操作
- **复制功能**：一键复制所有日志
- **清空功能**：清空当前日志
- **级别过滤**：按日志级别筛选
- **关键词搜索**：日志内容搜索

**代码位置**：
- [Dashboard.tsx](file:///d:/project/GoLandProjects/src/aldux-proxy/desktop/renderer/src/pages/Dashboard.tsx#L529-L574)
- [main.go](file:///d:/project/GoLandProjects/src/aldux-proxy/desktop/go-backend/main.go#L138-L149)

### 5.3 系统集成

#### 系统托盘
- **托盘图标**：状态栏图标
- **右键菜单**：快捷操作菜单
- **状态显示**：连接状态显示
- **窗口控制**：显示/隐藏窗口
- **退出程序**：完全退出应用

**代码位置**：[index.ts](file:///d:/project/GoLandProjects/src/aldux-proxy/desktop/main/index.ts#L48-L86)

#### 系统通知
- **连接成功通知**：代理连接成功提醒
- **断开连接通知**：连接断开提醒
- **流量预警通知**：流量使用预警
- **更新提示**：新版本可用通知

**代码位置**：[index.ts](file:///d:/project/GoLandProjects/src/aldux-proxy/desktop/main/index.ts#L168-L170)

#### 窗口管理
- **最小化到托盘**：关闭按钮最小化
- **窗口大小**：可调整窗口尺寸
- **最小尺寸限制**：防止窗口过小
- **置顶功能**：窗口置顶选项

### 5.4 本地后端 API

Go 后端提供完整的 HTTP API 接口：

| 接口 | 方法 | 功能 |
|-----|------|------|
| `/api/login` | POST | 用户登录认证 |
| `/api/connect` | POST | 连接代理服务器 |
| `/api/disconnect` | POST | 断开代理连接 |
| `/api/status` | GET | 获取连接状态 |
| `/api/logs` | GET | 获取连接日志 |
| `/api/change-password` | POST | 修改用户密码 |

**代码位置**：[main.go](file:///d:/project/GoLandProjects/src/aldux-proxy/desktop/go-backend/main.go)

---

## 六、核心技术实现

### 6.1 安全隧道建立流程

```
客户端                          服务端
   |                               |
   |-------- TCP 连接 ----------->|
   |                               |
   |----- TLS 握手 (uTLS) ------->|
   |                               |
   |----- WebSocket 升级 -------->|
   |                               |
   |<--- WebSocket 接受 ----------|
   |                               |
   |----- X25519 密钥交换 ------->|
   |   (Client Public Key)        |
   |                               |
   |<--- X25519 密钥交换 ---------|
   |   (Server Public Key)        |
   |                               |
   |  派生会话密钥 (HKDF)          |  派生会话密钥 (HKDF)
   |                               |
   |----- 认证请求 (加密) ------->|
   |   (用户名、密码)             |
   |                               |
   |<--- 认证响应 (加密) ---------|
   |   (成功/失败)                 |
   |                               |
   |----- smux 会话建立 --------->|
   |                               |
   |<---- 多路复用就绪 -----------|
   |                               |
   |      开始传输加密数据          |
   |   <------------------------>  |
```

**关键代码**：
- 密钥交换：[secure.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/tunnel/secure.go)
- WebSocket 隧道：[tunnel.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/tunnel/tunnel.go)

### 6.2 流量加密解密流程

```
应用数据
    │
    ▼
┌─────────────────┐
│  SOCKS5/HTTP    │  代理协议处理
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│   smux 分帧     │  多路复用封装
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│  AEAD 加密      │  AES-GCM/ChaCha20
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│  混淆填充       │  流量分析防护
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│ WebSocket 封装  │  协议伪装
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│  TLS 记录层     │  TLS 加密传输
└────────┬────────┘
         │
         ▼
      网络传输
```

**关键代码**：
- 加密层：[secure.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/tunnel/secure.go)
- 多路复用：[mux.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/mux/mux.go)

### 6.3 用户认证数据流

```
┌─────────────┐
│  用户登录    │
└──────┬──────┘
       │ 用户名/密码
       ▼
┌──────────────────────┐
│  密码哈希验证 (bcrypt)│
└──────┬───────────────┘
       │
       ├──────────────────────┐
       │ 验证失败             │ 验证成功
       ▼                      ▼
┌─────────────┐      ┌────────────────────┐
│ 返回错误    │      │ 生成 JWT Token     │
└─────────────┘      └────────┬───────────┘
                              │
                              ▼
                    ┌────────────────────┐
                    │  检查账户状态      │
                    │  - 是否启用        │
                    │  - 是否过期        │
                    │  - 流量是否超额    │
                    └────────┬───────────┘
                              │
                              ▼
                    ┌────────────────────┐
                    │  返回用户信息      │
                    │  - 用户详情        │
                    │  - 服务器列表      │
                    │  - 流量统计        │
                    └────────────────────┘
```

**关键代码**：[panel.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/manager/panel.go)

### 6.4 流量统计机制

```
              网络数据包
                  │
                  ▼
        ┌──────────────────┐
        │ TrafficStatConn  │  包装 net.Conn
        └────────┬─────────┘
                 │
    ┌────────────┴────────────┐
    │                         │
    ▼                         ▼
 Read() 计数              Write() 计数
    │                         │
    └────────────┬────────────┘
                 │
                 ▼
        ┌──────────────────┐
        │  内存累加流量     │
        └────────┬─────────┘
                 │
    ┌────────────┴────────────┐
    │  每 10 秒批量同步        │
    │  到 MySQL/Redis         │
    └─────────────────────────┘
```

**关键代码**：
- 流量包装：[main.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/server/main.go#L1-L50)
- 批量同步：[panel.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/manager/panel.go#L110-L160)

---

## 七、部署与运行

### 7.1 服务端部署

#### Docker 部署
```bash
# 使用 docker-compose
docker-compose up -d

# 或单独构建
docker build -t aldux-proxy-server .
docker run -d -p 8443:8443 -p 9090:9090 aldux-proxy-server
```

**配置文件**：[docker-compose.yml](file:///d:/project/GoLandProjects/src/aldux-proxy/docker-compose.yml)

#### Linux 系统服务
```bash
# 安装服务
bash deploy/install.sh

# 启动服务
systemctl start aldux-proxy

# 查看状态
systemctl status aldux-proxy
```

**服务文件**：[aldux-proxy.service](file:///d:/project/GoLandProjects/src/aldux-proxy/deploy/aldux-proxy.service)

### 7.2 客户端运行

#### CLI 客户端
```bash
# Windows
aldux-proxy-client.exe -server 154.219.122.205:8443 \
  -ws-path /ws \
  -socks :1080 \
  -http :8080 \
  -username aldux \
  -password 123456 \
  -log-level debug
```

#### 桌面客户端
```bash
# 开发模式
cd desktop
npm install
npm run electron:dev

# 构建生产版本
npm run electron:build
```

### 7.3 配置文件

#### 服务端配置

> **历史设计稿（未实现/已被取代）**。下面这套 `server.yaml`（单二进制 `aldux-proxy-server`
> + `server.listen` / `admin.*` / `ws_path` 结构）**从未被任何代码加载过**：
> 对应的 `pkg/config.ServerConfig` 是死结构，仓库里那份 `configs/server.yaml` 也已删除。
> 现行配置是 **双进程**模型：`configs/manager.yaml`（manager）与 `configs/node.yaml`（node），
> 详见 [docs/README.md 第 4 章](../README.md#4-配置指南)。此处保留仅作设计演进记录。
```yaml
server:
  listen: :8443
  ws_path: /ws
  tls_cert: certs/server.crt
  tls_key: certs/server.key

admin:
  listen: :9090
  username: admin
  password: admin

storage:
  type: mysql
  mysql:
    host: localhost
    port: 3306
    database: aldux_proxy
    username: root
    password: password
```

#### 客户端配置 [client.yaml](file:///d:/project/GoLandProjects/src/aldux-proxy/configs/client.yaml)
```yaml
server: 154.219.122.205:8443
ws_path: /ws
socks: :1080
http: :8080
username: aldux
password: "123456"
log_level: info
```

---

## 八、安全特性总结

| 安全特性 | 实现方式 | 安全等级 |
|---------|---------|---------|
| **传输加密** | AES-256-GCM / ChaCha20-Poly1305 | ⭐⭐⭐⭐⭐ |
| **密钥交换** | X25519 ECDH | ⭐⭐⭐⭐⭐ |
| **前向保密** | 会话密钥独立派生 | ⭐⭐⭐⭐⭐ |
| **TLS 伪造** | uTLS 浏览器指纹 | ⭐⭐⭐⭐ |
| **流量混淆** | WebSocket + 包填充 + 时序扰乱 | ⭐⭐⭐⭐ |
| **多路复用** | smux 单连接多流 | ⭐⭐⭐ |
| **证书钉扎** | 公钥哈希验证 | ⭐⭐⭐⭐ |
| **密码存储** | bcrypt 哈希 | ⭐⭐⭐⭐⭐ |
| **双因素认证** | TOTP | ⭐⭐⭐⭐ |
| **Kill Switch** | 网络锁定 | ⭐⭐⭐⭐ |
| **内存保护** | 敏感数据加密存储 | ⭐⭐⭐ |
| **密钥轮换** | 定期自动更换 | ⭐⭐⭐⭐ |

---

## 九、性能优化点

1. **连接池复用**：减少 TCP 握手开销
2. **零拷贝**：使用 `io.Copy` 避免内存拷贝
3. **并发模型**：Go 原生 goroutine 调度
4. **缓冲区优化**：合理的读写缓冲区大小
5. **流量统计**：内存累加 + 批量写入
6. **日志级别**：可配置的日志输出级别
7. **TCP 参数**：TCP_NODELAY、SO_KEEPALIVE
8. **超时设置**：合理的连接、读写超时

---

## 十、项目文档

- **项目主页**：[readme.md](file:///d:/project/GoLandProjects/src/aldux-proxy/readme.md)
- **API 文档**：[API.md](file:///d:/project/GoLandProjects/src/aldux-proxy/doc/API.md)
- **协议文档**：[PROTOCOL.md](file:///d:/project/GoLandProjects/src/aldux-proxy/doc/PROTOCOL.md)
- **桌面端文档**：[README.md](file:///d:/project/GoLandProjects/src/aldux-proxy/desktop/README.md)
- **PRD 文档**：[prd-desktop-client.md](file:///d:/project/GoLandProjects/src/aldux-proxy/.trae/documents/prd-desktop-client.md)
- **技术架构**：[tech-architecture-desktop-client.md](file:///d:/project/GoLandProjects/src/aldux-proxy/.trae/documents/tech-architecture-desktop-client.md)

---

## 十一、核心文件速查表

| 功能模块 | 主要文件 | 行数 | 说明 |
|---------|---------|------|------|
| 服务端入口 | [internal/server/main.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/server/main.go) | ~500 | 服务端主逻辑 |
| 客户端入口 | [internal/client/main.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/client/main.go) | ~400 | 客户端主逻辑 |
| 管理面板核心 | [internal/admin/manager/panel.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/manager/panel.go) | ~400 | 用户管理、流量统计 |
| 安全隧道 | [pkg/tunnel/secure.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/tunnel/secure.go) | ~250 | 加密隧道实现 |
| WebSocket 隧道 | [pkg/tunnel/tunnel.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/tunnel/tunnel.go) | ~200 | WebSocket 封装 |
| 流量混淆 | [pkg/tunnel/obfuscation.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/tunnel/obfuscation.go) | ~150 | 混淆算法 |
| 多路复用 | [pkg/mux/mux.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/mux/mux.go) | ~100 | smux 封装 |
| SOCKS5 代理 | [pkg/proxy/socks5.go](file:///d:/project/GoLandProjects/src/aldux-proxy/pkg/proxy/socks5.go) | ~300 | SOCKS5 协议 |
| MySQL 存储 | [internal/admin/storage/mysql.go](file:///d:/project/GoLandProjects/src/aldux-proxy/internal/admin/storage/mysql.go) | ~200 | 数据库操作 |
| 桌面主面板 | [desktop/renderer/src/pages/Dashboard.tsx](file:///d:/project/GoLandProjects/src/aldux-proxy/desktop/renderer/src/pages/Dashboard.tsx) | ~580 | React 主面板 |
| 桌面后端 API | [desktop/go-backend/main.go](file:///d:/project/GoLandProjects/src/aldux-proxy/desktop/go-backend/main.go) | ~380 | Go 后端服务 |
| Electron 主进程 | [desktop/main/index.ts](file:///d:/project/GoLandProjects/src/aldux-proxy/desktop/main/index.ts) | ~200 | Electron 主逻辑 |

---

这就是 Aldux Proxy 项目的完整功能特性和技术架构总结！项目涵盖了从底层网络协议到上层用户界面的完整技术栈，是一个功能完善、安全可靠的企业级代理系统。
