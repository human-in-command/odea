import test from 'node:test';
import assert from 'node:assert/strict';

import { toolConnectionStatus } from '../../../web/js/machines/machines-tools-pure.ts';

test('toolConnectionStatus reports not connected only when credentialMissing is true on active installation', () => {
  assert.equal(toolConnectionStatus(null), null);
  assert.equal(toolConnectionStatus({ credentialMissing: false }), null);
  assert.equal(toolConnectionStatus({ credentialMissing: true, etat: 'absent' }), null);
  assert.equal(toolConnectionStatus({ credentialMissing: true, etat: 'removed' }), null);

  const res = toolConnectionStatus({ credentialMissing: true, etat: 'confirmed' });
  assert.deepEqual(res, {
    notConnected: true,
    labelKey: 'machines.tool_not_connected',
    hintKey: 'machines.tool_connect_hint',
  });
});
