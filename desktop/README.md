# Aldux Proxy 桌面客户端

Aldux Proxy 桌面客户端是一个基于 Electron + React + Go 开发的跨平台代理客户端，提供安全、快速、稳定的代理服务。

## 功能特性

- ✅ 用户登录认证
- ✅ 服务器节点选择
- ✅ 一键连接/断开代理
- ✅ 实时流量统计
- ✅ 连接日志查看
- ✅ 密码修改功能
- ✅ 网络配置设置
- ✅ 自动更新检查
- ✅ 系统托盘支持
- ✅ 深色科技风格UI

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
├── package.json         # 项目配置
├── tsconfig.json        # TypeScript 配置
├── tsconfig.main.json   # 主进程 TypeScript 配置
├── vite.config.ts       # Vite 配置
├── tailwind.config.js   # TailwindCSS 配置
└── postcss.config.js    # PostCSS 配置
```

## 快速开始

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

```bash
# 启动 Go 后端服务
cd go-backend
./aldux-proxy-backend.exe

# 新开终端，启动前端开发服务器
cd desktop
npm run dev
```

### 构建生产版本

```bash
# 构建前端和主进程
npm run build

# 构建 Electron 应用
npm run electron:build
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
