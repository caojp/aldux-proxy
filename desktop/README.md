# Aldux Proxy 桌面客户端

Aldux Proxy 桌面客户端是一个基于 Electron + React + Go 开发的跨平台代理客户端，提供安全、快速、稳定的代理服务。

## 功能特性

- ✅ 用户登录认证（支持滑块验证）
- ✅ 服务器节点选择
- ✅ 一键连接/断开代理
- ✅ 实时流量统计
- ✅ 连接日志查看
- ✅ 密码修改功能
- ✅ 网络配置设置
- ✅ 自动更新检查
- ✅ 系统托盘支持
- ✅ 深色科技风格 UI
- ✅ 自适应窗口布局
- ✅ 内置网络诊断工具
- ✅ **所有本地端口均可配置**（SOCKS5 / HTTP / 后端 API）

## 技术栈

| 层 | 技术 | 说明 |
|---|---|---|
| 渲染进程（UI） | React 18 + TypeScript 5 | 基于 Vite 5 构建，使用 React Router 6 管理路由 |
| 样式 | TailwindCSS 3 | 原子化 CSS，深色科技风主题 |
| 状态管理 | Zustand 4 | 轻量全局状态管理 |
| 主进程（Electron） | Electron 28 + TypeScript | Node.js 桌面运行时，管理系统代理、托盘、子进程 |
| 预加载脚本 | Electron preload + contextBridge | 安全暴露 Node 能力给渲染层 |
| 后端 API | Go 1.21+ | 默认监听 `127.0.0.1:18080`，**端口可配置** |
| 代理客户端 | Go 1.21+ | 独立进程，提供 SOCKS5/HTTP 代理通道（端口可配置） |
| 打包工具 | electron-builder / 手动 xcopy | NSIS 安装包 或 免安装便携版 |
| 图标库 | Lucide React | 现代化 SVG 图标 |

## 项目结构

```
desktop/
├── main/                      # Electron 主进程（TypeScript 源码）
│   ├── index.ts               # 主进程入口（窗口、托盘、IPC、系统代理、端口配置）
│   └── preload.ts             # 预加载脚本（contextBridge 暴露 API）
├── renderer/                  # React 渲染进程
│   ├── src/
│   │   ├── pages/             # 页面组件（Login/Dashboard/Settings/About）
│   │   ├── components/        # 通用组件（如 NetworkDiagnoseModal）
│   │   ├── store/             # Zustand 全局状态（含端口配置）
│   │   ├── types/             # TypeScript 类型定义（AppConfig）
│   │   ├── utils/             # 工具函数（api.ts 动态读取后端端口）
│   │   ├── main.tsx           # React 应用入口
│   │   └── index.css          # 全局样式
│   └── index.html             # HTML 模板
├── go-backend/                # Go 后端服务源码
│   └── main.go                # HTTP API 服务（支持 -port 参数）
├── desktop-app/               # 预构建的免安装版本（可直接运行）
├── build.cmd                  # CMD 便携构建脚本（xcopy Electron，快）
├── build.ps1                  # PowerShell 完整构建脚本（NSIS 安装包）
├── package.json               # 项目配置与依赖
├── tsconfig.json              # 渲染进程 TS 配置
├── tsconfig.main.json         # 主进程 TS 配置
├── tsconfig.node.json         # Vite 配置文件的 TS 配置
├── vite.config.ts             # Vite 构建配置
├── tailwind.config.js         # TailwindCSS 配置
└── postcss.config.js          # PostCSS 配置
```

运行时配置文件位置（由主进程管理）：
```
%APPDATA%\aldux-proxy\config.json     ← 后端 API 端口持久化位置
```

## 前置要求

| 工具 | 版本 | 说明 |
|---|---|---|
| Node.js | >= 18.0.0 | 提供 npm/npx 运行时 |
| Go | >= 1.21 | 编译后端 API 与代理客户端 |
| npm | >= 9 | 随 Node.js 安装 |

## 快速开始

### 1. 安装依赖

```bash
cd desktop
npm install
```

### 2. 运行预构建版本（最快验证方式）

仓库已包含一个预构建版本，位于 `desktop-app/`：

```powershell
cd desktop
.\desktop-app\Aldux Proxy.exe
```

### 3. 开发模式（热重载）

```powershell
cd desktop
npm run electron:dev
```

此命令会并发启动：
- Vite 开发服务器：`http://localhost:5173`
- Electron 主进程（自动打开 DevTools）

---

## 🎯 本地端口配置（一眼看懂）

应用启动后会监听 **3 个本地端口**，**所有端口均可在「设置」页面修改**：

