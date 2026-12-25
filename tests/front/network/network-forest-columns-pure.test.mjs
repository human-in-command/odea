import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  buildColumnsMesh, CAP_FAN, chainsOf, columnAt, columnStates, FORCE, levelOfLife, heightOf, lifeAt, piecesOf, rgbOfHex, sidesOf, SIDE_WIDTH,
  STATE, STRIDE, widthFactor,
  stampedActivity, stateOfLife, widthAt, widthOf, WIDTH_MIN, SAMPLE_MS,
} from '../../../web/js/network/network-forest-columns-pure.js';
import { GROUND_Y } from '../../../web/js/network/network-forest-camera-pure.js';

const T0 = Date.UTC(2026, 11, 24, 8, 0);
const H = 3600000;
const NOW = T0 + 4 * H;

function life(over) {
  return {
    code: 'a', startMs: T0, endMs: Infinity, hibernatedMs: null, wokenMs: null, successorCode: null, succession: null,
    efforts: [], context: [], activity: [], sess: { state: 'busy', hibernated: false, metrics: null }, lifetimeMin: 60,
    working: false, ...over,
  };
}

test('the radius follows the context as the approved page does: no halving, no growth past 300,000 tokens', () => {
  assert.equal(widthOf(null), WIDTH_MIN);
  assert.equal(widthOf(0), WIDTH_MIN);
  assert.ok(Math.abs(widthOf(300000) - (WIDTH_MIN + 41)) < 1e-9);
  assert.ok(Math.abs(widthOf(30000) - (WIDTH_MIN + 41 * 0.1 ** 0.62)) < 1e-9);
  assert.equal(widthOf(900000), widthOf(300000));
  assert.ok(widthOf(30000) < widthOf(120000));
});

test('the height of an instant and the hour line share one origin: now stands at the level of the line, eight hours ago on the ground', () => {
  assert.equal(heightOf(NOW, NOW), GROUND_Y);
  assert.equal(heightOf(NOW - 480 * 60000, NOW), 0);
  assert.ok(Math.abs(heightOf(NOW - 30 * 60000, NOW) - (GROUND_Y - 30 * 5.5)) < 1e-9);
});

test('the state of a session at the instant comes from the shared sign rule: at work, warm, cold, hibernated, unborn, ended', () => {
  const working = life({ activity: [[NOW - 600000, 3]], working: true });
  assert.equal(stateOfLife(working, NOW, NOW), STATE.working);
  const past = life({ endMs: T0 + 5 * H, activity: [[T0 - 600000, 5], [T0, 0]] });
  assert.equal(stateOfLife(past, T0 + 20 * 60000, NOW), STATE.warm);
  assert.equal(stateOfLife(past, T0 + 2 * H, NOW), STATE.cold);
  const asleep = life({ hibernatedMs: T0 + H, wokenMs: null });
  assert.equal(stateOfLife(asleep, T0 + 2 * H, NOW), STATE.hibernated);
  const chain = chainsOf([life({ endMs: T0 + H })])[0];
  assert.equal(columnAt(chain, T0 - 1, NOW).state, STATE.unborn);
  assert.equal(columnAt(chain, T0 + 2 * H, NOW).state, STATE.ended);
});

test('a handoff gap is cold: the lineage is not ended while its successor is to come', () => {
  const first = life({ code: 'a', endMs: T0 + H, successorCode: 'b' });
  const second = life({ code: 'b', startMs: T0 + 2 * H });
  const chain = chainsOf([first, second])[0];
  assert.equal(columnAt(chain, T0 + 90 * 60000, NOW).state, STATE.cold);
  assert.equal(lifeAt(chain, T0 + 90 * 60000), null);
});

test('the passed forces: work, a short rest, a long rest, hibernation, then plain beyond the reach', () => {
  const l = life({
    endMs: T0 + 3 * H,
    activity: [[T0, 4], [T0 + 10 * 60000, 0], [T0 + H, 0]],
    hibernatedMs: T0 + 2 * H, wokenMs: T0 + 2.5 * H,
  });
  const chain = chainsOf([l])[0];
  const forces = new Set(piecesOf(chain, T0, T0 + 3 * H, NOW).map((p) => p.force));
  assert.ok(forces.has(FORCE.work));
  assert.ok(forces.has(FORCE.short));
  assert.ok(forces.has(FORCE.long));
  assert.ok(forces.has(FORCE.hibernated));
  const old = life({ endMs: T0 + H, activity: [] });
  const far = NOW + 8 * 24 * H;
  const plain = piecesOf(chainsOf([old])[0], T0, T0 + H, far);
  assert.ok(plain.every((p) => p.force === FORCE.plain));
});

