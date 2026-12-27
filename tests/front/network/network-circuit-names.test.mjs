import test from 'node:test';
import assert from 'node:assert/strict';
import {
  CIRCUIT_DORMANT_PLATE_MAX_PX, CIRCUIT_DORMANT_PLATE_OPACITY, CIRCUIT_WIDE_PROJECTS,
  circuitHumanPolicy, circuitNameRank, circuitNamed, circuitOnImage, circuitPlateScale,
  circuitProjectPolicy, circuitSignOpacity, circuitSignPx, circuitThreadCompact,
  isSmallDormantProject, pinnedShare,
} from '../../../web/js/network/network-circuit-names-pure.js';
import { framedOn, heldControls, orbitOf, pinchZoom, seenFrom, slidBy, turned, wheelZoom, zoomPlayed, zoomedAbout } from '../../../web/js/network/network-circuit-camera-pure.js';

const named = (kind, radius, more = {}) => circuitNamed({ kind, radius, ...more });

test('from afar, working sessions, leads and the threads of the human are named', () => {
  for (const kind of ['working', 'lead', 'human']) assert.equal(named(kind, 1), true, kind);
  for (const kind of ['rest', 'hibernated', 'thread']) assert.equal(named(kind, 1), false, kind);
});

test('a session at rest is named from a head of 7 px', () => {
  assert.deepEqual([6.99, 7].map((r) => named('rest', r)), [false, true]);
});

test('hibernated sessions and the other threads are named from near', () => {
  for (const kind of ['hibernated', 'thread']) assert.deepEqual([13.99, 14].map((r) => named(kind, r)), [false, true], kind);
});

test('what is hovered or chosen keeps its name, and unrelated threads lose theirs', () => {
  assert.equal(named('thread', 1, { picked: true, unrelated: true }), true);
  assert.equal(named('thread', 30, { unrelated: true }), false);
  assert.equal(named('human', 1, { unrelated: true }), false);
  assert.equal(named('working', 1, { unrelated: true }), true);
});

test('the icon shows from the opening at work, from 6 px at rest, from near when hibernated', () => {
  assert.equal(circuitSignPx('working', 1), 8);
  assert.deepEqual([5.99, 6].map((r) => circuitSignPx('rest', r)), [0, 6.5]);
  assert.deepEqual([13.99, 14].map((r) => circuitSignPx('hibernated', r)), [0, 14 * 0.52]);
  assert.equal(circuitSignPx('working', 1000), 24);
});

test('names are placed by rank: picked, then neighbours, the human, work, rest, sleep', () => {
  const ranks = [{ kind: 'thread', picked: true }, { kind: 'thread', near: true }, { kind: 'human' }, { kind: 'working' },
    { kind: 'rest' }, { kind: 'hibernated' }, { kind: 'thread' }].map(circuitNameRank);
  assert.deepEqual(ranks, [...ranks].sort((a, b) => b - a));
  assert.ok(circuitNameRank({ kind: 'rest', shown: true }) > circuitNameRank({ kind: 'rest' }));
  assert.ok(circuitNameRank({ kind: 'rest', shown: true }) > circuitNameRank({ kind: 'working', level: 1, threads: 2 }),
    'shown hysteresis exceeds working-to-rest rank gap');
});

test('a roof above the image brings the icon down along the tower, and only then', () => {
  const foot = { y: -5, w: 10 };
  assert.equal(pinnedShare(foot, { y: 5, w: 10 }, 0.8), 1);
  assert.equal(pinnedShare(foot, { y: 15, w: 10 }, 0.5), 0.5);
  assert.equal(pinnedShare({ y: 9, w: 10 }, { y: 15, w: 10 }, 0.5), 1);
});

test('the wheel and the pinch have the constants of the shared gestures', () => {
  assert.ok(Math.abs(wheelZoom(0, { deltaY: 100 }) - 0.18) < 1e-9);
  assert.ok(Math.abs(wheelZoom(0, { deltaY: 10, ctrlKey: true }) - 0.06) < 1e-9);
  assert.equal(pinchZoom(1.5, 1), 1.6);
  assert.equal(zoomPlayed(1, 16, true), 1);
  assert.ok(zoomPlayed(1, 16, false) > 0 && zoomPlayed(1, 16, false) < 1);
});

