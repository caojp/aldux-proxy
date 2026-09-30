import { useCallback, useEffect, useRef, useState } from 'react';

import { runApi, type ApiResult } from '@/lib/api';
import { errorToast, successToast } from '@/components/Toast';
import type { ListResponse } from '@/api/client';
import type { ApiResponse } from '@/types';

/**
 * 一次"带 loading 与成功/失败提示"的异步操作。
 *
 * 替代各页面里反复出现的：
 *   setSubmitting(true)
 *   try { const r = await api(); if (r.success) successToast(...) else errorToast(r.message || ...) }
 *   catch { errorToast(...) } finally { setSubmitting(false) }
 */
export function useAsyncAction() {
  const [loading, setLoading] = useState(false);

  /** 执行任意异步函数，自动 try/catch + 提示。失败返回 null。 */
  const run = useCallback(
    async <T,>(
      call: () => Promise<T>,
      options: { successMessage?: string; errorMessage: string },
    ): Promise<T | null> => {
      setLoading(true);
      try {
        const result = await call();
        if (options.successMessage) successToast(options.successMessage);
        return result;
      } catch (e) {
        errorToast(e instanceof Error ? e.message : options.errorMessage);
        return null;
      } finally {
        setLoading(false);
      }
    },
    [],
  );

  /** 执行一个返回 ApiResponse 的调用，按结果自动提示。 */
  const runApiCall = useCallback(
    async <T,>(
      call: () => Promise<ApiResponse<T>>,
      options: { successMessage?: string; errorMessage: string },
    ): Promise<ApiResult<T>> => {
      setLoading(true);
      try {
        const result = await runApi<T>(call, options.errorMessage);
        if (result.status === 'ok') {
          if (options.successMessage) successToast(options.successMessage);
        } else {
          errorToast(result.message);
        }
        return result;
      } finally {
        setLoading(false);
      }
    },
    [],
  );

  return { loading, run, runApiCall };
}

interface UseAsyncDataOptions {
  /** 是否在挂载时立即拉取（默认 true） */
  immediate?: boolean;
  /** 失败时的提示文案（默认「加载失败」） */
  errorMessage?: string;
  /** 静默模式：失败只写入 error，不弹 toast（用于次要数据，如菜单） */
  silent?: boolean;
}

/**
 * 单个异步资源的加载管理（不分页）。
 *
 * 替代各页面里重复的 `const [data, setData] = useState(null); const [loading,...];
 * useEffect(() => { fetch(); }, [])` 骨架 —— Dashboard 的统计数据、Notifications
 * 的通知列表、TOTP 状态等都属于这一形态。
 */
export function useAsyncData<T>(
  fetcher: () => Promise<ApiResponse<T>>,
  options: UseAsyncDataOptions = {},
) {
  const { immediate = true, errorMessage = '加载失败', silent = false } = options;

  const [data, setData] = useState<T | null>(null);
  const [loading, setLoading] = useState(immediate);
  const [error, setError] = useState<string | null>(null);

  const fetcherRef = useRef(fetcher);
  fetcherRef.current = fetcher;

  const reload = useCallback(async (): Promise<ApiResult<T>> => {
    setLoading(true);
    setError(null);
    const result = await runApi<T>(() => fetcherRef.current(), errorMessage);
    if (result.status === 'ok') {
      setData(result.data ?? null);
    } else {
      setError(result.message);
      if (!silent) errorToast(result.message);
    }
    setLoading(false);
    return result;
  }, [errorMessage, silent]);

  useEffect(() => {
    if (immediate) void reload();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [immediate]);

  return { data, setData, loading, error, reload };
}

interface UseListDataOptions {
  pageSize?: number;
  /**
   * 该列表当前是否"激活"。默认 true。
   *
   * 用于同页多列表的场景（如会话页的"我的/所有"两个视图）：把非当前视图的
   * 列表置为 false，切回来时才拉取；同时它也是翻页 effect 的开关，
   * 因此 `setPage` 在 enabled 为 false 时不会发请求。
   */
  enabled?: boolean;
  /**
   * 变化时回到第 1 页并重新拉取，用于筛选条件 / 搜索关键词。
   * 请传入原始值（字符串、数字），传对象字面量会因每次渲染都不同而反复触发。
   */
  reloadKey?: unknown;
}

/**
 * 分页列表数据的统一管理。
 *
 * 替代各页面里重复的 items / total / page / loading 四件套 + 手写分页数学。
 */
export function useListData<T>(
  fetcher: (page: number, pageSize: number) => Promise<ApiResponse<ListResponse<T>>>,
  options: UseListDataOptions = {},
) {
  const { pageSize = 20, enabled = true, reloadKey } = options;

  const [items, setItems] = useState<T[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(enabled);
  const [error, setError] = useState<string | null>(null);

  // 筛选条件变化时回到第 1 页。用 React 官方的"随 props 调整 state"写法，
  // 在提交前完成重置，避免先用旧页码发一次请求再补发第 1 页。
  const [lastKey, setLastKey] = useState(reloadKey);
  if (lastKey !== reloadKey) {
    setLastKey(reloadKey);
    setPage(1);
  }

  // 用 ref 持有最新的 fetcher，避免调用方每次渲染传入新函数导致无限重取
  const fetcherRef = useRef(fetcher);
  fetcherRef.current = fetcher;

  const totalPages = Math.max(1, Math.ceil(total / pageSize));

  const reload = useCallback(
    async (targetPage: number = page) => {
      setLoading(true);
      setError(null);
      const result = await runApi<ListResponse<T>>(
        () => fetcherRef.current(targetPage, pageSize),
        '加载列表失败',
      );
      if (result.status === 'ok') {
        setItems(result.data?.items ?? []);
        setTotal(result.data?.total ?? 0);
      } else {
        setError(result.message);
        setItems([]);
        setTotal(0);
      }
      setLoading(false);
    },
    [page, pageSize],
  );

  useEffect(() => {
    if (!enabled) return;
    void reload(page);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [page, enabled, reloadKey]);

  return {
    items,
    total,
    page,
    pageSize,
    totalPages,
    loading,
    error,
    setPage,
    reload,
    /** 新增/删除后回到第 1 页并刷新 */
    reloadFromStart: () => {
      if (page === 1) void reload(1);
      else setPage(1);
    },
  };
}
