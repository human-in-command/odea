// what lies on the ground of the city (network-city-streets-pure.js): streets from each
// launcher to those it launched, as wide as the work they serve, and the bases of the leads.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { STREET, cityBases, cityStreets } from '../../../web/js/network/network-city-streets-pure.js';
import { sessionSpacing } from '../../../web/js/network/network-g5-pure.js';

const session = (code, launcher, travaille = false) => ({ id: `s:${code}`, code, launcher, repo: 'atlas', travaille });
const places = new Map([['s:po', { x: 0, z: 0, rank: 2 }], ['s:lead', { x: 100, z: 0, rank: 1 }],
  ['s:a', { x: 200, z: 0 }], ['s:b', { x: 200, z: 100 }], ['s:c', { x: 100, z: 100 }], ['s:d', { x: 100, z: -100 }],
  ['s:idle', { x: -100, z: 0 }]]);
const TEAM = [session('po', null), session('lead', 'po'), session('a', 'lead', true), session('b', 'lead', true),
  session('c', 'lead', true), session('d', 'lead', true), session('idle', 'po')];
const share = (streets, code) => streets.find((s) => s.id === `s:${code}`).width / sessionSpacing();

test('a street widens like the square root of the work it serves', () => {
  const streets = cityStreets(TEAM, places);
  assert.equal(streets.length, 6);
  assert.ok(Math.abs(share(streets, 'a') - STREET.working) < 1e-9);
  assert.ok(Math.abs(share(streets, 'lead') - 0.2) < 1e-9, 'four working below the lead');
  assert.ok(Math.abs(share(streets, 'idle') - STREET.idle) < 1e-9);
  const rest = cityStreets(TEAM.map((s) => ({ ...s, travaille: false })), places);
  assert.ok(Math.abs(share(rest, 'lead') - STREET.idleToLead) < 1e-9);
});

test('a street starts at its launcher, ends at the launched one and bends away from the island', () => {
  const [street] = cityStreets([session('po', null), session('lead', 'po')], places, new Map([['atlas', { x: 50, z: 50 }]]));
  const points = [];
  for (let i = 0; i < street.triangles.length; i += 3) points.push([street.triangles[i], street.triangles[i + 2]]);
  assert.ok(points.some(([x, z]) => Math.hypot(x, z) <= street.width));
  assert.ok(points.some(([x, z]) => Math.hypot(x - 100, z) <= street.width));
  assert.ok(Math.min(...points.map(([, z]) => z)) < -4, 'bent towards the outside');
});

test('no street to an absent launcher, to oneself or to a session without place', () => {
  assert.deepEqual(cityStreets([session('po', 'po'), session('a', 'gone'), session('nowhere', 'po')], places), []);
});

test('a lead stands on a base, filled while its team works', () => {
  const [filled] = cityBases(TEAM, places);
  assert.equal(filled.filled, true);
  assert.equal(filled.lines.length, 2 * 6 * 6);
  const [outline] = cityBases(TEAM.map((s) => ({ ...s, travaille: false })), places);
  assert.equal(outline.filled, false);
  assert.deepEqual(outline.triangles, []);
});

test('a loop of launchers does not count for ever', () => {
  assert.equal(cityStreets([session('a', 'b', true), session('b', 'a')], places).length, 2);
});

test('a street names both its ends, and a lead filtered away has no base', () => {
  assert.equal(cityStreets(TEAM, places).find((s) => s.id === 's:a').from, 's:lead');
  const [base] = cityBases(TEAM, places, (id) => id !== 's:po');
  assert.equal(base.lines.length, 6 * 6);
  assert.deepEqual(cityBases(TEAM, places, () => false), []);
});
