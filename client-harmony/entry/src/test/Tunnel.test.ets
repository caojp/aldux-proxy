import { describe, it, expect } from '@ohos/hypium';
import { buildTunnel, WssTunnel, KcpTunnel, TlsMixTunnel } from '../main/ets/protocol/Tunnel';

export default function testTunnel() {
  describe('TunnelFactory', () => {

    it('wss-creates-WssTunnel', 0, () => {
      const t = buildTunnel('wss');
      expect(t instanceof WssTunnel).assertEqual(true);
      expect(t.name).assertEqual('wss');
    });

    it('kcp-creates-KcpTunnel-reserved', 0, () => {
      const t = buildTunnel('kcp');
      expect(t instanceof KcpTunnel).assertEqual(true);
      expect(t.name).assertEqual('kcp');
    });

    it('tls_mix-creates-TlsMixTunnel-reserved', 0, () => {
      const t = buildTunnel('tls-mix');
      expect(t instanceof TlsMixTunnel).assertEqual(true);
      expect(t.name).assertEqual('tls-mix');
    });

    it('unknown-protocol-falls-back-to-wss', 0, () => {
      const t = buildTunnel('unknown-protocol');
      expect(t instanceof WssTunnel).assertEqual(true);
    });
  });
}