function seen(cam, target, p) {
  const sub = (a, b) => [a.x - b.x, a.y - b.y, a.z - b.z], dot = (a, b) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2];
  const unit = (a) => a.map((v) => v / Math.hypot(...a)), cross = (a, b) => [a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]];
  const ahead = unit(sub(target, cam)), right = unit(cross(ahead, [0, 1, 0])), up = cross(right, ahead), to = sub(p, cam);
  return [dot(to, right) / dot(to, ahead), dot(to, up) / dot(to, ahead)];
}

test('the point under the pointer stays under it while zooming, down to the nearest distance', () => {
  let cam = { x: 0, y: 500, z: 900 }, target = { x: 0, y: 20, z: 0 };
  const pivot = { x: 180, y: 0, z: 60 }, before = seen(cam, target, pivot);
  for (let i = 0; i < 40; i++) ({ cam, target } = zoomedAbout(cam, target, pivot, -0.2));
  seen(cam, target, pivot).forEach((v, i) => assert.ok(Math.abs(v - before[i]) < 1e-9));
  assert.ok(Math.abs(Math.hypot(cam.x - target.x, cam.y - target.y, cam.z - target.z) - 130) < 1e-6);
  assert.equal(zoomedAbout(cam, target, pivot, -0.2).held, true);
});

test('a drag turns a quarter of a degree a pixel, within its two heights; a slide follows the pointer', () => {
  const target = { x: 0, y: 0, z: 0 }, cam = { x: 0, y: 0, z: 100 };
  const side = turned(cam, target, -360, 0);
  assert.ok(Math.abs(side.x - 100 * Math.cos(8 * Math.PI / 180)) < 1e-6 && Math.abs(side.z) < 1e-6);
  assert.ok(Math.abs(turned(cam, target, 0, 9000).y - 100 * Math.sin(85 * Math.PI / 180)) < 1e-6);
  const by = slidBy({ x: 0, y: 100, z: 100 }, target, { dx: 10, dy: 0, fov: 30, height: 500 });
  assert.ok(by.x < 0 && Math.abs(by.z) < 1e-9);
});

test('a thread without a ring on screen is not named', () => {
  assert.equal(named('human', 30, { drawn: false }), false);
  assert.equal(named('thread', 30, { drawn: false, picked: true }), false);
});

test('a name leaves with what it names', () => {
  assert.equal(circuitOnImage({ x: 0.2, y: -0.9, z: 0.5 }), true);
  for (const at of [{ x: 1.1, y: 0, z: 0.5 }, { x: 0, y: -1.2, z: 0.5 }, { x: 0, y: 0, z: 1.2 }]) assert.equal(circuitOnImage(at), false);
});

test('the library keeps its camera enabled, so that framing it still moves what it looks at', () => {
  const controls = { enabled: true, enableRotate: true, enableZoom: true, enablePan: true };
  heldControls(controls, true);
  assert.deepEqual(controls, { enabled: true, enableRotate: false, enableZoom: false, enablePan: false });
  heldControls(controls, false);
  assert.deepEqual(controls, { enabled: true, enableRotate: true, enableZoom: true, enablePan: true });
});

