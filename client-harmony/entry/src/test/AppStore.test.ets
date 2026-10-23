import { describe, it, expect } from '@ohos/hypium';
import { AppStore } from '../main/ets/store/AppStore';
import { ThemeMode } from '../main/ets/theme/AppTheme';

export default function testAppStore() {
  describe('AppStoreState', () => {

    it('addLog-appends-entry', 0, () => {
      const before = AppStore.logs.length;
      AppStore.addLog('INFO', 'system', 'unit-test-sample');
      expect(AppStore.logs.length).assertEqual(before + 1);
      const last = AppStore.logs[AppStore.logs.length - 1];
      expect(last.message).assertEqual('unit-test-sample');
      expect(last.level).assertEqual('INFO');
      expect(last.category).assertEqual('system');
    });

    it('addLog-cap-500-evicts-oldest', 0, () => {
      AppStore.logs = [];
      for (let i = 0; i < 505; i++) {
        AppStore.addLog('DEBUG', 'system', 'log-' + i);
      }
      expect(AppStore.logs.length).assertEqual(500);
      expect(AppStore.logs[0].message).assertEqual('log-5');
      expect(AppStore.logs[499].message).assertEqual('log-504');
    });

    it('colors-dark-light-switch', 0, () => {
      AppStore.isDark = true;
      expect(AppStore.colors().appBg).assertEqual('#0F1115');
      AppStore.isDark = false;
      expect(AppStore.colors().appBg).assertEqual('#F5F6F8');
      AppStore.isDark = true;
    });
  });
}
