# Aldux Proxy 桌面客户端

基于 Electron + React + Go 的跨平台代理客户端，支持 Windows、macOS、Linux。

## 功能特性

- 用户登录认证（支持滑块验证）
- 服务器节点选择
- 一键连接/断开代理
- 实时流量统计
- 连接日志查看
- 密码修改功能
- 网络配置设置（SOCKS5 / HTTP / 后端 API 端口均可配置）
- 自动更新检查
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
├── scripts/
│   └── icon-gen/                # 图标生成工具（Python）
├── build/                       # 构建配置
│   └── icon.ico
├── build.sh                     # 跨平台构建脚本（macOS/Linux）
├── build.ps1                    # Windows 构建脚本（PowerShell）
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

./build.sh mac      # 构建 macOS DMG
./build.sh win      # 构建 Windows NSIS 安装包
./build.sh linux    # 构建 Linux AppImage
./build.sh all      # 构建全部三平台
```

### Windows PowerShell

```powershell
cd desktop

.\build.ps1 win      # 构建 Windows NSIS
.\build.ps1 mac      # 交叉构建 macOS
.\build.ps1 linux    # 交叉构建 Linux
.\build.ps1 all      # 构建全部
```

### npm 快捷命令

```bash
npm run build:win     # → ./build.sh win
npm run build:mac     # → ./build.sh mac
npm run build:linux   # → ./build.sh linux
npm run build:all     # → ./build.sh all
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
- macOS/Linux: `~/.config/aldux-proxy/config.json`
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
| POST | `/api/change-password` | 修改用户密码 |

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
