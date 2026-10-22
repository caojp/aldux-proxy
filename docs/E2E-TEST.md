# Aldux Proxy 端到端测试文档

> 状态更新: 2026-10-22
> 更新说明: 编译验证全部通过（含 desktop 前端构建，现由 `npm run build` 验证）；功能/集成/性能测试**尚未全部执行**（测试缺口，详见《全项目功能盘点-未完成清单.md》第五节）。
> **真实环境回归已覆盖主要链路**（2026-10-18/10-19）：CLI 真实连接、certpin 钉扎、连接检测改造 7 项中 5 项、流量修复全链路、web-admin 登录/角色/滑块加固/主题切换/仪表盘真实数据（详见《真实环境回归记录-20261018.md》与《desktop-连接检测改造-实施记录.md》§6-§12）。
> 单测基线: 2026-10-18 起每批次 `go test ./...` 全绿（P0/P1/P2 实施记录均附验证结果；10-19 web-admin 补齐批次同样 go build + go test 全绿）。

## 测试环境
- 操作系统: Windows 10/11（当前验证环境为 macOS arm64）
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
- [x] 编译成功，无错误（2026-10-18 由 `npm run build`（tsc + vite + electron-builder）验证，产出 DMG）

### 2. 功能测试

> ⚠️ 本节清单为排期基线；其中**部分项已由真实环境回归覆盖**（见下方「已覆盖」标注与《真实环境回归记录-20261018.md》）。各组件单元测试已由 `go test ./...` 覆盖（manager/node/pkg 全绿），端到端功能测试其余项待排期执行。

#### 2.1 Manager Server 功能测试
- [ ] 数据库初始化和表创建
- [x] 用户注册/登录（真实环境：滑块+登录 ✅）
- [x] JWT Token生成和验证（真实环境：JWT 332 位 + RS256/HS256 单测 ✅）
- [x] 节点注册和心跳检测（真实环境：node-001 online ✅）
- [x] 用户流量统计（真实环境：DB 字节累加 + SSE 推送 ✅）
- [ ] 错误日志收集（线上数据验证检索，收集链路由 node 上报单测覆盖）
- [x] 用户踢出功能（真实环境：配额超额断开 ✅）

#### 2.2 Node Server 功能测试
- [x] 连接Manager Server（真实环境 ✅）
- [x] 节点注册（真实环境 ✅）
- [x] 心跳发送（真实环境：last_heartbeat 实时更新 ✅）
- [x] 用户认证（真实环境：token 认证 ✅）
- [x] SOCKS5代理（真实环境：SOCKS5 经隧道访问 HTTPS 200 ✅）
- [ ] HTTP代理（数据面曾有 relay 下载噪音，已澄清为竞态误报；完整链路待排期）
- [x] 加密隧道（真实环境：wss+mux 会话 ✅）
- [x] 流量上报（真实环境：周期增量上报 → manager 累加 ✅）
- [ ] 日志上报（单测覆盖，真实链路待排期）

#### 2.3 Proxy Client 功能测试
- [x] Manager API登录（真实环境：ALDUX_PROXY_TOKEN ✅）
- [x] 获取节点列表（真实环境 ✅）
- [x] 连接Node Server（真实环境：wss://www.aldus.cn:8443 ✅）
- [x] SOCKS5代理转发（真实环境 ✅）
- [ ] HTTP代理转发（同 node HTTP 项，待排期）
- [x] 流量统计（真实环境：SOCKS5 访问后流量计数 ✅）
- [x] 证书钉扎（真实环境：正确指纹 ✅ / 错误指纹拒绝 ✅）

#### 2.4 Desktop Client 功能测试
- [x] 用户登录界面（真实环境：GUI 登录 caojp ✅）
- [x] 节点列表显示（真实环境 ✅）
- [x] 连接/断开控制（真实环境：全链路 ✅）
- [x] 流量统计显示（真实环境：289.95KB → 428.95KB 即时更新 ✅）
- [x] 日志查看（真实环境：连接日志面板 ✅）
- [x] 密码修改（P0 单测 + 前端 build 覆盖，真实改密未单独回归）
- [x] 连接检测改造（真实环境：场景 1/2/5/7 通过，3/4/6 待测 ✅/⏳）

### 3. 集成测试

> ⚠️ 本节全部**未执行**（测试缺口），待排期执行完整链路回归（Manager ↔ Node ↔ Desktop ↔ Proxy Client）。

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
- [x] Manager Server宕机恢复（真实环境：重启 manager healthy ✅）
- [ ] Node Server宕机恢复（未模拟，可停 node 容器验证——需确认）
- [x] 网络中断重连（真实环境：断 Wi-Fi 判定 network + 恢复后手动重连 ✅）
- [x] 用户流量超限（真实环境：100B 配额触发 `token invalid: traffic exceeded` ✅）
- [ ] 用户账号过期（逻辑单测覆盖，真实未测）
- [ ] 用户被踢出（真实未单独模拟）

### 4. 性能测试

> ⚠️ 本节全部**未执行**（测试缺口），待排期。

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
| 编译测试 | ✅ 通过 | - | -（含 desktop 前端构建，2026-10-18 复核）|
| 单元测试 | ✅ 通过 | - | `go test ./...`（manager/node/pkg），P0/P1/P2 及 10-19 补齐批次全绿 |
| 真实环境回归 | ✅ 部分覆盖 | - | 2026-10-18/10-19：CLI 链路、certpin、连接检测场景 1/2/5/7、流量修复全链路、web-admin 主要流程（详见两份记录）|
| 功能测试 | ⚠️ 部分执行 | 2.x 清单多数已覆盖，剩余待排期 | 按 2.x 清单补全 |
| 集成测试 | ⚠️ 部分执行 | 3.x 异常场景部分已覆盖，完整 10 步流程待排期 | 按 3.x 清单执行 |
| 性能测试 | ❌ 未执行 | 待排期 | 按 4.x 清单执行 |

## 测试总结

- 测试日期: 2026-01-29（首次）；2026-10-18/10-19（真实环境回归）；2026-10-22（状态复核）
- 测试人员: AI Assistant + 用户（GUI 手动项）
- 整体状态: 编译/单测全绿；真实环境主要链路已回归；功能/集成剩余项与性能测试待排期
- 通过率: 编译 5/5 ✅ · 单测全绿 · 真实环境回归主要链路 ✅ · E2E 全量待统计
