# Desktop 代理「连接检测 + 自动重连」改造计划

> 状态：**待确认**（未改任何代码）
> 范围：desktop 组件（Go 后端 + Electron 主进程 + 渲染层）
> 相关代码：
> - `desktop/go-backend/health.go`（健康巡检）
> - `desktop/go-backend/connect.go` / `handlers.go` / `main.go`（连接流程、SSE、状态上报）
> - `desktop/main/index.ts`（主进程看门狗、通知）
> - `desktop/renderer/src/pages/Dashboard.tsx`（前端状态展示与重连协调）

---

## 1. 需求理解

你希望修复桌面端代理的「心跳/连接检测」机制，目标行为为：

1. **每 5 秒与服务器通信一次**，确认「本地 → 节点 → 服务端」链路真的活着；
2. 通信失败时，**先判断是不是网络问题**：
   - **是网络问题** → 报告日志 + 弹窗提醒；
   - **网络正常** → 说明是客户端/隧道掉了 → **自动连接**；
3. 自动连接时**等待连接成功**，**30 秒仍未成功 → 弹窗提示**；
4. 检测判据围绕「**自己的客户端在不在**」（本地进程 + 本地端口），不引入额外的心跳保活机制。

### 1.1 需求假设（待你确认，见第 7 节）

| # | 假设 | 默认取值 |
|---|------|---------|
| H1 | 「去掉心跳」的改动范围 | 仅 desktop 组件内的检测机制（health.go 巡检设计）；**不动** aldux-proxy-client 隧道心跳（pkg/tunnel 伪装心跳、smux keepalive），也**不动** SSE 心跳注释帧（handlers.go 15s，仅保活本地推送用） |
| H2 | 「和服务器通信」的探测方式 | HTTP 模式走代理链路探测（验证整条隧道）；SOCKS5 模式做「进程 + 端口 + 服务器直连可达性」验证（无法走代理验证隧道，属协议限制） |
| H3 | 30 秒重连失败弹窗之后 | 停止自动重连，等用户手动操作（不无限后台重试） |
| H4 | 网络问题时的动作 | 只记日志 + 弹窗提醒，不自动重连（网络恢复后由用户手动重连） |
| H5 | 「弹窗」的形态 | 系统通知（Notification）+ 界面顶部提示（toast），沿用现有交互；如需模态对话框请说明 |

---

## 2. 现状梳理（已读代码）

### 2.1 现有检测机制（go-backend/health.go）

- 每 **5 秒**（`healthInterval`）巡检一次（`startHealthMonitor` → `tick`）；
- 三层检查：**进程存活 → 本地端口监听 → 穿透探测**；
- **穿透探测**：仅 HTTP 模式可用，每 **6 个巡检周期 ≈ 30 秒**一次（`healthProbeEveryNTicks = 6`），通过本地 HTTP 代理 GET `{managerURL}/api/health`（`probeThroughProxy`）；
- 判定阈值：端口/进程异常连续 **2 次**、穿透探测连续 **3 次** → `markDisconnected`（置断开、杀进程、SSE 广播 reason）；
- SOCKS5 模式**完全没有**服务器通信检测（只查进程/端口）。

### 2.2 现有断开后的动作（跨三层）

- Go 后端：置 `isConnected=false`、记录 reason、`addLog(ERROR)`、`broadcastStatus()`、kill 客户端进程；
- 主进程（index.ts）：每 15 秒轮询 `/api/status` 兜底（`startBackendWatchdog`），后端说断而主进程认为连着 → 系统通知 + `tunnel-lost` 事件；
- 渲染层（Dashboard.tsx）：SSE 收到 `status` 断开事件 → toast + 系统通知 + **前端指数退避自动重连**（2s→4s→…→30s 上限，**无限重试**，直到成功或用户取消）；另有 5 秒轮询兜底、睡眠唤醒重连。

### 2.3 现存问题（与你的诉求对应）

