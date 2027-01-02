import assert from 'node:assert/strict';
import { test } from 'node:test';
import { currentAppLanguage, setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.ts';
import { FILL_REASONS, fillReasonText, fillSeatLines, fillSummaryLine, hasEmptySeat } from '../../../web/js/structures/structure-fill-pure.ts';

function withLang(lang, fn) {
  const previous = currentAppLanguage();
  setAppLanguage(lang);
  try {
    return fn();
  } finally {
    setAppLanguage(previous);
  }
}

test('hasEmptySeat reads server empty_seats only, regardless of holders or plan drift', () => {
  assert.equal(hasEmptySeat(null), false);
  assert.equal(hasEmptySeat(undefined), false);
  assert.equal(hasEmptySeat({}), false);
  assert.equal(hasEmptySeat({ empty_seats: 0 }), false);
  assert.equal(hasEmptySeat({ empty_seats: 1 }), true);
  assert.equal(hasEmptySeat({ empty_seats: 3 }), true);
  // Crew version differs from structure version: server empty_seats decides alone.
  assert.equal(hasEmptySeat({ id: 4, version: 1, holders: {}, empty_seats: 0 }), false);
  assert.equal(hasEmptySeat({ id: 4, version: 1, holders: { lead: 1 }, empty_seats: 1 }), true);
});

test('fillSeatLines formats launched seats and every closed failure reason in FR and EN', () => {
  const report = {
    crew_id: 4,
    seats: [
      { seat: 'lead', seat_name: 'Lead', status: 'launched', action_id: 11, machine: 'workstation', level: 'advanced' },
      { seat: 'billing', seat_name: '', status: 'launched', machine: 'box' },
      ...FILL_REASONS.map((reason) => ({
        seat: `s-${reason}`,
        seat_name: `Seat ${reason}`,
        status: 'failed',
        reason,
        why: 'Raw server text that must not override the closed code',
      })),
      { seat: 'custom', seat_name: 'Custom', status: 'failed', why: 'Custom refusal reason' },
      { seat: 'bare', seat_name: 'Bare', status: 'failed' },
    ],
  };

  withLang('fr', () => {
    const lines = fillSeatLines(report);
    assert.equal(lines.length, 2 + FILL_REASONS.length + 2);
    assert.deepEqual(lines[0], { seat: 'lead', name: 'Lead', status: 'launched', detail: 'lancé · avancé · workstation' });
    assert.deepEqual(lines[1], { seat: 'billing', name: 'billing', status: 'launched', detail: 'lancé · box' });
    for (const [index, reason] of FILL_REASONS.entries()) {
      const line = lines[2 + index];
      assert.equal(line.status, 'failed');
      assert.equal(line.detail, tp(`structures.fill_reason_${reason}`));
      assert.notEqual(line.detail, 'Raw server text that must not override the closed code');
    }
    assert.equal(lines.at(-2).detail, 'Custom refusal reason');
    assert.equal(lines.at(-1).detail, tp('structures.fill_reason_launch_failed'));
  });

  withLang('en', () => {
    const lines = fillSeatLines(report);
    assert.deepEqual(lines[0], { seat: 'lead', name: 'Lead', status: 'launched', detail: 'launched · advanced · workstation' });
    for (const [index, reason] of FILL_REASONS.entries()) {
      const line = lines[2 + index];
      assert.equal(line.detail, tp(`structures.fill_reason_${reason}`));
      assert.notEqual(line.detail, `structures.fill_reason_${reason}`);
    }
    assert.equal(fillReasonText({ reason: undefined, why: 'Fallback why' }), 'Fallback why');
  });
});

test('fillSummaryLine summarizes empty, launched, failed and mixed reports in FR and EN', () => {
  const launched = (n) => Array.from({ length: n }, (_, i) => ({ seat: `l${i}`, seat_name: `L${i}`, status: 'launched' }));
  const failed = (n) => Array.from({ length: n }, (_, i) => ({ seat: `f${i}`, seat_name: `F${i}`, status: 'failed', reason: 'no_machine' }));

  withLang('fr', () => {
    assert.equal(fillSummaryLine({ crew_id: 1, seats: [] }), 'Tous les postes sont déjà tenus ou en cours de lancement.');
    assert.equal(fillSummaryLine({ crew_id: 1, seats: launched(1) }), '1 agent lancé.');
    assert.equal(fillSummaryLine({ crew_id: 1, seats: launched(3) }), '3 agents lancés.');
    assert.equal(fillSummaryLine({ crew_id: 1, seats: failed(1) }), 'Aucun agent lancé (1 poste resté vide).');
    assert.equal(fillSummaryLine({ crew_id: 1, seats: failed(2) }), 'Aucun agent lancé (2 postes restés vides).');
    assert.equal(fillSummaryLine({ crew_id: 1, seats: [...launched(1), ...failed(2)] }), '1 agent lancé, 2 postes restés vides.');
    assert.equal(fillSummaryLine({ crew_id: 1, seats: [...launched(2), ...failed(1)] }), '2 agents lancés, 1 poste resté vide.');
  });

  withLang('en', () => {
    assert.equal(fillSummaryLine({ crew_id: 1, seats: [] }), 'All seats are already held or launching.');
    assert.equal(fillSummaryLine({ crew_id: 1, seats: launched(1) }), '1 agent launched.');
    assert.equal(fillSummaryLine({ crew_id: 1, seats: launched(3) }), '3 agents launched.');
    assert.equal(fillSummaryLine({ crew_id: 1, seats: failed(1) }), 'No agent launched (1 seat left empty).');
    assert.equal(fillSummaryLine({ crew_id: 1, seats: failed(2) }), 'No agent launched (2 seats left empty).');
    assert.equal(fillSummaryLine({ crew_id: 1, seats: [...launched(1), ...failed(2)] }), '1 agent launched, 2 seats left empty.');
    assert.equal(fillSummaryLine({ crew_id: 1, seats: [...launched(2), ...failed(1)] }), '2 agents launched, 1 seat left empty.');
  });
});
