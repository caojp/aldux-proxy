import { socket } from '@kit.NetworkKit';
import { AppStore } from '../store/AppStore';
import type { Tunnel } from '../protocol/Tunnel';
import type { SmuxStream } from '../protocol/Smux';

export interface Socks5ServerCallbacks {
  onLog: (level: 'DEBUG' | 'INFO' | 'WARN' | 'ERROR', msg: string) => void;
}

// 查找 HTTP 头部结束位置（\r\n\r\n），找不到返回 -1
function findHeaderEnd(buf: Uint8Array): number {
  for (let i = 0; i + 3 < buf.length; i++) {
    if (buf[i] === 13 && buf[i + 1] === 10 && buf[i + 2] === 13 && buf[i + 3] === 10) {
      return i;
    }
  }
  return -1;
}

function bytesToAscii(buf: Uint8Array): string {
  let s = '';
  for (let i = 0; i < buf.length; i++) {
    s += String.fromCharCode(buf[i]);
  }
  return s;
}

function asciiToBytes(s: string): Uint8Array {
  const b = new Uint8Array(s.length);
  for (let i = 0; i < s.length; i++) {
    b[i] = s.charCodeAt(i) & 0xff;
  }
  return b;
}

// 构造发给 node 的 SOCKS5 CONNECT 请求（ATYP=3 域名）
function buildSocks5Connect(host: string, port: number): Uint8Array {
  const hostBytes = asciiToBytes(host);
  const req = new Uint8Array(4 + 1 + hostBytes.length + 2);
  req[0] = 0x05;
  req[1] = 0x01;
  req[2] = 0x00;
  req[3] = 0x03;
  req[4] = hostBytes.length;
  req.set(hostBytes, 5);
  req[5 + hostBytes.length] = (port >> 8) & 0xff;
  req[6 + hostBytes.length] = port & 0xff;
  return req;
}

interface HttpTarget {
  host: string;
  port: number;
}

// 解析明文 HTTP 代理请求行中的绝对 URI（http://host[:port]/path）
// 返回 null 表示无法处理（https 绝对 URI 需要 TLS 终结，暂不支持）
function parseHttpAbsoluteUri(target: string): HttpTarget | null {
  const schemeIdx = target.indexOf('://');
  if (schemeIdx <= 0) return null;
  const scheme = target.slice(0, schemeIdx).toLowerCase();
  if (scheme !== 'http') return null;

  let rest = target.slice(schemeIdx + 3);
  const slash = rest.indexOf('/');
  let authority = slash >= 0 ? rest.slice(0, slash) : rest;
  const at = authority.lastIndexOf('@');
  if (at >= 0) authority = authority.slice(at + 1);
  if (authority.length === 0) return null;

  let host = authority;
  let port = 80;
  if (authority.startsWith('[')) {
    const end = authority.indexOf(']');
    if (end < 0) return null;
    host = authority.slice(1, end);
    const tail = authority.slice(end + 1);
    if (tail.startsWith(':')) {
      const p = parseInt(tail.slice(1));
      if (!Number.isNaN(p)) port = p;
    }
  } else {
    const idx = authority.lastIndexOf(':');
    if (idx > 0) {
      host = authority.slice(0, idx);
      const p = parseInt(authority.slice(idx + 1));
      if (!Number.isNaN(p)) port = p;
    }
  }
  // node 侧 SOCKS5 用域名形式拨号，IPv6 字面量暂不支持
  if (host.length === 0 || host.indexOf(':') >= 0) return null;
  return { host: host, port: port };
}


// 单个本地连接的处理上下文（每个连接独立状态机 + 独立 smux 流）
class ConnCtx {
  conn: socket.TCPSocketConnection;
  mode: string = 'none'; // 'socks5' | 'http'
  handshakeDone: boolean = false;
  httpHeaderParsed: boolean = false;
  httpConnected: boolean = false;
  httpIsConnect: boolean = false; // true=CONNECT 隧道，false=明文 HTTP 转发
  stream: SmuxStream | null = null;
  // 阶段：parse(解析本地请求) -> opening(等待流建立) -> await_resp(等待 node 响应) -> relay(转发)
  stage: string = 'parse';
  targetBytes: Uint8Array | null = null;
  respBuf: Uint8Array = new Uint8Array(0);
  buffer: Uint8Array = new Uint8Array(0);

  constructor(conn: socket.TCPSocketConnection) {
    this.conn = conn;
  }
}

export class Socks5Server {
  private server: socket.TCPSocketServer | null = null;
  private tunnel: Tunnel | null = null;
  private callbacks: Socks5ServerCallbacks | null = null;
  private port: number = 1080;
  private running: boolean = false;
  private ctxs: ConnCtx[] = [];

