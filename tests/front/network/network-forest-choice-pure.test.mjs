import { test } from 'node:test';
import assert from 'node:assert/strict';
import { answeringHeads, frameOfDiscussion, frameOfSession, linksOf } from '../../../web/js/network/network-forest-choice-pure.js';
import { MINUTE_MS } from '../../../web/js/network/network-forest-messages-pure.js';

const T0 = Date.UTC(2026, 11, 24, 10, 0);
const NOW = T0 + 60 * MINUTE_MS;
const threads = [
  { thread: 1, curves: [{ atMs: T0, people: ['a1', 'b1'] }, { atMs: T0 + 30 * MINUTE_MS, people: ['c1'] }] },
  { thread: 2, curves: [{ atMs: T0 + 10 * MINUTE_MS, people: ['a1', 'd1'] }] },
  { thread: 3, curves: [{ atMs: T0 - 200 * MINUTE_MS, people: ['a1', 'e1'] }] },
];

test('nothing chosen links nothing', () => {
  const links = linksOf({ thread: null, root: null }, threads, NOW);
  assert.equal(links.people.size, 0);
  assert.equal(links.threads.size, 0);
});

test('a chosen discussion lights its people at the instant, not those of another minute', () => {
  const links = linksOf({ thread: 1, root: null }, threads, T0 + 5 * MINUTE_MS);
  assert.deepEqual([...links.people], [['a1', 1], ['b1', 1]]);
  assert.deepEqual([...links.threads], [1]);
  const later = linksOf({ thread: 1, root: null }, threads, T0 + 45 * MINUTE_MS);
  assert.deepEqual([...later.people], [['c1', 1]]);
});

test('a chosen session lights itself, and the participants of its recent discussions at 0.6 only', () => {
  const links = linksOf({ thread: null, root: 'a1' }, threads, NOW);
  assert.equal(links.people.get('a1'), 1);
  assert.equal(links.people.get('b1'), undefined);
  assert.deepEqual([...links.threads], []);
  const talking = linksOf({ thread: null, root: 'a1' }, threads, T0 + 30 * MINUTE_MS);
  assert.deepEqual([...talking.threads].sort(), [1, 2]);
  const soon = linksOf({ thread: null, root: 'a1' }, threads, T0 + 12 * MINUTE_MS);
  assert.equal(soon.people.get('d1'), 0.6);
  assert.equal(soon.people.get('b1'), 0.6);
  assert.deepEqual([...soon.threads].sort(), [1, 2]);
});

test('the view of a discussion holds its people and its top, and the session view stays on the session and its kin', () => {
  const places = [{ x: 0, z: 0 }, { x: 300, z: 0 }];
  const view = frameOfDiscussion(places, 1000, 900);
  assert.equal(view.x, 150);
  assert.equal(view.z, 0);
  assert.ok(view.d >= 1100 && view.d <= 7000);
  assert.ok(view.y <= 1000 - view.d * 0.12 + 1e-9);
  assert.equal(frameOfDiscussion([], 1000, 900), null);
  const alone = frameOfSession([{ x: 5, z: 5 }], 1000, Infinity, Infinity);
  assert.equal(alone.d, 1300);
  assert.equal(alone.x, 5);
  const kin = frameOfSession([{ x: 0, z: 0 }, { x: 800, z: 0 }], 1000, Infinity, 100);
  assert.ok(kin.d > 1300);
});

test('with a choice only the badges of its lineages answer; without one, all do', () => {
  const heads = [{ id: 'a1' }, { id: 'b1' }];
  const links = { people: new Map([['a1', 1]]), threads: new Set() };
  assert.deepEqual(answeringHeads(heads, links), [{ id: 'a1' }]);
  assert.deepEqual(answeringHeads(heads, null), heads);
});