| 端口名称 | 默认值 | 用途 | 修改后生效方式 |
|---------|--------|------|---------------|
| **SOCKS5 代理端口** | `7891` | 本机 SOCKS5 代理服务 | 立即生效（需重新连接代理） |
| **HTTP 代理端口** | `7890` | 本机 HTTP 代理服务 | 立即生效（需重新连接代理） |
| **后端 API 端口** | `18080` | Electron ↔ Go 后端通信 | **需重启应用** |

### 📍 修改 SOCKS5 / HTTP 代理端口

**操作路径**：应用 → 「设置」 → 「网络设置」

```
┌──────────────────────────────────────────┐
│  网络设置                                │
│                                          │
│  代理类型:        [ HTTP        ▼ ]      │
│  SOCKS5 端口:    [ 7891       ]          │ ← 修改这里
│  HTTP 端口:      [ 7890       ]          │ ← 修改这里
│  后端 API 端口:  [ 18080      ]          │ ← 修改这里
│                                          │
│            [ 保存设置 ]                  │
└──────────────────────────────────────────┘
```

**步骤**：
1. 在「SOCKS5 端口」/「HTTP 端口」输入框输入新端口（1024-65535）
2. 点击「保存设置」
3. 重新连接代理即可生效

### 📍 修改后端 API 端口（重点）

**操作路径**：应用 → 「设置」 → 「网络设置」 → 「后端 API 端口」

**为什么需要重启？**
Go 后端进程在应用启动时已绑定旧端口，运行中无法切换端口，必须重启应用让主进程用新端口重新 spawn 后端进程。

**完整流程**：

```
┌─────────────────────────────────────────────────────────┐
│  Step 1: 修改端口                                       │
│    设置 → 网络设置 → 后端 API 端口 → 输入 18081         │
│                         ↓                              │
│  Step 2: 保存设置                                       │
│    点击「保存设置」按钮                                  │
│                         ↓                              │
│  Step 3: 查看提示                                       │
│    显示黄色提示：                                       │
│    "Backend port set to 18081. Restart the app to       │
│     apply. 请重启应用使新端口生效。"                    │
│                         ↓                              │
│  Step 4: 重启应用                                       │
│    a. 右键托盘图标 → 「退出」（不要只是关闭窗口）       │
│    b. 重新双击 Aldux Proxy.exe 启动                     │
│                         ↓                              │
│  Step 5: 验证生效                                       │
│    访问 http://127.0.0.1:18081/ 应返回                  │
│    "Aldux Proxy Desktop Backend"                        │
└─────────────────────────────────────────────────────────┘
```

**校验规则**：
- 端口范围：1024 - 65535
- 后端端口不能与 SOCKS5/HTTP 端口相同
- 非法输入会显示红色错误提示

**持久化位置**：
- 主进程管理：`%APPDATA%\aldux-proxy\config.json`
- 文件内容示例：
  ```json
  {
    "backendPort": 18081
  }
  ```

### 📍 命令行直接指定后端端口（调试用）

不通过 UI，直接用命令行启动后端进程并指定端口：

```powershell
cd desktop\build-output\resources\go-backend

# 方式 1: 使用冒号前缀（推荐）
.\aldux-proxy-backend.exe -port :18081

# 方式 2: 仅端口号
.\aldux-proxy-backend.exe -port 18081

# 默认（不传 -port，监听 :18080）
.\aldux-proxy-backend.exe
```

> ⚠️ 直接命令行启动后端时，Electron 主进程不会管理这个进程，需要手动 Ctrl+C 终止。

---

## 构建生产版本

本项目提供 **两种** 构建脚本，根据用途选择：

| 脚本 | 输出位置 | 用途 | 速度 |
|---|---|---|---|
| `build.cmd` | `desktop\build-output\` | 便携版（免安装，直接双击 exe 运行） | 快（约 30s，无需联网） |
| `build.ps1` | `desktop\release\` | NSIS 安装包 + 便携版（用于分发） | 慢（需下载 NSIS 工具链） |

### 方法一：使用 `build.cmd`（推荐用于日常调试）

**适用场景**：修改代码后快速验证应用是否正常运行。

```cmd
cd desktop
.\build.cmd
```

脚本会自动完成 8 个步骤：
1. 终止相关进程（electron / backend / client）+ **清理上次运行残留的系统代理**
2. 清理旧构建文件
3. **构建 Go 后端和客户端**（`aldux-proxy-backend.exe` + `aldux-proxy-client.exe`）
4. 编译 TypeScript（渲染层类型检查）
5. 编译 TypeScript（主进程，输出到 `dist/main/`）
6. Vite 构建前端（输出到 `dist/renderer/`）
7. 打包 Electron 应用（xcopy Electron 运行时 + 复制资源）
8. 验证输出完整性，询问是否启动

> 💡 步骤 1 会自动清理系统代理（ProxyEnable=0）。因为本应用运行时会设置系统代理，若上次异常退出会残留代理设置，导致 Go 下载模块时连接 `127.0.0.1:8080` 失败。

#### 输出位置

```
desktop\build-output\
├── Aldux Proxy.exe                    ← 主程序（双击运行）
├── chrome_100_percent.pak             ← Electron 运行时文件
├── chrome_200_percent.pak
├── icudtl.dat
├── resources.pak
├── snapshot_blob.bin
├── v8_context_snapshot.bin
├── locales\                           ← 多语言包
└── resources\
    ├── app\                           ← 前端与主进程代码
    │   ├── index.js                   ← 主进程入口
    │   ├── preload.js
    │   ├── index.html                 ← 渲染进程 HTML
    │   ├── package.json
    │   └── assets\                    ← 打包后的 CSS/JS
    └── go-backend\                    ← Go 后端二进制
        ├── aldux-proxy-backend.exe    ← HTTP API 服务（默认 :18080）
        └── aldux-proxy-client.exe     ← 代理客户端
