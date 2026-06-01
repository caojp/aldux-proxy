# Aldux Proxy

一款高性能、安全可靠的分布式代理服务器解决方案，支持 SOCKS5 和 HTTP 代理协议，集成了 TLS 加密传输、WebSocket 伪装、多路复用等先进技术。

## 目录

- [项目介绍](#项目介绍)
- [技术栈](#技术栈)
- [系统架构](#系统架构)
- [快速开始](#快速开始)
- [部署指南](#部署指南)
  - [二进制部署](#二进制部署)
  - [Docker 部署](#docker-部署)
  - [systemd 部署](#systemd-部署)
- [配置说明](#配置说明)
- [客户端使用](#客户端使用)
  - [CLI 客户端](#cli-客户端)
  - [桌面客户端](#桌面客户端)
- [Web 管理面板](#web-管理面板)
- [API 文档](#api-文档)
- [常见问题](#常见问题)

---

## 项目介绍

Aldux Proxy 是一个企业级的代理服务器解决方案，采用分布式架构设计，包含管理节点（Manager）、代理节点（Node）和客户端（Client）三个核心组件。

### 主要特性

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
| **双因素认证** | TOTP 基于时间的一次性密码 |
| **Web 管理面板** | React + TypeScript 现代化管理界面 |
| **IP ACL** | 白名单/黑名单访问控制 |
| **流量配额** | 用户流量限制和计费支持 |
| **负载均衡** | 多节点轮询/加权分配 |
| **多平台** | Windows/macOS/Linux 桌面客户端 |

### 应用场景

- 企业内网访问控制
- 跨境网络加速
- 数据采集与爬虫
- 安全审计与监控
- 多节点负载均衡

---

## 技术栈

### 后端技术栈

| 技术 | 版本 | 用途 |
|------|------|------|
| **Go** | 1.25.0 | 主要开发语言 |
| **GORM** | 1.31.1 | ORM 框架 |
| **SQLite/MySQL** | - | 数据存储 |
| **gRPC** | 1.65.0 | 节点间通信 |
| **WebSocket** | 1.5.1 | 客户端通信 |
| **JWT** | 4.5.2 | 用户认证 |
| **Prometheus** | 1.23.2 | 指标监控 |
| **smux** | 1.5.57 | 多路复用 |
| **uTLS** | 1.8.2 | TLS 指纹模拟 |

### 前端技术栈

| 技术 | 版本 | 用途 |
|------|------|------|
| **React** | 18.2.0 | UI 框架 |
| **TypeScript** | 5.3.3 | 类型安全 |
| **Vite** | 5.0.8 | 构建工具 |
| **Tailwind CSS** | 3.3.6 | 样式框架 |
| **Zustand** | 4.4.7 | 状态管理 |
| **React Router** | 6.20.0 | 路由管理 |
| **Lucide React** | 0.294.0 | 图标库 |

### 桌面客户端

| 技术 | 版本 | 用途 |
|------|------|------|
| **Electron** | 28.0.0 | 跨平台桌面应用 |
| **Electron Builder** | 24.9.1 | 打包工具 |

### 加密算法

- **密钥交换**: X25519 ECDHE
- **对称加密**: AES-256-GCM, ChaCha20-Poly1305
- **哈希算法**: SHA-256, SHA-512
- **密码哈希**: bcrypt
- **签名算法**: Ed25519

---

## 系统架构

### 整体架构

```
┌─────────────────────────────────────────────────────────────────┐
│                        客户端 (Client)                           │
├─────────────────────────────────────────────────────────────────┤
│  ┌─────────────┐  ┌─────────────┐  ┌────────────────────────┐ │
│  │ SOCKS5 Proxy│  │ HTTP Proxy  │  │   Desktop Client UI    │ │
│  └──────┬──────┘  └──────┬──────┘  └───────────┬────────────┘ │
│         │                │                        │              │
│         └────────────────┼────────────────────────┘              │
│                          │                                       │
│                  ┌───────▼───────┐                               │
│                  │  Encrypted    │  TLS 1.3 + WebSocket         │
│                  │    Tunnel     │  + Multiplexing               │
│                  └───────┬───────┘                               │
└──────────────────────────┼───────────────────────────────────────┘
                           │  Internet
┌──────────────────────────┼───────────────────────────────────────┐
│                      代理节点 (Node)                             │
├──────────────────────────┼───────────────────────────────────────┤
│                  ┌───────▼───────┐                               │
│                  │  Encrypted    │  gRPC 通信                    │
│                  │    Tunnel     │                               │
│                  └───────┬───────┘                               │
│                          │                                       │
│                  ┌───────▼───────┐                               │
│                  │  Proxy Engine │  SOCKS5/HTTP 转发             │
│                  └───────┬───────┘                               │
│                          │                                       │
└──────────────────────────┼───────────────────────────────────────┘
                           │  Target Server
┌──────────────────────────┼───────────────────────────────────────┐
│                     管理节点 (Manager)                            │
├─────────────────────────────────────────────────────────────────┤
│  ┌──────────────┐  ┌──────────────┐  ┌───────────────────────┐  │
│  │  User Service│  │ Node Service │  │  Web Admin Dashboard  │  │
│  └──────┬───────┘  └──────┬───────┘  └───────────┬───────────┘  │
│         │                 │                        │              │
│         └─────────────────┼────────────────────────┘              │
│                           │                                       │
│                  ┌────────▼─────────┐                             │
│                  │    Database       │  SQLite/MySQL              │
│                  └──────────────────┘                             │
└─────────────────────────────────────────────────────────────────┘
```

### 组件说明

1. **Manager (管理节点)**
   - 用户管理与认证
   - 节点管理与监控
   - 流量统计与审计
   - Web 管理面板
   - gRPC API 服务

2. **Node (代理节点)**
   - SOCKS5/HTTP 代理服务
   - 加密隧道终端
   - 流量转发与负载均衡
   - 节点状态上报

3. **Client (客户端)**
   - 本地 SOCKS5/HTTP 代理
   - 加密隧道建立
   - 系统代理配置
   - 桌面 GUI 界面

---

## 快速开始

### 环境要求

| 组件 | 最低要求 | 推荐配置 |
|------|----------|----------|
| **Go** | 1.21+ | 1.25+ |
| **Node.js** | 16+ | 18+ |
| **CPU** | 1 核 | 2+ 核 |
| **内存** | 512 MB | 2 GB+ |
| **磁盘** | 1 GB | 10 GB+ |

### 克隆项目

```bash
git clone https://github.com/your-org/aldux-proxy.git
cd aldux-proxy
```

### 编译后端

```bash
# 编译管理节点
go build -o dist/manager ./manager/cmd

# 编译代理节点
go build -o dist/node ./node/cmd

# 编译 CLI 客户端
go build -o dist/client ./client/cmd/cli
```

### 编译 Web 管理面板

```bash
cd web-admin
npm install
npm run build
```

### 编译桌面客户端

```bash
cd desktop
npm install
npm run build:renderer
npm run build:main
npm run electron:build
```

---

## 部署指南

### 二进制部署

#### 1. 准备环境

```bash
# 创建目录
mkdir -p /opt/aldux-proxy/{bin,certs,data,configs,logs}

# 上传二进制文件
cp dist/manager /opt/aldux-proxy/bin/
cp dist/node /opt/aldux-proxy/bin/

# 赋予执行权限
chmod +x /opt/aldux-proxy/bin/*
```

#### 2. 生成证书

```bash
# 生成自签名证书（测试环境）
cd /opt/aldux-proxy/certs
openssl req -x509 -newkey ec:<(openssl ecparam -name prime256v1) \
    -keyout server.key \
    -out server.crt \
    -days 3650 \
    -nodes \
    -subj "/C=CN/ST=Beijing/L=Beijing/O=AlduxProxy/OU=Security/CN=your-domain.com"

# 设置权限
chmod 600 server.key
chmod 644 server.crt
```

#### 3. 配置文件

```bash
# 复制示例配置
cp config/manager.example.yaml /opt/aldux-proxy/configs/manager.yaml
cp config/node.example.yaml /opt/aldux-proxy/configs/node.yaml

# 修改配置
vim /opt/aldux-proxy/configs/manager.yaml
vim /opt/aldux-proxy/configs/node.yaml
```

#### 4. 初始化数据库

```bash
cd /opt/aldux-proxy
./bin/manager --init-db
```

#### 5. 启动服务

```bash
# 启动管理节点
cd /opt/aldux-proxy
./bin/manager --config configs/manager.yaml

# 启动代理节点
./bin/node --config configs/node.yaml
```

### Docker 部署

#### 1. 使用 Docker Compose

```bash
# 启动服务
docker-compose up -d

# 查看日志
docker-compose logs -f

# 停止服务
docker-compose down
```

#### 2. 自定义 Docker 镜像

```dockerfile
FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o manager ./manager/cmd
RUN go build -o node ./node/cmd

FROM alpine:latest
RUN apk add --no-cache ca-certificates tzdata
COPY --from=builder /app/manager /usr/local/bin/
COPY --from=builder /app/node /usr/local/bin/
EXPOSE 443 9090 50051
CMD ["manager"]
```

### systemd 部署

#### 管理节点服务

创建 `/etc/systemd/system/aldux-manager.service`:

```ini
[Unit]
Description=Aldux Proxy Manager
After=network.target

[Service]
Type=simple
User=root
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

#### 代理节点服务

创建 `/etc/systemd/system/aldux-node.service`:

```ini
[Unit]
Description=Aldux Proxy Node
After=network.target

[Service]
Type=simple
User=root
WorkingDirectory=/opt/aldux-proxy
ExecStart=/opt/aldux-proxy/bin/node --config /opt/aldux-proxy/configs/node.yaml
Restart=always
RestartSec=5
LimitNOFILE=65536
StandardOutput=append:/opt/aldux-proxy/logs/node.log
StandardError=append:/opt/aldux-proxy/logs/node-error.log

[Install]
WantedBy=multi-user.target
```

#### 启动服务

```bash
# 重新加载 systemd
systemctl daemon-reload

# 启用开机自启
systemctl enable aldux-manager
systemctl enable aldux-node

# 启动服务
systemctl start aldux-manager
systemctl start aldux-node

# 查看状态
systemctl status aldux-manager
systemctl status aldux-node

# 查看日志
journalctl -u aldux-manager -f
journalctl -u aldux-node -f
```

---

## 配置说明

### 管理节点配置 (manager.yaml)

```yaml
server:
  http_addr: ":9090"
  grpc_addr: ":50051"

database:
  driver: sqlite
  dsn: data/aldux-proxy.db

security:
  jwt_secret: "your-secret-key-here"
  jwt_expires_hours: 24
  totp_required: false
  rate_limit:
    enabled: true
    requests_per_minute: 60
  ip_whitelist: []
  ip_blacklist: []

logging:
  level: info
  file: logs/manager.log
  max_size: 100
  max_backups: 10
  max_age: 30

metrics:
  enabled: true
  addr: ":9091"
```

### 代理节点配置 (node.yaml)

```yaml
server:
  listen_addr: ":443"
  ws_path: "/ws"
  tls_cert: "certs/server.crt"
  tls_key: "certs/server.key"

manager:
  address: "localhost:50051"
  node_id: "node-01"
  node_name: "Main Node"
  region: "CN-BJ"
  heartbeat_interval: 30

tunnel:
  cipher: "aes-256-gcm"
  key_rotation_interval: 1800
  obfuscation_enabled: true
  obfuscation_level: 3

mux:
  max_streams: 100
  keepalive_interval: 30
  stream_buffer_size: 65536

proxy:
  socks5_enabled: true
  socks5_addr: ":1080"
  http_enabled: true
  http_addr: ":8080"
  udp_enabled: true

logging:
  level: info
  file: logs/node.log
```

### 客户端配置 (client.yaml)

```yaml
server:
  address: "your-server.com:443"
  ws_path: "/ws"
  username: "user1"
  password: "password"
  totp_code: ""

proxy:
  socks5_addr: "127.0.0.1:1080"
  http_addr: "127.0.0.1:8080"
  system_proxy: true

tunnel:
  cipher: "aes-256-gcm"
  obfuscation_enabled: true

tls:
  insecure_skip_verify: false
  ca_cert: ""
  server_name: ""

logging:
  level: info
```

---

## 客户端使用

### CLI 客户端

#### 基本使用

```bash
# 使用配置文件启动
./client --config client.yaml

# 使用命令行参数启动
./client \
  --server your-server.com:443 \
  --username user1 \
  --password password \
  --socks5 127.0.0.1:1080 \
  --http 127.0.0.1:8080

# 指定日志级别
./client --log-level debug

# 启用系统代理
./client --system-proxy
```

#### 测试代理

```bash
# 测试 SOCKS5 代理
curl -x socks5://127.0.0.1:1080 https://httpbin.org/ip

# 测试 HTTP 代理
curl -x http://127.0.0.1:8080 https://httpbin.org/ip
```

### 桌面客户端

#### Windows

1. 下载 `Aldux Proxy Setup.exe`
2. 运行安装程序
3. 启动应用程序
4. 配置服务器地址和认证信息
5. 点击"连接"按钮

#### macOS

1. 下载 `Aldux Proxy.dmg`
2. 挂载 DMG 文件
3. 将应用拖到"应用程序"文件夹
4. 启动应用程序（首次启动可能需要允许来自未知开发者）
5. 配置服务器信息

#### Linux

1. 下载 `Aldux Proxy.AppImage`
2. 赋予执行权限: `chmod +x Aldux\ Proxy.AppImage`
3. 运行应用程序: `./Aldux\ Proxy.AppImage`

---

## Web 管理面板

### 访问地址

```
http://your-server:9090
```

### 默认账号

- **用户名**: `admin`
- **密码**: `Admin@2024!Proxy`

### 功能模块

1. **仪表盘**
   - 实时连接统计
   - 流量监控图表
   - 节点状态概览
   - 在线用户列表

2. **用户管理**
   - 用户增删改查
   - 密码重置
   - 流量配额设置
   - 账号启用/禁用

3. **节点管理**
   - 节点注册与配置
   - 节点状态监控
   - 负载均衡配置
   - 节点启用/禁用

4. **审计日志**
   - 登录日志
   - 操作日志
   - 流量日志
   - 错误日志

5. **安全设置**
   - 双因素认证
   - IP 黑白名单
   - 速率限制
   - 证书管理

---

## API 文档

### 认证接口

#### 登录

```http
POST /api/auth/login
Content-Type: application/json

{
  "username": "admin",
  "password": "Admin@2024!Proxy"
}

Response:
{
  "token": "eyJhbGciOiJIUzI1NiIs...",
  "user": {
    "id": 1,
    "username": "admin",
    "role": "admin"
  }
}
```

#### 登出

```http
POST /api/auth/logout
Authorization: Bearer <token>
```

### 用户接口

#### 获取用户列表

```http
GET /api/users?page=1&page_size=20
Authorization: Bearer <token>
```

#### 创建用户

```http
POST /api/users
Authorization: Bearer <token>
Content-Type: application/json

{
  "username": "user1",
  "password": "password123",
  "enabled": true,
  "traffic_limit": 10737418240
}
```

#### 更新用户

```http
PUT /api/users
Authorization: Bearer <token>
Content-Type: application/json

{
  "id": 1,
  "enabled": false,
  "traffic_limit": 21474836480
}
```

#### 删除用户

```http
DELETE /api/users?id=1
Authorization: Bearer <token>
```

### 节点接口

#### 获取节点列表

```http
GET /api/nodes?page=1&page_size=20
Authorization: Bearer <token>
```

#### 获取在线节点

```http
GET /api/nodes/online
Authorization: Bearer <token>
```

#### 创建节点

```http
POST /api/nodes
Authorization: Bearer <token>
Content-Type: application/json

{
  "name": "Node 01",
  "address": "node01.example.com",
  "port": 443,
  "region": "CN-BJ",
  "enabled": true
}
```

### 统计接口

#### 获取仪表盘数据

```http
GET /api/dashboard
Authorization: Bearer <token>

Response:
{
  "total_users": 100,
  "online_users": 25,
  "total_nodes": 5,
  "online_nodes": 4,
  "total_traffic_today": 10737418240,
  "active_connections": 156
}
```

#### 获取流量统计

```http
GET /api/traffic?start_date=2024-01-01&end_date=2024-01-31
Authorization: Bearer <token>
```

---

## 常见问题

### 1. 如何修改默认管理员密码？

登录 Web 管理面板后，进入"个人设置"页面修改密码，或使用 API：

```bash
curl -X PUT http://localhost:9090/api/users \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"id": 1, "password": "new-password"}'
```

### 2. 如何添加新的代理节点？

1. 在管理面板的"节点管理"页面添加节点
2. 在节点服务器上配置 `node.yaml` 中的 `node_id` 和 `manager.address`
3. 启动节点服务，节点会自动向管理节点注册

### 3. 客户端无法连接怎么办？

检查以下几点：
- 确认服务器地址和端口正确
- 确认网络连通性: `telnet your-server.com 443`
- 检查防火墙是否开放端口
- 查看客户端和服务端日志
- 确认证书配置正确

### 4. 如何启用双因素认证？

1. 登录 Web 管理面板
2. 进入"安全设置"页面
3. 启用"TOTP 双因素认证"
4. 使用 Google Authenticator 扫描二维码
5. 输入验证码完成绑定

### 5. 如何配置负载均衡？

1. 添加多个代理节点
2. 在管理面板"节点管理"页面设置节点权重
3. 客户端会自动根据负载均衡策略选择节点

### 6. 日志文件在哪里？

- 管理节点: `/opt/aldux-proxy/logs/manager.log`
- 代理节点: `/opt/aldux-proxy/logs/node.log`
- 桌面客户端:
  - Windows: `%APPDATA%\Aldux Proxy\logs\`
  - macOS: `~/Library/Logs/Aldux Proxy/`
  - Linux: `~/.config/aldux-proxy/logs/`

### 7. 如何备份数据？

```bash
# 备份数据库
cp /opt/aldux-proxy/data/aldux-proxy.db /backup/aldux-proxy-$(date +%Y%m%d).db

# 备份证书
tar -czf /backup/certs-$(date +%Y%m%d).tar.gz /opt/aldux-proxy/certs/

# 备份配置
tar -czf /backup/configs-$(date +%Y%m%d).tar.gz /opt/aldux-proxy/configs/
```

### 8. 如何升级版本？

```bash
# 1. 停止服务
systemctl stop aldux-manager
systemctl stop aldux-node

# 2. 备份数据
cp -r /opt/aldux-proxy/data /opt/aldux-proxy/data.backup

# 3. 替换二进制文件
cp dist/manager /opt/aldux-proxy/bin/
cp dist/node /opt/aldux-proxy/bin/

# 4. 启动服务
systemctl start aldux-manager
systemctl start aldux-node

# 5. 检查状态
systemctl status aldux-manager
systemctl status aldux-node
```

---

## 许可证

MIT License

## 技术支持

- 文档: [doc/README.md](doc/README.md)
- API 文档: [doc/API.md](doc/API.md)
- 架构文档: [doc/ARCHITECTURE.md](doc/ARCHITECTURE-v2.md)

## 更新日志

### v1.0.0 (2026-01-01)

- 初始版本发布
- 支持 SOCKS5 和 HTTP 代理
- Web 管理面板
- 用户认证与管理
- 多节点支持
- 双因素认证
