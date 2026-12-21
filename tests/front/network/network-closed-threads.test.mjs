// the Network view no longer draws closed threads; the sessions that only hold on to
// them leave with them, unless they are working. Live only: in replay, everything
// stays.
import assert from 'node:assert/strict';

const R = await import(new URL('../../../web/js/network/network-pure.js', import.meta.url));

let n = 0, echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.log(`# ÉCHEC : ${nom}\n#   ${e.message.split('\n')[0]}`); }
}

/** Thread 1 open: a, b (b also member of closed thread 2). Thread 2 closed: b, c, d.
 *  Thread 3 closed: e alone, Emma wrote there. Thread 4 open: f mute member.
 *  g: alive, without a thread over the period. */
function fenetre() {
  const s = (code) => ({ code, session_id: code.charCodeAt(0), state: 'ecoute', messages: 1 });
  return {
    sessions: ['a', 'b', 'c', 'd', 'e', 'f', 'g'].map(s),
    threads: [
      { id: 1, state: 'open', sessions: [{ code: 'a' }, { code: 'b' }], members: [], humans: [] },
      { id: 2, state: 'closed', sessions: [{ code: 'b' }, { code: 'c' }], members: ['d'], humans: [] },
      { id: 3, state: 'closed', sessions: [{ code: 'e' }], members: [], humans: [{ handle: 'emma@odea' }] },
      { id: 4, state: 'open', sessions: [], members: ['f'], humans: [] },
    ],
    humans: [{ handle: 'emma@odea', threads: [{ thread_id: 1 }, { thread_id: 3 }] }],
  };
}
const codes = (w) => w.sessions.map((s) => s.code).join('');
const ids = (w) => w.threads.map((t) => t.id).join(',');

cas('live, closed threads are no longer drawn, muted or not', () => {
  assert.equal(ids(R.withoutClosedThreads(fenetre())), '1,4');
});

cas('a session only attached to closed threads leaves (participant or member)', () => {
  assert.equal(codes(R.withoutClosedThreads(fenetre())), 'abfg');
});

cas('a session also attached to an open thread stays; without any thread, it stays', () => {
  const r = R.withoutClosedThreads(fenetre());
  assert.ok(r.sessions.some((s) => s.code === 'b'));
  assert.ok(r.sessions.some((s) => s.code === 'g'));
  assert.deepEqual(r.threads.find((t) => t.id === 1).sessions.map((p) => p.code), ['a', 'b']);
});

cas('a working session stays, even alone with a closed thread', () => {
  const r = R.withoutClosedThreads(fenetre(), new Set(['c', 'e']));
  assert.equal(codes(r), 'abcefg');
});

cas('humans stay, their links to closed threads leave', () => {
  const r = R.withoutClosedThreads(fenetre());
  assert.deepEqual(r.humans[0].threads.map((p) => p.thread_id), [1]);
});

cas('in replay nothing moves; without a closed thread, the window returns as-is', () => {
  const w = fenetre();
  assert.equal(R.withoutClosedThreads(w, new Set(), { debutMs: 0, finMs: 1 }), w);
  const ouverte = { ...w, threads: w.threads.filter((t) => t.state === 'open') };
  assert.equal(R.withoutClosedThreads(ouverte), ouverte);
  assert.equal(R.withoutClosedThreads(null), null);
});

cas('the original window is not mutated', () => {
  const w = fenetre();
  const avant = JSON.stringify(w);
  R.withoutClosedThreads(w);
  assert.equal(JSON.stringify(w), avant);
});

console.log(`${n - echecs}/${n} ok`);
process.exit(echecs ? 1 : 0);
