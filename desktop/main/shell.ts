import { exec } from 'child_process';
import { promisify } from 'util';

/** exec 的 Promise 封装。所有 shell 调用统一走这里，便于集中处理超时/日志。 */
export const execAsync = promisify(exec);

/** POSIX shell 单引号转义，避免网络服务名里的空格/特殊字符出问题。 */
export function shellQuote(value: string): string {
  return `'${String(value).replace(/'/g, `'\\''`)}'`;
}

/** 执行 shell 命令并忽略失败（用于"尽力而为"的清理步骤）。 */
export async function execQuiet(cmd: string): Promise<boolean> {
  try {
    await execAsync(cmd);
    return true;
  } catch {
    return false;
  }
}

/** 按 GBK 解码失败时的兜底：直接用 UTF-8。 */
function decodeBuffer(buf: Buffer, encoding: string): string {
  try {
    return new TextDecoder(encoding).decode(buf);
  } catch {
    return buf.toString('utf8');
  }
}

/**
 * 执行 Windows 控制台命令并按控制台代码页正确解码。
 *
 * `exec` 默认按 UTF-8 解码，而中文 Windows 上 netsh / ipconfig 等命令输出的是 GBK，
 * 直接读取会得到乱码，无法匹配"直接访问"等关键文案。这里先把原始字节拿到，
 * 再优先按 GBK 解码；只有当 GBK 结果明显不是预期文本时才回退 UTF-8。
 */
export async function execWindowsConsole(cmd: string, timeout = 8000): Promise<string> {
  const { stdout, stderr } = await execAsync(cmd, {
    encoding: 'buffer',
    timeout,
    windowsHide: true,
  } as any);
  const buf = Buffer.concat([
    Buffer.isBuffer(stdout) ? stdout : Buffer.from(stdout || ''),
    Buffer.isBuffer(stderr) ? stderr : Buffer.from(stderr || ''),
  ]);
  const gbk = decodeBuffer(buf, 'gbk');
  const utf8 = buf.toString('utf8');
  // 以 netsh 的已知文案判定哪种解码正确，避免 GBK/UTF-8 互相误解码后仍是"看似正常"的乱码
  const NETSH_MARKERS = /直接访问|代理服务器|绕过列表|Current WinHTTP|Direct access|Proxy Server|Bypass List/i;
  if (NETSH_MARKERS.test(gbk)) return gbk;
  if (NETSH_MARKERS.test(utf8)) return utf8;
  return /[\u4e00-\u9fa5]/.test(gbk) ? gbk : utf8;
}
