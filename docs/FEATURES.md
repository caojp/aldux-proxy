# Aldux Proxy 功能清单

> 最后更新: 2026-10-22（P0/P1/P2 批次 + 连接检测改造 + web-admin 补齐 + client-harmony 后修订）
> 修订原则: **以代码为准**。历史版本（2026-09-07）声称"全部完成、暂无待开发"与实际代码存在 25+ 处差异，详见《全项目功能盘点-未完成清单.md》。
> 状态说明: ✅ 已实现 | ⚠️ 部分实现 | ❌ 未实现 | ⏳ 待拍板/待排期
> 批次实施记录: [P0](P0批次实施记录-20261018.md) / [P1](P1批次实施记录-20261018.md) / [P2](P2批次实施记录-20261018.md) / [P3](P3批次实施记录-20261022.md)
> 10-19 增量（web-admin 补齐/滑块加固/主题切换等）: [desktop-连接检测改造-实施记录.md §6-§12](desktop-连接检测改造-实施记录.md)

---

## 一、桌面客户端 (desktop/)

### 1.1 用户认证

| 功能 | 状态 | 实现位置 | 说明 |
|------|------|----------|------|
| 用户登录 | ✅ | Login.tsx + Manager API `/api/v1/auth/login` | 支持滑块验证码 + TOTP；请求带 `client:"desktop"` 标记来源 |
| 登录来源/角色校验 | ✅ | manager login.go `checkAdminWebAccess`（10-19 改造）| 普通用户仅可登录桌面客户端；web 管理端要求 `role==admin`，否则 403 |
| 滑块验证码 | ✅ | Login.tsx | 登录前滑块验证；**服务端 token 已做 HMAC 签名 + 一次性消费加固**（10-19，见下） |
| 记住密码 | ✅ | Login.tsx + 主进程 safeStorage（P0 改造） | **密码经 OS 钥匙串加密存储**（密文 `enc:v1:` 前缀）；Linux 无钥匙串回退明文并告警 |
| 自动登录 | ✅ | Login.tsx `useEffect` | autoLogin && username && password 时自动登录 |
| 登出 | ✅ | store/index.ts logout() | 主进程统一先断开代理再清状态（prepare-logout） |
| Token 刷新 | ⚠️ | api.ts `getRefreshedToken` | 按需刷新；"定时"刷新为部分实现（盘点确认） |
| 修改密码 | ✅ | Settings.tsx + Manager API `/api/v1/user/password` | 需旧密码+新密码 |
| 管理员重置密码 | ✅ | web-admin Users.tsx + `PUT /api/v1/users/{id}` | 管理员重置不校验旧密码（B2-①，10-19）|

### 1.2 代理连接（含连接检测改造）

| 功能 | 状态 | 实现位置 | 说明 |
|------|------|----------|------|
| 节点列表 | ✅ | Dashboard.tsx | 从管理服务器获取 |
| 连接/断开代理 | ✅ | 主进程 backend + Dashboard | 含系统代理联动 |
| 5 秒心跳巡检 | ✅ | go-backend（health/auto_reconnect） | 每 5s 与本地代理通信；失败先判网络问题（日志+弹窗）→ 网络通则自动重连，30s 失败弹窗 |
| 睡眠唤醒自动重连 | ✅ | 主进程 powerMonitor + Dashboard | 恢复后自动重连 |
| 连接日志 | ✅ | go-backend `/api/logs` + Dashboard | 级别过滤 + 关键词搜索（P0 改造）|
| 日志导出 | ✅ | Dashboard「导出」+ 主进程 save dialog（P2 改造）| 导出为 txt 并提示路径 |
| 清空日志 | ✅ | go-backend `/api/logs/clear` | |
| 节点延迟测速 | ✅ | 主进程 TCP 计时 + Dashboard（P2 改造）| 3 次取均值，超时标不可达；支持一键连接最快节点 |
| 系统代理设置 | ✅ | main/index.ts + preload.ts | IPC 调用 |
| 自动连接/首选节点 | ✅ | Dashboard 自动连接 + Settings | 登录后自动连首选节点 |

### 1.3 实时推送

