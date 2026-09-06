# Aldux Proxy 桌面客户端

基于 Electron + React + Go 的跨平台代理客户端，支持 Windows、macOS、Linux。

## 功能特性

- 用户登录认证（支持滑块验证）
- 服务器节点选择
- 一键连接/断开代理
- 实时流量统计（SSE 实时推送）
- 连接日志查看
- 密码修改功能（调用远程 Manager API `/api/v1/user/password`）
- 网络配置设置（SOCKS5 / HTTP / 后端 API 端口均可配置）
- 用户偏好设置（记住密码 / 自动登录 / 自动连接 / 首选节点）
- 自动更新检查（基于 electron-updater，支持检查 / 下载进度 / 安装重启）
- 系统托盘支持
- 深色科技风格 UI
- 内置网络诊断工具

## 技术栈

| 层 | 技术 | 说明 |
|---|---|---|
| 渲染进程（UI） | React 18 + TypeScript 5 | Vite 5 构建，React Router 6 路由 |
| 样式 | TailwindCSS 3 | 原子化 CSS，深色主题 |
| 状态管理 | Zustand 4 | 轻量全局状态 |
| 主进程 | Electron 28 + TypeScript | 窗口/托盘/系统代理/子进程管理 |
| 预加载脚本 | contextBridge | 安全暴露 Node 能力给渲染层 |
| 后端 API | Go 1.21+ | HTTP API，默认 `127.0.0.1:18080` |
| 代理客户端 | Go 1.21+ | SOCKS5/HTTP 代理通道 |
| 打包工具 | electron-builder | NSIS / DMG / AppImage |
| 图标库 | Lucide React | SVG 图标 |

## 项目结构

```
desktop/
├── main/                        # Electron 主进程（TypeScript）
│   ├── index.ts                 # 主进程入口
│   └── preload.ts               # 预加载脚本
├── renderer/                    # React 渲染进程
│   ├── src/
│   │   ├── pages/               # 页面（Login/Dashboard/Settings/About）
│   │   ├── components/          # 通用组件
│   │   ├── store/               # Zustand 状态管理
│   │   ├── types/               # 类型定义
│   │   ├── utils/               # 工具函数（api.ts 等）
│   │   ├── main.tsx
│   │   └── index.css
│   ├── public/                  # 静态资源（图标）
│   └── index.html
├── go-backend/                  # Go 后端服务源码
│   └── main.go
├── scripts/                     # 构建/测试脚本
│   ├── build.sh                 # 跨平台构建脚本（macOS/Linux）
│   ├── build.ps1                # Windows 构建脚本（PowerShell）
│   ├── test-backend.ps1         # 后端 API 测试脚本
│   └── icon-gen/                # 图标生成工具（Python）
├── build/                       # 构建配置
│   └── icon.ico
├── package.json
├── tsconfig.json
├── tsconfig.main.json
├── tsconfig.node.json
├── vite.config.ts
├── tailwind.config.js
└── postcss.config.js
```

## 前置要求

| 工具 | 版本 | 说明 |
|---|---|---|
| Node.js | >= 18.0.0 | npm/npx 运行时 |
| Go | >= 1.21 | 编译后端 API 与代理客户端 |
| npm | >= 9 | 随 Node.js 安装 |

## 开发模式

```bash
cd desktop
npm install
npm run electron:dev
```

启动 Vite 开发服务器（`http://localhost:5173`）+ Electron 主进程（自动打开 DevTools）。

## 构建生产版本

### macOS / Linux 终端

```bash
cd desktop

./scripts/build.sh mac      # 构建 macOS DMG
./scripts/build.sh win      # 构建 Windows NSIS 安装包
./scripts/build.sh linux    # 构建 Linux AppImage
./scripts/build.sh all      # 构建全部三平台
```

### Windows PowerShell

