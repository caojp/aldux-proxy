import localUnitTest from './LocalUnit.test';
import testFormat from './Format.test';
import testTunnel from './Tunnel.test';
import testAppStore from './AppStore.test';

export default function testsuite() {
  localUnitTest();
  testFormat();
  testTunnel();
  testAppStore();
}
