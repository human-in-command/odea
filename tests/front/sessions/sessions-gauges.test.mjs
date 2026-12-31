
import test from 'node:test';
import assert from 'node:assert/strict';
import * as S from '../../../web/js/sessions/sessions-pure.ts';

test('a single threshold rule: 50 / 85', () => {
  assert.deepEqual({ ...S.GAUGE_THRESHOLD }, { haut: 85, moyen: 50 });
  assert.equal(S.ALERT_THRESHOLD, 85);
  assert.equal(S.ringLevel(49), 'bas');
  assert.equal(S.ringLevel(50), 'moyen');
  assert.equal(S.ringLevel(85), 'moyen');
  assert.equal(S.ringLevel(86), 'haut');
  assert.equal(S.ringLevel(null), 'inconnu');
});

test('contextTooLarge: above 85%, open session only', () => {
  const s = (p, o) => ({ metrics: { percent: p }, ...o });
  assert.equal(S.contextTooLarge(s(86)), true);
  assert.equal(S.contextTooLarge(s(85)), false);
  assert.equal(S.contextTooLarge(s(95, { ended_at: 'x' })), false);
  // Hibernated: the measure predates the sleep, never a live red mark (#1039).
  assert.equal(S.contextTooLarge(s(99, { hibernated: true })), false);
  assert.equal(S.contextTooLarge(s(99, { handoff: { state: 'hibernated' } })), false);
  assert.equal(S.contextTooLarge({}), false);
});