```

#### 运行方式

```powershell
.\build-output\Aldux Proxy.exe
```

### 方法二：使用 `build.ps1`（用于正式分发）

**适用场景**：需要生成 `.exe` 安装包分发给最终用户。

```powershell
cd desktop
.\build.ps1
```

脚本会自动完成 6 个步骤：
1. 终止相关进程（electron / backend / client）+ **清理上次运行残留的系统代理**
2. 清理旧构建文件（`dist`、`.vite`、`release`、`build-output`、旧 Go 二进制）
3. **构建 Go 后端和客户端**
4. 编译 TypeScript（渲染层 + 主进程）
5. **预校验 5 个关键产物** → 调用 `electron-builder` 生成 NSIS 安装包
6. 验证构建产物，询问是否启动

**第 5 步（electron-builder）内部关键动作**：
- 运行前确保 `build/` 目录存在；若 `build/icon.ico` 缺失，**降级为 Electron 默认图标，不中断构建**
- 自动设置 `ELECTRON_MIRROR` + `ELECTRON_BUILDER_BINARIES_MIRROR` 指向 npmmirror
- 打开 `DEBUG=electron-builder`，完整日志 Tee 到 `$env:TEMP\electron-builder-*.log`
- 失败时自动打印最后 60 行日志，提示手动下载 NSIS 缓存路径

> 💡 即使 NSIS 安装包生成失败，**便携版 `release\win-unpacked\Aldux Proxy.exe` 也已经完整生成并可直接运行**（这和 build.cmd 的 `build-output` 等价）。

> ⚠️ **常见错误 1：`mkdir %LOCALAPPDATA%\electron-builder\Cache: Access is denied`**
>
> 原因：在受限环境（沙箱、UAC 阻止）中无法写入用户本地缓存目录，导致无法下载 NSIS/WinCodeSign 二进制。
>
> **当前版本 build.ps1 已内置解决方案（无需手动操作）**：
> - 自动把 `ELECTRON_BUILDER_CACHE` 重定向到项目内 `desktop\.cache\electron-builder\`
> - 自动把 `ELECTRON_CACHE` 重定向到项目内 `desktop\.cache\electron-builder\electron\`
> - 缓存首次下载后下次构建离线可用，且完全不依赖 `%LOCALAPPDATA%`
>
> 如仍失败（极旧版 electron-builder 不读环境变量），以下为兜底方案：
>
> 1. **推荐**：直接使用 `release\win-unpacked\Aldux Proxy.exe`，无需 NSIS 安装包即可运行。
> 2. 预先手动缓存 NSIS 到默认目录：
>    ```powershell
>    $dst = "$env:LOCALAPPDATA\electron-builder\Cache\nsis\nsis-3.0.4.1"
>    New-Item -ItemType Directory -Path $dst -Force | Out-Null
>    # 从 https://npmmirror.com/mirrors/electron-builder-binaries/nsis/3.0.4.1/
>    # 下载 nsis-3.0.4.1.7z 并解压到 $dst
>    ```
>    或把相同内容放到项目内：
>    ```powershell
>    $dst = "desktop\.cache\electron-builder\nsis\nsis-3.0.4.1"
>    New-Item -ItemType Directory -Path $dst -Force | Out-Null
>    # 解压 nsis-3.0.4.1.7z 到 $dst
>    ```

> ⚠️ **常见错误 2：`Application "package.json" in app.asar is corrupted: package.json was not found`**
>
> 原因：`package.json.build.files` 只把 `dist/**` 产物搬进 asar，但忘记了项目 `package.json` 本身。当前版本的 package.json 已修复，无需额外操作：
> ```json
> "files": [
>   "package.json",
>   { "from": "dist/main",        "to": ".", "filter": ["**/*"] },
>   { "from": "dist/renderer",    "to": ".", "filter": ["**/*"] },
>   { "from": "renderer/public",  "to": ".", "filter": ["**/*"] }
> ]
> ```

#### 输出位置

```
desktop\release\
├── Aldux Proxy Setup 1.0.0.exe        ← NSIS 安装程序（分发给用户，需缓存目录可写）
├── builder-debug.yml                  ← electron-builder 调试元数据
└── win-unpacked\                      ← 免安装便携版（即使 NSIS 失败也始终生成）
    ├── Aldux Proxy.exe                ← 主程序 (~168 MB)
    ├── resources\
    │   ├── app.asar                   ← ~30 MB（主进程 index.js + preload.js + 渲染层 assets/index.html/css/js + node_modules）
    │   └── go-backend\
    │       ├── aldux-proxy-backend.exe   ← ~6 MB   HTTP API 服务 (127.0.0.1:18080)
    │       └── aldux-proxy-client.exe    ← ~7 MB   代理客户端子进程
    ├── locales\                       ← Chromium 语言包（含 zh-CN/zh-TW）
    ├── *.dll / *.pak / *.dat          ← Electron 运行时文件
    ├── LICENSE.electron.txt
    └── LICENSES.chromium.html
