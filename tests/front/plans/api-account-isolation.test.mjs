import assert from 'node:assert/strict';
import { test } from 'node:test';

import { accountArbitrationMode, arbitrationModeSteps } from '../../../web/js/plans/account-quota-pure.ts';
import { isManualOnlyProvider } from '../../../web/js/plans/plan-metering-ribbon-pure.ts';
import { levelMatrix } from '../../../web/js/plans/subscription-models-pure.ts';
import { resolveNextLaunchAccount } from '../../../web/js/subscriptions/subscriptions-view-pure.ts';

const subscription = { id: 1, provider: 'google', type: 'subscription', label: 'Plan' };
const apiKey = { id: 2, provider: 'google', type: 'api', label: 'Key' };

test('an API account is explicit-only: manual, never switched to auto', () => {
  assert.equal(accountArbitrationMode(apiKey), 'manual');
  assert.equal(accountArbitrationMode({ ...apiKey, suspended: true }), 'suspended');
  assert.deepEqual(arbitrationModeSteps(apiKey, 'auto'), []);
  assert.deepEqual(arbitrationModeSteps({ ...apiKey, suspended: true }, 'auto'), []);
  assert.deepEqual(arbitrationModeSteps({ ...apiKey, suspended: true }, 'manual'),
    [{ kind: 'suspended', body: { suspended: false } }]);
  assert.equal(isManualOnlyProvider([apiKey]), true);
  assert.equal(isManualOnlyProvider([subscription]), false);
});

test('an API account has no column in the level matrix', () => {
  const models = [{ provider: 'google', tool: 'gemini', model: 'm', effort: '', rank: 10, default_rank: 10,
    current: true, serves_ranks: [10] }];
  assert.deepEqual(levelMatrix([subscription, apiKey], models).columns.map((c) => c.id), [1]);
  assert.deepEqual(levelMatrix([apiKey], models).columns, []);
});

test('a next launch named by provider alone never designates an API account', () => {
  const view = { next_launch: { provider: 'google' } };
  assert.equal(resolveNextLaunchAccount([apiKey, subscription], view).id, 1);
});
