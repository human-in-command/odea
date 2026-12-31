
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/sessions/sessions-pure.ts', import.meta.url));
const P = await import(chemin);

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

cas('shownState: "tour" only on a session the server calls busy', () => {
  assert.equal(P.shownState(S(1, { state: 'busy', metrics: { in_turn: true } })), 'tour');
  assert.equal(P.shownState(S(1, { metrics: { in_turn: true } })), 'ecoute');
  assert.equal(P.shownState(S(1, { state: 'injoignable', metrics: { in_turn: true } })), 'injoignable');
  assert.equal(P.shownState(S(1)), 'ecoute');
  assert.equal(P.shownState(S(1, { handoff: { state: 'handoff_note' } })), 'passation');
  assert.equal(P.shownState(S(1, { handing_over: true, metrics: { in_turn: true } })), 'passation');
  assert.equal(P.shownState(S(1, { state: 'will_not_answer', handoff: { state: 'launch' } })), 'sans_reponse');
});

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

console.log(`${n - echecs}/${n} cas`);
if (echecs) throw new Error(`${echecs} failure(s)`);
