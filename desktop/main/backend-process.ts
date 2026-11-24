import { app, Notification } from 'electron';
import { spawn, ChildProcess, execSync } from 'child_process';
import path from 'path';
import os from 'os';
import fs from 'fs';
import net from 'net';
import http from 'http';

/**
 * 本地 Go 后端（aldux-proxy-backend）的生命周期管理。
 *
 * 关注点：进程定位 / 启动重试 / 就绪探测 / 优雅停止 / HTTP 调用 / 端口配置持久化。
 * 此前这些逻辑散落在 index.ts 中，与窗口、托盘、电源等无关关注点混在一起。
 */

const DEFAULT_BACKEND_PORT = 18080;
const MAX_RETRY = 3;
const RETRY_DELAY = 2000;
const BACKEND_BINARY_BASE = 'aldux-proxy-backend';

const isDev = !app.isPackaged;

/** 持久化在 userData/config.json，目前仅保存后端 API 端口。 */
interface BackendConfig {
  backendPort: number;
}

let backendPort: number = DEFAULT_BACKEND_PORT;
let backendProcess: ChildProcess | null = null;

// ---------------------------------------------------------------------------
// 端口配置持久化
// ---------------------------------------------------------------------------

function getConfigPath(): string {
  return path.join(app.getPath('userData'), 'config.json');
}

function loadBackendConfig(): BackendConfig {
  try {
    const cfgPath = getConfigPath();
    if (fs.existsSync(cfgPath)) {
      const parsed = JSON.parse(fs.readFileSync(cfgPath, 'utf8'));
      if (typeof parsed.backendPort === 'number' && parsed.backendPort > 0 && parsed.backendPort < 65536) {
        return { backendPort: parsed.backendPort };
      }
    }
  } catch (e) {
    console.warn('[Config] Failed to load backend config:', e);
  }
  return { backendPort: DEFAULT_BACKEND_PORT };
}

function saveBackendConfig(cfg: BackendConfig): void {
  try {
    const cfgPath = getConfigPath();
    fs.mkdirSync(path.dirname(cfgPath), { recursive: true });
    fs.writeFileSync(cfgPath, JSON.stringify(cfg, null, 2), 'utf8');
    console.log('[Config] Saved backend config:', cfg);
  } catch (e) {
    console.error('[Config] Failed to save backend config:', e);
  }
}

// 启动时同步读取端口（后续所有请求都用它）
backendPort = loadBackendConfig().backendPort;

/** 当前使用的后端端口。 */
export function getBackendPort(): number {
  return backendPort;
}

/**
 * 校验并更新后端端口。
 * 只写配置文件 —— 正在运行的后端仍用旧端口，需要重启应用才生效。
 */
export function setBackendPort(port: number): { success: boolean; message: string; needsRestart: boolean } {
  const newPort = Number(port);
  if (!Number.isInteger(newPort) || newPort < 1024 || newPort > 65535) {
    return { success: false, message: 'Invalid port (must be 1024-65535)', needsRestart: false };
  }
  if (newPort === backendPort) {
    return { success: true, message: 'Port unchanged', needsRestart: false };
  }
  saveBackendConfig({ backendPort: newPort });
  const previous = backendPort;
  backendPort = newPort;
  console.log(`[Config] Backend port updated: ${previous} -> ${newPort} (restart required)`);
  return {
    success: true,
    message: `Backend port set to ${newPort}. Restart the app to apply.`,
    needsRestart: true,
  };
}

// ---------------------------------------------------------------------------
// 进程定位与启动
// ---------------------------------------------------------------------------

function bundledBinaryName(baseName: string): string {
  return os.platform() === 'win32' ? `${baseName}.exe` : baseName;
}

function findBackendPath(): string {
  const backendName = bundledBinaryName(BACKEND_BINARY_BASE);
  const possiblePaths = [
    path.join(process.resourcesPath, 'go-backend', backendName),
    path.join(process.resourcesPath, 'app', 'go-backend', backendName),
    path.join(path.dirname(process.execPath), 'resources', 'go-backend', backendName),
    path.join(path.dirname(process.execPath), 'go-backend', backendName),
    path.join(__dirname, 'go-backend', backendName),
    path.join(__dirname, '..', 'go-backend', backendName),
    path.join(__dirname, '..', '..', backendName),
    path.join(__dirname, backendName),
    path.join(process.cwd(), backendName),
  ];

  for (const p of possiblePaths) {
    if (fs.existsSync(p)) {
      console.log('[Backend] Found backend at:', p);
      return p;
    }
    console.log('[Backend] Checking path:', p);
  }

  return '';
}

/** 轮询等待后端端口可连接。 */
function waitForBackend(): Promise<boolean> {
  return new Promise((resolve) => {
    let attempts = 0;
    const checkInterval = setInterval(() => {
      attempts++;
      const socket = net.createConnection(backendPort, '127.0.0.1', () => {
        socket.destroy();
        clearInterval(checkInterval);
        resolve(true);
      });

      socket.on('error', () => {
        if (attempts >= MAX_RETRY) {
          clearInterval(checkInterval);
          resolve(false);
        }
      });
    }, RETRY_DELAY);
  });
}

