// the splitting into slices of the mounting of a thread (mounting-pure.js).
import test from 'node:test';
import assert from 'node:assert/strict';

import { slice, EVERYTHING } from '../../../web/js/messages/mounting-pure.js';

// Each rendering "lasts" `cout` ms on a fake clock.
function monde(cout) {
  let t = 0;
  return { rendre: (i) => { t += cout; return i; }, maintenant: () => t };
}

const reglage = { budgetMs: 12, min: 2, max: 5 };

test('end of thread first, in thread order, with nothing missing', () => {
  const m = monde(1);
  let fin = 12;
  const tranches = [];
  while (fin > 0) {
    const r = slice(fin, m.rendre, m.maintenant, reglage);
    fin = r.debut;
    tranches.push(r.elements);
  }
  assert.deepEqual(tranches, [[7, 8, 9, 10, 11], [2, 3, 4, 5, 6], [0, 1]]);
});

test('slow render: slice stops at budget, never below minimum', () => {
  const lent = monde(50);
  assert.deepEqual(slice(10, lent.rendre, lent.maintenant, reglage).elements, [8, 9]);
  const moyen = monde(5);
  assert.deepEqual(slice(10, moyen.rendre, moyen.maintenant, reglage).elements, [7, 8, 9]);
});

test('EVERYTHING renders the entire thread in one pass', () => {
  const m = monde(1000);
  const r = slice(30, m.rendre, m.maintenant, EVERYTHING);
  assert.equal(r.elements.length, 30);
  assert.equal(r.debut, 0);
});