  async start(port: number, tunnel: Tunnel, cb: Socks5ServerCallbacks): Promise<void> {
    this.port = port;
    this.tunnel = tunnel;
    this.callbacks = cb;
    this.running = true;

    try {
      // 创建 TCP 服务器
      this.server = socket.constructTCPSocketServerInstance();

      // 监听新连接
      this.server.on('connect', (connection: socket.TCPSocketConnection) => {
        this.handleConnection(connection);
      });

      // 开始监听
      await this.server.listen({ address: '127.0.0.1', port: this.port, family: 1 });
      cb.onLog('INFO', `[代理] 本地代理服务已启动，监听端口 ${this.port}（SOCKS5 + HTTP，多连接）`);
    } catch (e) {
      const err = e as Error;
      cb.onLog('ERROR', `[代理] 启动失败: ${err.message}`);
      throw err;
    }
  }

  async stop(): Promise<void> {
    this.running = false;
    // 关闭所有连接（会触发各连接的 close 清理）
    for (let i = 0; i < this.ctxs.length; i++) {
      const ctx = this.ctxs[i];
      try {
        if (ctx.stream) {
          ctx.stream.close();
        }
        await ctx.conn.close();
      } catch (e) {}
    }
    this.ctxs = [];
    if (this.server) {
      await this.server.close();
      this.server = null;
    }
    if (this.callbacks) {
      this.callbacks.onLog('INFO', '[代理] 本地代理服务已停止');
    }
  }

  private handleConnection(connection: socket.TCPSocketConnection): void {
    if (!this.callbacks || !this.tunnel) return;

    const ctx = new ConnCtx(connection);
    this.ctxs.push(ctx);
    this.callbacks.onLog('DEBUG', '[代理] 新连接（并发 ' + this.ctxs.length + '）');

    connection.on('message', (info: socket.SocketMessageInfo) => {
      if (!this.running) return;
      const data: ArrayBuffer = info.message;
      AppStore.uploadBps += data.byteLength;

      // 追加到本地缓冲
      const newData = new Uint8Array(data);
      const temp = new Uint8Array(ctx.buffer.length + newData.length);
      temp.set(ctx.buffer, 0);
      temp.set(newData, ctx.buffer.length);
      ctx.buffer = temp;

      this.processBuffer(ctx);
    });

    connection.on('close', () => {
      // 本地连接关闭：关闭对应 smux 流
      this.callbacks?.onLog('DEBUG', '[代理] 连接关闭');
      if (ctx.stream) {
        ctx.stream.close();
      }
      const idx = this.ctxs.indexOf(ctx);
      if (idx >= 0) {
        this.ctxs.splice(idx, 1);
      }
    });

    connection.on('error', (err: Error) => {
      this.callbacks?.onLog('WARN', `[代理] 连接错误: ${err.message}`);
      if (ctx.stream) {
        ctx.stream.close();
      }
      const idx = this.ctxs.indexOf(ctx);
      if (idx >= 0) {
        this.ctxs.splice(idx, 1);
      }
    });
  }