```

#### 运行方式

```powershell
# 便携版（始终可用，无需安装 / 无需管理员）
.\release\win-unpacked\Aldux Proxy.exe

# 安装版（需要 NSIS 步骤成功；会创建桌面快捷方式 + 开始菜单快捷方式）
.\release\Aldux Proxy Setup 1.0.0.exe
```

## 手工分步构建（调试用）

若脚本构建失败，可按以下步骤手工执行（PowerShell）：

```powershell
cd desktop

# 1. 清理旧产物
Remove-Item -Recurse -Force dist, .vite, build-output -ErrorAction SilentlyContinue
Remove-Item -Force aldux-proxy-backend.exe, aldux-proxy-client.exe -ErrorAction SilentlyContinue

# 2. 构建 Go 后端和客户端（在仓库根目录执行）
Push-Location ..
go build -ldflags="-s -w" -o desktop\aldux-proxy-backend.exe .\desktop\go-backend
go build -ldflags="-s -w" -o desktop\aldux-proxy-client.exe .\client\cmd\cli
Pop-Location

# 3. 编译 TypeScript（渲染层类型检查 + 主进程编译到 dist/main/）
npx tsc
npx tsc -p tsconfig.main.json

# 4. Vite 构建前端到 dist/renderer/
npx vite build

# 5. 创建输出目录并复制 Electron 运行时
$outputDir = "build-output"
New-Item -ItemType Directory -Path $outputDir -Force | Out-Null
$electronPath = node -e "console.log(require('electron'))"
$electronDir = Split-Path -Parent $electronPath
Copy-Item -Path (Join-Path $electronDir "*") -Destination $outputDir -Recurse -Force

# 6. 创建 resources/app 并复制构建产物
$appDir = Join-Path $outputDir "resources\app"
New-Item -ItemType Directory -Path $appDir -Force | Out-Null
Copy-Item -Path "dist\main\*" -Destination $appDir -Recurse -Force
Copy-Item -Path "dist\renderer\*" -Destination $appDir -Recurse -Force
Copy-Item -Path "package.json" -Destination $appDir -Force

# 7. 修复打包后路径引用（flat layout）
(Get-Content "$appDir\index.js") -replace '../renderer/index.html', 'index.html' | Set-Content "$appDir\index.js"
(Get-Content "$appDir\package.json") -replace 'dist/main/index.js', 'index.js' | Set-Content "$appDir\package.json"

# 8. 复制 Go 二进制到 resources/go-backend/
$goDir = Join-Path $outputDir "resources\go-backend"
New-Item -ItemType Directory -Path $goDir -Force | Out-Null
Copy-Item -Path "aldux-proxy-backend.exe" -Destination $goDir -Force
Copy-Item -Path "aldux-proxy-client.exe" -Destination $goDir -Force

# 9. 重命名主程序
Rename-Item -Path (Join-Path $outputDir "electron.exe") -NewName "Aldux Proxy.exe"

# 10. 运行
& "$outputDir\Aldux Proxy.exe"
```

## 运行时架构

```
┌─────────────────────────────────────────────────────────────┐
│  Aldux Proxy.exe (Electron 主进程)                          │
│  ┌─────────────────┐  ┌─────────────────────────────────┐ │
│  │  渲染进程 (React) │  │  主进程 (Node.js)                │ │
│  │  - Login         │  │  - 窗口/托盘管理                  │ │
│  │  - Dashboard     │←─│  - IPC 通信（含端口配置）          │ │
│  │  - Settings      │  │  - 系统代理配置 (Windows 注册表)    │ │
│  │  - About         │  │  - 读取 config.json               │ │
│  └─────────────────┘  │  - 启动后端子进程（传 -port 参数）  │ │
└───────────────────────────────────────┼─────────────────────┘
                                        │ spawn -port :18080
                                        ▼