| 功能 | 状态 | 实现位置 | 说明 |
|------|------|----------|------|
| SSE/轮询分流 | ✅ | go-backend `/api/events` + Dashboard | 连接状态下 SSE 实时推送；断开时降级轮询（连接检测改造）|

### 1.4 设置与行为

| 功能 | 状态 | 实现位置 | 说明 |
|------|------|----------|------|
| 用户偏好设置 | ✅ | Settings.tsx + `/api/v1/user/preferences` | |
| 后端/代理端口配置 | ✅ | Settings.tsx | |
| 关闭到托盘 | ✅ | store + 主进程 | |
| 窗口置顶 | ✅ | Settings 开关 + IPC `set-always-on-top`（P1 改造）| 即时生效，重启恢复默认 |
| 开机自启 | ✅ | Settings 开关 + `setLoginItemSettings`（P1 改造）| OS 持久化 |
| 托盘快捷操作 | ✅ | 托盘菜单「连接/断开」（P1 改造）| 事件交渲染层执行，按连接状态切换 |
| 网络诊断工具 | ✅ | main/index.ts + NetworkDiagnoseModal.tsx | |
| 自动更新 | ✅ | auto-updater.ts + Settings「软件更新」（P2 改造）| 检查/下载进度/重启安装 + 静默自动下载开关 |

### 1.5 其他

| 功能 | 状态 | 说明 |
|------|------|------|
| 系统托盘 | ✅ | 图标 + 菜单（显示窗口/状态/连接断开/退出）|
| 关于页面 | ✅ | About.tsx |

---

## 二、管理后台服务 (manager/)

### 2.1 认证与安全（P0/P1 改造后）

| 功能 | 状态 | 说明 |
|------|------|------|
| 用户登录/验证/改密 | ✅ | POST `/api/v1/auth/login`、GET `/api/v1/auth/verify`、POST `/api/v1/user/password`；登录按来源校验角色（web 仅 admin，desktop 放行）|
| 滑块验证码 | ✅ | GET/POST `/api/v1/captcha/*` | **10-19 加固：** HMAC 签名（进程级随机密钥）+ 一次性消费，伪造/复用 token 均拒绝 |
| TOTP 双因素 | ✅ | 4 个端点 + totp_service |
| JWT（HS256/RS256） | ✅ | **P0 改造：支持 RS256**（`JWT_RSA_PRIVATE_KEY_FILE`）；部署切换后存量 Token 失效需重新登录；密钥长度 ≥32 强制 |
| 登录失败锁定 | ✅ | 临时/永久锁定，次数可配置（P1 热加载可改）|
| Token 黑名单 | ✅ | blacklist_repository |
| API 限流 | ✅ | 中间件 + `/api/v1/admin/rate-limit/*` |
| 审计日志 | ✅ | audit_service + `/api/v1/logs/audit` |
| 监控指标 | ✅ | `/metrics` + metrics_service |
| CSRF 保护 | ✅ | **P0 改造：默认 log-only**，`ALDUX_CSRF_ENFORCE=1` 时 403 阻断 |
| 数据库连接池 | ✅ | **P0 改造：** 100 连接/25 空闲/1h 生命周期/30m 空闲超时 |
| 到期提醒邮件 | ✅ | **P1 改造：** SMTP 配置 + 每日 02:00 扫描，`expiry_reminder_days` 可配（默认 7）|
| 配置热加载 | ✅ | **P1 改造：** POST `/api/v1/admin/config/reload`（登录锁定策略热更，其余项标 restartRequired）|
| 日志保留清理 | ✅ | **10-19 改造：** 每日 03:00 清理——错误/登录日志保留 90 天、审计日志保留 180 天（`CleanupOld`）|

### 2.2 管理 API

| 功能 | 状态 | 路由 |
|------|------|------|
| 仪表盘统计 | ✅ | GET `/api/v1/admin/dashboard` | **10-19：** 返回真实 `traffic_trend`（近 7 天）与 `recent_logins`（最近 8 条）|
| 用户管理 | ✅ | `/api/v1/admin/users/*` | 支持角色（admin/普通用户）+ 管理员重置密码 |
| 节点管理 | ✅ | `/api/v1/admin/nodes/*` | |
| 用户偏好 | ✅ | GET/POST `/api/v1/user/preferences` | |
| 连接日志 | ✅ | GET `/api/v1/admin/logs` | |
| 错误/审计日志检索 | ✅ | **10-19：** `List`/`Query` 增加 `keyword` 后端检索（message/username/node_id 等 LIKE）|
| 系统配置 | ✅ | GET/POST `/api/v1/admin/config` + POST `/api/v1/admin/config/reload`（热加载）|
| 健康检查 | ✅ | GET `/api/health` | |

