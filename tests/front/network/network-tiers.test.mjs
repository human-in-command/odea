// the threads of the Network view on three floors (network-g5-pure.js).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { layoutG5, threadFloor, floorHeights } from '../../../web/js/network/network-g5-pure.js';

test('the rule: human on top, cross-repo in the middle, single repo at the bottom (inverted)', () => {
  assert.equal(threadFloor(true, 2), 'human');
  assert.equal(threadFloor(true, 1), 'human');
  assert.equal(threadFloor(true, 0), 'human');
  assert.equal(threadFloor(false, 1), 'repository');
  assert.equal(threadFloor(false, 0), 'repository');
  assert.equal(threadFloor(false, 3), 'across');
  const e = floorHeights();
  assert.ok(e.human > e.across && e.across > e.repository);
  assert.deepEqual([e.repository, e.across, e.human], [70, 100, 130]);   // inverted
});

test('each thread is placed at its tier height', () => {
  const sessions = [
    { id: 'a0', repo: 'a', pct: 50 }, { id: 'a1', repo: 'a', pct: 10 }, { id: 'b0', repo: 'b', pct: 90 },
  ];
  const threads = [
    { id: 'emma', msgs: 3, members: ['a0', 'b0'], human: true },
    { id: 'interne', msgs: 3, members: ['a0', 'a1'], human: false },
    { id: 'pont', msgs: 3, members: ['a1', 'b0'], human: false },
  ];
  const d = layoutG5({ sessions, threads, humans: [{ id: 'h' }] });
  assert.equal(d.threads.get('emma').y, d.floors.human);
  assert.equal(d.threads.get('interne').y, d.floors.repository);
  assert.equal(d.threads.get('pont').y, d.floors.across);
  assert.equal(d.threads.get('pont').y > d.threads.get('interne').y, true);   // between repositories higher than a single repository
  assert.equal(d.floors.repository, d.floor);
});