```powershell
cd desktop

.\scripts\build.ps1 win      # 构建 Windows NSIS
.\scripts\build.ps1 mac      # 交叉构建 macOS
.\scripts\build.ps1 linux    # 交叉构建 Linux
.\scripts\build.ps1 all      # 构建全部
```

### npm 快捷命令

```bash
npm run build:win     # → ./scripts/build.sh win
npm run build:mac     # → ./scripts/build.sh mac
npm run build:linux   # → ./scripts/build.sh linux
npm run build:all     # → ./scripts/build.sh all
```

### 构建流程

每个平台的构建分 4 步：

1. **构建前端** — TypeScript 编译 + Vite 打包（renderer + main process）
2. **交叉编译 Go 二进制** — 按目标平台设置 `GOOS`/`GOARCH`，输出正确的二进制名（`.exe` 或无后缀）
3. **electron-builder 打包** — 对应 `--win`/`--mac`/`--linux`，将 Go 二进制打包到 `extraResources/go-backend/`
4. **验证 + 清理**

### 产物位置

```
desktop/release/
├── mac-arm64/
│   └── Aldux Proxy.app          # macOS 应用包
├── win-unpacked/
│   └── Aldux Proxy.exe          # Windows 便携版
├── Aldux Proxy Setup 1.0.0.exe  # Windows NSIS 安装包
└── Aldux Proxy-1.0.0.AppImage   # Linux AppImage
```

> 国内环境构建时，脚本自动设置 `ELECTRON_MIRROR` 和 `ELECTRON_BUILDER_BINARIES_MIRROR` 指向 npmmirror 加速下载。

## 本地端口配置

应用启动后监听 3 个本地端口，均可在「设置」页面修改：

| 端口 | 默认值 | 用途 | 修改后生效 |
|------|--------|------|-----------|
| SOCKS5 代理端口 | `7891` | 本机 SOCKS5 代理 | 立即生效（需重新连接） |
| HTTP 代理端口 | `7890` | 本机 HTTP 代理 | 立即生效（需重新连接） |
| 后端 API 端口 | `18080` | Electron ↔ Go 后端通信 | **需重启应用** |

### 修改后端 API 端口

Go 后端进程启动时绑定端口，运行中无法切换，修改后需重启应用：

1. 设置 → 网络设置 → 后端 API 端口 → 输入新端口
2. 点击「保存设置」
3. 右键托盘图标 → 「退出」
4. 重新启动应用
5. 验证：访问 `http://127.0.0.1:<新端口>/` 应返回响应

**持久化位置**：
- macOS: `~/Library/Application Support/aldux-proxy/config.json`
- Linux: `~/.config/aldux-proxy/config.json`
- Windows: `%APPDATA%\aldux-proxy\config.json`

### 命令行直接指定端口（调试用）

```bash
aldux-proxy-backend -port :18081    # 冒号前缀
aldux-proxy-backend -port 18081      # 仅端口号
aldux-proxy-backend                  # 默认 :18080
```

## 运行时架构

```
┌─────────────────────────────────────────────────────────────┐
│  Aldux Proxy (Electron 主进程)                               │
│  ┌─────────────────┐  ┌─────────────────────────────────┐  │
│  │  渲染进程 (React) │  │  主进程 (Node.js)                │  │
│  │  - Login         │  │  - 窗口/托盘管理                  │  │
│  │  - Dashboard     │←─│  - IPC 通信                       │  │
│  │  - Settings      │  │  - 系统代理配置                   │  │
│  │  - About         │  │  - 启动后端子进程                 │  │
│  └─────────────────┘  └─────────────────────────────────┘  │
└───────────────────────────────┬─────────────────────────────┘
                                │ spawn -port :18080
                                ▼
┌─────────────────────────────────────────────────────────────┐
│  aldux-proxy-backend (Go)                                   │
│  HTTP API: 127.0.0.1:18080                                  │
│  /api/connect, /api/status, /api/logs ...                  │
│  启动 aldux-proxy-client 作为子进程                          │
└───────────────────────────────┬─────────────────────────────┘
                                │ spawn
                                ▼
┌─────────────────────────────────────────────────────────────┐
│  aldux-proxy-client (Go)                                    │
│  SOCKS5 代理 (默认 :7891)                                    │
│  HTTP 代理 (默认 :7890)                                      │
│  通过 WebSocket 连接远程节点服务器                           │
└─────────────────────────────────────────────────────────────┘
```

