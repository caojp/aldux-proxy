import { ipcMain } from 'electron';
import os from 'os';
import net from 'net';

import { execAsync } from './shell';
import {
  detectResidualLocalProxy,
  detectWinHttpLocalProxy,
  getSystemProxyStatus,
  readProxyRegistryInfo,
  resetSystemProxyForPlatform,
  resetWinHttpProxy,
} from './system-proxy';
import type { DiagnoseResult, FixResult, NetworkCheckItem, NetworkCheckRequest } from './types';

/**
 * 网络诊断与修复。
 *
 * 关注点：DNS 解析 / TCP 与 HTTP 连通性探测 / 本地代理端口检查 /
 * 逐条诊断结果组装 / 按问题项执行修复。
 *
 * 此前这一整块（约 440 行）直接写在 index.ts 里，与窗口、托盘、电源管理混在一起。
 * 现在它只依赖 system-proxy 的门面，不再触碰窗口或后端进程。
 */

// ========================================================================
// 网络诊断工具：返回逐条检测结果
// ========================================================================
// ========================================================================
// 网络诊断工具：返回逐条检测结果
// ========================================================================
// DNS 解析：返回解析到的 IP 和耗时
// 优先使用 dns.lookup (getaddrinfo, 和系统 ping/浏览器一致)
// dns.resolve4 使用 c-ares 库，可能读不到正确的 DNS 配置导致超时
export async function resolveDNS(domain: string): Promise<{ ok: boolean; ips: string[]; durationMs: number; error?: string }> {
  const dns = require('dns') as typeof import('dns');
  const started = Date.now();

  // 方案1: dns.lookup (getaddrinfo) — 和系统 ping/浏览器使用相同的解析器
  const lookupResult = await new Promise<{ ok: boolean; ips: string[]; error?: string }>((resolve) => {
    const timer = setTimeout(() => {
      resolve({ ok: false, ips: [], error: 'dns.lookup timeout (5s)' });
    }, 5000);

    dns.lookup(domain, { family: 4, all: true }, (err, addresses) => {
      clearTimeout(timer);
      if (err) {
        resolve({ ok: false, ips: [], error: err.message });
      } else {
        const ips = Array.isArray(addresses)
          ? addresses.map((a: any) => typeof a === 'string' ? a : a.address).filter(Boolean)
          : [typeof addresses === 'string' ? addresses : (addresses as any)?.address].filter(Boolean);
        resolve({ ok: ips.length > 0, ips, error: ips.length > 0 ? undefined : 'No addresses returned' });
      }
    });
  });

  if (lookupResult.ok && lookupResult.ips.length > 0) {
    return { ok: true, ips: lookupResult.ips, durationMs: Date.now() - started };
  }

  // 方案2: dns.resolve4 (c-ares) — 作为补充，可能拿到更多记录
  const resolveResult = await new Promise<{ ok: boolean; ips: string[]; error?: string }>((resolve) => {
    const timer = setTimeout(() => {
      resolve({ ok: false, ips: [], error: 'dns.resolve4 timeout (3s)' });
    }, 3000);

    dns.resolve4(domain, (err, addresses) => {
      clearTimeout(timer);
      if (err) {
        resolve({ ok: false, ips: [], error: err.message });
      } else {
        resolve({ ok: (addresses || []).length > 0, ips: addresses || [] });
      }
    });
  });

  if (resolveResult.ok && resolveResult.ips.length > 0) {
    return { ok: true, ips: resolveResult.ips, durationMs: Date.now() - started };
  }

  // 两种方式都失败
  return {
    ok: false,
    ips: [],
    durationMs: Date.now() - started,
    error: `DNS resolution failed: lookup=${lookupResult.error || 'N/A'}, resolve4=${resolveResult.error || 'N/A'}`,
  };
}

