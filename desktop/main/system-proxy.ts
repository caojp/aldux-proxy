import os from 'os';
import { execSync } from 'child_process';

import { execAsync, execQuiet, execWindowsConsole, shellQuote } from './shell';
import type { NetworkCheckItem, ProxyStatus, ProxyType, ResetResult } from './types';

/**
 * 系统代理管理（Windows / macOS / Linux）。
 *
 * 设计：把"平台差异"收敛到一个策略接口 SystemProxyController，
 * 每个平台一个实现；上层只调用 `getProxyController()` 拿到的抽象。
 *
 * 此前 19 处 `os.platform()` 分支、7 份重复的"是否指向本机"正则、
 * 3 份重复的 macOS 网络服务枚举散落在 index.ts 各处（约 750 行）。
 * 新增平台只需实现该接口并注册，无需改动任何既有调用点（开闭原则）。
 */

// ---------------------------------------------------------------------------
// 平台判定工具（消除 7 处重复正则）
// ---------------------------------------------------------------------------

/** `127.0.0.1:7890` / `localhost:7890` —— 带端口形式 */
const LOCAL_WITH_PORT = /^(127\.0\.0\.1|localhost):\d+$/i;
/** `127.0.0.1` / `localhost` —— 纯主机名形式 */
const LOCAL_HOST_ONLY = /^(127\.0\.0\.1|localhost)$/i;

/** 系统代理地址是否指向本机（带端口）。 */
export function isLocalProxyAddress(value: string): boolean {
  return LOCAL_WITH_PORT.test(String(value || '').trim());
}

/** 代理服务器主机名是否为本机。 */
export function isLocalHost(value: string): boolean {
  return LOCAL_HOST_ONLY.test(String(value || '').trim());
}

/** `networksetup` 输出里的 `Enabled: Yes/No`。 */
function isProxyEnabled(output: string): boolean {
  return /Enabled:\s*Yes/i.test(output);
}

/** `networksetup` 输出里提取 Server。 */
function parseProxyServer(output: string): string {
  return (output.match(/Server:\s*(\S+)/i) || [])[1] || '';
}

/** `networksetup` 输出里提取 Port。 */
function parseProxyPort(output: string): string {
  return (output.match(/Port:\s*(\d+)/i) || [])[1] || '';
}

