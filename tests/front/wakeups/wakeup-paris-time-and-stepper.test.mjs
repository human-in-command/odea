// Pure unit tests: the "Programmer un réveil" form without any formatted text field —
// the values of the native selectors (date, time, number + unit, days, stepper)
// become the fields the server reads (dans, a, le, toutes, chaque, jusqu_a, fois);
// Paris times, switch to winter time of 25/10/2026 included. wakeups-pure.js, without
// DOM or network.
//
// COMMAND (from the repository root):
//   node tests/front/wakeups/wakeup-paris-time-and-stepper.test.mjs   (or: node --test tests/front)

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const dossier = '../../../web/js/';
let P;
try {
  P = await import(fileURLToPath(new URL(dossier + 'wakeups/wakeups-pure.js', import.meta.url)));
} catch (e) { console.error(`FAILURE: ${e.message}`); process.exit(1); }

let n = 0; let failures = 0;
function cas(name, f) {
  n += 1;
  try { f(); } catch (e) { failures += 1; console.error(`FAILURE: ${name}\n  ${e.message}`); }
}

// ---- the stepper of the number of times

cas('stepper: −/+ clamped from 1 to TIMES_MAX, unreadable input counts as 0', () => {
  assert.equal(P.stepCount(5, 1), 6);
  assert.equal(P.stepCount('5', -1), 4);
  assert.equal(P.stepCount(1, -1), 1);
  assert.equal(P.stepCount(P.TIMES_MAX, 1), P.TIMES_MAX);
  assert.equal(P.stepCount('', 1), 1);
  assert.equal(P.stepCount('abc', -1), 1);
  assert.equal(P.stepCount(0, 0), 1);
  assert.equal(P.stepCount(99999, 0), P.TIMES_MAX);
});

// ---- Paris dates

cas('Paris day and time, in summer then winter time', () => {
  assert.deepEqual(P.parisOf(new Date('2026-10-08T18:00:00Z')), { date: '2026-10-08', time: '20:00', weekday: 4 });
  assert.deepEqual(P.parisOf(new Date('2026-11-02T18:00:00Z')), { date: '2026-11-02', time: '19:00', weekday: 1 });
  // 22:30 UTC = 00:30 the next day in Paris
  assert.deepEqual(P.parisOf(new Date('2026-10-08T22:30:00Z')), { date: '2026-10-09', time: '00:30', weekday: 5 });
});

cas('clock change of 25/10/2026: both 02:30 are on the 25th, midnight is never "24"', () => {
  assert.deepEqual(P.parisOf(new Date('2026-10-25T00:30:00Z')), { date: '2026-10-25', time: '02:30', weekday: 7 }); // CEST
  assert.deepEqual(P.parisOf(new Date('2026-10-25T01:30:00Z')), { date: '2026-10-25', time: '02:30', weekday: 7 }); // CET
  assert.deepEqual(P.parisOf(new Date('2026-10-24T22:00:00Z')), { date: '2026-10-25', time: '00:00', weekday: 7 });
  assert.equal(P.parisOf(new Date('2026-10-25T23:00:00Z')).time, '00:00');
});

cas('adding days to a date: month and year ends, without time drift', () => {
  assert.equal(P.addDays('2026-10-24', 1), '2026-10-25');
  assert.equal(P.addDays('2026-10-25', 1), '2026-10-26');
  assert.equal(P.addDays('2026-10-31', 1), '2026-11-01');
  assert.equal(P.addDays('2026-12-31', 1), '2027-01-01');
  assert.equal(P.addDays('2026-03-01', -1), '2026-02-28');
  assert.equal(P.addDays('2026-10-08', 7), '2026-10-15');
});

cas('Paris today, lower bound of date pickers', () => {
  assert.equal(P.today(new Date('2026-10-08T22:30:00Z')), '2026-10-09');
  assert.equal(P.today(new Date('2026-10-25T01:30:00Z')), '2026-10-25');
});

console.log(`${n - failures}/${n} cases`);
if (failures) process.exit(1);
