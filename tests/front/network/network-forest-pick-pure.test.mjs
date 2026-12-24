import { test } from 'node:test';
import assert from 'node:assert/strict';
import { pickTarget } from '../../../web/js/network/network-forest-pick-pure.js';

const line = { id: 'thread:3', points: [{ x: 0, y: 100 }, { x: 200, y: 100 }] };
const column = { id: 'a1', x: 50, y: 110 };
const name = { id: 'thread:3', x: 40, y: 90, w: 60, h: 20 };

test('a name is picked first, even over a line or a column under it', () => {
  const hit = pickTarget({ names: [name], lines: [line], columns: [{ ...column, x: 45, y: 95 }] }, 45, 95, 14);
  assert.deepEqual(hit, { kind: 'name', id: 'thread:3' });
  assert.deepEqual(pickTarget({ names: [name], lines: [], columns: [] }, 102, 111, 14), { kind: 'name', id: 'thread:3' });
  assert.equal(pickTarget({ names: [name], lines: [], columns: [] }, 104, 111, 14), null);
});

test('a line within six pixels is picked before the column, beyond six it is not', () => {
  assert.deepEqual(pickTarget({ names: [], lines: [line], columns: [column] }, 50, 105, 14), { kind: 'line', id: 'thread:3' });
  assert.deepEqual(pickTarget({ names: [], lines: [line], columns: [column] }, 50, 103, 14), { kind: 'line', id: 'thread:3' });
  assert.deepEqual(pickTarget({ names: [], lines: [line], columns: [column] }, 50, 108, 14), { kind: 'column', id: 'a1' });
});

test('a column is picked within its reach, nothing beyond it', () => {
  assert.deepEqual(pickTarget({ names: [], lines: [], columns: [column] }, 60, 115, 14), { kind: 'column', id: 'a1' });
  assert.equal(pickTarget({ names: [], lines: [], columns: [column] }, 200, 300, 14), null);
});

test('a project name picks nothing of its own: its id is null', () => {
  assert.deepEqual(pickTarget({ names: [{ id: null, x: 0, y: 0, w: 10, h: 10 }], lines: [], columns: [] }, 5, 5, 14), { kind: 'name', id: null });
});

test('a head within thirteen pixels is picked after a name and before a line or a column', () => {
  const head = { id: 'a1', x: 50, y: 98 };
  assert.deepEqual(pickTarget({ names: [], heads: [head], lines: [line], columns: [column] }, 50, 100, 14), { kind: 'head', id: 'a1' });
  assert.deepEqual(pickTarget({ names: [], heads: [head], lines: [line], columns: [column] }, 50, 111, 14), { kind: 'head', id: 'a1' });
  assert.deepEqual(pickTarget({ names: [], heads: [{ id: 'a1', x: 50, y: 60 }], lines: [line], columns: [] }, 50, 97, 14), { kind: 'line', id: 'thread:3' });
  assert.deepEqual(pickTarget({ names: [name], heads: [head], lines: [], columns: [] }, 45, 95, 14), { kind: 'name', id: 'thread:3' });
});

test('beyond thirteen pixels a head is not picked', () => {
  assert.deepEqual(pickTarget({ names: [], heads: [{ id: 'a1', x: 50, y: 60 }], lines: [], columns: [] }, 50, 74, 14), null);
});
