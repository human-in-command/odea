import assert from 'node:assert/strict';
import { afterEach, beforeEach, test } from 'node:test';

import { chooseLanguage } from '../../../web/js/i18n/i18n.ts';
import {
  buildProviderModel, providerLevels, providerSeries, scopeForecasts, windowAccount,
} from '../../../web/js/plans/plans-model-pure.ts';

const nowMs = Date.parse('2026-12-08T12:00:00Z');
const ago = (minutes) => new Date(nowMs - minutes * 60000).toISOString();
const ctx = {
  nowMs, name: 'Example', hist: null, forecast: null, usage: null, manualOnlyIds: new Set(),
  dueShort: (iso, now) => `${(Date.parse(iso) - now) / 60000}m`,
  windowTag: (window) => `tag:${window}`,
};
const week = { scope: 'main', window: 'week', utilization: 40, level: 'warm', measured_at: ago(1), resets_at: ago(-1440) };
const short = { scope: 'main', window: '5h', utilization: 90, level: 'warn', measured_at: ago(1), resets_at: ago(-60) };
const extra = { ...week, scope: 'extra', utilization: 99, level: 'blocked' };
const groups = [{ scope: 'extra', quotas: [extra] }, { scope: 'main', quotas: [short, week] }];
const account = { id: 1, provider: 'example', primary_scope: 'main', quotas: [extra, week, short] };

beforeEach(() => chooseLanguage('en'));
afterEach(() => chooseLanguage('fr'));

test('windowAccount prefers newer readings, then higher usage, within the requested scope', () => {
  const older = { ...week, measured_at: ago(5), utilization: 100 };
  const first = { id: 1, quotas: [older, extra] };
  const second = { id: 2, quotas: [week, short] };
  const accounts = [second, first];
  assert.deepEqual(windowAccount(accounts, 'week'), { compte: first, quota: extra });
  assert.deepEqual(windowAccount(accounts, 'week', ' Main '), { compte: second, quota: week });
  assert.equal(windowAccount(accounts, '5h', 'extra'), null);
  assert.equal(windowAccount(accounts, 'month'), null);
});

const forecast = { quotas: [
  { tool_account_id: 1, scope: 'main', window: 'week', forecast: { verdict: 'runs_out', full_at: ago(-120) } },
  { tool_account_id: 1, scope: 'main', window: '5h', forecast: { verdict: 'holds', points: [] } },
] };

test('scopeForecasts reports the more urgent verdict even at lower usage and skips silent scopes', () => {
  const entries = scopeForecasts(groups, [account], { ...ctx, forecast });
  assert.deepEqual(entries.map(({ scope, text, tone }) => ({ scope, text, tone })), [
    { scope: 'main', text: 'Full around 03:00 PM', tone: 'bad' },
  ]);
});

test('providerLevels puts the explicit primary pool first and keeps short tension off the headline', () => {
  const levels = providerLevels([account], ctx, account.quotas, groups, false);
  assert.deepEqual(levels.partition.primaryGroup, groups[1]);
  assert.deepEqual(levels.partition.secondaryPools, [groups[0]]);
  assert.deepEqual(levels.orderedGroups, [groups[1], groups[0]]);
  assert.equal(levels.longWindow, week);
  assert.equal(levels.longPct, 40);
  assert.equal(levels.longState, 'warm');
  assert.equal(levels.longResetShort, '1440m');
  assert.equal(levels.longWindowTag, 'tag:week');
  assert.equal(levels.shortWin, short);
  assert.equal(levels.shortPct, 90);
  assert.equal(levels.shortState, 'warn');
  assert.equal(levels.shortResetShort, '60m');
  assert.equal(levels.shortTension, true);
  const stale = providerLevels([account], ctx, account.quotas, groups, true);
  assert.equal(stale.shortTension, false);
  assert.equal(stale.longState, 'stale');
});

function reading(quota, minutes, utilization) {
  return { ...quota, tool_account_id: 1, measured_at: ago(minutes), utilization };
}