┌─────────────────────────────────────────────────────────────┐
│  aldux-proxy-backend.exe (Go)                               │
│  - HTTP API 服务，监听 127.0.0.1:18080（端口可配置）         │
│  - /api/login, /api/connect, /api/status, /api/logs ...     │
│  - 启动 aldux-proxy-client.exe 作为子进程                     │
└───────────────────────────────────────┬─────────────────────┘
                                        │ spawn
                                        ▼
┌─────────────────────────────────────────────────────────────┐
│  aldux-proxy-client.exe (Go)                                │
│  - SOCKS5 代理服务（默认 :7891，端口可配置）                  │
│  - HTTP 代理服务（默认 :7890，端口可配置）                   │
│  - 通过 WebSocket 连接远程节点服务器                          │
└─────────────────────────────────────────────────────────────┘
```

**端口配置数据流**：

```
[用户在 Settings 输入新端口]
        ↓
[渲染层 store.updateConfig(backendPort)]
        ↓
[IPC: window.electronAPI.setBackendPort(port)]
        ↓
[主进程 saveBackendConfig() → 写入 %APPDATA%\aldux-proxy\config.json]
        ↓
[显示提示：请重启应用]
        ↓
[用户重启应用]
        ↓
[主进程启动时 loadBackendConfig() 读取 config.json]
        ↓
[spawn aldux-proxy-backend.exe -port :18081]
        ↓
[渲染层 initFromStorage 通过 IPC getBackendPort 同步端口]
        ↓
[api.ts 所有请求自动使用新端口]
```

## API 接口

Go 后端提供以下 HTTP API 接口（默认监听 `127.0.0.1:18080`，端口可在设置中修改）：

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/connect` | 连接代理服务器 |
| POST | `/api/disconnect` | 断开代理连接 |
| GET | `/api/status` | 获取连接状态 |
| GET | `/api/logs` | 获取连接日志 |
| POST | `/api/logs/clear` | 清空日志 |
| GET | `/api/token` | 获取当前 token |
| POST | `/api/change-password` | 修改用户密码 |

> 💡 端口修改后，API 调用基地址会自动变为 `http://127.0.0.1:<新端口>/api`，无需手动修改代码。

## 构建故障排除

### 问题：`build.cmd` 报错 "node_modules not found"

**原因**：未安装 npm 依赖。

**解决**：
```powershell
cd desktop
npm install
```

### 问题：`build.cmd` 报错 "Go toolchain not found in PATH"

**原因**：未安装 Go 或 Go 不在系统 PATH 中。

**解决**：从 https://go.dev/dl/ 下载安装 Go 1.21+，确保 `go.exe` 在 PATH 中。

### 问题：Go 构建报错 "proxyconnect tcp: dial tcp 127.0.0.1:8080: connection refused"

**原因**：上次运行 Aldux Proxy 异常退出，系统代理（ProxyEnable=1, ProxyServer=127.0.0.1:8080）未被清理，Go 下载模块时尝试通过这个失效的代理连接。

**解决**：`build.cmd` / `build.ps1` 已自动清理系统代理。若仍报错，手动执行：
```powershell
reg add "HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings" /v ProxyEnable /t REG_DWORD /d 0 /f
reg add "HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings" /v ProxyServer /t REG_SZ /d "" /f
$env:HTTP_PROXY=$null; $env:HTTPS_PROXY=$null
```

### 问题：TypeScript 编译报错 "Cannot find type definition file for 'node'"

**原因**：缺少 `@types/node` 依赖。

**解决**：
```powershell
npm install --save-dev @types/node
```

### 问题：`build.ps1` 中 electron-builder 下载 NSIS 失败

**原因**：网络问题导致 NSIS 工具链下载失败。

