import type { ApiResponse } from '@/types';

/**
 * API 调用结果的收敛类型。
 *
 * 目的：把 `response.success ? ... : ...` 的判断从每个调用点收进一个地方。
 * 此前 28 处调用都手写同样的"判 success / 取 data / 兜底 message / try-catch"，
 * 既啰嗦又容易漏掉某一种失败分支。
 *
 * 判别字段用字符串字面量而非 boolean：本项目 tsconfig 为 strict:false
 * （strictNullChecks 关闭），此时 boolean 字面量会被放宽为 boolean，
 * 导致 `else` 分支无法收窄类型；字符串字面量不受影响，可正常收窄。
 */
export type ApiResult<T> =
  | { status: 'ok'; data: T }
  | { status: 'error'; message: string };

/** 判断调用是否成功（收窄 ApiResult）。 */
export function isOk<T>(result: ApiResult<T>): result is { status: 'ok'; data: T } {
  return result.status === 'ok';
}

/**
 * 执行一次 API 调用并把结果规整为 ApiResult。
 *
 * - 网络异常 / 解析异常 → status:'error'，message 用 fallback
 * - success=false → status:'error'，优先用后端返回的 message
 * - data 缺失（后端未返回 data）→ status:'ok' 但 data 为 undefined
 */
export async function runApi<T>(
  call: () => Promise<ApiResponse<T>>,
  fallbackMessage: string,
): Promise<ApiResult<T>> {
  try {
    const response = await call();
    if (!response.success) {
      return { status: 'error', message: response.message || fallbackMessage };
    }
    return { status: 'ok', data: response.data as T };
  } catch (error) {
    console.error('[api] request failed:', error);
    return { status: 'error', message: fallbackMessage };
  }
}