  // 处理连接缓冲区的本地协议数据
  private processBuffer(ctx: ConnCtx): void {
    const conn = ctx.conn;

    // 1. 识别协议（首字节 0x05=SOCKS5，ASCII C/G/P/D/H/O=HTTP）
    if (ctx.mode === 'none') {
      if (ctx.buffer.length < 1) return;
      if (ctx.buffer[0] === 0x05) {
        ctx.mode = 'socks5';
      } else if ((ctx.buffer[0] >= 0x41 && ctx.buffer[0] <= 0x5a) ||
        (ctx.buffer[0] >= 0x61 && ctx.buffer[0] <= 0x7a)) {
        // HTTP 方法首字母（GET/POST/PUT/DELETE/HEAD/OPTIONS/PATCH/TRACE/CONNECT…）
        ctx.mode = 'http';
      } else {
        this.callbacks?.onLog('WARN', '[代理] 无法识别协议, 首字节=' + ctx.buffer[0]);
        conn.close();
        return;
      }
      this.callbacks?.onLog('INFO', '[代理] 新连接协议: ' + (ctx.mode === 'socks5' ? 'SOCKS5' : 'HTTP'));
    }

    // 2. 解析本地请求，得到 CONNECT 目标（构造发给 node 的 SOCKS5 请求）
    if (ctx.stage === 'parse' && !ctx.targetBytes) {
      if (ctx.mode === 'socks5') {
        if (!ctx.handshakeDone) {
          // SOCKS5 握手
          if (ctx.buffer.length >= 3) {
            if (ctx.buffer[0] === 0x05 && ctx.buffer[1] === 0x01) {
              const resp = new Uint8Array([0x05, 0x00]);
              conn.send({ data: resp.buffer });
              ctx.handshakeDone = true;
              ctx.buffer = new Uint8Array(0);
              this.callbacks?.onLog('DEBUG', '[SOCKS5] 本地握手完成');
            } else {
              conn.close();
              return;
            }
          } else {
            return;
          }
        } else {
          // SOCKS5 请求
          if (ctx.buffer.length < 4) return;
          const ver = ctx.buffer[0];
          const cmd = ctx.buffer[1];
          const atyp = ctx.buffer[3];
          if (ver !== 0x05) { conn.close(); return; }
          if (cmd !== 0x01) { conn.close(); return; }

          let addrLen = 0;
          let addrStart = 4;
          if (atyp === 0x01) {
            addrLen = 4;
          } else if (atyp === 0x03) {
            if (ctx.buffer.length < 5) return;
            addrLen = ctx.buffer[4];
            addrStart = 5;
          } else if (atyp === 0x04) {
            addrLen = 16;
          } else {
            conn.close();
            return;
          }
          const totalLen = addrStart + addrLen + 2;
          if (ctx.buffer.length < totalLen) return;

          // 构造发给 node 的 SOCKS5 CONNECT 请求（node ReadRequest 直接解析）
          ctx.targetBytes = ctx.buffer.slice(0, totalLen);
          ctx.buffer = ctx.buffer.slice(totalLen);

          let targetAddr = '';
          if (atyp === 0x01) {
            targetAddr = `${ctx.targetBytes[4]}.${ctx.targetBytes[5]}.${ctx.targetBytes[6]}.${ctx.targetBytes[7]}`;
          } else if (atyp === 0x03) {
            const domainBytes = ctx.targetBytes.slice(5, 5 + addrLen);
            targetAddr = String.fromCharCode(...Array.from(domainBytes));
          } else {
            targetAddr = 'ipv6';
          }
          const targetPort = (ctx.targetBytes[addrStart + addrLen] << 8) | ctx.targetBytes[addrStart + addrLen + 1];
          this.callbacks?.onLog('INFO', `[SOCKS5] 请求连接: ${targetAddr}:${targetPort}`);
        }
      } else {
        // HTTP 代理：解析请求头
        if (!ctx.httpHeaderParsed) {
          const headerEnd = findHeaderEnd(ctx.buffer);
          if (headerEnd < 0) return;
          const header = bytesToAscii(ctx.buffer.slice(0, headerEnd));
          const lines = header.split('\r\n');
          const reqLine = lines.length > 0 ? lines[0] : '';
          const parts = reqLine.split(' ');
          const method = (parts.length > 0 ? parts[0] : '').toUpperCase();
          const target = parts.length > 1 ? parts[1] : '';

          if (method === 'CONNECT') {
            // HTTPS 隧道：解析 authority 形式的 target，成功后回 200
            let host = target;
            let port = 443;
            if (target.startsWith('[')) {
              const endIdx = target.indexOf(']');
              if (endIdx > 0) {
                host = target.slice(1, endIdx);
                const rest = target.slice(endIdx + 1);
                if (rest.startsWith(':')) {
                  const p = parseInt(rest.slice(1));
                  if (!Number.isNaN(p)) port = p;
                }
              }
            } else {
              const idx = target.lastIndexOf(':');
              if (idx > 0) {
                host = target.slice(0, idx);
                const p = parseInt(target.slice(idx + 1));
                if (!Number.isNaN(p)) port = p;
              }
            }
            this.callbacks?.onLog('INFO', `[HTTP] CONNECT ${host}:${port}`);

            ctx.targetBytes = buildSocks5Connect(host, port);
            ctx.httpIsConnect = true;
            // 请求头已消费，剩余数据（TLS ClientHello，如有）暂存等 CONNECT 成功
            ctx.buffer = ctx.buffer.slice(headerEnd + 4);
            ctx.httpHeaderParsed = true;
          } else {
            // 明文 HTTP：请求行使用绝对 URI（http://host[:port]/path）
            const parsed = parseHttpAbsoluteUri(target);
            if (!parsed) {
              this.callbacks?.onLog('WARN', `[HTTP] 不支持的请求目标: ${target}`);
              conn.send({ data: asciiToBytes('HTTP/1.1 400 Bad Request\r\nContent-Length: 0\r\n\r\n').buffer });
              conn.close();
              return;
            }
            this.callbacks?.onLog('INFO', `[HTTP] ${method} http://${parsed.host}:${parsed.port}`);
            ctx.targetBytes = buildSocks5Connect(parsed.host, parsed.port);
            // 保留完整原始请求（头部 + 可能已到达的 body），CONNECT 成功后再原样发出
            ctx.httpHeaderParsed = true;
          }
        }
      }
    }

    // 3. 若已得到 CONNECT 目标且流未建立：异步建流（smux），建好后发送
    if (ctx.stage === 'parse' && ctx.targetBytes) {
      ctx.stage = 'opening';
      this.tunnel!.openStream().then((stream: SmuxStream) => {
        if (!this.running) {
          stream.close();
          return;
        }
        ctx.stream = stream;
        stream.onData = (d: ArrayBuffer) => {
          this.handleStreamData(ctx, d);
        };
        stream.onClose = () => {
          this.callbacks?.onLog('DEBUG', '[代理] 流关闭，断开本地连接');
          try {
            ctx.conn.close();
          } catch (e) {}
        };
        // 发送 SOCKS5 CONNECT 请求给 node
        stream.send(ctx.targetBytes!.buffer as ArrayBuffer);
        ctx.stage = 'await_resp';
        this.callbacks?.onLog('INFO', '[代理] 已建流并发送 CONNECT 请求');
      }).catch((e: Error) => {
        this.callbacks?.onLog('ERROR', `[代理] 建流失败: ${e.message}`);
        try {
          ctx.conn.close();
        } catch (err) {}
      });
    }

    // 4. 转发阶段：本地数据发往流
    if (ctx.stage === 'relay' && ctx.stream && ctx.buffer.length > 0) {
      ctx.stream.send(ctx.buffer.buffer as ArrayBuffer);
      ctx.buffer = new Uint8Array(0);
    }
  }

