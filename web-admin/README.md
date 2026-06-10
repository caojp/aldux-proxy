# Aldux Proxy Web 管理端

Aldux Proxy Web 管理端是一个基于 React + TypeScript 开发的管理后台系统，用于管理代理服务的用户、节点、限流配置等功能。

## 功能特性

- ✅ 用户管理（增删改查）
- ✅ 节点管理（监控、删除）
- ✅ 限流配置（全局/IP/用户限流）
- ✅ 安全设置（密码策略、会话超时）
- ✅ 审计日志查看
- ✅ 错误日志查看
- ✅ 会话管理
- ✅ TOTP 双因素认证
- ✅ 用户个人资料管理

## 技术栈

- **前端框架**: React 18 + TypeScript
- **构建工具**: Vite
- **样式方案**: TailwindCSS
- **状态管理**: Zustand
- **路由**: React Router
- **图标库**: Lucide React
- **HTTP 客户端**: Axios

## 项目结构

```
web-admin/
├── public/
│   └── favicon.svg       # 网站图标
├── src/
│   ├── api/              # API 接口定义
│   │   └── client.ts     # HTTP 客户端和 API 方法
│   ├── components/       # 通用组件
│   │   ├── layout/       # 布局组件
│   │   │   ├── Header.tsx
│   │   │   ├── Sidebar.tsx
│   │   │   └── Layout.tsx
│   │   ├── Button.tsx    # 按钮组件
│   │   ├── Input.tsx     # 输入框组件
│   │   ├── Modal.tsx     # 弹窗组件
│   │   ├── Empty.tsx     # 空状态组件
│   │   ├── ProtectedRoute.tsx  # 路由守卫
│   │   ├── SliderCaptcha.tsx   # 滑块验证码
│   │   └── Toast.tsx     # 消息提示组件
│   ├── hooks/            # 自定义 Hooks
│   │   └── useTheme.ts   # 主题 Hook
│   ├── lib/              # 工具库
│   │   └── utils.ts      # 工具函数
│   ├── pages/            # 页面组件
│   │   ├── Login.tsx         # 登录页面
│   │   ├── Dashboard.tsx     # 仪表盘
│   │   ├── Users.tsx         # 用户管理
│   │   ├── Nodes.tsx         # 节点管理
│   │   ├── AuditLogs.tsx     # 审计日志
│   │   ├── ErrorLogs.tsx     # 错误日志
│   │   ├── RateLimit.tsx     # 限流配置
│   │   ├── Security.tsx      # 安全设置
│   │   ├── Sessions.tsx      # 会话管理
│   │   ├── TOTPSettings.tsx  # TOTP 设置
│   │   └── Profile.tsx       # 个人资料
│   ├── stores/           # Zustand 状态管理
│   │   └── useAuthStore.ts   # 认证状态
│   ├── types/            # TypeScript 类型定义
│   │   └── index.ts      # 类型声明
│   ├── App.tsx           # 应用入口组件
│   ├── main.tsx          # React 入口
│   └── index.css         # 全局样式
├── .env.production      # 生产环境配置
├── index.html           # HTML 模板
├── package.json         # 项目配置
├── tsconfig.json        # TypeScript 配置
├── vite.config.ts       # Vite 配置
├── tailwind.config.js   # TailwindCSS 配置
└── postcss.config.js    # PostCSS 配置
```

## 快速开始

### 前置要求

- Node.js >= 18.0.0
- npm 或 yarn

### 安装依赖

```bash
cd web-admin
npm install
```

### 开发模式

```bash
# 启动开发服务器，默认端口 5173
npm run dev
```

访问 http://localhost:5173 即可查看管理后台。

### 构建生产版本

```bash
# 构建生产版本
npm run build

# 构建产物会生成在 dist 目录
```

### 预览生产版本

```bash
# 启动预览服务器
npm run preview
```

## 配置说明

### 环境变量

在 `.env.production` 文件中配置 API 地址：

```env
VITE_API_BASE_URL=https://your-server:9090
```

开发模式下，Vite 会使用 vite.config.ts 中的代理配置。

### 开发代理配置

