import { test } from 'node:test';
import assert from 'node:assert/strict';

import { buildUsageModelsTable, buildUsageModelsUrl } from '../../../web/js/usage/usage-models-pure.js';

const row = {
  level: 'standard', model: 'm-a', billing_tier: 'paid', tool_account_id: 1, account_label: 'Claude',
  provider: 'anthropic', window: '7d', scope: '', launches: 6, enough: true, median_share_pct: 3.5,
  median_margin_pct: 0.4, measure_count: 6, median_requests: 35, median_duration_s: 210,
  average_handoffs: 0.5, ran_out: 1, incidents: 0,
};
const response = { since: '', until: '', min_launches: 5, paid: [row], unshared: [], unknown_share: 0, mixed_plans: 0 };

test('the route follows the period of the screen', () => {
  assert.equal(buildUsageModelsUrl({ window: '7d' }), '/api/v3/ui/usage/models?window=7d');
  assert.equal(
    buildUsageModelsUrl({ window: 'custom', from: '2026-12-01T00:00:00Z', to: '2026-12-02T00:00:00Z' }),
    '/api/v3/ui/usage/models?from=2026-12-01T00%3A00%3A00Z&to=2026-12-02T00%3A00%3A00Z',
  );
});

test('a share is always shown with its margin, or not at all', () => {
  assert.equal(buildUsageModelsTable(response, 'en').rows[0].share, '~3.5 ± 0.4 pts (6 meas.)');
  assert.equal(buildUsageModelsTable(response, 'fr').rows[0].share, '~3,5 ± 0,4 pts (6 mes.)');
  const unknown = { ...response, paid: [{ ...row, median_margin_pct: null }] };
  assert.equal(buildUsageModelsTable(unknown, 'en').rows[0].share, 'margin unknown (6 meas.)');
});

test('a small sample shows its count and no median, free launches no share', () => {
  const few = {
    ...row, launches: 2, enough: false, median_share_pct: null, median_margin_pct: null,
    median_requests: null, median_duration_s: null, average_handoffs: null,
  };
  const free = { ...row, billing_tier: 'free', tool_account_id: null, window: null, median_share_pct: null };
  const table = buildUsageModelsTable({ ...response, paid: [few], unshared: [free], unknown_share: 2 }, 'en');
  assert.deepEqual(
    [table.rows[0].launches, table.rows[0].share, table.rows[0].requests, table.rows[0].duration, table.rows[0].handoffs],
    ['2', '—', '—', '—', '—'],
  );
  assert.equal(table.rows[1].share, 'outside quota');
  assert.equal(table.notes.length, 2);
});

test('nothing is shown without a response', () => {
  assert.equal(buildUsageModelsTable(null, 'en'), null);
});
