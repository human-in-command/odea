// Pure unit tests: Sessions v2, arranged by what there is to do — À nettoyer
// (unreachable, without thread, mute), Au travail (by thread, the hottest at the
// top), En veille (by repository); search, real effect of the
// selection (sessions-pure.js — no import, neither DOM nor network).
//
// COMMAND (from the repository root):
//   node tests/front/sessions/sessions-arrangement.test.mjs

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

const NOW = Date.parse('2026-10-10T10:00:00Z');
const ilYa = (min) => new Date(NOW - min * 60000).toISOString();
const fil = (id, subject = `fil ${id}`) => ({ id, subject, participating: true, by_session: true });
const S = (id, o = {}) => ({ id, code: `c${id}`, role: `Session ${id}`, repo: 'depot-a', machine: 'host',
  state: 'listening', ended_at: null, no_open_thread: false,
  threads: { open: [fil(1)], closed: [] }, last_activity: { at: ilYa(60), source: 'message' },
  metrics: { percent: 20, in_turn: false }, ...o });
const ids = (l) => l.map((x) => (x.s ? x.s.id : x.id));

// -- the arrangement rule -----------------------------------------------------------------

// to clean = nobody needs it any more — unreachable, otherwise without an open
// thread; never a session at work.
cas('unreachable, then without thread: to clean, in this reason order', () => {
  const r = P.arrangeSessions([S(2, { no_open_thread: true }), S(1, { state: 'injoignable' })], NOW);
  assert.deepEqual(r.nettoyer.map((x) => [x.s.id, x.raison]), [[1, 'injoignable'], [2, 'sans_fil']]);
  assert.deepEqual(r.travail, []);
  assert.deepEqual(r.veille, []);
});

cas('silent for hours in an open thread: idle, not to clean', () => {
  const r = P.arrangeSessions([S(1, { last_activity: { at: ilYa(900) } })], NOW);
  assert.deepEqual(ids(r.veille), [1]);
  assert.equal(r.nettoyer.length, 0);
});

cas('at work without open thread: at work, never to clean', () => {
  const r = P.arrangeSessions([
    S(1, { no_open_thread: true, metrics: { percent: 10, in_turn: true } }),
    S(2, { no_open_thread: true, last_activity: { at: ilYa(2), source: 'message' } }),
  ], NOW);
  assert.deepEqual(ids(r.travail), [1, 2]);
  assert.equal(r.nettoyer.length, 0);
});

// without the activity response, the single rule read from the line (turn in progress
// or busy, or a message less than 3 min old).
cas('working: in turn, busy, or message less than 3 min ago; otherwise idle', () => {
  const r = P.arrangeSessions([
    S(1, { metrics: { percent: 30, in_turn: true } }),
    S(2, { state: 'busy' }),
    S(3, { last_activity: { at: ilYa(2.9), source: 'message' } }),
    S(4, { last_activity: { at: ilYa(3.1), source: 'message' } }),
    S(5, { last_activity: { at: ilYa(1), source: 'tour' } }),
    S(6),
  ], NOW);
  assert.deepEqual(ids(r.travail), [1, 2, 3]);
  assert.deepEqual(ids(r.veille), [4, 5, 6]);
});

cas('ended ones are arranged nowhere; each open one in a single column', () => {
  const l = [S(1, { ended_at: ilYa(5) }), S(2), S(3, { state: 'injoignable' }), S(4, { state: 'busy' })];
  const r = P.arrangeSessions(l, NOW);
  assert.equal(r.nettoyer.length + r.travail.length + r.veille.length, 3);
  assert.deepEqual(P.filedCounts(r), { '': 3, nettoyer: 1, travail: 1, veille: 1 });
});

cas('shownState: "tour" takes precedence over listening, never over unreachable', () => {
  assert.equal(P.shownState(S(1, { metrics: { in_turn: true } })), 'tour');
  assert.equal(P.shownState(S(1, { state: 'injoignable', metrics: { in_turn: true } })), 'injoignable');
  assert.equal(P.shownState(S(1)), 'ecoute');
});

// -- Au travail, by thread -------------------------------------------------------------------

const T = (id, recents, sessions = [], min = 1) => ({ id, recent: recents, last_activity_at: ilYa(min), sessions });

cas('a session goes under the thread where it wrote the most; hottest thread on top', () => {
  const a = S(1, { threads: { open: [fil(10), fil(20)], closed: [] } });
  const b = S(2, { threads: { open: [fil(20)], closed: [] } });
  const threads = [T(10, 3, [{ code: 'c1', recent: 1 }]), T(20, 9, [{ code: 'c1', recent: 0 }, { code: 'c2', recent: 4 }])];
  const g = P.groupByThread([a, b], threads);
  assert.deepEqual(g.map((x) => [x.fil.id, x.recents, ids(x.sessions)]), [[20, 9, [2]], [10, 3, [1]]]);
});

