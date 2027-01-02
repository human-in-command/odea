
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const dossier = '../../../web/js/';
const R = await import(fileURLToPath(new URL(dossier + 'network/network-pure.ts', import.meta.url)));

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const e0 = () => R.rebuildState();
const entree = (o) => ({ signature: 'a', nodesSig: 'n1', glissement: false,
  framed: true, periodChanged: false, ...o });

cas('first read: build without reframing (nothing was framed)', () => {
  const r = R.decide(e0(), entree({ framed: false }));
  assert.equal(r.reconstruire, true);
  assert.equal(r.recadrer, false);
});

cas('unchanged signature: nothing to do', () => {
  const a = R.decide(e0(), entree({}));
  const b = R.decide(a.state, entree({}));
  assert.equal(b.reconstruire, false);
  assert.equal(b.recadrer, false);
});

cas('new node, no drag: rebuild and reframe', () => {
  const a = R.decide(e0(), entree({}));
  const b = R.decide(a.state, entree({ signature: 'b', nodesSig: 'n1|n2' }));
  assert.equal(b.reconstruire, true);
  assert.equal(b.recadrer, true);
});

cas('drag: rebuild is deferred', () => {
  const a = R.decide(e0(), entree({}));
  const b = R.decide(a.state, entree({ signature: 'b', nodesSig: 'n1|n2', glissement: true }));
  assert.equal(b.reconstruire, false);
  assert.equal(b.recadrer, false);
});

cas('BUG 1: deferred rebuild does not consume nodesSig — reframing happens afterward', () => {
  const a = R.decide(e0(), entree({}));
  const b = R.decide(a.state, entree({ signature: 'b', nodesSig: 'n1|n2', glissement: true }));
  const c = R.decide(b.state, entree({ signature: 'b', nodesSig: 'n1|n2', glissement: false }));
  assert.equal(c.reconstruire, true);
  assert.equal(c.recadrer, true, 'le nœud nouveau doit déclencher le recadrage');
});

cas('multiple reads during drag, then end: a single catch-up', () => {
  let s = R.decide(e0(), entree({})).state;
  for (let i = 0; i < 4; i++) {
    const r = R.decide(s, entree({ signature: 'b', nodesSig: 'n1|n2', glissement: true }));
    assert.equal(r.reconstruire, false);
    s = r.state;
  }
  const fin = R.decide(s, entree({ signature: 'b', nodesSig: 'n1|n2' }));
  assert.equal(fin.reconstruire, true);
  assert.equal(fin.recadrer, true);
  const apres = R.decide(fin.state, entree({ signature: 'b', nodesSig: 'n1|n2' }));
  assert.equal(apres.reconstruire, false);
  assert.equal(apres.recadrer, false);
});

cas('deferred period change: period reframing is not lost', () => {
  const a = R.decide(e0(), entree({}));
  const b = R.decide(a.state, entree({ signature: 'b', glissement: true, periodChanged: true }));
  assert.equal(b.reconstruire, false);
  const c = R.decide(b.state, entree({ signature: 'b', periodChanged: false }));
  assert.equal(c.reconstruire, true);
  assert.equal(c.recadrer, true);
});

cas('period changed without signature change: no rebuild or reframing', () => {
  const a = R.decide(e0(), entree({}));
  const b = R.decide(a.state, entree({ periodChanged: true }));
  assert.equal(b.reconstruire, false);
  assert.equal(b.recadrer, false);
  const c = R.decide(b.state, entree({ signature: 'b' }));
  assert.equal(c.recadrer, false, 'la période d\'avant ne se rejoue pas');
});

cas('decide does not mutate the received state', () => {
  const s = Object.freeze(R.decide(e0(), entree({})).state);
  R.decide(s, entree({ signature: 'z', glissement: true }));
});

