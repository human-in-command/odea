import assert from 'node:assert/strict';
import { test } from 'node:test';

import { isManualOnlyProvider } from '../../../web/js/plans/plan-metering-ribbon-pure.ts';
import { levelMatrix } from '../../../web/js/plans/subscription-models-pure.ts';
import { resolveNextLaunchAccount } from '../../../web/js/subscriptions/subscriptions-view-pure.ts';

const subscription = { id: 1, provider: 'google', type: 'subscription', label: 'Plan' };
const apiKey = { id: 2, provider: 'google', type: 'api', label: 'Key', manual_only: true };
const autoKey = { ...apiKey, manual_only: false };

test('an API account in Manual is a manual-only provider', () => {
  assert.equal(isManualOnlyProvider([apiKey]), true);
  assert.equal(isManualOnlyProvider([autoKey]), false);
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