### 2.3 gRPC 服务

| 功能 | 状态 | 说明 |
|------|------|------|
| 节点注册/心跳/流量上报/在线用户 | ✅ | Node ↔ Manager gRPC（强制 TLS/mTLS）|
| 节点熔断 | ✅ | **P1 改造：** 每节点熔断器（阈值 5 / 恢复 30s），推送失败开路跳过 |

---

## 三、节点服务 (node/)

| 功能 | 状态 | 说明 |
|------|------|------|
| WebSocket 服务 + 心跳 | ✅ | gorilla/websocket + ping/pong |
| gRPC 客户端 | ✅ | 注册/心跳/流量上报 |
| 多路复用 | ✅ | smux（pkg/mux）|
| 加密隧道 | ✅ | pkg/tunnel |
| 流量统计 | ✅ | 上报到 Manager（配额判定权威）|
| 会话管理 | ✅ | 在线会话 + 每用户连接数限制（默认 10）|
| ACL/限流 | ✅ | **口径（P2 对齐）：** Manager 配额判定（权威）+ node 本地执行——全局连接数上限（默认 1000，超限 429）+ 心跳期复核超额/停用/过期即断开 |

---

## 四、客户端核心 (client/)

| 功能 | 状态 | 说明 |
|------|------|------|
| SOCKS5/HTTP 代理 | ✅ | 混合代理双端口 |
| WebSocket 连接 + 多路复用 + 加密 | ✅ | pkg/tunnel + pkg/mux |
| 配置加载 | ✅ | YAML |

---

## 五、公共库 (pkg/)

| 模块 | 状态 | 说明 |
|------|------|------|
| auth / config / crypto / kex / logger / mux / proto / proxy | ✅ | 均有生产引用 |
| utils（EmailNotifier / CircuitBreaker） | ✅ | **P1 改造：** 邮件通知接入到期提醒；熔断器接入节点推送 |
| security（certpin） | ✅ | **2026-10-18 接入：** 证书钉扎已在 client CLI 生效（`tls.require_pin` + `pin_cert_fingerprints`）|
| tunnel | ⚠️ | 加密隧道本体已接入；utls / keyrotation 已**标记废弃**（零引用，见下）|
| proxy（autoupdate） | ✅ | **P2 改造：** 静默模式 + 保留备份 + Rollback() 回滚；增量差分包待服务端支持 |

### 孤儿模块决策（2026-10-18 已拍板）

| 模块 | 功能 | 决策 | 说明 |
|------|------|------|------|
| certpin（证书钉扎） | 校验服务器证书指纹防中间人 | ✅ **接入** | client CLI 已生效；移动端暂未启用（预留）|
| utls（TLS 指纹伪装） | 模拟浏览器 TLS 指纹抗封锁 | 🗑️ **标记废弃** | 无强审查网络需求；文件保留可逆 |
| keyrotation（密钥轮换） | 定期更换会话密钥 | 🗑️ **标记废弃** | 已有 ECDHE 每会话独立密钥（前向保密）；文件保留可逆 |
| email_notifier | 邮件通知 | ✅ 已接入（P1-3）| — |
| autoupdate | 自动更新 | ✅ 已接入并补齐（P2-4）| — |

---

## 六、移动端（P3 补录）

| 组件 | 技术栈 | 现状 |
|------|--------|------|
| flutter_app | Flutter 前端 | 登录/主页/节点/统计/设置 5 屏 + VPN 状态组件 |
| mobile_core | Go 核心（core.go/vpn.go/types.go，复用 pkg/mux、pkg/proxy/relay）| Android VPN Service（AlduxVpnService.kt / VpnManager.kt）|
| build-android.ps1 | 构建脚本 | android 目录有构建痕迹，已具雏形 |

