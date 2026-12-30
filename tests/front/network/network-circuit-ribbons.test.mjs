import test from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { ribbonMemory } from '../../../web/js/network/network-circuit-tracks-pure.ts';

const RECORDED_BEFORE_THE_REWRITE = 'bd7d610c529eab82ed5246c3f34a717749724c0aa94690e7bfafd877c7f1b97e';
const COUNT = 250;

function scene() {
  let s = 7;
  const draw = (n) => { s = (Math.imul(s, 1664525) + 1013904223) >>> 0; return Math.floor((s / 4294967296) * n); };
  const hubs = Array.from({ length: 60 }, () => ({ x: (draw(16) - 8) * 40, z: (draw(16) - 8) * 40 }));
  const items = Array.from({ length: COUNT }, (_, i) => {
    const from = hubs[draw(hubs.length)], to = hubs[draw(hubs.length)];
    const bend = Math.min(Math.abs(to.x - from.x), Math.abs(to.z - from.z));
    const corner = { x: from.x + Math.sign(to.x - from.x) * bend, z: from.z + Math.sign(to.z - from.z) * bend };
    const elbow = { x: to.x, z: corner.z };
    const way = [from, corner, ...(i % 3 ? [elbow] : []), to].map((p, k) => ({ x: p.x + (k === 1 && i % 5 === 0 ? 0.4 : 0), z: p.z }));
    return { way, width: [3.2, 4, 5.6][draw(3)], priority: draw(12) * 9.5 };
  });
  return { items, hubs };
}

const hash = (ribbons) => createHash('sha256').update(JSON.stringify(ribbons.map((r) => [r.index, r.points, r.normals]))).digest('hex');

test('the Circuit ribbons of a full-size scene are unchanged', () => {
  const { items, hubs } = scene();
  const ribbons = ribbonMemory()(items, hubs, 1.5);
  assert.ok(ribbons.length > COUNT / 2);
  assert.equal(hash(ribbons), RECORDED_BEFORE_THE_REWRITE);
});

test('the same tracks are not laid twice, whatever their priority values', () => {
  const { items, hubs } = scene(), lay = ribbonMemory();
  const first = lay(items, hubs, 1.5);
  const again = items.map((t) => ({ ...t, way: t.way.map((p) => ({ ...p })), priority: t.priority * 2 + 1 }));
  assert.equal(lay(again, hubs, 1.5), first);
});

test('a moved track or a new order of priority lays the ribbons again', () => {
  const { items, hubs } = scene(), lay = ribbonMemory();
  const first = lay(items, hubs, 1.5);
  const moved = items.map((t, i) => (i ? t : { ...t, way: t.way.map((p) => ({ x: p.x + 40, z: p.z })) }));
  assert.notEqual(lay(moved, hubs, 1.5), first);
  assert.notEqual(lay(items.map((t, i) => (i === COUNT - 1 ? { ...t, priority: 999 } : t)), hubs, 1.5), first);
  assert.equal(lay(items, hubs, 1.5), first);
});