cas('on equal session messages, hottest thread, then most recent', () => {
  const a = S(1, { threads: { open: [fil(10), fil(20), fil(30)], closed: [] } });
  assert.equal(P.groupByThread([a], [T(10, 2), T(20, 5), T(30, 5, [], 0)])[0].fil.id, 30);
});

cas('without overview: first open thread, no heat', () => {
  const a = S(1, { threads: { open: [fil(7, 'sept'), fil(8)], closed: [] } });
  assert.deepEqual(P.groupByThread([a], null), [{ fil: { id: 7, subject: 'sept' }, recents: 0, sessions: [a] }]);
});

cas('a thread where it does not participate does not count; without any thread, "null" group last', () => {
  const a = S(1, { threads: { open: [{ ...fil(10), participating: false }, fil(20)], closed: [] } });
  const b = S(2, { threads: { open: [], closed: [] } });
  const g = P.groupByThread([b, a], [T(10, 50, [{ code: 'c1', recent: 9 }]), T(20, 1)]);
  assert.deepEqual(g.map((x) => (x.fil ? x.fil.id : null)), [20, null]);
});

// -- En veille, by repository ------------------------------------------------------------------

cas('by repository: fullest first, then alphabetical, "sans depot" last', () => {
  const l = [S(1, { repo: 'b' }), S(2, { repo: 'aucun' }), S(3, { repo: 'a' }), S(4, { repo: 'c' }), S(5, { repo: 'c' })];
  assert.deepEqual(P.groupByRepo(l).map((g) => [g.depot, ids(g.sessions)]),
    [['c', [4, 5]], ['a', [3]], ['b', [1]], [null, [2]]]);
});

// -- search, machines, ring, selection --------------------------------------------------

cas('search: every word, case and accents ignored, on name, repo, machine, model, thread', () => {
  const l = [S(1, { role: 'Éprouveur dashboards', repo: 'web-portal' }),
    S(2, { role: 'Lot 612', machine: 'demo', threads: { open: [fil(3, 'Refonte Sessions v2')], closed: [] } }),
    S(3, { role: null, code: 'kocat', repo: 'forge', model: 'claude-opus-5-5' })];
  assert.deepEqual(ids(P.searchSessions(l, 'eprouveur')), [1]);
  assert.deepEqual(ids(P.searchSessions(l, 'SESSIONS demo')), [2]);
  assert.deepEqual(ids(P.searchSessions(l, 'opus kocat')), [3]);
  assert.deepEqual(ids(P.searchSessions(l, '  ')), [1, 2, 3]);
  assert.deepEqual(ids(P.searchSessions(l, 'introuvable')), []);
});

cas('countMachines: fullest first, then alphabetical', () => {
  const l = [S(1, { machine: 'nomade' }), S(2), S(3, { machine: 'demo' }), S(4)];
  assert.deepEqual(P.countMachines(l), [{ machine: 'host', n: 2 }, { machine: 'demo', n: 1 }, { machine: 'nomade', n: 1 }]);
});

cas('ringLevel: low, medium from 50%, high above 85%, unknown without measure', () => {
  assert.deepEqual([null, 0, 49, 50, 85, 86].map(P.ringLevel), ['inconnu', 'bas', 'bas', 'moyen', 'moyen', 'haut']);
});

cas('maxText: "1 M", "1,5 M", "200 k", null without size', () => {
  assert.deepEqual([1000000, 1500000, 200000, 0, null].map(P.maxText), ['1 M', '1,5 M', '200 k', null, null]);
});

cas('repoSlots: the Network palette slot per repo, never invented', () => {
  const m = P.repoSlots([{ repo: 'a', color_slot: 2 }, { repo: 'a', color_slot: 4 }, { repo: 'b', color_slot: null }, { repo: null, color_slot: 1 }]);
  assert.deepEqual([...m], [['a', 2]]);
});

cas('selectionEffect: the real effect of "Terminer", by mode, singular and plural', () => {
  assert.equal(P.selectionEffect(['process', 'process', 'odea_only']),
    '2 processus arrêtés par leur machine · 1 fermée dans Odea seulement');
  assert.equal(P.selectionEffect(['process', 'none', 'requested']),
    '1 processus arrêté par sa machine · 1 fin déjà demandée · 1 impossible à terminer d’ici');
  assert.equal(P.selectionEffect(['none', 'none']), '2 impossibles à terminer d’ici');
});

cas('limitTo: the first ones, "+ N autres"; no "+ 1 autre"; all once unfolded', () => {
  const l = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10];
  assert.deepEqual(P.limitTo(l, 8, false), { visibles: [1, 2, 3, 4, 5, 6, 7, 8], reste: 2 });
  assert.deepEqual(P.limitTo(l.slice(0, 9), 8, false), { visibles: l.slice(0, 9), reste: 0 });
  assert.deepEqual(P.limitTo(l, 8, true), { visibles: l, reste: 0 });
});

console.log(`${n - echecs}/${n} cas`);
if (echecs) process.exit(1);