cas('rebuildFingerprint ignores link-only changes when nodesOnly is true', () => {
  const before = R.rebuildFingerprint({ sig: ['s:a', 't:1', 't1|s:a'], nodesSig: 's:a|t:1', nodesOnly: true });
  const after = R.rebuildFingerprint({ sig: ['s:a', 't:1', 't1|s:a', 't1|s:b'], nodesSig: 's:a|t:1', nodesOnly: true });
  assert.equal(before, 's:a|t:1');
  assert.equal(after, before);
  const fullBefore = R.rebuildFingerprint({ sig: ['t:1', 's:a', 't1|s:a'], nodesSig: 's:a|t:1', nodesOnly: false });
  const fullAfter = R.rebuildFingerprint({ sig: ['t:1', 's:a', 't1|s:a', 't1|s:b'], nodesSig: 's:a|t:1', nodesOnly: false });
  assert.notEqual(fullAfter, fullBefore);
});

cas('countAddedNodes counts initial nodes and incremental arrivals without counting existing nodes', () => {
  assert.equal(R.countAddedNodes(null, ['s:a', 't:1']), 2);
  assert.equal(R.countAddedNodes(new Set(['s:a', 't:1']), ['s:a', 't:1']), 0);
  assert.equal(R.countAddedNodes(new Set(['s:a', 't:1']), ['s:a', 't:1', 's:b']), 1);
  assert.equal(R.countAddedNodes(new Set(['s:a', 't:1']), ['s:a']), 0);
});

function horloge() {
  let t = 0; const taches = [];
  return {
    setTimeout: (f, ms) => { const o = { f, a: t + ms, ok: true }; taches.push(o); return o; },
    clearTimeout: (o) => { if (o) o.ok = false; },
    avance(ms) {
      t += ms;
      for (const o of taches) if (o.ok && o.a <= t) { o.ok = false; o.f(); }
    },
  };
}
const suivi = (garde = 5000) => {
  const h = horloge(); const fins = [];
  const g = R.createSwipe({ garde, minuterie: h, surFin: () => fins.push(1) });
  return { h, g, fins };
};

cas('at rest: no drag', () => {
  const { g } = suivi();
  assert.equal(g.active(), false);
});

cas('start then end: back to false and onEnd called once', () => {
  const { g, fins } = suivi();
  g.debut(); assert.equal(g.active(), true);
  g.fin(); assert.equal(g.active(), false);
  assert.equal(fins.length, 1);
});

cas('end without start: no effect, no onEnd', () => {
  const { g, fins } = suivi();
  g.fin();
  assert.equal(fins.length, 0);
});

cas('missed end (neither pointerup nor cancel): guard timeout releases', () => {
  const { g, h, fins } = suivi(5000);
  g.debut();
  h.avance(4999); assert.equal(g.active(), true);
  h.avance(2); assert.equal(g.active(), false);
  assert.equal(fins.length, 1);
});

cas('continuous drag: each move pushes back the guard', () => {
  const { g, h } = suivi(5000);
  g.debut();
  for (let i = 0; i < 4; i++) { h.avance(3000); g.debut(); }
  assert.equal(g.active(), true, 'toujours en train de glisser après 12 s de mouvements');
  h.avance(5001);
  assert.equal(g.active(), false);
});

cas('end cancels the guard: no second onEnd', () => {
  const { g, h, fins } = suivi(5000);
  g.debut(); g.fin(); h.avance(10000);
  assert.equal(fins.length, 1);
});

cas('abort (blur): same effect as end', () => {
  const { g, fins } = suivi();
  g.debut(); g.fin('blur');
  assert.equal(g.active(), false);
  assert.equal(fins.length, 1);
});

cas('a throwing onEnd does not leave drag active', () => {
  const h = horloge();
  const g = R.createSwipe({ garde: 100, minuterie: h, surFin: () => { throw new Error('x'); } });
  g.debut();
  assert.throws(() => g.fin());
  assert.equal(g.active(), false);
});

cas('restarting after end: a new guard starts', () => {
  const { g, h, fins } = suivi(1000);
  g.debut(); g.fin();
  g.debut(); h.avance(1001);
  assert.equal(g.active(), false);
  assert.equal(fins.length, 2);
});

cas('newIds: what is in current and not in previous', () => {
  assert.deepEqual([...R.newIds(new Set(['a', 'b']), ['b', 'c', 'd'])].sort(), ['c', 'd']);
  assert.deepEqual([...R.newIds(new Set(), ['a'])], ['a']);
  assert.deepEqual([...R.newIds(new Set(['a']), ['a'])], []);
});

