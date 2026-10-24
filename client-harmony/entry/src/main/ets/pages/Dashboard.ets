import { router } from '@kit.ArkUI';
import { vpnExtension } from '@kit.NetworkKit';
import { palette, ColorPalette } from '../theme/AppTheme';
import { AppStore, ConnState } from '../store/AppStore';
import { formatBytes, formatBps, formatDuration, daysLeft } from '../utils/Format';
import { buildTunnel, WssTunnel, Tunnel } from '../protocol/Tunnel';
import { Socks5Server } from '../proxy/Socks5Server';
import { AldusNapi } from '../napi/AldusNapi';
import { api } from '../api/Client';

const BUNDLE_NAME = 'cn.aldus.proxy';
const VPN_ABILITY = 'AldusVpnAbility';
const DEFAULT_NODE_HOST = 'www.aldus.cn';
const DEFAULT_NODE_PORT = 8443;

@Entry
@Component
struct Dashboard {
  @StorageLink('isDark') isDark: boolean = true;
  @State connState: ConnState = AppStore.connState;
  @State up: string = '0.0';
  @State down: string = '0.0';
  @State used: string = '0 B';
  @State remain: string = '0 B';
  @State duration: string = '00:00:00';
  @State days: number = -1;
  @State nodeName: string = 'Default Node';
  @State pingMs: number = 42;
  @State protocol: string = AppStore.protocol;
  private timerId: number = -1;
  private tunnel: Tunnel | null = null;
  private socks5: Socks5Server | null = null;

  aboutToAppear(): void {
    // 从服务器获取 profile 和 nodes 数据
    this.fetchProfile();
    this.fetchNodes();
    
    this.refresh();
    this.timerId = setInterval(() => this.refresh(), 1000) as number;
  }

  async fetchProfile(): Promise<void> {
    const result = await api.profile();
    if (result.success && result.data) {
      AppStore.profile = result.data;
      this.refresh();
    }
  }

  async fetchNodes(): Promise<void> {
    const result = await api.nodes();
    if (result.success && result.data) {
      AppStore.nodes = result.data.items;
      this.refresh();
    }
  }

  aboutToDisappear(): void {
    clearInterval(this.timerId);
  }

  refresh(): void {
    this.connState = AppStore.connState;
    this.up = formatBps(AppStore.uploadBps);
    this.down = formatBps(AppStore.downloadBps);
    const p = AppStore.profile;
    if (p) {
      this.used = formatBytes(p.trafficUsed);
      this.remain = formatBytes(Math.max(0, p.trafficTotal - p.trafficUsed));
      this.days = daysLeft(p.expiresAt);
    }
    if (AppStore.connState === 'connected') {
      this.duration = formatDuration(Math.floor(Date.now() / 1000) - AppStore.connectedSince);
    }
    const n = AppStore.nodes.find(n => n.selected);
    if (n) {
      this.nodeName = n.name;
      this.pingMs = n.pingMs;
    }
  }

  async toggleConnect(): Promise<void> {
    if (AppStore.connState === 'connected' || AppStore.connState === 'connecting' || AppStore.connState === 'reconnecting') {
      // 断开：先停系统级 VPN，再停本地代理，最后断隧道
      this.stopVpnExtension();
      if (this.socks5) {
        this.socks5.stop();
        this.socks5 = null;
      }
      if (this.tunnel) {
        this.tunnel.disconnect();
        this.tunnel = null;
      }
      AppStore.connState = 'disconnected';
      AppStore.addLog('INFO', 'manual', '[手动] 用户点击断开');
    } else {
      AppStore.connState = 'connecting';

      // 使用节点列表中选中的节点（不再硬编码 default 服务器）
      const node = AppStore.nodes.find(n => n.selected);
      const host = (node && node.address) ? node.address : DEFAULT_NODE_HOST;
      const port = (node && node.port > 0) ? node.port : DEFAULT_NODE_PORT;
      AppStore.addLog('INFO', 'manual',
        `[手动] 连接节点 ${node ? node.name : '默认'} (${host}:${port})`);

      // 持久化连接参数：VPN 扩展运行在独立进程，需要从 Preferences 读取。
      // 必须等写入落盘后再拉起扩展，否则扩展可能读到旧值。
      await AppStore.savePref('token', AppStore.token);
      await AppStore.savePref('nodeHost', host);
      await AppStore.savePref('nodePort', port);
      await AppStore.savePref('protocol', AppStore.protocol);

      const tunnel = buildTunnel(AppStore.protocol);
      this.tunnel = tunnel;

      tunnel.connect(host, port, AppStore.token, {
        onState: (s) => { 
          AppStore.connState = s; 
          if (s === 'connected') {
            AppStore.connectedSince = Math.floor(Date.now() / 1000);
            AppStore.addLog('INFO', 'connect', '[连接] 已连接');

            // 隧道就绪后启动本地混合代理（SOCKS5 + HTTP，多连接 smux），供内置浏览器使用
            if (!this.socks5) {
              const socks5 = new Socks5Server();
              this.socks5 = socks5;
              socks5.start(1080, tunnel, {
                onLog: (lv, msg) => AppStore.addLog(lv, 'connect', msg)
              }).then(() => {
                AppStore.addLog('INFO', 'connect', '[代理] 本地代理已启动: 127.0.0.1:1080 (SOCKS5+HTTP)');
              }).catch((e: Error) => {
                AppStore.addLog('ERROR', 'connect', '[代理] 启动失败: ' + e.message);
                this.socks5 = null;
              });
            }

            // 拉起系统级 VPN：其他应用与系统浏览器通过 TUN 走隧道
            this.startVpnExtension();
          }
        },
        onTraffic: (u: number, d: number) => { 
          AppStore.uploadBps = u; 
          AppStore.downloadBps = d; 
        },
        onLog: (lv: 'DEBUG' | 'INFO' | 'WARN' | 'ERROR', m: string) => AppStore.addLog(lv, 'connect', m)
      }).then(() => {});
    }
    this.refresh();
  }

