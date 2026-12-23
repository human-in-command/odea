// the threads of the city on the ground (network-city-threads-pure.js): which show, their
// flat shapes, the piece a message lights, and what a gesture picks first.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { MESSAGE_SHARE, PICK, crossingThreads, distanceToSegment, firstHit, groundLine, groundRing,
  fittedRadius, leastWidth, messageSpan, threadShown } from '../../../web/js/network/network-city-threads-pure.js';

test('from afar only the human, active and cross-project threads show, and a passing message', () => {
  assert.equal(threadShown(), false);
  for (const why of ['human', 'active', 'crossing', 'close', 'picked', 'passing']) {
    assert.equal(threadShown({ [why]: true }), true);
  }
});

test('a thread crosses projects when its sessions stand in two, whoever else takes part', () => {
  const lines = [{ thread: 'a', repo: 'x' }, { thread: 'a', repo: null }, { thread: 'a', repo: 'x' },
    { thread: 'b', repo: 'x' }, { thread: 'b', repo: 'y' }];
  assert.deepEqual([...crossingThreads(lines)], ['b']);
});

test('lines and rings lie flat, and a dashed line leaves gaps', () => {
  const a = { x: 0, z: 0 }, b = { x: 100, z: 0 };
  const whole = groundLine(a, b, 2, 1.3), dashed = groundLine(a, b, 2, 1.3, true);
  assert.equal(whole.length, 18);
  assert.equal(dashed.length, 18 * 10);
  for (const points of [whole, dashed, groundRing(a, 7, 1.3)]) {
    assert.ok(points.every((v, i) => (i % 3 === 1 ? v === 1.3 : Number.isFinite(v))));
  }
  assert.deepEqual(groundLine(a, a, 2, 1.3), []);
});

test('a message lights a piece of its line behind its head, whichever way it goes', () => {
  const [from, to] = messageSpan(0.5, 0.49);
  assert.ok(to === 0.5 && Math.abs(to - from - MESSAGE_SHARE) < 1e-9 && from < to);
  const [back, head] = messageSpan(0.5, 0.51);
  assert.ok(head === 0.5 && back > head);
  assert.deepEqual(messageSpan(0.05, 0.04), [0, 0.05]);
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

test('the least width of a line follows the distance by steps', () => {
  assert.equal(leastWidth(2), leastWidth(2.05));
  assert.ok(leastWidth(4) > 1.8 * leastWidth(2));
  assert.ok(Math.abs(leastWidth(3) / 3 - 1.3) < 0.1);
  assert.equal(leastWidth(0), 0);
});

test('a ring shrinks to stay clear of its neighbor, down to a least size', () => {
  const at = { x: 0, z: 0 };
  assert.equal(fittedRadius(at, [at], 7, 3.5), 7);
  assert.equal(fittedRadius(at, [at, { x: 11, z: 0 }], 7, 3.5), 5);
  assert.equal(fittedRadius(at, [{ x: 2, z: 0 }], 7, 3.5), 3.5);
});
