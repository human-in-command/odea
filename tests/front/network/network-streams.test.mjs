// GH #1458: the topology of an island — launcher roots, transversal bridges, stream members — and
// the radial sectors, from closed properties only (spawn parent code, thread members).
// COMMAND: node --test tests/front/network/network-streams.test.mjs
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { SESSIONS, THREADS } from './network-streams-data.mjs';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const {
  classifyTopology, islandRadius, pairKey, placeIsland, radialSectors, tieBetween,
} = await import(STATIC + 'js/network/network-streams-pure.js');

test('the launcher is the root, the session linking two streams a bridge, the others stream members', () => {
  const t = classifyTopology(SESSIONS, THREADS);
  assert.deepEqual(t.roots, [0]);
  assert.deepEqual(t.bridges, [6]);
  assert.deepEqual(t.streams, [[1, 2, 3], [4, 5], [7]]);
  assert.equal(t.roleOf.get(0), 'launcher_root');
  assert.equal(t.roleOf.get(6), 'transversal_bridge');
  assert.equal(t.roleOf.get(2), 'stream_member');
  assert.equal(t.streamIndexOf.get(5), 1);
});

test('sessions that speak only with their launcher link nothing: each is a stream of its own, not a bridge', () => {
  const sessions = [
    { id: 0, code: 'r0', spawnParentCode: null },
    { id: 1, code: 'a1', spawnParentCode: 'r0' },
    { id: 2, code: 'a2', spawnParentCode: 'r0' },
  ];
  const threads = [{ id: 't1', memberIds: [0, 1] }, { id: 't2', memberIds: [0, 2] }];
  const t = classifyTopology(sessions, threads);
  assert.deepEqual(t.roots, [0]);
  assert.deepEqual(t.bridges, []);
  assert.deepEqual(t.streams, [[1], [2]]);
  assert.equal(t.roleOf.get(1), 'stream_member');
});

test('a session that speaks only with the launcher stays a stream of its own beside a real stream', () => {
  const sessions = [
    { id: 0, code: 'r0', spawnParentCode: null },
    { id: 1, code: 'a1', spawnParentCode: 'r0' },
    { id: 2, code: 'a2', spawnParentCode: 'r0' },
    { id: 3, code: 'a3', spawnParentCode: 'r0' },
  ];
  const threads = [{ id: 't1', memberIds: [1, 2] }, { id: 't2', memberIds: [0, 3] }];
  const t = classifyTopology(sessions, threads);
  assert.deepEqual(t.bridges, []);
  assert.deepEqual(t.streams, [[1, 2], [3]]);
});

test('the classification reads no name: renaming every code and shuffling the input changes nothing', () => {
  const rename = (c) => (c ? 'z' + c : c);
  const shuffled = SESSIONS.map((s) => ({ ...s, code: rename(s.code), spawnParentCode: rename(s.spawnParentCode) })).reverse();
  const t = classifyTopology(shuffled, [...THREADS].reverse());
  assert.deepEqual(t.roots, [0]);
  assert.deepEqual(t.bridges, [6]);
  assert.deepEqual(t.streams, [[1, 2, 3], [4, 5], [7]]);
});

test('without two spawned sessions, the session that launched the most is the root; with none there is no root', () => {
  const few = SESSIONS.map((s) => ({ ...s, spawnParentCode: s.id === 1 ? 'r0' : null }));
  assert.deepEqual(classifyTopology(few, THREADS).roots, [0]);
  const none = SESSIONS.map((s) => ({ ...s, spawnParentCode: null }));
  assert.deepEqual(classifyTopology(none, THREADS).roots, []);
});

test('a thread of k members weighs 1/(k-1) between each pair of its members', () => {
  const t = classifyTopology(SESSIONS, THREADS);
  assert.equal(pairKey(2, 1), pairKey(1, 2));
  assert.ok(Math.abs(tieBetween(t, 1, 2) - (1 + 1 / 6)) < 1e-9, 'the pair thread counts 1, the thread of seven 1/6');
  assert.ok(Math.abs(tieBetween(t, 4, 6) - (1 / 3 + 1 / 6)) < 1e-9, 'a thread of four counts 1/3');
  assert.ok(tieBetween(t, 1, 2) > tieBetween(t, 4, 6), 'a wide thread ties less than a pair');
  assert.equal(tieBetween(t, 7, 1), 0);
});

test('the sectors are disjoint, ordered by earliest member, and never swap when a stream grows', () => {
  const { sectors, order } = radialSectors([[1, 2, 3], [4, 5], [7]]);
  const multi = sectors.filter((s) => !s.solo);
  assert.equal(multi.length, 2);
  assert.ok(multi[0].a1 <= multi[1].a0 || multi[1].a1 <= multi[0].a0, 'disjoint sectors');
  assert.deepEqual(order, [1, 4]);
  const grown = radialSectors([[1, 2, 3, 8], [4, 5], [7]], order);
  assert.deepEqual(grown.sectors.filter((s) => !s.solo).map((s) => s.id), multi.map((s) => s.id));
  const earlier = radialSectors([[0, 4, 5], [1, 2, 3]], [1, 4]);
  assert.deepEqual(earlier.order, [1, 0], 'seen streams keep their rank, even when a new earlier member joins');
});

test('many streams keep sectors of a positive span, disjoint and inside the arc', () => {
  const streams = Array.from({ length: 30 }, (_, i) => [i * 2 + 1, i * 2 + 2]);
  const { sectors } = radialSectors(streams);
  assert.equal(sectors.length, 30);
  for (const s of sectors) assert.ok(s.a1 > s.a0, 'positive span');
  for (let i = 1; i < sectors.length; i++) assert.ok(sectors[i].a0 >= sectors[i - 1].a1, 'disjoint');
});

test('the island radius never shrinks and the apex root sits a little off the human axis', () => {
  assert.ok(islandRadius(30) > islandRadius(5));
  assert.equal(islandRadius(5, 400), 400);
  const { slots } = placeIsland(SESSIONS, THREADS);
  const root = slots.get(0);
  assert.equal(root.sectorId, 'apex');
  assert.ok(root.lz < 0 && Math.abs(root.lx) > 1, 'north, offset from the axis');
});

test('every session gets one slot, in its sector, the bridges on the border', () => {
  const { slots } = placeIsland(SESSIONS, THREADS);
  assert.equal(slots.size, SESSIONS.length);
  assert.equal(slots.get(6).sectorId, 'border-w');
  assert.equal(slots.get(1).sectorId, slots.get(2).sectorId);
  assert.notEqual(slots.get(1).sectorId, slots.get(4).sectorId);
  for (const slot of slots.values()) assert.ok(Number.isFinite(slot.lx) && Number.isFinite(slot.lz));
});

test('placing twice gives the same slots', () => {
  const a = placeIsland(SESSIONS, THREADS);
  const b = placeIsland(SESSIONS, THREADS, { previousOrder: a.order, previousRadius: a.radius });
  assert.deepEqual([...b.slots], [...a.slots]);
});
