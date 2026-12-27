
import test from 'node:test';
import assert from 'node:assert/strict';
import { crownPlan, settle } from '../../../web/js/network/network-city-seating-pure.js';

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

test('crownPlan recenters asymmetric trees and places orphan roots in real free space rather than outside reach', () => {
  const deep = ['po', 'leadA', 'a1', 'a2', 'a3', 'a4', 'a5', 'a6', 'orphan'];
  const parent = new Map([['leadA', 'po'], ['a1', 'leadA'], ['a2', 'leadA'], ['a3', 'leadA'], ['a4', 'leadA'], ['a5', 'leadA'], ['a6', 'leadA']]);
  const { at, R } = crownPlan(deep, parent, [], 50);
  const xs = [...at.values()].map((p) => p.x), zs = [...at.values()].map((p) => p.z);
  const midX = (Math.min(...xs) + Math.max(...xs)) / 2, midZ = (Math.min(...zs) + Math.max(...zs)) / 2;
  assert.ok(Math.hypot(midX, midZ) < 25, `centered (${midX}, ${midZ})`);
  assert.ok(far(at.get('po'), at.get('orphan')) < R * 1.1, `orphan ${far(at.get('po'), at.get('orphan'))} inside R=${R}`);
  assert.ok(closest(at) >= 49.9);
});

test('settle keeps a lead and its devs welded together even when a jump avoids crossings', () => {
  const from = new Map([
    ['lead', { x: -120, z: 0 }], ['d1', { x: -150, z: 60 }], ['d2', { x: -150, z: -60 }],
    ['other1', { x: 120, z: 60 }], ['other2', { x: 120, z: -60 }], ['far', { x: 220, z: 0 }],
  ]);
  const nets = [
    { id: 'n1', ends: ['lead', 'other1'] }, { id: 'n2', ends: ['d1', 'other2'] }, { id: 'n3', ends: ['d2', 'other1'] },
    { id: 'n4', ends: ['lead', 'far'] },
  ];
  const kin = [['d1', 'lead'], ['d2', 'lead']];
  const to = settle(from, nets, { R: 300, least: 50, travel: 0.2, crossing: 150, kin });
  assert.ok(far(to.get('lead'), to.get('d1')) < 140);
  assert.ok(far(to.get('lead'), to.get('d2')) < 140);
});

test('crownPlan and settle are strictly invariant to nets and ends order', () => {
  const nets = [
    { id: 't1', ends: ['k4', 'k0', 'g1'] },
    { id: 't2', ends: ['alone', 'k2'] },
    { id: 't3', ends: ['g3', 'k5'] },
  ];
  const reversed = [...nets].reverse().map((n) => ({ id: n.id, ends: [...n.ends].reverse() }));
  assert.deepEqual(crownPlan(ALL, FAMILY, reversed, 50), crownPlan(ALL, FAMILY, nets, 50));
  const base = crownPlan(ALL, FAMILY, nets, 50).at;
  assert.deepEqual(
    settle(base, reversed, { R: 300, least: 45, travel: 0.2, crossing: 150 }),
    settle(base, nets, { R: 300, least: 45, travel: 0.2, crossing: 150 }),
  );
});

test('order penalizes spread so multi-crown discs stay compact instead of stretching into a bar', () => {
  const parent = new Map([
    ['l1', 'p1'], ['a0', 'l1'], ['a1', 'l1'], ['a2', 'l1'], ['a3', 'l1'],
    ['l2', 'p2'], ['b0', 'l2'], ['b1', 'l2'], ['b2', 'l2'], ['b3', 'l2'],
  ]);
  const who = ['p1', 'l1', 'a0', 'a1', 'a2', 'a3', 'p2', 'l2', 'b0', 'b1', 'b2', 'b3'];
  const nets = [{ id: 'n1', ends: ['a0', 'b0'] }, { id: 'n2', ends: ['a1', 'b1'] }];
  const { at } = crownPlan(who, parent, nets, 50);
  const xs = [...at.values()].map((p) => p.x), zs = [...at.values()].map((p) => p.z);
  const w = Math.max(...xs) - Math.min(...xs), h = Math.max(...zs) - Math.min(...zs);
  assert.ok(Math.max(w, h) / Math.max(1, Math.min(w, h)) < 2.4, `aspect ${w.toFixed(1)} x ${h.toFixed(1)}`);
});
