# Aldux Proxy 管理面板技术架构文档

## 1. Architecture Design

```mermaid
graph TD
    subgraph Frontend["前端 (React + TypeScript)"]
        A[React App] --> B[API Client]
        A --> C[State Management]
        A --> D[UI Components]
        A --> E[Charts & Visualization]
    end
    
    subgraph Backend["Go Manager Service"]
        F[HTTP API Server] --> G[Auth Service]
        F --> H[User Service]
        F --> I[Node Service]
        F --> J[Audit Service]
        F --> K[Metrics Service]
    end
    
    subgraph Database["MySQL Database"]
        L[(Users)]
        M[(Nodes)]
        N[(Audit Logs)]
        O[(Traffic Logs)]
    end
    
    B --> F
    G --> L
    H --> L
    I --> M
    J --> N
    K --> O
```

## 2. Technology Description

- **Frontend**: React@18 + TypeScript@5 + Vite@5
- **Styling**: TailwindCSS@3 + PostCSS
- **State Management**: Zustand
- **Routing**: React Router DOM@6
- **Charts**: Recharts
- **Icons**: Lucide React
- **HTTP Client**: Fetch API (原生)
- **Build Tool**: Vite
- **Backend**: Go Manager Service (已存在)
- **Database**: MySQL (已存在)
- **Authentication**: JWT Token

## 3. Route Definitions

| Route | Purpose | Auth Required |
|-------|---------|---------------|
| `/login` | 登录页面 | No |
| `/dashboard` | 仪表盘首页 | Yes |
| `/users` | 用户管理列表 | Yes |
| `/users/new` | 创建用户 | Yes |
| `/users/:id/edit` | 编辑用户 | Yes |
| `/nodes` | 节点管理列表 | Yes |
| `/nodes/:id` | 节点详情 | Yes |
| `/logs/audit` | 审计日志 | Yes |
| `/logs/errors` | 错误日志 | Yes |
| `/settings/rate-limit` | 限流配置 | Yes |
| `/settings/security` | 安全设置 | Yes |
| `/profile` | 个人中心 | Yes |

## 4. API Definitions (TypeScript)

### 4.1 Types

```typescript
// User
interface User {
  id: number;
  username: string;
  email?: string;
  traffic_total: number;
  traffic_used: number;
  enabled: boolean;
  expires_at: number;
  created_at: string;
  updated_at: string;
}

// Node
interface Node {
  id: string;
  name: string;
  address: string;
  port: number;
  location: string;
  online: boolean;
  connections: number;
  traffic_upload: number;
  traffic_download: number;
  last_heartbeat?: string;
}

// Audit Log
interface AuditLog {
  id: number;
  username: string;
  operator: string;
  action: string;
  resource: string;
  resource_id: string;
  ip_address: string;
  status: boolean;
  reason: string;
  timestamp: string;
}

// Dashboard Stats
interface DashboardStats {
  online_users: number;
  online_nodes: number;
  today_traffic: number;
  system_uptime: number;
  total_users: number;
  total_nodes: number;
  traffic_chart: {
    date: string;
    upload: number;
    download: number;
  }[];
  recent_logins: {
    username: string;
    ip: string;
    time: string;
    success: boolean;
  }[];
}

// Rate Limit Config
interface RateLimitConfig {
  global_enabled: boolean;
  global_rate: number;
  global_burst: number;
  ip_enabled: boolean;
  ip_rate: number;
  ip_burst: number;
  user_enabled: boolean;
  user_rate: number;
  user_burst: number;
  auth_enabled: boolean;
  auth_rate: number;
  auth_burst: number;
  whitelist_ips: string[];
  whitelist_users: string[];
}

// API Response
interface ApiResponse<T> {
  success: boolean;
  message?: string;
  data?: T;
  total?: number;
  page?: number;
  size?: number;
}
```

### 4.2 API Endpoints