/** 转发子进程输出到主进程日志。 */
function pipeBackendOutput(proc: ChildProcess): void {
  proc.stdout?.on('data', (data) => {
    const output = data.toString().trim();
    console.log('[Backend]', output);
    if (output.includes('API server started')) {
      console.log('[Backend] Backend API server is ready');
    }
  });

  proc.stderr?.on('data', (data) => {
    console.error('[Backend] stderr:', data.toString().trim());
  });

  proc.on('error', (err) => {
    console.error('[Backend] Failed to start backend:', err);
  });

  // 非正常退出时自动重启（应用主动退出时除外）
  proc.on('close', (code) => {
    console.log(`[Backend] Process exited with code ${code}`);
    if (code !== 0 && !app.isQuiting) {
      console.log('[Backend] Restarting backend...');
      void startBackend();
    }
  });
}

function notify(title: string, body: string): void {
  try {
    new Notification({ title, body }).show();
  } catch {
    /* 通知可能不可用（如无桌面环境） */
  }
}

/** 启动后端进程，失败时按 MAX_RETRY 重试。 */
export async function startBackend(): Promise<boolean> {
  const backendName = bundledBinaryName(BACKEND_BINARY_BASE);
  const backendPath = isDev ? path.join(__dirname, '..', '..', backendName) : findBackendPath();

  console.log('[Backend] Starting backend from:', backendPath);

  if (!backendPath || !fs.existsSync(backendPath)) {
    console.error('[Backend] Backend executable not found');
    notify('Aldux Proxy', `后端服务文件不存在，请确保 ${backendName} 在正确位置`);
    return false;
  }

  for (let retry = 0; retry < MAX_RETRY; retry++) {
    try {
      backendProcess = spawn(backendPath, ['-port', `:${backendPort}`], {
        detached: false,
        stdio: 'pipe',
        cwd: path.dirname(backendPath),
      });
      pipeBackendOutput(backendProcess);

      console.log('[Backend] Waiting for backend to be ready...');
      if (await waitForBackend()) {
        console.log('[Backend] Backend started successfully');
        return true;
      }

      console.error('[Backend] Backend failed to start after waiting');
      backendProcess.kill();
      backendProcess = null;
    } catch (err) {
      console.error('[Backend] Error starting backend:', err);
    }

    if (retry < MAX_RETRY - 1) {
      console.log(`[Backend] Retrying... (${retry + 1}/${MAX_RETRY})`);
      await new Promise((resolve) => setTimeout(resolve, RETRY_DELAY));
    }
  }

  console.error('[Backend] Failed to start backend after all retries');
  notify('Aldux Proxy', '后端服务启动失败，请检查日志');
  return false;
}

/**
 * 停止后端进程树并等待其真正退出。
 *
 * macOS/Linux：先 SIGTERM（Go 后端在 signal handler 里会杀掉代理客户端子进程），
 * 超时后 SIGKILL 兜底，避免应用卡在"退不掉"的状态。
 * Windows：taskkill /T 连带杀掉子进程树。
 */
export function stopBackend(timeoutMs = 3000): Promise<void> {
  const processToStop = backendProcess;
  if (!processToStop) return Promise.resolve();

  const pid = processToStop.pid;
  console.log(`Stopping backend and child processes (PID: ${pid})...`);
  backendProcess = null;

  return new Promise<void>((resolve) => {
    let settled = false;
    const finish = () => {
      if (settled) return;
      settled = true;
      resolve();
    };

    processToStop.once('exit', () => {
      console.log(`[Backend] Process exited (PID: ${pid})`);
      finish();
    });

    if (!pid) {
      finish();
      return;
    }

    try {
      if (os.platform() === 'win32') {
        // taskkill /T 会连带杀掉子进程树，本身是同步的
        execSync(`taskkill /PID ${pid} /T /F`, { stdio: 'ignore' });
        console.log(`[Backend] Process tree stopped (PID: ${pid})`);
        finish();
        return;
      }
      processToStop.kill('SIGTERM');
    } catch (e) {
      console.error('[Backend] Failed to kill process tree:', e);
      finish();
      return;
    }

    setTimeout(() => {
      if (settled) return;
      try {
        processToStop.kill('SIGKILL');
        console.warn(`[Backend] SIGTERM timeout, force killed (PID: ${pid})`);
      } catch {
        /* already gone */
      }
      finish();
    }, timeoutMs);
  });
}

/** 后端进程是否在运行。 */
export function isBackendRunning(): boolean {
  return backendProcess !== null;
}

// ---------------------------------------------------------------------------
// HTTP 调用
// ---------------------------------------------------------------------------

/**
 * 调用本地 Go 后端的 HTTP 接口。
 * 后端不可达时返回 null（不抛异常），调用方自行决定降级行为。
 */
export function callLocalBackend(
  apiPath: string,
  method: 'GET' | 'POST' = 'POST',
  timeoutMs = 4000,
  body?: unknown,
): Promise<any | null> {
  return new Promise((resolve) => {
    let settled = false;
    const done = (value: any) => {
      if (settled) return;
      settled = true;
      resolve(value);
    };

    try {
      const payload = body === undefined ? undefined : JSON.stringify(body);
      const req = http.request(
        {
          host: '127.0.0.1',
          port: backendPort,
          path: apiPath,
          method,
          timeout: timeoutMs,
          headers: {
            'Content-Type': 'application/json',
            ...(payload ? { 'Content-Length': Buffer.byteLength(payload) } : {}),
          },
        },
        (res) => {
          let text = '';
          res.setEncoding('utf8');
          res.on('data', (chunk) => {
            text += chunk;
          });
          res.on('end', () => {
            try {
              done(text ? JSON.parse(text) : null);
            } catch {
              done(null);
            }
          });
        },
      );
      req.on('error', () => done(null));
      req.on('timeout', () => {
        req.destroy();
        done(null);
      });
      req.end(payload);
    } catch {
      done(null);
    }
  });
}