**解决**：
1. 从 https://npmmirror.com/mirrors/electron-builder-binaries/ 手动下载 `nsis-3.0.4.1.7z`
2. 解压到：`%LOCALAPPDATA%\electron-builder\Cache\nsis\nsis-3.0.4.1\`
3. 重新运行 `.\build.ps1`

### 问题：构建后应用启动但无法连接代理

**原因**：`aldux-proxy-client.exe` 未正确复制到 `resources\go-backend\`。

**解决**：
- 检查 `build-output\resources\go-backend\aldux-proxy-client.exe` 是否存在
- 若缺失，检查 `build.cmd` 步骤 7 是否执行成功
- 重新运行 `.\build.cmd`

### 问题：修改后端端口后应用启动失败

**原因**：端口冲突（新端口被其他程序占用）或端口值非法。

**解决**：
1. 检查 `%APPDATA%\aldux-proxy\config.json` 中 `backendPort` 值是否合法
2. 用 `netstat -ano | findstr :新端口` 检查端口是否被占用
3. 若需重置为默认值，删除 config.json 文件，重启应用

### 问题：修改代码后界面无变化

**原因**：Vite 缓存或旧构建产物未清理。

**解决**：
```powershell
Remove-Item -Recurse -Force dist, .vite, build-output -ErrorAction SilentlyContinue
.\build.cmd
```

### 问题：应用启动后立即退出

**原因**：后端 `aldux-proxy-backend.exe` 启动失败（可能被杀毒软件拦截或文件缺失）。

**解决**：
1. 检查 `build-output\resources\go-backend\aldux-proxy-backend.exe` 是否存在
2. 将该目录加入杀毒软件白名单
3. 以管理员身份运行 `Aldux Proxy.exe`

## 开发说明

### 添加新页面
1. 在 `renderer/src/pages/` 创建新页面组件
2. 在 `renderer/src/main.tsx` 添加路由配置

### 修改 API 接口
1. 修改 `go-backend/main.go` 添加 HTTP 处理函数
2. 在 `renderer/src/utils/api.ts` 添加对应的 API 调用（端口会自动从 store/IPC 获取）

### 修改服务器地址
客户端默认连接地址在 `renderer/src/store/index.ts`：
```typescript
serverUrl: 'https://www.aldus.cn:8443'
```

### 端口配置相关代码位置

| 文件 | 作用 |
|------|------|
| [main/index.ts](main/index.ts) | `loadBackendConfig` / `saveBackendConfig` / IPC 处理器 |
| [main/preload.ts](main/preload.ts) | `getBackendPort` / `setBackendPort` 暴露给渲染层 |
| [go-backend/main.go](go-backend/main.go) | `-port` 命令行 flag 解析 |
| [renderer/src/store/index.ts](renderer/src/store/index.ts) | `defaultConfig.backendPort` + `initFromStorage` IPC 同步 |
| [renderer/src/utils/api.ts](renderer/src/utils/api.ts) | `getBackendPort()` / `getLocalApiUrlSync()` 动态拼接 URL |
| [renderer/src/pages/Settings.tsx](renderer/src/pages/Settings.tsx) | 「后端 API 端口」输入框 UI + 保存逻辑 |
| [renderer/src/types/index.ts](renderer/src/types/index.ts) | `AppConfig.backendPort` 类型定义 |
| [renderer/src/vite-env.d.ts](renderer/src/vite-env.d.ts) | `ElectronAPI` 接口扩展 |

## 🎨 自定义应用图标

应用有 **4 个位置** 使用图标，全部需要更新才能保持品牌一致性：

| 位置 | 文件 | 尺寸 | 用途 |
|------|------|------|------|
| 窗口图标 | `renderer/public/icon.png` | 512×512 PNG | Electron 窗口标题栏图标 |
| 系统托盘 | `renderer/public/tray-icon.png` | 16×16 / 32×32 PNG | 系统托盘图标（任务栏右下角） |
| 浏览器 favicon | `renderer/public/favicon.svg` | 任意 SVG | 渲染进程 HTML head 中的 favicon |
| 安装包/exe 图标 | `build/icon.ico` | 多尺寸 ICO | NSIS 安装程序 + 可执行文件图标 |

### 📁 目标目录结构

```
desktop/
├── build/
│   └── icon.ico                    ← electron-builder 使用的可执行文件图标
├── renderer/
│   ├── public/                     ← 需要手工创建此目录
│   │   ├── icon.png                ← 512×512 窗口图标
│   │   ├── tray-icon.png           ← 32×32 托盘图标（建议带透明边距）
│   │   └── favicon.svg             ← 矢量 favicon
│   └── index.html                  ← 修改 <link rel="icon"> 指向新文件
└── main/
    └── index.ts                    ← 已引用 ../renderer/public/icon.png（无需改）
```

### 🔧 步骤 1：准备源图

准备一张 **1024×1024 像素** 的 PNG 图像（透明背景），作为所有图标派生的源。

**设计建议**：
- 简洁、辨识度高（小尺寸下仍可识别）
- 主色调建议与 UI 主题一致（深蓝 `#1a1a2e` + 亮蓝 `#4285f4`）
- 透明背景（PNG with alpha channel）
- 留出 10% 边距，避免在 Windows 任务栏中被裁剪

### 🔧 步骤 2：生成图标文件

#### 方式 A：使用在线工具（最简单，无需安装）

1. 访问 https://www.electron.build/icons.html 推荐的工具：
   - **PNG → ICO**：https://icoconvert.com/（生成多尺寸 ICO）
   - **PNG → 多尺寸 PNG**：https://squoosh.app/（压缩 + 调整尺寸）
2. 上传源图，生成：
   - `icon.ico`（包含 16/32/48/64/128/256 多尺寸，给 electron-builder）
   - `icon.png`（512×512，给 Electron 窗口）
   - `tray-icon.png`（32×32，给系统托盘）
