# Aldux Proxy 架构重构实现说明

## 一、项目结构

```
aldux-proxy/
├── manager/                    # Manager Server (管理端)
│   ├── cmd/
│   │   └── main.go            # 服务入口
│   ├── internal/
│   │   ├── api/
│   │   │   └── handler.go     # HTTP API处理器
│   │   ├── grpc/
│   │   │   └── server.go      # gRPC服务端
│   │   ├── service/
│   │   │   ├── user_service.go    # 用户服务
│   │   │   ├── node_service.go    # 节点服务
│   │   │   └── auth_service.go    # JWT认证服务
│   │   ├── model/
│   │   │   └── models.go      # 数据模型
│   │   └── repository/
│   │       └── repository.go  # 数据访问层
│   └── web/                   # 管理面板前端 (待实现)
│
├── node/                       # Node Server (节点端)
│   ├── cmd/
│   │   └── main.go            # 服务入口
│   ├── internal/
│   │   ├── config/
│   │   │   └── config.go      # 配置
│   │   ├── server/
│   │   │   └── server.go      # WebSocket代理服务器
│   │   ├── manager/
│   │   │   └── client.go      # Manager gRPC客户端
│   │   ├── session/
│   │   │   └── manager.go     # 会话管理器
│   │   └── logger/
│   │       └── logger.go      # 日志管理器
│   └── proxy/                 # 代理协议实现 (集成现有代码)
│
├── client/                     # Client (客户端)
│   ├── cmd/
│   │   ├── cli/
│   │   │   └── main.go        # CLI客户端入口
│   │   └── desktop/           # 桌面端入口 (待实现)
│   ├── internal/
│   │   ├── config/
│   │   │   └── config.go      # 配置
│   │   ├── manager/
│   │   │   └── api.go         # Manager API客户端
│   │   └── connection/
│   │       └── manager.go     # 节点连接管理器
│   └── desktop/               # 桌面端UI (复用现有代码)
│
├── pkg/                        # 公共库
│   ├── proto/
│   │   └── node.proto         # gRPC协议定义
│   ├── auth/                  # 认证相关
│   ├── crypto/                # 加密算法
│   ├── tunnel/                # 隧道协议
│   ├── proxy/                 # 代理协议
│   └── logger/                # 日志库
│
└── doc/
    ├── ARCHITECTURE-v2.md     # 架构设计文档
    └── ARCHITECTURE-IMPLEMENTATION.md  # 实现说明 (本文档)
```

## 二、已实现功能

### 2.1 Manager Server (管理端)

#### 核心功能
- ✅ 用户管理 (创建、更新、删除、查询)
- ✅ 用户认证 (JWT Token生成、验证、刷新)
- ✅ 节点管理 (注册、心跳、配置管理)
- ✅ 流量统计 (接收节点上报、汇总统计)
- ✅ 错误日志汇总 (接收节点上报、存储查询)
- ✅ 用户踢出功能 (API接口 + gRPC通知)

#### HTTP API接口
- `POST /api/v1/auth/login` - 用户登录
- `POST /api/v1/auth/logout` - 用户登出
- `POST /api/v1/auth/refresh` - 刷新Token
- `GET /api/v1/users` - 获取用户列表
- `POST /api/v1/users/` - 创建用户
- `GET /api/v1/users/:id` - 获取用户信息
- `PUT /api/v1/users/:id` - 更新用户
- `DELETE /api/v1/users/:id` - 删除用户
- `GET /api/v1/user/profile` - 获取当前用户信息
- `POST /api/v1/user/password` - 修改密码
- `POST /api/v1/user/kick` - 踢出用户
- `GET /api/v1/nodes` - 获取节点列表
- `GET /api/v1/nodes/online` - 获取在线节点
- `GET /api/v1/logs/errors` - 获取错误日志
- `GET /api/v1/dashboard/stats` - 获取仪表盘统计

#### gRPC服务 (Node -> Manager)
- `NodeService/Register` - 节点注册
- `NodeService/Heartbeat` - 节点心跳
- `NodeService/ReportTraffic` - 流量上报
- `NodeService/ReportLogs` - 日志上报
- `NodeService/GetConfig` - 获取配置
- `NodeService/KickUser` - 踢出用户
- `AuthService/VerifyToken` - 验证用户Token
- `AuthService/CheckUserStatus` - 检查用户状态

### 2.2 Node Server (节点端)

#### 核心功能
- ✅ 节点注册到Manager
- ✅ 定期发送心跳
- ✅ WebSocket代理服务
- ✅ 用户会话管理
- ✅ 流量统计与上报
- ✅ 错误日志收集与上报
- ✅ 用户Token验证 (通过Manager)
- ✅ 用户状态检查 (过期、流量超额)
- ✅ 用户踢出功能

#### 后台任务
- 心跳循环 (默认30秒)
- 流量上报循环 (默认30秒)
- 日志上报循环 (默认10秒)
- 会话清理循环 (5分钟清理不活跃会话)