| # | 问题 | 代码依据 |
|---|------|---------|
| 1 | **发现掉线慢**：服务器探测 30 秒才一次，链路断了最坏要等 3 次 ≈ 90 秒才判断开 | `healthProbeEveryNTicks = 6`、`healthProbeFailureThreshold = 3` |
| 2 | **不区分原因**：断网时也提示「代理连接已中断」，误导用户；无法区分「网络问题」和「客户端/隧道掉线」 | `markDisconnected` 单一 reason |
| 3 | **不会自动重连**：后端只置状态+杀进程；重连全靠前端 SSE 驱动，窗口最小化/渲染层被节流时不可靠 | `reapOnExit` / `markDisconnected` 无重连；`scheduleAutoReconnect` 在前端 |
| 4 | **SOCKS5 无服务器检测** | `!isSOCKS5(snap.proxyType)` 条件 |
| 5 | **重连无 30 秒上限提示**：前端无限退避重试，没有「30 秒未成功 → 弹窗提示」的行为 | `scheduleAutoReconnect` 无限循环 |

---

## 3. 改造方案（目标设计）

### 3.1 总体状态机

```
                ┌──────────────────────────────┐
                │      每 5 秒巡检 (Go 后端)     │
                │  ① 自己的客户端在不在？         │
                │     (进程存活 + 本地端口监听)    │
                │  ② 与服务器通信一次             │
                │     (HTTP: 走代理 GET /api/health)
                │     (SOCKS5: 直连服务器可达性)   │
                └──────────────┬───────────────┘
                   均正常       │   任一异常(连续2次)
                    ┌──────────▼──────────┐
                    │    判定连接异常        │
                    │  kill 残留客户端进程   │
                    │  SSE 上报断开(reason) │
                    └──────────┬──────────┘
                               ▼
                   ┌─────────────────────┐
                   │ 网络判断（直连服务器） │
                   │ DNS 解析 + TCP/HTTP  │
                   │ GET /api/health      │
                   │ (不走代理, 各≤5s)     │
                   └──────┬──────────┬───┘
               直连失败     │          │ 直连成功
                (网络问题)  │          │ (客户端/隧道掉线)
                   ┌───────▼──┐    ┌──▼───────────────┐
                   │ 记日志ERROR│    │ 自动重连(Go 后端)  │
                   │ 弹窗:网络异常│    │ 复用连接流程       │
                   │ 不自动重连  │    │ 等待成功 ≤30s     │
                   └──────────┘    │ 成功→恢复连接+通知UI│
                                   │ 30s未成功→记日志    │
                                   │ +弹窗「重连失败」   │
                                   │ →停止, 等用户手动    │
                                   └───────────────────┘
```

### 3.2 Go 后端改造（核心）

**① 巡检统一为 5 秒完整探测（health.go + main.go）**

- `healthProbeEveryNTicks`：6 → **1**，即每个巡检周期（5s）都执行一次与服务器的通信探测；
- 探测失败连续阈值：统一为 **2 次**（≈10s 判定断开，保留防抖，避免单次抖动误报）；
- HTTP 模式：保留现有 `probeThroughProxy`（走代理验证整条链路）；
- SOCKS5 模式：新增对 `{managerURL}/api/health` 的**直连探测**（不走代理），作为「服务器是否可达」的判据（隧道本身无法经 SOCKS5 探测，属协议限制，见 H2）。

**② 新增网络判断（health.go 或新文件 network_check.go）**

- 新增 `diagnoseNetwork(managerURL)`：DNS 解析域名 + 直连 HTTP GET `/api/health`（各 5s 超时，复用现有 `probeDialTimeout/probeHeaderTimeout` 思路）；
- 返回分类结果：
  - `直连失败` → **网络问题**（kind=network）；
  - `直连成功` → **客户端/隧道掉线**（kind=client）。

**③ 断开分类上报（main.go / handlers.go）**

- `StatusResponse` / `statusPayload` 扩展字段：
  - `kind: "network" | "client" | ""`（断开原因分类，供前端分流弹窗文案）；
  - `reconnecting: bool`（后端是否正在自动重连，供前端渲染「自动重连中」状态）；
- reason 文案按分类区分，例如：
  - network →「网络连接异常：无法访问服务器，请检查本地网络」；
  - client →「本地代理与节点之间的连接已中断（客户端/隧道掉线）」。

**④ 自动重连（新增 auto_reconnect.go）**

