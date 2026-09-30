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
