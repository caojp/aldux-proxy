export interface MuxStream {
  streamId: number;
  remoteAddr: string;
  remotePort: number;
  write: (data: ArrayBuffer) => void;
  close: () => void;
  onData: ((data: ArrayBuffer) => void) | null;
  onClose: (() => void) | null;
}

export class Mux {
  private streams: Map<number, MuxStream> = new Map();
  private nextStreamId: number = 1;
  private onStream: ((stream: MuxStream) => void) | null = null;
  private onSend: ((data: ArrayBuffer) => void) | null = null;

  constructor() {
  }

  // 设置回调
  setCallbacks(onStream: (stream: MuxStream) => void, onSend: (data: ArrayBuffer) => void): void {
    this.onStream = onStream;
    this.onSend = onSend;
  }

  // 打开新流（客户端主动发起）
  openStream(remoteAddr: string, remotePort: number): MuxStream {
    const streamId = this.nextStreamId++;
    
    const stream: MuxStream = {
      streamId,
      remoteAddr,
      remotePort,
      write: (data: ArrayBuffer) => {
        this.sendData(streamId, data);
      },
      close: () => {
        this.sendClose(streamId);
      },
      onData: null,
      onClose: null
    };

    this.streams.set(streamId, stream);
    this.sendOpen(streamId, remoteAddr, remotePort);
    
    return stream;
  }

  // 接收数据（从 WebSocket 收到数据时调用）
  receive(data: ArrayBuffer): void {
    // 解析 mux 协议
    // 格式：[streamId(4字节)] [length(4字节)] [data]
    if (data.byteLength < 8) {
      return;
    }
    
    const view = new DataView(data);
    const streamId = view.getUint32(0);
    const length = view.getUint32(4);
    
    if (data.byteLength < 8 + length) {
      return;
    }
    
    const payload = data.slice(8, 8 + length);
    
    // 找到对应的流
    const stream = this.streams.get(streamId);
    if (stream && stream.onData) {
      stream.onData(payload);
    }
  }

  private sendOpen(streamId: number, addr: string, port: number): void {
    // TODO: 发送打开流的消息
    if (this.onSend) {
      // 简化实现
      this.onSend(new ArrayBuffer(0));
    }
  }

  private sendData(streamId: number, data: ArrayBuffer): void {
    // TODO: 发送数据
    if (this.onSend) {
      // 构造 mux 数据包：[streamId] [length] [data]
      const header = new Uint8Array(8);
      new DataView(header.buffer).setUint32(0, streamId);
      new DataView(header.buffer).setUint32(4, data.byteLength);
      
      const combined = new Uint8Array(8 + data.byteLength);
      combined.set(header, 0);
      combined.set(new Uint8Array(data), 8);
      
      this.onSend(combined.buffer);
    }
  }

  private sendClose(streamId: number): void {
    // 发送关闭流的消息
    if (this.onSend) {
      // 格式：[streamId(4字节)] [length=0(4字节)] [type=1(1字节)]
      // 简化实现：用 length=0 表示关闭
      const header = new Uint8Array(8);
      new DataView(header.buffer).setUint32(0, streamId);
      new DataView(header.buffer).setUint32(4, 0); // length=0 表示关闭流
      
      this.onSend(header.buffer);
    }
    this.streams.delete(streamId);
  }

  // 关闭所有流
  closeAll(): void {
    for (const stream of this.streams.values()) {
      stream.close();
    }
    this.streams.clear();
  }
}