  // node 的流数据到达：解析 CONNECT 响应后进入转发
  private handleStreamData(ctx: ConnCtx, data: ArrayBuffer): void {
    if (!this.running) return;
    const conn = ctx.conn;

    // 等待 node 的 SOCKS5 CONNECT 响应（10 字节）
    if (ctx.stage === 'await_resp') {
      const nd = new Uint8Array(data);
      const temp = new Uint8Array(ctx.respBuf.length + nd.length);
      temp.set(ctx.respBuf, 0);
      temp.set(nd, ctx.respBuf.length);
      ctx.respBuf = temp;

      if (ctx.respBuf.length < 10) return; // 响应未完整
      const respOk = ctx.respBuf[0] === 0x05 && ctx.respBuf[1] === 0x00;
      // CONNECT 响应之后可能紧跟目标服务器的首段数据（如 TLS ServerHello），
      // 且响应可能被拆进多个 smux 帧，必须从累计缓冲里截取剩余部分，不能只看最后一帧。
      const leftover = ctx.respBuf.slice(10);
      ctx.respBuf = new Uint8Array(0);

      if (ctx.mode === 'http') {
        if (respOk) {
          ctx.httpConnected = true;
          if (ctx.httpIsConnect) {
            // CONNECT 隧道才需要回 200；明文 HTTP 由上游直接返回响应
            this.callbacks?.onLog('INFO', '[HTTP] CONNECT 成功，返回 HTTP 200');
            conn.send({ data: asciiToBytes('HTTP/1.1 200 Connection Established\r\n\r\n').buffer });
          } else {
            this.callbacks?.onLog('INFO', '[HTTP] 上游已连接，转发请求');
          }
        } else {
          this.callbacks?.onLog('WARN', '[HTTP] 上游连接失败，返回 HTTP 502');
          conn.send({ data: asciiToBytes('HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n').buffer });
          conn.close();
          return;
        }
      } else {
        if (respOk) {
          this.callbacks?.onLog('INFO', '[SOCKS5] CONNECT 成功');
          // 本地 SOCKS5 客户端期待标准 10 字节响应，回成功响应
          const resp = new Uint8Array(10);
          resp[0] = 0x05;
          resp[1] = 0x00;
          conn.send({ data: resp.buffer });
        } else {
          this.callbacks?.onLog('WARN', '[SOCKS5] CONNECT 失败');
          conn.close();
          return;
        }
      }

      ctx.stage = 'relay';
      // 响应之后的剩余数据补发（含本地 HTTP 请求头后缓存的 TLS 数据）
      if (ctx.buffer.length > 0 && ctx.stream) {
        ctx.stream.send(ctx.buffer.buffer as ArrayBuffer);
        ctx.buffer = new Uint8Array(0);
      }
      // 与 CONNECT 响应同帧到达的目标服务器数据，一并转发给本地连接
      if (leftover.length > 0) {
        conn.send({ data: leftover.buffer as ArrayBuffer });
      }
      return;
    }

    // 转发阶段：node 数据直接给本地连接
    if (ctx.stream && ctx.stage === 'relay') {
      conn.send({ data: data });
      this.callbacks?.onLog('DEBUG', `[代理] 下行流量: ${data.byteLength} bytes`);
    }
  }
}
