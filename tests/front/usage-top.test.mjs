// Tests for Usage screen lot 2 (#1380): top summary, quotas, handoffs & standby,
// and long-conversation cost (pure view-models + slot contract).

import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  buildContextCostModel,
  buildHandoffsModel,
  buildHeadlineModel,
  buildSubscriptionsModel,
  formatAvgCallCost,
  formatDurationSeconds,
  hasUsageTopData,
} from '../../web/js/usage-top-pure.js';

const NOW_MS = Date.parse('2026-12-20T12:50:00Z');
const SINCE = '2026-12-19T12:50:00Z';
const UNTIL = '2026-12-20T12:50:00Z';

function baseMeasures(overrides = {}) {
  return {
    calls: 18420,
    calls_partial: false,
    input: 45000000,
    input_partial: false,
    cache_write: 12000000,
    cache_write_partial: false,
    cache_read: 2760000000,
    cache_read_partial: false,
    output: 9430000,
    output_partial: false,
    total_input: 57000000,
    total_input_partial: false,
    ...overrides,
  };
}

test('hasUsageTopData returns false when optional lot 1 fields are absent', () => {
  assert.equal(hasUsageTopData(null), false);
  assert.equal(hasUsageTopData(/** @type {any} */ ({ window: '24h', sessions: [] })), false);
  assert.equal(hasUsageTopData(/** @type {any} */ ({ headline: { case: 'holds', since: SINCE, until: UNTIL } })), true);
});

test('buildHeadlineModel formats all four closed-list cases in FR and EN without guessing', () => {
  const base = {
    since: SINCE,
    until: UNTIL,
    primary_account_id: 1,
    primary_account_label: 'Acct-Alpha',
    primary_scope: 'week',
    primary_window: '7d',
    resets_at: '2026-12-20T13:37:00Z',
    full_at: '2026-12-21T08:00:00Z',
    affected_count: 2,
    sessions: 42,
    measures: baseMeasures({ calls: null, calls_partial: true }),
    paid_calls: 1400,
    paid_calls_partial: false,
    free_calls: 300,
    free_calls_partial: false,
    local_calls: null,
    local_calls_partial: false,
    paid_share_pct: 82,
    free_share_pct: 18,
    local_share_pct: null,
    handoffs_succeeded: 71,
    handoffs_total: 72,
    wakes_count: 17,
  };

  const exhFr = buildHeadlineModel({ ...base, case: 'exhausted' }, NOW_MS, 'fr');
  assert.ok(exhFr);
  assert.equal(exhFr.tone, 'bad');
  assert.match(exhFr.title, /Acct-Alpha est épuisé jusqu’à/);
  assert.match(exhFr.meta, /^inconnu · 42 sessions$/);

  const partialFr = buildHeadlineModel({
    ...base,
    case: 'holds',
    measures: baseMeasures({ calls: 1500, calls_partial: true }),
    paid_calls: 1200,
    paid_calls_partial: true,
    paid_share_pct: null,
    free_share_pct: null,
    local_share_pct: null,
  }, NOW_MS, 'fr');
  assert.ok(partialFr);
  assert.match(partialFr.meta, /1\s?500 appels \(partiel\)/);
  assert.match(partialFr.facts.find((f) => f.key === 'paid')?.value || '', /1\s?200 appels \(partiel\)/);
  assert.equal(partialFr.facts.find((f) => f.key === 'paid')?.sub, 'inconnu');
  assert.equal(exhFr.facts.find((f) => f.key === 'local')?.value, 'inconnu');
  assert.equal(exhFr.facts.find((f) => f.key === 'handoffs')?.value, '71 / 72');
  assert.equal(exhFr.facts.find((f) => f.key === 'handoffs')?.sub, '17 réveils');

  const exhEn = buildHeadlineModel({ ...base, case: 'exhausted' }, NOW_MS, 'en');
  assert.ok(exhEn);
  assert.match(exhEn.title, /Acct-Alpha is exhausted until/);
  assert.equal(exhEn.facts.find((f) => f.key === 'local')?.value, 'unknown');

  const runsOutEn = buildHeadlineModel({ ...base, case: 'runs_out', affected_count: 1 }, NOW_MS, 'en');
  assert.ok(runsOutEn);
  assert.equal(runsOutEn.tone, 'warn');
  assert.match(runsOutEn.title, /will likely run out before reset/);
  assert.equal(runsOutEn.extraAffected, null);

  const holdsFr = buildHeadlineModel({ ...base, case: 'holds', affected_count: 0 }, NOW_MS, 'fr');
  assert.ok(holdsFr);
  assert.equal(holdsFr.tone, 'calm');
  assert.match(holdsFr.title, /Tous les abonnements tiennent/);

  const insuffEn = buildHeadlineModel(/** @type {any} */ ({
    ...base,
    case: 'insufficient',
    affected_count: 0,
    handoffs_succeeded: null,
    handoffs_total: null,
    wakes_count: null,
  }), NOW_MS, 'en');
  assert.ok(insuffEn);
  assert.equal(insuffEn.tone, 'neutral');
  assert.match(insuffEn.title, /Not enough measurements/);
  assert.equal(insuffEn.facts.find((f) => f.key === 'handoffs')?.value, 'unknown');
  assert.equal(insuffEn.facts.find((f) => f.key === 'handoffs')?.sub, 'unknown');
});

