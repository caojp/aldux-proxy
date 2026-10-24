// 导入 NAPI 模块
import napi from 'libaldux_napi.so';

// 测试 NAPI 函数
export class AldusNapi {
  static getVersion(): number {
    return napi.getVersion();
  }

  static add(a: number, b: number): number {
    return napi.add(a, b);
  }

  static getPaddingLen(): number {
    return napi.getPaddingLen();
  }

  static muxCreate(): Object {
    return napi.muxCreate();
  }

  static muxOpenStream(session: Object): number {
    return napi.muxOpenStream(session);
  }

  static muxDestroy(session: Object): void {
    napi.muxDestroy(session);
  }

  // ==================== VPN 流量处理 ====================

  static vpnCreate(fd: number, socksPort: number): Object {
    return napi.vpnCreate(fd, socksPort);
  }

  static vpnStart(processor: Object): void {
    napi.vpnStart(processor);
  }

  static vpnStop(processor: Object): void {
    napi.vpnStop(processor);
  }

  static vpnDestroy(processor: Object): void {
    napi.vpnDestroy(processor);
  }
}
