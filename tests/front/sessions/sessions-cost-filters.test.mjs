
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL('../../../web/js/sessions/sessions-usage-pure.ts', import.meta.url)));
const S = await import(fileURLToPath(new URL('../../../web/js/sessions/sessions-pure.ts', import.meta.url)));
const B = await import(fileURLToPath(new URL('../../../web/js/sessions/sessions-board-pure.ts', import.meta.url)));
const I18N = await import(fileURLToPath(new URL('../../../web/js/i18n/i18n-pure.ts', import.meta.url)));

const h24 = 3600e3;
const now = Date.parse('2026-12-15T12:00:00Z');
const iso = (ms) => new Date(now - ms).toISOString();
const ses = (id, extra) => ({ id, role: `s${id}`, code: `c${id}`, machine: 'host-a', state: 'listening',
  started_at: iso(10 * h24), last_seen_at: iso(2 * h24), ended_at: null, model: 'glm-5.3', ...extra });

test('sessionUsageTokens: the served total first, else the sum of the four counters', () => {
  assert.equal(P.sessionUsageTokens(ses(1, { usage: { tokens: 42 } })), 42);
  assert.equal(P.sessionUsageTokens(ses(1, { usage: { input: 10, output: 4, cache_read: 20, cache_write: 8 } })), 42);
});

test('sessionUsageTokens: null without usage or without any counter', () => {
  assert.equal(P.sessionUsageTokens(ses(1)), null);
  assert.equal(P.sessionUsageTokens(ses(1, { usage: {} })), null);
  assert.equal(P.sessionUsageTokens(null), null);
});

test('sessionEstimatedCost: reads finite usage.estimated_cost_usd from the server', () => {
  assert.equal(P.sessionEstimatedCost(ses(1, { usage: { input: 2e6, estimated_cost_usd: 11.1 } })), 11.1);
  assert.equal(P.sessionEstimatedCost(ses(1, { billing_tier: 'free', usage: { input: 1e6, estimated_cost_usd: 0 } })), 0);
});

test('sessionEstimatedCost: null when usage, field, or finite number is missing', () => {
  assert.equal(P.sessionEstimatedCost(ses(1)), null);
  assert.equal(P.sessionEstimatedCost(ses(1, { usage: { input: 1e6 } })), null);
  assert.equal(P.sessionEstimatedCost(ses(1, { usage: { input: 1e6, estimated_cost_usd: null } })), null);
  assert.equal(P.sessionEstimatedCost(ses(1, { usage: { input: 1e6, estimated_cost_usd: Number.NaN } })), null);
  assert.equal(P.sessionEstimatedCost(ses(1, { usage: { input: 1e6, estimated_cost_usd: Number.POSITIVE_INFINITY } })), null);
  assert.equal(P.sessionEstimatedCost(ses(1, { usage: { input: 1e6, estimated_cost_usd: '4.2' } })), null);
});

test('usageCostText: 0 formats as "$0", a cost as "~$4.20", null stays null', () => {
  assert.equal(P.usageCostText(0), '$0');
  assert.equal(P.usageCostText(4.2), '~$4.20');
  assert.equal(P.usageCostText(null), null);
});

test('a free account shows "$0", is ordered under the paid ones and above the unmeasured', () => {
  assert.equal(
    P.sessionUsageText(ses(1, { model: 'muse-ember-1.1-free', billing_tier: 'free', usage: { input: 1e6, estimated_cost_usd: 0 } })),
    '1.0 M · $0',
  );
  const l = [
    ses(1, { usage: { input: 1e6, estimated_cost_usd: null } }),
    ses(2, { model: 'x-free', billing_tier: 'free', usage: { input: 1e6, estimated_cost_usd: 0 } }),
    ses(3, { usage: { input: 8e6, output: 2e6, estimated_cost_usd: 19.6 } }),
  ];
  assert.deepEqual(B.orderBoard(null, l, 'project', 'cost').ids, [3, 2, 1]);
});

test('sessionAccountKey: the account label first, else the provider, else empty', () => {
  assert.equal(P.sessionAccountKey(ses(1, { account_label: 'Personal', provider: 'z-ai' })), 'Personal');
  assert.equal(P.sessionAccountKey(ses(1, { provider: 'z-ai' })), 'z-ai');
  assert.equal(P.sessionAccountKey(ses(1)), '');
});

const KEYS = ['ss.sort_cost', 'ss.col_usage', 'sb.usage_24h', 'ss.usage_tip'];

test('every new key exists in FR and EN with the same interpolation variables', () => {
  const vars = (t) => [...String(t).matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort().join(',');
  for (const key of KEYS) {
    const fr = I18N.translate('fr', key, {});
    const en = I18N.translate('en', key, {});
    assert.notEqual(fr, key, `missing FR key ${key}`);
    assert.notEqual(en, key, `missing EN key ${key}`);
    assert.equal(vars(fr), vars(en), `variable mismatch on ${key}`);
  }
});

test('the orphan "all" period key is gone from both dictionaries', () => {
  assert.equal(I18N.translate('fr', 'ss.period_all', {}), 'ss.period_all');
  assert.equal(I18N.translate('en', 'ss.period_all', {}), 'ss.period_all');
});

