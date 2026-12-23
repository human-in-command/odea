// a name read under the mouse stays the target while the mouse stays there, though its card
// opens elsewhere (network-tap-pure.js, `keptName`).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { keptName } from '../../../web/js/network/network-tap-pure.js';

const a = { id: 'a' }, b = { id: 'b' };
const on = { named: false, box: () => ({ left: 10, right: 50, top: 10, bottom: 20 }), there: () => true };

test('the name read stays the target where it was written', () => {
  const first = keptName({ node: a }, null, 30, 15, { ...on, named: true });
  assert.equal(first.hit.node, a);
  assert.equal(keptName(null, first.read, 31, 16, on).hit.node, a, 'nothing is written there any more');
  assert.equal(keptName({ node: b }, first.read, 31, 16, on).hit.node, a, 'a column behind');
  assert.equal(keptName({ node: b }, first.read, 31, 16, { ...on, named: true }).hit.node, b, 'another name came');
});

test('it is let go when the mouse leaves or the session does', () => {
  const { read } = keptName({ node: a }, null, 30, 15, { ...on, named: true });
  assert.deepEqual(keptName(null, read, 80, 15, on), { hit: null, read: null });
  assert.equal(keptName(null, read, 30, 15, { ...on, there: () => false }).hit, null);
});
