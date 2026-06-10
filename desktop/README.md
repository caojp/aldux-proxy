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
- ✅ 深色科技风格UI
- ✅ 自适应窗口布局

## 技术栈

- **前端框架**: React 18 + TypeScript
- **构建工具**: Vite
- **样式方案**: TailwindCSS
- **状态管理**: Zustand
- **桌面框架**: Electron
- **后端服务**: Go (HTTP API)
- **图标库**: Lucide React

## 项目结构

```
desktop/
├── main/                 # Electron 主进程
│   ├── index.ts         # 主进程入口
│   └── preload.ts       # 预加载脚本
├── renderer/            # React 渲染进程
│   ├── src/
│   │   ├── pages/       # 页面组件
│   │   │   ├── Login.tsx      # 登录页面
│   │   │   ├── Dashboard.tsx  # 主面板
│   │   │   ├── Settings.tsx   # 设置页面
│   │   │   └── About.tsx      # 关于页面
│   │   ├── store/       # 状态管理
│   │   ├── types/       # TypeScript 类型
│   │   ├── utils/       # 工具函数
│   │   ├── main.tsx     # 应用入口
│   │   └── index.css    # 全局样式
│   └── index.html       # HTML 模板
├── go-backend/          # Go 后端服务
│   └── main.go          # HTTP API 服务
├── desktop-app/         # 预构建的免安装版本
├── package.json         # 项目配置
├── tsconfig.json        # TypeScript 配置
├── tsconfig.main.json   # 主进程 TypeScript 配置
├── vite.config.ts       # Vite 配置
├── tailwind.config.js   # TailwindCSS 配置
└── postcss.config.js    # PostCSS 配置
```

## 快速开始

### 快速使用（预构建版本）

项目已经包含一个预构建的版本，位于 `desktop-app/` 目录，可以直接运行：

```batch
# 直接运行预构建版本
cd d:\project\GoLandProjects\src\aldux-proxy\desktop
desktop-app\Aldux Proxy.exe
```

### 构建生产版本

#### 方法一：使用 npm 脚本（推荐）

项目使用 `electron-builder` 进行构建，这是最标准且不会有编码问题的方式：

```batch
# 进入项目目录
cd desktop

# 完整构建（会生成安装包）
npm run build

# 或者只构建未打包的版本（更快）
npm run electron:build
```

构建完成后，应用会在 `release/` 目录中。

#### 方法二：使用 PowerShell 脚本

项目提供了 `build.ps1` 脚本：

```powershell
cd desktop
.\build.ps1
```

这个脚本会自动：
1. 终止旧进程
2. 清理旧文件
3. 编译 TypeScript
4. 使用 electron-builder 打包
5. 验证构建
6. 询问是否启动

### 开发模式

```batch
# 启动开发模式（热重载）
npm run dev
```

### CMD 命令行构建指南（Windows）

#### 方法一：创建批处理脚本（推荐）

创建一个名为 `build.cmd` 的文件，内容如下：

```batch
@echo off
setlocal enabledelayedexpansion

cd /d "%~dp0"

echo ========================================
echo    Aldux Proxy 桌面应用构建工具
echo ========================================
echo.

echo [1/7] 终止相关进程...
taskkill /f /im electron.exe /t >nul 2>&1
taskkill /f /im aldux-proxy-backend.exe /t >nul 2>&1
timeout /t 2 /nobreak >nul

echo [2/7] 清理旧文件...
rmdir /s /q dist >nul 2>&1
rmdir /s /q .vite >nul 2>&1
rmdir /s /q build-output >nul 2>&1
rmdir /s /q release >nul 2>&1
rmdir /s /q release-new >nul 2>&1

echo [3/7] 编译 TypeScript...
call npx tsc
if %errorlevel% neq 0 (
    echo 编译失败！
    pause
    exit /b 1
)

call npx tsc -p tsconfig.main.json
if %errorlevel% neq 0 (
    echo 主进程编译失败！
    pause
    exit /b 1
)

echo [4/7] 构建前端...
call npx vite build
if %errorlevel% neq 0 (
    echo 前端构建失败！
    pause
    exit /b 1
)

echo [5/7] 打包 Electron 应用...
set "outputDir=build-output"
mkdir "%outputDir%" 2>nul

for /f "delims=" %%i in ('node -e "console.log(require('electron'))"') do set "electronPath=%%i"
for %%i in ("%electronPath%") do set "electronDir=%%~dpi"

xcopy /e /y "%electronDir%\*" "%outputDir%\" >nul
if %errorlevel% neq 0 (
    echo 复制 Electron 资源失败！
    pause
    exit /b 1
)

mkdir "%outputDir%\resources\app" 2>nul
xcopy /e /y "dist\main\*" "%outputDir%\resources\app\" >nul
xcopy /e /y "dist\renderer\*" "%outputDir%\resources\app\" >nul
copy "package.json" "%outputDir%\resources\app\" >nul

:: 修复 package.json 中的入口路径
powershell -Command "(Get-Content '%outputDir%\resources\app\package.json') -replace 'dist/main/index.js', 'index.js' | Set-Content '%outputDir%\resources\app\package.json'"

rename "%outputDir%\electron.exe" "Aldux Proxy.exe"

echo.
echo [6/7] 构建完成！
echo ========================================
echo   应用名称: Aldux Proxy
echo   可执行文件: %outputDir%\Aldux Proxy.exe
echo ========================================
echo.
echo [7/7] 是否启动应用？(Y/N)
set /p "startApp=请选择: "
if /i "%startApp%"=="Y" (
    start "" "%outputDir%\Aldux Proxy.exe"
)

endlocal
pause
```

