import { router } from '@kit.ArkUI';
import { palette, ColorPalette } from '../theme/AppTheme';
import { AppStore, LogEntry } from '../store/AppStore';

@Entry
@Component
struct Logs {
  @StorageLink('isDark') isDark: boolean = true;
  @State levelFilter: string = AppStore.logLevelFilter;
  @State keyword: string = AppStore.logKeyword;
  @State autoScroll: boolean = AppStore.autoScroll;
  @State logs: LogEntry[] = [];

  aboutToAppear(): void {
    if (AppStore.logs.length === 0) {
      AppStore.addLog('INFO', 'system', 'Aldus Proxy 日志已启动');
      AppStore.addLog('INFO', 'connect', '[连接] 等待用户连接');
    }
    this.apply();
  }

  apply(): void {
    this.logs = AppStore.logs.filter(l => {
      if (this.levelFilter !== 'ALL' && l.level !== this.levelFilter) return false;
      if (this.keyword && l.message.indexOf(this.keyword) < 0) return false;
      return true;
    });
  }

  clear(): void {
    AppStore.logs = [];
    this.logs = [];
  }

  copy(): void {
    AppStore.toast('已复制（骨架）');
  }

  export(): void {
    AppStore.toast('已导出（骨架）');
  }

  colorOf(level: string): string {
    switch (level) {
      case 'ERROR': return '#F87171';
      case 'WARN': return '#FBBF24';
      case 'DEBUG': return '#5A6272';
      default: return '#8A93A6';
    }
  }

  build() {
    Column() {
      Row() {
        Text('‹').fontSize(20).fontColor(palette(this.isDark).textSecondary).onClick(() => router.back())
        Text('日志').fontSize(18).fontWeight(700).fontColor(palette(this.isDark).textPrimary).margin({ left: 12 })
        Blank()
        Text('导出').fontSize(11).fontColor(palette(this.isDark).info).onClick(() => this.export())
        Text('复制').fontSize(11).fontColor(palette(this.isDark).info).margin({ left: 12 }).onClick(() => this.copy())
        Text('清空').fontSize(11).fontColor(palette(this.isDark).danger).margin({ left: 12 }).onClick(() => this.clear())
      }
      .width('100%').padding({ left: 20, right: 20, top: 44, bottom: 10 })

      // 搜索 + 级别 + 自动滚动
      Row({ space: 8 }) {
        TextInput({ placeholder: '关键字搜索' })
          .layoutWeight(1).height(36).fontSize(12)
          .backgroundColor(palette(this.isDark).cardBg).borderRadius(8).padding({ left: 10 })
          .onChange((v) => { this.keyword = v; this.apply(); })
        Text(this.autoScroll ? '滚动:开' : '滚动:关').fontSize(11).fontColor(palette(this.isDark).info)
          .onClick(() => { this.autoScroll = !this.autoScroll; AppStore.autoScroll = this.autoScroll; })
      }
      .width('92%')

      Row({ space: 6 }) {
        ForEach(['ALL', 'DEBUG', 'INFO', 'WARN', 'ERROR'], (lv: string) => {
          Text(lv).fontSize(10)
            .fontColor(this.levelFilter === lv ? '#0F1115' : palette(this.isDark).textSecondary)
            .backgroundColor(this.levelFilter === lv ? palette(this.isDark).accent : palette(this.isDark).cardBg)
            .padding({ left: 8, right: 8, top: 4, bottom: 4 }).borderRadius(6)
            .onClick(() => { this.levelFilter = lv; AppStore.logLevelFilter = lv; this.apply(); })
        })
      }
      .width('92%').margin({ top: 8 })

      // 日志列表
      List({ space: 0 }) {
        ForEach(this.logs, (l: LogEntry) => {
          ListItem() {
            Row() {
              Text('[' + l.level + ']').fontSize(10).fontColor(this.colorOf(l.level)).width(52).fontFamily('Courier New')
              Text(l.message).fontSize(12).fontColor(palette(this.isDark).textPrimary).layoutWeight(1).fontFamily('Courier New')
            }
            .width('100%').alignItems(VerticalAlign.Top)
            .padding({ left: 4, right: 4, top: 2, bottom: 2 })
          }
        })
      }
      .width('100%').layoutWeight(1).margin({ top: 10 })
      .scrollBar(BarState.Off)
    }
    .width('100%').height('100%').backgroundColor(palette(this.isDark).appBg).alignItems(HorizontalAlign.Center)
  }
}