  private startVpnExtension(): void {
    vpnExtension.startVpnExtensionAbility({
      bundleName: BUNDLE_NAME,
      abilityName: VPN_ABILITY
    }).then(() => {
      AppStore.addLog('INFO', 'system', '[VPN] 系统级 VPN 已启动');
    }).catch((err: Error) => {
      AppStore.addLog('ERROR', 'system', '[VPN] 启动失败: ' + err.message);
    });
  }

  private stopVpnExtension(): void {
    vpnExtension.stopVpnExtensionAbility({
      bundleName: BUNDLE_NAME,
      abilityName: VPN_ABILITY
    }).catch((err: Error) => {
      AppStore.addLog('WARN', 'system', '[VPN] 停止失败: ' + err.message);
    });
  }

  switchTab(url: string): void {
    router.pushUrl({ url });
  }

  stateLabel(): string {
    switch (this.connState) {
      case 'connected': return '已连接';
      case 'connecting': return '连接中';
      case 'reconnecting': return '重连中';
      case 'network_error': return '网络异常';
      case 'failed': return '连接失败';
      default: return '未连接';
    }
  }

  stateColor(): string {
    switch (this.connState) {
      case 'connected': return palette(this.isDark).success;
      case 'connecting': case 'reconnecting': return palette(this.isDark).info;
      case 'network_error': case 'failed': return palette(this.isDark).danger;
      default: return palette(this.isDark).textMuted;
    }
  }

