import assert from 'node:assert/strict';
import { test } from 'node:test';

import { accountArbitrationMode, arbitrationModeSteps } from '../../../web/js/plans/account-quota-pure.ts';
import { isManualOnlyProvider } from '../../../web/js/plans/plan-metering-ribbon-pure.ts';
import { levelMatrix } from '../../../web/js/plans/subscription-models-pure.ts';
import { resolveNextLaunchAccount } from '../../../web/js/subscriptions/subscriptions-view-pure.ts';

const subscription = { id: 1, provider: 'google', type: 'subscription', label: 'Plan' };
const apiKey = { id: 2, provider: 'google', type: 'api', label: 'Key', manual_only: true };
const autoKey = { ...apiKey, manual_only: false };

test('an API account moves between manual, auto and suspended like any other', () => {
  assert.equal(accountArbitrationMode(apiKey), 'manual');
  assert.equal(accountArbitrationMode(autoKey), 'auto');
  assert.equal(accountArbitrationMode({ ...autoKey, suspended: true }), 'suspended');
  assert.deepEqual(arbitrationModeSteps(apiKey, 'auto'), [{ kind: 'manual_only', body: { manual_only: false } }]);
  assert.deepEqual(arbitrationModeSteps(autoKey, 'manual'), [{ kind: 'manual_only', body: { manual_only: true } }]);
  assert.deepEqual(arbitrationModeSteps(autoKey, 'suspended'), [{ kind: 'suspended', body: { suspended: true } }]);
  assert.deepEqual(arbitrationModeSteps({ ...apiKey, suspended: true }, 'auto'),
    [{ kind: 'suspended', body: { suspended: false } }, { kind: 'manual_only', body: { manual_only: false } }]);
  assert.equal(isManualOnlyProvider([apiKey]), true);
  assert.equal(isManualOnlyProvider([autoKey]), false);
});

test('an unmeasured API account that has not opted out follows its manual mark', () => {
  const free = { ...autoKey, billing_tier: 'free', filling_known: false, quotas: [], auto_pick: true };
  assert.equal(accountArbitrationMode(free), 'auto');
  assert.deepEqual(arbitrationModeSteps(free, 'manual'), [{ kind: 'manual_only', body: { manual_only: true } }]);
});

test('an API account has its column in the level matrix', () => {
  const models = [{ provider: 'google', tool: 'gemini', model: 'm', effort: '', rank: 10, default_rank: 10,
    current: true, serves_ranks: [10] }];
  assert.deepEqual(levelMatrix([subscription, apiKey], models).columns.map((c) => c.id), [1, 2]);
});

test('a next launch named by provider alone can designate an API account', () => {
  const view = { next_launch: { provider: 'google' } };
  assert.equal(resolveNextLaunchAccount([autoKey, subscription], view).id, 2);
});
