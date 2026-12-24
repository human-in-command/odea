import { test } from 'node:test';
import assert from 'node:assert/strict';
import { chainsOf } from '../../../web/js/network/network-forest-columns-pure.js';
import { haloValues, headsAt, workingAt } from '../../../web/js/network/network-forest-heads-pure.js';

const T0 = Date.UTC(2026, 11, 24, 8, 0);
const H = 3600000;
const NOW = T0 + 4 * H;

function life(over) {
  return {
    code: 'a', startMs: T0, endMs: Infinity, hibernatedMs: null, wokenMs: null, successorCode: null, succession: null,
    efforts: [], context: [], activity: [], sess: { state: 'idle', hibernated: false, metrics: null, agent_type: 'codex' },
    lifetimeMin: 60, working: false, ...over,
  };
}

test('a head is at work when its column works at the displayed hour, not when it works only at the present', () => {
  const columns = [{ chain: chainsOf([life({ activity: [[T0 + H - 5 * 60000, 3]] })])[0], place: { x: 10, z: 20 } }];
  const past = T0 + H;
  const atPast = workingAt(columns, past, NOW);
  assert.equal(atPast.get('a'), true);
  const headPast = headsAt(columns, { atMs: past, at: 300, works: atPast, lit: new Map(), rgbOf: () => [1, 0, 0], toolOf: (t) => t });
  assert.deepEqual(headPast, [{ tool: 'codex', x: 10, y: 302, z: 20, work: true, rgb: [1, 0, 0], lit: 0 }]);
  const atNow = workingAt(columns, NOW, NOW);
  assert.equal(atNow.get('a'), false);
  const headNow = headsAt(columns, { atMs: NOW, at: 300, works: atNow, lit: new Map(), rgbOf: () => [1, 0, 0], toolOf: (t) => t });
  assert.equal(headNow[0].work, false);
});

test('a column without a session at the instant has no head', () => {
  const columns = [{ chain: chainsOf([life({ startMs: T0 + H, endMs: T0 + 2 * H })])[0], place: { x: 0, z: 0 } }];
  assert.deepEqual(workingAt(columns, T0, NOW), new Map());
  assert.deepEqual(headsAt(columns, { atMs: T0, at: 0, works: new Map(), lit: new Map(), rgbOf: () => [0, 0, 0], toolOf: (t) => t }), []);
});

test('a head at work has a halo above it in its colour, a head at rest has none', () => {
  const heads = [
    { tool: 'codex', x: 1, y: 2, z: 3, work: true, rgb: [0.1, 0.2, 0.3], lit: 1 },
    { tool: 'codex', x: 4, y: 2, z: 5, work: false, rgb: [1, 1, 1], lit: 0 },
  ];
  assert.deepEqual(haloValues(heads), [1, 6, 3, 135, 0.1, 0.2, 0.3, 0.5]);
});

test('a head takes the link of its lineage to the choice, nothing when it is not linked', () => {
  const columns = [{ chain: chainsOf([life({ code: 'a' })])[0], place: { x: 0, z: 0 } }];
  const heads = headsAt(columns, { atMs: T0 + 1, at: 0, works: new Map(), lit: new Map([['a', 0.6]]), rgbOf: () => [0, 0, 0], toolOf: (t) => t });
  assert.equal(heads[0].lit, 0.6);
  const none = headsAt(columns, { atMs: T0 + 1, at: 0, works: new Map(), lit: new Map(), rgbOf: () => [0, 0, 0], toolOf: (t) => t });
  assert.equal(none[0].lit, 0);
});

test('a halo of a head not linked to the choice fades with the focus, a linked one stays', () => {
  const heads = [{ tool: 't', x: 1, y: 6, z: 3, work: true, rgb: [0.1, 0.2, 0.3], lit: 0 },
    { tool: 't', x: 2, y: 6, z: 3, work: true, rgb: [0.1, 0.2, 0.3], lit: 1 }];
  const [faded, linked] = [haloValues(heads, 1).slice(7, 8)[0], haloValues(heads, 1).slice(15, 16)[0]];
  assert.ok(Math.abs(faded - 0.5 * (1 - 0.92)) < 1e-9);
  assert.equal(linked, 0.5);
  assert.equal(haloValues(heads)[7], 0.5);
});