3. 保存到对应目录

#### 方式 B：使用 ImageMagick（命令行，推荐自动化）

```powershell
# 安装 ImageMagick（首次）
# 下载地址：https://imagemagick.org/script/download.php#windows

# 假设源图 source.png 在 desktop/ 目录下
cd desktop

# 1. 生成 512×512 窗口图标
magick source.png -resize 512x512 renderer/public/icon.png

# 2. 生成 32×32 托盘图标
magick source.png -resize 32x32 renderer/public/tray-icon.png

# 3. 生成多尺寸 ICO（给 electron-builder）
magick source.png -define icon:auto-resize=16,32,48,64,128,256 build/icon.ico
```

#### 方式 C：使用 Python + Pillow（脚本化）

```python
# pip install Pillow
from PIL import Image

src = Image.open('source.png')

# 1. 窗口图标
src.resize((512, 512), Image.LANCZOS).save('renderer/public/icon.png')

# 2. 托盘图标（小尺寸，需要锐化）
tray = src.resize((32, 32), Image.LANCZOS)
tray.save('renderer/public/tray-icon.png')

# 3. 多尺寸 ICO
sizes = [(16,16), (32,32), (48,48), (64,64), (128,128), (256,256)]
src.save('build/icon.ico', format='ICO', sizes=sizes)
```

### 🔧 步骤 3：创建目录并放置文件

```powershell
cd desktop

# 创建目录
New-Item -ItemType Directory -Path "renderer\public" -Force
New-Item -ItemType Directory -Path "build" -Force

# 把生成好的文件放到对应位置
# renderer/public/icon.png         (512x512)
# renderer/public/tray-icon.png    (32x32)
# renderer/public/favicon.svg      (可选，矢量)
# build/icon.ico                   (多尺寸)
```

### 🔧 步骤 4：修改代码引用

#### 4.1 修改 `main/index.ts` 中的托盘图标引用

