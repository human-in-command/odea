
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const dossier = '../../../web/js/';
const P = await import(fileURLToPath(new URL(dossier + 'wakeups/wakeups-pure.ts', import.meta.url)));

let n = 0; let failures = 0;
function cas(name, f) {
  n += 1;
  try { f(); } catch (e) { failures += 1; console.error(`FAILURE: ${name}\n  ${e.message}`); }
}

// Monday 23/11/2026 14:42 CET (Paris).
const LUNDI = new Date('2026-11-23T13:42:00Z');

cas('the 18 duration notches cover 5 min to 1 week in strictly increasing order', () => {
  assert.equal(P.DURATION_NOTCHES.length, 18);
  assert.equal(P.DURATION_NOTCHES[0].code, '5m');
  assert.equal(P.DURATION_NOTCHES[P.DURATION_NOTCHES.length - 1].code, '7j');
  for (let i = 1; i < P.DURATION_NOTCHES.length; i += 1) {
    assert.ok(P.DURATION_NOTCHES[i].minutes > P.DURATION_NOTCHES[i - 1].minutes);
  }
  assert.equal(P.notchOfDurationCode('1h30'), 7);
  assert.equal(P.notchOfDurationCode('inconnu'), 4);
});

cas('slider fill percentage is clamped between 0 and 100', () => {
  assert.equal(P.cursorPercent(0, 0, 17), 0);
  assert.equal(P.cursorPercent(17, 0, 17), 100);
  assert.equal(P.cursorPercent(24, 0, 96), 25);
  assert.equal(P.cursorPercent(-5, 0, 10), 0);
  assert.equal(P.cursorPercent(20, 0, 10), 100);
});

cas('15-min time slider and ±15m offset wrap cleanly over 24 h', () => {
  assert.equal(P.timeOfNotch(0), '00:00');
  assert.equal(P.timeOfNotch(36), '09:00');
  assert.equal(P.timeOfNotch(95), '23:45');
  assert.equal(P.notchOfTime('09:00'), 36);
  assert.equal(P.shiftTime('09:00', 15), '09:15');
  assert.equal(P.shiftTime('00:00', -15), '23:45');
  assert.equal(P.shiftTime('23:50', 15), '00:05');
});

cas('instant preview of "In…" gives Paris time for today, tomorrow, or the next day', () => {
  assert.equal(P.dueIn(LUNDI, 90), '→ Auj. 16:12');
  assert.equal(P.dueIn(LUNDI, 1200), '→ Demain 10:42');
  assert.equal(P.dueIn(LUNDI, 2880), '→ Mer 25/11 · 14:42');
});

cas('the 5 quick day chips give Today, Tomorrow, and the next 3 days', () => {
  const j = P.upcomingDays(LUNDI);
  assert.deepEqual(j.map((x) => x.label), ['Auj.', 'Demain', 'Mer 25', 'Jeu 26', 'Ven 27']);
  assert.equal(P.chosenDateLabel('2026-11-23', LUNDI), 'Aujourd\'hui');
  assert.equal(P.chosenDateLabel('2026-11-24', LUNDI), 'Demain');
  assert.equal(P.chosenDateLabel('2026-11-26', LUNDI), 'Jeu 26/11');
});

cas('In mode: one-off in 1 click, or recurring without forced end (1an)', () => {
  const e = P.initialStateOptionA(LUNDI);
  assert.deepEqual(P.creationBodyOptionA('Relancer build', e, LUNDI), {
    payload: { body: 'Relancer build', in: '30m' },
  });
  const rep = { ...e, notch: P.notchOfDurationCode('1h30'), repeat: true };
  assert.deepEqual(P.creationBodyOptionA('Suivi', rep, LUNDI), {
    payload: { body: 'Suivi', in: '1h30', every_interval: '1h30', until: '1an' },
  });
});

