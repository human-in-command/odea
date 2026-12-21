// the Network view as a tree, by forces (the human: "a global gravitational model") —
// the stem to the parent is a full spring, siblings repel each other according to
// their mass, the grandparent repels its grandchild; the rest does not belong to the
// tree.
import assert from 'node:assert/strict';

const R = await import(new URL('../../../web/js/network/network-pure.js', import.meta.url));

let n = 0, echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.log(`# ÉCHEC : ${nom}\n#   ${e.message.split('\n')[0]}`); }
}

/** Emma — thread 1 — a, b; Emma — thread 2 — c, and c also in thread 3 (a link
 *  outside the tree). b carries a thread 3 with d. */
function scene() {
  const noeuds = [
    { id: 'L', humain: true }, { id: 'f1', fil: true }, { id: 'f2', fil: true }, { id: 'f3', fil: true },
    { id: 'a' }, { id: 'b' }, { id: 'c' }, { id: 'd' },
  ];
  const liens = [['L', 'f1'], ['L', 'f2'], ['f1', 'a'], ['f1', 'b'], ['f2', 'c'], ['b', 'f3'], ['c', 'f3'], ['f3', 'd']]
    .map(([source, target]) => ({ source, target }));
  return { noeuds, liens };
}
const placer = (noeuds, pos) => {
  for (const n of noeuds) Object.assign(n, { x: 0, y: 0, z: 0, ...pos[n.id], vx: 0, vy: 0, vz: 0 });
  return new Map(noeuds.map((n) => [n.id, n]));
};

cas('the tree exposes the parent of each node (null for Emma)', () => {
  const { noeuds, liens } = scene();
  const h = R.sceneHierarchy(noeuds, liens);
  assert.equal(h.get('L').parent, null);
  assert.equal(h.get('f1').parent, 'L');
  assert.equal(h.get('c').parent, 'f2');
  assert.equal(h.get('d').parent, 'f3');
  assert.equal(h.get('f1').poids, 5);   // f1, a, b, f3, d
});

cas('a stem connects a parent and its child; a thread between two branches is not one', () => {
  const { noeuds, liens } = scene();
  const h = R.sceneHierarchy(noeuds, liens);
  assert.equal(R.treeLink(h, { source: 'f1', target: 'a' }), true);
  assert.equal(R.treeLink(h, { source: { id: 'a' }, target: { id: 'f1' } }), true);
  assert.equal(R.treeLink(h, { source: 'c', target: 'f3' }), false);
});

cas('mass grows with the subtree: 1 for a leaf', () => {
  assert.equal(R.treeMass({ poids: 1 }), 1);
  assert.equal(R.treeMass({ poids: 4 }), 1.7);
  assert.equal(R.treeMass(null), 1);
});

cas('two siblings push apart, the heavier one pushes harder', () => {
  const { noeuds, liens } = scene();
  const h = R.sceneHierarchy(noeuds, liens);
  const p = placer(noeuds, { f1: { x: 50 }, a: { x: 60, y: 10 }, b: { x: 60, y: -10 } });
  const f = R.treeStrength(() => h); f.initialize(noeuds); f(1);
  assert.ok(p.get('a').vy > 0 && p.get('b').vy < 0, 'a et b s’écartent');
  // b carries thread 3 and d (larger mass): a is pushed harder than b
  assert.ok(Math.abs(p.get('a').vy) > Math.abs(p.get('b').vy));
});

cas('nodes on different branches do not repel each other via the tree', () => {
  const { noeuds, liens } = scene();
  const h = R.sceneHierarchy(noeuds, liens);
  // c (thread 2) near a (thread 1), then far: its push does not change
  const vc = (posA) => {
    const p = placer(noeuds, { L: { y: -400 }, f1: { x: -500 }, f2: { x: 500 }, a: posA, c: { x: 0, y: -5 } });
    const f = R.treeStrength(() => h); f.initialize(noeuds); f(1);
    return [p.get('c').vx, p.get('c').vy];
  };
  assert.deepEqual(vc({ x: 0, y: 5 }), vc({ x: -2000, y: 2000 }));
});

cas('the grandparent repels its grandchild without moving itself', () => {
  const { noeuds, liens } = scene();
  const h = R.sceneHierarchy(noeuds, liens);
  const p = placer(noeuds, { L: { x: 0 }, f1: { x: 40 }, a: { x: 30, y: 30 }, b: { x: 200, y: 200 }, f2: { x: -300 } });
  const f = R.treeStrength(() => h); f.initialize(noeuds); f(1);
  assert.ok(p.get('a').vx > 0 && p.get('a').vy > 0, 'a s’éloigne de Emma');
  assert.equal(p.get('L').vx, 0);
});

cas('a node straddling two branches is pushed less by its grandparent', () => {
  const { noeuds, liens } = scene();
  const h = R.sceneHierarchy(noeuds, liens);
  assert.equal(h.get('c').transverses, 1);   // c, of thread 2, is also in thread 3
  assert.equal(h.get('a').transverses, 0);
  // a and c at the same distance from Emma, each far from its sibling or alone
  const p = placer(noeuds, { L: { x: 0 }, f1: { x: -900 }, f2: { x: 900 }, a: { x: 30 }, c: { y: 30 }, b: { x: -2000 }, f3: { x: 5000 } });
  const f = R.treeStrength(() => h); f.initialize(noeuds); f(1);
  assert.ok(p.get('c').vy > 0, 'c s’éloigne quand même de Emma');
  assert.ok(Math.abs(p.get('a').vx / p.get('c').vy - 2) < 0.05, 'deux fois moins pour c');
});

cas('the 3D scene: the push also acts along z', () => {
  const { noeuds, liens } = scene();
  const h = R.sceneHierarchy(noeuds, liens);
  const p = placer(noeuds, { f1: { x: 50 }, a: { x: 60, z: 8 }, b: { x: 60, z: -8 } });
  const f = R.treeStrength(() => h); f.initialize(noeuds); f(1);
  assert.ok(p.get('a').vz > 0 && p.get('b').vz < 0);
});

cas('an unplaced node is left alone', () => {
  const { noeuds, liens } = scene();
  const h = R.sceneHierarchy(noeuds, liens);
  const p = placer(noeuds, { f1: { x: 50 }, a: { x: 60, y: 10 } });
  p.get('b').x = undefined; p.get('L').x = undefined;   // its sibling and its grandparent
  const f = R.treeStrength(() => h); f.initialize(noeuds); f(1);
  assert.equal(p.get('a').vy, 0);
});

console.log(`${n - echecs}/${n} ok`);
process.exit(echecs ? 1 : 0);
