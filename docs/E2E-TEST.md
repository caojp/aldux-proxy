# Aldux Proxy 端到端测试文档

## 测试环境
- 操作系统: Windows 10/11
- Go版本: 1.21+
- Node.js版本: 18+

## 测试架构

```
┌─────────────┐     gRPC     ┌─────────────┐
│ Manager     │◄────────────►│ Node Server │
│ Server      │              │ (多个)      │
└─────────────┘              └──────┬──────┘
      ▲                             │
      │ HTTP API                    │ WebSocket
      │                             │
┌─────┴──────┐              ┌──────▼──────┐
│ Desktop    │◄────────────►│ Proxy Client│
│ Client     │   (本地API)  │             │
└────────────┘              └─────────────┘
```

## 测试步骤

### 1. 编译验证

#### 1.1 Manager Server 编译
```bash
cd manager/cmd
go build -o manager-server.exe main.go
```
- [x] 编译成功，无错误

#### 1.2 Node Server 编译
```bash
cd node/cmd
go build -o node-server.exe main.go
```
- [x] 编译成功，无错误

#### 1.3 Proxy Client 编译
```bash
cd client/cmd/cli
go build -o aldux-proxy-client.exe main.go
```
- [x] 编译成功，无错误

#### 1.4 Desktop Backend 编译
```bash
cd desktop/go-backend
go build -o desktop-backend.exe main.go
```
- [x] 编译成功，无错误

#### 1.5 Desktop Frontend 构建
```bash
cd desktop
npm install
npm run build:renderer
```
- [ ] 待测试

### 2. 功能测试

#### 2.1 Manager Server 功能测试
- [ ] 数据库初始化和表创建
- [ ] 用户注册/登录
- [ ] JWT Token生成和验证
- [ ] 节点注册和心跳检测
- [ ] 用户流量统计
- [ ] 错误日志收集
- [ ] 用户踢出功能

#### 2.2 Node Server 功能测试
- [ ] 连接Manager Server
- [ ] 节点注册
- [ ] 心跳发送
- [ ] 用户认证
- [ ] SOCKS5代理
- [ ] HTTP代理
- [ ] 加密隧道
- [ ] 流量上报
- [ ] 日志上报

#### 2.3 Proxy Client 功能测试
- [ ] Manager API登录
- [ ] 获取节点列表
- [ ] 连接Node Server
- [ ] SOCKS5代理转发
- [ ] HTTP代理转发
- [ ] 流量统计

#### 2.4 Desktop Client 功能测试
- [ ] 用户登录界面
- [ ] 节点列表显示
- [ ] 连接/断开控制
- [ ] 流量统计显示
- [ ] 日志查看
- [ ] 密码修改

### 3. 集成测试

#### 3.1 完整流程测试
1. [ ] 启动Manager Server
2. [ ] 启动Node Server并连接到Manager
3. [ ] 启动Desktop Backend
4. [ ] Desktop Frontend登录
5. [ ] 选择节点并连接
6. [ ] 测试SOCKS5代理访问
7. [ ] 测试HTTP代理访问
8. [ ] 验证流量统计
9. [ ] 断开连接
10. [ ] 退出登录

#### 3.2 异常场景测试
- [ ] Manager Server宕机恢复
- [ ] Node Server宕机恢复
- [ ] 网络中断重连
- [ ] 用户流量超限
- [ ] 用户账号过期
- [ ] 用户被踢出

### 4. 性能测试

- [ ] 并发连接测试
- [ ] 吞吐量测试
- [ ] 延迟测试
- [ ] 内存占用测试

## 测试配置示例

### Manager Server 配置
```bash
# 启动Manager Server
manager-server.exe -db-host localhost -db-port 3306 -db-user root -db-pass password -db-name aldux_proxy
```

### Node Server 配置
```bash
# 启动Node Server
node-server.exe -manager http://localhost:8080 -node-id node-001 -node-name "本地节点" -address 0.0.0.0 -port 8443
```

### Desktop Backend 配置
```bash
# 启动Desktop Backend
desktop-backend.exe
```

## 预期结果

1. 所有组件编译成功，无错误
2. Manager Server能够正常处理API请求
3. Node Server能够正常注册和上报数据
4. Desktop Client能够正常登录和连接代理
5. 代理功能正常工作（SOCKS5和HTTP）
6. 流量统计和用户管理功能正常
7. 错误日志能够正常收集和显示

## 问题记录

| 测试项 | 状态 | 问题描述 | 解决方案 |
|--------|------|----------|----------|
| 编译测试 | ✅ 通过 | - | - |
| 功能测试 | ⏳ 进行中 | - | - |
| 集成测试 | ⏳ 进行中 | - | - |
| 性能测试 | ⏳ 进行中 | - | - |

## 测试总结

- 测试日期: 2026-01-29
- 测试人员: AI Assistant
- 整体状态: 进行中
- 通过率: 待统计
