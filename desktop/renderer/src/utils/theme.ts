export type ThemeMode = 'system' | 'light' | 'dark';

const MEDIA_QUERY = '(prefers-color-scheme: dark)';

/** 当前模式下实际是否为深色 */
export function isDarkTheme(mode: ThemeMode): boolean {
  if (mode === 'dark') return true;
  if (mode === 'light') return false;
  if (typeof window === 'undefined' || !window.matchMedia) return false;
  return window.matchMedia(MEDIA_QUERY).matches;
}

/**
 * 把主题模式应用到 <html>：
 * - system：移除 data-theme，交给 prefers-color-scheme 媒体查询决定
 * - light / dark：写入 data-theme，覆盖系统偏好
 * 同时同步 .dark 类与原生控件 color-scheme。
 */
export function applyTheme(mode: ThemeMode): void {
  if (typeof document === 'undefined') return;
  const root = document.documentElement;
  if (mode === 'system') {
    root.removeAttribute('data-theme');
  } else {
    root.setAttribute('data-theme', mode);
  }
  const dark = isDarkTheme(mode);
  root.classList.toggle('dark', dark);
  root.style.colorScheme = dark ? 'dark' : 'light';
}

/** 监听系统主题变化，返回取消订阅函数 */
export function watchSystemTheme(callback: () => void): () => void {
  if (typeof window === 'undefined' || !window.matchMedia) return () => {};
  const mq = window.matchMedia(MEDIA_QUERY);
  const handler = () => callback();
  mq.addEventListener('change', handler);
  return () => mq.removeEventListener('change', handler);
}
