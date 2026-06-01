# Aldux Proxy 架构设计 v2.0

## 一、架构概述

Aldux Proxy v2.0 采用三层架构：
- **Manager Server**：中央管理服务器，负责用户管理、节点管理、流量统计、配置下发
- **Node Server**：代理节点服务器，负责实际的代理转发、加密解密、数据传输
- **Client**：客户端（桌面+CLI），提供用户界面、连接管理

```
┌─────────────────────────────────────────────────────────────────┐
│                         Manager Server                            │
│  ┌─────────────────────────────────────────────────────────┐   │
│  │  用户管理  │  节点管理  │  流量统计  │  配置中心  │  日志汇总 │   │
│  └─────────────────────────────────────────────────────────┘   │
└─────────────┬───────────────────────────┬───────────────────────┘
              │                           │
              │  gRPC/HTTP API            │  gRPC/HTTP API
              │                           │
┌─────────────▼──────────────┐  ┌────────▼──────────────────┐
│      Node Server 1         │  │      Node Server N         │
│  ┌──────────────────────┐  │  │  ┌──────────────────────┐  │
│  │  代理协议 (SOCKS5/HTTP)│  │  │  │  代理协议 (SOCKS5/HTTP)│  │
│  │  加密/解密 (AES/ChaCha)│  │  │  │  加密/解密 (AES/ChaCha)│  │
│  │  多路复用 (smux)      │  │  │  │  多路复用 (smux)      │  │
│  │  流量混淆             │  │  │  │  流量混淆             │  │
│  └──────────────────────┘  │  │  └──────────────────────┘  │
└─────────────┬───────────────┘  └─────────────┬───────────────┘
              │                                 │
              │  WebSocket 隧道                  │  WebSocket 隧道
              │                                 │
┌─────────────▼─────────────────────────────────▼───────────────┐
│                         Client                                  │
│  ┌─────────────────────────────────────────────────────────┐   │
│  │  桌面端 (Electron+React)  │  CLI 客户端                │   │
│  │  - 登录认证                │  - 命令行交互              │   │
│  │  - 节点选择                │  - 配置文件                │   │
│  │  - 连接控制                │  - 日志输出                │   │
│  │  - 日志查看                │                            │   │
│  └─────────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────────┘
```

## 二、组件职责

### 2.1 Manager Server (管理端)

**核心职责**：
- 用户管理：用户注册、认证、授权、流量配额、到期时间
- 节点管理：节点注册、健康检查、配置下发、负载均衡
- 流量统计：收集各节点流量数据、汇总统计、超额处理
- 配置中心：统一管理系统配置、节点配置下发
- 日志汇总：收集各节点错误日志、用户操作日志
- 客户端控制：剔除下线、连接管理

**API 接口**：
- `/api/v1/auth/*` - 用户认证
- `/api/v1/users/*` - 用户管理
- `/api/v1/nodes/*` - 节点管理
- `/api/v1/traffic/*` - 流量统计
- `/api/v1/logs/*` - 日志查询
- `/api/v1/config/*` - 配置管理

**gRPC 接口**（Node -> Manager）：
- `NodeService/Register` - 节点注册
- `NodeService/Heartbeat` - 节点心跳
- `NodeService/ReportTraffic` - 流量上报
- `NodeService/ReportLogs` - 日志上报
- `NodeService/GetConfig` - 获取配置

### 2.2 Node Server (节点端)

**核心职责**：
- 代理服务：SOCKS5、HTTP/HTTPS、DNS 代理
- 安全加密：TLS 握手、AES-256-GCM 加密、密钥交换
- 多路复用：smux 协议、连接管理
- 流量混淆：WebSocket 隧道、包填充、时序扰乱
- 流量统计：本地统计、定期上报 Manager
- 日志收集：错误日志、连接日志上报
- 配置同步：从 Manager 获取配置、动态更新

**客户端接入**：
- WebSocket 隧道端点
- TLS 加密传输
- 用户认证验证（通过 Manager）