## API 接口

Go 后端 HTTP API（默认 `127.0.0.1:18080`）：

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/connect` | 连接代理服务器 |
| POST | `/api/disconnect` | 断开代理连接 |
| GET | `/api/status` | 获取连接状态 |
| GET | `/api/logs` | 获取连接日志 |
| POST | `/api/logs/clear` | 清空日志 |
| GET | `/api/token` | 获取当前 token |
| GET | `/api/events` | **SSE 实时推送**（连接状态变更 + 新增日志，替代轮询） |

> **注意**：修改密码、用户偏好设置等用户相关接口不经过本地 Go 后端，而是直接调用远程 Manager API：
> - 修改密码：`POST {managerApiUrl}/api/v1/user/password`
> - 获取/更新偏好：`GET/POST {managerApiUrl}/api/v1/user/preferences`

## 用户偏好设置

客户端通过「设置」页面管理用户偏好，偏好数据同时持久化到本地 `config.json` 和远程 Manager 服务器。

| 偏好项 | 说明 | 实现位置 |
|--------|------|----------|
| 记住密码 | 勾选后将用户名/密码保存到本地 `localStorage`，下次启动自动填充 | `Login.tsx` + `store/index.ts` |
| 自动登录 | 勾选后启动时自动调用登录接口（跳过滑块验证） | `Login.tsx` `useEffect` |
| 自动连接 | 勾选后登录成功并加载节点列表后，自动连接到首选节点 | `Dashboard.tsx` 自动连接 `useEffect` |
| 首选节点 | 选择特定节点作为默认连接目标，登录后自动选中 | `Settings.tsx` 保存 + `Dashboard.tsx` 加载 |

**数据流**：
1. 用户在「设置」页面勾选偏好 → `updateUserPreferences()` 上传到 Manager
2. 登录进入 Dashboard 后 → `getUserPreferences()` 拉取偏好并写入本地 `config`
3. `config.selectedServer` 被设置为 `preferred_node` → 节点选择逻辑自动选中该节点
4. 若 `config.autoConnect` 为 `true` → 自动触发 `handleConnect(preferredNode)`

## 自动更新

基于 [`electron-updater`](https://www.electron.build/auto-update) 实现，采用 **generic（静态文件服务器）** 发布模式。

### 更新流程

```
┌──────────────┐   1. 点击「检查更新」      ┌────────────────────┐
│  About 页面  │ ─────────────────────────▶ │  main/auto-updater │
│  (React UI)  │   ipc: updater:check      │  autoUpdater       │
└──────┬───────┘                            └─────────┬──────────┘
       │                                              │
       │  3. webContents.send('updater:event', ...)   │ 2. 请求 {UPDATE_SERVER_URL}/latest*.yml
       │  ◀───────────────────────────────────────────┘   比对版本号
       │
       ▼
  状态机：
  idle → checking → available → downloading → downloaded → 安装重启
                → not-available
                → error
