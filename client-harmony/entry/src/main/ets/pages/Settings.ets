import { router } from '@kit.ArkUI';
import { AppStore } from '../store/AppStore';
import { api } from '../api/Client';

@Entry
@Component
struct Settings {
  @StorageLink('isDark') isDark: boolean = true;
  @State autoReconnect: boolean = true;
  @State keepAlive: boolean = true;
  @State serverAddr: string = AppStore.managerAddr;
  @State logLevel: string = AppStore.logLevelFilter;

  build() {
    Column() {
      Row() {
        Text('‹').fontSize(20).fontColor(AppStore.colors().textSecondary).onClick(() => router.back())
        Text('设置').fontSize(18).fontWeight(700).fontColor(AppStore.colors().textPrimary).margin({ left: 12 })
      }
      .width('100%').padding({ left: 20, top: 44, bottom: 12 })

      Scroll() {
        Column({ space: 10 }) {
          // 外观
          Text('外观').fontSize(12).fontColor(AppStore.colors().textSecondary).margin({ top: 10 }).alignSelf(ItemAlign.Start)
          
          // 主题
          Row() {
            Text('深色模式').fontSize(14).fontColor(AppStore.colors().textPrimary)
            Blank()
            Toggle({ type: ToggleType.Switch, isOn: this.isDark })
              .onChange((on) => { 
                this.isDark = on; 
                AppStore.setIsDark(on);
              })
          }.width('100%').padding(14).backgroundColor(AppStore.colors().cardBg).borderRadius(12)

          // 连接
          Text('连接').fontSize(12).fontColor(AppStore.colors().textSecondary).margin({ top: 20 }).alignSelf(ItemAlign.Start)

          // 后台运行（手机化：替代 desktop 的最小化到托盘）
          Row() {
            Text('后台运行 + 通知栏常驻').fontSize(14).fontColor(AppStore.colors().textPrimary)
            Blank()
            Toggle({ type: ToggleType.Switch, isOn: this.keepAlive })
              .onChange((on) => { this.keepAlive = on; })
          }.width('100%').padding(14).backgroundColor(AppStore.colors().cardBg).borderRadius(12)

          // 自动重连
          Row() {
            Text('自动重连（30秒超时弹窗）').fontSize(14).fontColor(AppStore.colors().textPrimary)
            Blank()
            Toggle({ type: ToggleType.Switch, isOn: this.autoReconnect })
              .onChange((on) => { this.autoReconnect = on; })
          }.width('100%').padding(14).backgroundColor(AppStore.colors().cardBg).borderRadius(12)

          // 服务器地址
          Row() {
            Column() {
              Text('服务器地址').fontSize(14).fontColor(AppStore.colors().textPrimary)
              Text(this.serverAddr).fontSize(11).fontColor(AppStore.colors().textSecondary).margin({ top: 2 })
            }
            Blank()
            Text('›').fontSize(14).fontColor(AppStore.colors().textSecondary)
          }.width('100%').padding(14).backgroundColor(AppStore.colors().cardBg).borderRadius(12)

          // 代理协议
          Row() {
            Column() {
              Text('代理协议').fontSize(14).fontColor(AppStore.colors().textPrimary)
              Text(AppStore.protocol === 'kcp' ? 'KCP（QUIC 伪装）' : AppStore.protocol === 'tls-mix' ? 'TLS-Mix（HTTPS 伪装）' : 'WebSocket + TLS（默认）')
                .fontSize(11).fontColor(AppStore.colors().textSecondary).margin({ top: 2 })
            }
            Blank()
            Text('›').fontSize(14).fontColor(AppStore.colors().textSecondary)
          }.width('100%').padding(14).backgroundColor(AppStore.colors().cardBg).borderRadius(12)
          .onClick(() => {
            const order = ['wss', 'kcp', 'tls-mix'];
            const i = (order.indexOf(AppStore.protocol) + 1) % order.length;
            AppStore.protocol = order[i];
            AppStore.toast('已切换协议: ' + order[i]);
          })

          // 日志
          Text('日志').fontSize(12).fontColor(AppStore.colors().textSecondary).margin({ top: 20 }).alignSelf(ItemAlign.Start)

          // 日志级别
          Row() {
            Column() {
              Text('日志级别').fontSize(14).fontColor(AppStore.colors().textPrimary)
              Text(this.logLevel).fontSize(11).fontColor(AppStore.colors().textSecondary).margin({ top: 2 })
            }
            Blank()
            Text('›').fontSize(14).fontColor(AppStore.colors().textSecondary)
          }.width('100%').padding(14).backgroundColor(AppStore.colors().cardBg).borderRadius(12)
          .onClick(() => {
            const levels = ['ALL', 'DEBUG', 'INFO', 'WARN', 'ERROR'];
            const i = (levels.indexOf(this.logLevel) + 1) % levels.length;
            this.logLevel = levels[i];
            AppStore.logLevelFilter = levels[i];
          })

          // 关于
          Text('关于').fontSize(12).fontColor(AppStore.colors().textSecondary).margin({ top: 20 }).alignSelf(ItemAlign.Start)

          // 版本信息
          Row() {
            Text('版本').fontSize(14).fontColor(AppStore.colors().textPrimary)
            Blank()
            Text('1.0.0').fontSize(12).fontColor(AppStore.colors().textSecondary)
          }.width('100%').padding(14).backgroundColor(AppStore.colors().cardBg).borderRadius(12)

          // 退出登录
          Row() {
            Text('退出登录').fontSize(14).fontColor(AppStore.colors().danger)
          }
          .width('100%').height(48).backgroundColor(AppStore.colors().cardBg).borderRadius(12)
          .justifyContent(FlexAlign.Center)
          .margin({ top: 20 })
          .onClick(async () => {
            await api.logout();
            AppStore.token = '';
            AppStore.connState = 'disconnected';
            router.replaceUrl({ url: 'pages/Login' });
          })
        }.width('92%')
      }.layoutWeight(1)
    }
    .width('100%').height('100%').backgroundColor(AppStore.colors().appBg).alignItems(HorizontalAlign.Center)
  }
}
