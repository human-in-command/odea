// Pure unit tests: whom the Network view highlights when hovering a node
// (neighborhood-pure.js — no import, neither DOM nor network).
//
// COMMAND (from the repository root):
//   node tests/front/threads/network-neighborhood.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/threads/neighborhood-pure.js', import.meta.url));
let P;
try { P = await import(chemin); } catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

// A speaks in t:1 and t:2, B in t:1, C in t:2, D in t:3 (outside the neighborhood),
// the human h:emma in t:1.
const liens = [
  { source: 'A', target: 't:1' }, { source: 'A', target: 't:2' },
  { source: 'B', target: 't:1' }, { source: 'C', target: 't:2' },
  { source: 'D', target: 't:3' }, { source: 'h:emma', target: 't:1' },
];
const lien = (s, t) => liens.find((l) => l.source === s && l.target === t);
const tri = (s) => [...s].sort();

cas('hovering a session: itself, its threads, and participants of those threads', () => {
  const v = P.hoverNeighborhood('A', liens);
  assert.deepEqual(tri(v.noeuds), ['A', 'B', 'C', 'h:emma', 't:1', 't:2']);
});

cas('hovering a session: links of highlighted threads, not others', () => {
  const v = P.hoverNeighborhood('A', liens);
  assert.ok(liens.filter((l) => l.target !== 't:3').every((l) => v.liens.has(l)));
  assert.ok(!v.liens.has(lien('D', 't:3')));
});

cas('hovering the human: same two levels', () => {
  const v = P.hoverNeighborhood('h:emma', liens);
  assert.deepEqual(tri(v.noeuds), ['A', 'B', 'h:emma', 't:1']);
  assert.ok(v.liens.has(lien('B', 't:1')));
  assert.ok(!v.liens.has(lien('C', 't:2')) && !v.liens.has(lien('A', 't:2')));
});

cas('hovering a thread: unchanged (the thread and its participants, its links only)', () => {
  const v = P.hoverNeighborhood('t:2', liens);
  assert.deepEqual(tri(v.noeuds), ['A', 'C', 't:2']);
  assert.equal(v.liens.size, 2);
  assert.ok(v.liens.has(lien('A', 't:2')) && v.liens.has(lien('C', 't:2')));
  assert.ok(!v.liens.has(lien('A', 't:1')));
});

cas('session with no thread: itself only', () => {
  const v = P.hoverNeighborhood('Z', liens);
  assert.deepEqual(tri(v.noeuds), ['Z']);
  assert.equal(v.liens.size, 0);
});

cas('a neighbor thread of a thread is not added (never a 3rd level)', () => {
  const v = P.hoverNeighborhood('C', liens);   // C -> t:2 -> A; not t:1
  assert.deepEqual(tri(v.noeuds), ['A', 'C', 't:2']);
  assert.ok(!v.noeuds.has('t:1'));
});

if (echecs) { console.error(`${echecs}/${n} échec(s)`); process.exit(1); }
console.log(`ok : ${n} cas`);