**内部通信**：
- 定期向 Manager 发送心跳
- 定期上报流量统计
- 上报错误日志
- 拉取最新配置

### 2.3 Client (客户端)

**核心职责**：
- 用户认证：与 Manager 进行登录认证
- 节点发现：从 Manager 获取可用节点列表
- 连接管理：选择节点、建立连接、断开连接
- 本地代理：SOCKS5、HTTP 代理服务
- 界面展示：桌面端 UI、CLI 输出
- 日志查看：连接日志、调试日志

**认证流程**：
1. Client -> Manager：用户名密码认证
2. Manager -> Client：返回 JWT Token + 节点列表
3. Client -> Node：使用 Token 建立 WebSocket 连接
4. Node -> Manager：验证 Token 有效性
5. Node -> Client：连接建立成功

## 三、数据流

### 3.1 用户认证流程

```
Client          Manager          Node
   │               │               │
   │── 登录请求 ──►│               │
   │               │ 验证用户信息   │
   │◄─ Token+节点 ─┤               │
   │               │               │
   │────────── 连接请求 ──────────►│
   │               │               │ 验证 Token
   │               │◄── 验证请求 ──┤
   │               │ 验证并返回     │
   │               │── 验证结果 ──►│
   │◄────── 连接成功 ──────────────┤
   │               │               │
   │◄───── 加密数据传输 ──────────►│
```

### 3.2 流量统计流程

```
Node                    Manager
  │                        │
  │── 本地流量统计 ──►      │
  │  (实时累加)            │
  │                        │
  │── 定时上报 ───────────►│
  │  (每30秒)             │  汇总统计
  │                        │  更新用户数据
  │◄───── 确认 ────────────│
  │                        │
  │── 超额/过期检测 ─────►│
  │                        │  检查用户状态
  │◄── 控制指令 ───────────│
  │  (限速/断开)           │
```

### 3.3 错误日志流程

```
Node              Manager          Web UI
  │                  │                │
  │── 错误日志 ─────►│                │
  │  (本地缓存)      │                │
  │                  │  日志汇总      │
  │── 批量上报 ─────►│                │
  │  (每10秒)        │                │
  │                  │  存储/分类     │
  │◄──── 确认 ───────│                │
  │                  │                │
  │                  │◄── 查询 ──────┤
  │                  │                │ 展示
  │                  │── 返回 ──────►│
```

## 四、目录结构

```
aldux-proxy/
├── 📁 manager/                    # Manager Server
│   ├── 📁 cmd/
│   │   └── main.go               # 服务入口
│   ├── 📁 internal/
│   │   ├── 📁 api/               # HTTP API
│   │   ├── 📁 grpc/              # gRPC 服务
│   │   ├── 📁 service/           # 业务逻辑
│   │   ├── 📁 model/             # 数据模型
│   │   └── 📁 repository/        # 数据访问
│   └── 📁 web/                   # 管理面板前端
│
├── 📁 node/                       # Node Server
│   ├── 📁 cmd/
│   │   └── main.go               # 服务入口
│   ├── 📁 internal/
│   │   ├── 📁 proxy/             # 代理协议
│   │   ├── 📁 tunnel/            # 隧道加密
│   │   ├── 📁 client/            # 客户端连接
│   │   ├── 📁 stats/             # 流量统计
│   │   └── 📁 manager/           # Manager 通信
│   └── 📁 config/                # 配置
│
├── 📁 client/                     # Client (桌面+CLI)
│   ├── 📁 cmd/
│   │   ├── cli/                  # CLI 入口
│   │   └── desktop/              # 桌面端入口
│   ├── 📁 internal/
│   │   ├── 📁 core/              # 核心逻辑
│   │   ├── 📁 proxy/             # 本地代理
│   │   └── 📁 auth/              # 认证逻辑
│   └── 📁 desktop/               # 桌面端 UI
│       ├── 📁 main/              # Electron 主进程
│       └── 📁 renderer/          # React 前端
│
├── 📁 pkg/                        # 公共库
│   ├── 📁 proto/                 # Protocol Buffers 定义
│   ├── 📁 auth/                  # 认证相关
│   ├── 📁 crypto/                # 加密算法
│   ├── 📁 tunnel/                # 隧道协议
│   ├── 📁 proxy/                 # 代理协议
│   └── 📁 logger/                # 日志库
│
└── 📁 deploy/                     # 部署配置
```

