import test from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { linesOf } from '../../../web/js/network/network-circuit-seating-pure.ts';
import { layoutProjectRadial } from '../../../web/js/network/network-circuit-layout-pure.ts';

const RECORDED_BEFORE_THE_REWRITE = 'f341fdbd5889424cee602a9b42b41961d377b277c5999cecd0df35173e9433a8';

function project(seed) {
  let s = seed;
  const draw = (n) => { s = (Math.imul(s, 1664525) + 1013904223) >>> 0; return Math.floor((s / 4294967296) * n); };
  const members = Array.from({ length: 14 }, (_, i) => ({ id: `s${i}`, code: `c${i}`, launcher: i % 4 === 3 ? `c${i - 3}` : null }));
  const nets = Array.from({ length: 30 }, (_, i) => ({ id: `t${i}`, ends: [...new Set([`s${draw(14)}`, `s${draw(14)}`, ...(i % 5 ? [] : [`s${draw(14)}`, 'out'])])] }));
  return { members, nets, anchors: new Map([['out', { x: 900, z: -300 }]]) };
}

test('the Circuit seats of full projects are unchanged', () => {
  const seats = [3, 11, 29].map((seed) => {
    const { members, nets, anchors } = project(seed);
    const laid = layoutProjectRadial(members, nets, anchors);
    return [[...laid.seats], laid.R];
  });
  assert.equal(createHash('sha256').update(JSON.stringify(seats)).digest('hex'), RECORDED_BEFORE_THE_REWRITE);
});

test('a cost stopped at a limit answers the same question as the whole cost', () => {
  const { nets } = project(5);
  const at = new Map(Array.from({ length: 14 }, (_, i) => [`s${i}`, { x: (i * 73) % 211, z: (i * 131) % 197 }]));
  const lines = linesOf(at, nets), every = lines.members.map((_, k) => k), whole = lines.costOf(every);
  for (const limit of [0, whole / 3, whole - 1, whole, whole + 1, whole * 2]) assert.equal(lines.costOf(every, limit) < limit, whole < limit);
  assert.equal(lines.costOf(every, whole + 1), whole);
});
