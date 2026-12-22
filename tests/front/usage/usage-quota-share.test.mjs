// Tests for Usage screen quota share & margin pure formatters (#1629).

import test from 'node:test';
import assert from 'node:assert/strict';
import {
  buildQuotaDetailModel,
  buildSessionQuotaModel,
  classifyQuotaCardState,
  formatGaugeDelta,
  formatQuotaShareText,
  formatSessionQuotaShare,
} from '../../../web/js/usage/usage-quota-share-pure.js';

function makeEstimate(overrides = {}) {
  return {
    tool_account_id: 1,
    account_label: 'Acct-A',
    provider: 'provider-a',
    scope: 'week',
    window: '7d',
    status: 'measured',
    gauge_delta_pct: 12,
    estimated_share_pct: 11.9,
    error_margin_pct: 4.2,
    gauge_step_pct: 1,
    measure_count: 12,
    gauge_readings: 12,
    session_measures: 12,
    unpriced_share: 0,
    unsplit_share: 0,
    ...overrides,
  };
}

test('formatQuotaShareText and classifyQuotaCardState handle closed card states in EN and FR', () => {
  // Paid estimated (>= 3 measurements)
  const measured = makeEstimate({ estimated_share_pct: 11.9, error_margin_pct: 4.2, measure_count: 12 });
  assert.equal(formatQuotaShareText(measured, 'en'), '~11.9 ± 4.2 pts (12 meas.)');
  assert.equal(formatQuotaShareText(measured, 'fr'), '~11,9 ± 4,2 pts (12 mes.)');
  assert.deepEqual(classifyQuotaCardState(measured, {}, 'en'), {
    state: 'measured',
    shareText: '~11.9 ± 4.2 pts (12 meas.)',
    marginExceedsShare: false,
    exhausted: false,
    idle: false,
    outsideQuota: false,
  });

  // Margin > share is a separate signal
  const highMargin = makeEstimate({ estimated_share_pct: 11.9, error_margin_pct: 16.2, measure_count: 44 });
  const highState = classifyQuotaCardState(highMargin, {}, 'fr');
  assert.equal(highState.state, 'measured');
  assert.equal(highState.marginExceedsShare, true);
  assert.equal(highState.shareText, '~11,9 ± 16,2 pts (44 mes.)');

  // Paid with fewer than 3 measurements (measured + error_margin_pct: null)
  const noMargin = makeEstimate({ estimated_share_pct: 8.4, error_margin_pct: null, measure_count: 2 });
  assert.equal(formatQuotaShareText(noMargin, 'en'), 'margin unknown (2 meas.)');
  assert.equal(formatQuotaShareText(noMargin, 'fr'), 'marge inconnue (2 mes.)');
  assert.equal(classifyQuotaCardState(noMargin, {}, 'en').state, 'no_margin');

  // Paid with no reading (insufficient_gauge / no_session_measures)
  const noGauge = makeEstimate({ status: 'insufficient_gauge', estimated_share_pct: null, error_margin_pct: null, measure_count: 0 });
  assert.equal(formatQuotaShareText(noGauge, 'en'), 'share unknown');
  assert.equal(formatQuotaShareText(noGauge, 'fr'), 'part inconnue');
  assert.equal(classifyQuotaCardState(noGauge, {}, 'en').state, 'no_reading');

  const noSess = makeEstimate({ status: 'no_session_measures', estimated_share_pct: null, error_margin_pct: null, measure_count: 0 });
  assert.equal(formatQuotaShareText(noSess, 'en'), 'share unknown');
  assert.equal(classifyQuotaCardState(noSess, {}, 'en').state, 'no_reading');

  // Paid exhausted or idle take priority over estimate/no_reading
  assert.equal(classifyQuotaCardState(null, { exhausted: true }, 'en').state, 'exhausted');
  assert.equal(classifyQuotaCardState(measured, { exhausted: true }, 'en').state, 'exhausted');
  assert.equal(classifyQuotaCardState(null, { idle: true }, 'en').state, 'idle');
  assert.equal(classifyQuotaCardState(noGauge, { idle: true }, 'en').state, 'idle');

  // Free and local subscriptions: outside quota
  assert.equal(formatQuotaShareText(null, 'en', { billingTier: 'free' }), 'outside quota');
  assert.equal(formatQuotaShareText(null, 'fr', { billingTier: 'local' }), 'hors quota');
  assert.equal(classifyQuotaCardState(null, { billingTier: 'free' }, 'en').state, 'outside_quota');
  assert.equal(classifyQuotaCardState(null, { billingTier: 'local' }, 'fr').outsideQuota, true);

  // Any other combination shows no number
  assert.equal(formatQuotaShareText(makeEstimate({ status: 'unexpected' }), 'en'), '');
});

