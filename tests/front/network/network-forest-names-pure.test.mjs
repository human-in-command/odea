import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  limitNames, placeForestNames, withMargin, MARGIN_SIDE, MARGIN_VERTICAL, SESSION_NAMES_MAX, THREAD_NAMES_MAX,
} from '../../../web/js/network/network-forest-names-pure.js';

const NOW = 1_000_000;

function item(id, x, rank = 0, over = {}) {
  return { id, kind: 'session', rank, chosen: false, box: { x, y: 0, w: 40, h: 12 }, ...over };
}

test('the margin of the page is three points on the sides and two on top and bottom', () => {
  const m = withMargin({ x: 10, y: 10, w: 40, h: 12 });
  assert.deepEqual(m, { x: 10 - MARGIN_SIDE, y: 10 - MARGIN_VERTICAL, w: 40 + 2 * MARGIN_SIDE, h: 12 + 2 * MARGIN_VERTICAL });
});

test('two names with their margins do not overlap, the first by rank stays', () => {
  const ids = placeForestNames([item('a', 0, 1), item('b', 44, 2)], {}, NOW);
  assert.deepEqual(ids, ['a']);
});

test('a chosen name comes back at once, even when it has just left', () => {
  const items = [item('a', 0, 1), item('b', 44, 2, { chosen: true })];
  const ids = placeForestNames(items, { b: NOW - 10 }, NOW);
  assert.ok(ids.includes('b'));
});

test('a name that left waits its return delay', () => {
  const ids = placeForestNames([item('a', 0, 1)], { a: NOW - 10 }, NOW);
  assert.deepEqual(ids, []);
});

test('opening limits cap the sessions and the discussions shown', () => {
  const sessions = Array.from({ length: SESSION_NAMES_MAX + 3 }, (_, i) => item(`s${i}`, i * 500, i));
  const threads = Array.from({ length: THREAD_NAMES_MAX + 2 }, (_, i) => item(`t${i}`, i * 500, i, { kind: 'thread' }));
  const kept = limitNames([...sessions, ...threads]);
  assert.equal(kept.filter((x) => x.kind === 'session').length, SESSION_NAMES_MAX);
  assert.equal(kept.filter((x) => x.kind === 'thread').length, THREAD_NAMES_MAX);
});