当前 [main/index.ts:114](main/index.ts#L114) 引用 `icon.png` 作为托盘图标，但 512×512 太大会被自动缩放模糊。建议改为使用专门的 `tray-icon.png`：

```typescript
// main/index.ts 的 createTray() 函数中
// 修改前：
const iconPath = path.join(__dirname, '../renderer/public/icon.png');
// 修改后：
const iconPath = path.join(__dirname, '../renderer/public/tray-icon.png');
```

#### 4.2 修改 `renderer/index.html` 中的 favicon

当前 [renderer/index.html:5](renderer/index.html#L5) 引用 Vite 默认 logo：

```html
<!-- 修改前 -->
<link rel="icon" type="image/svg+xml" href="/vite.svg" />

<!-- 修改后 -->
<link rel="icon" type="image/png" href="/icon.png" />
<link rel="icon" type="image/svg+xml" href="/favicon.svg" />
```

#### 4.3 修改 `package.json` 中的 electron-builder 配置

当前 [package.json](package.json) 的 `build.win` 未配置 `icon`，electron-builder 会自动查找 `build/icon.ico`。**只要把 `icon.ico` 放到 `build/` 目录下，electron-builder 会自动使用**。

若想显式指定，可修改 `build.win`：

```json
"win": {
  "target": "nsis",
  "icon": "build/icon.ico",
  "requestedExecutionLevel": "asInvoker",
  "signAndEditExecutable": false
},
"nsis": {
  "installerIcon": "build/icon.ico",
  "uninstallerIcon": "build/icon.ico",
  "allowToChangeInstallationDirectory": true,
  "oneClick": false
}
```

### 🔧 步骤 5：重新构建

完成以上步骤后，重新打包验证：

```powershell
cd desktop

# 清理旧产物
Remove-Item -Recurse -Force dist, .vite, build-output -ErrorAction SilentlyContinue

# 使用 build.cmd 重新打包（便携版）
.\build.cmd

# 验证图标
# 1. 检查 build-output\Aldux Proxy.exe 的图标（在文件资源管理器中查看）
# 2. 启动应用，检查窗口左上角图标
# 3. 最小化到托盘，检查任务栏右下角图标
```

### 📋 图标规格速查表

| 文件 | 格式 | 尺寸 | 颜色深度 | 透明通道 | 用途 |
|------|------|------|---------|---------|------|
| `icon.png` | PNG | 512×512 | 32-bit | ✅ 必须 | Electron 窗口图标 |
| `tray-icon.png` | PNG | 32×32 | 32-bit | ✅ 必须 | 系统托盘图标 |
| `favicon.svg` | SVG | 任意（建议 64×64 视图框） | 矢量 | ✅ | 浏览器标签 favicon |
| `icon.ico` | ICO | 16/32/48/64/128/256 多尺寸 | 32-bit | ✅ 必须 | exe + 安装程序图标 |

### ⚠️ 常见问题

#### 问题：图标显示为黑色方块

**原因**：PNG/ICO 文件缺少 alpha 通道或背景不透明。

**解决**：使用图像编辑器（如 GIMP / Photoshop）将背景设为透明，重新导出 PNG。

#### 问题：托盘图标模糊

**原因**：使用了过大的图像（如 512×512）被 Electron 强制缩放到 16×16。

**解决**：使用专门的 32×32 `tray-icon.png`，并在 [main/index.ts](main/index.ts) 中引用。

#### 问题：exe 图标未更新

**原因**：Windows 图标缓存未刷新。

**解决**：
```powershell
# 清理 Windows 图标缓存
ie4uinit.exe -show
# 或重启资源管理器
taskkill /f /im explorer.exe
start explorer.exe
```

#### 问题：electron-builder 报错 "icon.ico is not a valid icon"

**原因**：ICO 文件格式不正确或尺寸缺失。

**解决**：确保 ICO 文件包含至少 16×16、32×32、48×48 三个尺寸，使用 https://icoconvert.com/ 重新生成。

#### 问题：build.cmd 打包后没有复制 public 目录

**原因**：`build.cmd` 使用 xcopy 复制 `dist/renderer/*`，Vite 会把 `public/` 中的文件复制到 `dist/renderer/` 根目录。

**验证**：构建完成后检查 `build-output\resources\app\icon.png` 是否存在。若不存在，检查 `dist\renderer\` 中是否有 `icon.png`，若没有则是 Vite 未复制 public 文件。

**修复**：确认 `renderer/public/` 目录下的文件会被 Vite 自动复制（默认行为）。或在 `vite.config.ts` 中检查 `publicDir` 配置。

### 🎯 一键生成所有图标（PowerShell 脚本）

将以下脚本保存为 `desktop/generate-icons.ps1`，准备好 `source.png`（1024×1024）后执行：

```powershell
# generate-icons.ps1
# 用法：将 source.png 放在 desktop/ 目录下，运行此脚本
# 需要安装 ImageMagick 并加入 PATH

$ErrorActionPreference = "Stop"

if (-not (Get-Command magick -ErrorAction SilentlyContinue)) {
    Write-Host "[ERROR] ImageMagick not found. Install from: https://imagemagick.org/script/download.php#windows" -ForegroundColor Red
    exit 1
}

$source = "source.png"
if (-not (Test-Path $source)) {
    Write-Host "[ERROR] source.png not found in current directory" -ForegroundColor Red
    Write-Host "        Please prepare a 1024x1024 PNG with transparent background" -ForegroundColor Yellow
    exit 1
}

# Create directories
New-Item -ItemType Directory -Path "renderer\public" -Force | Out-Null
New-Item -ItemType Directory -Path "build" -Force | Out-Null

Write-Host "[1/4] Generating window icon (512x512)..." -ForegroundColor Cyan
magick $source -resize 512x512 renderer/public/icon.png
Write-Host "      OK: renderer/public/icon.png" -ForegroundColor Green

Write-Host "[2/4] Generating tray icon (32x32)..." -ForegroundColor Cyan
magick $source -resize 32x32 renderer/public/tray-icon.png
Write-Host "      OK: renderer/public/tray-icon.png" -ForegroundColor Green

Write-Host "[3/4] Generating favicon SVG (64x64 viewbox)..." -ForegroundColor Cyan
# 生成简化版 SVG favicon
$svgContent = @"
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">
  <circle cx="32" cy="32" r="30" fill="#1a1a2e" stroke="#4285f4" stroke-width="2"/>
  <text x="32" y="42" font-size="36" text-anchor="middle" fill="#4285f4" font-family="Arial, sans-serif" font-weight="bold">A</text>
</svg>
"@
$svgContent | Out-File -FilePath "renderer/public/favicon.svg" -Encoding utf8
Write-Host "      OK: renderer/public/favicon.svg (placeholder, replace with your design)" -ForegroundColor Green

Write-Host "[4/4] Generating multi-size ICO..." -ForegroundColor Cyan
magick $source -define icon:auto-resize=16,32,48,64,128,256 build/icon.ico
Write-Host "      OK: build/icon.ico" -ForegroundColor Green

Write-Host ""
Write-Host "All icons generated successfully!" -ForegroundColor Green
Write-Host ""
Write-Host "Next steps:"
Write-Host "  1. Edit renderer/index.html to update favicon reference"
Write-Host "  2. (Optional) Edit main/index.ts to use tray-icon.png for tray"
Write-Host "  3. (Optional) Edit package.json to explicitly set build.win.icon"
Write-Host "  4. Run: .\build.cmd"
```

使用方法：
```powershell
cd desktop
# 把你的 1024x1024 源图命名为 source.png 放到 desktop/ 目录
.\generate-icons.ps1
```

---

## License

MIT