test('providerSeries shows short-window burn and forecasts only for usable readings', () => {
  const hist = { measurements: [reading(short, 1440, 10), reading(short, 60, 50),
    reading(short, 30, 65), reading(short, 1, 90)] };
  const context = { ...ctx, hist, forecast, usage: new Map([['example', [20, 0, 30]]]) };
  const levels = providerLevels([account], context, account.quotas, groups, false);
  const series = providerSeries([account], context, levels, false, 'example');
  assert.deepEqual(series.deltas, [[25, '30 min'], [40, '1 h'], [80, '24 h']]);
  assert.equal(series.tokens7d, 50);
  assert.equal(series.forecasts.length, 1);
  const stale = providerSeries([account], context, levels, true, 'example');
  assert.deepEqual(stale.deltas, []);
  assert.deepEqual(stale.forecasts, []);
});

test('providerSeries keeps separate weekly curves alongside the merged credit curve', () => {
  const hist = { measurements: [reading(week, 60, 30), reading(extra, 60, 75),
    reading(week, 1, 40), reading(extra, 1, 99)] };
  const levels = providerLevels([account], ctx, account.quotas, groups, false);
  const series = providerSeries([account], { ...ctx, hist }, levels, false, 'example');
  assert.equal(series.period, null);
  assert.equal(series.credit.at(-1), 24);
  assert.deepEqual(series.creditScopes.map(({ scope, points }) => [scope, points.at(-1)]),
    [['main', 10], ['extra', 24]]);
});

function singleSeries(quota, context, degrade = false) {
  const one = { ...account, quotas: [quota] };
  const levels = providerLevels([one], context, one.quotas, [{ scope: 'main', quotas: one.quotas }], degrade);
  return providerSeries([one], context, levels, degrade, one.provider);
}

for (const window of ['cycle', 'month']) {
  test(`providerSeries uses the billing period for ${window} rather than weekly history`, () => {
    const quota = { ...week, window };
    const hist = { measurements: [reading(quota, 60, 30), reading(quota, 1, 40)] };
    assert.equal(singleSeries(quota, { ...ctx, hist }).credit, null);
    const entry = { tool_account_id: 1, scope: 'main', window, starts_at: ago(480),
      readings: [[Date.parse(ago(420)) / 1000, 15]] };
    const series = singleSeries(quota, { ...ctx, hist, forecast: { quotas: [entry] } });
    assert.deepEqual(series.period, { days: 1, step: 4, points: [15, 25] });
    assert.deepEqual(series.credit, [15, 25]);
    assert.equal(series.creditScopes, null);
  });
}

for (const window of ['day', 'jour']) {
  test(`providerSeries shows today's requests instead of credit for ${window}`, () => {
    const quota = { ...week, window, unit: 'requests', limit: 200 };
    const hist = { measurements: [reading(quota, 800, 90), reading(quota, 1, 40)] };
    const series = singleSeries(quota, { ...ctx, hist });
    assert.deepEqual(series.dayRequests, { start: Date.parse('2026-12-08T00:00:00Z'), limit: 200,
      points: [{ t: nowMs - 60000, used: 80 }] });
    assert.equal(series.credit, null);
    assert.equal(singleSeries(quota, { ...ctx, hist }, true).dayRequests, null);
  });
}

test('buildProviderModel has no model without quotas', () => {
  assert.equal(buildProviderModel([{ id: 1, quotas: [] }], ctx), null);
});

test('buildProviderModel combines account metadata and binds the headline to the primary long window', () => {
  const first = { ...account, label: 'Work', billing_tier: 'free', suspended: true };
  const second = { id: 2, provider: 'example', provider_label: 'Home', plan: 'Basic', billing_tier: 'free', backup: true };
  const model = buildProviderModel([first, second], { ...ctx, manualOnlyIds: new Set([2]) });
  assert.equal(model.plan, 'Basic');
  assert.equal(model.fullLabel, 'Work + Home');
  assert.equal(model.billingTier, 'free');
  assert.equal(model.backup, true);
  assert.equal(model.manualOnly, true);
  assert.equal(model.suspended, false);
  assert.equal(buildProviderModel([first], ctx).suspended, true);
  assert.equal(model.secondaryCount, 1);
  assert.equal(model.binding, week);
  assert.equal(model.bindingPct, 40);
  assert.equal(model.longWindow, week);
  assert.equal(model.longPct, 40);
  assert.equal(model.shortWindow, short);
  assert.equal(model.shortPct, 90);
  assert.equal(model.shortTension, true);
});
