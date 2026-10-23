import { describe, it, expect } from '@ohos/hypium';
import { formatBytes, formatBps, formatDuration, daysLeft } from '../main/ets/utils/Format';

export default function testFormat() {
  describe('FormatUtils', () => {

    it('formatBytes-B-unit', 0, () => {
      expect(formatBytes(0)).assertEqual('0 B');
      expect(formatBytes(512)).assertEqual('512 B');
      expect(formatBytes(1023)).assertEqual('1023 B');
    });

    it('formatBytes-KB-unit', 0, () => {
      expect(formatBytes(1024)).assertEqual('1.0 KB');
      expect(formatBytes(1536)).assertEqual('1.5 KB');
    });

    it('formatBytes-MB-regression-caojp-298MB', 0, () => {
      expect(formatBytes(1024 * 1024)).assertEqual('1.0 MB');
      expect(formatBytes(313417778)).assertEqual('298.9 MB');
    });

    it('formatBytes-GB-unit', 0, () => {
      expect(formatBytes(1024 * 1024 * 1024)).assertEqual('1.00 GB');
      expect(formatBytes(3 * 1024 * 1024 * 1024)).assertEqual('3.00 GB');
    });

    it('formatBps-adaptive', 0, () => {
      expect(formatBps(500)).assertEqual('500 B/s');
      expect(formatBps(1024)).assertEqual('1.0 K/s');
      expect(formatBps(3 * 1024 * 1024)).assertEqual('3.0 M/s');
    });

    it('formatDuration-pad-hms', 0, () => {
      expect(formatDuration(0)).assertEqual('00:00:00');
      expect(formatDuration(61)).assertEqual('00:01:01');
      expect(formatDuration(3661)).assertEqual('01:01:01');
      expect(formatDuration(86399)).assertEqual('23:59:59');
    });

    it('daysLeft-expiry', 0, () => {
      expect(daysLeft(0)).assertEqual(-1);
      const now = Math.floor(Date.now() / 1000);
      expect(daysLeft(now + 86400)).assertEqual(1);
      expect(daysLeft(now)).assertEqual(0);
    });
  });
}
