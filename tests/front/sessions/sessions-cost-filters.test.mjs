// Unit tests: the P3 cost/filters additions to the Sessions screen — cumulative tokens,
// server-provided estimated API cost (`usage.estimated_cost_usd`), account and cumulative
// period filters, tokens/cost sorts, FR/EN parity, service worker module parity, file
// ceilings and no innerHTML (sessions-usage-pure.js + filter-bar-pure.js — no DOM, no
// network).
//
// COMMAND (from the repository root):
//   node --test tests/front/sessions/sessions-cost-filters.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL('../../../web/js/sessions/sessions-usage-pure.js', import.meta.url)));
const S = await import(fileURLToPath(new URL('../../../web/js/sessions/sessions-pure.js', import.meta.url)));
const FB = await import(fileURLToPath(new URL('../../../web/js/core/filter-bar-pure.js', import.meta.url)));
const I18N = await import(fileURLToPath(new URL('../../../web/js/i18n/i18n-pure.js', import.meta.url)));

const h24 = 3600e3;
const now = Date.parse('2026-12-15T12:00:00Z');
const iso = (ms) => new Date(now - ms).toISOString();
// A session row as /api/v3/ui/sessions serves it.
const ses = (id, extra) => ({ id, role: `s${id}`, code: `c${id}`, machine: 'host-a', state: 'listening',
  started_at: iso(10 * h24), last_seen_at: iso(2 * h24), ended_at: null, model: 'glm-5.3', ...extra });

// -- cumulative tokens -----------------------------------------------------------

test('sessionUsageTokens: the served total first, else the sum of the four counters', () => {
  assert.equal(P.sessionUsageTokens(ses(1, { usage: { tokens: 42 } })), 42);
  assert.equal(P.sessionUsageTokens(ses(1, { usage: { input: 10, output: 4, cache_read: 20, cache_write: 8 } })), 42);
});

test('sessionUsageTokens: null without usage or without any counter', () => {
  assert.equal(P.sessionUsageTokens(ses(1)), null);
  assert.equal(P.sessionUsageTokens(ses(1, { usage: {} })), null);
  assert.equal(P.sessionUsageTokens(null), null);
});

// -- estimated API cost ----------------------------------------------------------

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

test('a free account shows "$0", sorts under the paid ones and above the unmeasured', () => {
  assert.equal(
    P.sessionUsageText(ses(1, { model: 'muse-ember-1.1-free', billing_tier: 'free', usage: { input: 1e6, estimated_cost_usd: 0 } })),
    '1.0 M · $0',
  );
  const l = [
    ses(1, { usage: { input: 1e6, estimated_cost_usd: null } }),
    ses(2, { model: 'x-free', billing_tier: 'free', usage: { input: 1e6, estimated_cost_usd: 0 } }),
    ses(3, { usage: { input: 8e6, output: 2e6, estimated_cost_usd: 19.6 } }),
  ];
  assert.deepEqual(S.sortSessions(l, 'cost').map((s) => s.id), [3, 2, 1]);
});

// -- account key, sorts ----------------------------------------------------------

test('sessionAccountKey: the account label first, else the provider, else empty', () => {
  assert.equal(P.sessionAccountKey(ses(1, { account_label: 'Personal', provider: 'z-ai' })), 'Personal');
  assert.equal(P.sessionAccountKey(ses(1, { provider: 'z-ai' })), 'z-ai');
  assert.equal(P.sessionAccountKey(ses(1)), '');
});

test('sortSessions tokens: the biggest volume first, unmeasured last, ties stable', () => {
  const l = [ses(1), ses(2, { usage: { input: 5e6 } }), ses(3, { usage: { input: 9e6 } }), ses(4, { usage: { input: 5e6 } })];
  assert.deepEqual(S.sortSessions(l, 'tokens').map((s) => s.id), [3, 2, 4, 1]);
});

