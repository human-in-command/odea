
import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  isQuotaWindowReset,
  levelTier,
  mainScope,
  ribbonGroupSummary,
  shownWindows,
} from '../../../web/js/plans/plan-metering.js';

const NOW = Date.parse('2026-12-15T20:00:00Z');

const activeWeek = { scope: '', window: 'week', utilization: 85, level: 'warn', measured_at: '2026-12-15T19:30:00Z', resets_at: '2026-12-20T09:00:00Z' };
// Distinct scope: same-scope pairs would be deduplicated by measureLast before shownWindows filters.
const expiredWeek = { scope: 'claude-gpt', window: 'week', utilization: 100, level: 'blocked', measured_at: '2026-12-15T15:00:00Z', resets_at: '2026-12-14T08:47:00Z' };
const noResetDay = { scope: '', window: 'day', utilization: 40, measured_at: '2026-12-15T19:30:00Z' };

const account = { provider: 'xai', quotas: [activeWeek, expiredWeek, noResetDay] };

test('isQuotaWindowReset detects elapsed resets only', () => {
  assert.equal(isQuotaWindowReset(expiredWeek, NOW), true);
  assert.equal(isQuotaWindowReset(activeWeek, NOW), false);
  assert.equal(isQuotaWindowReset(noResetDay, NOW), false);
  assert.equal(isQuotaWindowReset(expiredWeek, null), false);
  assert.equal(isQuotaWindowReset(null, NOW), false);
});

test('shownWindows drops elapsed-reset windows when now is given', () => {
  const { quotas, shown } = shownWindows([account], NOW);
  assert.equal(quotas.includes(expiredWeek), false);
  assert.equal(shown.includes(expiredWeek), false);
  assert.ok(quotas.includes(activeWeek));
  assert.ok(quotas.includes(noResetDay));
  // Backward compatibility: without now, every window is kept.
  const legacy = shownWindows([account]);
  assert.ok(legacy.quotas.includes(expiredWeek));
});

test('levelTier returns stale for an elapsed-reset window', () => {
  assert.equal(levelTier(expiredWeek, false, NOW), 'stale');
  assert.equal(levelTier(activeWeek, false, NOW), 'warn');
  assert.equal(levelTier(expiredWeek, false), 'blocked');
});

test('ribbonGroupSummary never counts a stale item towards saturation', () => {
  const availability = { available: true, excluded: false, reason: 'ready' };
  const items = [{ longPct: 100, longState: 'stale', availability }];
  const s = ribbonGroupSummary(items);
  assert.equal(s.measuredCount, 0);
  assert.equal(s.saturatedCount, 0);
  assert.notEqual(s.tier, 'blocked');

  const mixed = ribbonGroupSummary([{ longPct: 100, longState: 'stale', availability }, { longPct: 40, longState: 'warm', availability }]);
  assert.equal(mixed.measuredCount, 1);
  assert.equal(mixed.saturatedCount, 0);
  assert.notEqual(mixed.tier, 'blocked');
});

test('mainScope drops elapsed-reset windows when now is given', () => {
  const accWithExpiredPrimary = {
    provider: 'google',
    primary_scope: 'claude-gpt',
    quotas: [expiredWeek, { scope: 'gemini', window: 'week', utilization: 25, measured_at: '2026-12-15T19:30:00Z', resets_at: '2026-12-20T09:00:00Z' }],
  };
  assert.equal(mainScope([accWithExpiredPrimary], NOW), 'gemini');
  assert.equal(mainScope([{ ...accWithExpiredPrimary, quotas: [expiredWeek] }], NOW), '');
});
