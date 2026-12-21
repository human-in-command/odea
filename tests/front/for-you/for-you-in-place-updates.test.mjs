// Pure unit tests: "Pour toi" no longer flickers — a re-read updates in place: an
// unchanged card keeps its node, only a new question enters, ages do not count.
//
// COMMAND (from the repository root):
//   node tests/front/for-you/for-you-in-place-updates.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/${f}`, import.meta.url));
let P;
try {
  P = await import(js('for-you/for-you-pure.js'));
} catch (e) { console.error(`FAILED: ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`FAILED: ${nom}\n  ${e.message}`); }
}

const Q = { request_id: 7, content: 'Quel choix ?', options: ['A — x', 'B — y'], recommended: 0, late: false,
  created_at: '2026-10-30T09:00:00Z', thread_id: 3 };
const sig = (cle, s) => ({ cle, sig: s });

// -- signatures -------------------------------------------------------------------

cas('the signature of a question ignores ages', () => {
  assert.equal(P.questionSignature({ ...Q, age_min: 3 }, 'but'), P.questionSignature({ ...Q, age_min: 4 }, 'but'));
});

cas('the signature of a question changes with its content, options, late flag, or thread goal', () => {
  const a = P.questionSignature(Q, 'but');
  assert.notEqual(a, P.questionSignature({ ...Q, content: 'Autre ?' }, 'but'));
  assert.notEqual(a, P.questionSignature({ ...Q, options: ['A — x'] }, 'but'));
  assert.notEqual(a, P.questionSignature({ ...Q, late: true }, 'but'));
  assert.notEqual(a, P.questionSignature(Q, 'autre but'));
  assert.notEqual(a, P.questionSignature(Q, null));
});

cas('the signature of a thread ignores ages but tracks "new" (browser state)', () => {
  const f = { thread_id: 1, subject: 's', last_activity_at: 't', excerpts: [{ excerpt: 'x', age_min: 1 }] };
  const g = { ...f, excerpts: [{ excerpt: 'x', age_min: 2 }] };
  assert.equal(P.threadSignature(f, false), P.threadSignature(g, false));
  assert.notEqual(P.threadSignature(f, false), P.threadSignature(f, true));
  assert.notEqual(P.threadSignature(f, false), P.threadSignature({ ...f, excerpts: [{ excerpt: 'y' }] }, false));
});

// -- comparerCles: what stays, what changes ----------------------------------------

cas('nothing changed: everything stays, order does not move', () => {
  const d = P.compareKeys(new Map([[1, 'a'], [2, 'b']]), [sig(1, 'a'), sig(2, 'b')]);
  assert.deepEqual(d, { gardees: [1, 2], modifiees: [], nouvelles: [], parties: [], ordre: false });
});

cas('a new thread is added, the others keep their node', () => {
  const d = P.compareKeys(new Map([[1, 'a'], [2, 'b']]), [sig(3, 'c'), sig(1, 'a'), sig(2, 'b')]);
  assert.deepEqual(d.nouvelles, [3]);
  assert.deepEqual(d.gardees, [1, 2]);
  assert.equal(d.ordre, false);
});

cas('a gone thread is removed, the others stay', () => {
  const d = P.compareKeys(new Map([[1, 'a'], [2, 'b'], [3, 'c']]), [sig(1, 'a'), sig(3, 'c')]);
  assert.deepEqual(d.parties, [2]);
  assert.deepEqual(d.gardees, [1, 3]);
  assert.deepEqual(d.nouvelles, []);
});

cas('a modified thread is rebuilt without touching the others', () => {
  const d = P.compareKeys(new Map([[1, 'a'], [2, 'b']]), [sig(1, 'a'), sig(2, 'b2')]);
  assert.deepEqual(d.modifiees, [2]);
  assert.deepEqual(d.gardees, [1]);
});

cas('a thread moving up changes the order: kept nodes are repositioned', () => {
  const d = P.compareKeys(new Map([[1, 'a'], [2, 'b']]), [sig(2, 'b'), sig(1, 'a')]);
  assert.deepEqual(d.gardees, [2, 1]);
  assert.equal(d.ordre, true);
});

cas('a new or gone thread does not affect the order of kept threads', () => {
  const d = P.compareKeys(new Map([[1, 'a'], [2, 'b'], [3, 'c']]), [sig(4, 'd'), sig(1, 'a'), sig(3, 'c')]);
  assert.equal(d.ordre, false);
});

cas('nothing drawn, or nothing to draw', () => {
  assert.deepEqual(P.compareKeys(new Map(), [sig(1, 'a')]).nouvelles, [1]);
  assert.deepEqual(P.compareKeys(null, [sig(1, 'a')]).nouvelles, [1]);
  assert.deepEqual(P.compareKeys(new Map([[1, 'a']]), []).parties, [1]);
  assert.equal(P.compareKeys(new Map(), []).ordre, false);
});

// -- actionCarte: the fate of the top card -----------------------------------------

cas('same question, nothing changed: the card stays (node, input, formulas)', () => {
  assert.equal(P.cardAction({ rid: 7, sig: 's' }, { rid: 7, sig: 's' }), 'garder');
});

cas('same question, a field changed: the card is rebuilt without re-entering', () => {
  assert.equal(P.cardAction({ rid: 7, sig: 's' }, { rid: 7, sig: 's2' }), 'refaire');
});

cas('another question, or the first one: only that one enters', () => {
  assert.equal(P.cardAction({ rid: 7, sig: 's' }, { rid: 8, sig: 's' }), 'entrer');
  assert.equal(P.cardAction(null, { rid: 7, sig: 's' }), 'entrer');
});

cas('no more card', () => {
  assert.equal(P.cardAction({ rid: 7, sig: 's' }, null), 'rien');
  assert.equal(P.cardAction(null, null), 'rien');
});

cas('a question entering behind the card does not touch it (same card, its own signature)', () => {
  // The stack receives a more recent question: the top card is the previous one.
  const dessus = P.questionSignature(Q, 'but');
  assert.equal(P.cardAction({ rid: 7, sig: dessus }, { rid: 7, sig: P.questionSignature({ ...Q, age_min: 9 }, 'but') }), 'garder');
});

if (echecs) { console.error(`${echecs} échec(s) sur ${n}`); process.exit(1); }
console.log(`ok — ${n} cas`);
