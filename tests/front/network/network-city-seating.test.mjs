
import test from 'node:test';
import assert from 'node:assert/strict';
import { crownPlan } from '../../../web/js/network/network-city-seating-pure.js';

const far = (a, b) => Math.hypot(a.x - b.x, a.z - b.z);
const closest = (at) => {
  const all = [...at.values()];
  let least = Infinity;
  for (let i = 0; i < all.length; i++) for (let j = 0; j < i; j++) least = Math.min(least, far(all[i], all[j]));
  return least;
};
const KIDS = Array.from({ length: 14 }, (_, i) => `k${i}`), GRAND = ['g0', 'g1', 'g2', 'g3'];
const FAMILY = new Map([...KIDS.map((id) => [id, 'lead']), ...GRAND.map((id) => [id, 'k3'])]);
const ALL = ['lead', ...KIDS, ...GRAND, 'alone'];

test('a crown opens with the number of those launched, and a crown inside another turns outwards', () => {
  const { at, R } = crownPlan(ALL, FAMILY, [], 50), lead = at.get('lead');
  assert.equal(at.size, ALL.length);
  assert.ok(far(lead, at.get('k0')) > far(crownPlan(['lead', 'k0', 'k1'], FAMILY, [], 50).at.get('lead'), crownPlan(['lead', 'k0', 'k1'], FAMILY, [], 50).at.get('k0')));
  for (const id of GRAND) assert.ok(far(lead, at.get(id)) > far(lead, at.get('k3')) - 25, id);
  assert.ok(closest(at) > 30, `${closest(at)}`);
  for (const p of at.values()) assert.ok(Math.hypot(p.x, p.z) < R);
});

test('two crowns do not lie over each other', () => {
  const two = new Map([...KIDS.slice(0, 7).map((id) => [id, 'p']), ...KIDS.slice(7).map((id) => [id, 'q'])]);
  const { at } = crownPlan(['p', 'q', ...KIDS], two, [], 50), reach = (lead, own) => Math.max(...own.map((id) => far(at.get(lead), at.get(id))));
  assert.ok(far(at.get('p'), at.get('q')) >= reach('p', KIDS.slice(0, 7)) + reach('q', KIDS.slice(7)));
});

test('on a crown, those who talk stand side by side', () => {
  const kids = KIDS.slice(0, 8), up = new Map(kids.map((id) => [id, 'lead']));
  const nets = [['k0', 'k4'], ['k1', 'k5'], ['k2', 'k6']].map((ends, i) => ({ id: `t${i}`, ends }));
  const { at } = crownPlan(['lead', ...kids], up, nets, 50), side = Math.min(...kids.slice(1).map((id) => far(at.get('k0'), at.get(id))));
  for (const { ends } of nets) assert.ok(far(at.get(ends[0]), at.get(ends[1])) < side * 1.2, ends.join());
});

test('the same city always gives the same places', () => {
  const nets = [{ id: 't', ends: ['k1', 'g2', 'alone'] }];
  assert.deepEqual(crownPlan(ALL, FAMILY, nets, 50), crownPlan(ALL, FAMILY, nets, 50));
});

test('large crowns fill concentric rings calmly without an exaggerated empty center', () => {
  const many = Array.from({ length: 24 }, (_, i) => `c${i}`);
  const parent = new Map(many.map((id) => [id, 'root']));
  const { at } = crownPlan(['root', ...many], parent, [], 60);
  const root = at.get('root');
  const dists = many.map((id) => far(root, at.get(id)));
  const minD = Math.min(...dists), maxD = Math.max(...dists);
  assert.ok(minD < 60 * 1.5, `inner ring stays near root (${minD})`);
  assert.ok(maxD - minD > 60 * 0.8, `multiple concentric rings form (${minD}..${maxD})`);
  assert.ok(closest(at) >= 59.9, `homogeneous spacing (${closest(at)})`);
});
