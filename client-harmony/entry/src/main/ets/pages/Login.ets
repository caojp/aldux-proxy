import { router } from '@kit.ArkUI';
import { http } from '@kit.NetworkKit';
import { image } from '@kit.ImageKit';
import { util } from '@kit.ArkTS';
import { AppStore } from '../store/AppStore';
import { api } from '../api/Client';
import { palette, ColorPalette } from '../theme/AppTheme';

@Entry
@Component
struct Login {
  @StorageLink('isDark') isDark: boolean = true;

  // 统一获取当前主题配色，响应式
  get colors(): ColorPalette {
    return palette(this.isDark);
  }
  @State username: string = '';
  @State password: string = '';
  @State totp: string = '';
  @State totpNeeded: boolean = false;
  @State captchaOpen: boolean = false;
  @State dragStartX: number = 0;        // 手势开始时的滑块位置（原始像素）
  @State rememberPwd: boolean = AppStore.rememberPwd;
  @State autoLogin: boolean = AppStore.autoLogin;
  @State networkOk: boolean = true;
  @State netDebug: string = '';
  @State logging: boolean = false;
  @State captchaImage: PixelMap | null = null;
  @State captchaId: string = '';
  @State captchaToken: string = '';     // 滑块验证通过后的一次性 token
  @State sliderImage: PixelMap | null = null;
  @State captchaSliderX: number = 0;   // 服务端缺口 X（原始像素 0-320）
  @State captchaSliderY: number = 0;   // 服务端缺口 Y（原始像素 0-160）
  @State captchaSliderW: number = 0;   // 拼图块宽度（服务端原始）
  @State captchaSliderH: number = 0;   // 拼图块高度（服务端原始）
  @State captchaOffset: number = 0;    // 当前滑块位置（原始像素 0-320）
  @State captchaPassed: boolean = false;
  @State trackWidth: number = 0;       // 滑块轨道实际渲染宽度（px）
  private readonly CAPTCHA_W: number = 320;
  private readonly CAPTCHA_H: number = 160;
  private readonly THUMB_W: number = 44;

  aboutToAppear(): void {
    this.checkNetwork();
  }

  async checkNetwork(): Promise<void> {
    // 网络检查只验证服务器连通性，不要求登录态
    const req = http.createHttp();
    try {
      const resp = await req.request(AppStore.managerAddr + '/api/v1/captcha/slider', {
        method: http.RequestMethod.GET,
        connectTimeout: 5000,
        readTimeout: 5000
      });
      // 只要能收到 HTTP 响应（200/401 等任何状态码）就算网络通
      if (resp.responseCode > 0) {
        this.networkOk = true;
      } else {
        this.networkOk = false;
      }
    } catch (e) {
      this.networkOk = false;
      this.netDebug = 'FAIL: ' + (e as Error).message;
    } finally {
      req.destroy();
    }
  }

  async loadCaptcha(): Promise<void> {
    const r = await api.getCaptcha();
    if (r.success && r.data) {
      try {
        // 加载背景图
        let bgB64 = r.data.background;
        if (bgB64.startsWith('data:image')) {
          bgB64 = bgB64.substring(bgB64.indexOf(',') + 1);
        }
        const base64Helper = new util.Base64Helper();
        const u8Bg: Uint8Array = base64Helper.decodeSync(bgB64);
        const bufBg: ArrayBuffer = u8Bg.buffer.slice(u8Bg.byteOffset, u8Bg.byteOffset + u8Bg.byteLength);
        const sourceBg = image.createImageSource(bufBg);
        this.captchaImage = await sourceBg.createPixelMap();

        // 加载拼图块图片
        if (r.data.slider) {
          let slB64 = r.data.slider;
          if (slB64.startsWith('data:image')) {
            slB64 = slB64.substring(slB64.indexOf(',') + 1);
          }
          const u8Sl: Uint8Array = base64Helper.decodeSync(slB64);
          const bufSl: ArrayBuffer = u8Sl.buffer.slice(u8Sl.byteOffset, u8Sl.byteOffset + u8Sl.byteLength);
          const sourceSl = image.createImageSource(bufSl);
          this.sliderImage = await sourceSl.createPixelMap();
        }

        this.captchaId = r.data.captcha_id;
        this.captchaSliderX = r.data.slider_x;
        this.captchaSliderY = r.data.slider_y;
        this.captchaSliderW = r.data.slider_width;
        this.captchaSliderH = r.data.slider_height;
        this.captchaOffset = 0;
        this.captchaPassed = false;
        this.netDebug = 'captcha OK: slider_x=' + r.data.slider_x + ' slider_y=' + r.data.slider_y;
      } catch (e) {
        this.netDebug = '图片解码失败: ' + (e as Error).message;
      }
    } else {
      this.netDebug = '获取失败: ' + (r.error || '') + ' | ' + AppStore.netDebug;
    }
  }

