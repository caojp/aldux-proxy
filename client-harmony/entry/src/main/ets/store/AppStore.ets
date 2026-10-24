import { common } from '@kit.AbilityKit';
import { promptAction } from '@kit.ArkUI';
import { hilog } from '@kit.PerformanceAnalysisKit';
import { ColorPalette, ThemeMode, palette } from '../theme/AppTheme';
import preferences from '@ohos.data.preferences';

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
  category: 'connect' | 'heartbeat' | 'manual' | 'system' | 'browser';
  message: string;
}

export class AppStore {
  static context: common.UIAbilityContext;
  static pref: preferences.Preferences | null = null;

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
    AppStore.savePref('isDark', value);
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

  // 初始化 preferences
  static async initPref(): Promise<void> {
    if (!AppStore.context) {
      return;
    }
    AppStore.pref = await preferences.getPreferences(AppStore.context, 'aldus_proxy');
    
    // 读取保存的配置
    AppStore.managerAddr = await AppStore.getPref('managerAddr', 'https://www.aldus.cn:8090') as string;
    AppStore.isDark = await AppStore.getPref('isDark', true) as boolean;
    AppStore.autoLogin = await AppStore.getPref('autoLogin', false) as boolean;
    AppStore.rememberPwd = await AppStore.getPref('rememberPwd', false) as boolean;
    // token / 连接参数：VPN 扩展进程需要从 Preferences 读取，无法共享内存状态
    AppStore.token = await AppStore.getPref('token', '') as string;
    AppStore.protocol = await AppStore.getPref('protocol', 'wss') as string;
  }

  // 读取配置
  static async getPref(key: string, defaultValue: Object): Promise<Object> {
    if (!AppStore.pref) {
      return defaultValue;
    }
    try {
      return await AppStore.pref.get(key, defaultValue);
    } catch (e) {
      return defaultValue;
    }
  }

  // 保存配置
  static async savePref(key: string, value: Object): Promise<void> {
    if (!AppStore.pref) {
      return;
    }
    try {
      await AppStore.pref.put(key, value);
      await AppStore.pref.flush();
    } catch (e) {
      // 忽略错误
    }
  }

  static colors(): ColorPalette {
    const isDark = AppStorage.get<boolean>('isDark') ?? true;
    return palette(isDark);
  }

  static addLog(level: 'DEBUG' | 'INFO' | 'WARN' | 'ERROR', category: 'connect' | 'heartbeat' | 'manual' | 'system' | 'browser', message: string): void {
    const entry: LogEntry = { ts: Math.floor(Date.now() / 1000), level, category, message };
    AppStore.logs.push(entry);
    if (AppStore.logs.length > 500) {
      AppStore.logs.shift();
    }
    
    // 同时输出到系统日志
    const domain = 0xA001;
    const tag = 'AldusProxy';
    const fullMsg = '[' + category + '] ' + message;
    switch (level) {
      case 'DEBUG':
        hilog.debug(domain, tag, '%{public}s', fullMsg);
        break;
      case 'INFO':
        hilog.info(domain, tag, '%{public}s', fullMsg);
        break;
      case 'WARN':
        hilog.warn(domain, tag, '%{public}s', fullMsg);
        break;
      case 'ERROR':
        hilog.error(domain, tag, '%{public}s', fullMsg);
        break;
    }
  }

  static toast(msg: string): void {
    promptAction.showToast({ message: msg, duration: 2000 });
  }
}
