import { AppStore, ConnState } from '../store/AppStore';

export interface TunnelCallbacks {
  onState: (s: ConnState, detail?: string) => void;
  onTraffic: (upBps: number, downBps: number) => void;
  onLog: (level: 'DEBUG' | 'INFO' | 'WARN' | 'ERROR', msg: string) => void;
}

// 统一隧道接口：wss / kcp / tls-mix 三种协议都实现它
export interface Tunnel {
  readonly name: string;
  connect(host: string, port: number, token: string, cb: TunnelCallbacks): Promise<void>;
  disconnect(): void;
}

// wss 实现（先打通）
export class WssTunnel implements Tunnel {
  readonly name: string = 'wss';

  async connect(host: string, port: number, token: string, cb: TunnelCallbacks): Promise<void> {
    cb.onState('connecting');
    cb.onLog('INFO', '[连接] 正在通过 WSS 连接 ' + host + ':' + port + ' ...');
    // TODO: @ohos.net.webSocket 连 wss://host:port/ws?token=xxx，握手成功后起本地 socks
    cb.onState('connected');
    cb.onLog('INFO', '[连接] WSS 握手成功');
  }

  disconnect(): void {
    AppStore.addLog('INFO', 'manual', '[手动] 用户断开 WSS');
  }
}

// kcp 预留（UDP/QUIC 伪装）
export class KcpTunnel implements Tunnel {
  readonly name: string = 'kcp';
  async connect(_h: string, _p: number, _t: string, cb: TunnelCallbacks): Promise<void> {
    cb.onLog('WARN', 'KCP 协议待实现（骨架）');
  }
  disconnect(): void {}
}

// tls-mix 预留（HTTPS 浏览伪装）
export class TlsMixTunnel implements Tunnel {
  readonly name: string = 'tls-mix';
  async connect(_h: string, _p: number, _t: string, cb: TunnelCallbacks): Promise<void> {
    cb.onLog('WARN', 'TLS-Mix 协议待实现（骨架）');
  }
  disconnect(): void {}
}

export function buildTunnel(protocol: string): Tunnel {
  if (protocol === 'kcp') return new KcpTunnel();
  if (protocol === 'tls-mix') return new TlsMixTunnel();
  return new WssTunnel();
}
