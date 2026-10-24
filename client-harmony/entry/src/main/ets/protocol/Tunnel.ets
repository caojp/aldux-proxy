import { webSocket } from '@kit.NetworkKit';
import { AppStore, ConnState } from '../store/AppStore';
import { SmuxSession, SmuxStream } from './Smux';

export interface TunnelCallbacks {
  onState: (s: ConnState, detail?: string) => void;
  onTraffic: (upBps: number, downBps: number) => void;
  onLog: (level: 'DEBUG' | 'INFO' | 'WARN' | 'ERROR', msg: string) => void;
  onData?: (data: ArrayBuffer) => void; // 收到服务器数据时的回调
}

// 统一隧道接口：wss / kcp / tls-mix 三种协议都实现它
export interface Tunnel {
  readonly name: string;
  connect(host: string, port: number, token: string, cb: TunnelCallbacks): Promise<void>;
  disconnect(): void;
  send(data: string | ArrayBuffer): void;
  // 打开一条多路复用流（smux），每个本地代理连接对应一条流；不支持的协议 reject
  openStream(): Promise<SmuxStream>;
}

// wss 实现
export class WssTunnel implements Tunnel {
  readonly name: string = 'wss';
  private ws: webSocket.WebSocket | null = null;
  private callbacks: TunnelCallbacks | null = null;
  // smux 多路复用会话：一条 WS 承载多条流（每个本地连接一条流）
  private session: SmuxSession | null = null;
  // smux NOP 心跳定时器：node 端 30s 收不到任何帧会关闭整个会话
  private nopTimer: number = -1;

  // 打开一条 smux 流（供 Socks5Server 每个本地连接使用）
  openStream(): Promise<SmuxStream> {
    if (!this.session) {
      return Promise.reject(new Error('smux session not ready'));
    }
    return this.session.openStream();
  }

  async connect(host: string, port: number, token: string, cb: TunnelCallbacks): Promise<void> {
    this.callbacks = cb;
    cb.onState('connecting');
    cb.onLog('INFO', '[连接] 正在通过 WSS 连接 ' + host + ':' + port + ' ...');

    try {
      // 创建 WebSocket 实例
      this.ws = webSocket.createWebSocket();

      // 监听事件
      this.ws.on('open', (err, data) => {
        cb.onState('connected');
        cb.onLog('INFO', '[连接] WSS 握手成功');

        // 建立 smux 会话（node 端按首字节区分协议：0x01=smux Mux 模式）
        this.session = new SmuxSession((ab: ArrayBuffer) => {
          this.send(ab);
        });
        cb.onLog('INFO', '[连接] smux 会话已建立，等待本地连接创建流');

        // 10s 一次 NOP 心跳：node 端 smux KeepAliveTimeout=30s，
        // 浏览器空闲超过 30s 若不保活，整个 mux 会话会被服务端关闭，
        // 之后再开页面就会表现为"已连接但打不开网页"。
        if (this.nopTimer !== -1) {
          clearInterval(this.nopTimer);
        }
        this.nopTimer = setInterval(() => {
          if (this.session) {
            this.session.sendNop();
          }
        }, 10000) as number;
      });

      this.ws.on('message', (err, data) => {
        // 统一转 ArrayBuffer
        let buf: ArrayBuffer | null = null;
        if (typeof data === 'string') {
          cb.onLog('DEBUG', '[接收] 收到文本消息: ' + (data as string).substring(0, Math.min(100, (data as string).length)));
          return;
        } else if (data instanceof ArrayBuffer) {
          buf = data as ArrayBuffer;
        } else {
          try {
            buf = data as ArrayBuffer;
          } catch (e) {
            cb.onLog('ERROR', '[接收] 转换失败');
            return;
          }
        }
        if (!buf) return;

        // 所有二进制数据交给 smux 会话按帧解析分发
        if (this.session) {
          this.session.onData(buf);
        } else {
          cb.onLog('WARN', '[接收] smux 会话未就绪，丢弃数据');
        }
      });

      this.ws.on('close', (err, data) => {
        if (this.nopTimer !== -1) {
          clearInterval(this.nopTimer);
          this.nopTimer = -1;
        }
        if (this.session) {
          this.session.close();
          this.session = null;
        }
        cb.onState('disconnected', '连接已关闭');
        cb.onLog('WARN', '[连接] WebSocket 连接已关闭');
      });

      this.ws.on('error', (err) => {
        cb.onState('failed', err.message);
        cb.onLog('ERROR', '[连接] WebSocket 错误: ' + err.message);
      });

      // 连接 WebSocket
      const url = 'wss://' + host + ':' + port + '/ws?token=' + token;
      cb.onLog('DEBUG', '[连接] 连接 URL: ' + url);

      await this.ws.connect(url);

    } catch (e) {
      const err = e as Error;
      cb.onState('failed', err.message);
      cb.onLog('ERROR', '[连接] WebSocket 连接失败: ' + err.message);
    }
  }

  disconnect(): void {
    if (this.nopTimer !== -1) {
      clearInterval(this.nopTimer);
      this.nopTimer = -1;
    }
    if (this.session) {
      this.session.close();
      this.session = null;
    }
    if (this.ws) {
      this.ws.close((err) => {
        AppStore.addLog('INFO', 'manual', '[手动] 用户断开 WSS');
      });
      this.ws = null;
    }
    if (this.callbacks) {
      this.callbacks.onState('disconnected');
    }
  }

  // mux 模式下数据必须走 smux 流（Socks5Server 用 openStream 建流后发送）；
  // 本方法为会话层发送原语，SmuxSession 的 sendFn 会调用它
  send(data: string | ArrayBuffer): void {
    if (this.ws) {
      this.ws.send(data, (err) => {
        if (err) {
          AppStore.addLog('ERROR', 'system', '[发送] WebSocket 发送失败: ' + err.message);
        }
      });
    }
  }
}

// kcp 预留（UDP/QUIC 伪装）
export class KcpTunnel implements Tunnel {
  readonly name: string = 'kcp';
  async connect(_h: string, _p: number, _t: string, cb: TunnelCallbacks): Promise<void> {
    cb.onLog('WARN', 'KCP 协议待实现（骨架）');
  }
  disconnect(): void {}
  send(_data: string | ArrayBuffer): void {}
  openStream(): Promise<SmuxStream> {
    return Promise.reject(new Error('KCP 未实现 openStream'));
  }
}

// tls-mix 预留（HTTPS 浏览伪装）
export class TlsMixTunnel implements Tunnel {
  readonly name: string = 'tls-mix';
  async connect(_h: string, _p: number, _t: string, cb: TunnelCallbacks): Promise<void> {
    cb.onLog('WARN', 'TLS-Mix 协议待实现（骨架）');
  }
  disconnect(): void {}
  send(_data: string | ArrayBuffer): void {}
  openStream(): Promise<SmuxStream> {
    return Promise.reject(new Error('TLS-Mix 未实现 openStream'));
  }
}

export function buildTunnel(protocol: string): Tunnel {
  if (protocol === 'kcp') return new KcpTunnel();
  if (protocol === 'tls-mix') return new TlsMixTunnel();
  return new WssTunnel();
}