cas('outOfFrame: inside [-1, 1] square = visible', () => {
  assert.equal(R.outOfFrame([{ x: 0, y: 0, z: 0.5 }]), false);
  assert.equal(R.outOfFrame([{ x: 0.99, y: -0.99, z: 0.5 }]), false);
});

cas('outOfFrame: beyond an edge = out', () => {
  assert.equal(R.outOfFrame([{ x: 1.2, y: 0, z: 0.5 }]), true);
  assert.equal(R.outOfFrame([{ x: 0, y: -1.01, z: 0.5 }]), true);
});

cas('outOfFrame: behind the camera (z > 1) = out, even if x,y look inside', () => {
  assert.equal(R.outOfFrame([{ x: 0, y: 0, z: 1.3 }]), true);
});

cas('outOfFrame: margin tightens the frame', () => {
  assert.equal(R.outOfFrame([{ x: 0.95, y: 0, z: 0.5 }], 0.1), true);
  assert.equal(R.outOfFrame([{ x: 0.85, y: 0, z: 0.5 }], 0.1), false);
});

cas('outOfFrame: a single point out is enough; empty or non-finite = no signal', () => {
  assert.equal(R.outOfFrame([{ x: 0, y: 0, z: 0 }, { x: 3, y: 0, z: 0 }]), true);
  assert.equal(R.outOfFrame([]), false);
  assert.equal(R.outOfFrame([{ x: NaN, y: 0, z: 0 }]), false);
});


cas('reading: first read only requests the resumption window', () => {
  const s = R.createReading();
  const l = R.prepareReading(s, 1000);
  assert.deepEqual(l.params, [`since_s=${R.RESUME_S}`]);
  assert.equal(l.reprise, true);
  assert.equal(R.RESUME_S, 5);
});

cas('reading: once tracked, cursors are used and no window', () => {
  const s = R.createReading();
  R.prepareReading(s, 1000);
  R.recordReading(s, { last_id: 42, delivered_at: '2026-10-09T18:00:00.1Z' }, 1100);
  const l = R.prepareReading(s, 3100);
  assert.equal(l.reprise, false);
  assert.deepEqual(l.params, ['after=42', 'delivered_after=2026-10-09T17%3A59%3A57.100Z']);
});

cas('reading: a silence longer than threshold (other tab, hidden page) starts cold again', () => {
  const s = R.createReading();
  R.recordReading(s, { last_id: 42, delivered_at: 'x' }, 1000);
  const l = R.prepareReading(s, 1000 + R.MAX_SILENCE_MS + 1);
  assert.equal(l.reprise, true);
  assert.deepEqual(l.params, [`since_s=${R.RESUME_S}`]);
});

cas('reading: at exact threshold, tracking continues', () => {
  const s = R.createReading();
  R.recordReading(s, { last_id: 7, delivered_at: null }, 1000);
  const l = R.prepareReading(s, 1000 + R.MAX_SILENCE_MS);
  assert.equal(l.reprise, false);
  assert.deepEqual(l.params, ['after=7']);
});

cas('reading: a failed read does not advance cursors', () => {
  const s = R.createReading();
  R.recordReading(s, { last_id: 5, delivered_at: 'a' }, 1000);
  R.prepareReading(s, 3000);
  assert.deepEqual(R.prepareReading(s, 5000).params, ['after=5', 'delivered_after=a']);
});

cas('reading: an empty reply is ignored and leaves the cursors as they were (#2080)', () => {
  const s = R.createReading();
  R.recordReading(s, { last_id: 5, delivered_at: 'a' }, 1000);
  assert.doesNotThrow(() => R.recordReading(s, null, 2000));
  assert.doesNotThrow(() => R.recordReading(s, undefined, 2000));
  assert.deepEqual(R.prepareReading(s, 2500).params, ['after=5', 'delivered_after=a']);
  assert.equal(s.lastMs, 1000);
});

cas('startBase: just before the first replayed message, otherwise the last id', () => {
  assert.equal(R.startBase({ last_id: 90, items: [{ id: 80 }, { id: 85 }] }), 79);
  assert.equal(R.startBase({ last_id: 90, items: [] }), 90);
});

console.log(`${n - echecs}/${n} cas passés`);
if (echecs) throw new Error(`${echecs} failure(s)`);