```typescript
// Auth
POST   /api/v1/auth/login          { username, password } -> { token, user_info, nodes }
POST   /api/v1/auth/logout         {} -> { message }
POST   /api/v1/auth/refresh        {} -> { token, expires_at }

// Users
GET    /api/v1/users               ?page=&size=&search=&status= -> User[]
GET    /api/v1/users/:id           -> User
POST   /api/v1/users               { username, password, traffic_total, expire_days } -> User
PUT    /api/v1/users/:id           { ...user_fields } -> User
DELETE /api/v1/users/:id           -> { message }
POST   /api/v1/users/:id/reset     -> { message }

// Nodes
GET    /api/v1/nodes               ?page=&size=&status= -> Node[]
GET    /api/v1/nodes/online        -> Node[]
GET    /api/v1/nodes/:id           -> Node

// Logs
GET    /api/v1/logs/audit          ?page=&size=&username=&action=&start=&end= -> AuditLog[]
GET    /api/v1/logs/errors         ?page=&size=&level=&node= -> ErrorLog[]
GET    /api/v1/logs/recent         -> ErrorLog[]

// Settings
GET    /api/v1/admin/rate-limit/status   -> RateLimitStatus
GET    /api/v1/admin/rate-limit/config   -> RateLimitConfig
POST   /api/v1/admin/rate-limit/config   RateLimitConfig -> { message }
POST   /api/v1/admin/rate-limit/reset    { type, ip?, username? } -> { message }

// Profile
GET    /api/v1/user/profile        -> User
POST   /api/v1/user/password       { old_password, new_password } -> { message }

// Dashboard
GET    /api/v1/dashboard/stats     -> DashboardStats
```

## 5. Project Structure

```
web-admin/
├── public/
│   └── favicon.ico
├── src/
│   ├── api/
│   │   ├── client.ts          # API 客户端
│   │   ├── auth.ts            # 认证 API
│   │   ├── users.ts           # 用户 API
│   │   ├── nodes.ts           # 节点 API
│   │   ├── logs.ts            # 日志 API
│   │   └── settings.ts        # 设置 API
│   ├── components/
│   │   ├── layout/
│   │   │   ├── Sidebar.tsx    # 侧边栏
│   │   │   ├── Header.tsx     # 顶部导航
│   │   │   └── Layout.tsx     # 布局容器
│   │   ├── ui/
│   │   │   ├── Button.tsx     # 按钮组件
│   │   │   ├── Input.tsx      # 输入框
│   │   │   ├── Table.tsx      # 数据表格
│   │   │   ├── Modal.tsx      # 模态框
│   │   │   ├── Card.tsx       # 卡片
│   │   │   ├── Badge.tsx      # 标签
│   │   │   └── Select.tsx     # 选择器
│   │   └── charts/
│   │       └── TrafficChart.tsx
│   ├── pages/
│   │   ├── Login.tsx          # 登录页
│   │   ├── Dashboard.tsx      # 仪表盘
│   │   ├── Users.tsx          # 用户列表
│   │   ├── UserEdit.tsx       # 用户编辑
│   │   ├── Nodes.tsx          # 节点列表
│   │   ├── NodeDetail.tsx     # 节点详情
│   │   ├── AuditLogs.tsx      # 审计日志
│   │   ├── ErrorLogs.tsx      # 错误日志
│   │   ├── RateLimit.tsx      # 限流配置
│   │   ├── Security.tsx       # 安全设置
│   │   └── Profile.tsx        # 个人中心
│   ├── stores/
│   │   └── useAuthStore.ts    # 认证状态
│   ├── hooks/
│   │   ├── useApi.ts          # API Hook
│   │   └── useTable.ts        # 表格 Hook
│   ├── utils/
│   │   ├── format.ts          # 格式化工具
│   │   └── constants.ts       # 常量
│   ├── types/
│   │   └── index.ts           # 类型定义
│   ├── App.tsx                # 根组件
│   ├── main.tsx               # 入口文件
│   └── index.css              # 全局样式
├── index.html
├── package.json
├── tsconfig.json
├── vite.config.ts
├── tailwind.config.js
└── postcss.config.js
```

## 6. State Management (Zustand)

```typescript
// stores/useAuthStore.ts
interface AuthState {
  token: string | null;
  user: User | null;
  isAuthenticated: boolean;
  login: (token: string, user: User) => void;
  logout: () => void;
  refreshToken: () => Promise<void>;
}
```

## 7. Security Considerations

1. **JWT Token 安全**：
   - Token 存储在 localStorage（开发）或 HttpOnly Cookie（生产）
   - Token 过期自动刷新
   - 登出时清除 Token 并加入黑名单

2. **API 请求安全**：
   - 所有请求携带 Authorization Header
   - 请求拦截器统一处理 401 响应
   - 响应拦截器统一处理错误提示

3. **路由安全**：
   - 私有路由需要认证检查
   - 登录页面已登录用户自动跳转

4. **输入验证**：
   - 所有用户输入前端验证
   - 敏感操作二次确认
