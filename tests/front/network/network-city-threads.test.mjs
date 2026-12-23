// the threads of the city on the ground (network-city-threads-pure.js): the ring of a pad, and
// what a gesture picks first.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { PICK, distanceToSegment, firstHit, groundRing, thereAt } from '../../../web/js/network/network-city-threads-pure.js';

test('a ring lies flat', () => {
  const points = groundRing({ x: 0, z: 0 }, 7, 1.3);
  assert.ok(points.every((v, i) => (i % 3 === 1 ? v === 1.3 : Number.isFinite(v))));
});

test('a name is picked before a column, a column before a ring, a ring before a line', () => {
  const hits = [{ kind: PICK.line, miss: 0 }, { kind: PICK.ring, miss: 3 },
    { kind: PICK.column, miss: 5, depth: 2 }, { kind: PICK.column, miss: 5, depth: 1 },
    { kind: PICK.name, miss: 9 }];
  assert.equal(firstHit(hits), hits[4], 'what is read under the pointer is what opens');
  assert.equal(firstHit(hits.slice(0, 4)), hits[3]);
  assert.equal(firstHit(hits.slice(0, 2)), hits[1]);
  assert.equal(firstHit([]), null);
  assert.equal(distanceToSegment(5, 3, 0, 0, 10, 0), 3);
  assert.equal(distanceToSegment(-4, 3, 0, 0, 10, 0), 5);
});

test('a replay shows the threads of the instant: from their first message to their last once closed', () => {
  const thread = (series, more) => ({ state: 'open', series, messages_total: series.reduce((a, n) => a + n, 0), ...more });
  const young = thread([0, 0, 3, 0]), over = thread([0, 2, 0, 0], { state: 'closed' });
  assert.deepEqual([0, 1, 2, 3].map((cut) => thereAt(young, cut)), [false, false, true, true]);
  assert.deepEqual([0, 1, 2, 3].map((cut) => thereAt(over, cut)), [false, true, false, false]);
  assert.equal(thereAt(thread([0, 0, 3, 0], { messages_total: 9 }), 0), true, 'it had spoken before the period');
  assert.equal(thereAt(over, null), true);
  assert.equal(thereAt(null, 2), true);
});