test('formatGaugeDelta formats the 24 h gauge rise in EN and FR', () => {
  assert.equal(formatGaugeDelta(12, 'en'), '+12.0 pts gauge');
  assert.equal(formatGaugeDelta(12, 'fr'), '+12,0 pts jauge');
  assert.equal(formatGaugeDelta(1.1, 'en'), '+1.1 pts gauge');
  assert.equal(formatGaugeDelta(1.1, 'fr'), '+1,1 pts jauge');
  // no estimate at all: empty text, never "0 measured"
  assert.equal(formatGaugeDelta(null, 'en'), '');
  assert.equal(formatGaugeDelta(null, 'fr'), '');
  assert.equal(formatGaugeDelta(undefined, 'en'), '');
  assert.equal(formatGaugeDelta(undefined, 'fr'), '');
  // real zero measured on the server
  assert.equal(formatGaugeDelta(0, 'en'), '+0.0 pts gauge');
  assert.equal(formatGaugeDelta(0, 'fr'), '+0,0 pts jauge');
});

test('buildQuotaDetailModel builds closed detail lines in EN and FR, or null without estimate', () => {
  // No estimate: no model, no drawer, no guessed number (strict ground truth)
  assert.equal(buildQuotaDetailModel(null), null);
  assert.equal(buildQuotaDetailModel(undefined), null);

  const win = {
    tool_account_id: 1,
    account_label: 'Acct-A',
    provider: 'provider-a',
    scope: 'week',
    window: '7d',
    utilization: 42,
    verdict: 'holds',
    elapsed_pct: 50,
    resets_at: '2026-12-21T00:00:00Z',
    full_at: '2026-12-21T08:00:00Z',
    full_earliest: '2026-12-21T06:00:00Z',
    full_latest: '2026-12-21T10:00:00Z',
    recent_pace: null,
    usual_pace: null,
    reserve: { tokens: 1500000, calls: 40, calls_measure: 'measured', consumed_pct: 20, previous_cycle: false },
    cache_duration_s: 0,
  };
  const measured = makeEstimate({ unpriced_share: 3.5, unsplit_share: 1.25 });

  const en = buildQuotaDetailModel(measured, win, 'en');
  assert.ok(en);
  assert.deepEqual(en.lines.map((ln) => ln.key),
    ['state', 'share', 'gauge_delta', 'measures', 'unpriced', 'unsplit', 'horizon', 'reserve']);
  assert.equal(en.lines[0].value, 'measured');
  assert.equal(en.lines[1].value, '~11.9 ± 4.2 pts (12 meas.)');
  assert.equal(en.lines[2].value, '+12.0 pts gauge');
  assert.equal(en.lines[3].value, '12 gauge readings · 12 measured sessions');
  assert.equal(en.lines[4].value, '3.5%');
  assert.equal(en.lines[5].value, '1.3%');
  assert.match(en.lines[6].value, /^between .+ and .+$/);
  assert.match(en.lines[7].value, / · 40 calls$/);

  const fr = buildQuotaDetailModel(measured, win, 'fr');
  assert.equal(fr.lines[0].value, 'mesuré');
  assert.equal(fr.lines[1].value, '~11,9 ± 4,2 pts (12 mes.)');
  assert.equal(fr.lines[4].value, '3,5 %');
  assert.match(fr.lines[6].value, /^entre .+ et .+$/);

  // Without a paid window: horizon and reserve lines are absent
  const noWin = buildQuotaDetailModel(measured, undefined, 'en');
  assert.deepEqual(noWin.lines.map((ln) => ln.key),
    ['state', 'share', 'gauge_delta', 'measures', 'unpriced', 'unsplit']);

  // No reading: only state and counts, the why is in the state line
  const noGauge = makeEstimate({
    status: 'insufficient_gauge',
    estimated_share_pct: null,
    error_margin_pct: null,
    gauge_delta_pct: null,
    measure_count: 0,
    gauge_readings: 2,
    session_measures: 0,
  });
  const nr = buildQuotaDetailModel(noGauge, undefined, 'en');
  assert.deepEqual(nr.lines.map((ln) => ln.key), ['state', 'share', 'measures', 'unpriced', 'unsplit']);
  assert.equal(nr.lines[0].value, 'insufficient gauge');
  assert.equal(nr.lines[1].value, 'share unknown');
  assert.equal(nr.lines[2].value, '2 gauge readings · 0 measured sessions');

  const noSess = buildQuotaDetailModel(makeEstimate({ status: 'no_session_measures' }), undefined, 'fr');
  assert.equal(noSess.lines[0].value, 'aucune session mesurée');

  // Single horizon bound: shown as one date, never a range
  const single = buildQuotaDetailModel(measured, { ...win, full_latest: null }, 'en');
  assert.match(single.lines.find((ln) => ln.key === 'horizon').value, /^Mon, Dec 21/);

  // Null shares and unmeasured reserve calls stay absent
  const sparse = buildQuotaDetailModel(
    makeEstimate({ unpriced_share: null, unsplit_share: null }),
    { ...win, reserve: { tokens: null, calls: 9, calls_measure: 'not_reported', consumed_pct: null, previous_cycle: false } },
    'en',
  );
  assert.deepEqual(sparse.lines.map((ln) => ln.key), ['state', 'share', 'gauge_delta', 'measures', 'horizon']);
});