#### 方法二：分步手动执行

在 CMD 中依次执行以下命令：

```cmd
:: 1. 进入项目目录
cd D:\project\GoLandProjects\src\aldux-proxy\desktop

:: 2. 终止相关进程
taskkill /f /im electron.exe /t
taskkill /f /im aldux-proxy-backend.exe /t
timeout /t 2

:: 3. 清理旧文件
rmdir /s /q dist
rmdir /s /q .vite
rmdir /s /q build-output
rmdir /s /q release
rmdir /s /q release-new

:: 4. 编译 TypeScript
npx tsc
npx tsc -p tsconfig.main.json

:: 5. 构建前端
npx vite build

:: 6. 打包应用
set outputDir=build-output
mkdir %outputDir%
for /f "delims=" %i in ('node -e "console.log(require('electron'))"') do set electronPath=%i
for %i in ("%electronPath%") do set electronDir=%~dpi
xcopy /e /y "%electronDir%\*" "%outputDir%\"
mkdir "%outputDir%\resources\app"
xcopy /e /y "dist\main\*" "%outputDir%\resources\app\"
xcopy /e /y "dist\renderer\*" "%outputDir%\resources\app\"
copy "package.json" "%outputDir%\resources\app\"
rename "%outputDir%\electron.exe" "Aldux Proxy.exe"

:: 7. 运行应用
start "" "%outputDir%\Aldux Proxy.exe"
```

#### 运行应用

构建完成后，运行以下命令启动应用：

```cmd
start "" "build-output\Aldux Proxy.exe"
```

或者直接在文件资源管理器中双击 `build-output\Aldux Proxy.exe` 文件。

### 前置要求

- Node.js >= 18.0.0
- Go >= 1.21
- npm 或 yarn

### 安装依赖

```bash
cd desktop
npm install
```

### 编译 Go 后端

```bash
cd go-backend
go build -o aldux-proxy-backend.exe main.go
```

### 开发模式

#### 方式一：使用 npm 脚本（推荐）

```bash
# 进入 desktop 目录
cd desktop

# 安装依赖（首次运行）
npm install

# 编译 Go 后端（首次运行或修改 Go 代码后）
cd go-backend
go build -o aldux-proxy-backend.exe main.go
cd ..

# 启动开发模式（会自动启动 Vite 开发服务器和 Electron）
$env:NODE_ENV="development"
npm run electron:dev
```

#### 方式二：手动启动（调试用）

```bash
# 终端 1：启动 Go 后端服务
cd go-backend
./aldux-proxy-backend.exe
# 后端服务会在 http://127.0.0.1:18080 启动

# 终端 2：启动 Vite 开发服务器
cd desktop
npm run dev
# Vite 会在 http://localhost:5173 启动

# 终端 3：启动 Electron
cd desktop
$env:NODE_ENV="development"
npx electron .
```

#### 开发环境配置

| 环境变量 | 默认值 | 说明 |
|---------|--------|------|
| `NODE_ENV` | `production` | 设置为 `development` 启用开发模式 |
| `VITE_PORT` | `5173` | Vite 开发服务器端口 |
| `BACKEND_PORT` | `18080` | Go 后端服务端口 |

#### 服务器配置

客户端默认连接的服务器地址在 `renderer/src/store/index.ts` 中配置：

```typescript
serverUrl: 'https://www.aldus.cn:8443',
```

如需连接其他服务器，可以修改此配置或在应用设置页面中更改。

#### 调试技巧

1. **打开开发者工具**：开发模式下会自动打开 Chrome DevTools
2. **查看日志**：主进程日志会输出到终端，渲染进程日志在 DevTools 中查看
3. **热更新**：修改前端代码后，Vite 会自动热更新，无需重启

### 构建生产版本

#### 推荐方式：使用 PowerShell 构建脚本（Windows）

**最简单的方法是使用我们提供的 PowerShell 构建脚本：**

```powershell
cd desktop
.\build.ps1
```

