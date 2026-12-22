import test from 'node:test';
import assert from 'node:assert/strict';
import { toolQuota } from '../../../web/js/machines/machines-tools-pure.js';

test('a window of unknown share is never shown as 0 %', () => {
  const account = (quotas) => [{ machines: [{ machine: 'm', tools: ['t'], state: 'confirmed' }], quotas }];
  assert.equal(toolQuota(account([{ window: 'week', utilization: null }]), 't', 'm'), null);
  const mixed = toolQuota(account([{ window: 'week', utilization: null }, { window: '5h', utilization: 12 }]), 't', 'm');
  assert.ok(mixed.texte.includes('12'));
  assert.ok(!/(^|\D)0\s%/.test(mixed.texte));
});
