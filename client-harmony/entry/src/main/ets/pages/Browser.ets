import { webview } from '@kit.ArkWeb';
import { router } from '@kit.ArkUI';
import { AppStore } from '../store/AppStore';
import { palette } from '../theme/AppTheme';

// 内置浏览器：连接后自动把 Web 组件代理指向本地混合代理 127.0.0.1:1080，
// 流量经隧道到 node，无需用户手动设置系统代理
@Entry
@Component
struct Browser {
  controller: webview.WebviewController = new webview.WebviewController();
  @StorageLink('isDark') isDark: boolean = true;
  @State inputUrl: string = 'https://www.google.com';
  // 首屏先用空白页占位：代理强制配置是异步生效的，
  // 若直接用 https://www.google.com 初始化 Web，会在代理生效前发出首个请求（直连失败）。
  @State srcUrl: string = 'about:blank';
  private targetUrl: string = 'https://www.google.com';
  private proxyApplied: boolean = false;
  // 代理是否已真正生效（回调触发后才为 true）
  private proxyReady: boolean = false;

  aboutToAppear(): void {
    // 设置应用级 Web 代理 → 本地混合代理 1080（走隧道）
    if (!this.proxyApplied) {
      try {
        const proxyConfig = new webview.ProxyConfig();
        proxyConfig.insertProxyRule('http://127.0.0.1:1080', webview.ProxySchemeFilter.MATCH_ALL_SCHEMES);
        webview.ProxyController.applyProxyOverride(proxyConfig, () => {
          AppStore.addLog('INFO', 'browser', '[浏览器] 代理已生效 127.0.0.1:1080');
          this.proxyReady = true;
          // ArkWeb 文档明确要求"等待监听回调后再加载页面"，
          // 代理确认生效后才发起首个导航，否则首屏会绕过代理直连。
          this.srcUrl = this.targetUrl;
        });
        this.proxyApplied = true;
      } catch (e) {
        const err = e as Error;
        AppStore.addLog('ERROR', 'browser', '[浏览器] 设置代理失败: ' + err.message);
        // 代理配置失败时至少让页面能打开，由用户自行判断网络状态
        this.srcUrl = this.targetUrl;
      }
    }
  }

  aboutToDisappear(): void {
    // 离开页面时移除代理
    if (this.proxyApplied) {
      try {
        webview.ProxyController.removeProxyOverride(() => {
          AppStore.addLog('INFO', 'browser', '[浏览器] 已移除代理');
        });
      } catch (e) {
        const err = e as Error;
        AppStore.addLog('WARN', 'browser', '[浏览器] 移除代理失败: ' + err.message);
      }
      this.proxyApplied = false;
    }
  }

  go(): void {
    let u = this.inputUrl.trim();
    if (u.length === 0) return;
    if (!u.startsWith('http://') && !u.startsWith('https://')) {
      u = 'https://' + u;
    }
    this.inputUrl = u;
    if (this.proxyReady) {
      // 代理已生效：直接导航（srcUrl 保持绑定，避免重复触发一次加载）
      try {
        this.controller.loadUrl(u);
      } catch (e) {
        const err = e as Error;
        AppStore.addLog('ERROR', 'browser', '[浏览器] 加载失败: ' + err.message);
      }
    } else {
      // 代理未就绪：走 src 变更，等回调后由 srcUrl 统一触发
      this.targetUrl = u;
    }
  }

  build() {
    Column() {
      // 顶栏：返回/前进/地址栏/前往/关闭
      Row() {
        Text('‹').fontSize(24).fontColor(palette(this.isDark).textPrimary)
          .padding(6)
          .onClick(() => {
            if (this.controller.accessBackward()) {
              this.controller.backward();
            }
          })
        Text('›').fontSize(24).fontColor(palette(this.isDark).textPrimary)
          .padding(6)
          .onClick(() => {
            if (this.controller.accessForward()) {
              this.controller.forward();
            }
          })
        TextInput({ text: this.inputUrl })
          .layoutWeight(1)
          .fontSize(13)
          .height(38)
          .backgroundColor(palette(this.isDark).cardBg)
          .borderRadius(19)
          .padding({ left: 12, right: 12 })
          .onChange((v: string) => {
            this.inputUrl = v;
          })
          .onSubmit(() => this.go())
        Text('前往').fontSize(13).fontColor(palette(this.isDark).info)
          .padding(6)
          .onClick(() => this.go())
        Text('✕').fontSize(18).fontColor(palette(this.isDark).textSecondary)
          .padding({ left: 4 })
          .onClick(() => router.back())
      }
      .width('100%').padding({ left: 8, right: 8, top: 12, bottom: 8 })
      .alignItems(VerticalAlign.Center)

      // Web 组件（走本地代理 → 隧道）
      Web({ src: this.srcUrl, controller: this.controller })
        .width('100%')
        .layoutWeight(1)
        .onPageEnd((event) => {
          const url = event.url;
          if (url && url.length > 0) {
            this.inputUrl = url;
          }
        })
        .onErrorReceive((event) => {
          AppStore.addLog('WARN', 'browser', '[浏览器] 页面加载错误: ' + event.error.getErrorInfo());
        })
    }
    .width('100%').height('100%')
    .backgroundColor(palette(this.isDark).appBg)
  }
}