test('buildSubscriptionsModel shows exhausted (never full) and includes zero-call free/local rows', () => {
  const modelFr = buildSubscriptionsModel({
    since: SINCE,
    until: UNTIL,
    paid: [
      {
        tool_account_id: 1,
        account_label: 'Acct-Paid-1',
        provider: 'provider-a',
        scope: 'week',
        window: '7d',
        utilization: 100,
        verdict: 'full',
        elapsed_pct: 64,
        resets_at: '2026-12-20T13:37:00Z',
        full_at: null,
        full_earliest: null,
        full_latest: null,
        recent_pace: null,
        usual_pace: null,
        reserve: { tokens: 1100000, calls: 4400, calls_measure: 'measured', consumed_pct: 100, previous_cycle: false },
        cache_duration_s: 3600,
      },
      {
        tool_account_id: 2,
        account_label: 'Acct-Paid-2',
        provider: 'provider-b',
        scope: 'month',
        window: '30d',
        utilization: 73,
        verdict: 'runs_out',
        elapsed_pct: 40,
        resets_at: '2027-01-17T00:00:00Z',
        full_at: '2026-12-24T12:00:00Z',
        full_earliest: '2026-12-24T06:00:00Z',
        full_latest: '2026-12-25T00:00:00Z',
        recent_pace: 2.1,
        usual_pace: 1.4,
        reserve: { tokens: 2200000, calls: null, calls_measure: 'not_reported', consumed_pct: 73, previous_cycle: true },
        cache_duration_s: null,
      },
    ],
    free: [
      {
        tool_account_id: 3,
        account_label: 'Acct-Free-Zero',
        provider: 'provider-free',
        billing_tier: 'free',
        sessions_24h: 0,
        calls_24h: 0,
        calls_measure_24h: 'measured',
        sessions_7d: 2,
        calls_7d: 18,
        calls_measure_7d: 'measured',
        active_seconds_7d: 400,
        last_activity_at: null,
        available: true,
      },
    ],
    local: [
      {
        tool_account_id: 4,
        account_label: 'Local-Node',
        provider: 'local-runner',
        billing_tier: 'local',
        sessions_24h: 0,
        calls_24h: null,
        calls_measure_24h: 'not_reported',
        sessions_7d: 5,
        calls_7d: 2046,
        calls_measure_7d: 'measured',
        active_seconds_7d: 18000,
        last_activity_at: '2026-12-19T11:48:00Z',
        available: true,
      },
    ],
  }, NOW_MS, 'fr');

  assert.ok(modelFr);
  assert.equal(modelFr.paid.length, 2);
  assert.match(modelFr.paid[0].verdictText, /Épuisé/);
  assert.doesNotMatch(modelFr.paid[0].verdictText, /Plein/);
  assert.equal(modelFr.paid[0].cacheText, '1 h');
  assert.equal(modelFr.paid[1].cacheText, 'inconnu');
  assert.match(modelFr.paid[1].reserveSub || '', /cycle préc\./);
  assert.equal(modelFr.free.length, 1);
  assert.match(modelFr.free[0].activity24h, /0 appel/);
  assert.equal(modelFr.local.length, 1);
  assert.match(modelFr.local[0].activity24h, /inconnu/);

  const modelEn = buildSubscriptionsModel({
    since: SINCE,
    until: UNTIL,
    paid: [{
      tool_account_id: 1,
      account_label: 'Acct-Paid-1',
      provider: 'provider-a',
      scope: 'week',
      window: '7d',
      utilization: 100,
      verdict: 'full',
      elapsed_pct: 64,
      resets_at: '2026-12-20T13:37:00Z',
      full_at: null,
      full_earliest: null,
      full_latest: null,
      recent_pace: null,
      usual_pace: null,
      reserve: null,
      cache_duration_s: null,
    }],
    free: [],
    local: [],
  }, NOW_MS, 'en');
  assert.ok(modelEn);
  assert.match(modelEn.paid[0].verdictText, /Exhausted/);
  assert.doesNotMatch(modelEn.paid[0].verdictText, /Full/);
});

