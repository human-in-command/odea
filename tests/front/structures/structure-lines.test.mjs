import { test } from 'node:test';
import assert from 'node:assert/strict';
import { placeSheet } from '../../../web/js/structures/structure-placement-pure.ts';
import { draftLine, nodeAt, sheetLines } from '../../../web/js/structures/structure-lines-pure.ts';
import { SUPPORT } from './structure-plans.mjs';

const nodes = placeSheet(SUPPORT);
const lines = sheetLines(SUPPORT, nodes);
const of = (thread) => lines.filter((line) => line.thread === thread);
const arrows = (thread) => of(thread).filter((line) => line.head).map((line) => line.node);

test('each participant of a thread is linked to it', () => {
  assert.equal(lines.length, [...SUPPORT.threads, ...SUPPORT.templates].reduce((total, thread) => total + thread.participants.length, 0));
  assert.ok(lines.every((line) => /^M[-\d. ]+ C[-\d. ]+$/.test(line.path)));
});

test('an arrow points at the one above, and only in a standing thread', () => {
  assert.deepEqual(arrows('report'), ['owner']);
  assert.deepEqual(arrows('queue'), ['seat:lead']);
  assert.deepEqual(arrows('help'), ['seat:tech']);
  assert.deepEqual(arrows('blocked'), []);
  assert.deepEqual(arrows('incident'), []);
});

test('a temporary thread and a participant who may enter are told apart', () => {
  assert.ok(of('incident').every((line) => line.temporary));
  assert.ok(of('queue').every((line) => !line.temporary));
  assert.deepEqual(of('gestures').map((line) => line.mayEnter), [false, true]);
});

test('no arrow when one of the two may only enter', () => {
  const talk = (under, over) => ({
    seats: [{ key: 'one' }, { key: 'two', above: 'one' }],
    threads: [{ key: 'talk', participants: [{ party: 'seat', seat: 'one', entry: over }, { party: 'seat', seat: 'two', entry: under }], end: { kind: 'never' } }],
  });
  for (const plan of [talk('may_enter', 'present'), talk('present', 'may_enter')]) {
    assert.ok(sheetLines(plan, placeSheet(plan)).every((line) => !line.head));
  }
});

test('ports sit on the edge of their block and never share a point on a card', () => {
  const blocks = new Map(nodes.map((node) => [node.id, node]));
  const seen = new Set();
  for (const line of lines) {
    const block = blocks.get(line.node);
    const across = Math.abs(line.port.x - block.x) / (block.width / 2);
    const down = Math.abs(line.port.y - block.y) / (block.height / 2);
    assert.ok(Math.abs(Math.max(across, down) - 1) < 1e-9, line.node);
    if (block.kind !== 'seat') continue;
    const point = `${line.port.x} ${line.port.y}`;
    assert.ok(!seen.has(point), point);
    seen.add(point);
  }
});

test('the head starts just outside the port and the curve at its base', () => {
  const [line] = of('queue').filter((entry) => entry.head);
  const distance = (point) => Math.hypot(point.x - line.port.x, point.y - line.port.y);
  assert.equal(distance(line.head.tip), 5);
  const base = { x: (line.head.left.x + line.head.right.x) / 2, y: (line.head.left.y + line.head.right.y) / 2 };
  assert.equal(distance(base), 17);
  assert.ok(line.path.startsWith(`M${Math.round(base.x * 10) / 10} ${Math.round(base.y * 10) / 10} `));
});

test('a straight link leaves each side at right angles with a bounded bend', () => {
  const plan = { seats: [{ key: 'one' }], threads: [{ key: 'talk', participants: [{ party: 'seat', seat: 'one', entry: 'present' }], end: { kind: 'never' } }] };
  const placed = placeSheet(plan, { seats: { one: { x: 0, y: 0 } }, threads: { talk: { x: 0, y: 607 } } });
  assert.equal(sheetLines(plan, placed)[0].path, 'M0 83 C0 233 0 433 0 583');
});

test('a line being drawn leaves the side that faces the pointer', () => {
  const card = { x: 0, y: 0, width: 270, height: 166 };
  assert.deepEqual(draftLine(card, { x: 600, y: 10 }).port, { x: 135, y: 0 });
  assert.deepEqual(draftLine(card, { x: 20, y: -400 }).port, { x: 0, y: -83 });
});

test('the block under a point is found, or none', () => {
  const lead = nodes.find((node) => node.id === 'seat:lead');
  assert.equal(nodeAt(nodes, { x: lead.x + 100, y: lead.y - 60 }).id, 'seat:lead');
  assert.equal(nodeAt(nodes, { x: 99999, y: 0 }), undefined);
});