/** gsettings 输出里去掉引号。 */
function stripQuotes(value: string): string {
  return String(value || '').replace(/['"]/g, '').trim();
}

// ---------------------------------------------------------------------------
// Windows
// ---------------------------------------------------------------------------

const WIN_REG_BASE = 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings';

/** 读取一个注册表值；不存在或读取失败返回空串。 */
async function readRegValue(key: string): Promise<string> {
  try {
    const { stdout } = await execAsync(`reg query "${WIN_REG_BASE}" /v ${key}`);
    const m = stdout.match(new RegExp(`${key}\\s+REG_(?:SZ|DWORD)\\s+(.+)`, 'i'));
    return m ? m[1].trim() : '';
  } catch {
    return '';
  }
}

async function readWindowsProxyEnable(): Promise<boolean> {
  const raw = await readRegValue('ProxyEnable');
  const m = raw.match(/0x(\d+)/i);
  return m ? m[1] === '1' : raw === '1';
}

async function readWindowsProxyServer(): Promise<string> {
  return readRegValue('ProxyServer');
}

/** 刷新 WinINet 设置，让代理改动立即生效。 */
async function flushWinINet(): Promise<void> {
  await execQuiet('rundll32.exe user32.dll,UpdatePerUserSystemParameters');
}

/** 删除若干非标准键（其他软件留下的脏数据），失败可忽略。 */
async function deleteRegValues(keys: string[]): Promise<string[]> {
  const removed: string[] = [];
  for (const key of keys) {
    if (await execQuiet(`reg delete "${WIN_REG_BASE}" /v ${key} /f`)) removed.push(`${key} removed`);
  }
  return removed;
}

// ---------------------------------------------------------------------------
// Windows WinHTTP 代理（netsh winhttp show proxy / reset proxy）
// 与 WinINet（注册表）是两套独立配置：系统服务、部分命令行程序只认 WinHTTP。
// ---------------------------------------------------------------------------

/** WinHTTP 代理配置信息。 */
export interface WinHttpProxyInfo {
  /** 是否配置了代理服务器 */
  configured: boolean;
  /** 代理服务器（host:port） */
  server: string;
  /** 绕过列表 */
  bypass: string;
  /** 是否指向本机（= 本应用或同类工具留下的残留） */
  local: boolean;
  /** 原始输出（已按控制台代码页解码） */
  raw: string;
  /** 读取失败信息 */
  error?: string;
}

/** 解析 `netsh winhttp show proxy` 的输出。 */
function parseWinHttpProxyOutput(raw: string): WinHttpProxyInfo {
  const text = String(raw || '');
  const direct = /直接访问|Direct access|no proxy server/i.test(text);

  // 优先取 host:port 形式的代理地址；个别情况下只有主机名（默认 80 端口），再按标签行兜底
  let server = '';
  const addr = text.match(/([A-Za-z0-9._-]+|\d{1,3}(?:\.\d{1,3}){3})\s*:\s*(\d{1,5})/);
  if (addr) {
    server = `${addr[1]}:${addr[2]}`;
  } else if (!direct) {
    const labelled = text.match(/(?:代理服务器|Proxy\s*Server(?:\(s\))?)\s*[:：]\s*([^\s]+)/i);
    if (labelled) server = labelled[1].trim();
  }

  const bypassMatch = text.match(/(?:绕过列表|Bypass\s*List)\s*[:：]\s*(.+)/i);
  const configured = !direct && !!server;

  return {
    configured,
    server,
    bypass: bypassMatch ? bypassMatch[1].trim() : '',
    local: configured && isLocalProxyAddress(server),
    raw: text.trim(),
  };
}

/** 读取 WinHTTP 代理配置。 */
export async function readWinHttpProxy(): Promise<WinHttpProxyInfo> {
  try {
    const raw = await execWindowsConsole('netsh winhttp show proxy', 8000);
    return parseWinHttpProxyOutput(raw);
  } catch (e: any) {
    const err = Buffer.isBuffer(e?.stderr) ? e.stderr.toString('utf8') : String(e?.stderr || e?.message || e);
    return { configured: false, server: '', bypass: '', local: false, raw: '', error: err };
  }
}

/** 检测 WinHTTP 代理是否指向本机（本应用残留）。 */
export async function detectWinHttpLocalProxy(): Promise<{ found: boolean; detail: string }> {
  const info = await readWinHttpProxy();
  const found = !info.error && info.configured && info.local;
  return { found, detail: found ? info.server : '' };
}

/**
 * 执行 `netsh winhttp reset proxy`（恢复为直接访问）。
 * 该命令需要管理员权限：普通权限失败时再尝试一次提权执行（会弹 UAC）。
 * 仅在确认存在 WinHTTP 代理残留时调用，避免无谓的授权弹窗。
 */
export async function resetWinHttpProxy(): Promise<ResetResult> {
  let firstError = '';
  try {
    await execAsync('netsh winhttp reset proxy', { timeout: 10000 });
  } catch (e: any) {
    firstError = String(e?.stderr || e?.message || e);
  }

  const afterDirect = await readWinHttpProxy();
  if (!afterDirect.error && !afterDirect.configured) {
    return { ok: true, detail: 'netsh winhttp reset proxy' };
  }

  try {
    const ps = "Start-Process -FilePath 'netsh.exe' -ArgumentList 'winhttp reset proxy' -Verb RunAs -WindowStyle Hidden -Wait";
    await execAsync(`powershell -NoProfile -NonInteractive -Command "${ps}"`, { timeout: 60000 });
    await new Promise((resolve) => setTimeout(resolve, 500));
    const verified = await readWinHttpProxy();
    if (!verified.error && !verified.configured) {
      return { ok: true, detail: 'netsh winhttp reset proxy (elevated)' };
    }
    return {
      ok: false,
      detail: `提权重置后仍保留代理配置: ${verified.server || verified.raw || '未知'}${firstError ? ` | 首次失败: ${firstError}` : ''}`,
    };
  } catch (e: any) {
    const msg = String(e?.stderr || e?.message || e);
    return {
      ok: false,
      detail: `${firstError ? `首次失败: ${firstError} | ` : ''}提权重置失败（可能取消了管理员授权）: ${msg}`,
    };
  }
}

const windowsController: SystemProxyController = {
  platform: 'win32',
  supported: true,

  async set(enabled, port, proxyType) {
    try {
      console.log(`[Proxy][win] set enabled=${enabled} port=${port} type=${proxyType}`);
      if (enabled) {
        // 统一使用 HTTP 格式，混合代理端口自动检测 SOCKS5/HTTP 协议
        const proxyServerValue = `127.0.0.1:${port}`;
        await execAsync(`reg add "${WIN_REG_BASE}" /v ProxyEnable /t REG_DWORD /d 1 /f`);
        await execAsync(`reg add "${WIN_REG_BASE}" /v ProxyServer /t REG_SZ /d "${proxyServerValue}" /f`);
        await execAsync(`reg add "${WIN_REG_BASE}" /v ProxyOverride /t REG_SZ /d "localhost;127.0.0.1;<local>" /f`);
        await deleteRegValues(['SocksEnable', 'SocksServer']);
        await flushWinINet();
        console.log(`[Proxy][win] enabled (${proxyType}: ${proxyServerValue})`);
      } else {
        await execAsync(`reg add "${WIN_REG_BASE}" /v ProxyEnable /t REG_DWORD /d 0 /f`);
        await execAsync(`reg add "${WIN_REG_BASE}" /v ProxyServer /t REG_SZ /d "" /f`);
        await deleteRegValues(['SocksEnable', 'SocksServer']);
        await flushWinINet();
        console.log('[Proxy][win] disabled');
      }
      return true;
    } catch (error: any) {
      console.error('[Proxy][win] set failed:', error?.message || error);
      return false;
    }
  },

  async status() {
    return { enabled: await readWindowsProxyEnable(), supported: true };
  },

  async inspect() {
    const started = Date.now();
    const name = '注册表: ProxyEnable / ProxyServer';
    const items: NetworkCheckItem[] = [];
    try {
      const [proxyEnable, proxyServer, proxyOverride] = await Promise.all([
        readWindowsProxyEnable(),
        readWindowsProxyServer(),
        readRegValue('ProxyOverride'),
      ]);
      const isLocal = isLocalProxyAddress(proxyServer);
      items.push({
        id: 'registry',
        name,
        status: !proxyEnable ? 'success' : isLocal ? 'warning' : 'info',
        value: `ProxyEnable=${proxyEnable ? 1 : 0}; ProxyServer="${proxyServer}"; Override="${proxyOverride}"`,
        message: !proxyEnable
          ? '系统代理已关闭 ✅'
          : isLocal
            ? `系统代理指向本机 ${proxyServer}，若未连接代理则可能导致无法上网 ⚠️`
            : `系统代理已启用: ${proxyServer}`,
        durationMs: Date.now() - started,
        fixable: true,
      });
    } catch (e: any) {
      items.push({
        id: 'registry',
        name,
        status: 'error',
        message: `读取失败: ${e?.message || e}`,
        durationMs: Date.now() - started,
        fixable: true,
      });
    }

    // WinHTTP 代理：系统服务 / 部分命令行程序只认这套配置，需单独检查
    const winhttpStarted = Date.now();
    const winhttp = await readWinHttpProxy();
    if (winhttp.error) {
      items.push({
        id: 'winhttp',
        name: 'WinHTTP 代理 (netsh winhttp show proxy)',
        status: 'info',
        message: `读取失败: ${winhttp.error}；可在命令行执行 netsh winhttp show proxy 手动确认`,
        durationMs: Date.now() - winhttpStarted,
      });
    } else {
      items.push({
        id: 'winhttp',
        name: 'WinHTTP 代理 (netsh winhttp show proxy)',
        status: !winhttp.configured ? 'success' : winhttp.local ? 'warning' : 'info',
        value: winhttp.configured
          ? `ProxyServer=${winhttp.server}${winhttp.bypass ? `; Bypass=${winhttp.bypass}` : ''}`
          : '直接访问（未配置代理服务器）',
        message: !winhttp.configured
          ? 'WinHTTP 未使用代理，系统服务可正常直连 ✅'
          : winhttp.local
            ? 'WinHTTP 代理指向本机端口，若代理未连接会导致部分系统程序无法联网；点击「修复」执行 netsh winhttp reset proxy 即可恢复（可能需要管理员授权）⚠️'
            : `WinHTTP 已启用代理 ${winhttp.server}（非本机地址），看起来是您自己配置的，不会自动修改`,
        durationMs: Date.now() - winhttpStarted,
        fixable: winhttp.local,
      });
    }

    return items;
  },

  async detectLocal() {
    const [proxyEnable, proxyServer] = await Promise.all([
      readWindowsProxyEnable(),
      readWindowsProxyServer(),
    ]);
    const isLocal = proxyEnable && isLocalProxyAddress(proxyServer);
    return { found: isLocal, detail: isLocal ? proxyServer : '' };
  },

  async reset() {
    const steps: string[] = [];
    try {
      await execAsync(`reg add "${WIN_REG_BASE}" /v ProxyEnable /t REG_DWORD /d 0 /f`);
      steps.push('ProxyEnable=0');
      await execAsync(`reg add "${WIN_REG_BASE}" /v ProxyServer /t REG_SZ /d "" /f`);
      steps.push('ProxyServer=""');
      if (await execQuiet(`reg add "${WIN_REG_BASE}" /v ProxyOverride /t REG_SZ /d "" /f`)) {
        steps.push('ProxyOverride=""');
      }
      steps.push(...(await deleteRegValues(['SocksEnable', 'SocksServer', 'SocksVersion', 'AutoConfigURL', 'AutoDetect'])));
      await flushWinINet();
      // WinHTTP 是独立配置：只清理指向本机的残留，避免覆盖用户自建代理（该命令需管理员权限）
      const winhttp = await readWinHttpProxy();
      if (winhttp.configured && winhttp.local) {
        const w = await resetWinHttpProxy();
        steps.push(w.ok ? 'WinHTTP proxy reset' : `WinHTTP proxy reset failed: ${w.detail}`);
      }
      // 同步本应用的记录，避免后续"断开"逻辑又把旧值写回去
      clearProxyTarget();
      return { ok: true, detail: steps.join('; ') };
    } catch (e: any) {
      return { ok: false, detail: `${steps.join('; ')} | FAILED: ${e?.message || String(e)}` };
    }
  },

  restoreSync() {
    execSync(`reg add "${WIN_REG_BASE}" /v ProxyEnable /t REG_DWORD /d 0 /f`, {
      stdio: 'ignore',
      timeout: 3000,
    });
  },
};

// ---------------------------------------------------------------------------
// macOS
// ---------------------------------------------------------------------------

/** 列出所有启用的网络服务。首行是说明文字，带 * 前缀的服务表示已停用。 */
async function listMacNetworkServices(): Promise<string[]> {
  const { stdout } = await execAsync('networksetup -listallnetworkservices');
  return stdout
    .split('\n')
    .slice(1)
    .map((s) => s.trim())
    .filter((s) => s && !s.startsWith('*'));
}

/** macOS 上支持的三种代理类型：flag + 展示名。 */
const MAC_PROXY_KINDS: Array<[string, string]> = [
  ['-getwebproxy', 'HTTP'],
  ['-getsecurewebproxy', 'HTTPS'],
  ['-getsocksfirewallproxy', 'SOCKS'],
];

/** 读取某个网络服务某一类代理的原始输出。 */
async function readMacProxyEntry(service: string, flag: string): Promise<string> {
  try {
    const { stdout } = await execAsync(`networksetup ${flag} ${shellQuote(service)}`);
    return stdout;
  } catch {
    return '';
  }
}

const macosController: SystemProxyController = {
  platform: 'darwin',
  supported: true,

  async set(enabled, port, proxyType) {
    try {
      const services = await listMacNetworkServices();
      if (services.length === 0) {
        console.error('[Proxy][mac] no network services found');
        return false;
      }

      for (const serviceName of services) {
        try {
          if (enabled) {
            if (proxyType === 'http') {
              await execAsync(`networksetup -setwebproxy ${shellQuote(serviceName)} 127.0.0.1 ${port}`);
              await execAsync(`networksetup -setwebproxystate ${shellQuote(serviceName)} on`);
              await execAsync(`networksetup -setsecurewebproxy ${shellQuote(serviceName)} 127.0.0.1 ${port}`);
              await execAsync(`networksetup -setsecurewebproxystate ${shellQuote(serviceName)} on`);
            } else {
              await execAsync(`networksetup -setsocksfirewallproxy ${shellQuote(serviceName)} 127.0.0.1 ${port}`);
              await execAsync(`networksetup -setsocksfirewallproxystate ${shellQuote(serviceName)} on`);
            }
            await execAsync(
              `networksetup -setproxybypassdomains ${shellQuote(serviceName)} "localhost" "127.0.0.1" "*.local"`,
            );
          } else {
            await execAsync(`networksetup -setwebproxystate ${shellQuote(serviceName)} off`);
            await execAsync(`networksetup -setsecurewebproxystate ${shellQuote(serviceName)} off`);
            await execAsync(`networksetup -setsocksfirewallproxystate ${shellQuote(serviceName)} off`);
          }
        } catch (err) {
          console.warn(`[Proxy][mac] failed for service ${serviceName}:`, err);
        }
      }

      console.log(`[Proxy][mac] ${enabled ? 'enabled' : 'disabled'} successfully`);
      return true;
    } catch (error) {
      console.error('[Proxy][mac] set failed:', error);
      return false;
    }
  },

  async status() {
    try {
      const services = await listMacNetworkServices();
      if (services.length === 0) return { enabled: false, supported: true };

      const enabledServices: string[] = [];
      for (const serviceName of services) {
        const outputs = await Promise.all(
          MAC_PROXY_KINDS.map(([flag]) => readMacProxyEntry(serviceName, flag)),
        );
        if (outputs.some(isProxyEnabled)) enabledServices.push(serviceName);
      }

      return {
        enabled: enabledServices.length > 0,
        supported: true,
        detail: enabledServices.join(', '),
      };
    } catch (error) {
      console.error('[Proxy][mac] status failed:', error);
      return { enabled: false, supported: true };
    }
  },

  async inspect() {
    const started = Date.now();
    const name = '网络服务代理状态 (networksetup)';
    try {
      const services = await listMacNetworkServices();
      const lines: string[] = [];
      const enabledLocal: string[] = [];
      const enabledOther: string[] = [];

      for (const service of services) {
        const parts: string[] = [];
        for (const [flag, label] of MAC_PROXY_KINDS) {
          const out = await readMacProxyEntry(service, flag);
          if (!out || !isProxyEnabled(out)) continue;
          const server = parseProxyServer(out);
          const port = parseProxyPort(out);
          parts.push(`${label}=${server}:${port}`);
          if (isLocalHost(server)) {
            enabledLocal.push(`${service}(${label})`);
          } else {
            enabledOther.push(`${service}(${label})=${server}:${port}`);
          }
        }
        lines.push(`${service}: ${parts.length ? parts.join(', ') : '未启用代理'}`);
      }

      return [
        {
          id: 'registry',
          name,
          status: enabledLocal.length > 0 ? 'warning' : enabledOther.length > 0 ? 'info' : 'success',
          value: lines.join(' | ') || '未找到启用的网络服务',
          message:
            enabledLocal.length > 0
              ? `检测到 ${enabledLocal.join(', ')} 指向本机代理，若未连接代理将无法上网 ⚠️`
              : enabledOther.length > 0
                ? `检测到非本机代理：${enabledOther.join(', ')}`
                : '所有网络服务的代理均已关闭 ✅',
          durationMs: Date.now() - started,
          fixable: true,
        },
      ];
    } catch (e: any) {
      return [
        {
          id: 'registry',
          name,
          status: 'error',
          message: `读取失败: ${e?.message || e}`,
          durationMs: Date.now() - started,
          fixable: true,
        },
      ];
    }
  },

  async detectLocal() {
    const services = await listMacNetworkServices();
    const hits: string[] = [];
    for (const service of services) {
      for (const [flag, label] of MAC_PROXY_KINDS) {
        const out = await readMacProxyEntry(service, flag);
        if (out && isProxyEnabled(out) && isLocalHost(parseProxyServer(out))) {
          hits.push(`${service}(${label})`);
        }
      }
    }
    return { found: hits.length > 0, detail: hits.join(', ') };
  },

  async reset() {
    const steps: string[] = [];
    try {
      const services = await listMacNetworkServices();
      if (services.length === 0) return { ok: false, detail: '未找到可用的网络服务' };

      for (const service of services) {
        const q = shellQuote(service);
        const commands: Array<[string, string]> = [
          [`networksetup -setwebproxystate ${q} off`, `${service}:HTTP off`],
          [`networksetup -setsecurewebproxystate ${q} off`, `${service}:HTTPS off`],
          [`networksetup -setsocksfirewallproxystate ${q} off`, `${service}:SOCKS off`],
          [`networksetup -setautoproxystate ${q} off`, `${service}:AutoProxy off`],
        ];
        for (const [cmd, label] of commands) {
          // 某些服务不支持某种代理类型，忽略即可
          if (await execQuiet(cmd)) steps.push(label);
        }
        // 清空 bypass 域名（部分系统版本对空参数支持不一致，失败不影响主流程）
        if (await execQuiet(`networksetup -setproxybypassdomains ${q} ""`)) {
          steps.push(`${service}:bypass cleared`);
        }
      }
      didSetSystemProxy = false;
      return { ok: true, detail: steps.join('; ') };
    } catch (e: any) {
      return { ok: false, detail: `${steps.join('; ')} | FAILED: ${e?.message || String(e)}` };
    }
  },

  restoreSync() {
    const out = execSync('networksetup -listallnetworkservices', { encoding: 'utf8', timeout: 3000 });
    const services = out
      .split('\n')
      .slice(1)
      .map((s) => s.trim())
      .filter((s) => s && !s.startsWith('*'));
    for (const svc of services) {
      for (const flag of [
        '-setwebproxystate',
        '-setsecurewebproxystate',
        '-setsocksfirewallproxystate',
        '-setautoproxystate',
      ]) {
        try {
          execSync(`networksetup ${flag} ${shellQuote(svc)} off`, { stdio: 'ignore', timeout: 3000 });
        } catch {
          /* 单个服务失败不影响其余 */
        }
      }
    }
  },
};

// ---------------------------------------------------------------------------
// Linux (GNOME / KDE)
// ---------------------------------------------------------------------------

/** Linux 上代理配置写入的环境变量。 */
const LINUX_PROXY_ENV_KEYS = ['HTTP_PROXY', 'HTTPS_PROXY', 'SOCKS_PROXY', 'NO_PROXY'];

function applyLinuxProxyEnv(proxyURL: string, socksURL: string): void {
  process.env.HTTP_PROXY = proxyURL;
  process.env.HTTPS_PROXY = proxyURL;
  process.env.SOCKS_PROXY = socksURL;
  process.env.NO_PROXY = 'localhost,127.0.0.1,*.local';
}

function clearLinuxProxyEnv(): void {
  for (const key of LINUX_PROXY_ENV_KEYS) delete process.env[key];
}

const linuxController: SystemProxyController = {
  platform: 'linux',
  supported: true,

  async set(enabled, port, proxyType) {
    try {
      const proxyURL = `http://127.0.0.1:${port}`;
      const socksURL = `socks://127.0.0.1:${port}`;

      if (enabled) {
        // 尝试设置 GNOME 代理
        try {
          await execAsync(`gsettings set org.gnome.system.proxy mode 'manual'`);
          await execAsync(`gsettings set org.gnome.system.proxy.http host '127.0.0.1'`);
          await execAsync(`gsettings set org.gnome.system.proxy.http port ${port}`);
          await execAsync(`gsettings set org.gnome.system.proxy.https host '127.0.0.1'`);
          await execAsync(`gsettings set org.gnome.system.proxy.https port ${port}`);
          await execAsync(`gsettings set org.gnome.system.proxy.socks host '127.0.0.1'`);
          await execAsync(`gsettings set org.gnome.system.proxy.socks port ${port}`);
          await execAsync(
            `gsettings set org.gnome.system.proxy ignore-hosts "['localhost', '127.0.0.0/8', '*.local']"`,
          );
          console.log('[Proxy][linux] GNOME settings applied');
        } catch {
          console.log('[Proxy][linux] GNOME settings not available, trying KDE');
        }

        // 尝试设置 KDE 代理（kwriteconfig6 为 KDE6，5 为 KDE5；命中其一即可）
        for (const bin of ['kwriteconfig5', 'kwriteconfig6']) {
          const applied = await execQuiet(
            `${bin} --file kioslaverc --group 'Proxy Settings' --key 'ProxyType' 1`,
          );
          if (!applied) continue;
          await execQuiet(`${bin} --file kioslaverc --group 'Proxy Settings' --key 'httpProxy' '${proxyURL}'`);
          await execQuiet(`${bin} --file kioslaverc --group 'Proxy Settings' --key 'httpsProxy' '${proxyURL}'`);
          await execQuiet(`${bin} --file kioslaverc --group 'Proxy Settings' --key 'socksProxy' '${socksURL}'`);
          console.log(`[Proxy][linux] ${bin} settings applied (${proxyType})`);
          break;
        }

        applyLinuxProxyEnv(proxyURL, socksURL);
      } else {
        await execQuiet(`gsettings set org.gnome.system.proxy mode 'none'`);
        for (const bin of ['kwriteconfig5', 'kwriteconfig6']) {
          await execQuiet(`${bin} --file kioslaverc --group 'Proxy Settings' --key 'ProxyType' 0`);
        }
        clearLinuxProxyEnv();
      }

      console.log(`[Proxy][linux] ${enabled ? 'enabled' : 'disabled'} successfully`);
      return true;
    } catch (error) {
      console.error('[Proxy][linux] set failed:', error);
      return false;
    }
  },

  async status() {
    try {
      try {
        const { stdout } = await execAsync('gsettings get org.gnome.system.proxy mode');
        const enabled = stdout.includes('manual');
        return { enabled, supported: true, detail: enabled ? 'GNOME manual' : '' };
      } catch {
        console.log('[Proxy][linux] GNOME settings not available');
      }

      const enabled = !!process.env.HTTP_PROXY || !!process.env.HTTPS_PROXY;
      return { enabled, supported: true, detail: enabled ? 'env HTTP(S)_PROXY' : '' };
    } catch (error) {
      console.error('[Proxy][linux] status failed:', error);
      return { enabled: false, supported: true };
    }
  },

  async inspect() {
    const started = Date.now();
    const name = 'GNOME 系统代理 (gsettings)';
    try {
      const read = async (key: string): Promise<string> => {
        try {
          const { stdout } = await execAsync(`gsettings get ${key}`);
          return stdout.trim();
        } catch {
          return '';
        }
      };
      const mode = await read('org.gnome.system.proxy mode');
      const host = stripQuotes(await read('org.gnome.system.proxy.http host'));
      const port = await read('org.gnome.system.proxy.http port');

      const enabled = /manual/i.test(mode);
      const isLocal = enabled && isLocalHost(host);
      return [
        {
          id: 'registry',
          name,
          status: !enabled ? 'success' : isLocal ? 'warning' : 'info',
          value: `mode=${mode || 'unknown'}; http=${host || '-'}:${port || '-'}`,
          message: !enabled
            ? '系统代理已关闭 ✅'
            : isLocal
              ? '系统代理指向本机，若未连接代理将无法上网 ⚠️'
              : `系统代理已启用: ${host}:${port}`,
          durationMs: Date.now() - started,
          fixable: true,
        },
      ];
    } catch (e: any) {
      return [
        {
          id: 'registry',
          name,
          status: 'error',
          message: `读取失败: ${e?.message || e}`,
          durationMs: Date.now() - started,
          fixable: true,
        },
      ];
    }
  },

  async detectLocal() {
    try {
      const { stdout: mode } = await execAsync('gsettings get org.gnome.system.proxy mode');
      if (!/manual/i.test(mode)) return { found: false, detail: '' };
      const { stdout: host } = await execAsync('gsettings get org.gnome.system.proxy.http host');
      const clean = stripQuotes(host);
      const isLocal = isLocalHost(clean);
      return { found: isLocal, detail: isLocal ? `gnome http host=${clean}` : '' };
    } catch {
      return { found: false, detail: '' };
    }
  },

  async reset() {
    const steps: string[] = [];
    try {
      if (await execQuiet(`gsettings set org.gnome.system.proxy mode 'none'`)) {
        steps.push('GNOME proxy mode=none');
      } else {
        steps.push('GNOME settings unavailable');
      }
      for (const bin of ['kwriteconfig6', 'kwriteconfig5']) {
        if (await execQuiet(`${bin} --file kioslaverc --group 'Proxy Settings' --key 'ProxyType' 0`)) {
          steps.push(`${bin}: ProxyType=0`);
        }
      }
      clearLinuxProxyEnv();
      didSetSystemProxy = false;
      return { ok: true, detail: steps.join('; ') };
    } catch (e: any) {
      return { ok: false, detail: `${steps.join('; ')} | FAILED: ${e?.message || String(e)}` };
    }
  },

  restoreSync() {
    execSync("gsettings set org.gnome.system.proxy mode 'none'", { stdio: 'ignore', timeout: 3000 });
  },
};

/** 不支持的平台：所有操作都安全降级为"不支持 / 无操作"。 */
const unsupportedController: SystemProxyController = {
  platform: process.platform,
  supported: false,
  async set() {
    return false;
  },
  async status() {
    return { enabled: false, supported: false };
  },
  async inspect() {
    return [];
  },
  async detectLocal() {
    return { found: false, detail: '' };
  },
  async reset() {
    return { ok: false, detail: `系统代理修复暂不支持当前平台: ${process.platform}` };
  },
  restoreSync() {
    /* no-op */
  },
};

// ---------------------------------------------------------------------------
// 策略接口与选择
// ---------------------------------------------------------------------------

export interface SystemProxyController {
  readonly platform: NodeJS.Platform;
  /** 该平台是否支持系统代理配置 */
  readonly supported: boolean;
  /** 开启 / 关闭系统代理 */
  set(enabled: boolean, port: number, proxyType: ProxyType): Promise<boolean>;
  /** 读取当前系统代理开关状态 */
  status(): Promise<ProxyStatus>;
  /** 生成"系统代理配置"诊断项 */
  inspect(): Promise<NetworkCheckItem[]>;
  /** 检测系统代理是否指向本机（= 本应用残留） */
  detectLocal(): Promise<{ found: boolean; detail: string }>;
  /** 复位为系统默认（全部关闭） */
  reset(): Promise<ResetResult>;
  /** 退出路径的同步兜底关闭（不等待、不抛异常） */
  restoreSync(): void;
}

const CONTROLLERS: Record<string, SystemProxyController> = {
  win32: windowsController,
  darwin: macosController,
  linux: linuxController,
};

/** 按当前平台取策略实现。每次调用都返回同一个实例，无状态可安全复用。 */
export function getProxyController(): SystemProxyController {
  return CONTROLLERS[os.platform()] ?? unsupportedController;
}

// ---------------------------------------------------------------------------
// 本应用设置过系统代理的记录（用于"只清理自己的残留"判定）
// ---------------------------------------------------------------------------

let didSetSystemProxy = false;
let lastProxyPort = 7890;
let lastProxyType: ProxyType = 'http';
let cleanupRunning = false;

/** 本应用是否设置过系统代理。 */
export function hasAppSetSystemProxy(): boolean {
  return didSetSystemProxy;
}

/** 记录 / 清除"本应用设置过系统代理"标记。 */
export function setAppSetSystemProxy(value: boolean): void {
  didSetSystemProxy = value;
}

/** 记住最后一次使用的端口与协议，供断开时还原。 */
export function rememberProxyTarget(port: number, type: ProxyType): void {
  lastProxyPort = port || 7890;
  lastProxyType = type || 'http';
}

/** 读取最后一次使用的端口与协议。 */
export function getProxyTarget(): { port: number; type: ProxyType } {
  return { port: lastProxyPort, type: lastProxyType };
}

/** 复位时把目标端口清零（表示"无目标"）。 */
export function clearProxyTarget(): void {
  didSetSystemProxy = false;
  lastProxyPort = 0;
}

// ---------------------------------------------------------------------------
// 面向调用方的门面（保持与旧 API 同名同签名）
// ---------------------------------------------------------------------------

/** 跨平台设置系统代理。 */
export function setSystemProxy(enabled: boolean, port: number, proxyType: ProxyType): Promise<boolean> {
  return getProxyController().set(enabled, port, proxyType);
}

/** 跨平台读取系统代理状态。 */
export function getSystemProxyStatus(): Promise<ProxyStatus> {
  return getProxyController().status();
}

/** 跨平台读取系统代理配置（诊断项）。 */
export function readProxyRegistryInfo(): Promise<NetworkCheckItem[]> {
  return getProxyController().inspect();
}

/**
 * 检测系统代理是否指向本机（本应用残留）。
 * 各平台实现内部的异常已降级，这里只兜住"完全意外"的抛出。
 */
export async function detectResidualLocalProxy(): Promise<{ found: boolean; detail: string }> {
  try {
    return await getProxyController().detectLocal();
  } catch (e) {
    console.warn('[Proxy] detectResidualLocalProxy error:', e);
    return { found: false, detail: '' };
  }
}

/** 按当前平台复位系统代理。 */
export function resetSystemProxyForPlatform(): Promise<ResetResult> {
  return getProxyController().reset();
}

/**
 * 统一清理系统代理：不管当前是否"连接"，只要本应用设置过就还原，
 * 避免关机 / 掉电 / 崩溃后残留代理导致用户无法上网。
 *
 * 关键约束：仅当"确实指向本机"或"本应用设置过"时才动手，
 * 避免误关用户自己配置的公司代理 / VPN。
 */
export async function cleanupSystemProxy(): Promise<boolean> {
  if (cleanupRunning) return false;
  cleanupRunning = true;
  try {
    const { port, type } = getProxyTarget();
    const residual = await detectResidualLocalProxy();

    if (!residual.found && !didSetSystemProxy) {
      if (residual.detail) console.log('[Proxy] system proxy is not ours, skip:', residual.detail);
      return false;
    }

    const ok = await setSystemProxy(false, port, type);
    didSetSystemProxy = false;
    console.log('[Proxy] cleaned residual system proxy:', residual.detail || '(set by this app)');
    return ok;
  } catch (e) {
    console.warn('[Proxy] cleanupSystemProxy error:', e);
    return false;
  } finally {
    cleanupRunning = false;
  }
}

/** 启动时：检测上次关机 / 睡眠遗留的、指向本机的系统代理并自动清理（全平台）。 */
export async function autoFixStaleProxyOnStartup(): Promise<boolean> {
  try {
    const residual = await detectResidualLocalProxy();
    if (!residual.found) return false;

    console.warn('[Proxy] stale local proxy detected on startup:', residual.detail, '— auto-fixing.');
    const { port, type } = getProxyTarget();
    await setSystemProxy(false, port, type);
    didSetSystemProxy = false;
    return true;
  } catch (e) {
    console.warn('[Proxy] autoFixStaleProxyOnStartup error:', e);
    return false;
  }
}

/**
 * 最后一道防线：同步、尽力而为地关掉系统代理。
 *
 * 只在"本应用确实设置过系统代理"时执行，避免强制退出时误伤用户自己的代理配置。
 * 场景：优雅清理超时，只能用 app.exit() 硬退出，此时至少别把用户的上网能力带走。
 */
export function emergencyRestoreProxySync(): void {
  if (!didSetSystemProxy) {
    console.log('[Exit] system proxy was not set by this app, skip emergency restore');
    return;
  }
  try {
    getProxyController().restoreSync();
    didSetSystemProxy = false;
    console.log('[Exit] emergency system proxy restore completed');
  } catch (e) {
    console.warn('[Exit] emergency system proxy restore failed:', e);
  }
}
