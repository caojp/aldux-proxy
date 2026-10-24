import { router } from '@kit.ArkUI';
import { palette, ColorPalette } from '../theme/AppTheme';
import { AppStore, NodeInfo } from '../store/AppStore';
import { api } from '../api/Client';

@Entry
@Component
struct Nodes {
  @StorageLink('isDark') isDark: boolean = true;
  @State nodes: NodeInfo[] = AppStore.nodes.length ? AppStore.nodes : [];

  aboutToAppear(): void {
    this.fetchNodes();
  }

  async fetchNodes(): Promise<void> {
    const result = await api.nodes();
    if (result.success && result.data) {
      this.nodes = result.data.items;
      AppStore.nodes = this.nodes;
    }
  }

  select(n: NodeInfo): void {
    this.nodes.forEach(x => x.selected = (x.id === n.id));
    AppStore.nodes = this.nodes;
    AppStore.selectedNodeId = n.id;
    AppStore.addLog('INFO', 'manual', '[手动] 切换节点到 ' + n.name);
    router.back();
  }

  build() {
    Column() {
      Row() {
        Text('‹').fontSize(20).fontColor(palette(this.isDark).textSecondary)
          .onClick(() => router.back())
        Text('节点选择').fontSize(18).fontWeight(700).fontColor(palette(this.isDark).textPrimary).margin({ left: 12 })
      }
      .width('100%').alignItems(VerticalAlign.Center)
      .padding({ left: 20, top: 44, bottom: 12 })

      Column({ space: 10 }) {
        ForEach(this.nodes, (n: NodeInfo) => {
          Row() {
            Column() {
              Text(n.name).fontSize(15).fontWeight(600).fontColor(palette(this.isDark).textPrimary)
              Text(n.address + ':' + n.port + ' · ' + n.location).fontSize(11).fontColor(palette(this.isDark).textSecondary).margin({ top: 3 })
            }.alignItems(HorizontalAlign.Start).layoutWeight(1)
            Text(n.pingMs > 0 ? (n.pingMs + 'ms') : '—').fontSize(12).fontColor(n.pingMs > 0 ? '#4ADE80' : palette(this.isDark).textMuted).margin({ right: 10 })
            Column().width(18).height(18).borderRadius(9)
              .backgroundColor(n.selected ? palette(this.isDark).accent : 'transparent')
              .border({ width: 2, color: n.selected ? palette(this.isDark).accent : palette(this.isDark).textMuted })
          }
          .width('100%').padding(14).backgroundColor(palette(this.isDark).cardBg).borderRadius(12)
          .onClick(() => this.select(n))
        })
      }
      .width('92%')
    }
    .width('100%').height('100%').backgroundColor(palette(this.isDark).appBg)
  }
}
