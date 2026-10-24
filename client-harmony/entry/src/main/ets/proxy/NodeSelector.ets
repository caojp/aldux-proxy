import { AppStore } from '../store/AppStore';

export interface ProxyNode {
  id: string;
  name: string;
  host: string;
  port: number;
  location: string;
  ping?: number; // 延迟 ms
}

export class NodeSelector {
  private nodes: ProxyNode[] = [];
  private selectedNode: ProxyNode | null = null;

  // 获取节点列表（从 manager API）
  async fetchNodes(): Promise<ProxyNode[]> {
    // TODO: 从 manager API 获取节点列表
    // 现在返回模拟数据
    this.nodes = [
      { id: 'node-001', name: '香港节点', host: 'www.aldus.cn', port: 8443, location: 'HK' },
      { id: 'node-002', name: '日本节点', host: 'jp.aldus.cn', port: 8443, location: 'JP' },
      { id: 'node-003', name: '美国节点', host: 'us.aldus.cn', port: 8443, location: 'US' },
    ];
    return this.nodes;
  }

  // 测试节点延迟
  async testNodePing(node: ProxyNode): Promise<number> {
    // TODO: 测试节点延迟
    // 现在返回随机值
    node.ping = Math.floor(Math.random() * 100) + 20;
    return node.ping;
  }

  // 自动选择最佳节点
  async selectBestNode(): Promise<ProxyNode> {
    if (this.nodes.length === 0) {
      await this.fetchNodes();
    }

    // 测试所有节点的延迟
    const promises = this.nodes.map(node => this.testNodePing(node));
    await Promise.all(promises);

    // 选择延迟最小的节点
    this.nodes.sort((a, b) => (a.ping || 9999) - (b.ping || 9999));
    this.selectedNode = this.nodes[0];
    
    AppStore.addLog('INFO', 'connect', `[节点] 自动选择最佳节点: ${this.selectedNode.name} (${this.selectedNode.ping}ms)`);
    return this.selectedNode;
  }

  // 手动选择节点
  selectNode(nodeId: string): ProxyNode | null {
    const node = this.nodes.find(n => n.id === nodeId);
    if (node) {
      this.selectedNode = node;
      AppStore.addLog('INFO', 'connect', `[节点] 手动选择节点: ${node.name}`);
    }
    return node;
  }

  // 获取当前选中的节点
  getSelectedNode(): ProxyNode | null {
    return this.selectedNode;
  }
}
