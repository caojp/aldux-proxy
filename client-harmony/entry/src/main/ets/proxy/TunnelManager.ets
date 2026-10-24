import { AppStore, ConnState } from '../store/AppStore';
import { Socks5Server } from './Socks5Server';
import { WssTunnel, Tunnel, TunnelCallbacks } from '../protocol/Tunnel';
import { TrafficStats } from './TrafficStats';
import { AutoReconnect } from './AutoReconnect';

export interface TunnelManagerCallbacks {
  onState: (s: ConnState, detail?: string) => void;
  onTraffic: (upBps: number, downBps: number) => void;
  onLog: (level: 'DEBUG' | 'INFO' | 'WARN' | 'ERROR', msg: string) => void;
}

export class TunnelManager {
  private tunnel: Tunnel | null = null;
  private socks5Server: Socks5Server | null = null;
  private trafficStats: TrafficStats | null = null;
  private autoReconnect: AutoReconnect | null = null;
  private callbacks: TunnelManagerCallbacks | null = null;
  private running: boolean = false;
  private host: string = '';
  private port: number = 8443;
  private token: string = '';

  async start(host: string, port: number, token: string, cb: TunnelManagerCallbacks): Promise<void> {
    this.callbacks = cb;
    this.running = true;
    this.host = host;
    this.port = port;
    this.token = token;

    // 初始化流量统计
    this.trafficStats = new TrafficStats();

    // 初始化自动重连
    this.autoReconnect = new AutoReconnect({
      enabled: true,
      maxRetries: 10,
      initialDelayMs: 1000,
      maxDelayMs: 30000,
      backoffMultiplier: 2
    });
    this.autoReconnect.setCallbacks(async () => {
      await this.connectTunnel();
    });

    try {
      // 1. 建立隧道连接
      cb.onState('connecting');
      cb.onLog('INFO', '[启动] 正在建立隧道连接...');
      await this.connectTunnel();
      
      // 2. 启动本地 SOCKS5 代理服务
      cb.onLog('INFO', '[启动] 正在启动本地 SOCKS5 代理服务...');
      this.socks5Server = new Socks5Server();
      await this.socks5Server.start(1080, this.tunnel!, cb);

      // 3. 启动 VPN 服务（TODO）
      cb.onLog('INFO', '[启动] 正在启动 VPN 服务...');
      // await this.startVpn();
      
      cb.onState('connected');
      cb.onLog('INFO', '[启动] 代理服务已全部启动');

      // 启动流量统计定时器
      setInterval(() => {
        if (this.trafficStats && this.callbacks) {
          const stats = this.trafficStats.getStats();
          this.callbacks.onTraffic(stats.upBps, stats.downBps);
        }
      }, 1000);

    } catch (e) {
      const err = e as Error;
      cb.onState('failed', err.message);
      cb.onLog('ERROR', `[启动] 失败: ${err.message}`);
      await this.stop();
      throw e;
    }
  }

  async stop(): Promise<void> {
    this.running = false;
    
    // 停止自动重连
    if (this.autoReconnect) {
      this.autoReconnect.cancel();
    }
    
    // 停止 SOCKS5 服务
    if (this.socks5Server) {
      await this.socks5Server.stop();
      this.socks5Server = null;
    }
    
    // 关闭隧道
    if (this.tunnel) {
      this.tunnel.disconnect();
      this.tunnel = null;
    }
    
    if (this.callbacks) {
      this.callbacks.onState('disconnected');
      this.callbacks.onLog('INFO', '[停止] 代理服务已全部停止');
    }
  }

  private async connectTunnel(): Promise<void> {
    const cb = this.callbacks!;

    // 创建隧道
    this.tunnel = new WssTunnel();

    // 设置隧道回调
    const tunnelCallbacks: TunnelCallbacks = {
      onState: (s: ConnState, detail?: string) => {
        cb.onState(s);
        
        // 如果连接断开，触发自动重连
        if (s === 'disconnected' && this.running && this.autoReconnect) {
          cb.onLog('WARN', '[连接] 连接断开，准备重连...');
          this.autoReconnect.trigger();
        }
      },
      onTraffic: (upBps: number, downBps: number) => {
        cb.onTraffic(upBps, downBps);
      },
      onLog: (level: 'DEBUG' | 'INFO' | 'WARN' | 'ERROR', msg: string) => {
        cb.onLog(level, msg);
      },
      onData: (data: ArrayBuffer) => {
        // mux 模式下数据由 SmuxSession 按流分发，直接回给对应本地连接；
        // 这里只做下行流量统计。
        if (this.trafficStats) {
          this.trafficStats.addDown(data.byteLength);
        }
      }
    };

    // 连接隧道
    await this.tunnel.connect(this.host, this.port, this.token, tunnelCallbacks);
  }

  // TODO: 启动 VPN 服务
  // private async startVpn(): Promise<void> {
  //   // 启动 VpnExtensionAbility
  //   // 创建虚拟网卡
  //   // 配置路由
  //   // 开始读取流量
  // }
}
