import { useState, useEffect } from 'react';
import { Server, Globe, Activity, Wifi, WifiOff, RefreshCw, Trash2 } from 'lucide-react';
import { Layout } from '@/components/layout/Layout';
import { Button } from '@/components/Button';
import { Modal, ModalFooter } from '@/components/Modal';
import { nodeAPI } from '@/api/client';
import { successToast, errorToast, infoToast } from '@/components/Toast';
import type { Node } from '@/types';

export function Nodes() {
  const [nodes, setNodes] = useState<Node[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [deleteModalOpen, setDeleteModalOpen] = useState(false);
  const [selectedNode, setSelectedNode] = useState<Node | null>(null);
  const [deleting, setDeleting] = useState(false);

  const fetchNodes = async (showToast = false) => {
    try {
      if (showToast) {
        setRefreshing(true);
      } else {
        setLoading(true);
      }
      const response = await nodeAPI.list(1, 100);
      if (response.success && response.data) {
        const data = response.data as any;
        setNodes(data.items || []);
        if (showToast) {
          infoToast('节点列表已刷新');
        }
      } else {
        errorToast(response.message || '获取节点列表失败');
      }
    } catch (error) {
      console.error('Fetch nodes error:', error);
      errorToast('获取节点列表失败');
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  };

  useEffect(() => {
    fetchNodes();
  }, []);

  const handleDeleteNode = async () => {
    if (!selectedNode) return;
    try {
      setDeleting(true);
      const response = await nodeAPI.delete(String(selectedNode.id));
      if (response.success) {
        successToast('节点删除成功');
        setDeleteModalOpen(false);
        setSelectedNode(null);
        fetchNodes();
      } else {
        errorToast(response.message || '删除节点失败');
      }
    } catch (error) {
      console.error('Delete node error:', error);
      errorToast(error instanceof Error ? error.message : '删除节点失败');
    } finally {
      setDeleting(false);
    }
  };

  const openDeleteModal = (node: Node) => {
    setSelectedNode(node);
    setDeleteModalOpen(true);
  };

  const totalConnections = nodes.reduce((sum, n) => sum + (n.connections || 0), 0);
  const onlineCount = nodes.filter(n => n.online).length;

  return (
    <Layout>
      <div className="space-y-6">
        <div className="flex items-center justify-between flex-wrap gap-4">
          <div>
            <h1 className="text-2xl font-bold text-white">节点管理</h1>
            <p className="text-dark-400 mt-1">监控和管理代理节点</p>
          </div>
          <Button variant="secondary" size="sm" onClick={() => fetchNodes(true)} loading={refreshing}>
            <RefreshCw className="w-4 h-4" />
            刷新
          </Button>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
          <div className="bg-dark-800 rounded-xl p-4 border border-dark-700">
            <div className="flex items-center gap-3">
              <div className="p-2 bg-primary-500/20 rounded-lg">
                <Server className="w-5 h-5 text-primary-400" />
              </div>
              <div>
                <p className="text-dark-400 text-sm">总节点</p>
                <p className="text-2xl font-bold text-white">{loading ? '...' : nodes.length}</p>
              </div>
            </div>
          </div>
          <div className="bg-dark-800 rounded-xl p-4 border border-dark-700">
            <div className="flex items-center gap-3">
              <div className="p-2 bg-emerald-500/20 rounded-lg">
                <Wifi className="w-5 h-5 text-emerald-400" />
              </div>
              <div>
                <p className="text-dark-400 text-sm">在线</p>
                <p className="text-2xl font-bold text-white">{loading ? '...' : onlineCount}</p>
              </div>
            </div>
          </div>
          <div className="bg-dark-800 rounded-xl p-4 border border-dark-700">
            <div className="flex items-center gap-3">
              <div className="p-2 bg-amber-500/20 rounded-lg">
                <Activity className="w-5 h-5 text-amber-400" />
              </div>
              <div>
                <p className="text-dark-400 text-sm">总连接</p>
                <p className="text-2xl font-bold text-white">{loading ? '...' : totalConnections}</p>
              </div>
            </div>
          </div>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-2 gap-4">
          {loading ? (
            <div className="col-span-2 py-12 text-center text-dark-400">加载中...</div>
          ) : nodes.length === 0 ? (
            <div className="col-span-2 py-12 text-center text-dark-400">暂无节点数据</div>
          ) : (
            nodes.map((node) => (
              <div
                key={node.id}
                className="bg-dark-800 rounded-xl p-5 border border-dark-700 hover:border-dark-600 transition-colors"
              >
                <div className="flex items-start justify-between mb-4">
                  <div className="flex items-center gap-3">
                    <div className={`p-3 rounded-xl ${
                      node.online ? 'bg-emerald-500/20' : 'bg-red-500/20'
                    }`}>
                      {node.online ? (
                        <Wifi className="w-6 h-6 text-emerald-400" />
                      ) : (
                        <WifiOff className="w-6 h-6 text-red-400" />
                      )}
                    </div>
                    <div>
                      <h3 className="text-lg font-semibold text-white">{node.name || node.id}</h3>
                      <p className="text-dark-400 text-sm">{node.address}:{node.port}</p>
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    <span className={`px-2.5 py-1 text-xs font-medium rounded-full ${
                      node.online
                        ? 'bg-emerald-500/10 text-emerald-400'
                        : 'bg-red-500/10 text-red-400'
                    }`}>
                      {node.online ? '在线' : '离线'}
                    </span>
                    <button
                      onClick={() => openDeleteModal(node)}
                      className="p-1.5 text-dark-400 hover:text-red-400 hover:bg-dark-700 rounded-lg transition-colors"
                      title="删除"
                    >
                      <Trash2 className="w-4 h-4" />
                    </button>
                  </div>
                </div>

                <div className="grid grid-cols-2 gap-4">
                  <div>
                    <p className="text-dark-400 text-xs mb-1">连接数</p>
                    <p className="text-white font-semibold">{node.connections || 0}</p>
                  </div>
                  <div>
                    <p className="text-dark-400 text-xs mb-1">位置</p>
                    <p className="text-white font-semibold flex items-center gap-1">
                      <Globe className="w-4 h-4" />
                      {node.location || '-'}
                    </p>
                  </div>
                  <div>
                    <p className="text-dark-400 text-xs mb-1">上传</p>
                    <p className="text-emerald-400 font-semibold">{Number(node.traffic_upload || 0).toFixed(2)} GB</p>
                  </div>
                  <div>
                    <p className="text-dark-400 text-xs mb-1">下载</p>
                    <p className="text-primary-400 font-semibold">{Number(node.traffic_download || 0).toFixed(2)} GB</p>
                  </div>
                </div>
              </div>
            ))
          )}
        </div>
      </div>

      <Modal isOpen={deleteModalOpen} onClose={() => setDeleteModalOpen(false)} title="确认删除" size="sm">
        <p className="text-dark-300">
          确定要删除节点 <span className="text-white font-medium">{selectedNode?.name || selectedNode?.id}</span> 吗？
        </p>
        <p className="text-dark-400 text-sm mt-2">此操作不可撤销</p>
        <ModalFooter>
          <Button variant="secondary" onClick={() => setDeleteModalOpen(false)}>取消</Button>
          <Button variant="danger" onClick={handleDeleteNode} loading={deleting}>删除</Button>
        </ModalFooter>
      </Modal>
    </Layout>
  );
}