这个脚本会：
1. 终止旧进程
2. 清理旧文件
3. 编译 TypeScript
4. 构建前端
5. 打包应用
6. 修复文件编码
7. 启动应用

---

#### 通用构建命令

```bash
# 构建前端渲染进程
npm run build:renderer

# 构建 Electron 主进程
npm run build:main

# 完整构建（前端 + 主进程 + Electron 打包）
npm run build
# 或
npm run electron:build
```

#### 手动构建方法（推荐，避免 electron-builder 问题）

如果 `electron-builder` 遇到文件占用问题，可以使用以下手动构建方法：

```bash
# 1. 清理旧构建
Remove-Item -Recurse -Force -Path "dist", ".vite" -ErrorAction SilentlyContinue

# 2. 编译 TypeScript
npx tsc
npx tsc -p tsconfig.main.json

# 3. 构建前端
npx vite build

# 4. 创建输出目录
$outputDir = "build-output"
Remove-Item -Recurse -Force -Path $outputDir -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Path $outputDir | Out-Null

# 5. 复制 Electron 资源
# 使用 Node.js 找到 Electron 路径
$electronPath = node -e "console.log(require('electron'))"
$electronDir = Split-Path -Parent $electronPath
Write-Host "Electron 安装目录: $electronDir"
Copy-Item -Path (Join-Path $electronDir "*") -Destination $outputDir -Recurse -Force

# 6. 创建 resources/app 目录
$appDir = Join-Path $outputDir "resources/app"
New-Item -ItemType Directory -Path $appDir | Out-Null

# 7. 复制构建产物
Copy-Item -Path "dist/main/*" -Destination $appDir -Recurse -Force
Copy-Item -Path "dist/renderer/*" -Destination $appDir -Recurse -Force

# 8. 复制 package.json 到应用目录
Copy-Item -Path "package.json" -Destination $appDir

# 9. 重命名 electron.exe 为应用名称
Rename-Item -Path (Join-Path $outputDir "electron.exe") -NewName "Aldux Proxy.exe"

# 10. 运行应用
& (Join-Path $outputDir "Aldux Proxy.exe")
```

#### 构建故障排除

**问题**: electron-builder 报错 "The process cannot access the file because it is being used by another process"

**原因**: 之前的应用进程未完全退出，或有其他进程占用了构建目录

**解决**:

```bash
# 1. 终止所有相关进程
Get-Process | Where-Object { $_.ProcessName -match 'electron|aldux' } | ForEach-Object {
    Stop-Process -Id $_.Id -Force
}
Start-Sleep -Seconds 2

# 2. 清理旧构建目录
Remove-Item -Recurse -Force -Path "release", "release-new", "dist", ".vite" -ErrorAction SilentlyContinue
Start-Sleep -Seconds 1

# 3. 重新构建
npm run electron:build
```

**问题**: 无法删除 release 目录，提示 "系统调用级别不正确"

**解决**: 使用手动构建方法，或重启计算机后再试

**问题**: 编译后界面没有变化

**原因**: 缓存问题或构建产物未正确复制

**解决**:

```bash
# 清理缓存并重新构建
Remove-Item -Recurse -Force -Path ".vite", "dist" -ErrorAction SilentlyContinue
npx tsc -p tsconfig.main.json
npx vite build
```

#### 分系统构建

##### Windows 构建

```bash
# 构建 Windows 安装包（NSIS）
npm run electron:build -- --win

# 仅构建免安装版本
npm run electron:build -- --win portable

# 构建特定架构
npm run electron:build -- --win --x64
npm run electron:build -- --win --ia32
```

##### macOS 构建

```bash
# 构建 macOS DMG 镜像
npm run electron:build -- --mac

# 构建特定目标格式
npm run electron:build -- --mac dmg
npm run electron:build -- --mac zip
```

##### Linux 构建

```bash
# 构建 Linux AppImage
npm run electron:build -- --linux

# 构建特定目标格式
npm run electron:build -- --linux appimage
npm run electron:build -- --linux deb
npm run electron:build -- --linux rpm
```

#### 手动更新应用资源（快速测试）

如果只是修改了前端代码，不想重新打包完整安装程序，可以手动更新：

```bash
# 1. 清理旧构建
Remove-Item -Recurse -Force -Path ".vite", "dist" -ErrorAction SilentlyContinue

# 2. 编译 TypeScript
npx tsc -p tsconfig.main.json

# 3. 构建前端
npx vite build

# 4. 复制构建产物到桌面应用目录
Copy-Item -Path "dist\renderer\*" -Destination "desktop-app\resources\app\renderer\" -Recurse -Force
Copy-Item -Path "dist\main\*" -Destination "desktop-app\resources\app\main\" -Recurse -Force

# 5. 运行测试
.\desktop-app\Aldux Proxy.exe
```

#### 构建产物位置

构建完成后，产物会生成在 `release-new` 目录：