在 `vite.config.ts` 中配置开发代理：

```typescript
server: {
  proxy: {
    '/api': {
      target: 'https://your-server:9090',
      changeOrigin: true,
      secure: false,
    },
  },
}
```

## 页面路由

| 路由 | 页面 | 说明 |
|------|------|------|
| `/` | Dashboard | 仪表盘（默认首页） |
| `/login` | Login | 登录页面 |
| `/dashboard` | Dashboard | 仪表盘 |
| `/users` | Users | 用户管理 |
| `/nodes` | Nodes | 节点管理 |
| `/logs/audit` | AuditLogs | 审计日志 |
| `/logs/errors` | ErrorLogs | 错误日志 |
| `/settings/rate-limit` | RateLimit | 限流配置 |
| `/settings/security` | Security | 安全设置 |
| `/sessions` | Sessions | 会话管理 |
| `/totp` | TOTPSettings | TOTP 设置 |
| `/profile` | Profile | 个人资料 |

## API 接口

### 认证接口

| 接口 | 方法 | 说明 |
|------|------|------|
| `/api/v1/auth/login` | POST | 用户登录 |
| `/api/v1/auth/logout` | POST | 用户登出 |
| `/api/v1/auth/refresh` | POST | 刷新 Token |

### 用户接口

| 接口 | 方法 | 说明 |
|------|------|------|
| `/api/v1/users` | GET | 获取用户列表 |
| `/api/v1/users/{id}` | GET | 获取单个用户 |
| `/api/v1/users` | POST | 创建用户 |
| `/api/v1/users/{id}` | PUT | 更新用户 |
| `/api/v1/users/{id}` | DELETE | 删除用户 |

### 节点接口

| 接口 | 方法 | 说明 |
|------|------|------|
| `/api/v1/nodes` | GET | 获取节点列表 |
| `/api/v1/nodes/{id}` | GET | 获取单个节点 |
| `/api/v1/nodes/{id}` | DELETE | 删除节点 |

### 限流接口

| 接口 | 方法 | 说明 |
|------|------|------|
| `/api/v1/admin/rate-limit/config` | GET | 获取限流配置 |
| `/api/v1/admin/rate-limit/config` | POST | 更新限流配置 |
| `/api/v1/admin/rate-limit/reset` | POST | 重置限流器 |

### 安全接口

| 接口 | 方法 | 说明 |
|------|------|------|
| `/api/v1/admin/security/config` | GET | 获取安全配置 |
| `/api/v1/admin/security/config` | POST | 更新安全配置 |

### 日志接口

| 接口 | 方法 | 说明 |
|------|------|------|
| `/api/v1/logs/errors` | GET | 获取错误日志 |
| `/api/v1/logs/audit` | GET | 获取审计日志 |

## 构建故障排除

**问题**: 构建失败提示 "TypeScript error"
**原因**: TypeScript 类型检查失败
**解决**:
```bash
# 检查 TypeScript 错误
npx tsc --noEmit
# 修复类型错误后重新构建
npm run build
```

**问题**: 开发服务器无法启动
**原因**: 端口被占用或依赖未安装完整
**解决**:
```bash
# 检查端口占用
netstat -ano | findstr :5173
# 杀死占用端口的进程
taskkill /F /PID <PID>
# 或更换端口
npm run dev -- --port 5174
```

**问题**: API 请求失败
**原因**: 后端服务未启动或 API 地址配置错误
**解决**:
```bash
# 确保后端服务正在运行
# 检查 API 地址配置是否正确
cat .env.production
```

## 开发说明

### 添加新页面

1. 在 `src/pages/` 目录创建新页面组件
2. 在 `src/App.tsx` 中添加路由配置
3. 在 `src/components/layout/Sidebar.tsx` 中添加侧边栏菜单

### 添加新 API

1. 在 `src/types/index.ts` 中添加类型定义
2. 在 `src/api/client.ts` 中添加 API 调用方法
3. 在页面组件中调用 API

### 状态管理

- 使用 Zustand 进行全局状态管理
- 认证状态定义在 `src/stores/useAuthStore.ts`

## License

MIT
