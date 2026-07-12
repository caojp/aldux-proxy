# 修复 Windows SOCKS5 系统代理配置

## 问题概述

用户选择 SOCKS5 代理类型后，浏览器仍以 HTTP 协议访问 SOCKS5 端口（日志显示 `version=67='C', nMethods=79='O'` = HTTP "CONNECT"），导致 SOCKS5 握手失败。

## 根本原因

`desktop/main/index.ts` 的 `setWindowsProxy()` 函数在配置 SOCKS5 代理时使用了**非标准的 Windows 注册表键**：

```typescript
// 当前（错误）的 SOCKS5 配置
await execAsync(`reg add "...Internet Settings" /v ProxyEnable /t REG_DWORD /d 1 /f`);
await execAsync(`reg add "...Internet Settings" /v SocksEnable /t REG_DWORD /d 1 /f`);   // ← 非标准键
await execAsync(`reg add "...Internet Settings" /v SocksServer /t REG_SZ /d "${proxyServer}" /f`); // ← 非标准键
```

Windows 不识别 `SocksEnable` 和 `SocksServer`。Windows 标准的 SOCKS5 代理配置格式是：

```
ProxyEnable=1
ProxyServer=socks=127.0.0.1:1080
```

由于 `ProxyServer` 未设置，Windows 启用了 HTTP 代理模式但代理地址为空/旧值，浏览器以 HTTP 方式发送请求到错误端口。

## 当前状态

- 客户端已同时启动 HTTP 代理（端口 8080）和 SOCKS5 代理（端口 1080）
- HTTP 代理工作正常
- SOCKS5 代理服务端代码正常，但系统代理配置错误导致浏览器无法正确使用 SOCKS5

## 修改方案

### 1. 修复 `desktop/main/index.ts` 的 `setWindowsProxy()` 函数

**文件**：`desktop/main/index.ts`，第 339-392 行

**改动**：修正 SOCKS5 代理的注册表配置，使用 Windows 标准 `ProxyServer` 格式：

```typescript
async function setWindowsProxy(enabled: boolean, port: number, proxyType: 'http' | 'socks5'): Promise<boolean> {
  try {
    if (enabled) {
      // 构建正确的 ProxyServer 值
      let proxyServer: string;
      if (proxyType === 'socks5') {
        proxyServer = `socks=127.0.0.1:${port}`;
      } else {
        proxyServer = `127.0.0.1:${port}`;
      }

      // 设置 ProxyEnable=1
      await execAsync(`reg add "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v ProxyEnable /t REG_DWORD /d 1 /f`);
      // 设置 ProxyServer（使用正确的格式）
      await execAsync(`reg add "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v ProxyServer /t REG_SZ /d "${proxyServer}" /f`);
      // 设置代理绕过列表
      await execAsync(`reg add "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v ProxyOverride /t REG_SZ /d "localhost;127.0.0.1;<local>" /f`);
      // 清理可能残留的非标准键
      await execAsync(`reg delete "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v SocksEnable /f 2>nul`);
      await execAsync(`reg delete "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v SocksServer /f 2>nul`);
      // 刷新系统设置
      await execAsync(`rundll32.exe user32.dll,UpdatePerUserSystemParameters`);
    } else {
      // 禁用代理：清理所有相关键
      await execAsync(`reg add "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v ProxyEnable /t REG_DWORD /d 0 /f`);
      await execAsync(`reg add "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v ProxyServer /t REG_SZ /d "" /f`);
      await execAsync(`reg delete "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v SocksEnable /f 2>nul`);
      await execAsync(`reg delete "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v SocksServer /f 2>nul`);
      await execAsync(`rundll32.exe user32.dll,UpdatePerUserSystemParameters`);
    }
    return true;
  } catch (error: any) {
    console.error('Failed to set Windows system proxy:', error.message || error);
    return false;
  }
}
```

**关键变化**：
- SOCKS5 使用 `ProxyServer=socks=127.0.0.1:1080`（Windows 标准格式）
- 删除非标准的 `SocksEnable` 和 `SocksServer` 键
- 禁用时也清理非标准键

### 2. 无需修改其他文件

- `desktop/main/preload.ts`：接口签名不变，无需修改
- `desktop/renderer/src/pages/Dashboard.tsx`：调用逻辑不变，无需修改
- `desktop/renderer/src/pages/Settings.tsx`：不涉及系统代理设置，无需修改
- 客户端 CLI 已同时启动两种代理，无需再改

## 验证步骤

1. 重新构建 Electron 主进程（`npm run build` in `desktop/`）
2. 启动桌面客户端，选择 SOCKS5 代理类型
3. 连接节点后，检查 Windows 注册表：
   ```
   reg query "HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings" /v ProxyServer
   ```
   应显示 `socks=127.0.0.1:1080`
4. 浏览器应能通过 SOCKS5 代理打开网页
5. 日志中应看到 `[SOCKS5] Handshake: version=5` 而非 `version=67`
6. 切换回 HTTP 代理类型，`ProxyServer` 应变为 `127.0.0.1:8080`