> iOS 未开发；README 目录图已补录（见 docs/README）。

## 六·B、HarmonyOS 客户端（client-harmony/，2026-10-22 新增）

| 项 | 说明 |
|----|------|
| 平台 | 纯血 HarmonyOS NEXT（API 12+ / HarmonyOS 5.0），独立工程，不依赖 desktop 代码 |
| 页面 | Login / Dashboard / Nodes / Logs / Settings 5 屏 + dark/light 双配色 |
| 协议 | `wss` 骨架已通（webSocket 待真机联调）；`kcp` / `tls-mix` 接口预留，自动降级 wss → kcp → tls-mix |
| 原生能力 | 权限已声明（网络/VPN/后台/通知）；VpnService 接管全局流量 → socks（待实现）|
| 状态 | **骨架已通（DevEco 可编译）**；SSE 对齐、Tunnel 真机联调、滑块/TOTP 对接待做（见 client-harmony/README.md 联调清单）|

---

## 七、管理面板 web-admin/（P3 补录 + 10-19 补齐）

| 项 | 说明 |
|----|------|
| 技术栈 | React 18 + Vite + react-router 7 + recharts + zustand |
| 页面 | 13 个：登录、首页、仪表盘、用户、节点、会话、限流配置、安全配置、审计日志、错误日志、通知、个人资料、TOTP 设置 |
| 登录 | 滑块验证改为**弹窗模式**（点击 → 安全验证弹窗 → 滑动，与桌面客户端交互一致，10-19）|
| 角色体系 | 登录带 `client:'web'`，前端二次校验 `role==='admin'`；用户管理含「类型」列（管理员/普通用户）|
| 用户管理 | 支持管理员重置密码（B2-①）|
| 仪表盘 | 流量趋势（近 7 天真实数据）+ 最近登录（真实 login_logs，B2-②③）|
| 日志检索 | 审计/错误日志关键字后端检索（B2-④）|
| 主题切换 | dark/light 双主题（CSS 变量化 + 顶栏切换按钮 + localStorage 持久化，10-19）|
| 现状 | 已成型并部署线上（`http://www.aldus.cn:8090/`）；流量单位/节点在线状态等 BUG 已修复 |

---

## 八、待开发 / 遗留（截至 2026-10-22）

| # | 项 | 归属 | 说明 |
|---|----|------|------|
| 1 | ~~孤儿模块决策~~ | pkg | ✅ 已拍板：certpin 接入 client、utls/keyrotation 标记废弃、autoupdate/email_notifier 已接入 |
| 2 | 增量/差分更新 | 全项目 | 依赖服务端生成差分包（本地分支已预留 `.patch` 分支）|
| 3 | E2E 功能/集成/性能测试 | 全项目 | 见 E2E-TEST.md 测试缺口；真实环境已覆盖连接检测/流量链路/web-admin 主要流程 |
| 4 | 桌面剩余真实环境场景 3/4/6 | desktop | 服务端断隧道、重连 30s 失败弹窗、重连期间手动断开（逻辑已单测，GUI 场景待测）|
| 5 | 混淆高级能力（Level/协议伪装）| pkg | README 自认"规划中" |
| 6 | HarmonyOS 客户端真机联调 | client-harmony | SSE 对齐、Tunnel wss 真机、VpnService 接管、滑块/TOTP 对接（见联调清单）|

## 九、文档索引

- 盘点基线（25+ 差异明细）：`docs/全项目功能盘点-未完成清单.md`
- 批次实施记录：`docs/P0批次实施记录-20261018.md`、`docs/P1批次实施记录-20261018.md`、`docs/P2批次实施记录-20261018.md`、`docs/P3批次实施记录-20261022.md`
- 桌面专项盘点：`docs/desktop-功能盘点-未完成清单.md`
- 连接检测改造（含 10-19 web-admin 补齐 §6-§12）：`docs/desktop-连接检测改造-实施记录.md`
- 真实环境回归：`docs/真实环境回归记录-20261018.md`
- 技术文档：`docs/README.md`、`docs/API.md`、`docs/PROTOCOL.md`
- HarmonyOS 客户端：`client-harmony/README.md`