// TCP 连通性测试 + RTT；Windows 下顺带通过 ping -n 1 获取 TTL
export async function tcpPing(host: string, port: number, timeout = 5000): Promise<{ ok: boolean; rttMs?: number; ttl?: number; error?: string }> {
  const started = Date.now();
  return new Promise((resolve) => {
    let settled = false;
    let socket: import('net').Socket | null = null;

    const finish = (result: { ok: boolean; rttMs?: number; ttl?: number; error?: string }) => {
      if (settled) return;
      settled = true;
      try { if (socket) socket.destroy(); } catch {}
      resolve(result);
    };

    const timer = setTimeout(() => {
      finish({ ok: false, error: `连接 ${host}:${port} 超时 (${timeout}ms)` });
    }, timeout);

    socket = net.createConnection({ host, port: Number(port) || 80 }, () => {
      const rtt = Date.now() - started;
      clearTimeout(timer);
      // 尝试拿 TTL
      (async () => {
        try {
          let ttl: number | undefined;
          if (os.platform() === 'win32') {
            const { stdout } = await execAsync(`ping -n 1 -w ${timeout} "${host}"`, { timeout: timeout + 1000 });
            const m = stdout.match(/TTL=(\d+)/i);
            if (m) ttl = parseInt(m[1], 10);
          } else {
            try {
              const { stdout } = await execAsync(`ping -c 1 -t 64 "${host}"`, { timeout: timeout + 1000 });
              const m = stdout.match(/ttl=(\d+)/i);
              if (m) ttl = parseInt(m[1], 10);
            } catch {}
          }
          finish({ ok: true, rttMs: rtt, ttl });
        } catch {
          finish({ ok: true, rttMs: rtt });
        }
      })();
    });
    socket.on('error', (err) => {
      clearTimeout(timer);
      finish({ ok: false, error: err.message || `TCP 连接失败: ${host}:${port}` });
    });
    });
}

// HTTP(s) 连通性测试：对 manager/node API 做 GET /health 或简单 head 请求
export async function httpPing(urlStr: string, timeout = 8000): Promise<{ ok: boolean; statusCode?: number; durationMs: number; error?: string }> {
  const started = Date.now();
  const httpLib = urlStr.startsWith('https:') ? require('https') as typeof import('https') : require('http') as typeof import('http');
  return new Promise((resolve) => {
    try {
      const u = new URL(urlStr);
      const req = httpLib.request({
        method: 'HEAD',
        hostname: u.hostname,
        port: u.port ? parseInt(u.port) : (u.protocol === 'https:' ? 443 : 80),
        path: u.pathname || '/',
        timeout,
        rejectUnauthorized: false,
      }, (res) => {
        resolve({ ok: (res.statusCode || 0) >= 200 && (res.statusCode || 0) < 500, statusCode: res.statusCode, durationMs: Date.now() - started });
        res.resume();
      });
      req.on('timeout', () => {
        req.destroy();
        resolve({ ok: false, durationMs: Date.now() - started, error: 'HTTP 超时' });
      });
      req.on('error', (e: any) => {
        // 失败后降级为 GET 试一次，有些服务器禁用 HEAD
        try {
          const req2 = httpLib.get({
            hostname: u.hostname,
            port: u.port ? parseInt(u.port) : (u.protocol === 'https:' ? 443 : 80),
            path: u.pathname || '/',
            timeout,
            rejectUnauthorized: false,
          }, (res) => {
            resolve({ ok: (res.statusCode || 0) >= 200 && (res.statusCode || 0) < 500, statusCode: res.statusCode, durationMs: Date.now() - started });
            res.resume();
          });
          req2.on('error', (e2: any) => resolve({ ok: false, durationMs: Date.now() - started, error: e2.message || e.message || 'HTTP 请求失败' }));
          req2.end();
        } catch {
          resolve({ ok: false, durationMs: Date.now() - started, error: e.message || 'HTTP 请求失败' });
        }
      });
      req.end();
    } catch (e: any) {
      resolve({ ok: false, durationMs: Date.now() - started, error: e.message || 'URL 无效' });
    }
  });
}

/**
 * 检测本地代理端口监听状态，生成诊断项。
 * 语义要点：未连接代理时端口本来就不会监听，属正常状态（info），不是故障。
 * 只有「系统代理开着 + 端口没监听」才是真正会导致断网的情况（warning + 可修复）。
 */