test('a living session keeps the forces of its passed stretches: only the state of the instant is the column\'s', () => {
  const measured = new Date(T0 + 10 * 60000).toISOString();
  const l = life({ activity: [[T0, 4], [T0 + 10 * 60000, 0]], working: false, sess: { state: 'busy', hibernated: false, metrics: { measured_for: measured, measured_at: measured } } });
  const chain = chainsOf([l])[0];
  const pieces = piecesOf(chain, T0, NOW, NOW);
  assert.ok(pieces.some((p) => p.force === FORCE.work));
  assert.equal(columnAt(chain, NOW, NOW).state, STATE.cold);
});

test('the pieces join while the forces stay alike, and the radius runs on from one sample to the next', () => {
  const context = [[T0, 2000], [T0 + SAMPLE_MS * 4, 90000], [T0 + SAMPLE_MS * 8, 300000]];
  const chain = chainsOf([life({ endMs: T0 + H, context })])[0];
  const pieces = piecesOf(chain, T0, T0 + H, NOW);
  assert.equal(pieces.length, 1);
  assert.equal(pieces[0].w0, widthAt(chain, T0));
  assert.equal(pieces[0].w1, widthAt(chain, T0 + H - 1));
  assert.ok(pieces[0].w1 > pieces[0].w0);
});

test('stamped activity is sorted by slice start, and unreadable slices are dropped', () => {
  const slices = [{ start: '2026-12-24T09:00:00Z', output: 2 }, { start: 'nope', output: 1 }, { start: '2026-12-24T08:00:00Z', output: 0 }];
  assert.deepEqual(stampedActivity(slices).map((p) => p[1]), [0, 2]);
});

test('the built mesh holds the corners of each column, its closed top and its joints, in whole corners', () => {
  const l = life({ endMs: Infinity, activity: [[NOW - 600000, 3]], working: true, context: [[NOW, 120000]] });
  const chain = chainsOf([l])[0];
  const mesh = buildColumnsMesh([{ chain, place: { x: 10, z: -4 } }], {
    nowMs: NOW, from: NOW - 840 * 60000, rgbOf: () => [1, 0.5, 0],
  });
  assert.equal(mesh.vertices.length % STRIDE, 0);
  assert.equal(mesh.indices.length % 3, 0);
  assert.ok(mesh.vertices.length > 0);
  for (const i of mesh.indices) assert.ok(i < mesh.vertices.length / STRIDE);
  assert.equal(mesh.glow.length, 4 * STRIDE);
  assert.equal(mesh.glowIndices.length, 6);
  assert.equal(mesh.vertices[10], 1);
  assert.equal(mesh.vertices[11], 0.5);
  assert.equal(mesh.vertices[12], 0);
});

test('a column with no colour for its project is left out, and no column is invented', () => {
  const chain = chainsOf([life({ endMs: Infinity })])[0];
  const none = buildColumnsMesh([{ chain, place: { x: 0, z: 0 } }], { nowMs: NOW, from: NOW - 840 * 60000, rgbOf: () => null });
  assert.equal(none.vertices.length, 0);
  assert.equal(none.glow.length, 0);
  const empty = buildColumnsMesh([], { nowMs: NOW, from: NOW, rgbOf: () => null });
  assert.equal(empty.indices.length, 0);
});

test('the sides of a column: the level gives them, and a round column has sixteen smooth ones', () => {
  assert.equal(sidesOf({ level: null }), 16);
  assert.equal(sidesOf({ level: 'standard' }), 3);
  assert.equal(sidesOf({ level: 'max' }), 8);
  assert.equal(sidesOf({ level: 'unknown-level' }), 16);
});

test('the colour is kept as displayed, not converted to linear light', () => {
  assert.deepEqual(rgbOfHex('#ff8000'), [1, 128 / 255, 0]);
  assert.equal(rgbOfHex('orange'), null);
});

test('the states of the columns: two rows of four values per column, read by the shader', () => {
  const chain = chainsOf([life({ endMs: T0 + H })])[0];
  const states = columnStates([{ chain }], T0 + 2 * H, NOW, () => null);
  assert.equal(states.length, 8);
  assert.equal(states[0], STATE.ended);
  assert.equal(columnStates([], NOW, NOW, () => null).length, 8);
});

test('the cap of a column takes the colour and the force of the stretch at the displayed hour, not of the last one', () => {
  const chain = chainsOf([life({ endMs: T0 + 2 * H, levelFrom: T0 })])[0];
  const colours = { a: [0.1, 0.2, 0.3] };
  const states = columnStates([{ chain }], T0 + H, NOW, (code) => colours[code] ?? null);
  const n = 1;
  assert.deepEqual([...states.slice((n + 0) * 4, (n + 0) * 4 + 4)].map((v) => Math.round(v * 10) / 10), [0.1, 0.2, 0.3, FORCE.long]);
});