test('a choice brings the view on it, in the middle of what the sheet leaves', () => {
  const frame = framedOn([{ x: 100, z: 40, h: 70 }], { d: 3000, el: 70, aspect: 1.2, fov: 18, session: true });
  assert.deepEqual([frame.target.x, frame.target.z, frame.el], [100, 40, 60]);
  assert.ok(frame.d < 3000);
  const clear = seenFrom(frame, 0, { covered: 0, height: 800, fov: 18 }), beside = seenFrom(frame, 0, { covered: 400, height: 800, fov: 18 });
  assert.deepEqual(clear.target, frame.target);
  const px = (beside.target.x - frame.target.x) / (2 * Math.tan(9 * Math.PI / 180) * frame.d / 800);
  assert.ok(Math.abs(px - 200) < 1e-6, `${px}`);
  assert.ok(Math.abs(orbitOf(beside.cam, beside.target).d - frame.d) < 1e-6);
  const thread = framedOn([{ x: -400, z: 0, h: 30 }, { x: 400, z: 0, h: 30 }], { d: 500, el: 30, aspect: 1, fov: 18, session: false });
  assert.ok(thread.target.x === 0 && thread.d > 800 * 1.5);
});

test('circuitHumanPolicy reserves forced=true to current user or picked, and hides offline teammates below 600 px', () => {
  const me = circuitHumanPolicy({ isMe: true, invite: false, teammate: false, online: true, picked: false, near: false, shown: true, width: 390 });
  assert.equal(me.forced, true);
  assert.equal(me.named, true);
  assert.equal(me.datasetCircuit, 'me');
  assert.equal(me.rank, 3000);

  const guest = circuitHumanPolicy({ isMe: false, invite: true, teammate: false, online: false, picked: false, near: false, shown: false, width: 390 });
  assert.equal(guest.forced, false);
  assert.equal(guest.named, true);
  assert.equal(guest.datasetCircuit, 'invite');

  const offPhone = circuitHumanPolicy({ isMe: false, invite: false, teammate: true, online: false, picked: false, near: false, shown: false, width: 390 });
  assert.equal(offPhone.forced, false);
  assert.equal(offPhone.named, false);

  const offPhonePicked = circuitHumanPolicy({ isMe: false, invite: false, teammate: true, online: false, picked: true, near: false, shown: false, width: 390 });
  assert.equal(offPhonePicked.forced, true);
  assert.equal(offPhonePicked.named, true);

  const offDesktop = circuitHumanPolicy({ isMe: false, invite: false, teammate: true, online: false, picked: false, near: false, shown: false, width: 1440 });
  assert.equal(offDesktop.forced, false);
  assert.equal(offDesktop.named, true);

  const onPhone = circuitHumanPolicy({ isMe: false, invite: false, teammate: true, online: true, picked: false, near: false, shown: false, width: 390 });
  assert.equal(onPhone.forced, false);
  assert.equal(onPhone.named, true);
});

test('circuitSignOpacity applies STILL_SIGN to cold and hibernated towers alike', () => {
  const weights = { far: 0.25, still: 0.72 };
  assert.equal(circuitSignOpacity(true, 'working', 'working', weights), 0.25);
  assert.equal(circuitSignOpacity(false, 'hibernated', 'hibernated', weights), 0.72);
  assert.equal(circuitSignOpacity(false, 'rest', 'cold', weights), 0.72);
  assert.equal(circuitSignOpacity(false, 'rest', 'warm', weights), 1);
  assert.equal(circuitSignOpacity(false, 'working', 'working', weights), 1);
});

test('wide view demotes thread and armed wakeup ranks below working and lead sessions while small accounts stay unchanged', () => {
  assert.ok(circuitNameRank({ kind: 'human', wide: false }) > circuitNameRank({ kind: 'working', wide: false }));
  for (const session of [{ kind: 'working' }, { kind: 'lead' }]) {
    const sessRank = circuitNameRank({ ...session, wide: true });
    assert.ok(sessRank > circuitNameRank({ kind: 'human', armed: true, shown: true, wide: true }));
    assert.ok(sessRank > circuitNameRank({ kind: 'human', armed: false, shown: true, wide: true }));
    assert.ok(sessRank > circuitNameRank({ kind: 'thread', armed: true, shown: true, wide: true }));
  }
  assert.ok(circuitNameRank({ kind: 'human', armed: true, wide: true }) > circuitNameRank({ kind: 'rest', wide: true }));
});

