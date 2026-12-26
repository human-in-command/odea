import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  buildColumnsMesh, chainsOf, columnAt, columnStates, FORCE, levelAt, levelOfLife, heightOf, lifeAt, outlineShape, piecesOf, rgbOfHex,
  STATE, STRIDE,
  stampedActivity, stateOfLife, widthAt, widthOf, WIDTH_MIN, SAMPLE_MS,
} from '../../../web/js/network/network-forest-columns-pure.js';
import { GROUND_Y } from '../../../web/js/network/network-forest-camera-pure.js';

const T0 = Date.UTC(2026, 11, 24, 8, 0);
const H = 3600000;
const NOW = T0 + 4 * H;

function life(over) {
  return {
    code: 'a', startMs: T0, endMs: Infinity, hibernatedMs: null, wokenMs: null, successorCode: null, succession: null,
    context: [], activity: [], sess: { state: 'busy', hibernated: false, metrics: null }, lifetimeMin: 60,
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
  const chain = chainsOf([life({ endMs: T0 + 2 * H })])[0];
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

test('the cross-section of a level is a flat-sided polygon for 3, 4, 6, 8 sides, round otherwise', () => {
  const expected = { standard: 3, advanced: 4, expert: 6, max: 8 };
  for (const [level, sides] of Object.entries(expected)) {
    const shape = outlineShape(level);
    assert.equal(shape.sides, sides);
    assert.equal(shape.points.length, sides);
    for (let i = 0; i < sides; i++) {
      const a = shape.points[i], b = shape.points[(i + 1) % sides], [nx, nz] = shape.normals[i];
      const dot = (b[0] - a[0]) * nx + (b[1] - a[1]) * nz;
      assert.ok(Math.abs(dot) < 1e-9, `${level} face ${i} normal is orthogonal to edge`);
    }
  }
  for (const level of [null, 'basic', 'unknown-level']) {
    const shape = outlineShape(level);
    assert.equal(shape.sides, 0);
    assert.equal(shape.points.length, 72);
    assert.ok(Math.min(...shape.hollow) > 0.999, 'round');
  }
});

test('the level of a session holds over its whole life, with or without a history', () => {
  const chain = chainsOf([life({ endMs: T0 + 2 * H, sess: { state: 'busy', level: 'max' } })])[0];
  assert.equal(levelOfLife(chain[0]), 'max');
  assert.equal(levelOfLife(life({ sess: { state: 'busy' } })), null, 'round without a level');
  assert.ok(piecesOf(chain, T0, T0 + 2 * H, NOW).every((p) => p.level === 'max'));
  assert.equal(columnStates([{ chain }], T0 + 60000, NOW, () => null)[2], 8);
});

test('a faceted prism emits planar faces with face normals and aU from 0 to 1, keeping aU < 0 on caps', () => {
  const end = T0 + H;
  const chain = chainsOf([life({ endMs: end, sess: { state: 'busy', level: 'standard' }, context: [[T0, 300000]] })])[0];
  const mesh = buildColumnsMesh([{ chain, place: { x: 0, z: 0 } }], { nowMs: NOW, from: T0, rgbOf: () => [1, 0, 0] });
  const shape = outlineShape('standard');
  const y = heightOf(end, NOW);
  const topFaces = [], live = [], staticDiscs = [];
  for (let i = 0; i + STRIDE <= mesh.vertices.length; i += STRIDE) {
    const v = mesh.vertices;
    if (v[i + 3] === 0 && v[i + 4] === 0) continue;
    if (v[i + 1] === y && (v[i + 7] === 0 || v[i + 7] === 1) && (v[i + 5] !== 0 || v[i + 6] !== 0)) {
      topFaces.push({ x: v[i + 3], z: v[i + 4], nx: v[i + 5], nz: v[i + 6], u: v[i + 7], r: v[i + 9] });
    }
    if (v[i + 7] === -4) live.push([v[i + 3], v[i + 4]]);
    if (v[i + 1] === y && v[i + 5] === 0 && v[i + 6] === 0) staticDiscs.push(v[i + 7]);
  }
  assert.equal(topFaces.length, shape.sides * 2);
  assert.deepEqual(topFaces.map((f) => f.u), [0, 1, 0, 1, 0, 1]);
  topFaces.forEach((f, idx) => {
    const faceIdx = Math.floor(idx / 2);
    assert.ok(Math.abs(f.nx - shape.normals[faceIdx][0]) < 1e-6);
    assert.ok(Math.abs(f.nz - shape.normals[faceIdx][1]) < 1e-6);
    assert.ok(Math.abs(f.r - widthOf(300000)) < 1e-4);
  });
  assert.equal(live.length, shape.points.length);
  live.forEach(([x, z], k) => assert.ok(Math.abs(x - shape.points[k][0]) < 1e-6 && Math.abs(z - shape.points[k][1]) < 1e-6));
  assert.ok(staticDiscs.length === shape.points.length && staticDiscs.every((u) => u < 0 && u > -0.5));
});

const LEVELS_PATH = [
  { atMs: T0 + 10 * 60000, effort: 'medium', level: 'advanced' },
  { atMs: T0 + 40 * 60000, effort: 'high', level: 'expert' },
  { atMs: T0 + 80 * 60000, effort: 'max', level: 'max' },
];

test('the level at an instant is the one of the change of effort in force, the session level before the first change', () => {
  const l = life({ endMs: T0 + 2 * H, sess: { state: 'busy', level: 'standard' }, efforts: LEVELS_PATH });
  assert.equal(levelAt(l, T0), 'standard', 'before the first change: the level of the session');
  assert.equal(levelAt(l, T0 + 10 * 60000), 'advanced', 'a change is in force from its instant');
  assert.equal(levelAt(l, T0 + 39 * 60000), 'advanced');
  assert.equal(levelAt(l, T0 + 40 * 60000), 'expert');
  assert.equal(levelAt(l, T0 + 2 * H - 1), 'max');
});

test('a change of effort that gives no level holds the level of the session', () => {
  const l = life({ sess: { state: 'busy', level: 'expert' }, efforts: [{ atMs: T0 + 60000, effort: 'low', level: null }] });
  assert.equal(levelAt(l, T0 + 2 * 60000), 'expert');
  assert.equal(levelAt(life({ sess: { state: 'busy' } }), T0), null);
});

test('a multi-level history cuts the column where the level changes, and the pieces read the levels in order', () => {
  const chain = chainsOf([life({ endMs: T0 + 2 * H, sess: { state: 'busy', level: 'standard' }, efforts: LEVELS_PATH })])[0];
  const pieces = piecesOf(chain, T0, T0 + 2 * H, NOW);
  assert.deepEqual(pieces.map((p) => p.level), ['standard', 'advanced', 'expert', 'max']);
  assert.deepEqual(pieces.map((p) => [p.fromMs, p.toMs]), [
    [T0, T0 + 10 * 60000], [T0 + 10 * 60000, T0 + 40 * 60000], [T0 + 40 * 60000, T0 + 80 * 60000], [T0 + 80 * 60000, T0 + 2 * H],
  ]);
  assert.deepEqual(pieces.map((p) => outlineShape(p.level).sides), [3, 4, 6, 8]);
});

test('each change of level is a transition ring: the top of the stretch below and the base of the one above, each in its own cross-section', () => {
  const sides = { standard: 3, advanced: 4, expert: 6, max: 8 };
  const chain = chainsOf([life({ endMs: T0 + 2 * H, sess: { state: 'busy', level: 'standard' }, efforts: LEVELS_PATH })])[0];
  const mesh = buildColumnsMesh([{ chain, place: { x: 0, z: 0 } }], { nowMs: NOW, from: T0, rgbOf: () => [1, 0, 0] });
  const steps = [[T0 + 10 * 60000, 'standard', 'advanced'], [T0 + 40 * 60000, 'advanced', 'expert'], [T0 + 80 * 60000, 'expert', 'max']];
  for (const [at, below, above] of steps) {
    const y = heightOf(at, NOW);
    let flat = 0;
    for (let i = 0; i + STRIDE <= mesh.vertices.length; i += STRIDE) {
      if (mesh.vertices[i + 1] === y && mesh.vertices[i + 7] === -0.25) flat++;
    }
    assert.equal(flat, (1 + sides[below]) + (1 + sides[above]), `${below} -> ${above} at ${at}`);
  }
});

test('a column whose history gives no level keeps one stretch and no transition ring', () => {
  const chain = chainsOf([life({ endMs: T0 + 2 * H, sess: { state: 'busy', level: 'standard' }, efforts: [
    { atMs: T0 + 40 * 60000, effort: 'high', level: null },
  ] })])[0];
  const pieces = piecesOf(chain, T0, T0 + 2 * H, NOW);
  assert.equal(pieces.length, 1);
  assert.equal(pieces[0].level, 'standard');
});