  build() {
    Column() {
      // 节点选择条
      Row() {
        Column() {
          Text('节点').fontSize(10).fontColor(palette(this.isDark).textSecondary)
          Text(this.nodeName).fontSize(14).fontWeight(600).fontColor(palette(this.isDark).textPrimary).margin({ top: 2 })
        }.alignItems(HorizontalAlign.Start)
        Row({ space: 8 }) {
          Text(this.pingMs > 0 ? (this.pingMs + 'ms') : '—').fontSize(12).fontColor(palette(this.isDark).success)
          Text('测速').fontSize(11).fontColor(palette(this.isDark).textSecondary)
            .backgroundColor(palette(this.isDark).cardBorder).padding({ left: 8, right: 8, top: 4, bottom: 4 }).borderRadius(6)
            .onClick(() => { AppStore.toast('测速中...'); })
          Text('›').fontSize(14).fontColor(palette(this.isDark).textSecondary)
        }
      }
      .width('92%').padding(12).backgroundColor(palette(this.isDark).cardBg).borderRadius(14)
      .justifyContent(FlexAlign.SpaceBetween)
      .onClick(() => this.switchTab('pages/Nodes'))

      // 大开关
      Column() {
        Column() {
          Text(this.stateLabel()).fontSize(13).fontWeight(600).fontColor('#FFFFFF')
          Text('点按' + (this.connState === 'connected' ? '断开' : '连接')).fontSize(10).fontColor('#FFFFFF').opacity(0.85).margin({ top: 2 })
        }
        .width(118).height(118).borderRadius(50)
        .backgroundColor(this.stateColor())
        .justifyContent(FlexAlign.Center)
        .shadow({ radius: 30, color: this.stateColor() + '66', offsetY: 0 })
        .onClick(() => this.toggleConnect())
      }
      .width('100%').padding({ top: 20, bottom: 6 })

      // 速率
      Row() {
        Column() {
          Text('↓ 下载').fontSize(10).fontColor(palette(this.isDark).textSecondary)
          Text(this.down).fontSize(19).fontWeight(700).fontColor(palette(this.isDark).textPrimary).margin({ top: 2 })
        }.alignItems(HorizontalAlign.Center).layoutWeight(1)
        Column().width(1).height(24).backgroundColor(palette(this.isDark).cardBorder)
        Column() {
          Text('↑ 上传').fontSize(10).fontColor(palette(this.isDark).textSecondary)
          Text(this.up).fontSize(19).fontWeight(700).fontColor(palette(this.isDark).textPrimary).margin({ top: 2 })
        }.alignItems(HorizontalAlign.Center).layoutWeight(1)
      }
      .width('92%').padding({ top: 10 })

      // 2x2 数据卡
      Row({ space: 8 }) {
        this.statCard('已用流量', this.used, palette(this.isDark).textPrimary)
        this.statCard('剩余流量', this.remain, palette(this.isDark).success)
      }.width('92%').margin({ top: 10 })
      Row({ space: 8 }) {
        this.statCard('已连接时长', this.duration, palette(this.isDark).textPrimary)
        this.statCard('账号到期', this.days >= 0 ? ('剩 ' + this.days + ' 天') : '—',
          this.days >= 0 && this.days <= 30 ? palette(this.isDark).warn : palette(this.isDark).textPrimary)
      }.width('92%').margin({ top: 8 })

      // 代理协议入口
      Row() {
        Column() {
          Text('代理协议').fontSize(10).fontColor(palette(this.isDark).textSecondary)
          Text(this.protocol === 'kcp' ? 'KCP（QUIC 伪装）' : this.protocol === 'tls-mix' ? 'TLS-Mix（HTTPS 伪装）' : 'WebSocket + TLS（默认）')
            .fontSize(13).fontColor(palette(this.isDark).textPrimary).margin({ top: 2 })
        }.alignItems(HorizontalAlign.Start)
        Text('›').fontSize(14).fontColor(palette(this.isDark).textSecondary)
      }
      .width('92%').padding(12).backgroundColor(palette(this.isDark).cardBg).borderRadius(12).margin({ top: 10 })
      .onClick(() => {
        const order = ['wss', 'kcp', 'tls-mix'];
        const i = (order.indexOf(this.protocol) + 1) % order.length;
        this.protocol = order[i];
        AppStore.protocol = order[i];
        AppStore.toast('已切换协议: ' + order[i]);
      })

      // 内置浏览器入口（连接后免配置直接上网）
      Row() {
        Column() {
          Text('内置浏览器').fontSize(10).fontColor(palette(this.isDark).textSecondary)
          Text(this.connState === 'connected' ? '已连接 · 打开即走代理' : '连接后免配置上网')
            .fontSize(13).fontColor(palette(this.isDark).textPrimary).margin({ top: 2 })
        }.alignItems(HorizontalAlign.Start)
        Text('›').fontSize(14).fontColor(palette(this.isDark).textSecondary)
      }
      .width('92%').padding(12).backgroundColor(palette(this.isDark).cardBg).borderRadius(12).margin({ top: 8 })
      .onClick(() => this.switchTab('pages/Browser'))

      Blank()

      // 底部 tab
      Row() {
        this.tabItem('⌂', '主页', true, () => {})
        this.tabItem('⛁', '节点', false, () => this.switchTab('pages/Nodes'))
        this.tabItem('≡', '日志', false, () => this.switchTab('pages/Logs'))
        this.tabItem('⚙', '设置', false, () => this.switchTab('pages/Settings'))
      }
      .width('100%').padding({ top: 12, bottom: 20 })
      .border({ width: { top: 1 }, color: palette(this.isDark).cardBorder })
    }
    .width('100%').height('100%')
    .backgroundColor(palette(this.isDark).appBg)
    .alignItems(HorizontalAlign.Center)
  }

  @Builder
  statCard(label: string, value: string, color: string) {
    Column() {
      Text(label).fontSize(10).fontColor(palette(this.isDark).textSecondary)
      Text(value).fontSize(15).fontWeight(700).fontColor(color).margin({ top: 3 })
    }
    .layoutWeight(1).alignItems(HorizontalAlign.Start)
    .padding(10).backgroundColor(palette(this.isDark).cardBg).borderRadius(12)
  }

  @Builder
  tabItem(icon: string, label: string, active: boolean, onClick: () => void) {
    Column() {
      Text(icon).fontSize(15).fontColor(active ? palette(this.isDark).info : palette(this.isDark).textSecondary)
      Text(label).fontSize(10).margin({ top: 2 })
        .fontColor(active ? palette(this.isDark).info : palette(this.isDark).textSecondary)
    }.layoutWeight(1).alignItems(HorizontalAlign.Center)
    .onClick(onClick)
  }
}
