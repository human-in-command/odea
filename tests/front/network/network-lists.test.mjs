
import assert from 'node:assert/strict';

const R = await import(new URL('../../../web/js/network/network-pure.ts', import.meta.url));

let n = 0, echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.log(`# ÉCHEC : ${nom}\n#   ${e.message.split('\n')[0]}`); }
}

const MIN = 60000;
const t0 = Date.parse('2026-10-20T10:00:00Z');
const iso = (minutes) => new Date(t0 + minutes * MIN).toISOString().replace('Z', '000Z');

const sess = (code, state, debut, fin) => ({ code, state, started_at: iso(debut),
  ended_at: fin === null ? null : iso(fin), messages: 1 });

function fenetre() {
  return {
    h: 3, since: iso(0), bucket_min: 5, buckets: 36,
    sessions: [sess('a', 'ecoute', 0, null), sess('b', 'injoignable', 0, null),
      sess('x', 'ended', 0, 60), sess('y', 'ended', 90, 150)],
  };
}
const codes = (r) => r.sessions.map((s) => s.code).sort().join(',');

cas('by default, ended sessions are no longer listed; unreachable ones stay', () => {
  const r = R.listedSessions(fenetre());
  assert.equal(codes(r), 'a,b');
  assert.equal(r.cachees, 2);
});

cas('the filter (all) brings them all back; nothing hidden anymore', () => {
  const r = R.listedSessions(fenetre(), null, true);
  assert.equal(codes(r), 'a,b,x,y');
  assert.equal(r.cachees, 0);
});

cas('in replay, an ended session stays as long as it was alive at the replayed slice', () => {
  const w = fenetre();
  let r = R.listedSessions(w, R.replaySlice(w, 10));
  assert.equal(codes(r), 'a,b,x');
  assert.equal(r.cachees, 1, 'y seule est cachée');
  r = R.listedSessions(w, R.replaySlice(w, 25));
  assert.equal(codes(r), 'a,b,y');
  assert.equal(r.cachees, 1, 'x seule est cachée');
  r = R.listedSessions(w, R.replaySlice(w, 25), true);
  assert.equal(codes(r), 'a,b,x,y');
});

cas('in replay, an ended session without dates (older server) stays, as before', () => {
  const w = fenetre();
  w.sessions[2] = { code: 'x', state: 'ended', messages: 1 };
  const r = R.listedSessions(w, R.replaySlice(w, 30));
  assert.ok(codes(r).includes('x'));
  assert.ok(!codes(R.listedSessions(w)).includes('x'), 'au direct, elle est cachée');
});

cas('the window is not mutated; without a window, an empty list', () => {
  const w = fenetre();
  const avant = JSON.stringify(w);
  R.listedSessions(w, R.replaySlice(w, 10));
  assert.equal(JSON.stringify(w), avant);
  const vide = R.listedSessions(null);
  assert.deepEqual(vide, { sessions: [], cachees: 0 });
  const r = R.listedSessions({ sessions: [] });
  assert.deepEqual(r, { sessions: [], cachees: 0 });
});

cas('without ended sessions, the list returns as-is and nothing is hidden', () => {
  const w = fenetre();
  const vivantes = { ...w, sessions: w.sessions.slice(0, 2) };
  const r = R.listedSessions(vivantes);
  assert.equal(r.sessions, vivantes.sessions, 'le tableau du serveur, sans copie');
  assert.equal(r.cachees, 0);
});

// Grids omit since, so replaySlice falls back to clock + grid geometry.
cas('the replayed slice is also computed without since, from the grid', () => {
  const grille = { h: 24, bucket_min: 60, buckets: 24 };
  const mtn = t0 + 37 * MIN;
  const since = Math.floor(mtn / (60 * MIN)) * 60 * MIN - 23 * 60 * MIN;
  assert.deepEqual(R.replaySlice(grille, 0, mtn), { debutMs: since, finMs: since + 60 * MIN });
  assert.deepEqual(R.replaySlice(grille, 23, mtn),
    { debutMs: since + 23 * 60 * MIN, finMs: since + 24 * 60 * MIN });
  assert.equal(R.replaySlice(grille, 4), null);
});

cas('with since (30 d, all time), the slice remains the server one', () => {
  const w = fenetre();
  assert.deepEqual(R.replaySlice(w, 3), { debutMs: t0 + 15 * MIN, finMs: t0 + 20 * MIN });
  assert.deepEqual(R.replaySlice(w, 3, t0 + 999), { debutMs: t0 + 15 * MIN, finMs: t0 + 20 * MIN });
  assert.equal(R.replaySlice(w, null), null);
});

console.log(`${n - echecs}/${n} cas verts`);
if (echecs) throw new Error(`${echecs} failure(s)`);