test('a column whose instant has no stretch takes the grey and the plain force', () => {
  const chain = chainsOf([life({ endMs: T0 + H })])[0];
  const states = columnStates([{ chain }], T0 + 2 * H, NOW, () => [1, 0, 0]);
  assert.deepEqual([...states.slice(4, 8)], [0.5, 0.5, 0.5, FORCE.plain]);
});

test('the level of a stretch is the level the session has now, from its last change of effort on', () => {
  const sess = { state: 'busy', level: 'max' };
  const dated = life({ sess, levelFrom: T0 + H });
  assert.equal(levelOfLife(dated, T0 + H - 1), null, 'round before the last change of effort');
  assert.equal(levelOfLife(dated, T0 + H), 'max');
  assert.equal(levelOfLife(life({ sess, levelFrom: null }), NOW), null, 'round without a history');
  assert.equal(levelOfLife(life({ sess: { state: 'busy' }, levelFrom: T0 }), NOW), null, 'round without a level');
});

test('a stretch is cut where its level starts, and the level gives the sides of the column', () => {
  const chain = chainsOf([life({ endMs: T0 + H, levelFrom: T0 + 20 * 60000, sess: { state: 'busy', level: 'standard' } })])[0];
  const pieces = piecesOf(chain, T0, T0 + H, NOW);
  assert.equal(pieces.length, 2);
  assert.equal(pieces[0].level, null);
  assert.equal(pieces[1].level, 'standard');
  assert.equal(pieces[1].fromMs, T0 + 20 * 60000);
  assert.equal(sidesOf(pieces[1]), 3);
  assert.equal(sidesOf(pieces[0]), 16);
});

test('a column reads its width from the context at the instant, and the least without one', () => {
  const chain = chainsOf([life({ context: [[T0, 60000]] })])[0];
  assert.equal(widthAt(chain, T0 + H), widthOf(60000));
  assert.equal(widthAt(chainsOf([life({ context: [] })])[0], T0 + H), WIDTH_MIN);
});

/**
 * @param {Float32Array} vertices
 * @param {number} y the height of the centre
 * @param {number} r the radius of the centre
 * @returns {number} the centres of closed tops at that height and radius: a corner with no direction
 */
function centresAt(vertices, y, r) {
  let n = 0;
  for (let i = 0; i + STRIDE <= vertices.length; i += STRIDE) {
    if (vertices[i + 1] === y && vertices[i + 3] === 0 && vertices[i + 4] === 0 && vertices[i + 9] === r) n += 1;
  }
  return n;
}

test('a stretch stops at the exact end of its life and reads the radius there, never the least', () => {
  const end = T0 + H + 2 * 60000;
  const chain = chainsOf([life({ endMs: end, context: [[T0, 300000]] })])[0];
  const pieces = piecesOf(chain, T0, T0 + 2 * H, NOW);
  const last = pieces[pieces.length - 1];
  assert.equal(last.toMs, end);
  assert.equal(last.w1, widthOf(300000));
  assert.ok(pieces.every((p) => p.w0 > WIDTH_MIN && p.w1 > WIDTH_MIN));
});

test('a finished column is closed at its top, where its last life ended, with the radius of that end', () => {
  const end = T0 + H;
  const chain = chainsOf([life({ endMs: end, context: [[T0, 300000]] })])[0];
  const mesh = buildColumnsMesh([{ chain, place: { x: 0, z: 0 } }], { nowMs: NOW, from: T0, rgbOf: () => [1, 0, 0] });
  assert.equal(centresAt(mesh.vertices, heightOf(end, NOW), widthOf(300000)), 1);
});

test('a relay without a pause is joined at the hand-over by the closed top of the life it leaves', () => {
  const first = life({ code: 'a', endMs: T0 + H, successorCode: 'b', succession: 'handoff', context: [[T0, 300000]] });
  const second = life({ code: 'b', startMs: T0 + H, context: [[T0 + H, 2000]] });
  const chain = chainsOf([first, second])[0];
  const mesh = buildColumnsMesh([{ chain, place: { x: 0, z: 0 } }], { nowMs: NOW, from: T0, rgbOf: () => [1, 0, 0] });
  assert.equal(centresAt(mesh.vertices, heightOf(T0 + H, NOW), widthOf(300000)), 1);
});

