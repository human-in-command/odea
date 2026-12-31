
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/${f}`, import.meta.url));
const P = await import(js('for-you/for-you-pure.ts'));

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`FAILED: ${nom}\n  ${e.message}`); }
}

const Q = { request_id: 7, content: 'Quel choix ?', options: ['A — x', 'B — y'], recommended: 0, late: false,
  created_at: '2026-10-30T09:00:00Z', thread_id: 3 };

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
  const dessus = P.questionSignature(Q, 'but');
  assert.equal(P.cardAction({ rid: 7, sig: dessus }, { rid: 7, sig: P.questionSignature({ ...Q, age_min: 9 }, 'but') }), 'garder');
});

if (echecs) throw new Error(`${echecs} failure(s)`);
console.log(`ok — ${n} cas`);
