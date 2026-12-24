import test from 'node:test';
import assert from 'node:assert/strict';
import { circuitSeating, circuitShownTracks, circuitSpread, circuitTrackWidth, trackHeat, trackOpacity, CIRCUIT_GROUNDS, CIRCUIT_HUMAN, CIRCUIT_ROUTING } from '../../../web/js/network/network-circuit-tracks-pure.js';
import { ROUND, clearSpot, lengthOf, pointAt, trackRouter, waysOf } from '../../../web/js/network/network-city-tracks-pure.js';
import { placeCircuitGrounds } from '../../../web/js/network/network-city-plan-pure.js';

test('a track is as wide as those who take part, up to a most', () => {
  assert.deepEqual([2, 3, 5, 20].map((n) => Math.round(circuitTrackWidth(n) * 10) / 10), [3, 5.2, 9.6, 10.2]);
});

test('brightness rises with the messages of the last hour, in five steps, the human brighter', () => {
  assert.deepEqual([0, 1, 8, 30, 500].map(trackHeat), [0, 0.2, 0.6, 1, 1]);
  assert.equal(Math.round(trackOpacity(0, false, false) * 1000) / 1000, 0.289);
  assert.equal(Math.round(trackOpacity(1, false, true) * 1000) / 1000, 0.874);
  assert.equal(Math.round(trackOpacity(1, true, true) * 100) / 100, 0.95);
});

test('the room between two sessions shrinks from 30 to 60 sessions', () => {
  assert.deepEqual([1, 30, 45, 60, 200].map((n) => Math.round(circuitSpread(n) * 1000) / 1000), [1.5, 1.5, 1.225, 0.95, 0.95]);
});

const plots = [{ repo: 'a', x: -260, z: 120, R: 150 }, { repo: 'b', x: 260, z: 120, R: 150 }];
const towers = [['a1', -300, 80], ['a2', -220, 80], ['a3', -260, 190], ['a4', -340, 150], ['b1', 220, 90], ['b2', 300, 160], ['b3', 250, 200]]
  .map(([id, x, z]) => ({ id, x, z, r: 12, repo: id[0] })).concat({ id: 'me', x: 0, z: 0, r: CIRCUIT_HUMAN, repo: '' });
const nets = [{ id: 't1', ends: ['a1', 'a2'] }, { id: 't2', ends: ['a1', 'a2', 'a3', 'a4'] }, { id: 't3', ends: ['b1', 'b2', 'b3', 'me'] },
  { id: 't4', ends: ['a2', 'me'] }, { id: 't5', ends: ['b1', 'me'] }, { id: 't6', ends: ['a3', 'b3'] }];
const laid = (how) => { const router = trackRouter(towers, plots, nets, new Map(), how); router.lay(); return router.board; };
const circuit = { ...CIRCUIT_ROUTING, human: 'me' };

const cityBoard = [
  ['t1', [['a1', 80, 2]]],
  ['t2', [['a1', 53, 3], ['a2', 71, 3], ['a3', 74, 3], ['a4', 79, 3]]],
  ['t4', [['a2', 252, 3]]],
  ['t3', [['b1', 47, 3], ['b3', 84, 3], ['b2', 105, 3], ['me', 264, 3]]],
  ['t5', [['b1', 266, 5]]],
  ['t6', [['a3', 517, 3]]],
];

test('without settings the board is the one the city laid before the Circuit had any', () => {
  assert.deepEqual([...laid(undefined)].map(([id, l]) => [id, l.tracks.map((t) => [t.end, Math.round(lengthOf(t.points)), t.points.length])]), cityBoard);
  assert.ok([...laid(undefined).values()].every((l) => l.tracks.every((t) => !t.drawn)));
});