export async function buildLocalProxyPortItem(port: number, systemProxyOn: boolean): Promise<NetworkCheckItem> {
  const started = Date.now();
  const listening = await new Promise<boolean>((resolve) => {
    let settled = false;
    const finish = (v: boolean) => {
      if (settled) return;
      settled = true;
      resolve(v);
    };
    const socket = net.createConnection(port, '127.0.0.1', () => {
      socket.destroy();
      finish(true);
    });
    socket.on('error', () => finish(false));
    setTimeout(() => {
      try { socket.destroy(); } catch {}
      finish(false);
    }, 1500);
  });

  const brokenByResidualProxy = !listening && systemProxyOn;

  return {
    id: 'local-proxy-port',
    name: `本地代理端口 127.0.0.1:${port}`,
    status: listening ? 'success' : brokenByResidualProxy ? 'warning' : 'info',
    value: listening ? '正在监听' : '未监听',
    message: listening
      ? '本地代理端口正常，应用可通过代理上网 ✅'
      : brokenByResidualProxy
      ? '系统代理仍指向本机端口，但该端口没有在监听，这会导致无法上网；点击「修复」关闭系统代理即可恢复 ⚠️'
      : '当前未连接代理，端口未监听属于正常状态；连接代理后该端口会自动开始监听',
    durationMs: Date.now() - started,
    // 只有"系统代理开着 + 端口没监听"才提供修复（修复动作 = 关闭系统代理）
    fixable: brokenByResidualProxy,
  };
}