- **保存上次连接参数**：`confirmPortsReady` 成功时把完整连接参数（serverId/name/address/port/wsPath、socks/http 端口、proxyType、managerURL、token）存入 `lastConnParams`（新全局变量）；
- 触发条件：巡检判定异常且 `diagnoseNetwork` 直连成功（kind=client）时触发；
- 流程：kill 残留进程 → 检查端口空闲 → 复用 `prepareAndLaunch + watchStdout + waitForConnectResult`（与 `handleConnect` 同一套内部函数），等待成功，超时沿用 `connectTimeout = 30s`；
- 结果：
  - 成功 → 恢复 `isConnected`、保存新参数、`addLog(INFO)` + `broadcastStatus()`（前端显示已连接）；
  - 失败/超时 → `addLog(ERROR)` + SSE 上报断开（kind=client，reason=重连失败详情）→ 前端弹窗「自动重连失败」；**停止自动重连**（H3），等待用户手动操作；
- 防重入与互斥：
  - `reconnecting` 标志防止重复触发；
  - 自动重连全程持 `clientMutex` 与 `handleConnect` 串行（沿用现有锁语义）；
  - 用户手动发起连接/断开时取消自动重连（用户在 `handleConnect` / `handleDisconnect` 中置 `reconnecting=false`，后端在持有锁前检查该标志）；
  - 用户手动 `disconnect` 时，`terminateProcess` 会杀掉重连中的子进程，状态由 `reapOnExit` 清理，不会死锁（沿用现有行为）。

**⑤ 不做**（守住边界）

- 不改 `aldux-proxy-client` / `pkg/tunnel` / `pkg/mux` 的任何心跳配置；
- 不改 SSE 心跳注释帧（`sseHeartbeatInterval = 15s`，仅保活本地推送）；
- 不改系统代理管理、睡眠唤醒重连、流量/数据刷新、登录逻辑。

### 3.3 主进程改造（index.ts，轻量）

- `startBackendWatchdog`（15s 轮询兜底）逻辑保留，作为后端整体不可达时的最后防线；
- 通知文案按来源微调（网络问题 / 重连失败两条文案由渲染层触发，主进程 `show-notification` 通道复用）；
- 可选增强（H5）：如需模态对话框，增加 `dialog.showMessageBox` 分支，默认不启用。

### 3.4 渲染层改造（Dashboard.tsx）

- **SSE `status` 事件按 `kind` 分流**：
  - `kind=network` → toast + 系统通知「网络连接异常，请检查网络后重试」；**不**触发自动重连（H4）；
  - `kind=client` 且 `reconnecting=true` → UI 显示「自动重连中…」，不再由前端自行重试；
  - 后端上报重连失败（断开 + reason 含「重连失败」）→ toast + 系统通知「自动重连失败：30 秒内未能重新连接」；
- **移除前端 `scheduleAutoReconnect` 主动重连**（职责移交 Go 后端），保留「断开并停止重连」按钮与 `autoReconnecting` 展示状态（数据源改为 SSE 的 `reconnecting` 字段）；
- 5 秒轮询兜底同步按 `kind` 分流；
- 类型同步：`ConnectionStatus` / preload 类型补 `kind`、`reconnecting` 字段（如需要）。

### 3.5 参数汇总

| 参数 | 现值 | 目标值 | 位置 |
|------|------|--------|------|
| 巡检周期 `healthInterval` | 5s | 5s（不变） | main.go |
| 服务器探测周期 | 每 6 tick ≈30s | **每 tick = 5s** | health.go `healthProbeEveryNTicks=1` |
| 探测失败判定阈值 | 3 次 | **2 次** | health.go `healthProbeFailureThreshold=2` |
| 端口/进程失败阈值 | 2 次 | 2 次（不变） | health.go |
| 网络直连探测超时 | —（新增） | DNS ≤5s + HTTP ≤5s | health.go 新增 |
| 自动重连等待超时 | 30s（连接流程已有） | 30s（复用 `connectTimeout`） | main.go 不变 |
| 重连失败后行为 | 无限重试 | **停止，等用户手动** | auto_reconnect.go |

---

## 4. 逐文件改动清单（供实施阶段照做）

