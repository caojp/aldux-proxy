import { router } from '@kit.ArkUI';
import { AppStore, ConnState } from '../store/AppStore';
import { formatBytes, formatBps, formatDuration, daysLeft } from '../utils/Format';
import { buildTunnel } from '../protocol/Tunnel';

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

  aboutToAppear(): void {
    this.refresh();
    this.timerId = setInterval(() => this.refresh(), 1000) as number;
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

  toggleConnect(): void {
    const tunnel = buildTunnel(AppStore.protocol);
    if (AppStore.connState === 'connected' || AppStore.connState === 'connecting' || AppStore.connState === 'reconnecting') {
      tunnel.disconnect();
      AppStore.connState = 'disconnected';
      AppStore.addLog('INFO', 'manual', '[手动] 用户点击断开');
    } else {
      AppStore.connState = 'connecting';
      AppStore.addLog('INFO', 'manual', '[手动] 用户点击连接');
      tunnel.connect('www.aldus.cn', 8443, AppStore.token, {
        onState: (s) => { AppStore.connState = s; if (s === 'connected') AppStore.connectedSince = Math.floor(Date.now() / 1000); },
        onTraffic: (u, d) => { AppStore.uploadBps = u; AppStore.downloadBps = d; },
        onLog: (lv, m) => AppStore.addLog(lv, 'connect', m)
      }).then(() => {});
    }
    this.refresh();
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
      case 'connected': return '#34D399';
      case 'connecting': case 'reconnecting': return '#22D3EE';
      case 'network_error': case 'failed': return '#F87171';
      default: return '#3A4150';
    }
  }

  build() {
    Column() {
      // 节点选择条
      Row() {
        Column() {
          Text('节点').fontSize(10).fontColor(AppStore.colors().textSecondary)
          Text(this.nodeName).fontSize(14).fontWeight(600).fontColor(AppStore.colors().textPrimary).margin({ top: 2 })
        }.alignItems(HorizontalAlign.Start)
        Row({ space: 8 }) {
          Text(this.pingMs > 0 ? (this.pingMs + 'ms') : '—').fontSize(12).fontColor('#4ADE80')
          Text('测速').fontSize(11).fontColor(AppStore.colors().textSecondary)
            .backgroundColor(AppStore.colors().cardBorder).padding({ left: 8, right: 8, top: 4, bottom: 4 }).borderRadius(6)
            .onClick(() => { AppStore.toast('测速中...'); })
          Text('›').fontSize(14).fontColor(AppStore.colors().textSecondary)
        }
      }
      .width('92%').padding(12).backgroundColor(AppStore.colors().cardBg).borderRadius(14)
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
          Text('↓ 下载').fontSize(10).fontColor(AppStore.colors().textSecondary)
          Text(this.down).fontSize(19).fontWeight(700).fontColor(AppStore.colors().textPrimary).margin({ top: 2 })
        }.alignItems(HorizontalAlign.Center).layoutWeight(1)
        Column().width(1).height(24).backgroundColor(AppStore.colors().cardBorder)
        Column() {
          Text('↑ 上传').fontSize(10).fontColor(AppStore.colors().textSecondary)
          Text(this.up).fontSize(19).fontWeight(700).fontColor(AppStore.colors().textPrimary).margin({ top: 2 })
        }.alignItems(HorizontalAlign.Center).layoutWeight(1)
      }
      .width('92%').padding({ top: 10 })

      // 2x2 数据卡
      Row({ space: 8 }) {
        this.statCard('已用流量', this.used, AppStore.colors().textPrimary)
        this.statCard('剩余流量', this.remain, '#4ADE80')
      }.width('92%').margin({ top: 10 })
      Row({ space: 8 }) {
        this.statCard('已连接时长', this.duration, AppStore.colors().textPrimary)
        this.statCard('账号到期', this.days >= 0 ? ('剩 ' + this.days + ' 天') : '—',
          this.days >= 0 && this.days <= 30 ? '#FBBF24' : AppStore.colors().textPrimary)
      }.width('92%').margin({ top: 8 })

      // 代理协议入口
      Row() {
        Column() {
          Text('代理协议').fontSize(10).fontColor(AppStore.colors().textSecondary)
          Text(this.protocol === 'kcp' ? 'KCP（QUIC 伪装）' : this.protocol === 'tls-mix' ? 'TLS-Mix（HTTPS 伪装）' : 'WebSocket + TLS（默认）')
            .fontSize(13).fontColor(AppStore.colors().textPrimary).margin({ top: 2 })
        }.alignItems(HorizontalAlign.Start)
        Text('›').fontSize(14).fontColor(AppStore.colors().textSecondary)
      }
      .width('92%').padding(12).backgroundColor(AppStore.colors().cardBg).borderRadius(12).margin({ top: 10 })
      .onClick(() => {
        const order = ['wss', 'kcp', 'tls-mix'];
        const i = (order.indexOf(this.protocol) + 1) % order.length;
        this.protocol = order[i];
        AppStore.protocol = order[i];
        AppStore.toast('已切换协议: ' + order[i]);
      })

      Blank()

      // 底部 tab
      Row() {
        this.tabItem('⌂', '主页', true, () => {})
        this.tabItem('⛁', '节点', false, () => this.switchTab('pages/Nodes'))
        this.tabItem('≡', '日志', false, () => this.switchTab('pages/Logs'))
        this.tabItem('⚙', '设置', false, () => this.switchTab('pages/Settings'))
      }
      .width('100%').padding({ top: 12, bottom: 20 })
      .border({ width: { top: 1 }, color: AppStore.colors().cardBorder })
    }
    .width('100%').height('100%')
    .backgroundColor(AppStore.colors().appBg)
    .alignItems(HorizontalAlign.Center)
  }

  @Builder
  statCard(label: string, value: string, color: string) {
    Column() {
      Text(label).fontSize(10).fontColor(AppStore.colors().textSecondary)
      Text(value).fontSize(15).fontWeight(700).fontColor(color).margin({ top: 3 })
    }
    .layoutWeight(1).alignItems(HorizontalAlign.Start)
    .padding(10).backgroundColor(AppStore.colors().cardBg).borderRadius(12)
  }

  @Builder
  tabItem(icon: string, label: string, active: boolean, onClick: () => void) {
    Column() {
      Text(icon).fontSize(15).fontColor(active ? '#22D3EE' : AppStore.colors().textSecondary)
      Text(label).fontSize(10).margin({ top: 2 })
        .fontColor(active ? '#22D3EE' : AppStore.colors().textSecondary)
    }.layoutWeight(1).alignItems(HorizontalAlign.Center)
    .onClick(onClick)
  }
}
