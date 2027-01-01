
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/wakeups/wakeups-display-pure.ts', import.meta.url));
const R = await import(chemin);

let n = 0; let failures = 0;
function cas(name, f) {
  n += 1;
  try { f(); } catch (e) { failures += 1; console.error(`FAILURE: ${name}\n  ${e.message}`); }
}

const FIL_98 = [{ number: 1, body: 'Effacer la sauvegarde locale de la prod',
  next_at: '2026-11-09T08:00:00.000000Z', etat: 'actif' }];
const FIL_253 = [
  { number: 1, body: 'Vérifier le lot livré', next_at: '2026-10-12T13:17:39.050900Z', etat: 'actif' },
  { number: 2, body: 'Où ça en est ?', next_at: '2026-10-12T10:47:39.081722Z', etat: 'actif' },
  { number: 3, body: 'Reprendre le cycle', next_at: '2026-10-15T07:00:00.000000Z', etat: 'actif' },
];
const LE_12_10 = new Date('2026-10-12T10:30:00Z');

cas('no wake-up: nothing to show', () => {
  assert.equal(R.theNearest([]), null);
  assert.equal(R.theNearest(null), null);
  assert.equal(R.shareBanner([]), null);
  assert.equal(R.shareBanner(null), null);
});

cas('finished ones do not count (next_at absent)', () => {
  assert.equal(R.theNearest([{ number: 4, etat: 'fini', next_at: null }]), null);
  assert.equal(R.theNearest([{ number: 4, etat: 'retire' }, { number: 5, etat: 'arrete' }]), null);
  assert.equal(R.shareBanner([{ number: 4, etat: 'fini', next_at: null }]), null);
});

cas('one single active wake-up: it alone, no others', () => {
  const p = R.shareBanner(FIL_98);
  assert.equal(p.proche.number, 1);
  assert.equal(p.others, 0);
});

cas('several active ones: the nearest deadline wins, even out of order', () => {
  const p = R.shareBanner(FIL_253);
  assert.equal(p.proche.number, 2);
  assert.equal(p.others, 2);
  const desordre = R.theNearest([FIL_253[2], FIL_253[0], FIL_253[1]]);
  assert.equal(desordre.number, 2);
});

cas('one active and some finished: finished ones do not inflate "+ N others"', () => {
  const p = R.shareBanner([...FIL_98,
    { number: 2, body: 'ancien', etat: 'fini', next_at: null }]);
  assert.equal(p.proche.number, 1);
  assert.equal(p.others, 0);
});

cas('the list: time alone on the same day, in Paris time', () => {
  assert.equal(R.dateOrTime('2026-10-12T21:05:00.000000Z', LE_12_10), '23:05');
  assert.equal(R.dateOrTime('2026-10-12T10:47:39.081722Z', LE_12_10), '12:47');
});

cas('the list: DD/MM date on another day of the year (09/11)', () => {
  assert.equal(R.dateOrTime('2026-11-09T08:00:00.000000Z', LE_12_10), '09/11');
  assert.equal(R.dateOrTime('2026-10-15T07:00:00.000000Z', LE_12_10), '15/10');
});

cas('the list: the year beyond that', () => {
  assert.equal(R.dateOrTime('2028-10-07T18:00:00.000000Z', LE_12_10), '07/10/2028');
});

cas('the list: Paris day is authoritative, not the browser day', () => {
  assert.equal(R.dateOrTime('2026-10-13T02:10:00.000000Z', LE_12_10), '13/10');
});

cas('the banner and the pill: date and time, including today', () => {
  assert.equal(R.dateTime('2026-10-12T21:05:00.000000Z', LE_12_10), '12/10 23:05');
  assert.equal(R.dateTime('2026-11-09T08:00:00.000000Z', LE_12_10), '09/11 09:00');
  assert.equal(R.dateTime('2026-10-15T07:00:00.000000Z', LE_12_10), '15/10 09:00');
  assert.equal(R.dateTime('2028-10-07T18:00:00.000000Z', LE_12_10), '07/10/2028 20:00');
});

cas('unreadable or missing date: nothing to display', () => {
  assert.equal(R.dateOrTime(null, LE_12_10), '');
  assert.equal(R.dateOrTime('pas une date', LE_12_10), '');
  assert.equal(R.dateTime(undefined, LE_12_10), '');
  assert.equal(R.dateTime('', LE_12_10), '');
});

if (failures) throw new Error(`${failures} failure(s)`);
console.log(`OK — ${n} cases.`);

{
  const { wakeupTip, shortBody } = await import('../../../web/js/wakeups/wakeups-display-pure.ts');
  const nu = new Date('2026-11-09T08:00:00Z');
  assert.equal(wakeupTip({ at: '2026-11-09T08:59:00Z', body: 'Run +30m telemetry check', recurring: false }, nu),
    'Réveil à 09:59 — Run +30m telemetry check (une fois)');
  assert.equal(wakeupTip({ at: '2026-11-10T13:00:00Z', body: 'point', recurring: true }, nu),
    'Réveil le 10/11 à 14:00 — point (récurrent)');
  assert.equal(wakeupTip({ a: '2026-11-09T13:00:00Z' }, nu), 'Réveil à 14:00',
    'the stored words, no text, frequency unknown: the time alone');
  assert.equal(wakeupTip({ a: '2026-11-10T13:00:00Z', texte: 'point' }, nu),
    wakeupTip({ at: '2026-11-10T13:00:00Z', body: 'point' }, nu));
  const long = wakeupTip({ at: '2026-11-09T08:59:00Z', recurring: false,
    body: 'Run +30m telemetry check\non the staging cluster, then report anomalies in the thread' }, nu);
  assert.equal(long, 'Réveil à 09:59 — Run +30m telemetry check on the staging… (une fois)');
  assert.ok(!long.includes('\n'));
  assert.equal(shortBody('a  b\n c'), 'a b c');
  assert.equal(shortBody(''), '');
  assert.equal(shortBody('x'.repeat(80), 10), 'x'.repeat(9) + '…', 'no space: a plain cut');
  assert.equal(wakeupTip(null, nu), '');
  assert.equal(wakeupTip({ a: 'nimporte' }, nu), '');
}

// the scheduling line of a wake-up: no payload, often no `event` either; read back as a
// short local line in the wake-up family.
{
  const { eventRendering } = await import('../../../web/js/events/events-pure.ts');
  const content = 'Wakeup #41 scheduled for 2026-12-08T08:28:04Z.';
  const { mock } = await import('node:test');
  mock.timers.enable({ apis: ['Date'], now: Date.parse('2026-12-01T12:00:00Z') });
  for (const m of [{ kind: 'system', content }, { kind: 'system', event: 'wake', content, event_data: null }]) {
    const r = eventRendering(m);
    assert.equal(r.famille, 'reveil');
    assert.equal(r.texte, 'Réveil 41 programmé pour le 08/12 09:28');
  }
  mock.timers.reset();
  assert.equal(eventRendering({ kind: 'system', content: 'autre chose' }).famille, 'neutre');
}