```
release-new/
├── win-unpacked/          # Windows 免安装版本（包含可执行文件）
├── aldux-proxy-desktop Setup x.x.x.exe    # Windows 安装程序
├── mac/                   # macOS 构建产物
│   └── aldux-proxy-desktop-x.x.x.dmg
└── linux/                 # Linux 构建产物
    └── aldux-proxy-desktop-x.x.x.AppImage
```

#### 构建故障排除

**问题**: 构建失败提示 "文件被占用"
**原因**: 之前的构建进程未完全退出，或应用程序正在运行
**解决**:
```bash
# 1. 关闭正在运行的应用程序
# 2. 清理旧的构建产物
rm -rf release-new
# 或（Windows PowerShell）
Remove-Item -Recurse -Force release-new
# 3. 重新构建
npm run electron:build
```

**问题**: electron-builder 缺失报错
**原因**: Node.js / npm 未加入系统 PATH，或依赖未完整安装
**解决**:
```bash
# 重新安装依赖
rm -rf node_modules package-lock.json
npm install
```

**问题**: winCodeSign 解压失败
**原因**: 权限不足或缓存损坏
**解决**:
```bash
# 以管理员身份运行命令提示符
# 清理缓存
rm -rf ~/AppData/Local/electron-builder/Cache/winCodeSign
# 重新构建
npm run electron:build
```

**问题**: 编译后界面没有变化
**原因**: 缓存问题或构建产物未正确复制
**解决**:
```bash
# 清理缓存并重新构建
Remove-Item -Recurse -Force -Path ".vite", "dist" -ErrorAction SilentlyContinue
npx tsc -p tsconfig.main.json
npx vite build
Copy-Item -Path "dist\renderer\*" -Destination "desktop-app\resources\app\renderer\" -Recurse -Force
Copy-Item -Path "dist\main\*" -Destination "desktop-app\resources\app\main\" -Recurse -Force
```

## API 接口

Go 后端提供以下 HTTP API 接口：

### POST /api/login
用户登录认证

**请求体:**
```json
{
  "username": "用户名",
  "password": "密码",
  "adminApiUrl": "管理面板API地址"
}
```

**响应:**
```json
{
  "success": true,
  "user": {
    "username": "用户名",
    "trafficTotal": 53687091200,
    "trafficUsed": 5368709120,
    "expiresAt": "2026-07-01T00:00:00Z",
    "enabled": true
  },
  "servers": [
    {
      "id": "server-1",
      "name": "美国节点 1",
      "address": "154.219.122.205",
      "port": 8443,
      "wsPath": "/ws",
      "location": "美国·洛杉矶",
      "status": "online"
    }
  ]
}
```

### POST /api/connect
连接代理服务器

**请求体:**
```json
{
  "serverId": "server-1",
  "username": "用户名",
  "password": "密码",
  "socksPort": 1080,
  "httpPort": 8080
}
```

**响应:**
```json
{
  "success": true,
  "message": "Connected successfully"
}
```

### POST /api/disconnect
断开代理连接

**响应:**
```json
{
  "success": true,
  "message": "Disconnected successfully"
}
```

### GET /api/status
获取连接状态

**响应:**
```json
{
  "connected": false,
  "serverName": ""
}
```

### GET /api/logs
获取连接日志

**响应:**
```json
{
  "logs": [
    "[2026-05-31 11:07:18] [INFO] Desktop backend API server started on :18080"
  ]
}
```

### POST /api/change-password
修改用户密码

**请求体:**
```json
{
  "username": "用户名",
  "oldPassword": "旧密码",
  "newPassword": "新密码",
  "adminApiUrl": "管理面板API地址"
}
```

**响应:**
```json
{
  "success": true,
  "message": "Password changed successfully"
}
```

## 客户端配置

### SOCKS5 代理
- 地址: `127.0.0.1`
- 端口: `1080` (可配置)

### HTTP 代理
- 地址: `127.0.0.1`
- 端口: `8080` (可配置)

## 注意事项

1. 确保 `aldux-proxy-client.exe` 客户端可执行文件与后端服务在同一目录，或正确配置路径
2. 首次使用需要配置管理面板 API 地址
3. 连接代理前请确保网络通畅且服务器节点可用
4. 远程服务器不可用时，应用会使用模拟数据进行演示

## 开发说明

### 添加新页面
1. 在 `renderer/src/pages/` 目录创建新页面组件
2. 在 `renderer/src/main.tsx` 中添加路由配置

### 修改 API 接口
1. 修改 `go-backend/main.go` 添加新的 HTTP 处理函数
2. 在 `renderer/src/utils/api.ts` 添加对应的 API 调用函数

### 状态管理
- 使用 Zustand 进行全局状态管理
- 状态定义在 `renderer/src/store/index.ts`

## License

MIT