  async onCaptchaRelease(): Promise<void> {
    if (!this.captchaId) {
      this.captchaOffset = 0;
      return;
    }
    const deviation = Math.abs(this.captchaOffset - this.captchaSliderX);
    this.netDebug = '提交=' + Math.round(this.captchaOffset) +
      ' 目标=' + this.captchaSliderX +
      ' 偏差=' + Math.round(deviation) +
      ' 轨道宽=' + Math.round(this.trackWidth);
    // 提交当前原始像素坐标，服务端容忍 ±10px
    const r = await api.verifyCaptcha(this.captchaId, Math.round(this.captchaOffset));
    if (r.success && r.data) {
      // 从响应中提取验证 token，登录时必须携带
      const resp = r.data as Record<string, string>;
      this.captchaToken = resp['token'] || '';
      this.captchaPassed = true;
      this.captchaOpen = false;
      this.netDebug += ' ✓';
      AppStore.addLog('INFO', 'manual', '滑块验证通过');
      AppStore.toast('验证通过');
    } else {
      this.netDebug += ' ✗ 服务端拒';
      AppStore.toast('验证失败，请重试');
      this.captchaOffset = 0;
      this.loadCaptcha();
    }
  }

  /** 统一渲染缩放比：用轨道宽度做基准（轨道高度固定，onAreaChange 更稳定） */
  private renderRatio(): number {
    return this.trackWidth > 0 ? this.trackWidth / this.CAPTCHA_W : 1;
  }

  async doLogin(): Promise<void> {
    if (!this.username || !this.password) {
      AppStore.toast('请输入用户名和密码');
      return;
    }
    if (!this.captchaPassed) {
      AppStore.toast('请先完成滑块验证');
      return;
    }
    this.logging = true;
    const r = await api.login(this.username, this.password, this.totp || undefined, this.captchaToken);
    this.logging = false;
    if (!r.success || !r.data) {
      AppStore.toast('登录失败: ' + (r.error || ''));
      this.captchaPassed = false;
      this.captchaOffset = 0;
      this.captchaToken = '';
      return;
    }
    AppStore.token = r.data.token;
    // 持久化 token：VPN 扩展进程（独立进程）启动隧道时需要读取
    await AppStore.savePref('token', r.data.token);
    AppStore.rememberPwd = this.rememberPwd;
    AppStore.autoLogin = this.autoLogin;
    AppStore.addLog('INFO', 'manual', '[' + this.username + '] 登录成功');
    router.replaceUrl({ url: 'pages/Dashboard' });
  }

