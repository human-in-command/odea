// the lots the city draws its columns in (network-city-batches-pure.js): one per opacity, the
// color on each vertex, and nothing redrawn while nothing changes.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { fadeInPlace } from '../../../web/js/network/network-birth.js';
import { lotsOf, lotsSignature } from '../../../web/js/network/network-city-batches-pure.js';

const shape = [0, 0, 0, 1, -1, 0, 0, -1, 1], uv = [0, 0, 1, 0, 0, 1];
const copy = (over) => ({ x: 10, y: 5, z: 20, w: 2, h: 4, color: { r: 1, g: 0, b: 0 }, opacity: 0.6, ...over });

test('copies of one opacity make one lot, each at its place and in its color', () => {
  const lots = lotsOf(shape, uv, [copy(), copy({ x: 100, color: { r: 0, g: 1, b: 0 }, opacity: 0.601 }),
    copy({ opacity: 0.1 })]);
  assert.equal(lots.length, 2);
  const [bright] = lots;
  assert.deepEqual([...bright.position.slice(0, 6)], [10, 5, 20, 12, 1, 20]);
  assert.deepEqual([...bright.position.slice(9, 12)], [100, 5, 20]);
  assert.deepEqual([...bright.color.slice(9, 12)], [0, 1, 0]);
  assert.equal(bright.uv.length, 2 * uv.length);
  assert.ok(Math.abs(bright.opacity - 0.6) < 1e-9);
});

test('a copy too faint to show is left out, and a shape without texture has none', () => {
  assert.deepEqual(lotsOf(shape, uv, [copy({ opacity: 0.001 })]), []);
  assert.equal(lotsOf(shape, null, [copy()])[0].uv, null);
});

test('the signature changes with what shows and not with what does not', () => {
  const same = lotsSignature([copy()]);
  assert.equal(lotsSignature([copy({ x: 10.001, opacity: 0.601 })]), same);
  for (const over of [{ x: 11 }, { h: 5 }, { opacity: 0.3 }, { color: { r: 0, g: 0, b: 1 } }]) {
    assert.notEqual(lotsSignature([copy(over)]), same);
  }
});

test('a departing column is drawn by its copy, which the lots no longer hold', () => {
  globalThis.requestAnimationFrame = () => 0;
  const material = (lotted) => ({ opacity: 1, visible: false, userData: lotted ? { lotted: true } : {},
    clone() { return { ...this, userData: { ...this.userData } }; } });
  const parts = [{ material: material(true) }, { material: material(false) }];
  const grp = { visible: true, clone: () => ({ traverse: (f) => parts.forEach((o) => f(o)) }) };
  fadeInPlace({ add() {}, remove() {} }, grp);
  assert.deepEqual(parts.map((o) => o.material.visible), [true, false]);
});


test('a shape narrows toward its top, leans toward its foot and takes a tint by side', () => {
  const side = [1, 0, 0, 0, -1, 1, 1, -1, 0];
  const [lot] = lotsOf(side, null, [copy({ w: 4, wTop: 2, bx: 7, bz: -3, shaded: true })]);
  assert.deepEqual([...lot.position.slice(0, 3)], [12, 5, 20], 'at the top: wTop, not leaning');
  assert.deepEqual([...lot.position.slice(6, 9)], [21, 1, 17], 'at the foot: w, leaning');
  assert.ok(lot.color[0] < 1 && lot.color[0] > 0.6 && lot.color[0] === lot.color[3]);
  assert.notEqual(lotsSignature([copy({ wTop: 2 })]), lotsSignature([copy({ wTop: 3 })]));
  assert.notEqual(lotsSignature([copy({ bx: 1 })]), lotsSignature([copy({ bx: 2 })]));
});