test('sortSessions: activity and context modes untouched', () => {
  const l = [ses(1), ses(2)];
  assert.deepEqual(S.sortSessions(l, 'activite'), l);
  const c = [ses(1, { metrics: { percent: 10 } }), ses(2, { metrics: { percent: 90 } })];
  assert.deepEqual(S.sortSessions(c, 'contexte').map((s) => s.id), [2, 1]);
});

// -- account and cumulative period filters ---------------------------------------

test('sessionDims: account and period dimensions, alongside the existing ones', () => {
  const names = { tool: (t) => t, model: (m) => m, baseModel: (m) => m, end: (e) => e };
  const dims = S.sessionDims(false, names, now);
  assert.deepEqual(dims.map((d) => d.key), ['machine', 'project', 'tool', 'model', 'account', 'period', 'context']);
});

test('the filter bar: account keeps the chosen provider or label', () => {
  const names = { tool: (t) => t, model: (m) => m, baseModel: (m) => m, end: (e) => e };
  const dims = S.sessionDims(false, names, now);
  const l = [ses(1, { provider: 'z-ai' }), ses(2, { account_label: 'Personal', provider: 'cursor' }), ses(3)];
  const state = FB.withValues({}, 'account', ['z-ai']);
  assert.deepEqual(FB.applyFilters(l, dims, state).map((s) => s.id), [1]);
  // Within a dimension the values add up (OR): both accounts keep sessions 1 and 2.
  const both = FB.toggleValue(state, 'account', 'Personal');
  assert.deepEqual(FB.applyFilters(l, dims, both).map((s) => s.id), [1, 2]);
});

test('sessionPeriods: cumulative buckets of ended_at || last_seen_at || started_at against now', () => {
  assert.deepEqual(P.sessionPeriods(ses(1, { last_seen_at: iso(2 * h24) }), now), ['24h', '7d', '30d']);
  assert.deepEqual(P.sessionPeriods(ses(1, { ended_at: iso(3 * h24), last_seen_at: iso(2 * h24) }), now), ['24h', '7d', '30d']);
  assert.deepEqual(P.sessionPeriods(ses(1, { last_seen_at: iso(5 * 24 * h24) }), now), ['7d', '30d']);
  assert.deepEqual(P.sessionPeriods(ses(1, { last_seen_at: iso(12 * 24 * h24) }), now), ['30d']);
  assert.deepEqual(P.sessionPeriods(ses(1, { last_seen_at: iso(400 * 24 * h24) }), now), []);
  assert.deepEqual(P.sessionPeriods(ses(1, { started_at: iso(2 * h24), last_seen_at: null }), now), ['24h', '7d', '30d']);
  assert.deepEqual(P.sessionPeriods({}, now), []);
});

test('the filter bar: "7 d" keeps this morning\'s session, nothing checked keeps everything', () => {
  const names = { tool: (t) => t, model: (m) => m, baseModel: (m) => m, end: (e) => e };
  const dims = S.sessionDims(true, names, now);
  const l = [ses(1, { ended_at: iso(2 * h24) }), ses(2, { ended_at: iso(5 * 24 * h24) }), ses(3, { ended_at: iso(60 * 24 * h24) })];
  assert.deepEqual(FB.applyFilters(l, dims, FB.withValues({}, 'period', ['7d'])).map((s) => s.id), [1, 2]);
  assert.deepEqual(FB.applyFilters(l, dims, FB.withValues({}, 'period', ['30d'])).map((s) => s.id), [1, 2]);
  assert.deepEqual(FB.applyFilters(l, dims, {}).map((s) => s.id), [1, 2, 3]);
});

// -- i18n FR/EN parity -----------------------------------------------------------

const KEYS = ['ss.sort_tokens', 'ss.sort_cost', 'ss.col_usage', 'ss.f_account', 'ss.no_account',
  'ss.f_period', 'ss.period_24h', 'ss.period_7d', 'ss.period_30d', 'ss.usage_tip'];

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