test('buildHandoffsModel and buildContextCostModel format numbers and unknown values', () => {
  const ho = buildHandoffsModel({
    since: SINCE,
    until: UNTIL,
    succeeded: 71,
    failed: 1,
    median_duration_s: 45,
    by_cause: [
      { cause: 'context', succeeded: 52, failed: 1, median_duration_s: 45 },
      { cause: 'quota', succeeded: 10, failed: 0, median_duration_s: 2 },
      { cause: 'manual', succeeded: 9, failed: 0, median_duration_s: null },
    ],
    sleep: { hibernated: 20, woken: 17, wake_failed: 3, closed: 17 },
  }, 'en');

  assert.ok(ho);
  assert.equal(ho.causes.length, 3);
  assert.equal(ho.causes[0].ratio, '52 / 53');
  assert.equal(ho.causes[0].failedText, '1 failed');
  assert.equal(ho.causes[2].medianText, 'med. unknown');
  assert.equal(ho.sleepItems.length, 4);

  const cc = buildContextCostModel({
    since: SINCE,
    until: UNTIL,
    buckets: [
      { bucket: 'gt_300k', calls: 120, avg_cost_usd: 0.046 },
      { bucket: 'lt_100k', calls: 800, avg_cost_usd: 0.021 },
      { bucket: '200k_300k', calls: 210, avg_cost_usd: null },
    ],
  }, 'fr');

  assert.ok(cc);
  assert.deepEqual(cc.buckets.map((b) => b.bucket), ['lt_100k', '200k_300k', 'gt_300k']);
  assert.equal(cc.buckets[0].costText, '2,1 ¢');
  assert.equal(cc.buckets[1].costText, 'inconnu');
  assert.equal(cc.buckets[2].barPct, 100);
  assert.equal(formatDurationSeconds(125, 'fr'), '2 min');
  assert.equal(formatAvgCallCost(0.25, 'en'), '$0.25');
});

test('usage.js exports USAGE_EXPLORE_SLOT_ID and reserves #usage-explore-slot', () => {
  const src = readFileSync(new URL('../../web/js/usage.js', import.meta.url), 'utf8');
  assert.match(src, /export const USAGE_EXPLORE_SLOT_ID = 'usage-explore-slot'/);
  assert.match(src, /'data-usage-slot': 'explore'/);
  assert.match(src, /renderUsageTop\(topSlotEl, usage\)/);
});
