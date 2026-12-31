import test from 'node:test';
import assert from 'node:assert/strict';

const load = (path) => import(new URL(`../../../web/js/${path}`, import.meta.url));
const { packView, unpackView } = await load('network/network-names-hidden-pure.ts');
const { NO_REPOSITORY } = await load('network/network-g5-measures-pure.ts');

const seat = (x, name) => ({ x, z: -x, team: name, tree: name });
const view = () => ({
  seats: new Map([['atlas', { size: 40, at: { x: 1, z: 2 }, seats: new Map([['aaaaa', seat(3, 'aaaaa')], ['s:atlas-codex@box#bbbbb', seat(5, 'aaaaa')]]) }],
    [NO_REPOSITORY, { size: 9, seats: new Map() }]]),
  rim: { circle: 120, faced: true, teams: new Map([[5, 0.5], [null, 1.5]]), peers: new Map([['alice', 2.5]]) },
  board: new Map([['t:7', { sig: 's:agent of bob · Codex#aaaaa@12,-3 s:atlas-codex@box#bbbbb@40,5', pad: { x: 1, z: 1 }, cells: [[{ x: 0, z: 11 }]], spot: 0.5,
    tracks: [{ net: 't:7', end: 's:atlas-codex@box#bbbbb', points: [{ x: 40, z: 5 }] }] }]]),
  camera: { position: { x: 1, y: 2, z: 3 }, target: { x: 0, y: 0, z: 0 }, userMoved: true }, framedDistance: 900, filter: ['working'], cut: 12, chosenProject: 'atlas',
});
const there = { project: (name) => `p-${name}`, key: (name) => `k-${name}`, person: (name) => `w-${name}` };
const back = { project: (name) => name.slice(2), key: (name) => name.slice(2), person: (name) => name.slice(2) };
const stored = (value) => JSON.parse(JSON.stringify(value));

test('a view carried through the reload gets every seat, angle, filter and moment back', () => {
  const shown = unpackView(stored(packView(view(), there)));
  assert.deepEqual([...shown.seats.keys()], ['p-atlas', NO_REPOSITORY]);
  assert.deepEqual(shown.seats.get('p-atlas').seats.get('k-aaaaa'), seat(3, 'k-aaaaa'));
  assert.equal(shown.board.get('t:7').sig, 'k-s:agent of bob · Codex#aaaaa@12,-3 k-s:atlas-codex@box#bbbbb@40,5');
  assert.equal(shown.chosenProject, 'p-atlas');
  assert.deepEqual([...shown.rim.peers], [['w-alice', 2.5]]);
  assert.deepEqual(unpackView(stored(packView(shown, back))), view());
});

test('a name without a translation is left out of the carried view', () => {
  const none = { project: () => null, key: () => null, person: () => null };
  const text = JSON.stringify(packView(view(), none));
  assert.ok(!/atlas|alice|bob|aaaaa/.test(text));
});

test('a view that was never drawn is carried without seats', () => {
  const empty = { filter: [], cut: null };
  assert.deepEqual(unpackView(stored(packView(empty, there))), { camera: null, filter: [], cut: null, seats: null, rim: null, board: null });
});