```

**关键设计**：
- 主进程独占 `autoUpdater`，通过 `webContents.send` 把事件推给渲染进程
- 渲染进程只负责展示与触发，不直接触碰 updater
- `autoDownload = false`：用户确认后才开始下载，便于展示进度
- `autoInstallOnAppQuit = true`：下载完成后退出应用时自动安装

### 客户端操作（用户侧）

1. 打开「关于」页面
2. 点击「检查更新」按钮
3. 若有新版本：显示版本号与更新说明 → 点击「下载更新」
4. 下载过程中显示进度条与速度
5. 下载完成后点击「安装并重启」，应用自动退出并安装新版本

### 发布新版本（开发者侧）

#### 第一步：修改版本号

编辑 `desktop/package.json`：

```json
{
  "version": "1.0.1"   // 从 1.0.0 升到 1.0.1
}
```

#### 第二步：配置更新服务器地址

发布地址通过环境变量 `UPDATE_SERVER_URL` 传入（不要把地址写死在 package.json 里）：

```bash
# macOS / Linux
export UPDATE_SERVER_URL="https://aldux-proxy.com/updates"

# Windows PowerShell
$env:UPDATE_SERVER_URL="https://aldux-proxy.com/updates"
```

> 该地址指向一个存放安装包与 `latest*.yml` 的静态文件目录，electron-updater 会去该目录拉取元数据。

#### 第三步：构建并发布

```bash
cd desktop

# 方式 A：构建并自动上传（需配置支持的 provider，如 S3/GitHub）
npx electron-builder --win --publish always

