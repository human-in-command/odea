
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { placeCircuitGrounds, placeGrounds, planCity } from '../../../web/js/network/network-city-plan-pure.js';
import { G5 } from '../../../web/js/network/network-g5-measures-pure.js';

const session = (code, launcher, started, extra = {}) => ({ id: `s:${code}`, code, launcher, started, chain: code, repo: 'atlas', ...extra });
const project = () => {
  const out = [session('po', null, 1)];
  for (let t = 0; t < 3; t++) {
    out.push(session(`lead${t}`, 'po', 10 + t));
    for (let k = 0; k < 6; k++) out.push(session(`dev${t}${k}`, `lead${t}`, 100 + t * 10 + k));
  }
  return out;
};
const at = (m) => new Map(m.map((n) => [n.code, { x: n.lx, z: n.lz }]));
const far = (a, b) => Math.hypot(a.x - b.x, a.z - b.z);

test('the one who leads stands in the middle, each team around its own lead', () => {
  const { m, R } = planCity(project()), p = at(m);
  assert.deepEqual(p.get('po'), { x: 0, z: 0 });
  assert.deepEqual(m.filter((n) => n.head).map((n) => n.code), ['po']);
  for (let t = 0; t < 3; t++) for (let k = 0; k < 6; k++) {
    const own = far(p.get(`dev${t}${k}`), p.get(`lead${t}`));
    for (const o of [0, 1, 2]) if (o !== t) assert.ok(own < far(p.get(`dev${t}${k}`), p.get(`lead${o}`)));
  }
  for (const q of p.values()) assert.ok(Math.hypot(q.x, q.z) <= R);
});

test('two sessions never share a spot, and who works changes nothing', () => {
  const { m } = planCity(project()), all = [...at(m).values()];
  for (let i = 0; i < all.length; i++) for (let j = i + 1; j < all.length; j++) assert.ok(far(all[i], all[j]) > 30);
  assert.deepEqual(at(planCity(project().map((s, i) => ({ ...s, working: i % 2 === 0 }))).m), at(m));
});

test('a seat is kept while the page is open: newcomers and departures move no one', () => {
  const first = planCity(project()), before = at(first.m);
  const more = planCity([...project().filter((s) => s.code !== 'dev00'), session('new', 'lead1', 500)], undefined, first.kept), after = at(more.m);
  for (const [code, p] of after) if (code !== 'new') assert.deepEqual(p, before.get(code));
  assert.ok(far(after.get('new'), after.get('lead1')) < far(after.get('new'), after.get('lead0')));
  assert.equal(more.R, first.R);
});

test('the two largest grounds stand on each side, none under the human or on another', () => {
  const grounds = [400, 380, 150, 120, 60, 60, 60].map((R, i) => ({ repo: `p${i}`, R, x: 0, z: 0 }));
  placeGrounds(grounds, 45, new Map());
  assert.ok(grounds[0].x < 0 && grounds[1].x > 0);
  for (const g of grounds) {
    assert.ok(Math.hypot(g.x, g.z) >= g.R + 40, 'the middle stays free');
    assert.ok(Math.hypot(g.x, g.z + 290) >= g.R + 75, 'and what stands behind the human');
    for (const o of grounds) if (o !== g) assert.ok(Math.hypot(g.x - o.x, g.z - o.z) >= g.R + o.R + 44.9);
  }
  const again = grounds.map((g) => ({ ...g, x: 0, z: 0 }));
  placeGrounds(again, 45, new Map(grounds.map((g) => [g.repo, { x: g.x, z: g.z }])));
  assert.deepEqual(again, grounds, 'a ground already placed does not move');
});

test('planCity keeps freeSpot centered on the lead when growing size for a crowded team', () => {
  const base = [session('po', null, 1), session('lead', 'po', 2)];
  for (let i = 0; i < 6; i++) base.push(session(`d${i}`, 'lead', 10 + i));
  const rule = { ...G5, circuit: true };
  const first = planCity(base, rule);
  const leadAt = { x: first.kept.seats.get('lead').x, z: first.kept.seats.get('lead').z };
  const tightKept = { size: Math.max(first.R * 0.8, Math.hypot(leadAt.x, leadAt.z) + 10), seats: first.kept.seats };
  const extra = Array.from({ length: 10 }, (_, i) => session(`extra${i}`, 'lead', 100 + i));
  const grown = planCity([...base, ...extra], rule, tightKept);
  const meanDistToLead = extra.reduce((s, e) => s + far(grown.kept.seats.get(e.code), leadAt), 0) / extra.length;
  const meanDistToOrigin = extra.reduce((s, e) => s + far(grown.kept.seats.get(e.code), { x: 0, z: 0 }), 0) / extra.length;
  assert.ok(meanDistToLead < meanDistToOrigin + 15, `lead ${meanDistToLead} vs origin ${meanDistToOrigin}`);
});

test('planCity is invariant to nets and ends ordering, and placeCircuitGrounds stays left/right stable within 40-unit R buckets', () => {
  const members = project();
  const nets = [
    { id: 'n1', ends: ['s:dev12', 's:dev00', 's:lead2'] },
    { id: 'n2', ends: ['s:dev25', 's:dev10'] },
  ];
  const rev = [...nets].reverse().map((n) => ({ id: n.id, ends: [...n.ends].reverse() }));
  assert.deepEqual(planCity(members.map((s) => ({ ...s })), { ...G5, nets: rev, circuit: true }),
    planCity(members.map((s) => ({ ...s })), { ...G5, nets, circuit: true }));

  const tabA = [{ repo: 'alpha', R: 198, usual: 170, x: 0, z: 0 }, { repo: 'beta', R: 204, usual: 175, x: 0, z: 0 }];
  const tabB = [{ repo: 'alpha', R: 204, usual: 175, x: 0, z: 0 }, { repo: 'beta', R: 198, usual: 170, x: 0, z: 0 }];
  placeCircuitGrounds(tabA, 56, new Map());
  placeCircuitGrounds(tabB, 56, new Map());
  assert.equal(Math.sign(tabA[0].x), Math.sign(tabB[0].x));
  assert.equal(Math.sign(tabA[1].x), Math.sign(tabB[1].x));
});
