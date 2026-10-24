// smux v1 客户端实现（与 node 端 xtaci/smux v1.5.57 服务端兼容）
// 帧格式：[Version(1)=1][Cmd(1)][StreamID(4) LittleEndian][Length(2) LittleEndian][Payload...]
// （注意 StreamID 在前、Length 在后，与 xtaci/smux frame.go 的 rawHeader 布局一致）
// 命令：SYN=0(开流) FIN=1(关流) PSH=2(数据) NOP=3(心跳)
//
// 重要：xtaci/smux 服务端收到 SYN 后只在本地创建流并交给 AcceptStream，
// **不会回发 SYN 做确认**（smux v1 没有 SYN-ACK 语义）。
// 因此客户端发完 SYN 即可认为流已打开，绝不能等待服务端 SYN，否则必然 10s 超时。
//
// 流 ID：客户端只使用奇数（1,3,5...），服务端使用偶数，两侧 ID 空间不能重叠。

const SMUX_VERSION = 1;
const CMD_SYN = 0;
const CMD_FIN = 1;
const CMD_PSH = 2;
const CMD_NOP = 3;
const HEADER_SIZE = 8;

// 一条 smux 流：对应一个本地代理连接
export class SmuxStream {
  sid: number;
  private session: SmuxSession;
  private closed: boolean = false;
  onData: ((data: ArrayBuffer) => void) | null = null;
  onClose: (() => void) | null = null;

  constructor(sid: number, session: SmuxSession) {
    this.sid = sid;
    this.session = session;
  }

  // 通过流发送数据（PSH 帧）
  send(data: ArrayBuffer): void {
    if (this.closed) return;
    this.session.sendFrame(CMD_PSH, this.sid, data);
  }

  // 关闭流（FIN 帧）
  close(): void {
    if (this.closed) return;
    this.closed = true;
    this.session.sendFrame(CMD_FIN, this.sid, null);
    this.session.removeStream(this.sid);
    if (this.onClose) {
      this.onClose();
    }
  }
}

// smux 会话：在一条 WebSocket 上多路复用多条流
export class SmuxSession {
  private sendFn: (data: ArrayBuffer) => void;
  private nextSid: number = 1;
  private streams: Map<number, SmuxStream> = new Map();
  private buffer: Uint8Array = new Uint8Array(0);
  private closed: boolean = false;

  constructor(sendFn: (data: ArrayBuffer) => void) {
    this.sendFn = sendFn;
  }

  // 打开一条新流：发送 SYN 后立即返回（smux v1 无 SYN-ACK，不能等服务端确认）
  openStream(): Promise<SmuxStream> {
    if (this.closed) {
      return Promise.reject(new Error('smux session closed'));
    }
    const sid = this.nextSid;
    // 客户端只占用奇数流 ID，步进 2，避免与服务端偶数 ID 冲突
    this.nextSid += 2;
    if (this.nextSid > 0xffffff00) {
      this.nextSid = 1;
    }

    const stream = new SmuxStream(sid, this);
    // 先注册再发 SYN：服务端响应可能紧随其后到达，PSH 必须能命中已注册的流
    this.streams.set(sid, stream);
    this.sendFrame(CMD_SYN, sid, null);
    return Promise.resolve(stream);
  }

  // 发送 NOP 心跳。node 端 smux KeepAliveTimeout=30s，
  // 30s 内收不到对端任何帧就会关闭整个会话，空闲时必须靠它保活。
  sendNop(): void {
    this.sendFrame(CMD_NOP, 0, null);
  }

  // 底层收到数据（WebSocket 二进制消息），解析并分发帧
  onData(data: ArrayBuffer): void {
    if (this.closed) return;
    const newData = new Uint8Array(data);
    const temp = new Uint8Array(this.buffer.length + newData.length);
    temp.set(this.buffer, 0);
    temp.set(newData, this.buffer.length);
    this.buffer = temp;

    while (this.buffer.length >= HEADER_SIZE) {
      const ver = this.buffer[0];
      const cmd = this.buffer[1];
      const len = (this.buffer[2] | (this.buffer[3] << 8)) & 0xffff; // LE
      const sid = (this.buffer[4] | (this.buffer[5] << 8) |
        (this.buffer[6] << 16) | (this.buffer[7] << 24)) >>> 0; // LE
      const total = HEADER_SIZE + len;
      if (this.buffer.length < total) {
        break; // 等待完整帧
      }

      if (ver === SMUX_VERSION) {
        const payload = this.buffer.slice(HEADER_SIZE, total);
        this.handleFrame(cmd, sid, payload);
      }

      // 移除已处理帧（无论版本是否匹配）
      this.buffer = this.buffer.slice(total);
    }
  }

  private handleFrame(cmd: number, sid: number, payload: Uint8Array): void {
    switch (cmd) {
      case CMD_SYN: {
        // 服务端主动开流（本场景 node 只会 Accept，不会 Open；此处仅做兼容）
        if (!this.streams.has(sid)) {
          this.streams.set(sid, new SmuxStream(sid, this));
        }
        break;
      }
      case CMD_PSH: {
        const s = this.streams.get(sid);
        if (s && s.onData) {
          const ab = payload.buffer.slice(payload.byteOffset, payload.byteOffset + payload.byteLength) as ArrayBuffer;
          s.onData(ab);
        }
        break;
      }
      case CMD_FIN: {
        const s = this.streams.get(sid);
        if (s) {
          this.streams.delete(sid);
          if (s.onClose) {
            s.onClose();
          }
        }
        break;
      }
      case CMD_NOP:
        // 心跳帧，忽略
        break;
      default:
        break;
    }
  }

  // 发送一帧（由流或会话调用）
  sendFrame(cmd: number, sid: number, data: ArrayBuffer | null): void {
    if (this.closed) return;
    const len = data ? data.byteLength : 0;
    const frame = new Uint8Array(HEADER_SIZE + len);
    frame[0] = SMUX_VERSION;
    frame[1] = cmd;
    frame[2] = len & 0xff;
    frame[3] = (len >> 8) & 0xff;
    frame[4] = sid & 0xff;
    frame[5] = (sid >> 8) & 0xff;
    frame[6] = (sid >> 16) & 0xff;
    frame[7] = (sid >> 24) & 0xff;
    if (data && len > 0) {
      frame.set(new Uint8Array(data), HEADER_SIZE);
    }
    this.sendFn(frame.buffer as ArrayBuffer);
  }

  removeStream(sid: number): void {
    this.streams.delete(sid);
  }

  close(): void {
    if (this.closed) return;
    this.closed = true;
    const all = Array.from(this.streams.values());
    for (let i = 0; i < all.length; i++) {
      all[i].close();
    }
    this.streams.clear();
  }
}