test('formatSessionQuotaShare formats paid, free, local and unknown sessions in EN and FR', () => {
  assert.equal(formatSessionQuotaShare(12.5, 3.1, 'paid', 'en'), '~12.5 ± 3.1 pts');
  assert.equal(formatSessionQuotaShare(12.5, 3.1, 'paid', 'fr'), '~12,5 ± 3,1 pts');
  assert.equal(formatSessionQuotaShare(12.5, null, 'paid', 'en'), '~12.5 pts');
  assert.equal(formatSessionQuotaShare(null, null, 'paid', 'en'), '—');
  assert.equal(formatSessionQuotaShare(null, null, 'free', 'en'), '— (free)');
  assert.equal(formatSessionQuotaShare(null, null, 'free', 'fr'), '— (gratuit)');
  assert.equal(formatSessionQuotaShare(null, null, 'local', 'en'), '— (local)');
});

test('buildSessionQuotaModel shows the attribution only for a paid session with a known share', () => {
  const measured = buildSessionQuotaModel(12.5, 3.1, 'paid', 'en');
  assert.ok(measured);
  assert.equal(measured.shareText, '~12.5 ± 3.1 pts');
  assert.equal(measured.marginExceedsShare, false);
  assert.equal(buildSessionQuotaModel(12.5, 3.1, 'paid', 'fr').shareText, '~12,5 ± 3,1 pts');
  assert.equal(buildSessionQuotaModel(2, 3.1, 'paid', 'en').marginExceedsShare, true);
  assert.equal(buildSessionQuotaModel(12.5, null, 'paid', 'en').marginExceedsShare, false);
  assert.equal(buildSessionQuotaModel(null, null, 'paid', 'en'), null);
  assert.equal(buildSessionQuotaModel(12.5, 3.1, 'free', 'en'), null);
  assert.equal(buildSessionQuotaModel(12.5, 3.1, 'local', 'en'), null);
});
