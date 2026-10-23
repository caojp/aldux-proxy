import { common } from '@kit.AbilityKit';
import { promptAction } from '@kit.ArkUI';
import { ColorPalette, ThemeMode, palette } from '../theme/AppTheme';

export type ConnState = 'disconnected' | 'connecting' | 'connected' | 'network_error' | 'reconnecting' | 'failed';

export interface NodeInfo {
  id: string;
  name: string;
  address: string;
  port: number;
  location: string;
  pingMs: number; // -1 未测
  selected: boolean;
}

export interface Profile {
  username: string;
  trafficUsed: number;   // 字节
  trafficTotal: number;  // 字节
  expiresAt: number;     // unix 秒
  totpEnabled: boolean;
  role: string;
}

export interface LogEntry {
  ts: number;
  level: 'DEBUG' | 'INFO' | 'WARN' | 'ERROR';
  category: 'connect' | 'heartbeat' | 'manual' | 'system';
  message: string;
}

export class AppStore {
  static context: common.UIAbilityContext;

  // 登录
  static managerAddr: string = 'https://www.aldus.cn:8090';
  static token: string = '';
  static rememberPwd: boolean = false;
  static autoLogin: boolean = false;
  static netDebug: string = '';

  // 主题
  static themeMode: ThemeMode = ThemeMode.DARK;
  static isDark: boolean = AppStorage.get<boolean>('isDark') ?? true;

  static setIsDark(value: boolean): void {
    AppStore.isDark = value;
    AppStorage.set<boolean>('isDark', value);
  }

  // 业务
  static profile: Profile | null = null;
  static nodes: NodeInfo[] = [];
  static selectedNodeId: string = '';
  static connState: ConnState = 'disconnected';
  static reconnectLeft: number = 0;
  static uploadBps: number = 0;
  static downloadBps: number = 0;
  static connectedSince: number = 0; // unix 秒
  static protocol: string = 'wss';   // wss | kcp | tls-mix

  // 日志
  static logs: LogEntry[] = [];
  static logLevelFilter: string = 'ALL';
  static logKeyword: string = '';
  static autoScroll: boolean = true;

  static colors(): ColorPalette {
    const isDark = AppStorage.get<boolean>('isDark') ?? true;
    return palette(isDark);
  }

  static addLog(level: 'DEBUG' | 'INFO' | 'WARN' | 'ERROR', category: 'connect' | 'heartbeat' | 'manual' | 'system', message: string): void {
    AppStore.logs.push({ ts: Math.floor(Date.now() / 1000), level, category, message });
    if (AppStore.logs.length > 500) {
      AppStore.logs.shift();
    }
  }

  static toast(msg: string): void {
    promptAction.showToast({ message: msg, duration: 2000 });
  }
}