# 方式 B：本地构建后手动上传（推荐先用这种）
npx electron-builder --win --publish never
# 然后把 release/ 下的产物手动上传到 UPDATE_SERVER_URL 目录
```

`scripts/build.sh` 默认使用 `--publish never`，如需发布可修改脚本或直接用上面的命令。

#### 第四步：上传产物到更新服务器

构建会生成安装包 + 对应平台的更新元数据文件，**两者必须一起上传**到 `UPDATE_SERVER_URL` 指向的目录：

| 平台 | 安装包 | 元数据文件 | 说明 |
|------|--------|-----------|------|
| Windows | `Aldux Proxy Setup 1.0.1.exe` | `latest.yml` | NSIS 安装包 |
| macOS | `Aldux-Proxy-1.0.1.dmg` | `latest-mac.yml` | DMG 镜像 |
| Linux | `Aldux Proxy-1.0.1.AppImage` | `latest-linux.yml` | AppImage |

> `electron-builder` 会自动生成 `latest*.yml`，无需手动编写。元数据文件里记录了版本号、安装包文件名、SHA512 校验值，electron-updater 据此判断是否有更新并校验下载完整性。

#### 第五步：客户端验证

旧版本客户端打开「关于」→「检查更新」，应能检测到 `1.0.1` 并完成下载安装。

### 开发环境测试

开发模式下（`npm run electron:dev`），electron-updater 读取项目根目录的 `dev-app-update.yml`：

```yaml
provider: generic
url: "https://aldux-proxy.com/updates"
```

> 开发模式下无法真正触发"有更新"（因为本地版本与服务器相同）。如需测试完整流程，可临时把 `dev-app-update.yml` 的 url 指向一个放有更高版本 `latest.yml` 的目录。

### 配置文件对照

| 文件 | 作用 | 何时使用 |
|------|------|---------|
| `package.json` `build.publish` | 声明 `provider: generic` + `url: ${UPDATE_SERVER_URL}` | electron-builder 打包时生成 `app-update.yml` |
| `dev-app-update.yml` | 开发模式更新源配置 | `npm run electron:dev` 时 |
| `app-update.yml`（打包后自动生成） | 生产模式更新源配置 | 打包后的应用运行时 |

### 注意事项

- **macOS 代码签名**：未签名的 DMG 自动更新可能被 Gatekeeper 拦截，建议配合 Apple Developer 证书签名并进行 notarization
- **增量更新**：electron-updater 全量下载安装包；如需差分更新可改用 `electron-updater` 的 differential download（需配置 blockmap）
- **回滚**：`allowDowngrade = false`，不支持降级；如需回滚需用户手动安装旧版本
- **发布目录结构**：所有平台的安装包和 yml 可放在同一个目录，electron-updater 会按平台自动读取对应的 `latest*.yml`

### 相关代码

| 文件 | 作用 |
|------|------|
| [main/auto-updater.ts](main/auto-updater.ts) | autoUpdater 初始化、事件监听、IPC handler |
| [main/preload.ts](main/preload.ts) | `checkForUpdate` / `downloadUpdate` / `installUpdate` / `onUpdaterEvent` |
| [renderer/src/pages/About.tsx](renderer/src/pages/About.tsx) | 更新 UI（状态机 + 进度条） |
| [package.json](package.json) | `build.publish` 配置 |
| [dev-app-update.yml](dev-app-update.yml) | 开发环境更新源 |

## 端口配置相关代码

| 文件 | 作用 |
|------|------|
| [main/index.ts](main/index.ts) | `loadBackendConfig` / `saveBackendConfig` / IPC |
| [main/preload.ts](main/preload.ts) | `getBackendPort` / `setBackendPort` |
| [go-backend/main.go](go-backend/main.go) | `-port` flag 解析 |
| [renderer/src/store/index.ts](renderer/src/store/index.ts) | 状态管理 + IPC 同步 |
| [renderer/src/utils/api.ts](renderer/src/utils/api.ts) | 动态拼接 API URL |
| [renderer/src/pages/Settings.tsx](renderer/src/pages/Settings.tsx) | 端口配置 UI |

## 图标

应用图标位于以下位置：

| 文件 | 用途 |
|------|------|
| `renderer/public/icon.png` | Electron 窗口标题栏图标 |
| `renderer/public/tray-icon.png` | 系统托盘图标 |
| `renderer/public/favicon.png` | 浏览器 favicon |
| `build/icon.ico` | Windows 安装包/可执行文件图标 |

图标生成工具位于 `scripts/icon-gen/`，使用 Python + Pillow 从源图生成多尺寸图标：

```bash
cd desktop/scripts/icon-gen
pip install Pillow opencv-python numpy
python generate_icons.py --input source.png --output_dir ./output
```

## 开发说明

### 添加新页面

1. 在 `renderer/src/pages/` 创建组件
2. 在 `renderer/src/main.tsx` 添加路由

### 修改 API 接口

1. 修改 `go-backend/main.go` 添加 HTTP 处理函数
2. 在 `renderer/src/utils/api.ts` 添加调用

### 修改服务器地址

```typescript
// renderer/src/store/index.ts
serverUrl: 'https://www.aldus.cn:8443'
```

## 构建故障排除

### 问题：缺少 npm 依赖

```bash
cd desktop && npm install
```

### 问题：Go 工具链未找到

从 https://go.dev/dl/ 安装 Go 1.21+，确保在 PATH 中。

### 问题：Go 构建报错 proxyconnect tcp: connection refused

上次运行异常退出，系统代理残留。脚本已自动清理。若仍报错，手动清除：

```bash
# macOS/Linux
unset HTTP_PROXY HTTPS_PROXY http_proxy https_proxy

# Windows PowerShell
$env:HTTP_PROXY=$null; $env:HTTPS_PROXY=$null
reg add "HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings" /v ProxyEnable /t REG_DWORD /d 0 /f
```

### 问题：electron-builder 下载 NSIS 失败

从 https://npmmirror.com/mirrors/electron-builder-binaries/ 手动下载 `nsis-3.0.4.1.7z`，解压到 `%LOCALAPPDATA%\electron-builder\Cache\nsis\nsis-3.0.4.1\`。

### 问题：macOS 构建后应用启动报 network error

服务端使用自签名证书，需确保 `main/index.ts` 中 `ignore-certificate-errors` 在生产模式也启用（与 Go 客户端 `-tls-skip-verify` 一致）。

### 问题：Linux AppImage 无法运行

```bash
chmod +x "Aldux Proxy-1.0.0.AppImage"
./"Aldux Proxy-1.0.0.AppImage" --no-sandbox
```

## License

MIT