test('wide view collapses armed wakeups and human threads to compact icons and expands on hover, zoom, or Scheduled filter', () => {
  assert.equal(circuitThreadCompact({ kind: 'human', armed: true, wide: false, zoomed: false }), false);
  assert.equal(circuitThreadCompact({ kind: 'human', armed: true, wide: true, zoomed: false }), true);
  assert.equal(circuitThreadCompact({ kind: 'human', armed: false, wide: true, zoomed: false }), true);
  assert.equal(circuitThreadCompact({ kind: 'thread', armed: true, wide: true, zoomed: false }), true);
  assert.equal(circuitThreadCompact({ kind: 'thread', armed: false, wide: true, zoomed: false }), false);
  assert.equal(circuitNamed({ kind: 'thread', radius: 1, armed: true, wide: true }), true);
  assert.equal(circuitNamed({ kind: 'thread', radius: 1, armed: true, scheduledFilter: true }), true);
  assert.equal(circuitThreadCompact({ kind: 'human', armed: true, wide: true, zoomed: false, picked: true }), false);
  assert.equal(circuitThreadCompact({ kind: 'human', armed: true, wide: true, zoomed: true }), false);
  assert.equal(circuitThreadCompact({ kind: 'human', armed: true, wide: true, zoomed: false, scheduledFilter: true }), false);
  assert.equal(circuitThreadCompact({ kind: 'thread', armed: true, wide: true, zoomed: false, scheduledFilter: true }), false);
  assert.equal(circuitThreadCompact({ kind: 'human', armed: false, wide: true, zoomed: false, scheduledFilter: true }), true);
});

test('wide Circuit view compacts small dormant project badges without PLATE_MIN_PX upscaling while keeping small accounts and active projects full-size', () => {
  assert.equal(isSmallDormantProject({ working: 0, n: 1, recent: false }), true);
  assert.equal(isSmallDormantProject({ working: 0, n: 2, recent: false }), true);
  assert.equal(isSmallDormantProject({ working: 0, n: 3, recent: false }), false);
  assert.equal(isSmallDormantProject({ working: 1, n: 1, recent: false }), false);
  assert.equal(isSmallDormantProject({ working: 0, n: 1, recent: true }), false);

  assert.deepEqual(circuitProjectPolicy({ circuit: true, projectCount: 4, zoomed: false, hovered: false, working: 0, n: 1, recent: false }),
    { compact: false, opacityScale: 1 });
  assert.ok(10 >= CIRCUIT_WIDE_PROJECTS);
  assert.deepEqual(circuitProjectPolicy({ circuit: true, projectCount: 10, zoomed: false, hovered: false, working: 1, n: 1, recent: false }),
    { compact: false, opacityScale: 1 });
  assert.deepEqual(circuitProjectPolicy({ circuit: true, projectCount: 10, zoomed: false, hovered: false, working: 0, n: 2, recent: true }),
    { compact: false, opacityScale: 1 });
  assert.deepEqual(circuitProjectPolicy({ circuit: true, projectCount: 10, zoomed: false, hovered: false, working: 0, n: 2, recent: false }),
    { compact: true, opacityScale: CIRCUIT_DORMANT_PLATE_OPACITY });
  assert.deepEqual(circuitProjectPolicy({ circuit: true, projectCount: 10, zoomed: false, hovered: true, working: 0, n: 2, recent: false }),
    { compact: false, opacityScale: 1 });
  assert.deepEqual(circuitProjectPolicy({ circuit: true, projectCount: 10, zoomed: true, hovered: false, working: 0, n: 2, recent: false }),
    { compact: false, opacityScale: 1 });
  assert.deepEqual(circuitProjectPolicy({ circuit: false, projectCount: 12, zoomed: false, hovered: false, working: 0, n: 1, recent: false }),
    { compact: false, opacityScale: 1 });

  assert.equal(circuitPlateScale(8, 20, false), 2.5);
  assert.equal(circuitPlateScale(8, 20, true), 1);
  assert.equal(circuitPlateScale(16, 20, true), CIRCUIT_DORMANT_PLATE_MAX_PX / 16);
});
