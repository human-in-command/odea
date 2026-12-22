// Tests for Usage screen quota share & margin pure formatters (#1629).

import test from 'node:test';
import assert from 'node:assert/strict';
import {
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

test('formatSessionQuotaShare formats paid, free, local and unknown sessions in EN and FR', () => {
  assert.equal(formatSessionQuotaShare(12.5, 3.1, 'paid', 'en'), '~12.5 ± 3.1 pts');
  assert.equal(formatSessionQuotaShare(12.5, 3.1, 'paid', 'fr'), '~12,5 ± 3,1 pts');
  assert.equal(formatSessionQuotaShare(12.5, null, 'paid', 'en'), '~12.5 pts');
  assert.equal(formatSessionQuotaShare(null, null, 'paid', 'en'), '—');
  assert.equal(formatSessionQuotaShare(null, null, 'free', 'en'), '— (free)');
  assert.equal(formatSessionQuotaShare(null, null, 'free', 'fr'), '— (gratuit)');
  assert.equal(formatSessionQuotaShare(null, null, 'local', 'en'), '— (local)');
});