test('tracks of a thread join in a trunk, and a message still has the whole way', () => {
  const board = laid(circuit), joined = [...board.values()].flatMap((l) => l.tracks.filter((t) => t.drawn).map((t) => [l, t]));
  assert.ok(joined.length > 0);
  for (const [l, t] of joined) {
    assert.ok(lengthOf(t.drawn) < lengthOf(t.points));
    const way = waysOf(l, l.sig.split(' ').map((s) => s.slice(0, s.lastIndexOf('@')))).ways.get(t.end);
    assert.deepEqual(way.at(-1), l.pad);
  }
});

test('no two rings overlap, none is under a tower, and a ring of the human stands near the session', () => {
  const board = laid(circuit);
  const hubs = [...board].map(([id, l]) => [id, waysOf(l, l.sig.split(' ').map((s) => s.slice(0, s.lastIndexOf('@')))).hub]);
  for (const [i, [a, p]] of hubs.entries()) {
    for (const [b, q] of hubs.slice(i + 1)) assert.ok(Math.hypot(p.x - q.x, p.z - q.z) >= 2 * ROUND - 1, `${a} and ${b}`);
    for (const t of towers) assert.ok(Math.hypot(p.x - t.x, p.z - t.z) > t.r, `${a} under ${t.id}`);
  }
  for (const [id, session] of [['t4', 'a2'], ['t5', 'b1']]) {
    const hub = hubs.find(([k]) => k === id)[1], s = towers.find((t) => t.id === session);
    assert.ok(Math.hypot(hub.x - s.x, hub.z - s.z) < Math.hypot(hub.x, hub.z), id);
  }
});

test('the grounds leave the human an empty circle, do not overlap, and a held one stays', () => {
  const grounds = [['a', 180], ['b', 120], ['c', 60], ['d', 40]].map(([repo, R]) => ({ repo, R, usual: R * 0.6, x: 0, z: 0 }));
  placeCircuitGrounds(grounds, 45, new Map([['d', { x: 900, z: 900 }]]));
  assert.deepEqual([grounds[3].x, grounds[3].z], [900, 900]);
  for (const [i, g] of grounds.entries()) {
    assert.ok(Math.hypot(g.x, g.z + 40) >= CIRCUIT_GROUNDS.clear + g.R, g.repo);
    for (const o of grounds.slice(i + 1)) assert.ok(Math.hypot(g.x - o.x, g.z - o.z) >= g.R + o.R, `${g.repo} ${o.repo}`);
  }
});

test('a hidden participant leaves the others their whole way, not a branch off a trunk no one draws', () => {
  const tracks = [{ end: 'a', drawn: undefined }, { end: 'b', drawn: 'to the trunk' }, { end: 'c', drawn: 'to the trunk' }];
  const shown = (hidden) => circuitShownTracks(tracks, ['a', 'b', 'c'], (e) => e !== hidden).map((s) => [s.track.end, s.trunk]);
  assert.deepEqual(shown(null), [['a', undefined], ['b', 'to the trunk'], ['c', 'to the trunk']]);
  assert.deepEqual(shown('a'), [['b', undefined], ['c', undefined]]);
});

test('the larger the project, the fewer orders are tried around its crowns', () => {
  assert.deepEqual([4, 20, 28, 40, 62, 200].map((n) => circuitSeating(n).orders), [200, 200, 102, 50, 24, 24]);
});

test('the ring of a track of two reaches the one free stretch, beyond where the city looks', () => {
  const laidNet = { sig: 'a@0 b@1', tracks: [{ net: 'n', end: 'a', points: [{ x: 0, z: 0 }, { x: 400, z: 0 }] }], cells: [], pad: null };
  const wide = [{ id: 'a', repo: 'p', x: 0, z: 0, r: 360 }, { id: 'b', repo: 'p', x: 400, z: 0, r: 12 }];
  const at = pointAt(laidNet.tracks[0].points, clearSpot(laidNet, new Map([['n', laidNet]]), wide, 'me'));
  assert.ok(at.x >= 360 + ROUND && at.x <= 400 - 12 - ROUND, `${at.x}`);
});
