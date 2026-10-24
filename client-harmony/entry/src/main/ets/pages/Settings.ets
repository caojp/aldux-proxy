import { router } from '@kit.ArkUI';
import { palette, ColorPalette } from '../theme/AppTheme';
import { AppStore } from '../store/AppStore';
import { api } from '../api/Client';

@Entry
@Component
struct Settings {
  @StorageLink('isDark') isDark: boolean = true;

  // 外观
  @State themeMode: string = 'system'; // system / light / dark
  @State refreshInterval: number = 20; // 秒

  // 网络
  @State serverAddr: string = AppStore.managerAddr;
  @State autoConnect: boolean = false;
  @State rememberPassword: boolean = false;
  @State autoLogin: boolean = false;

  // 通知
  @State notifyConnect: boolean = true;
  @State notifyDisconnect: boolean = true;
  @State notifyTraffic: boolean = true;

  // 安全
  @State currentPassword: string = '';
  @State newPassword: string = '';
  @State confirmPassword: string = '';
  @State showPasswordDialog: boolean = false;

  // 服务器地址修改
  @State showServerDialog: boolean = false;
  @State serverInput: string = AppStore.managerAddr;

  build() {
    Stack() {
      Column() {
        // 标题栏
        Row() {
          Text('‹').fontSize(24).fontColor(palette(this.isDark).textSecondary).onClick(() => router.back())
          Text('设置').fontSize(22).fontWeight(700).fontColor(palette(this.isDark).textPrimary).margin({ left: 12 })
        }
        .width('100%').padding({ left: 20, top: 44, bottom: 16 })

      Scroll() {
        Column({ space: 8 }) {

          // ========== 外观设置 ==========
          Text('外观').fontSize(14).fontWeight(600).fontColor(palette(this.isDark).textSecondary).margin({ top: 16, left: 4 }).alignSelf(ItemAlign.Start)

          // 主题模式
          Column() {
            Row() {
              Text('主题模式').fontSize(14).fontColor(palette(this.isDark).textPrimary)
              Blank()
              Text(this.themeMode === 'system' ? '跟随系统' : this.themeMode === 'light' ? '亮色' : '深色')
                .fontSize(12).fontColor(palette(this.isDark).textSecondary)
            }.width('100%').padding({ top: 14, bottom: 4 })

            // 三选一按钮
            Row({ space: 8 }) {
              this.themeButton('跟随系统', 'system')
              this.themeButton('亮色', 'light')
              this.themeButton('深色', 'dark')
            }.width('100%').padding({ bottom: 14 })
          }
          .width('100%').padding({ left: 14, right: 14 }).backgroundColor(palette(this.isDark).cardBg).borderRadius(12)

          // 数据自动刷新
          Row() {
            Column() {
              Text('数据自动刷新').fontSize(14).fontColor(palette(this.isDark).textPrimary)
              Text('定时刷新流量、到期时间与节点状态').fontSize(11).fontColor(palette(this.isDark).textSecondary).margin({ top: 2 })
            }
            Blank()
            Text(this.refreshInterval === 0 ? '关闭' : `每 ${this.refreshInterval} 秒`)
              .fontSize(12).fontColor(palette(this.isDark).textSecondary)
          }.width('100%').padding(14).backgroundColor(palette(this.isDark).cardBg).borderRadius(12)
          .onClick(() => {
            const intervals = [0, 10, 20, 30, 60];
            const i = intervals.indexOf(this.refreshInterval);
            this.refreshInterval = intervals[(i + 1) % intervals.length];
          })

          // ========== 网络设置 ==========
          Text('网络').fontSize(14).fontWeight(600).fontColor(palette(this.isDark).textSecondary).margin({ top: 20 }).alignSelf(ItemAlign.Start)

          // 服务器地址
          Row() {
            Column() {
              Text('服务器地址').fontSize(14).fontColor(palette(this.isDark).textPrimary)
              Text(this.serverAddr).fontSize(11).fontColor(palette(this.isDark).textSecondary).margin({ top: 2 })
            }
            Blank()
            Text('›').fontSize(14).fontColor(palette(this.isDark).textSecondary)
          }.width('100%').padding(14).backgroundColor(palette(this.isDark).cardBg).borderRadius(12)
          .onClick(() => {
            this.serverInput = this.serverAddr;
            this.showServerDialog = true;
          })

          // 启动后自动连接
          Row() {
            Column() {
              Text('启动后自动连接').fontSize(14).fontColor(palette(this.isDark).textPrimary)
              Text('登录后自动连接到首选节点').fontSize(11).fontColor(palette(this.isDark).textSecondary).margin({ top: 2 })
            }
            Blank()
            Toggle({ type: ToggleType.Switch, isOn: this.autoConnect })
              .onChange((on) => { this.autoConnect = on; })
          }.width('100%').padding(14).backgroundColor(palette(this.isDark).cardBg).borderRadius(12)

          // 记住密码
          Row() {
            Column() {
              Text('记住密码').fontSize(14).fontColor(palette(this.isDark).textPrimary)
              Text('在本地安全存储密码').fontSize(11).fontColor(palette(this.isDark).textSecondary).margin({ top: 2 })
            }
            Blank()
            Toggle({ type: ToggleType.Switch, isOn: this.rememberPassword })
              .onChange((on) => { this.rememberPassword = on; })
          }.width('100%').padding(14).backgroundColor(palette(this.isDark).cardBg).borderRadius(12)

          // 自动登录
          Row() {
            Column() {
              Text('自动登录').fontSize(14).fontColor(palette(this.isDark).textPrimary)
              Text('打开 App 时自动登录').fontSize(11).fontColor(palette(this.isDark).textSecondary).margin({ top: 2 })
            }
            Blank()
            Toggle({ type: ToggleType.Switch, isOn: this.autoLogin })
              .onChange((on) => { this.autoLogin = on; })
          }.width('100%').padding(14).backgroundColor(palette(this.isDark).cardBg).borderRadius(12)

          // ========== 通知设置 ==========
          Text('通知').fontSize(14).fontWeight(600).fontColor(palette(this.isDark).textSecondary).margin({ top: 20 }).alignSelf(ItemAlign.Start)

          // 连接成功通知
          Row() {
            Text('连接成功通知').fontSize(14).fontColor(palette(this.isDark).textPrimary)
            Blank()
            Toggle({ type: ToggleType.Switch, isOn: this.notifyConnect })
              .onChange((on) => { this.notifyConnect = on; })
          }.width('100%').padding(14).backgroundColor(palette(this.isDark).cardBg).borderRadius(12)

          // 断开连接通知
          Row() {
            Text('断开连接通知').fontSize(14).fontColor(palette(this.isDark).textPrimary)
            Blank()
            Toggle({ type: ToggleType.Switch, isOn: this.notifyDisconnect })
              .onChange((on) => { this.notifyDisconnect = on; })
          }.width('100%').padding(14).backgroundColor(palette(this.isDark).cardBg).borderRadius(12)

          // 流量预警通知
          Row() {
            Column() {
              Text('流量预警通知').fontSize(14).fontColor(palette(this.isDark).textPrimary)
              Text('用量达到 80% / 90% 时提醒').fontSize(11).fontColor(palette(this.isDark).textSecondary).margin({ top: 2 })
            }
            Blank()
            Toggle({ type: ToggleType.Switch, isOn: this.notifyTraffic })
              .onChange((on) => { this.notifyTraffic = on; })
          }.width('100%').padding(14).backgroundColor(palette(this.isDark).cardBg).borderRadius(12)

          // ========== 安全设置 ==========
          Text('安全').fontSize(14).fontWeight(600).fontColor(palette(this.isDark).textSecondary).margin({ top: 20 }).alignSelf(ItemAlign.Start)

          // 修改密码
          Row() {
            Text('修改登录密码').fontSize(14).fontColor(palette(this.isDark).textPrimary)
            Blank()
            Text('›').fontSize(14).fontColor(palette(this.isDark).textSecondary)
          }.width('100%').padding(14).backgroundColor(palette(this.isDark).cardBg).borderRadius(12)
          .onClick(() => {
            this.showPasswordDialog = true;
          })

          // ========== 关于我们 ==========
          Text('关于').fontSize(14).fontWeight(600).fontColor(palette(this.isDark).textSecondary).margin({ top: 20 }).alignSelf(ItemAlign.Start)

          // 版本号
          Row() {
            Text('版本').fontSize(14).fontColor(palette(this.isDark).textPrimary)
            Blank()
            Text('1.0.0').fontSize(12).fontColor(palette(this.isDark).textSecondary)
          }.width('100%').padding(14).backgroundColor(palette(this.isDark).cardBg).borderRadius(12)

          // 检查更新
          Row() {
            Text('检查更新').fontSize(14).fontColor(palette(this.isDark).textPrimary)
            Blank()
            Text('›').fontSize(14).fontColor(palette(this.isDark).textSecondary)
          }.width('100%').padding(14).backgroundColor(palette(this.isDark).cardBg).borderRadius(12)
          .onClick(() => {
            AppStore.toast('已是最新版本');
          })

          // 退出登录
          Row() {
            Text('退出登录').fontSize(14).fontColor(palette(this.isDark).danger)
          }
          .width('100%').height(48).backgroundColor(palette(this.isDark).cardBg).borderRadius(12)
          .justifyContent(FlexAlign.Center)
          .margin({ top: 20, bottom: 40 })
          .onClick(async () => {
            await api.logout();
            AppStore.token = '';
            AppStore.savePref('token', '');
            AppStore.connState = 'disconnected';
            router.replaceUrl({ url: 'pages/Login' });
          })
        }.width('92%')
      }.layoutWeight(1)
    }
    .width('100%').height('100%').backgroundColor(palette(this.isDark).appBg).alignItems(HorizontalAlign.Center)

      // 修改密码弹窗
      if (this.showPasswordDialog) {
        Column() {
          Text('修改登录密码').fontSize(16).fontWeight(700).fontColor(palette(this.isDark).textPrimary).margin({ bottom: 20 })

          TextInput({ placeholder: '请输入当前密码' })
            .type(InputType.Password)
            .width('100%').height(48).backgroundColor(palette(this.isDark).appBg).borderRadius(10).placeholderColor(palette(this.isDark).textMuted)
            .margin({ bottom: 12 }).padding({ left: 12, right: 12 })
            .onChange((val) => { this.currentPassword = val; })

          TextInput({ placeholder: '请输入新密码（至少6位）' })
            .type(InputType.Password)
            .width('100%').height(48).backgroundColor(palette(this.isDark).appBg).borderRadius(10).placeholderColor(palette(this.isDark).textMuted)
            .margin({ bottom: 12 }).padding({ left: 12, right: 12 })
            .onChange((val) => { this.newPassword = val; })

          TextInput({ placeholder: '请再次输入新密码' })
            .type(InputType.Password)
            .width('100%').height(48).backgroundColor(palette(this.isDark).appBg).borderRadius(10).placeholderColor(palette(this.isDark).textMuted)
            .margin({ bottom: 20 }).padding({ left: 12, right: 12 })
            .onChange((val) => { this.confirmPassword = val; })

          Row({ space: 12 }) {
            Button('取消')
              .layoutWeight(1).height(44).backgroundColor(palette(this.isDark).cardBorder).fontColor(palette(this.isDark).textPrimary)
              .onClick(() => { this.showPasswordDialog = false; })

            Button('确认修改')
              .layoutWeight(1).height(44).backgroundColor(palette(this.isDark).accent).fontColor('#FFFFFF')
              .onClick(async () => {
                if (this.newPassword !== this.confirmPassword) {
                  AppStore.toast('两次输入的密码不一致');
                  return;
                }
                if (this.newPassword.length < 6) {
                  AppStore.toast('新密码至少6位');
                  return;
                }
                
                // 调用修改密码 API
                const result = await api.changePassword(this.currentPassword, this.newPassword);
                if (result.success) {
                  AppStore.toast('密码修改成功');
                  this.showPasswordDialog = false;
                } else {
                  AppStore.toast('修改失败: ' + (result.error || '未知错误'));
                }
              })
          }.width('100%')
        }
        .width('85%').padding(20).backgroundColor(palette(this.isDark).cardBg).borderRadius(16)
      }

      // 服务器地址修改弹窗
      if (this.showServerDialog) {
        Column() {
          Text('修改服务器地址').fontSize(16).fontWeight(700).fontColor(palette(this.isDark).textPrimary).margin({ bottom: 20 })

          TextInput({ placeholder: '请输入服务器地址', text: this.serverInput })
            .width('100%').height(48).backgroundColor(palette(this.isDark).appBg).borderRadius(10)
            .placeholderColor(palette(this.isDark).textMuted)
            .margin({ bottom: 20 }).padding({ left: 12, right: 12 })
            .onChange((val) => { this.serverInput = val; })

          Row({ space: 12 }) {
            Button('取消')
              .layoutWeight(1).height(44).backgroundColor(palette(this.isDark).cardBorder).fontColor(palette(this.isDark).textPrimary)
              .onClick(() => { this.showServerDialog = false; })

            Button('保存')
              .layoutWeight(1).height(44).backgroundColor(palette(this.isDark).accent).fontColor('#FFFFFF')
              .onClick(() => {
                if (this.serverInput.trim() === '') {
                  AppStore.toast('服务器地址不能为空');
                  return;
                }
                this.serverAddr = this.serverInput.trim();
                AppStore.managerAddr = this.serverAddr;
                AppStore.savePref('managerAddr', this.serverAddr);
                AppStore.toast('服务器地址已保存');
                this.showServerDialog = false;
              })
          }.width('100%')
        }
        .width('85%').padding(20).backgroundColor(palette(this.isDark).cardBg).borderRadius(16)
      }
    }
    .width('100%').height('100%')
  }

  // 主题按钮组件
  @Builder
  themeButton(label: string, value: string) {
    Column() {
      Text(label).fontSize(12).fontColor(
        this.themeMode === value ? palette(this.isDark).accent : palette(this.isDark).textPrimary
      )
    }
    .layoutWeight(1).height(40)
    .justifyContent(FlexAlign.Center)
    .backgroundColor(this.themeMode === value ? palette(this.isDark).accentSoft : palette(this.isDark).appBg)
    .borderRadius(8)
    .border({ width: 1, color: this.themeMode === value ? palette(this.isDark).accent : palette(this.isDark).cardBorder })
    .onClick(() => {
      this.themeMode = value;
      // 如果选择了亮色/深色，直接切换；如果选择跟随系统，用系统默认
      if (value === 'light') {
        this.isDark = false;
      } else if (value === 'dark') {
        this.isDark = true;
      }
    })
  }
}
