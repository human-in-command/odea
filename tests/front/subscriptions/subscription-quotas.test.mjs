
import assert from 'node:assert/strict';
import { test } from 'node:test';

import { isMultiQuota, levelSlotOf, quotaKeysOf, quotaRowsOf, windowsOfQuota } from '../../../web/js/plans/subscription-quotas-pure.ts';
import { levelMatrix, levelRows, chooseModel, restoreLevel } from '../../../web/js/plans/subscription-models-pure.ts';
import { accountHealthBadges, mergeQuotaTelemetry } from '../../../web/js/subscriptions/subscriptions-view-pure.ts';
import { setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.ts';

const NOW = Date.parse('2026-12-27T10:00:00Z');
const win = (quota_key, scope, window, utilization, extra = {}) => ({
  scope, window, quota_key, sublimit: '', unit: 'percent', utilization,
  resets_at: '2026-12-30T00:00:00Z', measured_at: '2026-12-27T09:00:00Z', ...extra,
});
const allow = (quota_key, state, extra = {}) => ({ quota_key, state, used_share: null, renews_at: '2026-12-30T00:00:00Z', retry_at: null, retry_attempt: 0, retry_reason: null, ...extra });

const GOOGLE = {
  id: 2, provider: 'google', billing_tier: 'free', label: 'Google',
  allowances: [allow('gemini', 'nearly_full', { used_share: 93 }), allow('claude-gpt', 'open', { used_share: 12 })],
  quotas: [win('gemini', 'gemini', 'week', 93), win('claude-gpt', 'claude-gpt', 'week', 12)],
};
const ANTHROPIC = {
  id: 1, provider: 'anthropic', billing_tier: 'paid', label: 'Claude',
  allowances: [allow('', 'open')],
  quotas: [win('', '', '5h', 40), win('', '', 'week', 20)],
};

const quotaTest = (name, fn) => test(name, async (t) => {
  setAppLanguage('en');
  try {
    return await fn(t);
  } finally {
    setAppLanguage('fr');
  }
});

quotaTest('a subscription with two named quotas lists both, in the server order, by name', () => {
  assert.equal(isMultiQuota(GOOGLE), true);
  assert.deepEqual(quotaKeysOf(GOOGLE), ['gemini', 'claude-gpt']);
  const rows = quotaRowsOf(GOOGLE, NOW);
  assert.deepEqual(rows.map((r) => [r.key, r.name, r.state]), [
    ['gemini', 'Gemini', 'nearly_full'],
    ['claude-gpt', 'Claude & GPT', 'open'],
  ]);
  assert.equal(rows[0].pct, 93);
  assert.equal(rows[1].pct, 12);
  assert.equal(rows[0].stateLabel, 'nearly full');
});

quotaTest('a single-quota subscription is not split: it keeps its one quota and all its windows', () => {
  assert.equal(isMultiQuota(ANTHROPIC), false);
  assert.deepEqual(quotaKeysOf(ANTHROPIC), ['']);
  assert.equal(windowsOfQuota(ANTHROPIC, '').length, 2);
  assert.equal(quotaRowsOf(ANTHROPIC, NOW).length, 1);
  assert.equal(isMultiQuota({ provider: 'x' }), false);
});

quotaTest('an unmeasured quota keeps its explanation, the others keep theirs', () => {
  const unmeasured = { ...GOOGLE, allowances: [allow('gemini', 'unmeasured'), allow('claude-gpt', 'open')], quotas: [] };
  const [gemini, claude] = quotaRowsOf(unmeasured, NOW);
  assert.equal(gemini.state, 'unmeasured');
  assert.equal(gemini.stateLabel, 'unmeasured');
  assert.equal(gemini.explanation, tp('forfaits.unmeasured_tip'));
  assert.equal(gemini.pct, null);
  assert.equal(claude.explanation, null);
  assert.equal(gemini.explanation.length > 0, true);
});

quotaTest('a paused quota shows its retry, not the other quota pause', () => {
  const paused = { ...GOOGLE, allowances: [allow('gemini', 'paused', { retry_at: '2026-12-28T08:00:00Z' }), allow('claude-gpt', 'open')] };
  const [gemini, claude] = quotaRowsOf(paused, NOW);
  assert.equal(gemini.state, 'paused');
  assert.equal(gemini.retryAt, '2026-12-28T08:00:00Z');
  assert.equal(claude.state, 'open');
  assert.equal(claude.retryAt, null);
});

quotaTest('two quotas with the same window pattern are not merged', () => {
  const rows = quotaRowsOf(GOOGLE, NOW);
  assert.equal(rows.length, 2);
  assert.deepEqual(rows.map((r) => r.pct), [93, 12]);
  assert.deepEqual(windowsOfQuota(GOOGLE, 'gemini').map((w) => w.quota_key), ['gemini']);
});

quotaTest('gauges come from the allowances: an expired common window and windows without a quota count for no quota', () => {
  const expiredCommon = win('', '', 'week', 68, { resets_at: '2026-12-20T00:00:00Z' });
  const withExpired = {
    ...GOOGLE,
    allowances: [allow('gemini', 'nearly_full', { used_share: 11, level: 'open' }), allow('claude-gpt', 'exhausted', { used_share: 100, level: 'blocked' })],
    quotas: [expiredCommon, win('gemini', 'gemini', 'week', 11), win('claude-gpt', 'claude-gpt', 'week', 100)],
  };
  const rows = quotaRowsOf(withExpired, NOW);
  assert.deepEqual(rows.map((r) => r.pct), [11, 100]);
  assert.deepEqual(rows.map((r) => r.tier), ['bas', 'haut']);
  assert.deepEqual(windowsOfQuota(withExpired, 'gemini').map((w) => w.utilization), [11]);
  assert.equal(rows[1].resetsAt, '2026-12-30T00:00:00Z');
});

quotaTest('the pool chip is not shown for a subscription with several quotas', () => {
  const pools = (c) => accountHealthBadges(c, NOW).filter((b) => b.kind === 'sec');
  assert.equal(pools(GOOGLE).length, 0);
});

quotaTest('a choice whose quota is restored hides the provider choice and falls back to Odea default', () => {
  const models = [
    { provider: 'google', tool: 'gemini', model: 'gemini-4-hydrogen', effort: '', rank: 10, default_rank: 10, current: true, serves_ranks: [10], quota_key: 'gemini' },
    { provider: 'google', tool: 'gemini', model: 'gemini-4-neon', effort: '', rank: 10, default_rank: 10, current: false, serves_ranks: [10], quota_key: 'claude-gpt' },
  ];
  const choices = [
    { tool: 'gemini', provider: 'google', quota_key: 'gemini', rank: 10, model_id: '', default: true },
    { tool: 'gemini', provider: 'google', quota_key: '', rank: 10, model_id: 'gemini-4-neon' },
  ];
  const mx = levelMatrix([GOOGLE], models, choices);
  assert.deepEqual(mx.rows[0].cells.map((c) => [c.model, c.own]), [['gemini-4-hydrogen', false], ['gemini-4-neon', true]]);
});

quotaTest('a quota choice written with no provider is not applied to a quota', () => {
  const models = [
    { provider: 'google', tool: 'gemini', model: 'gemini-4-hydrogen', effort: '', rank: 10, default_rank: 10, current: true, serves_ranks: [10], quota_key: 'gemini' },
    { provider: 'google', tool: 'gemini', model: 'gemini-4-neon', effort: '', rank: 10, default_rank: 10, current: false, serves_ranks: [10], quota_key: 'claude-gpt' },
  ];
  const mx = levelMatrix([GOOGLE], models, [{ tool: 'gemini', quota_key: 'gemini', rank: 10, model_id: 'gemini-4-neon' }]);
  assert.equal(mx.rows[0].cells[0].own, false);
});

quotaTest('the drawer levels of one quota list that quota\'s models only, read from its slots', () => {
  const models = [
    { provider: 'google', tool: 'gemini', model: 'gemini-4-hydrogen', effort: '', rank: 10, default_rank: 10, current: true, serves_ranks: [10], quota_key: 'gemini' },
    { provider: 'google', tool: 'gemini', model: 'gemini-4-neon', effort: '', rank: 10, default_rank: 10, current: false, serves_ranks: [10], quota_key: 'claude-gpt' },
  ];
  const slots = [{ account_id: 2, quota_key: 'claude-gpt', rank: 10, tool: 'gemini', model: 'gemini-4-neon', effort: '', source: 'choice' }];
  const r = levelRows(models, 'google', 'gemini', [], { key: 'claude-gpt', accountId: 2, slots });
  assert.deepEqual(r.options.map((o) => o.key), ['gemini|gemini-4-neon']);
  assert.deepEqual(r.rows.map((x) => [x.rank, x.current, x.own]), [[10, 'gemini|gemini-4-neon', true]]);
});

quotaTest('merging quota telemetry carries the allowances and the quota keys of matching windows', () => {
  const overview = [{ id: 2, provider: 'google', quotas: [{ scope: 'gemini', window: 'week', machine: '', utilization: 93 }] }];
  const telemetry = [{ id: 2, provider: 'google', allowances: GOOGLE.allowances,
    quotas: [{ scope: 'gemini', window: 'week', machine: '', quota_key: 'gemini', sublimit: '' }] }];
  const [merged] = mergeQuotaTelemetry(overview, telemetry);
  assert.equal(merged.allowances.length, 2);
  assert.equal(merged.quotas[0].quota_key, 'gemini');
  assert.deepEqual(quotaKeysOf(merged), ['gemini', 'claude-gpt']);
});

quotaTest('the level matrix has one column per named quota, each reading its own slot', () => {
  const models = [
    { provider: 'google', tool: 'gemini', model: 'gemini-4-hydrogen', effort: '', rank: 10, default_rank: 10, current: true, serves_ranks: [10], quota_key: 'gemini' },
    { provider: 'google', tool: 'gemini', model: 'gemini-4-neon', effort: '', rank: 20, default_rank: 20, current: true, serves_ranks: [20], quota_key: 'claude-gpt' },
  ];
  const slots = [
    { account_id: 2, quota_key: 'gemini', rank: 10, tool: 'gemini', model: 'gemini-4-hydrogen', effort: '', source: 'choice' },
    { account_id: 2, quota_key: 'claude-gpt', rank: 10, tool: 'gemini', model: 'gemini-4-hydrogen', effort: '', source: 'default' },
    { account_id: 2, quota_key: 'gemini', rank: 20, tool: null, model: null, effort: null, source: 'none' },
  ];
  const mx = levelMatrix([GOOGLE], models, [], slots);
  assert.deepEqual(mx.columns.map((c) => [c.label, c.quotaKey]), [['Google · Gemini', 'gemini'], ['Google · Claude & GPT', 'claude-gpt']]);
  const basic = mx.rows.find((r) => r.rank === 10).cells;
  assert.deepEqual(basic.map((c) => [c.text, c.own, c.empty]), [['Hydrogen 4', true, false], ['Hydrogen 4', false, false]]);
  const advanced = mx.rows.find((r) => r.rank === 20).cells;
  assert.equal(advanced[0].empty, true);
  assert.equal(levelSlotOf(slots, 2, 'claude-gpt', 20), null);
});

quotaTest('without slots, a single-quota matrix keeps its previous cells', () => {
  const mx = levelMatrix([{ id: 1, provider: 'anthropic', preferred_tool: 'claude-code' }], [], []);
  assert.equal(mx.columns.length, 1);
  assert.equal(mx.columns[0].quotaKey, '');
});

quotaTest('a choice is per quota: a choice on gemini does not touch claude-gpt, a restored default is no own choice', () => {
  const models = [
    { provider: 'google', tool: 'gemini', model: 'gemini-4-hydrogen', effort: '', rank: 10, default_rank: 10, current: true, serves_ranks: [10], quota_key: 'gemini' },
    { provider: 'google', tool: 'gemini', model: 'gemini-4-neon', effort: '', rank: 10, default_rank: 10, current: false, serves_ranks: [10], quota_key: 'claude-gpt' },
  ];
  const onGemini = [{ tool: 'gemini', provider: 'google', quota_key: 'gemini', rank: 10, model_id: 'gemini-4-neon' }];
  const cells = (choices) => levelMatrix([GOOGLE], models, choices).rows[0].cells.map((c) => [c.model, c.own]);
  assert.deepEqual(cells(onGemini), [['gemini-4-neon', true], ['gemini-4-hydrogen', false]]);
  const restored = [...onGemini.map((c) => ({ ...c, model_id: '', default: true }))];
  assert.deepEqual(cells(restored), [['gemini-4-hydrogen', false], ['gemini-4-hydrogen', false]]);
  const wholeProvider = [{ tool: 'gemini', provider: 'google', quota_key: '', rank: 10, model_id: 'gemini-4-neon' }];
  assert.deepEqual(cells(wholeProvider), [['gemini-4-neon', true], ['gemini-4-neon', true]]);
  assert.deepEqual(cells([...wholeProvider, ...onGemini]), [['gemini-4-neon', true], ['gemini-4-neon', true]]);
});

quotaTest('writes name their quota: a model sends its own quota, a cell with no model sends its quota, a restore names each quota', () => {
  const models = [
    { provider: 'google', tool: 'gemini', model: 'gemini-4-hydrogen', effort: '', rank: 10, default_rank: 10, current: true, serves_ranks: [10], quota_key: 'gemini' },
    { provider: 'google', tool: 'gemini', model: 'gemini-4-neon', effort: '', rank: 10, default_rank: 10, current: false, serves_ranks: [10], quota_key: 'claude-gpt' },
  ];
  assert.deepEqual(chooseModel(models, 'google', 10, 'gemini|gemini-4-neon', 'gemini'),
    [{ tool: 'gemini', provider: 'google', rank: 10, model_id: 'gemini-4-neon', quota_key: 'claude-gpt' }]);
  assert.deepEqual(chooseModel(models, 'google', 10, '', 'gemini', 'gemini'),
    [{ tool: 'gemini', provider: 'google', rank: 10, model_id: '', quota_key: 'gemini' }]);
  assert.deepEqual(restoreLevel(models, 'google', 10, 'gemini'),
    [{ tool: 'gemini', provider: 'google', rank: 10, model_id: null, quota_key: 'gemini' },
      { tool: 'gemini', provider: 'google', rank: 10, model_id: null, quota_key: 'claude-gpt' }]);
  assert.deepEqual(restoreLevel(models, 'google', 10, 'gemini', 'claude-gpt'),
    [{ tool: 'gemini', provider: 'google', rank: 10, model_id: null, quota_key: 'claude-gpt' }]);
});

quotaTest('a single-quota provider keeps today\'s write body, with no quota_key', () => {
  const models = [
    { provider: 'anthropic', tool: 'claude-code', model: 'claude-opus-5-5', effort: 'medium', rank: 20, default_rank: 30, current: true, serves_ranks: [20, 30] },
  ];
  assert.deepEqual(chooseModel(models, 'anthropic', 20, 'claude-code|claude-opus-5-5', 'claude-code'),
    [{ tool: 'claude-code', provider: 'anthropic', rank: 20, model_id: 'claude-opus-5-5' }]);
  assert.deepEqual(restoreLevel(models, 'anthropic', 20, 'claude-code'),
    [{ tool: 'claude-code', provider: 'anthropic', rank: 20, model_id: null }]);
  assert.equal('quota_key' in chooseModel(models, 'anthropic', 20, '', 'claude-code')[0], false);
});

quotaTest('a level cleared by a choice keeps own: true in missing, while an unconfigured level keeps own: false', () => {
  const models = [
    { provider: 'google', tool: 'gemini', model: 'gemini-4-hydrogen', effort: '', rank: 10, default_rank: 10, current: true, serves_ranks: [10], quota_key: 'gemini' },
  ];
  const slots = [
    { account_id: 2, quota_key: 'gemini', rank: 10, tool: 'gemini', model: 'gemini-4-hydrogen', effort: '', source: 'default' },
    { account_id: 2, quota_key: 'gemini', rank: 30, tool: 'gemini', model: null, effort: null, source: 'choice' },
    { account_id: 2, quota_key: 'gemini', rank: 40, tool: null, model: null, effort: null, source: 'none' },
  ];
  const r = levelRows(models, 'google', 'gemini', [], { key: 'gemini', accountId: 2, slots });
  assert.deepEqual(r.rows.map((x) => [x.rank, x.own]), [[10, false]]);
  assert.deepEqual(r.missing.filter((x) => x.rank >= 30).map((x) => [x.rank, x.own]), [[30, true], [40, false], [50, false]]);
});