// Reusable implementation of the full network diagnose flow.
// Lifted out of the ipcMain handler so it can also be called from the
// "fix-network-issue" dispatcher to produce a post-fix refresh result.
export async function runNetworkDiagnoseImpl(req: NetworkCheckRequest = {}): Promise<DiagnoseResult> {
  const all: NetworkCheckItem[] = [];

  // 1. 系统代理配置 + 当前状态
  all.push(...(await readProxyRegistryInfo()));

  // 系统代理是否指向本机（= 本应用留下的配置）。
  // 只有"指向本机"时才认为可自动修复，避免误关用户自己配置的公司代理 / VPN。
  const residual = await detectResidualLocalProxy();
  const s = await getSystemProxyStatus();
  const systemProxyOn = s.enabled;

  {
    const started = Date.now();
    const pointsToLocal = residual.found;

    all.push({
      id: 'system-proxy',
      name: '系统代理当前状态',
      status: !s.enabled ? 'success' : pointsToLocal ? 'warning' : 'info',
      value: s.enabled ? `已启用${s.detail ? `（${s.detail}）` : ''}` : '已关闭',
      message: !s.enabled
        ? '系统代理已关闭，当前网络直连 ✅'
        : pointsToLocal
        ? '系统代理指向本机代理端口，若代理未连接会导致无法上网，可点击「修复」关闭 ⚠️'
        : '系统代理已启用（非本机地址），看起来是您自己配置的代理，不会自动修改',
      durationMs: Date.now() - started,
      fixable: pointsToLocal,
    });
  }

  // 1.5 本地代理端口检查
  if (req.localProxyPort) {
    all.push(await buildLocalProxyPortItem(Number(req.localProxyPort), systemProxyOn));
  }

  // 2. Local → Manager API / Node API reachability
  if (req.managerApiUrl) {
    const r = await httpPing(req.managerApiUrl, 8000);
    all.push({
      id: 'manager-api',
      name: `管理面板 API 连通性`,
      status: r.ok ? 'success' : 'error',
      value: r.ok ? `HTTP ${r.statusCode} - ${r.durationMs}ms` : `失败 - ${r.durationMs}ms`,
      message: r.ok ? `${req.managerApiUrl} 可达 ✅` : `${req.managerApiUrl} 无法访问: ${r.error || '未知错误'} ❌`,
      durationMs: r.durationMs,
    });
  }
  if (req.nodeApiUrl && req.nodeApiUrl !== req.managerApiUrl) {
    const r = await httpPing(req.nodeApiUrl, 8000);
    all.push({
      id: 'node-api',
      name: `节点 API / NodeServer 连通性`,
      status: r.ok ? 'success' : 'error',
      value: r.ok ? `HTTP ${r.statusCode} - ${r.durationMs}ms` : `失败 - ${r.durationMs}ms`,
      message: r.ok ? `${req.nodeApiUrl} 可达 ✅` : `${req.nodeApiUrl} 无法访问: ${r.error || '未知错误'} ❌`,
      durationMs: r.durationMs,
    });
  }

  // 3. DNS resolution
  const testDomains = (req.testDomains && req.testDomains.length > 0) ? req.testDomains : ['www.baidu.com', 'www.google.com'];
  for (const domain of testDomains) {
    const r = await resolveDNS(domain);
    all.push({
      id: `dns-${domain}`,
      name: `DNS 解析: ${domain}`,
      status: r.ok ? 'success' : 'error',
      value: r.ok ? `${r.ips.slice(0, 3).join(', ')} - ${r.durationMs}ms` : `失败 - ${r.durationMs}ms`,
      message: r.ok ? `解析成功 ✅（共 ${r.ips.length} 条记录）` : `解析失败: ${r.error || '未知错误'} ❌`,
      durationMs: r.durationMs,
    });
  }

  // 4. Node TCP reachability + RTT/TTL
  const nodes = req.nodes || [];
  if (nodes.length === 0) {
    all.push({
      id: 'nodes-empty',
      name: '节点连通性测试',
      status: 'info',
      message: '登录后将根据可用节点自动检测。此处为登录态诊断，请先登录后重试或手动指定节点。',
    });
  }

  for (const n of nodes) {
    const port = n.port || 443;
    const label = n.name || `${n.address}:${port}`;
    let ips: string[] = [];
    const isIp = /^\d+\.\d+\.\d+\.\d+$/.test(n.address);
    if (!isIp) {
      const dnsR = await resolveDNS(n.address);
      if (!dnsR.ok) {
        all.push({
          id: `node-${n.id || label}-dns`,
          name: `节点 DNS: ${label}`,
          status: 'error',
          value: `DNS 失败 ${dnsR.durationMs}ms`,
          message: `节点域名解析失败: ${dnsR.error || '未知错误'} ❌`,
          durationMs: dnsR.durationMs,
        });
        continue;
      }
      ips = dnsR.ips;
      all.push({
        id: `node-${n.id || label}-dns`,
        name: `节点 DNS: ${label}`,
        status: 'success',
        value: `${ips.slice(0, 3).join(', ')} - ${dnsR.durationMs}ms`,
        message: `节点域名解析成功 ✅`,
        durationMs: dnsR.durationMs,
      });
    }
    const targetHost = ips[0] || n.address;
    const tcp = await tcpPing(targetHost, port, 5000);
    all.push({
      id: `node-${n.id || label}-tcp`,
      name: `节点 TCP: ${label} (${targetHost}:${port})`,
      status: tcp.ok ? (tcp.rttMs && tcp.rttMs < 150 ? 'success' : 'warning') : 'error',
      value: tcp.ok ? `RTT=${tcp.rttMs}ms${tcp.ttl ? `, TTL=${tcp.ttl}` : ''}` : `失败`,
      message: tcp.ok
        ? (tcp.rttMs && tcp.rttMs < 150 ? `连接质量良好 ✅` : `能连通但延迟较高 ⚠️ (${tcp.rttMs}ms)`)
        : `节点端口不可达: ${tcp.error || '未知错误'} ❌`,
      durationMs: tcp.rttMs,
    });
  }

  // 5. Local DNS servers (first 3 from dns.getServers())
  try {
    const dns = require('dns') as typeof import('dns');
    const servers = dns.getServers();
    if (servers && servers.length > 0) {
      for (const s of servers.slice(0, 3)) {
        const srv = s.includes(':') ? s.split(':')[0] : s;
        const raw = await tcpPing(srv, 53, 3000).catch(() => ({ ok: false as const }));
        const ping: { ok: boolean; rttMs?: number; ttl?: number } = raw.ok ? raw : { ok: false };
        const dnsR = await resolveDNS('www.baidu.com');
        all.push({
          id: `dns-server-${srv}`,
          name: `本机 DNS 服务器: ${s}`,
          status: ping.ok || dnsR.ok ? 'success' : 'warning',
          value: ping.ok ? `TCP/53 可达 (${ping.rttMs}ms${ping.ttl ? `, TTL=${ping.ttl}` : ''})` : (dnsR.ok ? 'UDP 解析正常 (TCP/53 未开放)' : 'DNS 服务器不可达'),
          message: (ping.ok || dnsR.ok) ? '本机 DNS 通信正常 ✅' : '本机 DNS 无法响应 ❌',
          durationMs: ping.rttMs || dnsR.durationMs,
        });
      }
    }
  } catch (e: any) {
    all.push({
      id: 'dns-servers',
      name: '本机 DNS 服务器检测',
      status: 'error',
      message: `读取失败: ${e.message || e}`,
    });
  }

  return { items: all, checkedAt: new Date().toISOString() };
}