| 文件 | 改动 |
|------|------|
| `go-backend/health.go` | 探测周期 6→1 tick；失败阈值 3→2；新增 `diagnoseNetwork`（直连探测）；`markDisconnected` 按网络判断分类 kind；触发自动重连（仅 kind=client） |
| `go-backend/main.go` | 新增 `lastConnParams` 全局变量与 `reconnecting` 标志；`StatusResponse`/`statusPayload` 扩展 `kind`、`reconnecting` 字段；新增直连探测超时常量 |
| `go-backend/connect.go` | `confirmPortsReady` 成功后保存 `lastConnParams`；抽出可复用的「连接执行函数」（`handleConnect` 与自动重连共用） |
| `go-backend/auto_reconnect.go`（新） | 自动重连状态机：防重入、串行、30s 超时停止、结果上报 |
| `go-backend/handlers_test.go` / `health_test.go` / 新增测试 | 见第 5 节 |
| `main/index.ts` | 通知文案微调；（可选）模态对话框分支 |
| `renderer/src/pages/Dashboard.tsx` | SSE/轮询按 kind 分流；移除前端主动重连，改用后端 `reconnecting` 状态；重连失败/网络异常弹窗 |
| `renderer/src/types/index.ts` 等 | 类型字段同步 |

---

## 5. 测试与验证

### 5.1 单元测试（go test ./...）

- `diagnoseNetwork`：DNS 失败 / TCP 失败 / HTTP 失败 / 成功 四类场景（对网络函数做可注入的接口抽象，便于 mock）；
- 断开分类：kind=network vs kind=client 的 reason/字段断言；
- 自动重连状态机：成功恢复、30s 超时停止、失败停止、与用户手动连接/断开互斥（防重入）；
- 探测周期：`healthProbeEveryNTicks=1` 时每次 tick 都触发服务器探测（用可注入探测函数计数）；
- 现有用例保持全绿。

### 5.2 手动验证场景（dev 构建后）

| 场景 | 预期 |
|------|------|
| 断开 Wi-Fi | 10s 内判「网络问题」，日志 ERROR + 弹窗「网络连接异常」，不自动重连 |
| 恢复 Wi-Fi | 状态正常；可手动重连成功 |
| 服务器侧断开隧道（客户端进程仍在） | 10s 内判「客户端/隧道掉线」，自动重连；重连成功 → UI 恢复已连接 |
| 重连持续失败（如 token 失效/服务器不可用） | 30s 后弹窗「自动重连失败」，停止重试，用户可手动操作 |
| kill 客户端进程 | 判「客户端/隧道掉线」，自动重连恢复 |
| 重连期间用户手动断开 | 自动重连让位，不冲突、不死锁 |

### 5.3 构建/回归命令

```bash
cd desktop/go-backend && go test ./... && go vet ./...
cd desktop && npm run build   # 前端 + 主进程编译
```

---

## 6. 实施步骤（确认后按序执行，每步验证后再下一步）

1. Go 后端：参数与状态扩展（main.go、handlers.go）；
2. Go 后端：巡检改造 + 网络判断（health.go）；
3. Go 后端：连接参数保存 + 连接执行函数复用（connect.go）；
4. Go 后端：自动重连状态机（auto_reconnect.go）；
5. Go 后端：单元测试补齐，`go test ./...` 全绿；
6. 主进程：通知文案微调（index.ts）；
7. 渲染层：SSE/轮询分流 + 重连状态展示 + 弹窗（Dashboard.tsx）；
8. 前端类型同步 + `npm run build` 通过；
9. 手动验证 5.2 全部场景；
10. 交付变更说明。

---

## 7. 待确认项（请逐条确认，或提出修改）

1. **H1 范围**：确认改动范围仅限 desktop 组件，「去掉心跳」指简化桌面端检测机制（改为 5s 完整探测 + 只围绕客户端在不在），**不**动 aldux-proxy-client 隧道心跳 / SSE 心跳？
2. **H2 探测方式**：确认 HTTP 走代理探测、SOCKS5 做「进程+端口+服务器直连可达性」验证（SOCKS5 无法验证隧道）？
3. **H3 超时行为**：确认自动重连 30 秒仍失败 → 弹窗后**停止重试**、等用户手动操作？
4. **H4 网络问题**：确认网络问题时只记日志 + 弹窗提醒，不自动重连？
5. **H5 弹窗形态**：确认沿用「系统通知 + 界面顶部提示」；是否需要模态对话框？

---

*本计划仅描述改动方案，尚未修改任何代码。经你确认后按第 6 节执行。*
