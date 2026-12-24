import { test } from 'node:test';
import assert from 'node:assert/strict';
import { linksOf } from '../../../web/js/network/network-forest-choice-pure.js';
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
