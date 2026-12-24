import { test } from 'node:test';
import assert from 'node:assert/strict';
import { pickAt } from '../../../web/js/network/network-forest-picking.js';

/** A screen of 100 by 100 pixels where a world point (x, _, z) lands at the pixel (x, z). */
class Vector3 {
  constructor(x, y, z) { this.x = x; this.y = y; this.z = z; }
  project() { return { x: (this.x * 2) / 100 - 1, y: 1 - (this.z * 2) / 100, z: 0 }; }
}

const life = { startMs: 0, endMs: 1e15 };
const column = (code, x, z) => ({ chain: [{ ...life, code, sess: null }], place: { x, z } });

/** @returns {any} a view with a choice of the session a1 and two columns: a1 linked, b1 not, both at the same height */
function view() {
  return {
    THREE: { Vector3 }, camera: null, width: 100, height: 100,
    root: { getBoundingClientRect: () => ({ left: 0, top: 0 }) },
    state: { at: 0, pick: null },
    msg: null, currentChoice: { thread: null, root: 'a1' },
    columns: [column('a1', 10, 50), column('b1', 60, 50)],
    names: { els: new Map() },
  };
}

test('with a choice, a click on the column of a session it does not link picks nothing', () => {
  assert.equal(pickAt(view(), 60, 50), null);
});

test('with a choice, a click on the column of a linked session still picks it', () => {
  assert.equal(pickAt(view(), 10, 50), 'a1');
});