async function buildProxyFixResult(localProxyPort?: number): Promise<DiagnoseResult> {
  const refreshed = await readProxyRegistryInfo();
  const s = await getSystemProxyStatus();
  const residual = await detectResidualLocalProxy();
  const pointsToLocal = residual.found;

  const items: NetworkCheckItem[] = [
    ...refreshed,
    {
      id: 'system-proxy',
      name: '系统代理当前状态',
      status: !s.enabled ? 'success' : pointsToLocal ? 'warning' : 'info',
      value: s.enabled ? `已启用${s.detail ? `（${s.detail}）` : ''}` : '已关闭',
      message: !s.enabled
        ? '修复成功，系统代理已关闭，网络已恢复直连 ✅'
        : pointsToLocal
        ? '系统代理仍指向本机端口，请重试或手动关闭系统代理 ⚠️'
        : '系统代理已启用（非本机地址），不是本应用设置的，未做修改',
      fixable: pointsToLocal,
    },
  ];

  // 端口项也要一起重测，否则界面会停留在修复前的状态（看起来"修复没生效"）
  if (localProxyPort) {
    items.push(await buildLocalProxyPortItem(Number(localProxyPort), s.enabled));
  }

  return { items, checkedAt: new Date().toISOString() };
}

/** 系统代理相关的问题项 id —— 修复动作都是"关闭系统代理 / 重置 WinHTTP 代理"。 */
const PROXY_ISSUE_IDS = new Set(['registry', 'system-proxy', 'local-proxy-port', 'winhttp']);

/**
 * 修复指定的诊断问题项（按 id），或修复全部（'*'）。
 * 返回真正被修复的 id 列表 + 修复后重新诊断的结果。
 */
async function fixNetworkIssue(arg: { id: string; request?: NetworkCheckRequest }): Promise<FixResult> {
  const targetId = String(arg?.id || '*');
  const fixed: string[] = [];
  const notes: string[] = [];

  const touchProxy = targetId === '*' || PROXY_ISSUE_IDS.has(targetId);

  if (touchProxy) {
    // 先确认是否真的有"指向本机"的代理残留（WinINet 注册表 + WinHTTP 两套配置）。
    // 没有残留就不做任何改动，也不谎报"已修复"。
    const residualBefore = await detectResidualLocalProxy();
    const winhttpBefore = await detectWinHttpLocalProxy();

    if (!residualBefore.found && !winhttpBefore.found) {
      notes.push('未检测到指向本机的系统代理 / WinHTTP 代理残留，无需修复');
    } else if (residualBefore.found) {
      // 注册表残留：reset 内部会一并清理指向本机的 WinHTTP 残留
      const r = await resetSystemProxyForPlatform();
      if (r.ok) {
        fixed.push('registry', 'system-proxy');
        if (winhttpBefore.found) {
          const verified = await detectWinHttpLocalProxy();
          if (verified.found) {
            notes.push('WinHTTP 代理仍指向本机，可能需要在管理员权限下执行 netsh winhttp reset proxy');
          } else {
            fixed.push('winhttp');
          }
        }
        notes.push(
          `已关闭残留的系统代理${residualBefore.detail ? `（${residualBefore.detail}）` : ''}，网络已恢复直连`,
        );
        console.log('[Fix] system proxy reset ok:', r.detail);
      } else {
        notes.push(`系统代理修复失败: ${r.detail}`);
      }
    } else {
      // 只有 WinHTTP 残留
      const w = await resetWinHttpProxy();
      if (w.ok) {
        fixed.push('winhttp');
        notes.push('已执行 netsh winhttp reset proxy，WinHTTP 代理已恢复为直接访问');
        console.log('[Fix] winhttp proxy reset ok:', w.detail);
      } else {
        notes.push(`WinHTTP 代理修复失败: ${w.detail}`);
      }
    }
  }

  // 只想修系统代理相关项 → 直接返回刷新后的结果
  if (PROXY_ISSUE_IDS.has(targetId)) {
    return { fixed, notes, result: await buildProxyFixResult(arg?.request?.localProxyPort) };
  }

  // 'all / *' → 重新跑完整诊断，反映修复后的状态
  return { fixed, notes, result: await runNetworkDiagnoseImpl(arg?.request || {}) };
}

/** 注册网络诊断相关的 IPC 处理器。 */
export function registerNetworkDiagnoseIpc(): void {
  ipcMain.handle('run-network-diagnose', async (_event, req: NetworkCheckRequest = {}) =>
    runNetworkDiagnoseImpl(req || {}),
  );

  ipcMain.handle('fix-network-issue', async (_event, arg: { id: string; request?: NetworkCheckRequest } = { id: '*' }) =>
    fixNetworkIssue(arg),
  );
}
