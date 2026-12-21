// Pure unit tests: the enriched Sessions screen and the alert line of "Pour toi" —
// context alert threshold, activity / context sort, unreachable ones grouped at the
// bottom, summary line, abbreviated open threads, Machine column only with several
// machines, filter by machine read from the address (sessions-pure.js — no import,
// neither DOM nor network).
//
// COMMAND (from the repository root):
//   node tests/front/sessions/sessions.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/sessions/sessions-pure.js', import.meta.url));
let P;
try { P = await import(chemin); } catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const mes = (pct, extra) => ({ percent: pct, context_used: 1000, ...extra });
// "For You" still serves the former shape.
const ctx = (id, pct, extra) => ({ session_id: id, role: `s${id}`, metrics: { percent: pct }, compaction_requested: null, ...extra });
const ses = (id, extra) => ({ id, role: `s${id}`, code: `c${id}`, machine: 'host', state: 'listening',
  ended_at: null, metrics: null, ...extra });
const ids = (l) => l.map((x) => x.id ?? x.session_id);

// -- context alert (Pour toi) -----------------------------------------------------

cas('alert threshold is 85%, matching the red gauge level', () => {
  assert.equal(P.ALERT_THRESHOLD, 85);
});

cas('alert: above 85% only (85 exact does not trigger), fullest first', () => {
  const r = P.contextAlerts([ctx(1, 54), ctx(2, 85), ctx(3, 86), ctx(4, 97.5), ctx(5, null)]);
  assert.deepEqual(ids(r), [4, 3]);
});

cas('alert: a session whose compaction is already requested goes in "To compact", not here', () => {
  const r = P.contextAlerts([ctx(1, 90, { compaction_requested: 12 }), ctx(2, 91)]);
  assert.deepEqual(ids(r), [2]);
});

cas('alert: a hibernated session does not trigger, its measure sleeps with it (#1039)', () => {
  const r = P.contextAlerts([ctx(1, 99, { hibernated: true }), ctx(2, 95, { handoff: { state: 'hibernated' } }), ctx(3, 91)]);
  assert.deepEqual(ids(r), [3]);
});

cas('alert: nothing measured, nothing to say', () => {
  assert.deepEqual(P.contextAlerts([]), []);
  assert.deepEqual(P.contextAlerts(null), []);
  assert.deepEqual(P.contextAlerts([{ session_id: 1, metrics: null }]), []);
});

// -- state of a line of the view --------------------------------------------------------

cas('state: listening, busy, otherwise unreachable', () => {
  assert.equal(P.lineState(ses(1)), 'ecoute');
  assert.equal(P.lineState(ses(1, { state: 'busy' })), 'occupee');
  assert.equal(P.lineState(ses(1, { paused: true, push_paused_at: '2026-10-08T10:00:00Z' })), 'ecoute');
  assert.equal(P.lineState(ses(1, { state: 'injoignable' })), 'injoignable');
  assert.equal(P.lineState(ses(1, { state: 'terminee' })), 'injoignable');
});

// -- sort ---------------------------------------------------------------------------------

cas('sort by activity: server order is preserved', () => {
  const l = [ses(1), ses(2, { metrics: mes(80) }), ses(3, { metrics: mes(10) })];
  assert.deepEqual(ids(P.sortSessions(l, 'activite')), [1, 2, 3]);
});

cas('sort by context: fullest first, unmeasured last, ties in received order', () => {
  const l = [ses(1), ses(2, { metrics: mes(20) }), ses(3, { metrics: mes(80) }),
    ses(4, { metrics: mes(20) }), ses(5, { metrics: mes(null) })];
  assert.deepEqual(ids(P.sortSessions(l, 'contexte')), [3, 2, 4, 1, 5]);
});

cas('sort: the received list is not mutated', () => {
  const l = [ses(1), ses(2, { metrics: mes(80) })];
  P.sortSessions(l, 'contexte');
  assert.deepEqual(ids(l), [1, 2]);
});

// -- unreachable at the bottom -----------------------------------------------------------

cas('grouping: unreachable ones apart, order preserved in each group', () => {
  const l = [ses(1), ses(2, { state: 'injoignable' }), ses(3, { state: 'busy' }),
    ses(4, { state: 'injoignable' }), ses(5)];
  const g = P.groupOpen(l);
  assert.deepEqual(ids(g.joignables), [1, 3, 5]);
  assert.deepEqual(ids(g.injoignables), [2, 4]);
});

// -- summary ------------------------------------------------------------------------------

cas('summary: open, listening, in turn, unreachable, highest context', () => {
  const l = [
    ses(1, { metrics: mes(49, { in_turn: true }) }),
    ses(2, { role: 'Incubator', metrics: mes(54) }),
    ses(3, { state: 'busy', metrics: mes(10, { in_turn: true }) }),
    ses(4, { state: 'injoignable', metrics: mes(99) }),
    ses(5, { ended_at: '2026-10-08T10:00:00Z' }),
  ];
  assert.deepEqual(P.openSummary(l), { ouvertes: 4, ecoute: 2, enTour: 2, injoignables: 1,
    plusHaut: { nom: 'Incubator', pourcentage: 54 } });
});

cas('summary: an unreachable session does not count for highest context; no measure, null', () => {
  const r = P.openSummary([ses(1), ses(2, { state: 'injoignable', metrics: mes(90) })]);
  assert.equal(r.plusHaut, null);
  assert.equal(r.ouvertes, 2);
});

cas('summary: name is the role, otherwise the code', () => {
  const r = P.openSummary([ses(1, { role: null, code: 'xuzig', metrics: mes(30) })]);
  assert.equal(r.plusHaut.nom, 'xuzig');
});

// -- open threads --------------------------------------------------------------------------

cas('abbreviated threads: the first ones, and the remainder count', () => {
  const f = [{ id: 1 }, { id: 2 }, { id: 3 }];
  assert.deepEqual(P.shortenedThreads(f, 1), { visibles: [{ id: 1 }], reste: 2 });
  assert.deepEqual(P.shortenedThreads(f, 5), { visibles: f, reste: 0 });
  assert.deepEqual(P.shortenedThreads([], 1), { visibles: [], reste: 0 });
});

// -- filter by machine (link from Machines) -----------------------------------------

cas('filter: /sessions/machine/<name> filters on the machine; otherwise nothing', () => {
  assert.equal(P.machineFromPath('/sessions/machine/host'), 'host');
  assert.equal(P.machineFromPath('/sessions/machine/workstation-p52'), 'workstation-p52');
  assert.equal(P.machineFromPath('/sessions/machine/a%20b'), 'a b');
  assert.equal(P.machineFromPath('/sessions'), null);
  assert.equal(P.machineFromPath('/sessions/machine/'), null);
  assert.equal(P.machineFromPath('/threads/12'), null);
  assert.equal(P.machineFromPath(''), null);
});

cas('filter: the link and its parsing round-trip', () => {
  for (const m of ['host', 'a b', 'é/x']) assert.equal(P.machineFromPath(P.machineSessionsPath(m)), m);
});

// -- the exception of "terminer" ---------------------------------------------------------

cas('end: only the exception is shown (close in Odea only)', () => {
  assert.equal(P.endException('process'), null);
  assert.equal(P.endException('odea_only'), 'terminer = fermer dans Odea seulement');
  assert.equal(P.endException('non'), null);
});

console.log(`${n - echecs}/${n} cas`);
process.exit(echecs ? 1 : 0);
