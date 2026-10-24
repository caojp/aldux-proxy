export interface TrafficStatsData {
  upBytes: number;      // 总上行字节
  downBytes: number;     // 总下行字节
  upBps: number;         // 实时上行速度 B/s
  downBps: number;       // 实时下行速度 B/s
  sessionDuration: number; // 会话持续时间（秒）
}

export class TrafficStats {
  private upBytes: number = 0;
  private downBytes: number = 0;
  private lastUpBytes: number = 0;
  private lastDownBytes: number = 0;
  private lastTime: number = 0;
  private startTime: number = 0;

  constructor() {
    this.startTime = Date.now();
    this.lastTime = Date.now();
  }

  // 添加上行流量
  addUp(bytes: number): void {
    this.upBytes += bytes;
  }

  // 添加下行流量
  addDown(bytes: number): void {
    this.downBytes += bytes;
  }

  // 计算实时速度
  calculateSpeed(): { upBps: number, downBps: number } {
    const now = Date.now();
    const elapsed = (now - this.lastTime) / 1000; // 秒

    if (elapsed < 0.1) {
      return { upBps: 0, downBps: 0 };
    }

    const upBps = (this.upBytes - this.lastUpBytes) / elapsed;
    const downBps = (this.downBytes - this.lastDownBytes) / elapsed;

    this.lastUpBytes = this.upBytes;
    this.lastDownBytes = this.downBytes;
    this.lastTime = now;

    return { upBps, downBps };
  }

  // 获取统计数据
  getStats(): TrafficStatsData {
    const speed = this.calculateSpeed();
    const duration = Math.floor((Date.now() - this.startTime) / 1000);

    return {
      upBytes: this.upBytes,
      downBytes: this.downBytes,
      upBps: speed.upBps,
      downBps: speed.downBps,
      sessionDuration: duration
    };
  }

  // 格式化字节数为可读字符串
  static formatBytes(bytes: number): string {
    if (bytes < 1024) return bytes + ' B';
    if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB';
    if (bytes < 1024 * 1024 * 1024) return (bytes / (1024 * 1024)).toFixed(1) + ' MB';
    return (bytes / (1024 * 1024 * 1024)).toFixed(2) + ' GB';
  }

  // 格式化速度为可读字符串
  static formatSpeed(bps: number): string {
    if (bps < 1024) return bps.toFixed(0) + ' B/s';
    if (bps < 1024 * 1024) return (bps / 1024).toFixed(1) + ' KB/s';
    return (bps / (1024 * 1024)).toFixed(2) + ' MB/s';
  }

  // 重置统计
  reset(): void {
    this.upBytes = 0;
    this.downBytes = 0;
    this.lastUpBytes = 0;
    this.lastDownBytes = 0;
    this.startTime = Date.now();
    this.lastTime = Date.now();
  }
}
