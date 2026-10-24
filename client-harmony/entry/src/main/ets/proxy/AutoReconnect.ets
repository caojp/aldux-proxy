import { AppStore } from '../store/AppStore';

export interface AutoReconnectConfig {
  enabled: boolean;        // 是否启用自动重连
  maxRetries: number;       // 最大重试次数
  initialDelayMs: number;   // 初始重试延迟（毫秒）
  maxDelayMs: number;       // 最大重试延迟（毫秒）
  backoffMultiplier: number; // 退避倍数
}

export class AutoReconnect {
  private config: AutoReconnectConfig;
  private retryCount: number = 0;
  private currentDelay: number = 0;
  private timerId: number | null = null;
  private reconnectCallback: (() => Promise<void>) | null = null;
  private onStatusChange: ((retrying: boolean, attempt: number) => void) | null = null;

  constructor(config?: Partial<AutoReconnectConfig>) {
    this.config = {
      enabled: true,
      maxRetries: 10,
      initialDelayMs: 1000,
      maxDelayMs: 30000,
      backoffMultiplier: 2,
      ...config
    };
  }

  // 设置回调
  setCallbacks(
    reconnect: () => Promise<void>,
    onStatusChange?: (retrying: boolean, attempt: number) => void
  ): void {
    this.reconnectCallback = reconnect;
    this.onStatusChange = onStatusChange;
  }

  // 触发重连（连接断开时调用）
  trigger(): void {
    if (!this.config.enabled) {
      AppStore.addLog('WARN', 'system', '[重连] 自动重连已禁用');
      return;
    }

    if (this.retryCount >= this.config.maxRetries) {
      AppStore.addLog('ERROR', 'system', `[重连] 已达到最大重试次数 (${this.config.maxRetries})`);
      this.reset();
      return;
    }

    this.retryCount++;
    this.currentDelay = this.calculateDelay();

    AppStore.addLog('INFO', 'system', `[重连] 第 ${this.retryCount} 次重试，延迟 ${this.currentDelay}ms`);
    
    if (this.onStatusChange) {
      this.onStatusChange(true, this.retryCount);
    }

    // 延迟后重连
    this.timerId = setTimeout(async () => {
      if (this.reconnectCallback) {
        try {
          await this.reconnectCallback();
          // 重连成功，重置
          this.reset();
          if (this.onStatusChange) {
            this.onStatusChange(false, 0);
          }
        } catch (e) {
          // 重连失败，继续重试
          this.trigger();
        }
      }
    }, this.currentDelay);
  }

  // 重置重试计数（连接成功时调用）
  reset(): void {
    this.retryCount = 0;
    this.currentDelay = this.config.initialDelayMs;
    if (this.timerId) {
      clearTimeout(this.timerId);
      this.timerId = null;
    }
  }

  // 取消重连（用户手动停止时调用）
  cancel(): void {
    this.reset();
    if (this.onStatusChange) {
      this.onStatusChange(false, 0);
    }
  }

  // 计算延迟（指数退避）
  private calculateDelay(): number {
    const delay = this.config.initialDelayMs * Math.pow(this.config.backoffMultiplier, this.retryCount - 1);
    return Math.min(delay, this.config.maxDelayMs);
  }

  // 获取当前状态
  getStatus(): { retrying: boolean, attempt: number } {
    return {
      retrying: this.timerId !== null,
      attempt: this.retryCount
    };
  }
}