## 五、通信协议

### 5.1 Manager-Node gRPC 协议

```protobuf
service NodeService {
  // 节点注册
  rpc Register(RegisterRequest) returns (RegisterResponse);
  
  // 心跳检测
  rpc Heartbeat(HeartbeatRequest) returns (HeartbeatResponse);
  
  // 流量上报
  rpc ReportTraffic(TrafficReport) returns (ReportResponse);
  
  // 日志上报
  rpc ReportLogs(LogReport) returns (ReportResponse);
  
  // 获取配置
  rpc GetConfig(ConfigRequest) returns (ConfigResponse);
  
  // 配置推送 (服务端流)
  rpc PushConfig(PushConfigRequest) returns (stream ConfigUpdate);
}

message UserConnection {
  string username = 1;
  string connection_id = 2;
  int64 bytes_upload = 3;
  int64 bytes_download = 4;
  int64 connect_time = 5;
}

message TrafficReport {
  string node_id = 1;
  repeated UserConnection connections = 2;
  int64 total_upload = 3;
  int64 total_download = 4;
}

message LogEntry {
  string level = 1;
  string message = 2;
  string username = 3;
  int64 timestamp = 4;
  map<string, string> metadata = 5;
}

message LogReport {
  string node_id = 1;
  repeated LogEntry logs = 2;
}
```

### 5.2 Client-Manager HTTP API

```
POST /api/v1/auth/login
  Request: { username, password }
  Response: { token, user_info, nodes[] }

GET /api/v1/nodes
  Headers: Authorization: Bearer <token>
  Response: { nodes[] }

GET /api/v1/user/profile
  Headers: Authorization: Bearer <token>
  Response: { user_info, traffic_stats }

POST /api/v1/user/logout
  Headers: Authorization: Bearer <token>
  Response: { success }
```

### 5.3 Client-Node WebSocket

WebSocket 握手时携带 Token：
```
GET /ws?token=<jwt_token>
Upgrade: websocket
Connection: Upgrade
```

连接建立后，使用自定义帧协议传输加密数据。

## 六、关键功能实现

### 6.1 用户剔除下线

**触发场景**：
1. 管理员手动剔除
2. 用户流量超额
3. 用户账号过期
4. 用户账号被禁用

**实现流程**：
1. Manager 标记用户状态
2. Manager 通过 gRPC 向相关 Node 发送剔除指令
3. Node 查找并关闭该用户的所有连接
4. Node 上报连接关闭确认
5. Manager 更新用户在线状态

### 6.2 流量超额处理

**检测时机**：
- Node 本地实时检测（快速响应）
- Manager 汇总统计（最终判定）

**处理等级**：
1. **预警**：达到 80% 配额 → 发送通知
2. **限速**：达到 95% 配额 → 限制带宽
3. **断网**：达到 100% 配额 → 断开所有连接

### 6.3 错误日志汇总

**日志级别**：
- ERROR：系统错误、连接失败
- WARN：异常情况、性能警告
- INFO：重要事件、状态变更
- DEBUG：调试信息（不上报 Manager）

**上报策略**：
- ERROR：实时上报
- WARN：批量上报（每10秒）
- INFO：按需上报
- DEBUG：仅本地记录

## 七、安全设计

### 7.1 认证安全
- JWT Token 短有效期（1小时）
- 刷新 Token 机制
- Token 黑名单
- 多端登录限制

### 7.2 通信安全
- Manager-Node：mTLS 双向认证
- Client-Manager：HTTPS + JWT
- Client-Node：TLS + WebSocket + 应用层加密

### 7.3 数据安全
- 敏感数据加密存储
- 日志脱敏处理
- 定期安全审计
