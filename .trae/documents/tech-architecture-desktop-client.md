# Aldux Proxy 桌面客户端技术架构文档

## 1. Architecture Design

```mermaid
graph TB
    subgraph Frontend [Electron 前端]
        UI[React UI 层]
        State[Zustand 状态管理]
        IPCMain[IPC 主进程]
    end
    
    subgraph Backend [Go 后端服务]
        ProxyCore[代理核心逻辑]
        APIServer[HTTP API 服务]
        WebSocket[WebSocket 客户端]
    end
    
    subgraph Server [远程服务器]
        AdminAPI[管理面板 API]
        ProxyServer[代理服务器]
    end
    
    UI --> State
    UI --> IPCMain
    IPCMain --> APIServer
    APIServer --> ProxyCore
    APIServer --> AdminAPI
    ProxyCore --> WebSocket
    WebSocket --> ProxyServer
```

## 2. Technology Description

### 2.1 技术栈选择
- **桌面框架**：Electron@28 + Electron Builder
- **前端框架**：React@18 + TypeScript@5
- **构建工具**：Vite@5
- **状态管理**：Zustand@4
- **样式方案**：TailwindCSS@3
- **图标库**：Lucide React
- **后端服务**：Go 内嵌 HTTP 服务器
- **通信方式**：Electron IPC + HTTP API

### 2.2 架构说明
1. **Electron 主进程**：负责窗口管理、系统托盘、自动更新
2. **React 渲染进程**：负责 UI 界面、用户交互
3. **Go 后端服务**：作为子进程运行，提供代理功能和 API
4. **IPC 通信**：渲染进程与主进程通信
5. **HTTP API**：渲染进程与 Go 后端通信

## 3. Route Definitions

| Route | Purpose |
|-------|---------|
| /login | 登录页面 |
| /dashboard | 主面板（连接控制、流量统计） |
| /settings | 设置页面 |
| /about | 关于页面 |

## 4. API Definitions

### 4.1 Go 后端 API

```typescript
// 用户登录
interface LoginRequest {
  username: string;
  password: string;
}

interface LoginResponse {
  success: boolean;
  user: UserInfo;
  servers: ServerInfo[];
}

interface UserInfo {
  username: string;
  trafficTotal: number;
  trafficUsed: number;
  expiresAt: string;
  enabled: boolean;
}

interface ServerInfo {
  id: string;
  name: string;
  address: string;
  port: number;
  wsPath: string;
  location: string;
  status: 'online' | 'offline';
}

// 连接控制
interface ConnectRequest {
  serverId: string;
  username: string;
  password: string;
  socksPort: number;
  httpPort: number;
}

interface ConnectResponse {
  success: boolean;
  message: string;
}

// 连接状态
interface ConnectionStatus {
  connected: boolean;
  serverName: string;
  uptime: number;
  uploadSpeed: number;
  downloadSpeed: number;
}

// 日志
interface LogEntry {
  timestamp: string;
  level: 'info' | 'warn' | 'error' | 'debug';
  message: string;
}

// 修改密码
interface ChangePasswordRequest {
  oldPassword: string;
  newPassword: string;
}

interface ChangePasswordResponse {
  success: boolean;
  message: string;
}
```

## 5. Project Structure

```
aldux-proxy/
├── desktop/                    # 桌面客户端目录
│   ├── main/                   # Electron 主进程
│   │   ├── main.ts            # 主进程入口
│   │   ├── tray.ts            # 系统托盘
│   │   └── updater.ts         # 自动更新
│   ├── renderer/               # React 渲染进程
│   │   ├── src/
│   │   │   ├── components/    # 组件
│   │   │   ├── pages/         # 页面
│   │   │   ├── store/         # Zustand 状态
│   │   │   ├── hooks/         # 自定义 hooks
│   │   │   ├── utils/         # 工具函数
│   │   │   └── types/         # 类型定义
│   │   └── index.html
│   ├── go-backend/            # Go 后端服务
│   │   ├── api/               # HTTP API
│   │   ├── proxy/             # 代理控制
│   │   └── main.go
│   ├── package.json
│   ├── vite.config.ts
│   ├── electron-builder.json
│   └── tsconfig.json
└── ...
```

## 6. Data Model

### 6.1 本地存储数据模型

```typescript
// 用户配置
interface AppConfig {
  username: string;
  password: string;  // 加密存储
  rememberPassword: boolean;
  autoLogin: boolean;
  socksPort: number;
  httpPort: number;
  selectedServer: string;
  autoConnect: boolean;
}

// 连接状态
interface ConnectionState {
  connected: boolean;
  connecting: boolean;
  disconnecting: boolean;
  currentServer: ServerInfo | null;
  startTime: number | null;
  logs: LogEntry[];
}

// 流量统计
interface TrafficStats {
  total: number;      // 总流量（字节）
  used: number;       // 已用流量（字节）
  remaining: number;  // 剩余流量（字节）
  percentage: number; // 使用百分比
}
```

### 6.2 配置文件加密
- 使用 AES-256-GCM 加密敏感配置（密码）
- 加密密钥存储在系统密钥链（Keychain/Keyring）
- 配置文件路径：`~/.aldux-proxy/config.json`

## 7. Core Modules

### 7.1 代理控制模块
- 启动/停止 Go 代理进程
- 监控代理状态
- 捕获代理输出日志

### 7.2 API 通信模块
- 与管理面板 API 通信（登录、获取用户信息、修改密码）
- 与本地 Go 后端通信（连接控制、状态查询）

### 7.3 日志模块
- 收集代理输出日志
- 分级显示（INFO/WARN/ERROR/DEBUG）
- 支持搜索和导出

### 7.4 自动更新模块
- 检查新版本
- 下载更新包
- 静默安装更新

## 8. Security Considerations

1. **密码存储**：使用系统密钥链加密存储，不明文保存
2. **通信加密**：所有 API 通信使用 HTTPS
3. **配置加密**：敏感配置文件加密存储
4. **权限控制**：代理端口只监听 localhost，防止外部访问
5. **日志脱敏**：日志中不包含敏感信息（密码等）

## 9. Build & Distribution

- **Windows**: NSIS 安装包 (.exe)
- **macOS**: DMG 镜像 + 签名
- **Linux**: AppImage / deb / rpm
- 自动更新使用 electron-updater
