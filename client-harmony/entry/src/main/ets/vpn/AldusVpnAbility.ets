import VpnExtensionAbility from '@ohos.app.ability.VpnExtensionAbility';
import { vpnExtension } from '@kit.NetworkKit';
import Want from '@ohos.app.ability.Want';
import preferences from '@ohos.data.preferences';
import { AppStore, ConnState } from '../store/AppStore';
import { Tunnel, buildTunnel } from '../protocol/Tunnel';
import { Socks5Server } from '../proxy/Socks5Server';
import { AldusNapi } from '../napi/AldusNapi';

// VPN 扩展运行在独立进程，无法访问 UI 进程的 AppStore 内存状态，
// 因此 token / 节点地址由 UI 进程写入 Preferences，这里再读出来。
const PREF_NAME = 'aldus_proxy';
const BUNDLE_NAME = 'cn.aldus.proxy';

// 扩展进程内的本地混合代理端口（SOCKS5 + HTTP CONNECT），
// tun2socks 把所有 TUN 流量都转给它。
const PROXY_PORT = 11080;

// TUN 内部地址规划（与 rust/aldux-napi/src/tun2socks.rs 保持一致）
const TUN_VPN_IP = '10.0.0.2';   // 客户端虚拟网卡地址
const TUN_GATEWAY_IP = '10.0.0.1'; // 网关 = 虚拟 DNS 地址
const MTU = 1500;

interface VpnStartConfig {
  host: string;
  port: number;
  token: string;
  protocol: string;
}

export default class AldusVpnAbility extends VpnExtensionAbility {
  private vpnConnection: vpnExtension.VpnConnection | null = null;
  private vpnProcessor: Object | null = null;
  private tunnel: Tunnel | null = null;
  private socks5: Socks5Server | null = null;
  private starting: boolean = false;

  onCreate(want: Want): void {
    console.info('[AldusVpnAbility] onCreate');
    this.log('INFO', '[VPN] VpnExtensionAbility 已创建');
    this.bootstrap();
  }

  private log(level: 'DEBUG' | 'INFO' | 'WARN' | 'ERROR', msg: string): void {
    AppStore.addLog(level, 'system', msg);
  }

  private async bootstrap(): Promise<void> {
    let cfg: VpnStartConfig;
    try {
      const pref = await preferences.getPreferences(this.context, PREF_NAME);
      cfg = {
        host: await pref.get('nodeHost', 'www.aldus.cn') as string,
        port: await pref.get('nodePort', 8443) as number,
        token: await pref.get('token', '') as string,
        protocol: await pref.get('protocol', 'wss') as string
      };
    } catch (e) {
      this.log('ERROR', '[VPN] 读取配置失败: ' + (e as Error).message);
      return;
    }

    if (!cfg.token) {
      this.log('ERROR', '[VPN] 缺少登录 token，无法建立隧道');
      return;
    }
    this.log('INFO', `[VPN] 目标节点 ${cfg.host}:${cfg.port}，协议 ${cfg.protocol}`);

    // 扩展进程独立于 UI 进程，必须自建一条 WSS 连接
    const tunnel = buildTunnel(cfg.protocol);
    this.tunnel = tunnel;

    tunnel.connect(cfg.host, cfg.port, cfg.token, {
      onState: (s: ConnState, detail?: string) => {
        if (s === 'connected') {
          this.log('INFO', '[VPN] 隧道已连接');
          this.startProxyAndVpn(tunnel);
        } else if (s === 'failed') {
          this.log('ERROR', '[VPN] 隧道连接失败' + (detail ? (': ' + detail) : ''));
        }
      },
      onTraffic: (up: number, down: number) => {
        AppStore.uploadBps = up;
        AppStore.downloadBps = down;
      },
      onLog: (lv: 'DEBUG' | 'INFO' | 'WARN' | 'ERROR', m: string) => this.log(lv, m)
    });
  }

  // 隧道就绪后：先起本地代理，再启用 VPN，避免 TUN 起来时上游还没准备好
  private async startProxyAndVpn(tunnel: Tunnel): Promise<void> {
    if (this.starting) {
      return;
    }
    this.starting = true;

    try {
      if (!this.socks5) {
        const socks5 = new Socks5Server();
        this.socks5 = socks5;
        await socks5.start(PROXY_PORT, tunnel, {
          onLog: (lv: 'DEBUG' | 'INFO' | 'WARN' | 'ERROR', m: string) => this.log(lv, m)
        });
      }
    } catch (e) {
      this.log('ERROR', '[VPN] 本地代理启动失败: ' + (e as Error).message);
      this.starting = false;
      return;
    }

    try {
      this.vpnConnection = vpnExtension.createVpnConnection(this.context);

      const config: vpnExtension.VpnConfig = {
        addresses: [
          {
            address: { address: TUN_VPN_IP, family: 1 },
            prefixLength: 24
          }
        ],
        routes: [
          {
            interface: 'tun0',
            destination: {
              address: { address: '0.0.0.0', family: 1 },
              prefixLength: 0
            },
            gateway: { address: TUN_GATEWAY_IP, family: 1 },
            hasGateway: true,
            isDefaultRoute: true
          }
        ],
        // DNS 指向 TUN 内的虚拟地址，由 tun2socks 里的 smoltcp UDP:53 接管
        dnsAddresses: [TUN_GATEWAY_IP],
        mtu: MTU,
        isIPv4Accepted: true,
        isIPv6Accepted: false,
        isInternal: false,
        isBlocking: false,
        // 本应用自身（隧道 WSS、本地代理、内置浏览器）不走 VPN，避免流量回环
        blockedApplications: [BUNDLE_NAME]
      };

      const fd = await this.vpnConnection.create(config);
      this.log('INFO', `[VPN] 虚拟网卡已创建，fd=${fd}`);

      this.vpnProcessor = AldusNapi.vpnCreate(fd, PROXY_PORT);
      if (!this.vpnProcessor) {
        this.log('ERROR', `[VPN] 创建流量处理器失败（fd=${fd}, port=${PROXY_PORT}）`);
        return;
      }

      AldusNapi.vpnStart(this.vpnProcessor);
      this.log('INFO', `[VPN] 流量处理已启动（tun2socks → 127.0.0.1:${PROXY_PORT}）`);
    } catch (e) {
      this.log('ERROR', '[VPN] 启用失败: ' + (e as Error).message);
    } finally {
      this.starting = false;
    }
  }

  onDestroy(): void {
    console.info('[AldusVpnAbility] onDestroy');
    this.log('INFO', '[VPN] VpnExtensionAbility 已销毁');

    // 1. 先停 tun2socks 线程（会阻塞直到线程退出）
    if (this.vpnProcessor) {
      try {
        AldusNapi.vpnDestroy(this.vpnProcessor);
      } catch (e) {
        this.log('WARN', '[VPN] 停止流量处理异常: ' + (e as Error).message);
      }
      this.vpnProcessor = null;
    }

    // 2. 销毁虚拟网卡
    if (this.vpnConnection) {
      this.vpnConnection.destroy().catch((err: Error) => {
        this.log('ERROR', '[VPN] 销毁虚拟网卡失败: ' + err.message);
      });
      this.vpnConnection = null;
    }

    // 3. 停本地代理
    if (this.socks5) {
      this.socks5.stop().catch((err: Error) => {
        this.log('WARN', '[VPN] 停止本地代理失败: ' + err.message);
      });
      this.socks5 = null;
    }

    // 4. 断隧道
    if (this.tunnel) {
      this.tunnel.disconnect();
      this.tunnel = null;
    }
  }
}
