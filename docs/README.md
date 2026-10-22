# Aldux-Proxy 技术文档

**版本**: 1.0.1
**更新日期**: 2026-10-22（含 10-18 P0-P2 批次、连接检测改造与 10-19 web-admin 补齐、10-22 HarmonyOS 客户端）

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
   - 5.16 [Web 管理面板 (web-admin)](#516-web-管理面板-web-admin)
   - 5.17 [移动端 (mobile/)](#517-移动端-mobile)
   - 5.18 [HarmonyOS 客户端 (client-harmony/)](#518-harmonyos-客户端-client-harmony)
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
| **Web 管理面板** | React + TypeScript 现代化管理界面（独立前端项目 web-admin/）|
| **IP ACL** | 白名单/黑名单访问控制 |
| **流量配额** | 用户流量限制和计费支持（Manager 权威判定 + node 本地执行）|
| **负载均衡** | 多节点轮询/加权分配 |
| **ACME 证书** | Let's Encrypt 自动证书申请 |
| **连接检测/自动重连** | 桌面端 5s 巡检 + 网络诊断分类 + 自动重连（2026-10-18）|
| **证书钉扎** | CLI 客户端服务器证书指纹校验（certpin，2026-10-18 接入）|
| **多平台客户端** | Windows/macOS/Linux 桌面 + Android（mobile/）+ HarmonyOS NEXT（client-harmony/）|

### 1.3 技术栈

- **语言**: Go 1.21+
- **加密**: golang.org/x/crypto (AES-256-GCM, ChaCha20-Poly1305, Ed25519, X25519)
- **WebSocket**: github.com/gorilla/websocket
- **多路复用**: github.com/xtaci/smux
- **HTTP/2**: golang.org/x/net (HTTP/2, h2c)
- **桌面**: Electron 28 + React 18（desktop/）；**管理面板**: React 18 + Vite + Tailwind（web-admin/）
- **鸿蒙**: ArkTS + HarmonyOS NEXT API 12（client-harmony/）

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
├── client-harmony/             # HarmonyOS NEXT 客户端（ArkTS，API 12+）
├── pkg/                        # 公共库
│   ├── auth/                   # JWT + bcrypt + TOTP 认证
│   ├── config/                 # 配置加载
│   ├── crypto/                 # 加密工具（AES-GCM / ChaCha20 / KDF）
│   ├── kex/                    # 密钥交换（X25519 / Ed25519）
│   ├── logger/                 # 日志
│   ├── mux/                    # smux 多路复用封装
│   ├── proto/                  # gRPC 协议定义（node.proto）
│   ├── proxy/                  # SOCKS5 / HTTP 代理协议 + 服务选择器 + autoupdate
│   ├── security/               # 证书固定（certpin，已接入 client CLI）
│   ├── tunnel/                 # WebSocket 加密隧道 + 混淆（utls/keyrotation 已标记废弃）
│   └── utils/                  # 通用工具（限流 / 邮件 / 滑块验证码 / 熔断器）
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
go build -o dist/client.exe ./client/cmd/cli

# 验证编译结果
ls dist/client.exe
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
go build -o dist/node ./node/cmd

# 恢复 Windows 编译环境
$env:GOOS = "windows"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"

# 验证编译结果
ls dist/node
```

##### 一次性编译双平台

```powershell
# 进入项目目录
cd d:\project\GoLandProjects\src\aldux-proxy

# 编译 Windows 客户端
go build -o dist/client.exe ./client/cmd/cli

# 编译 Linux 服务端
$env:GOOS = "linux"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"
go build -o dist/node ./node/cmd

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
go build -o dist/node ./node/cmd

# 编译 Linux 客户端（可选）
go build -o dist/client ./client/cmd/cli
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
go build -o dist/client.exe ./client/cmd/cli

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
┌──────────────────────────────────────────────────────────────────┐
│  客户端（Windows / macOS / Linux）                               │
│                                                                  │
│   client                                                         │
│   • 本地监听: SOCKS5 (:1080) / HTTP (:8080)                      │
│                                                                  │
│      │ ① 认证 + 拉取节点列表              ② 代理流量              │
│      │   HTTPS /api/v1/*                    WebSocket + TLS      │
│      ▼                                      ▼                   │
│  ┌────────────────────────┐          ┌────────────────────────┐  │
│  │ manager                │  gRPC    │ node                   │  │
│  │ • HTTP API  :8090      │◄────────►│ • 代理服务  :8443      │  │
│  │ • gRPC      :50051     │  :50051  │                        │  │
│  └────────────────────────┘          └────────────────────────┘  │
│                      Linux 服务器                                │
└──────────────────────────────────────────────────────────────────┘

客户端先连 manager 的 HTTP API 完成认证并拿到节点列表，再连接具体 node 转发流量；
manager 与 node 之间走 gRPC（默认 :50051）。
```

### 3.3 启动服务端（Linux）

#### 步骤 1：上传服务端程序到 Linux 服务器

```powershell
# 在 Windows 上使用 PowerShell 上传（需要安装 OpenSSH）
scp dist/manager dist/node user@your-server.com:/opt/aldux-proxy/

# 或者使用 FTP/SFTP 工具上传
```

#### 步骤 2：在 Linux 服务器上启动

```bash
# 登录服务器
ssh user@your-server.com

# 进入程序目录
cd /opt/aldux-proxy

# 赋予执行权限
chmod +x manager node

# 方式一：直接启动（前台运行，用于测试）
./node --config configs/node.yaml --listen :443 --ws-path /ws

# 方式二：后台运行
nohup ./node --config configs/node.yaml > /var/log/aldux-proxy.log 2>&1 &

# 方式三：先起 manager 再起 node（生产环境请用第 8.3 节的 systemd）
./manager --config configs/manager.yaml &

./node --config configs/node.yaml \
  --listen :443 \
  --ws-path /ws \
  --location CN \
  --manager 127.0.0.1:50051

# 说明：node 没有 -cert / -key / -admin / -log-level 参数。
#       对外 TLS 证书读工作目录下的 certs/server.crt + certs/server.key；
#       日志级别在 logging.level 配置；
#       管理面板就是 manager 的 HTTP 端口（默认 8090）。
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

# 基本启动（填 manager 的 HTTP API 基地址，客户端会自行拼接 /api/v1/* ）
.\client.exe -manager https://your-server.com

# 指定本地代理端口
.\client.exe `
  -manager https://your-server.com `
  -socks :1080 `
  -http :8080

# 带认证的完整参数
.\client.exe `
  -manager https://your-server.com `
  -socks :1080 `
  -http :8080 `
  -username aldux `
  -password your-password

# 说明：客户端没有 -server / -ws-path / -log-level 参数。
#       连哪个节点由 manager 下发，也可用 -node <节点ID> 指定；
#       日志级别走配置文件（见第 4.2 节）。
```

#### 方式二：使用配置文件启动

```powershell
# 创建 client.yaml 配置文件
@'
manager:
  address: "https://your-server.com"
  username: "aldux"
  password: "your-password"

proxy:
  socks_address: "127.0.0.1:1080"
  http_address: "127.0.0.1:8080"

tls:
  skip_verify: false
  ca_cert_file: ""

connection:
  selected_node_id: ""
'@ | Out-File -FilePath client.yaml -Encoding utf8

# 使用配置文件启动
.\client.exe -config client.yaml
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
http://your-server.com:8090

# 默认账号
用户名：admin
密码：<默认密码>
```

---

## 4. 配置指南

> 架构提示：服务端现在是 **两个进程** —— `manager`（管理面 + API + gRPC）
> 和 `node`（代理节点），不再是早期的单个 `aldux-proxy-server`。
> 命令行参数只是配置文件的补充覆盖，生产环境推荐「配置文件 + 环境变量」。

配置优先级（高 → 低）：**环境变量 > 命令行参数 > 配置文件**。

### 4.1 服务端配置

#### 4.1.1 manager（管理面）命令行参数

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `--config` | - | 配置文件路径（推荐方式） |

manager 只接受这一个参数，其余全部走配置文件或环境变量。

#### 4.1.2 manager 环境变量

| 变量名 | 对应配置项 | 说明 |
|--------|-----------|------|
| `MANAGER_HTTP_ADDR` | `server.http_addr` | HTTP API / 管理面板监听地址（默认 `:8090`） |
| `MANAGER_GRPC_ADDR` | `server.grpc_addr` | 面向 node 的 gRPC 监听地址（默认 `:50051`） |
| `DB_DSN` | `database.dsn` | MySQL 连接串 |
| `REDIS_HOST` | `redis.host` | Redis 主机 |
| `REDIS_PORT` | `redis.port` | Redis 端口 |
| `REDIS_PASSWORD` | `redis.password` | Redis 密码 |
| `REDIS_DB` | `redis.db` | Redis 库号 |
| `JWT_SECRET` | `jwt.secret` | JWT 密钥，**至少 32 位**；不足时 manager 直接启动失败 |
| `JWT_EXPIRE_HOURS` | `jwt.expire_hours` | token 有效期（小时） |
| `GRPC_CERT_FILE` | `grpc.cert_file` | gRPC 服务端证书 |
| `GRPC_KEY_FILE` | `grpc.key_file` | gRPC 服务端私钥 |
| `GRPC_CA_FILE` | `grpc.ca_file` | gRPC CA 证书 |

三个 `GRPC_*` 全部留空时 gRPC 走**明文**，仅适用于 manager 与 node 同机且不对外暴露
50051 端口的场景；跨机部署请配置 mTLS 证书。

#### 4.1.3 manager.yaml（见 `configs/manager.example.yaml`）

```yaml
server:
  http_addr: ":8090"
  grpc_addr: ":50051"

database:
  dsn: "aldux:<DB_PASSWORD>@tcp(<DB_HOST>:3306)/aldux_proxy?charset=utf8mb4&parseTime=True&loc=Local"

redis:
  host: "<DB_HOST>"
  port: 6379
  password: "<REDIS_PASSWORD>"
  db: 0

jwt:
  secret: "change-this-secret-in-production-please"
  expire_hours: 24

grpc:
  cert_file: "/etc/aldux-proxy/grpc/server.crt"
  key_file: "/etc/aldux-proxy/grpc/server.key"
  ca_file: "/etc/aldux-proxy/grpc/ca.crt"

security:
  login_attempts:
    max_attempts: 5
    lockout_minutes: 15
  token_blacklist_cleanup_minutes: 60

logging:
  level: "info"
  format: "json"
```

#### 4.1.4 node（代理节点）命令行参数

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `--config` | - | 配置文件路径（推荐方式） |
| `--node-id` | `node-001` | 节点 ID（需与 manager 中登记的一致） |
| `--node-name` | `Default Node` | 节点名称 |
| `--manager` | `localhost:50051` | manager 的 gRPC 地址 |
| `--listen` | `:8443` | 节点监听地址 |
| `--public` | - | 对外地址，客户端实际连接用的域名或 IP |
| `--ws-path` | `/ws` | WebSocket 路径 |
| `--location` | `Unknown` | 节点地区标识 |
| `--max-connections` | `1000` | 最大连接数 |
| `--max-bandwidth` | `1000000000` | 最大带宽 (bps) |

#### 4.1.5 node 环境变量

| 变量名 | 对应配置项 | 说明 |
|--------|-----------|------|
| `NODE_ID` | `node.id` | 节点 ID |
| `NODE_NAME` | `node.name` | 节点名称 |
| `MANAGER_ADDRESS` | `node.manager_address` | manager gRPC 地址 |
| `NODE_SECRET` | `node.secret` | 节点密钥 |
| `LISTEN_ADDRESS` | `node.listen_address` | 监听地址 |
| `PUBLIC_ADDRESS` | `node.public_address` | 对外地址 |
| `WEBSOCKET_PATH` | `node.websocket_path` | WebSocket 路径 |
| `LOCATION` | `node.location` | 地区 |
| `MAX_CONNECTIONS` | `node.max_connections` | 最大连接数 |
| `MAX_BANDWIDTH` | `node.max_bandwidth` | 最大带宽 |
| `GRPC_CERT_FILE` / `GRPC_KEY_FILE` / `GRPC_CA_FILE` | `grpc.*` | 客户端侧 mTLS 证书 |
| `GRPC_SKIP_VERIFY` | `grpc.skip_verify` | 跳过 gRPC 证书校验（仅测试） |

#### 4.1.6 node.yaml（见 `configs/node.example.yaml`）

```yaml
node:
  id: "node-001"
  name: "Default Node"
  manager_address: "localhost:50051"
  secret: ""
  listen_address: ":8443"
  websocket_path: "/ws"
  location: "CN"
  max_connections: 1000
  max_bandwidth: 1000000000
  allowed_origins:
    - "https://yourdomain.com"

grpc:
  cert_file: "/path/to/client.crt"
  key_file: "/path/to/client.key"
  ca_file: "/path/to/ca.crt"
  skip_verify: false

# 注意：下面这段 tls.* 目前是**死配置** —— node 并不读取它。
# 对外服务（8443 / WebSocket）的证书路径由代码硬编码（resolveCertPaths）：
#   优先 ../../certs/server.crt，否则回退到工作目录下的 certs/server.crt + certs/server.key。
# 证书缺失时 node 会降级为 HTTP（日志出现 "Failed to load TLS certificate, using HTTP"）。
tls:
  cert_file: ""
  key_file: ""

logging:
  level: "info"
  file: "/var/log/aldux-proxy/node.log"
```

### 4.2 客户端配置

#### 4.2.1 客户端命令行参数

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `--config` | - | 配置文件路径 |
| `--manager` | `http://localhost:8080` | manager 的 **HTTP API** 地址 |
| `--socks` | `:1080` | 本地 SOCKS5 监听地址 |
| `--http` | `:8080` | 本地 HTTP 代理监听地址 |
| `--username` | - | 认证用户名 |
| `--password` | - | 认证密码 |
| `--token` | - | JWT token（优先，跳过密码登录） |
| `--node` | - | 指定连接的节点 ID |
| `--tls-skip-verify` | `false` | 跳过 TLS 证书校验（不安全，仅测试） |
| `--ca-cert` | - | 自定义 CA 证书路径 |

注意：客户端先连 **manager 的 HTTP API** 完成认证并获取节点列表，再连接具体的 node，
因此 `--manager` 是 HTTP 地址，不是代理节点地址。

#### 4.2.2 客户端环境变量

| 变量名 | 说明 |
|--------|------|
| `MANAGER_ADDRESS` | manager HTTP API 地址 |
| `USERNAME` / `PASSWORD` | 认证凭据 |
| `SOCKS_ADDRESS` / `HTTP_ADDRESS` | 本地监听地址 |
| `TLS_SKIP_VERIFY` | 是否跳过 TLS 校验 |
| `CA_CERT_FILE` | 自定义 CA 证书 |
| `SELECTED_NODE_ID` | 指定节点 |
| `ALDUX_PROXY_TOKEN` | JWT token（桌面后端用此方式传递，避免命令行暴露） |

#### 4.2.3 client.yaml（见 `configs/client.example.yaml`）

```yaml
manager:
  address: "https://www.aldus.cn:8443"
  username: ""
  password: ""

proxy:
  socks_address: "127.0.0.1:1080"
  http_address: "127.0.0.1:8080"

tls:
  skip_verify: false
  ca_cert_file: ""

connection:
  selected_node_id: ""
```

### 4.3 密钥与配置文件的存放建议

**不要把真实密钥写进版本库文件。** 仓库里的 `configs/*.yaml` 与 `docker-compose.yml`
都只是模板，含 `<DB_PASSWORD>`、`<REDIS_PASSWORD>` 这类占位符。

| 部署方式 | 真实值放哪里 | 说明 |
|----------|-------------|------|
| Docker Compose | `docker-compose.override.yml` 或 `.env` | 两者都已 gitignore，详见 README「密钥配置」 |
| systemd 二进制部署 | `/opt/aldux-proxy/configs/*.yaml` | `deploy/install.sh` 从 `*.example.yaml` 生成，**已存在则不覆盖** |
| 临时调试 | 环境变量 | 见 4.1.2 / 4.1.5 / 4.2.2 的表 |

生成随机 JWT 密钥：

```bash
openssl rand -base64 48
```

修改配置后重启服务：

```bash
# systemd
sudo systemctl restart aldux-manager aldux-node

# Docker Compose
docker-compose up -d
```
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
curl http://your-server.com:8090/api/health

# 响应示例
{"status":"healthy","timestamp":"2024-01-01T12:00:00Z"}
```

#### 5.10.2 连接统计端点

```bash
# 访问连接统计
# 仪表盘统计需要登录后的 Bearer token
curl -H "Authorization: Bearer <token>" \
     http://your-server.com:8090/api/v1/dashboard/stats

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

> 📌 **状态（2026-10-18 已接入）：** 证书钉扎已接入 **client CLI**（`client/internal/connection` 的 TLS 校验）。
> 配置方式见下方示例：在客户端配置文件 `tls` 段设置 `require_pin: true` 与 `pin_cert_fingerprints` 指纹列表；
> 也可用环境变量 `REQUIRE_PIN` / `PIN_CERT_FINGERPRINTS`（逗号分隔）覆盖。
> 注意：`require_pin: true` 但未配置指纹时，客户端拒绝启动（防止静默失效）。
> 移动端（mobile_core）暂未启用钉扎（预留）；utls.go 中的 `SetCertPinFingerprints` 为 uTLS 路径，随 utls 一并标记废弃。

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

> 🗑️ **状态（2026-10-18 产品决策）：已标记废弃。**
> `pkg/tunnel/keyrotation.go` 仍存在但零生产引用；现有加密隧道使用 X25519 ECDHE 每次会话独立密钥（已具备前向保密），
> 轮换需改两端协议、收益有限，故废弃。文件保留可逆，未来需要时可恢复。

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

> 📌 **补充说明（2026-10-18）：** 管理面板为**独立前端项目** `web-admin/`（React 18 + Vite + react-router 7 + recharts + zustand，13 个页面），
> 不再内嵌于 manager 的 `internal/admin/static`。部署时将 `web-admin/dist` 静态产物交由 manager 托管，或单独部署后对接 Manager HTTP API。
> 📌 **补充说明（2026-10-19）：** 面板已完成多轮补齐并部署线上——
> 登录滑块改为**弹窗模式**（交互与桌面客户端一致）；用户角色体系（admin 可登录管理端，普通用户仅客户端）；管理员重置密码；
> 仪表盘流量趋势/最近登录为**真实数据**；审计/错误日志支持关键字**后端检索**；dark/light **主题切换**；流量单位与节点在线状态 BUG 修复。

访问地址: `http://127.0.0.1:8090`（即 manager 的 HTTP 端口）

默认管理员账号: `admin` / `<默认密码>`

#### 5.16.1 功能特性

- 实时统计仪表盘（近 7 天流量趋势 + 最近登录，真实数据）
- 用户管理 (CRUD + 角色 admin/普通用户 + 管理员重置密码)
- 在线用户监控
- 连接日志 (目标地址 HMAC 脱敏)
- 踢出用户功能
- 审计/错误日志关键字检索（后端 LIKE）
- dark/light 主题切换（跟随系统 + 手动 + localStorage 持久化）

#### 5.16.2 安全特性

**防暴力破解机制**

| 特性 | 配置值 |
|------|--------|
| 最大登录尝试次数 | 5 次 |
| 锁定持续时间 | 15 分钟 |
| 失败计数窗口 | 10 分钟 |

**滑动验证 (Slider Verification)**

服务器端 Token 验证机制（**10-19 已加固**）：
1. 用户访问登录页面时，服务端生成一次性 VerifyToken
2. Token 为 `captchaID.HMAC-SHA256(captchaID)`（进程级随机密钥签名，伪造拒绝）
3. 用户完成滑动验证后，Token 被标记为已使用
4. 登录时校验签名 + 已验滑块 + 未过期 → **一次性消费**（不可复用）
5. 登录按来源校验角色：web 仅 admin，desktop 放行所有启用用户

### 5.17 移动端 (mobile/)

> 📌 **补录（2026-10-18）：** 本节为盘点补录，此前文档未记录该组件。

| 组件 | 说明 |
|------|------|
| `mobile/flutter_app` | Flutter 前端：登录、主页、节点、统计、设置 5 屏 + VPN 状态组件 |
| `mobile/mobile_core` | Go 核心：core.go / vpn.go / types.go，复用 `pkg/mux`、`pkg/proxy/relay` |
| 原生能力 | Android VPN Service（`AlduxVpnService.kt`、`VpnManager.kt`）|
| 构建 | `mobile/build-android.ps1`（编译 Go core + 打包 APK）|

状态：已具雏形（android 目录有构建痕迹）；iOS 未开发。

### 5.18 HarmonyOS 客户端 (client-harmony/)

> 📌 **新增（2026-10-22）：** 纯血 HarmonyOS NEXT（API 12+ / HarmonyOS 5.0）客户端，独立工程，不依赖 desktop 任何代码。

| 项 | 说明 |
|----|------|
| 工程 | `client-harmony/`（entry 模块 + build-profile + oh-package，DevEco Studio 5.0.12+ 可直接打开）|
| 页面 | Login / Dashboard / Nodes / Logs / Settings 5 屏 + dark/light 双配色（AppStore 全局状态）|
| 协议 | `wss`（WebSocket+TLS，8443 `/ws?token=xxx`）骨架已通；`kcp` / `tls-mix` 接口预留；自动降级 wss → kcp → tls-mix |
| 原生能力 | 权限已声明（网络/VPN/后台/通知）；VpnService 接管全局流量 → socks 待实现 |
| 联调清单 | SSE 与 manager 对齐、Tunnel 真机联调、滑块验证图、TOTP 动态显示（见 `client-harmony/README.md`）|

状态：骨架已通（DevEco 可编译、单测骨架存在），端到端真机联调待做。

---

## 6. API 参考

### 6.1 管理面板 API

> 完整接口参考见 [API.md](API.md)（2026-10-22 已按 `manager/internal/api/routes.go` 全面修订）。以下为常用接口速览，**统一前缀 `/api/v1`**，除健康检查/验证码/登录外均需 `Authorization: Bearer <JWT>`，响应统一包装为 `{ success, message, data }`。

#### 认证接口

```
POST /api/v1/auth/login
Request:  {"username": "admin", "password": "<默认密码>", "captcha_token": "<滑块 token>", "client": "web|desktop"}
Response: {"success": true, "data": {"token": "...", "expires_at": ..., "user_info": {...}, "nodes": [...]}}

POST /api/v1/auth/logout
POST /api/v1/auth/refresh

GET  /api/v1/captcha/slider          # 获取滑块验证码
POST /api/v1/captcha/slider/verify   # 验证滑块 → 返回一次性 captcha_token
```

#### 用户管理

```
GET    /api/v1/users                  # 用户列表（分页）
POST   /api/v1/users/                 # 创建（username/password/role/traffic_total/expire_days）
GET    /api/v1/users/{id}             # 详情
PUT    /api/v1/users/{id}             # 更新（enabled/traffic_total/expire_days/role/password 重置）
DELETE /api/v1/users/{id}             # 删除

GET  /api/v1/user/profile             # 个人资料（traffic 统一字节）
POST /api/v1/user/password            # 修改密码（old_password/new_password）
POST /api/v1/user/kick                # 踢出用户（username/reason）
```

#### 节点管理

```
GET    /api/v1/nodes                  # 节点列表
GET    /api/v1/nodes/online           # 在线节点
GET    /api/v1/nodes/{node_id}        # 节点详情
DELETE /api/v1/nodes/{node_id}        # 删除节点
GET    /api/v1/user/nodes             # 用户可用节点
```

#### 日志 / 审计

```
GET /api/v1/logs/errors?level=&username=&node_id=&keyword=   # 错误日志（后端关键字检索）
GET /api/v1/logs/recent?limit=20                             # 最近错误
GET /api/v1/logs/audit?username=&action=&resource=&keyword=&start_time=&end_time=  # 审计日志
```

#### 管理端点（需 `PermSystemConfig`）

```
GET/POST/PUT /api/v1/admin/rate-limit/config    # 限流配置
GET          /api/v1/admin/rate-limit/status    # 限流状态
POST         /api/v1/admin/rate-limit/reset     # 重置限流
GET/POST/PUT /api/v1/admin/security/config      # 安全配置
POST         /api/v1/admin/config/reload        # 配置热加载
```

#### 会话 / TOTP / 偏好 / 仪表盘

```
GET/POST /api/v1/user/sessions            # 我的会话 / 撤销（session_id）
POST     /api/v1/user/sessions/revoke-all # 撤销全部
GET      /api/v1/admin/sessions           # 全部会话（管理员）
GET/POST /api/v1/user/totp/status|generate|verify|disable   # TOTP 双因素
GET/PUT/POST /api/v1/user/preferences     # 用户偏好
GET      /api/v1/dashboard/stats          # 仪表盘统计（管理员系统级/普通用户个人级）
GET      /api/v1/user/menus | /api/v1/user/notifications    # 菜单 / 通知
```

#### 健康检查与指标

```
GET /api/health     # 裸 JSON：{"status":"healthy","timestamp":...,"service":"aldux-proxy-manager"}
GET /metrics        # Prometheus 指标（装配后可用）
```

### 6.2 API 认证

除健康检查、滑块验证码、登录外，所有 API 需要在 Header 中携带 JWT Token：

```
Authorization: Bearer eyJhbGciOiJIUzI1NiIs...
```

- JWT 支持 HS256（默认）与 RS256（配置 `jwt.rsa_private_key_file` 后自动切换，存量 Token 需重新登录）；
- 管理端登录按角色校验：web 来源仅 admin，desktop 来源放行所有启用用户；
- 列表接口支持 `page` / `page_size` 分页。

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
# docker/Dockerfile.node（仓库已提供）
FROM golang:1.25-alpine AS builder
WORKDIR /app
RUN apk add --no-cache git ca-certificates tzdata
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o /tmp/node ./node/cmd

FROM alpine:latest
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /tmp/node /usr/local/bin/
COPY configs/node.example.yaml /app/configs/node.yaml
RUN mkdir -p /app/logs /app/certs
EXPOSE 8443
CMD ["node", "--config", "/app/configs/node.yaml"]
```

`docker/Dockerfile.manager` 结构相同，额外会构建 `web-admin` 前端并产出 `initdb`，
对外端口是 `8090`（HTTP API / 管理面板）与 `50051`（gRPC）。

#### 8.2.2 docker-compose.yml

仓库根的 `docker-compose.yml` 已经是完整可用的版本，这里只摘录要点：

```yaml
services:
  manager:
    build:
      context: .
      dockerfile: docker/Dockerfile.manager
    container_name: aldux-manager
    environment:
      # 真实密钥通过 docker-compose.override.yml 或 .env 提供，不要写在这里
      - DB_DSN=aldux:${DB_PASSWORD:-CHANGE_ME}@tcp(host.docker.internal:3306)/aldux_proxy?charset=utf8mb4&parseTime=True&loc=Local
      - REDIS_PASSWORD=${REDIS_PASSWORD:-CHANGE_ME}
      - JWT_SECRET=${JWT_SECRET:-CHANGE_ME}
    ports:
      - "8090:8090"      # HTTP API / 管理面板
      - "50051:50051"    # gRPC，供 node 连接
    healthcheck:
      test: ["CMD", "curl", "-f", "http://localhost:8090/api/health"]

  node:
    build:
      context: .
      dockerfile: docker/Dockerfile.node
    container_name: aldux-node
    depends_on:
      manager:
        condition: service_healthy
    environment:
      - NODE_ID=${NODE_ID:-node-001}
      - MANAGER_ADDRESS=${MANAGER_ADDRESS:-manager:50051}
      - PUBLIC_ADDRESS=${PUBLIC_ADDRESS:-www.aldus.cn}
    ports:
      - "8443:8443"      # 客户端实际连接的代理端口
    extra_hosts:
      - "host.docker.internal:host-gateway"
```

注意：`ALDUX_SERVER`、`ALDUX_LOG_LEVEL` 这类环境变量**并不存在**，
请改用第 4 章列出的 `NODE_*` / `MANAGER_*` / `DB_DSN` / `JWT_SECRET` 等变量。

### 8.3 systemd 服务 (Linux)

**systemd 服务文件**

仓库已提供两个 unit，直接使用即可：

| 仓库文件 | 安装为 |
|----------|--------|
| `deploy/aldux-manager.service` | `/etc/systemd/system/aldux-manager.service` |
| `deploy/aldux-node.service` | `/etc/systemd/system/aldux-node.service` |

```ini
# deploy/aldux-manager.service
[Unit]
Description=Aldux Proxy Manager
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=root
Group=root
WorkingDirectory=/opt/aldux-proxy
ExecStart=/opt/aldux-proxy/bin/manager --config /opt/aldux-proxy/configs/manager.yaml
Restart=always
RestartSec=5
LimitNOFILE=65536
StandardOutput=append:/opt/aldux-proxy/logs/manager.log
StandardError=append:/opt/aldux-proxy/logs/manager-error.log

[Install]
WantedBy=multi-user.target
```

`aldux-node.service` 结构相同，只是 `ExecStart` 指向 `bin/node` 与 `configs/node.yaml`，
且 `After` 里额外带上 `aldux-manager.service` 以保证启动顺序。

**安装步骤（推荐：用脚本）**

```bash
# 1. 先在仓库根构建 Linux 产物
./scripts/build.sh linux          # 产出 dist/manager dist/node dist/initdb

# 2. 一键安装：放二进制、生成配置、装 unit 并启动
sudo ./deploy/install.sh

# 只想安装、先不启动
sudo ./deploy/install.sh --no-start
```

`install.sh` 会把 `configs/*.example.yaml` 复制成正式配置（**已存在则绝不覆盖**），
并列出仍需填写的占位符。MySQL / Redis / JWT 的真实值请填在
`/opt/aldux-proxy/configs/*.yaml` 里，不要写回仓库。

**手工安装（CentOS 7 / Ubuntu / Debian 通用）**

```bash
# 1. 安装二进制
sudo install -m 0755 dist/manager dist/node dist/initdb /opt/aldux-proxy/bin/

# 2. 安装 unit
sudo cp deploy/aldux-manager.service deploy/aldux-node.service /etc/systemd/system/

# 3. 重新加载 systemd
sudo systemctl daemon-reload

# 4. 启用开机自启
sudo systemctl enable aldux-manager aldux-node

# 5. 启动（先 manager，后 node）
sudo systemctl start aldux-manager
sudo systemctl start aldux-node

# 6. 查看状态
sudo systemctl status aldux-manager aldux-node

# 7. 查看日志
sudo journalctl -u aldux-manager -f
sudo journalctl -u aldux-node -f

# 8. 健康检查
curl -fsS http://127.0.0.1:8090/api/health
```

**CentOS 7 防火墙配置**

```bash
# 开放端口
sudo firewall-cmd --permanent --add-port=8090/tcp   # manager HTTP API
sudo firewall-cmd --permanent --add-port=8443/tcp   # node 对外服务
sudo firewall-cmd --permanent --add-port=50051/tcp  # manager gRPC（仅 node 跨机时才需对外开放）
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
./node --config configs/node.yaml    # 对外 TLS 证书读工作目录下的 certs/server.crt + certs/server.key

# Windows
.\node.exe --config configs\node.yaml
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
./node --config configs/node.yaml    # 对外 TLS 证书读工作目录下的 certs/server.crt + certs/server.key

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
./node --config configs/node.yaml    # listen_address 在 node.yaml 里配成 :8443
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
./client -manager https://your-server.com -tls-skip-verify
```

**Windows 客户端**

```powershell
# 导入自签名证书到系统信任存储
certutil -addstore "Root" certs/server.crt

# 或者客户端启动时禁用证书验证（仅用于测试）
.\client.exe -manager https://your-server.com -tls-skip-verify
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
ufw allow 8090/tcp   # manager HTTP API / 管理面板
ufw allow 8443/tcp   # node 代理服务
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
# logging.level 在配置文件里设为 debug，然后重启服务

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
