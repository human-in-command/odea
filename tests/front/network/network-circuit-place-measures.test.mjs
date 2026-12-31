
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { circuitWorkShare, families, placeWidth, writtenCounts } from '../../../web/js/network/network-circuit-places-pure.ts';

let born = 0;
const session = (code, launcher = null) => ({ id: `s:${code}`, code, chain: code, launcher, started: ++born });
const team = (code, leaves, launcher = null) => [session(code, launcher),
  ...Array.from({ length: leaves }, (_, i) => session(`${code}-${i}`, code))];

const PROJECT = [...team('po', 2), ...team('screens', 9, 'po'), ...team('server', 4, 'po'),
  ...team('solo', 3), session('alone-1'), session('alone-2')];

test('the height says the work of the last hour, capped, without dropping at a half hour', () => {
  const half = 1_800_000, at = (share) => 10 * half + share * half;
  assert.equal(circuitWorkShare([1800, 0, 0, 0], at(0)), 0);
  assert.equal(circuitWorkShare([0, 900, 450], at(0)), 50);
  assert.equal(circuitWorkShare([1800, 1800, 0], at(0)), 100);
  assert.equal(circuitWorkShare(null, at(0)), 0);
  // twenty minutes of work in each half hour: the same height just before and just after one begins
  const before = circuitWorkShare([1200, 1200, 1200], at(29 / 30)), after = circuitWorkShare([1200, 1200, 1200, 0], at(1));
  assert.ok(Math.abs(before - after) < 4, `${before} then ${after}`);
});

test('a tower widens with the open threads its session wrote in', () => {
  const thread = (state, ...who) => ({ state, sessions: who.map(([code, messages]) => ({ code, messages })) });
  const counts = writtenCounts([thread('open', ['a', 2], ['old', 1], ['b', 0]), thread('open', ['b', 1]),
    thread('closed', ['a', 5])], (code) => (code === 'old' ? 'a' : code));
  assert.deepEqual([...counts], [['a', 1], ['b', 1]]);
  assert.ok(Math.abs(placeWidth(3) / placeWidth(0) - 1.4) < 1e-9);
  assert.equal(placeWidth(1e9) / placeWidth(0), 2.5);
});

test('families indexes handoffCodes so children stay attached after a lead handoff', () => {
  const lead = { id: 's:lead-2', code: 'lead-2', handoffCodes: ['lead-1'], launcher: null, started: 1 };
  const dev = { id: 's:dev', code: 'dev-1', launcher: 'lead-1', started: 2 };
  const { turns, parent } = families([lead, dev]);
  assert.equal(parent.get(dev), lead);
  assert.deepEqual(turns, [lead, dev]);
});