  build() {
    Stack({ alignContent: Alignment.Center }) {
      Column() {
        // 顶栏：logo + theme 切换
        Row() {
          Row() {
            Text('A')
              .fontSize(22).fontWeight(700).fontColor('#FFFFFF')
          }
          .width(44).height(44).borderRadius(14)
          .linearGradient({
            angle: 135,
            colors: [['#6366F1', 0.0], ['#8B5CF6', 1.0]]
          })
          .justifyContent(FlexAlign.Center)
          .shadow({ radius: 12, color: '#6366F140', offsetY: 4 })

          Blank()

          Row() {
            Text(this.isDark ? '☀️' : '🌙')
              .fontSize(20)
          }
          .width(40).height(40).borderRadius(12)
          .backgroundColor(AppStore.colors().cardBg)
          .justifyContent(FlexAlign.Center)
          .onClick(() => {
            const newVal = !this.isDark;
            AppStore.setIsDark(newVal);
            this.isDark = newVal;
          })
        }
        .width('100%').padding({ left: 24, right: 24, top: 50 })

        // 标题
        Column() {
          Text('欢迎登录').fontSize(32).fontWeight(700).fontColor(palette(this.isDark).textPrimary)
          Text('Aldus Proxy').fontSize(14).fontColor(palette(this.isDark).textSecondary).margin({ top: 6 })
        }
        .width('100%').alignItems(HorizontalAlign.Start)
        .padding({ left: 24, right: 24, top: 32 })

        // 表单
        Column({ space: 16 }) {
          this.inputBox('用户名', this.username, false, (v: string) => { this.username = v; })
          this.inputBox('密码', this.password, true, (v: string) => { this.password = v; })
          if (this.totpNeeded) {
            this.inputBox('TOTP 验证码（6位）', this.totp, false, (v: string) => { this.totp = v; })
          }

          // 滑块验证区
          if (!this.captchaPassed) {
            Row() {
              Row() {
                Text('▢').fontSize(14).fontColor(palette(this.isDark).textSecondary)
                Text('  点击「开始验证」').fontSize(13).fontColor(palette(this.isDark).textSecondary)
              }
              Text('↻ 刷新').fontSize(13).fontColor(palette(this.isDark).accent).fontWeight(500)
            }
            .width('100%').height(52)
            .border({ width: 1.5, color: palette(this.isDark).cardBorder, radius: 14, style: BorderStyle.Dashed })
            .justifyContent(FlexAlign.SpaceBetween)
            .padding({ left: 16, right: 16 })
            .backgroundColor(palette(this.isDark).cardBg)
            .onClick(() => { this.captchaOpen = true; this.loadCaptcha(); })
          } else {
            Row() {
              Text('✓ 验证已通过').fontSize(13).fontColor(palette(this.isDark).success).fontWeight(500)
            }
            .width('100%').height(48)
            .backgroundColor(palette(this.isDark).accentSoft).borderRadius(14)
            .justifyContent(FlexAlign.Center)
          }

          // 记住/自动
          Row() {
            Row() {
              if (this.rememberPwd) {
                Text('✓').fontSize(12).fontColor('#FFFFFF').fontWeight(700)
              }
            }
            .width(18).height(18).borderRadius(6)
            .backgroundColor(this.rememberPwd ? (palette(this.isDark).accent) : 'transparent')
            .border({ width: 1.5, color: this.rememberPwd ? (palette(this.isDark).accent) : (palette(this.isDark).textMuted) })
            .justifyContent(FlexAlign.Center)
            .onClick(() => { this.rememberPwd = !this.rememberPwd; })
            Text('记住密码').fontSize(13).fontColor(palette(this.isDark).textSecondary).margin({ left: 8 })
            Blank()
            Row() {
              if (this.autoLogin) {
                Text('✓').fontSize(12).fontColor('#FFFFFF').fontWeight(700)
              }
            }
            .width(18).height(18).borderRadius(6)
            .backgroundColor(this.autoLogin ? (palette(this.isDark).accent) : 'transparent')
            .border({ width: 1.5, color: this.autoLogin ? (palette(this.isDark).accent) : (palette(this.isDark).textMuted) })
            .justifyContent(FlexAlign.Center)
            .onClick(() => { this.autoLogin = !this.autoLogin; })
            Text('自动登录').fontSize(13).fontColor(palette(this.isDark).textSecondary).margin({ left: 8 })
          }
          .width('100%')

          // 登录按钮
          Row() {
            Text(this.logging ? '登录中...' : (this.captchaPassed ? '登 录' : '请先完成验证'))
              .fontSize(16).fontWeight(600)
              .fontColor(this.captchaPassed ? '#FFFFFF' : (palette(this.isDark).textMuted))
          }
          .width('100%').height(52).borderRadius(14)
          .linearGradient(this.captchaPassed ? {
            angle: 135,
            colors: [['#6366F1', 0.0], ['#8B5CF6', 1.0]]
          } : undefined)
          .backgroundColor(!this.captchaPassed ? (palette(this.isDark).cardBg) : 'transparent')
          .justifyContent(FlexAlign.Center)
          .shadow(this.captchaPassed ? { radius: 16, color: '#6366F140', offsetY: 6 } : { radius: 0, color: '#00000000', offsetY: 0 })
          .onClick(() => { this.doLogin(); })

          // 网络状态
          Row() {
            Circle({ width: 8, height: 8 }).fill(this.networkOk ? (palette(this.isDark).success) : (palette(this.isDark).danger))
            Text(this.networkOk ? '网络环境正常' : '网络异常，登录可能失败')
              .fontSize(12).fontColor(this.networkOk ? (palette(this.isDark).success) : (palette(this.isDark).danger))
              .margin({ left: 8 })
          }
          .width('100%').justifyContent(FlexAlign.Center)
          .margin({ top: 8 })
        }
        .width('100%').padding({ left: 24, right: 24, top: 24 })
      }
      .width('100%').height('100%')
      .width('100%').height('100%')
      .backgroundColor(palette(this.isDark).appBg)

      // 滑块浮层（居中弹窗）
      if (this.captchaOpen) {
        Stack({ alignContent: Alignment.Center }) {
          // 全屏遮罩
          Column().width('100%').height('100%').backgroundColor('rgba(0,0,0,.6)')
            .onClick(() => { this.captchaOpen = false; })
          // 居中弹窗
          Column() {
            Row() {
              Text('完成滑块验证').fontSize(15).fontWeight(600).fontColor('#FFFFFF')
              Blank()
              Text('✕').fontSize(16).fontColor('#8A93A6')
                .onClick(() => { this.captchaOpen = false; })
            }.width('100%')

            // === 图片区域：保持 2:1 宽高比，图片铺满容器 ===
            Stack({ alignContent: Alignment.TopStart }) {
              if (this.captchaImage) {
                Image(this.captchaImage)
                  .width('100%')
                  .aspectRatio(2)
                  .borderRadius(10)
                  .objectFit(ImageFit.Cover)
              }
              // === 拼图块：真实服务端 slider 图片 ===
              if (this.sliderImage) {
                Image(this.sliderImage)
                  .width(this.captchaSliderW * this.renderRatio())
                  .height(this.captchaSliderH * this.renderRatio())
                  .position({
                    x: this.captchaOffset * this.renderRatio(),
                    y: this.captchaSliderY * this.renderRatio()
                  })
              } else {
                // fallback：没拿到 slider 时用圆形占位
                Column()
                  .width(this.captchaSliderW * this.renderRatio())
                  .height(this.captchaSliderH * this.renderRatio())
                  .borderRadius(25)
                  .backgroundColor('rgba(255,255,255,0.35)')
                  .border({ width: 2, color: '#FFFFFF' })
                  .position({
                    x: this.captchaOffset * this.renderRatio(),
                    y: this.captchaSliderY * this.renderRatio()
                  })
              }
            }
            .width('100%')

            // === 滑块轨道 ===
            Stack({ alignContent: Alignment.Start }) {
              // 轨道背景
              Column()
                .width('100%').height(44).borderRadius(22)
                .backgroundColor('#F2F3F7')
                .border({ width: 1, color: '#E5E7EE' })
              // 滑块手柄
              Stack({ alignContent: Alignment.Center }) {
                if (this.captchaPassed) {
                  Text('✓').fontSize(16).fontColor('#FFFFFF').fontWeight(FontWeight.Bold)
                } else {
                  Text('→').fontSize(16).fontColor('#FFFFFF').fontWeight(FontWeight.Bold)
                }
              }
              .width(this.THUMB_W).height(this.THUMB_W)
              .borderRadius(14)
              .backgroundColor(this.captchaPassed ? '#22C55E' : '#3B82F6')
              .margin({ left: this.captchaOffset * this.renderRatio() })
              .gesture(
                PanGesture({ direction: PanDirection.Horizontal })
                  .onActionStart(() => {
                    // 保存手势开始时的滑块原始像素位置
                    this.dragStartX = this.captchaOffset;
                  })
                  .onActionUpdate((event: GestureEvent) => {
                    if (this.trackWidth <= 0) return;
                    // offsetX: 相对手势起点的累积偏移（vp）
                    // 转成原始坐标: offsetXPx / trackWidth * 320
                    const totalOffsetPx = event.offsetX;
                    const totalOffsetOriginal = totalOffsetPx / this.trackWidth * this.CAPTCHA_W;
                    const maxOffset = this.CAPTCHA_W - this.captchaSliderW;
                    const newOffset = this.dragStartX + totalOffsetOriginal;
                    this.captchaOffset = Math.max(0, Math.min(maxOffset, newOffset));
                  })
                  .onActionEnd(() => {
                    this.onCaptchaRelease();
                  })
              )
            }
            .width('100%').height(44).margin({ top: 14 })
            .onAreaChange((_: Area, newArea: Area) => {
              this.trackWidth = Number(newArea.width);
            })

            Row() {
              Text('拖动滑块对齐缺口 →').fontSize(11).fontColor('#8A93A6')
              Blank()
              Text('↻ 刷新').fontSize(12).fontColor('#22D3EE')
                .onClick(() => { this.loadCaptcha(); })
            }.width('100%').margin({ top: 10 })
          }
          .width('86%').padding(18).backgroundColor('#232936').borderRadius(16)
        }
        .width('100%').height('100%')
      }
    }
  }

  @Builder
  inputBox(label: string, value: string, isPassword: boolean, onChange: (v: string) => void) {
    Row({ space: 12 }) {
      Text(label).fontSize(14).fontColor(palette(this.isDark).textSecondary).fontWeight(500).width(56)
      TextInput({ text: value, placeholder: '请输入' + label })
        .type(isPassword ? InputType.Password : InputType.Normal)
        .fontSize(16).fontColor(palette(this.isDark).textPrimary)
        .placeholderColor(palette(this.isDark).textMuted)
        .backgroundColor('transparent')
        .layoutWeight(1)
        .borderRadius(0)
        .onChange((v: string) => { onChange(v); })
    }
    .width('100%').alignItems(VerticalAlign.Center)
    .padding({ left: 16, right: 16, top: 16, bottom: 16 })
    .backgroundColor(palette(this.isDark).cardBg)
    .borderRadius(16)
    .border({ width: 1, color: palette(this.isDark).cardBorder })
  }
}
