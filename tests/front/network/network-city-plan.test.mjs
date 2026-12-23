// where sessions and projects stand in the city (network-city-plan-pure.js).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { placeGrounds, planCity } from '../../../web/js/network/network-city-plan-pure.js';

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
  assert.deepEqual(at(planCity(project().map((s, i) => ({ ...s, travaille: i % 2 === 0 }))).m), at(m));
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
