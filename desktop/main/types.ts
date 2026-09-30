/**
 * 主进程共享类型定义。
 *
 * 这些类型此前散落在 index.ts 里，被网络代理、诊断、IPC 等多个关注点共用。
 * 抽到独立文件后，各模块可以只依赖"契约"而不依赖 index.ts 这个聚合入口。
 */

/** 系统代理协议类型 */
export type ProxyType = 'http' | 'socks5';

/** 系统代理开关状态 */
export interface ProxyStatus {
  enabled: boolean;
  supported: boolean;
  detail?: string;
}

/** 系统代理复位结果 */
export interface ResetResult {
  ok: boolean;
  detail: string;
}

/** 网络诊断单条结果 */
export interface NetworkCheckItem {
  id: string;
  name: string;
  status: 'success' | 'warning' | 'error' | 'info';
  value?: string;
  message?: string;
  durationMs?: number;
  /** 该项是否支持自动修复（由主进程按平台判定，渲染层据此显示「修复」按钮） */
  fixable?: boolean;
}

/** 网络诊断请求参数 */
export interface NetworkCheckRequest {
  /** 要测试的节点列表：{ id, name, address, port } */
  nodes?: Array<{ id?: string; name?: string; address: string; port?: number }>;
  managerApiUrl?: string;
  nodeApiUrl?: string;
  /** DNS 测试域名列表 */
  testDomains?: string[];
  /** 本地代理监听端口：用于检测"系统代理指向本机端口但该端口没在监听" */
  localProxyPort?: number;
}

/** 诊断结果（含生成时间） */
export interface DiagnoseResult {
  items: NetworkCheckItem[];
  checkedAt: string;
}

/** 修复结果 */
export interface FixResult {
  fixed: string[];
  notes: string[];
  result: DiagnoseResult;
}

/** 应用级事件（主进程 → 渲染层） */
export interface AppEventPayload {
  type: 'power-suspend' | 'power-resume' | 'tunnel-lost' | 'proxy-cleaned' | 'backend-down';
  message?: string;
  wasConnected?: boolean;
  serverName?: string;
}