cas('At / On mode: future date → { at }, today → { to } (no 422 refusal if time has passed)', () => {
  const e = P.initialStateOptionA(LUNDI);
  assert.deepEqual(P.scheduleBodyOptionA({ ...e, tab: 'date', day: '2026-11-24', time: '09:00' }, LUNDI), {
    payload: { at: '2026-11-24 09:00' },
  });
  assert.deepEqual(P.scheduleBodyOptionA({ ...e, tab: 'date', day: '2026-11-23', time: '09:00' }, LUNDI), {
    payload: { to: '09:00' },
  });
});

cas('Recurring mode: Mon–Fri 09:00 ready out of the box without forced bound, or bounded on request', () => {
  const e = { ...P.initialStateOptionA(LUNDI), tab: 'recurring' };
  assert.deepEqual(P.creationBodyOptionA('Point matin', e, LUNDI), {
    payload: { body: 'Point matin', to: '09:00', every: 'lun,mar,mer,jeu,ven', until: '1an' },
  });
  assert.deepEqual(P.scheduleBodyOptionA({ ...e, boundMode: 'occurrences', occurrences: 8 }, LUNDI), {
    payload: { to: '09:00', every: 'lun,mar,mer,jeu,ven', times: 8 },
  });
  assert.deepEqual(P.scheduleBodyOptionA({ ...e, boundMode: 'date', untilDate: '2026-12-31' }, LUNDI), {
    payload: { to: '09:00', every: 'lun,mar,mer,jeu,ven', until: '2026-12-31' },
  });
  assert.equal(P.scheduleBodyOptionA({ ...e, recurringDays: [] }, LUNDI).field, 'days');
});

cas('Option A summary hides the annual count when the wake-up is unbounded', () => {
  const rep = {
    summary: 'chaque jour ouvré à 09:00, de 24/11 09:00 à 23/11/2027 14:42 (261 fois au plus)',
    first: '24/11 09:00',
    count: 261,
  };
  assert.equal(P.summaryOptionA(rep, { boundMode: 'open' }), 'chaque jour ouvré à 09:00 · dès 24/11 09:00');
  assert.match(P.summaryOptionA(rep, { boundMode: 'occurrences' }), /261 fois au plus/);
  assert.equal(P.summaryOptionA({ summary: 'une fois, à 16:12', first: '16:12', count: 1 }, { boundMode: 'open' }),
    'une fois, à 16:12');
});

cas('TEXT_MAX matches OpenAPI SetBody.body.maxLength and caps creationBodyOptionA', async () => {
  const { readFileSync } = await import('node:fs');
  const spec = readFileSync(new URL('../../../server/api/openapi.v3.yaml', import.meta.url), 'utf8');
  const m = spec.match(/^\s{4}SetBody:\n[\s\S]*?^\s{8}body:\n\s{10}type: string\n\s{10}maxLength: (\d+)/m);
  assert.ok(m, 'SetBody.body.maxLength must be defined in server/api/openapi.v3.yaml');
  const contractMax = Number(m[1]);
  assert.equal(P.TEXT_MAX, contractMax);
  const e = P.initialStateOptionA(LUNDI);
  const ok = P.creationBodyOptionA('a'.repeat(P.TEXT_MAX), e, LUNDI);
  assert.ok(ok.payload && ok.payload.body.length === P.TEXT_MAX);
  const tooLong = P.creationBodyOptionA('a'.repeat(P.TEXT_MAX + 1), e, LUNDI);
  assert.equal(tooLong.field, 'text');
  assert.ok(tooLong.error);
});

cas('creationBodyOptionA preserves indentation and blank lines and refuses whitespace-only text', () => {
  const e = P.initialStateOptionA(LUNDI);
  const typed = 'Checklist:\n\n\n  - item 1\n    - subitem\n  - item 2';
  const res = P.creationBodyOptionA(typed, e, LUNDI);
  assert.equal(res.payload && res.payload.body, typed);

  for (const blank of ['', '   ', '\n\t \n']) {
    const err = P.creationBodyOptionA(blank, e, LUNDI);
    assert.equal(err.field, 'text');
    assert.ok(err.error);
  }
});

console.log(`${n - failures}/${n} cases`);
if (failures) throw new Error(`${failures} failure(s)`);
