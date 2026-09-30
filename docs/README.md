# Aldux-Proxy 技术文档

**版本**: 1.0.0
**更新日期**: 2026-05-26

---

## 目录

1. [项目概述](#1-项目概述)
2. [系统架构](#2-系统架构)
3. [快速开始](#3-快速开始)
4. [配置指南](#4-配置指南)
5. [功能模块详解](#5-功能模块详解)
   - 5.8 [认证超时机制](#58-认证超时机制)
   - 5.9 [IP 速率限制器](#59-ip-速率限制器)
   - 5.10 [健康检查与统计端点](#510-健康检查与统计端点)
   - 5.11 [优雅关闭](#511-优雅关闭)
   - 5.12 [证书固定](#512-证书固定-certificate-pinning)
   - 5.13 [双因素认证](#513-双因素认证-totp)
   - 5.14 [会话密钥轮换](#514-会话密钥轮换)
   - 5.15 [增强流量混淆](#515-增强流量混淆)
6. [API参考](#6-api参考)
7. [安全机制](#7-安全机制)
8. [部署指南](#8-部署指南)
9. [故障排查](#9-故障排查)

---

## 1. 项目概述

### 1.1 项目简介

Aldux-Proxy 是一款高性能、安全可靠的代理服务器解决方案，支持 SOCKS5 和 HTTP 代理协议，集成了 TLS 加密传输、WebSocket 伪装、多路复用等先进技术。

### 1.2 主要特性

| 特性 | 描述 |
|------|------|
| **SOCKS5 代理** | 支持 Connect、Bind、UDP Associate 命令 |
| **HTTP 代理** | 支持 HTTP/HTTPS 透明代理 |
| **TLS 1.3 加密** | 基于 X25519 ECDHE 的安全传输 |
| **WebSocket 伪装** | 流量伪装成普通 WebSocket 连接 |
| **多路复用** | 基于 smux 的单一连接多流复用 |
| **协议伪装** | 随机填充、心跳、伪装 JSON 消息 |
| **UDP 转发** | SOCKS5 UDP Associate 支持 |
| **用户认证** | bcrypt 密码哈希、JWT 会话管理 |
| **Web 管理面板** | 内嵌 HTML 管理界面 |
| **IP ACL** | 白名单/黑名单访问控制 |
| **流量配额** | 用户流量限制和计费支持 |
| **负载均衡** | 多节点轮询/加权分配 |
| **ACME 证书** | Let's Encrypt 自动证书申请 |

### 1.3 技术栈

- **语言**: Go 1.21+
- **加密**: golang.org/x/crypto (AES-256-GCM, ChaCha20-Poly1305, Ed25519, X25519)
- **WebSocket**: github.com/gorilla/websocket
- **多路复用**: github.com/xtaci/smux
- **HTTP/2**: golang.org/x/net (HTTP/2, h2c)

---

## 2. 系统架构

### 2.1 整体架构

```
┌─────────────────────────────────────────────────────────────┐
│                         客户端                               │
├─────────────────────────────────────────────────────────────┤
│  SOCKS5/HTTP  ──▶  加密隧道  ──▶  多路复用  ──▶  WebSocket │
│    代理层              │                │              │       │
│                       ▼                ▼              ▼       │
│                 ┌─────────────────────────────────────┐      │
│                 │         协议伪装层 (Obfuscation)       │      │
│                 │  • 随机填充 (0~512字节)              │      │
│                 │  • 心跳保活 (15~45秒)                │      │
│                 │  • 伪装 JSON 消息                    │      │
│                 │  • 空闲帧                            │      │
│                 └─────────────────────────────────────┘      │
└─────────────────────────────────────────────────────────────┘
                              │
                              ▼
                    WebSocket over TLS 1.3
                              │
                              ▼
┌─────────────────────────────────────────────────────────────┐
│                         服务端                               │
├─────────────────────────────────────────────────────────────┤
│  WebSocket  ──▶  TLS 终止  ──▶  多路复用  ──▶  SOCKS5      │
│     │                                             │          │
│     ▼                                             ▼          │
│  HTTP 伪装页面                            目标服务器          │
│  (nginx 风格)                                            │
└─────────────────────────────────────────────────────────────┘
```

### 2.2 数据流

1. **连接建立**: 客户端 → TLS 握手 → WebSocket 升级
2. **密钥交换**: X25519 ECDHE 密钥协商
3. **会话建立**: smux 多路复用会话
4. **数据转发**: SOCKS5/HTTP 请求 → 加密隧道 → 目标服务器

### 2.3 目录结构

```
aldux-proxy/
├── manager/                    # 管理节点（用户/节点/认证/统计）
│   ├── cmd/
│   │   ├── main.go             # Manager 入口
│   │   └── initdb/             # 数据库初始化工具
│   └── internal/
│       ├── api/                # HTTP API 处理器（handler.go）
│       ├── grpc/               # gRPC 服务端（节点注册/心跳）
│       ├── model/              # 数据模型（models.go）
│       ├── repository/         # 数据仓库层
│       └── service/            # 业务逻辑层（auth/user/node/metrics/audit/security/session/totp）
├── node/                       # 代理节点（WebSocket 代理服务）
│   ├── cmd/main.go
│   └── internal/
│       ├── config/             # 配置加载
│       ├── logger/             # 日志
│       ├── manager/            # Manager gRPC 客户端
│       ├── proxy/              # SOCKS5/HTTP 代理处理器
│       ├── server/             # WebSocket 服务器
│       └── session/            # 会话管理
├── client/                     # CLI 客户端核心
│   ├── cmd/cli/main.go
│   └── internal/
│       ├── config/             # 配置加载
│       ├── connection/         # 连接管理
│       └── manager/            # Manager API 客户端
├── desktop/                    # Electron 桌面客户端
│   ├── main/                   # Electron 主进程（index.ts / preload.ts）
│   ├── renderer/               # React 渲染进程（pages/store/utils）
│   ├── go-backend/             # 本地 Go 后端（代理连接 + SSE）
│   └── scripts/                # 图标生成等工具
├── web-admin/                  # Web 管理面板（React + TypeScript）
├── mobile/                     # 移动端（Flutter + Go core）
├── pkg/                        # 公共库
│   ├── auth/                   # JWT + bcrypt + TOTP 认证
│   ├── config/                 # 配置加载
│   ├── crypto/                 # 加密工具（AES-GCM / ChaCha20 / KDF）
│   ├── kex/                    # 密钥交换（X25519 / Ed25519）
│   ├── logger/                 # 日志
│   ├── mux/                    # smux 多路复用封装
│   ├── proto/                  # gRPC 协议定义（node.proto）
│   ├── proxy/                  # SOCKS5 / HTTP 代理协议 + 服务选择器
│   ├── security/               # ACL / 限流 / 配额 / 证书固定
│   ├── tunnel/                 # WebSocket 加密隧道 + 混淆 + 密钥轮换
│   └── utils/                  # 通用工具（限流 / 邮件 / 滑块验证码）
├── configs/                    # 配置文件（manager/node/client.yaml）
├── deploy/                     # 部署脚本（systemd / 证书生成 / 安装脚本）
├── docker/                     # Docker 构建文件 + MySQL 初始化
├── scripts/                    # 构建/初始化脚本
├── certs/                      # TLS 证书
└── docs/                       # 文档
    ├── README.md               # 本文档
    ├── API.md                  # API 文档
    ├── PROTOCOL.md             # 协议文档
    ├── FEATURES.md             # 功能清单
    ├── ARCHITECTURE-v2.md      # 架构文档
    └── notes/                  # 设计笔记
```

---

## 3. 快速开始

### 3.1 编译项目

#### 前提条件

- Go 1.21+ 已安装
- 配置好 `GOPATH` 环境变量

#### Go 编译环境变量说明

在跨平台编译时，需要设置以下环境变量：

| 变量名 | 说明 | 常用值 |
|--------|------|--------|
| `GOOS` | 目标操作系统 | `windows` / `linux` / `darwin`（macOS） |
| `GOARCH` | 目标架构 | `amd64` / `arm64` / `386` |
| `CGO_ENABLED` | 是否启用 CGO | `0`（禁用，纯 Go） / `1`（启用） |

> **重要**：
> - 在 **PowerShell** 中使用 `$env:GOOS = "linux"` 设置
> - 在 **CMD** 中使用 `set GOOS=linux` 设置
> - 在 **Linux/macOS** 中使用 `export GOOS=linux` 设置

#### 在 Windows PowerShell 中设置环境变量

```powershell
# 设置 Linux 编译环境
$env:GOOS = "linux"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"

# 设置 macOS 编译环境
$env:GOOS = "darwin"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"

# 设置 Windows 编译环境（默认）
$env:GOOS = "windows"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"
```

#### 在 Windows CMD 中设置环境变量

```cmd
:: 设置 Linux 编译环境
set GOOS=linux
set GOARCH=amd64
set CGO_ENABLED=0

:: 设置 Windows 编译环境（默认）
set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0
```

#### 在 Windows 上编译（推荐）

##### 编译 Windows 客户端

```powershell
# 进入项目目录
cd d:\project\GoLandProjects\src\aldux-proxy

# 编译 Windows 客户端
go build -o dist/aldux-proxy-client.exe ./client/cmd/cli

# 验证编译结果
ls dist/aldux-proxy-client.exe
```

##### 在 Windows 上交叉编译 Linux 服务端

```powershell
# 进入项目目录
cd d:\project\GoLandProjects\src\aldux-proxy

# 设置交叉编译环境变量（Linux amd64）
$env:GOOS = "linux"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"

# 编译 Linux 服务端
go build -o dist/aldux-proxy-server ./node/cmd

# 恢复 Windows 编译环境
$env:GOOS = "windows"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"

# 验证编译结果
ls dist/aldux-proxy-server
```

##### 一次性编译双平台

```powershell
# 进入项目目录
cd d:\project\GoLandProjects\src\aldux-proxy

# 编译 Windows 客户端
go build -o dist/aldux-proxy-client.exe ./client/cmd/cli

# 编译 Linux 服务端
$env:GOOS = "linux"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"
go build -o dist/aldux-proxy-server ./node/cmd

# 恢复环境
$env:GOOS = "windows"
$env:GOARCH = "amd64"

# 查看编译产物
ls dist/
```

#### 在 Linux 上编译

##### 编译 Linux 服务端

```bash
# 进入项目目录
cd /path/to/aldux-proxy

# 编译 Linux 服务端
go build -o dist/aldux-proxy-server ./node/cmd

# 编译 Linux 客户端（可选）
go build -o dist/aldux-proxy-client ./client/cmd/cli
```

##### 在 Linux 上交叉编译 Windows 客户端

```bash
# 安装交叉编译工具（Ubuntu/Debian）
sudo apt update && sudo apt install gcc-mingw-w64 -y

# 设置交叉编译环境
export GOOS=windows
export GOARCH=amd64
export CGO_ENABLED=1
export CC=x86_64-w64-mingw32-gcc

# 编译 Windows 客户端
go build -o dist/aldux-proxy-client.exe ./client/cmd/cli

# 恢复环境
unset GOOS GOARCH CGO_ENABLED CC
```

#### 使用构建脚本

```powershell
# Windows - 使用 PowerShell 脚本
.\scripts\build.bat

# Linux - 使用 Shell 脚本
./scripts/build.sh
```

#### 编译注意事项

| 平台 | GOOS | GOARCH | CGO_ENABLED | 说明 |
|------|------|--------|-------------|------|
| Windows | windows | amd64 | 0 | 纯 Go 编译 |
| Linux | linux | amd64 | 0 | 纯 Go 编译，无需 C 依赖 |
| Linux (ARM) | linux | arm64 | 0 | ARM 服务器 |

### 3.2 部署与连接流程

#### 整体架构

```
┌─────────────────────────────────────────────────────────────────┐
│                     Windows 客户端 PC                          │
│  ┌─────────────────────────────────────────────────────────┐   │
│  │  aldux-proxy-client.exe                                │   │
│  │  • 监听本地端口: SOCKS5 (:1080) / HTTP (:8080)         │   │
│  │  • 连接远程服务器: wss://your-server.com:443/ws        │   │
│  └─────────────────────────────────────────────────────────┘   │
│                              │                                  │
│                              ▼                                  │
│                    WebSocket over TLS 1.3                       │
│                              │                                  │
│                              ▼                                  │
│  ┌─────────────────────────────────────────────────────────┐   │
│  │                   Linux 服务器                          │   │
│  │  ┌─────────────────────────────────────────────────┐   │   │
│  │  │  aldux-proxy-server                             │   │   │
│  │  │  • 监听端口: 443 (WebSocket/TLS)                │   │   │
│  │  │  • 管理面板: 9090 (HTTP)                        │   │   │
│  │  └─────────────────────────────────────────────────┘   │   │
│  └─────────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────────┘
```

### 3.3 启动服务端（Linux）

#### 步骤 1：上传服务端程序到 Linux 服务器

```powershell
# 在 Windows 上使用 PowerShell 上传（需要安装 OpenSSH）
scp dist/aldux-proxy-server user@your-server.com:/opt/aldux-proxy/

# 或者使用 FTP/SFTP 工具上传
```

#### 步骤 2：在 Linux 服务器上启动

```bash
# 登录服务器
ssh user@your-server.com

# 进入程序目录
cd /opt/aldux-proxy

# 赋予执行权限
chmod +x aldux-proxy-server

# 方式一：直接启动（前台运行，用于测试）
./aldux-proxy-server -listen :443 -ws-path /ws -log-level debug

# 方式二：后台运行
nohup ./aldux-proxy-server -listen :443 -ws-path /ws > /var/log/aldux-proxy.log 2>&1 &

# 方式三：使用完整参数启动
./aldux-proxy-server \
  -listen :443 \
  -ws-path /ws \
  -admin :9090 \
  -cert certs/server.crt \
  -key certs/server.key \
  -log-level info
```

#### 步骤 3：检查服务端运行状态

```bash
# 检查进程是否运行
ps aux | grep aldux-proxy

# 检查端口监听
netstat -tlnp | grep 443

# 查看日志
tail -f /var/log/aldux-proxy.log
```

### 3.4 启动客户端（Windows）

#### 方式一：命令行启动

```powershell
# 进入客户端目录
cd d:\project\GoLandProjects\src\aldux-proxy\dist

# 基本启动（连接远程服务器）
.\aldux-proxy-client.exe -server your-server.com:443 -ws-path /ws

# 指定本地代理端口
.\aldux-proxy-client.exe `
  -server your-server.com:443 `
  -ws-path /ws `
  -socks :1080 `
  -http :8080

# 带认证的完整参数
.\aldux-proxy-client.exe `
  -server your-server.com:443 `
  -ws-path /ws `
  -socks :1080 `
  -http :8080 `
  -username aldux `
  -password your-password `
  -log-level debug
```

#### 方式二：使用配置文件启动

```powershell
# 创建 client.yaml 配置文件
@'
server:
  address: your-server.com:443
  ws_path: /ws
  username: aldux
  password: your-password

proxy:
  socks_addr: :1080
  http_addr: :8080

logging:
  level: debug
'@ | Out-File -FilePath client.yaml -Encoding utf8

# 使用配置文件启动
.\aldux-proxy-client.exe -config client.yaml
```

#### 客户端启动日志说明

```powershell
# 成功连接的日志示例：
Using TLS fingerprint: chrome_120 (SNI: your-server.com)
Connecting to wss://your-server.com:443/ws...
Server response: 101 Switching Protocols
Starting key exchange...
Key exchange successful!
Establishing multiplex session...
Multiplex session established
SOCKS5 proxy started, listening on :1080
HTTP CONNECT proxy started, listening on :8080
```

### 3.5 验证代理连接

#### 方法一：使用 curl 测试

```powershell
# 在 Windows PowerShell 中测试 SOCKS5 代理
curl -x socks5://127.0.0.1:1080 https://httpbin.org/ip

# 测试 HTTP 代理
curl -x http://127.0.0.1:8080 https://httpbin.org/ip
```

#### 方法二：配置浏览器使用代理

1. **打开浏览器设置**
2. **找到代理设置**：
   - Firefox: 设置 → 网络设置 → 手动配置代理
   - Chrome: 设置 → 系统 → 打开您计算机的代理设置
3. **配置代理**：
   - SOCKS 主机：`127.0.0.1`，端口：`1080`
   - 或 HTTP 代理：`127.0.0.1`，端口：`8080`
4. **访问测试网站**：访问 `https://httpbin.org/ip` 查看出口 IP

#### 方法三：使用 PowerShell 测试

```powershell
# 设置代理环境变量
$env:http_proxy = "http://127.0.0.1:8080"
$env:https_proxy = "http://127.0.0.1:8080"

# 测试访问
Invoke-WebRequest https://httpbin.org/ip | Select-Object -ExpandProperty Content

# 清除代理环境变量
Remove-Item Env:\http_proxy
Remove-Item Env:\https_proxy
```

### 3.6 管理面板访问

```bash
# 访问管理面板（在浏览器中）
http://your-server.com:9090

# 默认账号
用户名：admin
密码：<默认密码>
```

---

## 4. 配置指南

### 4.1 服务端配置

#### 4.1.1 命令行参数

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `-listen` | `:443` | 服务监听地址 |
| `-ws-path` | `/ws` | WebSocket 路径 |
| `-admin` | `:9090` | 管理面板地址 |
| `-cert` | `cert.pem` | TLS 证书文件 |
| `-key` | `key.pem` | TLS 私钥文件 |
| `-log-level` | `info` | 日志级别 (debug/info/warn/error) |

#### 4.1.2 配置文件 (server.yaml)

```yaml
server:
  listen: :443
  ws_path: /ws
  cert: cert.pem
  key: key.pem

admin:
  enabled: true
  listen: :9090
  username: admin
  password: <默认密码>

logging:
  level: info
  file: /var/log/aldux-proxy.log

security:
  ip_whitelist:
    - 192.168.1.0/24
    - 10.0.0.1
  ip_blacklist:
    - 1.2.3.4
  max_connections: 10000
  per_ip_limit: 10
  auth_timeout_seconds: 30
  rate_limit_window_seconds: 60
  rate_limit_max_requests: 100
  totp_required: true

crypto:
  algorithm: aes-256-gcm
  key_rotation_interval_minutes: 30

obfuscation:
  enable: true
  level: 3
  protocol_mimic: web

relay:
  enabled: false
  strategy: leastconn
  nodes:
    - address: node1.example.com
      port: 443
      weight: 1
    - address: node2.example.com
      port: 443
      weight: 2
```

### 4.2 客户端配置

#### 4.2.1 命令行参数

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `-server` | `localhost:443` | 服务端地址 |
| `-ws-path` | `/ws` | WebSocket 路径 |
| `-socks` | `:1080` | SOCKS5 监听地址 |
| `-http` | `:8080` | HTTP 代理监听地址 |
| `-username` | - | 认证用户名 |
| `-password` | - | 认证密码 |
| `-log-level` | `info` | 日志级别 |

#### 4.2.2 配置文件 (client.yaml)

```yaml
server:
  address: your-server.com
  port: 443
  ws_path: /ws
  username: user1
  password: secret

proxy:
  socks_addr: 127.0.0.1:1080
  http_addr: 127.0.0.1:8080
  remote_dns: true

tunnel:
  cipher: aes-256-gcm
  keepalive: 30s
  key_rotation_interval: 30m

tls:
  sni: www.google.com
  fingerprint: chrome_120
  pin_cert_fingerprint: "abc123def456..."
  allowed_fingerprints:
    - "abc123def456..."
    - "ghi789jkl012..."

obfuscation:
  enable: true
  level: 3
  protocol_mimic: web

logging:
  level: info
```

### 4.3 环境变量

#### 4.3.1 服务端环境变量

| 变量名 | 默认值 | 说明 |
|--------|--------|------|
| `ALDUX_SERVER_LISTEN` | `:443` | 服务监听地址 |
| `ALDUX_WS_PATH` | `/ws` | WebSocket 路径 |
| `ALDUX_ADMIN_LISTEN` | `:9090` | 管理面板地址 |
| `ALDUX_CERT_FILE` | `cert.pem` | TLS 证书文件路径 |
| `ALDUX_KEY_FILE` | `key.pem` | TLS 私钥文件路径 |
| `ALDUX_LONGKEY_FILE` | `/etc/aldux-proxy/long-term.key` | Ed25519 长期密钥文件 |
| `ALDUX_LOG_LEVEL` | `info` | 日志级别 (debug/info/warn/error) |
| `ALDUX_LOG_FILE` | - | 日志文件路径（留空则输出到控制台） |

#### 4.3.2 客户端环境变量

| 变量名 | 默认值 | 说明 |
|--------|--------|------|
| `ALDUX_SERVER` | `localhost:443` | 服务端地址（格式：host:port） |
| `ALDUX_WS_PATH` | `/ws` | WebSocket 路径 |
| `ALDUX_SOCKS_ADDR` | `:1080` | SOCKS5 监听地址 |
| `ALDUX_HTTP_ADDR` | `:8080` | HTTP 代理监听地址 |
| `ALDUX_USERNAME` | - | 认证用户名 |
| `ALDUX_PASSWORD` | - | 认证密码 |
| `ALDUX_TLS_CERT_FILE` | - | 自定义 CA 证书文件 |
| `ALDUX_TLS_FINGERPRINT` | `chrome_120` | TLS 指纹类型 |
| `ALDUX_TLS_SNI` | - | 自定义 SNI 名称（留空则自动从服务端地址提取） |
| `ALDUX_LOG_LEVEL` | `info` | 日志级别 |

#### 4.3.3 在 Linux 上设置环境变量

##### 临时生效（当前会话）

```bash
# 设置单个变量
export ALDUX_SERVER="your-server.com:443"
export ALDUX_USERNAME="aldux"
export ALDUX_PASSWORD="your-password"

# 启动服务端
./aldux-proxy-server

# 启动客户端
./aldux-proxy-client
```

##### 永久生效（所有会话）

```bash
# 编辑 bash 配置文件
nano ~/.bashrc

# 添加以下内容
export ALDUX_SERVER="your-server.com:443"
export ALDUX_USERNAME="aldux"
export ALDUX_PASSWORD="your-password"
export ALDUX_LOG_LEVEL="debug"

# 使配置生效
source ~/.bashrc
```

##### 系统级配置（所有用户）

```bash
# 编辑系统环境变量文件
sudo nano /etc/profile.d/aldux-proxy.sh

# 添加以下内容
export ALDUX_SERVER="your-server.com:443"
export ALDUX_USERNAME="aldux"
export ALDUX_PASSWORD="your-password"

# 赋予执行权限
sudo chmod +x /etc/profile.d/aldux-proxy.sh

# 使配置生效（需要重新登录）
```

#### 4.3.4 在 Windows 上设置环境变量

##### 方法一：PowerShell 临时设置（当前会话）

```powershell
# 设置环境变量
$env:ALDUX_SERVER = "your-server.com:443"
$env:ALDUX_USERNAME = "aldux"
$env:ALDUX_PASSWORD = "your-password"
$env:ALDUX_LOG_LEVEL = "debug"

# 启动客户端
.\aldux-proxy-client.exe
```

##### 方法二：PowerShell 永久设置（用户级别）

```powershell
# 设置用户级环境变量（永久生效）
[Environment]::SetEnvironmentVariable("ALDUX_SERVER", "your-server.com:443", "User")
[Environment]::SetEnvironmentVariable("ALDUX_USERNAME", "aldux", "User")
[Environment]::SetEnvironmentVariable("ALDUX_PASSWORD", "your-password", "User")
[Environment]::SetEnvironmentVariable("ALDUX_LOG_LEVEL", "debug", "User")

# 需要重启 PowerShell 才能生效
```

##### 方法三：图形界面设置（Windows 10/11）

1. **打开系统属性**：
   - 按 `Win + R`，输入 `sysdm.cpl`，回车
   - 或：设置 → 系统 → 关于 → 高级系统设置

2. **进入环境变量**：
   - 点击「高级」选项卡
   - 点击「环境变量」按钮

3. **添加用户变量**：
   - 在「用户变量」区域，点击「新建」
   - 变量名：`ALDUX_SERVER`
   - 变量值：`your-server.com:443`
   - 点击「确定」

4. **添加更多变量**：
   - `ALDUX_USERNAME` = `aldux`
   - `ALDUX_PASSWORD` = `your-password`
   - `ALDUX_LOG_LEVEL` = `debug`

5. **应用更改**：
   - 点击「确定」关闭所有窗口
   - 重启终端/程序使更改生效

#### 4.3.5 优先级说明

配置来源的优先级从高到低：

1. **命令行参数**（最高优先级）
2. **配置文件**（`-config` 参数指定）
3. **环境变量**
4. **默认值**（最低优先级）

示例：
```powershell
# 命令行参数 > 环境变量
$env:ALDUX_SERVER = "default-server.com:443"
.\aldux-proxy-client.exe -server "override-server.com:443"
# 实际使用: override-server.com:443
```

#### 4.3.6 使用环境变量启动示例

##### Linux 服务端

```bash
# 设置环境变量
export ALDUX_SERVER_LISTEN=":443"
export ALDUX_WS_PATH="/ws"
export ALDUX_ADMIN_LISTEN=":9090"
export ALDUX_CERT_FILE="/opt/aldux-proxy/certs/server.crt"
export ALDUX_KEY_FILE="/opt/aldux-proxy/certs/server.key"
export ALDUX_LOG_LEVEL="info"

# 启动服务（无需命令行参数）
./aldux-proxy-server
```

##### Windows 客户端

```powershell
# 设置环境变量
$env:ALDUX_SERVER = "your-server.com:443"
$env:ALDUX_WS_PATH = "/ws"
$env:ALDUX_SOCKS_ADDR = ":1080"
$env:ALDUX_HTTP_ADDR = ":8080"
$env:ALDUX_USERNAME = "aldux"
$env:ALDUX_PASSWORD = "your-password"
$env:ALDUX_LOG_LEVEL = "debug"

# 启动客户端（无需命令行参数）
.\aldux-proxy-client.exe
```

---

## 5. 功能模块详解

### 5.1 加密隧道 (pkg/tunnel)

#### 5.1.1 安全传输层

基于 TLS 1.3 和 X25519 ECDHE 密钥交换：

```go
// 密钥交换流程
ClientHello (X25519 公钥)
        │
        ▼
ServerHello (X25519 公钥)
        │
        ▼
Pre-Master Secret ──▶ HKDF ──▶ AES-256-GCM 密钥
```

#### 5.1.2 帧结构

```
┌──────────┬──────────┬──────────────┐
│  Nonce  │ Ciphertext │   Tag (16B)  │
│  (12B)  │   (var)   │              │
└──────────┴──────────┴──────────────┘
```

### 5.2 协议伪装 (pkg/tunnel/obfuscation.go)

#### 5.2.1 随机填充

每个数据包随机添加 0~512 字节填充，打破流量特征：

```go
// 填充生成
padding := GenerateRandomPadding()
// 实际大小根据网络状况动态调整
```

#### 5.2.2 心跳机制

15~45 秒随机间隔发送 WebSocket Ping：

```go
// 判断是否发送心跳
if obfuscator.ShouldSendHeartbeat() {
    wsConn.WritePing()
}
```

#### 5.2.3 伪装消息

模拟真实应用流量：

| 消息类型 | 内容示例 |
|----------|----------|
| `stock_ticker` | AAPL: $178.50 (+1.2%) |
| `chat_message` | 用户在线状态更新 |
| `notification` | 系统通知推送 |
| `weather_update` | 城市天气信息 |

#### 5.2.4 空闲帧

定期发送 Base64 随机文本，保持连接活跃：

```go
// 每 45 秒发送一次
if time.Now().Unix()%45 == 0 {
    wsConn.WriteText(GenerateIdleFrame())
}
```

### 5.3 多路复用 (pkg/mux)

基于 smux 实现单一连接多流复用：

```
┌─────────────────────────────────────────┐
│         单一 TCP/TLS 连接                │
├─────────────────────────────────────────┤
│  Stream 1: SOCKS5 CONNECT                │
│  Stream 2: SOCKS5 CONNECT                │
│  Stream 3: HTTP Proxy Request            │
│  Stream 4: UDP Associate                 │
│  ...                                    │
└─────────────────────────────────────────┘
```

### 5.4 SOCKS5 代理 (pkg/proxy/socks5.go)

支持以下 SOCKS5 命令：

| 命令 | 功能 | 支持 |
|------|------|------|
| `CONNECT` | TCP 连接 | ✅ |
| `BIND` | 被动连接 | ✅ |
| `UDP ASSOCIATE` | UDP 转发 | ✅ |

#### 5.4.1 CONNECT 命令流程

```
Client                      Proxy                      Target
  │                           │                           │
  │─── CONNECT ──────────────▶│                           │
  │                           │─── Connect ──────────────▶│
  │                           │                           │
  │◀── Reply (success) ───────│◀── Reply (success) ───────│
  │                           │                           │
  │═══ Data Transfer ═════════│═══════════════════════════│
```

### 5.5 HTTP 代理 (pkg/proxy/http.go)

支持 HTTP 和 HTTPS (CONNECT) 隧道：

```go
// HTTP CONNECT 隧道
client ──▶ CONNECT google.com:443 ──▶ proxy
                                            │
client ◀════════════════════════════════════│
        (建立到目标的 TLS 隧道)
```

### 5.6 UDP 转发

#### 5.6.1 SOCKS5 UDP Associate

```
Client                         Proxy                         Target
  │                               │                              │
  │─── UDP ASSOCIATE ──────────▶│                              │
  │◀── Reply (UDP Port) ─────────│                              │
  │                               │                              │
  │═══ UDP Datagram ═════════════│════════ UDP Datagram ════════│
  │    (fragmented if needed)    │                              │
```

### 5.7 用户认证 (pkg/auth/auth.go)

#### 5.7.1 认证帧格式

```
┌────────┬────────┬─────────────────┬─────────────────┬──────────┐
│  Type  │ Username Len │  Username  │ Password Len │  Password │ Timestamp
│ (1B)   │    (2B)      │  (var)     │    (2B)     │   (var)  │  (8B)
└────────┴────────┴─────────────────┴─────────────────┴──────────┘
```

#### 5.7.2 bcrypt 哈希

密码使用 bcrypt 加密存储，默认 cost = 10：

```go
// 密码哈希
hash, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)

// 密码验证
err := bcrypt.CompareHashAndPassword(hash, []byte(password))
```

### 5.8 认证超时机制

服务端实现了认证超时机制，确保连接在规定时间内完成认证，防止资源浪费：

```go
// 认证超时配置
authTimeout := 30 * time.Second
conn.SetReadDeadline(time.Now().Add(authTimeout))

// 超时处理
if err != nil {
    if errors.Is(err, context.DeadlineExceeded) {
        logger.Warn("Authentication timeout for client: %s", remoteIP)
        return
    }
}
```

**配置参数**

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `auth_timeout_seconds` | 30 | 认证超时时间（秒） |

### 5.9 IP 速率限制器

服务端实现了基于 IP 的速率限制，防止恶意连接攻击：

```go
// 检查速率限制
if !CheckRateLimit(remoteIP) {
    logger.Warn("Connection rejected - Rate limit exceeded for IP: %s", remoteIP)
    return
}
```

**配置参数**

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `rate_limit_window_seconds` | 60 | 速率限制时间窗口（秒） |
| `rate_limit_max_requests` | 100 | 窗口内最大请求数 |

### 5.10 健康检查与统计端点

服务端提供健康检查和连接统计 API：

#### 5.10.1 健康检查端点

```bash
# 访问健康检查
curl http://your-server.com:9090/health

# 响应示例
{"status":"healthy","timestamp":"2024-01-01T12:00:00Z"}
```

#### 5.10.2 连接统计端点

```bash
# 访问连接统计
curl http://your-server.com:9090/stats

# 响应示例
{
  "connections": 42,
  "bytes_read": 10485760,
  "bytes_written": 20971520,
  "uptime": 3600
}
```

#### 5.10.3 统计指标说明

| 指标 | 说明 |
|------|------|
| `connections` | 当前活跃连接数 |
| `bytes_read` | 总读取字节数 |
| `bytes_written` | 总写入字节数 |
| `uptime` | 服务运行时间（秒） |

### 5.11 优雅关闭

服务端支持优雅关闭，确保在收到终止信号时平滑处理：

```go
// 信号处理
sigChan := make(chan os.Signal, 1)
signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

go func() {
    sig := <-sigChan
    logger.Warn("SHUTDOWN SIGNAL RECEIVED: %s", sig)
    
    // 停止管理面板
    adminServer.Stop()
    
    // 停止隧道服务
    tunnel.Stop()
    
    logger.Info("SHUTDOWN COMPLETE")
}()
```

**关闭流程**

1. 接收 SIGINT/SIGTERM 信号
2. 停止管理面板服务器
3. 停止隧道服务，等待现有连接完成
4. 输出关闭日志，退出程序

### 5.12 证书固定 (Certificate Pinning)

防止中间人攻击的重要安全措施，客户端只接受预定义指纹的证书：

```go
// 配置证书指纹
fingerprints := []string{
    "abc123def456...",  // 主证书指纹
    "ghi789jkl012...",  // 备用证书指纹
}
SetCertPinFingerprints(fingerprints, true)
```

**配置示例**

```yaml
tls:
  pin_cert_fingerprint: "abc123def456..."
  allowed_fingerprints:
    - "abc123def456..."
    - "ghi789jkl012..."
```

**获取证书指纹**

```bash
# 获取服务器证书指纹
openssl s_client -connect your-server.com:443 < /dev/null | \
    openssl x509 -noout -fingerprint -sha256
```

### 5.13 双因素认证 (TOTP)

支持基于时间的一次性密码认证：

```go
totpAuth := auth.NewTOTPAuthenticator()

// 生成密钥
secret, _ := totpAuth.GenerateSecret()

// 验证验证码
valid, _ := totpAuth.VerifyCode(secret, "123456")
```

**配置示例**

```yaml
auth:
  enable: true
  totp_required: true
```

**使用流程**

1. 用户登录时输入用户名密码
2. 系统要求输入 TOTP 验证码
3. 用户使用认证器 APP（如 Google Authenticator）生成验证码
4. 系统验证验证码有效性

### 5.14 会话密钥轮换

定期自动更换加密密钥，降低密钥泄露风险：

```go
// 创建密钥轮换管理器（每30分钟轮换一次）
rotationManager := NewKeyRotationManager(secureTunnel, 30*time.Minute)
rotationManager.Start()
```

**配置参数**

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `key_rotation_interval_minutes` | 30 | 密钥轮换间隔（分钟） |
| `min_rotation_interval` | 5 | 最小轮换间隔（分钟） |
| `max_rotation_interval` | 120 | 最大轮换间隔（分钟） |

### 5.15 增强流量混淆（规划中，尚未实现）

> ⚠️ **本节描述的特性当前未实现。** 基础协议伪装见 [5.2 协议伪装](#52-协议伪装-pkgtunnelobfuscationgo)，
> 那是实际生效的部分。下面的「高级混淆器」曾存在于 `pkg/tunnel/advanced_obfuscation.go`，
> 因全仓库零引用（无生产调用方、无测试）已于代码整洁化中删除。
> 下表保留为设计规格，供后续实现时参考。

设计目标是支持多种协议伪装，模拟真实应用流量特征：

**混淆等级**

| 等级 | 描述 |
|------|------|
| **Level 1 (Low)** | 基础填充，打破固定模式 |
| **Level 2 (Medium)** | 自适应填充，模拟目标协议包大小 |
| **Level 3 (High)** | 混合伪造数据，深度伪装 |

**支持的协议模式**

| 模式 | 特征 | 适用场景 |
|------|------|----------|
| `web` | 中等包大小，不规则间隔 | 浏览器流量 |
| `video` | 大包，高频 | 视频流 |
| `chat` | 小包，低频 | 即时通讯 |
| `game` | 小包，高频 | 游戏流量 |

**配置示例（规划中，当前无效）**

当前配置结构体只识别 `obfuscation.enable`，下面这两项尚无对应字段：

```yaml
obfuscation:
  enable: true
  level: 3            # 尚未实现
  protocol_mimic: "web"   # 尚未实现
```

### 5.16 Web 管理面板 (web-admin)

访问地址: `http://127.0.0.1:9090`

默认管理员账号: `admin` / `<默认密码>`

#### 5.16.1 功能特性

- 实时统计仪表盘
- 用户管理 (CRUD)
- 在线用户监控
- 连接日志 (目标地址 HMAC 脱敏)
- 踢出用户功能

#### 5.16.2 安全特性

**防暴力破解机制**

| 特性 | 配置值 |
|------|--------|
| 最大登录尝试次数 | 5 次 |
| 锁定持续时间 | 15 分钟 |
| 失败计数窗口 | 10 分钟 |

**滑动验证 (Slider Verification)**

服务器端 Token 验证机制：
1. 用户访问登录页面时，服务端生成一次性 VerifyToken
2. Token 有效期：5 分钟
3. 用户完成滑动验证后，Token 被标记为已使用
4. 登录时必须携带有效的 VerifyToken

---

## 6. API 参考

### 6.1 管理面板 API

#### 认证接口

```
POST /api/auth/login
Request:  {"username": "admin", "password": "<默认密码>"}
Response: {"token": "eyJhbGciOiJIUzI1NiIs..."}

POST /api/auth/logout
Response: {"message": "logged out"}
```

#### 用户管理

```
GET /api/users
Response: [{"username": "user1", "created_at": "...", ...}]

POST /api/users
Request:  {"username": "user2", "password": "pass123"}

DELETE /api/users?username=user2

PUT /api/users
Request:  {"username": "user1", "enabled": false, "traffic_limit": 10737418240}
```

#### 监控接口

```
GET /api/stats
Response: {
  "uptime": 3600000000000,
  "online_users": 5,
  "total_traffic": 107374182400,
  "active_streams": 12
}

GET /api/online
Response: [{"username": "user1", "ip": "192.168.1.100", ...}]

POST /api/kick
Request:  {"username": "user1"}
```

#### 日志接口

```
GET /api/logs
Response: [{"timestamp": "...", "username": "user1", "target_hmac": "abc123...", ...}]

DELETE /api/logs
```

### 6.2 API 认证

除登录接口外，所有 API 需要在 Header 中携带 JWT Token：

```
Authorization: Bearer eyJhbGciOiJIUzI1NiIs...
```

---

## 7. 安全机制

### 7.1 防暴力破解

管理面板登录接口实现了防暴力破解机制：

```
┌─────────────────────────────────────────────────────────────┐
│                      登录尝试流程                            │
├─────────────────────────────────────────────────────────────┤
│                                                             │
│   用户输入用户名密码                                          │
│          │                                                   │
│          ▼                                                   │
│   检查账户是否被锁定                                          │
│     │                                                        │
│     ├── 是 ──▶ 返回 429 错误（账户已被锁定）                   │
│     │                                                        │
│     └── 否 ──▶ 验证用户名密码                                  │
│                   │                                          │
│                   ├── 失败 ──▶ 增加失败计数                   │
│                   │         检查是否达到锁定阈值              │
│                   │         是 ──▶ 锁定账户 15 分钟            │
│                   │         否 ──▶ 检查失败计数窗口            │
│                   │              窗口外 ──▶ 重置计数          │
│                   │              窗口内 ──▶ 继续累计            │
│                   │                                          │
│                   └── 成功 ──▶ 重置失败计数                   │
│                              清除锁定状态                      │
│                                                             │
└─────────────────────────────────────────────────────────────┘
```

**配置参数**

| 参数 | 值 | 说明 |
|------|-----|------|
| MaxLoginAttempts | 5 | 锁定前的最大尝试次数 |
| LockoutDuration | 15分钟 | 账户锁定持续时间 |
| FailureWindow | 10分钟 | 失败计数的时间窗口 |

### 7.2 传输安全

| 特性 | 说明 |
|------|------|
| TLS 1.3 | 最新 TLS 协议，支持前向保密 |
| X25519 ECDHE | 临时密钥交换，每次会话不同 |
| AES-256-GCM | 认证加密，防篡改 |
| ChaCha20-Poly1305 | 备用加密算法 |

### 7.3 密钥交换

```
                    密钥交换流程

   Client                                    Server
     │                                         │
     │  1. 生成 X25519 临时密钥对              │
     │                                         │
     │  2. 发送 ClientHello                     │
     │     (临时公钥 + 支持的加密套件)          │
     │ ──────────────────────────────────────▶│
     │                                         │
     │                      3. 生成 Server 密钥对
     │                      4. 发送 ServerHello
     │                           (临时公钥)     │
     │ ◀──────────────────────────────────────│
     │                                         │
     │  5. 计算共享密钥                         │
     │     SharedSecret = X25519(priv, pub)   │
     │                                         │
     │  6. 派生会话密钥                         │
     │     MasterSecret = HKDF(SharedSecret)  │
     │     SessionKeys = HKDF(MasterSecret)   │
     │                                         │
```

### 7.4 IP 访问控制

```go
// IP ACL 示例
acl := security.GetIPACL()

// 添加白名单
acl.AddIP("192.168.1.0/24", "whitelist", "内网")

// 添加黑名单
acl.AddIP("1.2.3.4", "blacklist", "恶意IP")

// 检查连接
allowed, reason := acl.CheckConnection("192.168.1.100")
```

### 7.5 连接限制

```go
// 连接限制器
limiter := security.GetConnLimiter()

limiter.SetGlobalLimit(10000)     // 全局限制
limiter.SetPerIPLimit(10)        // 每IP限制
limiter.SetPerUserLimit("user1", 5) // 每用户限制

// 检查
allowed, reason := limiter.CheckConnection("192.168.1.1", "user1")
```

### 7.5 流量配额

```go
// 设置用户配额
quota := &security.UserQuota{
    UploadLimit:   1024 * 1024 * 1024 * 10,  // 10GB
    DownloadLimit: 1024 * 1024 * 1024 * 50,  // 50GB
    TotalQuota:    1024 * 1024 * 1024 * 100, // 100GB
    ResetAt:       time.Now().AddDate(0, 1, 0).Unix(), // 每月重置
}

security.GetTrafficQuota().SetUserQuota("user1", quota)
```

### 7.6 日志脱敏

日志中的目标地址使用 HMAC-SHA256 哈希存储：

```go
// 原始目标不存储
log.Target = "google.com:443"  // 仅在内存中使用

// 存储哈希值
log.TargetHMAC = HashTarget("google.com:443")
// 结果: "VHJ1c3RlZCBhZGRyZXNz" (不可逆)
```

---

## 8. 部署指南

### 8.1 系统要求

| 项目 | 最低要求 | 推荐配置 |
|------|----------|----------|
| CPU | 1 核 | 2+ 核 |
| 内存 | 256 MB | 1 GB+ |
| 磁盘 | 100 MB | 500 MB+ |
| 带宽 | 10 Mbps | 100 Mbps+ |
| OS | Linux/macOS/Windows | Linux (Ubuntu 20.04+) |

### 8.2 Docker 部署

#### 8.2.1 Dockerfile (服务端)

```dockerfile
FROM golang:1.21-alpine AS builder
WORKDIR /app
COPY . .
RUN go build -o server ./node/cmd

FROM alpine:latest
RUN apk add --no-cache ca-certificates
COPY --from=builder /app/server /usr/local/bin/
EXPOSE 443 9090
CMD ["server", "-listen", ":443", "-admin", ":9090"]
```

#### 8.2.2 docker-compose.yml

```yaml
version: '3.8'

services:
  aldux-server:
    build: .
    ports:
      - "443:443"
      - "9090:9090"
    volumes:
      - ./certs:/certs:ro
    environment:
      - ALDUX_LOG_LEVEL=info
    restart: unless-stopped

  aldux-client:
    image: aldux-client:latest
    ports:
      - "1080:1080"
      - "8080:8080"
    environment:
      - ALDUX_SERVER=aldux-server:443
      - ALDUX_LOG_LEVEL=info
    depends_on:
      - aldux-server
    restart: unless-stopped
```

### 8.3 systemd 服务 (Linux)

**systemd 服务文件**

```ini
[Unit]
Description=Aldux-Proxy Server
After=network.target

[Service]
Type=simple
ExecStart=/usr/local/bin/aldux-proxy-server -listen :443 -admin :9090 -cert /app/certs/server.crt -key /app/certs/server.key
Restart=on-failure
RestartSec=5s
LimitNOFILE=65536
WorkingDirectory=/app

[Install]
WantedBy=multi-user.target
```

**安装步骤（CentOS 7 / Ubuntu / Debian 通用）**

```bash
# 1. 上传并安装二进制文件
sudo cp aldux-proxy-server /usr/local/bin/
sudo chmod +x /usr/local/bin/aldux-proxy-server

# 2. 创建服务文件
sudo tee /etc/systemd/system/aldux-proxy.service << 'EOF'
[Unit]
Description=Aldux-Proxy Server
After=network.target

[Service]
Type=simple
ExecStart=/usr/local/bin/aldux-proxy-server -listen :443 -admin :9090 -cert /app/certs/server.crt -key /app/certs/server.key
Restart=on-failure
RestartSec=5s
LimitNOFILE=65536
WorkingDirectory=/app

[Install]
WantedBy=multi-user.target
EOF

# 3. 重新加载 systemd
sudo systemctl daemon-reload

# 4. 启用开机自启
sudo systemctl enable aldux-proxy

# 5. 启动服务
sudo systemctl start aldux-proxy

# 6. 查看状态
sudo systemctl status aldux-proxy

# 7. 查看日志
sudo journalctl -u aldux-proxy -f
```

**CentOS 7 防火墙配置**

```bash
# 开放端口
sudo firewall-cmd --permanent --add-port=443/tcp
sudo firewall-cmd --permanent --add-port=9090/tcp
sudo firewall-cmd --reload

# 验证端口已开放
sudo firewall-cmd --list-ports
```

### 8.4 证书配置

#### 8.4.1 自签名证书（测试/开发环境）

**Linux 系统**

```bash
# 方式一：使用项目自带脚本
chmod +x ./scripts/generate-cert.sh
./scripts/generate-cert.sh

# 方式二：手动生成 EC 证书（推荐）
mkdir -p certs
openssl req -x509 -nodes -newkey ec:<(openssl ecparam -name prime256v1) \
    -keyout certs/server.key \
    -out certs/server.crt \
    -days 365 \
    -subj "/C=CN/ST=Beijing/L=Beijing/O=AlduxProxy/OU=Security/CN=your-server.com"

# 方式三：手动生成 RSA 证书
mkdir -p certs
openssl req -x509 -newkey rsa:2048 -keyout certs/server.key -out certs/server.crt \
    -days 365 -nodes \
    -subj "/C=CN/ST=Beijing/L=Beijing/O=AlduxProxy/OU=Security/CN=your-server.com"

# 查看证书信息
openssl x509 -in certs/server.crt -text -noout

# 验证证书和私钥匹配
openssl rsa -noout -modulus -in certs/server.key | openssl md5
openssl x509 -noout -modulus -in certs/server.crt | openssl md5
```

**Windows 系统**

```powershell
# 使用项目自带脚本
.\scripts\generate-cert.ps1

# 或手动生成（需要 OpenSSL）
mkdir -Force certs
openssl req -x509 -newkey ec:<(openssl ecparam -name prime256v1) `
    -keyout certs/server.key `
    -out certs/server.crt `
    -days 365 `
    -subj "/C=CN/ST=Beijing/L=Beijing/O=AlduxProxy/OU=Security/CN=localhost"
```

**使用自签名证书启动服务**

```bash
# Linux
./aldux-proxy-server -listen :443 -cert certs/server.crt -key certs/server.key

# Windows
.\aldux-proxy-server.exe -listen :443 -cert certs/server.crt -key certs/server.key
```

---

#### 8.4.2 Let's Encrypt 证书（生产环境）

**方式一：使用 Certbot（推荐）**

```bash
# 1. 安装 Certbot

# Ubuntu/Debian
sudo apt update
sudo apt install -y certbot

# CentOS 7（需要启用 EPEL 仓库）
sudo yum install -y epel-release
sudo yum install -y certbot

# 2. 获取证书（需要域名解析到服务器）
sudo certbot certonly --standalone -d your-server.com -d www.your-server.com --email your-email@example.com

# 3. 证书位置
# /etc/letsencrypt/live/your-server.com/fullchain.pem
# /etc/letsencrypt/live/your-server.com/privkey.pem

# 4. 拷贝证书到项目目录
sudo cp /etc/letsencrypt/live/your-server.com/fullchain.pem certs/server.crt
sudo cp /etc/letsencrypt/live/your-server.com/privkey.pem certs/server.key
sudo chown $USER:$USER certs/*

# 5. 使用 Let's Encrypt 证书启动
./aldux-proxy-server -listen :443 -cert certs/server.crt -key certs/server.key

# 6. 自动续期
sudo certbot renew --dry-run  # 测试续期
```

**CentOS 7 注意事项**

```bash
# CentOS 7 使用 yum 而不是 apt
sudo yum install -y epel-release
sudo yum install -y certbot

# 防火墙需要开放 80 和 443 端口
sudo firewall-cmd --permanent --add-port=80/tcp
sudo firewall-cmd --permanent --add-port=443/tcp
sudo firewall-cmd --reload

# 关闭 SELinux（如果有问题）
sudo setenforce 0
# 或永久修改 /etc/selinux/config SELINUX=disabled
```

**方式二：使用 Caddy（反向代理 + 自动 HTTPS）**

```bash
# 1. 安装 Caddy
curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | sudo gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' | sudo tee /etc/apt/sources.list.d/caddy-stable.list
sudo apt update
sudo apt install caddy

# 2. 配置 Caddyfile
sudo tee /etc/caddy/Caddyfile << 'EOF'
your-server.com {
    reverse_proxy 127.0.0.1:8443
}
EOF

# 3. 启动服务
sudo systemctl enable --now caddy

# 4. 启动 Aldux-Proxy 在 8443 端口
./aldux-proxy-server -listen :8443
```

---

#### 8.4.3 证书安全建议

```bash
# 1. 限制证书文件权限
chmod 600 certs/server.key
chmod 644 certs/server.crt

# 2. 定期备份证书
tar -czf certs-backup-$(date +%Y%m%d).tar.gz certs/

# 3. 监控证书过期
openssl x509 -enddate -noout -in certs/server.crt
```

---

#### 8.4.4 客户端证书验证配置

**Linux 客户端**

```bash
# 如果使用自签名证书，需要将证书添加到系统信任存储
sudo cp certs/server.crt /usr/local/share/ca-certificates/aldux-proxy.crt
sudo update-ca-certificates

# 或者客户端启动时禁用证书验证（仅用于测试）
./aldux-proxy-client -server your-server.com:443 -insecure-skip-verify
```

**Windows 客户端**

```powershell
# 导入自签名证书到系统信任存储
certutil -addstore "Root" certs/server.crt

# 或者客户端启动时禁用证书验证（仅用于测试）
.\aldux-proxy-client.exe -server your-server.com:443 -insecure-skip-verify
```

### 8.5 负载均衡部署

```
                    ┌──────────────┐
                    │  Load Balancer│
                    │  (nginx/haproxy)│
                    └──────┬───────┘
                           │
         ┌─────────────────┼─────────────────┐
         │                 │                 │
         ▼                 ▼                 ▼
    ┌─────────┐       ┌─────────┐       ┌─────────┐
    │ Node 1  │       │ Node 2  │       │ Node 3  │
    │ :443    │       │ :443    │       │ :443    │
    └─────────┘       └─────────┘       └─────────┘

# nginx upstream 配置
upstream aldux_backend {
    least_conn;  # 最少连接优先
    server 10.0.0.1:443;
    server 10.0.0.2:443;
    server 10.0.0.3:443;
}

server {
    listen 443;
    proxy_pass aldux_backend;
    ssl_certificate /path/to/cert.pem;
    ssl_certificate_key /path/to/key.pem;
}
```

### 8.6 安全部署配置

#### 8.6.1 证书固定部署

**获取服务器证书指纹**

```bash
# 获取服务器证书 SHA256 指纹
openssl s_client -connect your-server.com:443 < /dev/null 2>/dev/null | \
    openssl x509 -noout -fingerprint -sha256 | \
    sed 's/SHA256 Fingerprint=//' | \
    tr -d ':'
```

**客户端配置证书固定**

```yaml
tls:
  pin_cert_fingerprint: "abc123def456..."
  allowed_fingerprints:
    - "abc123def456..."
    - "ghi789jkl012..."
```

#### 8.6.2 双因素认证部署

**启用 TOTP 认证**

```yaml
security:
  totp_required: true
```

**用户 TOTP 配置流程**

```bash
# 1. 管理员在管理面板创建用户时启用 TOTP
# 2. 生成 TOTP 密钥并显示二维码
# 3. 用户使用认证器 APP 扫描二维码
# 4. 用户输入验证码完成绑定
```

#### 8.6.3 密钥轮换配置

```yaml
crypto:
  key_rotation_interval_minutes: 30
```

**密钥轮换策略**

| 场景 | 推荐间隔 |
|------|----------|
| 高安全要求 | 15-30 分钟 |
| 中等安全要求 | 30-60 分钟 |
| 低安全要求 | 60-120 分钟 |

#### 8.6.4 流量混淆配置

```yaml
obfuscation:
  enable: true
  level: 3
  protocol_mimic: web
```

**混淆等级选择指南**

| 等级 | 适用场景 | 性能影响 |
|------|----------|----------|
| Level 1 | 测试环境 | 低 |
| Level 2 | 一般生产环境 | 中 |
| Level 3 | 高安全要求环境 | 高 |

**协议模式选择**

| 模式 | 适用场景 |
|------|----------|
| `web` | 浏览器访问、一般上网 |
| `video` | 视频流、大文件下载 |
| `chat` | 即时通讯、API 调用 |
| `game` | 在线游戏、实时数据 |

#### 8.6.5 安全加固建议

**服务端安全配置**

```bash
# 1. 限制进程权限
useradd -r -s /usr/sbin/nologin aldux-proxy
chown -R aldux-proxy:aldux-proxy /opt/aldux-proxy

# 2. 限制文件权限
chmod 700 /opt/aldux-proxy
chmod 600 /opt/aldux-proxy/config.yaml
chmod 600 /opt/aldux-proxy/certs/server.key

# 3. 启用防火墙
ufw allow 443/tcp
ufw allow 9090/tcp
ufw enable

# 4. 禁用 SSH 密码登录（可选）
sed -i 's/PasswordAuthentication yes/PasswordAuthentication no/' /etc/ssh/sshd_config
systemctl restart sshd
```

**客户端安全配置**

```yaml
# 生产环境推荐配置
server:
  username: your-username
  password: your-strong-password

tls:
  pin_cert_fingerprint: "your-cert-fingerprint"
  fingerprint: chrome_120

obfuscation:
  enable: true
  level: 3
  protocol_mimic: web

kill_switch:
  enable: true
```

---

## 9. 故障排查

### 9.1 常见问题

#### 9.1.1 连接被拒绝

```bash
# 检查端口监听
netstat -tlnp | grep 443

# 检查防火墙
sudo ufw status
sudo iptables -L -n
```

#### 9.1.2 TLS 证书错误

```bash
# 检查证书有效期
openssl x509 -in cert.pem -noout -dates

# 检查证书链
openssl verify -CAfile ca.pem cert.pem
```

#### 9.1.3 WebSocket 连接失败

```bash
# 检查 WebSocket 路径
curl -v \
  -H "Upgrade: websocket" \
  -H "Connection: Upgrade" \
  https://your-server.com/ws
```

### 9.2 日志调试

```bash
# 启用调试日志
./aldux-proxy-server.exe -log-level debug

# 查看实时日志
tail -f /var/log/aldux-proxy.log

# 使用 jq 格式化 JSON 日志
cat logs.json | jq '.'
```

### 9.3 性能调优

```bash
# 调整文件描述符限制
ulimit -n 65536

# 调整内核参数
sysctl -w net.core.somaxconn=65535
sysctl -w net.ipv4.tcp_max_syn_backlog=65535

# 启用 BBR 拥塞控制
sysctl -w net.core.default_qdisc=fq
sysctl -w net.ipv4.tcp_congestion_control=bbr
```

### 9.4 网络诊断

```bash
# 测试连通性
curl -v https://your-server.com

# 检查 MTU
ping -M do -s 1472 your-server.com

# 追踪路由
traceroute your-server.com
mtr your-server.com

# 检查 DNS 解析
nslookup your-server.com
dig your-server.com
```

---

## 附录

### A. 参考文献

- [SOCKS Protocol Version 5](https://www.rfc-editor.org/rfc/rfc1928)
- [The Transport Layer Security (TLS) Protocol Version 1.3](https://www.rfc-editor.org/rfc/rfc8446)
- [WebSocket Protocol](https://www.rfc-editor.org/rfc/rfc6455)
- [golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto)
- [smux](https://github.com/xtaci/smux)

### B. 许可证

MIT License

### C. 联系方式

- Gitee Issues: https://gitee.com/caojp/aldux-proxy/issues
- Email: support@example.com
