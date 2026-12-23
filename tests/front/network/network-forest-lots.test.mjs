// what the forest of time is made of (network-forest-lots-pure.js): stems, branches, heads,
// lights and glows from where the columns stand; the points of its framing and its hours.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { forestLots, forestPoints, hourMarks, leftReach, groveLights } from '../../../web/js/network/network-forest-lots-pure.js';
import { FOREST_SCALE_ROOM } from '../../../web/js/network/network-forest-pure.js';

const half = 30 * 60 * 1000, now = 100 * half + half - 1;
const color = { r: 1, g: 0, b: 0, clone: () => ({ ...color }), lerp: (to, share) => ({ to, share }) };
const column = (code, over = {}, sess = {}) => ({ id: code, x: 0, z: 0, rank: 0, top: 100, color, fade: 1,
  works: false, sess: { code, work_half_hours: [0, 0, 900, 900], ...sess }, ...over });

test('a column gives its stem, a glow at its foot and a light while it works', () => {
  const made = forestLots([column('a', { works: true })], now, now, color);
  assert.ok(made.copies.length && made.copies.every((c) => c.shaded && c.wTop > 0));
  assert.equal(made.lights.length, 1);
  assert.equal(made.heads.length, 0);
  assert.equal(made.feet.length, 1);
});

test('an ended session has a head where it stopped, and no light', () => {
  const ended = { state: 'ended', ended_at: new Date(now - half).toISOString() };
  const made = forestLots([column('a', { works: true }, ended)], now, now, color);
  assert.equal(made.lights.length, 0);
  assert.equal(made.heads.length, 1);
  assert.ok(made.heads[0].y < 100);
});

test('what has ended stays behind what lives', () => {
  const ended = { state: 'ended', ended_at: new Date(now - half).toISOString() };
  const alive = forestLots([column('a')], now, now, color), over = forestLots([column('a', {}, ended)], now, now, color);
  assert.ok(over.copies[0].opacity < alive.copies[0].opacity);
  assert.ok(over.feet[0].strength < alive.feet[0].strength);
  assert.ok(over.heads[0].opacity < 0.85, 'its head is fainter than a stem at work');
});

test('the light of a team grows with its living members, and is nearly out without one', () => {
  const islands = [{ repo: 'p', x: 100, z: -20, R: 300, groves: [{ x: 5, z: 6, r: 40, ids: ['a', 'b'] }, { x: 0, z: 0, r: 30, ids: ['c'] }] }];
  const [lit, out] = groveLights(islands, new Set(['a', 'b']));
  assert.deepEqual([lit.x, lit.z, lit.r, lit.repo], [105, -14, 40, 'p']);
  assert.ok(lit.strength > 3 * out.strength && out.strength > 0);
});

test('a session started by another has a branch from its stem, and no glow', () => {
  const made = forestLots([column('a'), column('b', { x: 40, fade: 0.5 },
    { live_launcher_code: 'a', started_at: new Date(99 * half).toISOString(), work_half_hours: [0, 0, 0, 900] })],
  now, now, color);
  const branch = made.copies.find((c) => c.bx !== undefined);
  assert.equal(branch.bx, -40);
  assert.ok(Math.abs(branch.opacity - 0.025) < 1e-9, 'barely there at rest, and as faint as the fainter of the two');
  const busy = forestLots([column('a'), column('b', { x: 40, fade: 0.5, works: true },
    { live_launcher_code: 'a', started_at: new Date(99 * half).toISOString(), work_half_hours: [0, 0, 0, 900] })],
  now, now, color).copies.find((c) => c.bx !== undefined);
  assert.ok(Math.abs(busy.opacity - 0.275) < 1e-9, 'clear while its session works');
  assert.equal(made.feet.length, 1);
});

test('the framing holds the grounds and the room of the scale on their left', () => {
  const islands = [{ x: 100, z: 0, R: 50 }, { x: -200, z: 0, R: 80 }], right = { x: 1, z: 0 };
  assert.equal(leftReach(islands, right), 280);
  const points = forestPoints(islands, right, 450);
  assert.equal(points.length, 2 * (2 * 24 + 1));
  assert.equal(Math.min(...points.map((p) => p.x)), -280 - FOREST_SCALE_ROOM);
  assert.equal(Math.max(...points.map((p) => p.y)), 450);
});

test('the scale marks each round hour under the instant shown', () => {
  const at = new Date(2026, 0, 5, 14, 30).getTime(), marks = hourMarks(400, at, 4 * 36e5);
  assert.deepEqual(marks.map((m) => new Date(m.at).getHours()), [11, 12, 13, 14]);
  assert.equal(marks[0].y, 50);
  // 14:00 is 25 units under 14:05 at the top: its text would touch it
  assert.equal(new Date(hourMarks(400, at - 25 * 60 * 1000, 4 * 36e5).at(-1).at).getHours(), 13);
});
