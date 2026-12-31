import test from 'node:test';
import assert from 'node:assert/strict';
import {
  CIRCUIT_DORMANT_PLATE_MAX_PX, CIRCUIT_DORMANT_PLATE_OPACITY, CIRCUIT_WIDE_PROJECTS,
  circuitHumanPolicy, circuitNameRank, circuitNamed, circuitNamesCacheHit,
  circuitNamesSnapshotsEqual, circuitOnImage, circuitPlateScale,
  circuitProjectPolicy, circuitSignOpacity, circuitSignPx,
  isSmallDormantProject, nextCircuitNamesDueMs, pinnedShare,
} from '../../../web/js/network/network-circuit-names-pure.ts';
import { framedOn, heldControls, orbitOf, pinchZoom, seenFrom, slidBy, turned, wheelZoom, zoomPlayed, zoomedAbout } from '../../../web/js/network/network-circuit-camera-pure.ts';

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

test('threads and wakeups keep the ranks they had before the wide view, whatever the number of projects', () => {
  assert.deepEqual(['human', 'working', 'rest', 'thread'].map((kind) => circuitNameRank({ kind })), [800, 600, 420, 200]);
  assert.equal(circuitNameRank({ kind: 'thread', shown: true }), 420);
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

function sampleSnapshot() {
  return {
    camera: {
      id: 1,
      fov: 18,
      x: 0,
      y: 800,
      z: 800,
      matrixWorldInverse: { id: 2, elements: [1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1] },
      projectionMatrix: { id: 3, elements: [2, 0, 0, 0, 0, 2, 0, 0, 0, 0, -1, -1, 0, 0, -2, 0] },
    },
    width: 1200,
    height: 800,
    zoneTop: 48,
    zoneBottom: 32,
    hover: null,
    chosen: null,
    sheetSession: null,
    meId: 'h:me',
    light: false,
    lang: 'en',
    circuitAsked: 'null|undefined|1',
    circuitChoseAt: 1000,
    circuitLeftId: 4,
    circuitNear: false,
    plates: [{ g: 10, d: 100, h2: 20, b: 44 }],
    towers: [{
      id: 's:1', hasSess: true, sessState: 'listening', agentType: 'claude-code', sceneState: 'ecoute',
      x: 10, y: 80, z: 20, lit: false, width: 0.4, head: false, rank: 0,
      visible: true, dim: false, signId: 5, motionSign: 'warm',
    }],
    pending: [{
      key: 's:1', elId: 6, hum: false, nx: 400, ny: 250, y: undefined,
      hasNode: true, nodeX: 10, nodeY: 80, nodeZ: 20, sessionId: 1, head: false, rank: 0, width: 0.4,
      invite: false, teammate: false, online: false, humanScaleX: 0,
      near: false, gold: false, ringed: false, circuitRing: false,
      className: 'glabel agent', text: 'Alpha', datasetCircuit: 'rest', datasetTie: undefined,
      datasetSign: 'Warm', overflow: 'hidden', opacity: '', transition: 'opacity .12s',
      transform: 'translate(400px, 240px) translate(-50%, -100%)', shown: true, leftAtMs: undefined,
    }],
  };
}

test('circuitNamesSnapshotsEqual detects every input change and tolerates NaN and missing matrices', () => {
  const base = sampleSnapshot();
  assert.equal(circuitNamesSnapshotsEqual(base, sampleSnapshot()), true);

  const withNaN1 = sampleSnapshot();
  const withNaN2 = sampleSnapshot();
  withNaN1.towers[0].x = NaN;
  withNaN2.towers[0].x = NaN;
  withNaN1.camera.matrixWorldInverse = { id: 9, elements: null };
  withNaN2.camera.matrixWorldInverse = { id: 9, elements: null };
  assert.equal(circuitNamesSnapshotsEqual(withNaN1, withNaN2), true);

  const mutations = [
    (s) => { s.camera.id = 99; },
    (s) => { s.camera.fov = 24; },
    (s) => { s.camera.x = 1; },
    (s) => { s.camera.y = 801; },
    (s) => { s.camera.z = 801; },
    (s) => { s.camera.matrixWorldInverse.id = 99; },
    (s) => { s.camera.matrixWorldInverse.elements[12] = 5; },
    (s) => { s.camera.projectionMatrix.id = 99; },
    (s) => { s.camera.projectionMatrix.elements[0] = 2.5; },
    (s) => { s.width = 1201; },
    (s) => { s.height = 801; },
    (s) => { s.zoneTop = 50; },
    (s) => { s.zoneBottom = 40; },
    (s) => { s.hover = 's:1'; },
    (s) => { s.chosen = 's:1'; },
    (s) => { s.sheetSession = 1; },
    (s) => { s.meId = 'h:other'; },
    (s) => { s.light = true; },
    (s) => { s.lang = 'fr'; },
    (s) => { s.circuitAsked = null; },
    (s) => { s.circuitChoseAt = 1500; },
    (s) => { s.circuitLeftId = 99; },
    (s) => { s.circuitNear = true; },
    (s) => { s.plates.push({ g: 0, d: 10, h2: 0, b: 10 }); },
    (s) => { s.plates[0].g = 11; },
    (s) => { s.plates[0].d = 101; },
    (s) => { s.plates[0].h2 = 21; },
    (s) => { s.plates[0].b = 45; },
    (s) => { s.towers[0].id = 's:2'; },
    (s) => { s.towers[0].hasSess = false; },
    (s) => { s.towers[0].sessState = 'hibernated'; },
    (s) => { s.towers[0].agentType = 'gemini-cli'; },
    (s) => { s.towers[0].sceneState = 'hibernated'; },
    (s) => { s.towers[0].x = 11; },
    (s) => { s.towers[0].y = 81; },
    (s) => { s.towers[0].z = 21; },
    (s) => { s.towers[0].lit = true; },
    (s) => { s.towers[0].width = 0.5; },
    (s) => { s.towers[0].head = true; },
    (s) => { s.towers[0].rank = 2; },
    (s) => { s.towers[0].visible = false; },
    (s) => { s.towers[0].dim = true; },
    (s) => { s.towers[0].signId = 0; },
    (s) => { s.towers[0].motionSign = 'cold'; },
    (s) => { s.pending[0].key = 's:2'; },
    (s) => { s.pending[0].elId = 99; },
    (s) => { s.pending[0].hum = true; },
    (s) => { s.pending[0].nx = 401; },
    (s) => { s.pending[0].ny = 251; },
    (s) => { s.pending[0].y = 200; },
    (s) => { s.pending[0].hasNode = false; },
    (s) => { s.pending[0].nodeX = 11; },
    (s) => { s.pending[0].nodeY = 81; },
    (s) => { s.pending[0].nodeZ = 21; },
    (s) => { s.pending[0].sessionId = 2; },
    (s) => { s.pending[0].head = true; },
    (s) => { s.pending[0].rank = 1; },
    (s) => { s.pending[0].width = 0.6; },
    (s) => { s.pending[0].invite = true; },
    (s) => { s.pending[0].teammate = true; },
    (s) => { s.pending[0].online = true; },
    (s) => { s.pending[0].humanScaleX = 24; },
    (s) => { s.pending[0].near = true; },
    (s) => { s.pending[0].gold = true; },
    (s) => { s.pending[0].ringed = true; },
    (s) => { s.pending[0].circuitRing = true; },
    (s) => { s.pending[0].className = 'glabel agent hovered'; },
    (s) => { s.pending[0].text = 'Beta'; },
    (s) => { s.pending[0].datasetCircuit = 'working'; },
    (s) => { s.pending[0].datasetTie = 'left'; },
    (s) => { s.pending[0].datasetSign = 'Cold'; },
    (s) => { s.pending[0].overflow = 'visible'; },
    (s) => { s.pending[0].opacity = '0'; },
    (s) => { s.pending[0].transition = 'none'; },
    (s) => { s.pending[0].transform = 'translate(0px, 0px)'; },
    (s) => { s.pending[0].shown = false; },
    (s) => { s.pending[0].leftAtMs = 950; },
  ];
  for (let i = 0; i < mutations.length; i++) {
    const mutated = sampleSnapshot();
    mutations[i](mutated);
    assert.equal(circuitNamesSnapshotsEqual(base, mutated), false, `mutation #${i} must invalidate`);
  }
});

test('circuitNamesCacheHit honors nextDueMs and monotonic clock', () => {
  const snap = sampleSnapshot();
  const cache = { snapshot: snap, nextDueMs: 1700, computedAtMs: 1000 };
  assert.equal(circuitNamesCacheHit(null, snap, 1000), false);
  assert.equal(circuitNamesCacheHit(cache, sampleSnapshot(), 999), false, 'clock moving backwards invalidates');
  assert.equal(circuitNamesCacheHit(cache, sampleSnapshot(), 1699), true, 'hit right before nextDueMs');
  assert.equal(circuitNamesCacheHit(cache, sampleSnapshot(), 1700), false, 'expires at nextDueMs');
  assert.equal(circuitNamesCacheHit({ snapshot: snap, nextDueMs: null, computedAtMs: 1000 }, sampleSnapshot(), 999999), true);
});

test('nextCircuitNamesDueMs schedules cooldown return, choose slot, and overlapping shown labels then settles to null', () => {
  const boxA = { x: 100, y: 100, w: 80, h: 20 };
  const boxB = { x: 300, y: 100, w: 80, h: 20 };
  const boxOverlapA = { x: 120, y: 100, w: 80, h: 20 };

  assert.equal(nextCircuitNamesDueMs({
    free: [{ id: 'a', box: boxA, shown: true }, { id: 'b', box: boxOverlapA, shown: false }],
    leftAt: {},
    choseAtMs: 1000,
    choseNow: true,
    nowMs: 1000,
    chooseMs: 350,
  }), null, 'no cooldown and choose ran => quiescent');

  assert.equal(nextCircuitNamesDueMs({
    free: [{ id: 'a', box: boxA, shown: true }, { id: 'b', box: boxB, shown: false }],
    leftAt: { b: 1000 },
    choseAtMs: 1200,
    choseNow: false,
    nowMs: 1200,
    chooseMs: 350,
  }), 1700, 'hidden name waits for return cooldown (1000 + 700 > 1200 + 350)');

  assert.equal(nextCircuitNamesDueMs({
    free: [{ id: 'a', box: boxA, shown: true }, { id: 'b', box: boxB, shown: false }],
    leftAt: { b: 1000 },
    choseAtMs: 1600,
    choseNow: true,
    nowMs: 1600,
    chooseMs: 350,
  }), 1950, 'when choose slot is later than cooldown, waits for max(chooseDue, returnDue)');

  assert.equal(nextCircuitNamesDueMs({
    free: [{ id: 'a', box: boxA, shown: true }, { id: 'b', box: boxB, shown: false }],
    leftAt: {},
    choseAtMs: 1000,
    choseNow: false,
    nowMs: 1100,
    chooseMs: 350,
  }), 1350, 'hidden eligible name without cooldown waits for chooseDue when choose did not run');

  assert.equal(nextCircuitNamesDueMs({
    free: [{ id: 'a', box: boxA, shown: true }, { id: 'b', box: boxOverlapA, shown: true }],
    leftAt: {},
    choseAtMs: 1000,
    choseNow: false,
    nowMs: 1050,
    chooseMs: 350,
  }), 1350, 'two overlapping shown labels await chooseDue');

  assert.equal(nextCircuitNamesDueMs({
    free: [{ id: 'a', box: boxA, shown: true }, { id: 'b', box: boxB, shown: true }],
    leftAt: {},
    choseAtMs: 1000,
    choseNow: false,
    nowMs: 1050,
    chooseMs: 350,
  }), null, 'all shown and non-overlapping without cooldown => quiescent');
});