test('each corner of a stretch carries the bottom it starts from, for the shader to cut it at the displayed hour', () => {
  const chain = chainsOf([life({ endMs: Infinity, context: [[T0, 300000]] })])[0];
  const mesh = buildColumnsMesh([{ chain, place: { x: 0, z: 0 } }], { nowMs: NOW, from: T0, rgbOf: () => [1, 0, 0] });
  for (let i = 0; i + STRIDE <= mesh.vertices.length; i += STRIDE) {
    if (mesh.vertices[i + 7] < -0.5) continue;
    assert.ok(mesh.vertices[i + 17] <= mesh.vertices[i + 1]);
    assert.ok(mesh.vertices[i + 18] >= WIDTH_MIN);
  }
});

test('a closed top and a joint are polygons of the sides of their stretch, and the live top is a fan that the shader shapes', () => {
  const end = T0 + H;
  const chain = chainsOf([life({ endMs: end, levelFrom: T0, sess: { state: 'busy', level: 'standard' }, context: [[T0, 300000]] })])[0];
  const mesh = buildColumnsMesh([{ chain, place: { x: 0, z: 0 } }], { nowMs: NOW, from: T0, rgbOf: () => [1, 0, 0] });
  const y = heightOf(end, NOW);
  const ring = [];
  for (let i = 0; i + STRIDE <= mesh.vertices.length; i += STRIDE) {
    if (mesh.vertices[i + 1] === y && mesh.vertices[i + 7] === 0.5 && (mesh.vertices[i + 3] !== 0 || mesh.vertices[i + 4] !== 0)) {
      ring.push([mesh.vertices[i + 3], mesh.vertices[i + 4]]);
    }
  }
  assert.equal(ring.length, 3);
  for (let k = 0; k < 3; k++) {
    const a = (2 * Math.PI * k) / 3;
    assert.ok(ring.some(([x, z]) => Math.abs(x - Math.cos(a)) < 1e-6 && Math.abs(z - Math.sin(a)) < 1e-6), `corner ${k}`);
  }
  const caps = [];
  for (let i = 0; i + STRIDE <= mesh.vertices.length; i += STRIDE) if (mesh.vertices[i + 7] === -1) caps.push(i);
  assert.equal(caps.length, CAP_FAN + 1, 'the live top: a centre and a fan of CAP_FAN corners');
  assert.equal(CAP_FAN % 3, 0);
  assert.equal(CAP_FAN % 4, 0);
  assert.equal(CAP_FAN % 6, 0);
  assert.equal(CAP_FAN % 8, 0);
});

test('the sides of the live top come from the stretch at the displayed hour, not from the last one', () => {
  const chain = chainsOf([life({ endMs: Infinity, levelFrom: T0 + H, sess: { state: 'busy', level: 'max' }, working: true, activity: [[NOW - 600000, 3]], context: [[T0, 300000]] })])[0];
  const before = columnStates([{ chain }], T0 + 30 * 60000, NOW, () => [1, 0, 0]);
  const now = columnStates([{ chain }], NOW, NOW, () => [1, 0, 0]);
  assert.equal(before[2], 0, 'round before the change of effort');
  assert.equal(now[2], 8, 'eight sides from the change of effort on');
});

test('a polygon is drawn wider by its sides, the factor applied once after the clamp, on the stretches and on the live top', () => {
  assert.equal(widthFactor(null), 1);
  assert.equal(widthFactor('standard'), 1.3);
  assert.equal(widthFactor('advanced'), 1.12);
  assert.equal(widthFactor('expert'), 1.03);
  assert.equal(widthFactor('max'), 1);
  assert.deepEqual(SIDE_WIDTH, { 3: 1.3, 4: 1.12, 6: 1.03, 8: 1 });
  const chain = chainsOf([life({
    endMs: Infinity, levelFrom: T0, sess: { state: 'busy', level: 'standard' }, working: true,
    activity: [[NOW - 600000, 3]], context: [[T0, 900000]],
  })])[0];
  const pieces = piecesOf(chain, T0, NOW, NOW);
  assert.ok(pieces.length > 0);
  for (const p of pieces) {
    assert.ok(Math.abs(p.w0 - widthOf(300000) * 1.3) < 1e-9, 'clamp first, then the factor, once');
    assert.ok(Math.abs(p.w1 - widthOf(300000) * 1.3) < 1e-9);
  }
  const standard = columnStates([{ chain }], NOW, NOW, () => null);
  assert.ok(Math.abs(standard[1] - widthAt(chain, NOW) * 1.3) < 1e-4, 'the live top takes the factor of its stretch');
  const round = chainsOf([life({ endMs: Infinity, context: [[T0, 900000]], working: true, activity: [[NOW - 600000, 3]] })])[0];
  assert.equal(columnStates([{ chain: round }], NOW, NOW, () => null)[1], widthAt(round, NOW));
  assert.equal(piecesOf(round, T0, NOW, NOW)[0].w0, widthOf(300000));
});