### 2.3 Client (客户端)

#### 核心功能
- ✅ 用户登录认证 (HTTP API)
- ✅ 获取可用节点列表
- ✅ 节点选择与连接
- ✅ WebSocket连接管理
- ✅ Token刷新机制
- ✅ 流量统计 (本地)

#### CLI客户端
- 支持命令行参数配置
- 交互式节点选择
- 显示用户信息和节点列表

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
   │               │               │ 验证Token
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

## 四、关键功能实现说明

### 4.1 流量管理和到期时间联动

**实现位置**:
- Manager: `user_service.go` (CheckUserStatus)
- Manager: `node_service.go` (ProcessTrafficReport)
- Node: `server.go` (handleWebSocket中调用CheckUserStatus)

**工作原理**:
1. 用户连接Node时，Node通过gRPC调用Manager的CheckUserStatus
2. Manager检查用户的启用状态、过期时间、流量使用情况
3. 如果用户状态异常，Node拒绝连接
4. Node定期上报流量给Manager，Manager更新用户流量使用
5. Manager检测到流量超额或过期时，可通过KickUser接口通知Node踢出用户

### 4.2 Client剔除下线功能

**实现位置**:
- Manager: `handler.go` (KickUser API)
- Manager: `node_service.go` (KickUserFromAllNodes)
- Node: `server.go` (KickUser方法)
- Node: `session/manager.go` (KickUser方法)

**工作原理**:
1. 管理员通过Manager的Web UI调用KickUser API
2. Manager标记用户连接为已关闭
3. Manager通过gRPC向相关Node发送踢出指令
4. Node查找该用户的所有连接并关闭
5. Node上报连接关闭确认
6. Manager更新用户在线状态

### 4.3 错误日志汇总功能

**实现位置**:
- Manager: `handler.go` (GetErrorLogs, GetRecentErrors)
- Manager: `node_service.go` (ProcessLogReport)
- Manager: `repository.go` (ErrorLogRepository)
- Node: `logger/logger.go` (日志收集与上报)
- Node: `manager/client.go` (ReportLogs)

**工作原理**:
1. Node本地收集日志，按级别缓存
2. ERROR/FATAL级别日志立即上报
3. WARN/INFO级别日志批量上报 (每10秒)
4. DEBUG级别日志仅本地记录
5. Manager接收日志并存储到数据库
6. 管理员通过Manager的Web UI查询和查看日志

## 五、待完善功能

### 5.1 高优先级
- [ ] 生成gRPC代码 (protoc)
- [ ] Node端集成现有代理协议 (SOCKS5、HTTP、加密隧道)
- [ ] Client端集成本地代理服务
- [ ] 桌面端UI与新架构对接
- [ ] 数据库初始化脚本
- [ ] 配置文件支持

### 5.2 中优先级
- [ ] Manager端Web管理面板
- [ ] Node端配置推送 (gRPC流)
- [ ] 用户多端登录限制
- [ ] Token黑名单机制
- [ ] 连接限速功能

### 5.3 低优先级
- [ ] 负载均衡算法
- [ ] 自动故障转移
- [ ] 数据可视化仪表盘
- [ ] 邮件通知功能
- [ ] 审计日志

## 六、编译和运行

### 6.1 生成gRPC代码
```bash
cd pkg/proto
protoc --go_out=. --go_opt=paths=source_relative \
    --go-grpc_out=. --go-grpc_opt=paths=source_relative \
    node.proto
```

### 6.2 编译Manager Server
```bash
cd manager/cmd
go build -o manager-server main.go
```

### 6.3 编译Node Server
```bash
cd node/cmd
go build -o node-server main.go
```

### 6.4 编译Client CLI
```bash
cd client/cmd/cli
go build -o aldux-proxy-cli main.go
```

### 6.5 运行

#### 启动Manager Server
```bash
./manager-server
```

#### 启动Node Server
```bash
./node-server -node-id node-001 -node-name "北京节点" -manager localhost:50051
```

#### 运行Client CLI
```bash
./aldux-proxy-cli -manager http://localhost:8080 -username test -password 123456
```

## 七、注意事项

1. **gRPC依赖**: 需要安装protobuf和gRPC相关工具
2. **数据库**: Manager需要MySQL数据库支持
3. **TLS证书**: Node和Client建议使用TLS加密通信
4. **防火墙**: 确保Manager的gRPC(50051)和HTTP(8080)端口开放
5. **节点密钥**: Node注册后会获得节点密钥，需妥善保存

## 八、后续优化方向

1. **性能优化**: 使用连接池、批量操作减少数据库压力
2. **高可用**: Manager和Node都支持集群部署
3. **安全性**: 增加mTLS双向认证、IP白名单等
4. **监控**: 集成Prometheus、Grafana进行监控
5. **自动化**: 支持节点自动注册、配置自动下发
