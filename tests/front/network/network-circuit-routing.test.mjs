
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ROUND, clearSpot, hourMessages, lengthOf, pieceOf, ribbonOf, trackRouter, trackWidth, waysOf } from '../../../web/js/network/network-circuit-routing-pure.ts';

const tower = (id, x, z, repo = 'atlas') => ({ id, x, z, repo, r: 12 });
const TOWERS = [tower('a', -150, 0), tower('b', 150, 40), tower('c', 0, 160), tower('d', 0, 10), tower('far', 900, 0, 'beta')];
const PLOTS = [{ repo: 'atlas', x: 0, z: 0, R: 220 }, { repo: 'other', x: 520, z: 0, R: 150 }, { repo: 'beta', x: 900, z: 0, R: 80 }];
const laidAll = (nets, kept, towers = TOWERS) => { const r = trackRouter(towers, PLOTS, nets, kept); assert.equal(r.lay(), true); return r.board; };
// First and last segments connect the grid to exact tower/pad centers, so exclude them from 45-degree slant checks.
const slants = (points) => points.slice(2, -1).map((p, i) => Math.atan2(p.z - points[i + 1].z, p.x - points[i + 1].x) / (Math.PI / 4));

test('a thread of two is one track from tower to tower, around the tower between them', () => {
  const { tracks, pad } = laidAll([{ id: 't', ends: ['a', 'b'] }]).get('t');
  assert.equal(tracks.length, 1);
  assert.equal(pad, null);
  const { points } = tracks[0];
  assert.deepEqual([points[0].x, points.at(-1).x], [-150, 150]);
  for (const s of slants(points)) assert.ok(Math.abs(s - Math.round(s)) < 1e-6, 'straight or at 45 degrees');
  for (let k = 0; k <= 60; k++) {
    const [p] = pieceOf(points, k / 60, 1);
    if (p) assert.ok(Math.hypot(p.x - 0, p.z - 10) > 12, 'not under the tower it does not concern');
  }
});

test('a thread of three or more meets on a pad, one track each', () => {
  const laid = laidAll([{ id: 't', ends: ['a', 'b', 'c'] }]).get('t');
  assert.equal(laid.tracks.length, 3);
  for (const t of laid.tracks) assert.deepEqual(t.points.at(-1), laid.pad);
  const { hub, ways } = waysOf(laid, ['a', 'b', 'c']);
  assert.deepEqual(hub, laid.pad);
  assert.deepEqual([...ways.keys()].sort(), ['a', 'b', 'c']);
});

test('every thread with two placed ends is laid, the others are not', () => {
  const board = laidAll([{ id: 't1', ends: ['a', 'b'] }, { id: 't2', ends: ['a', 'b'] }, { id: 't3', ends: ['a', 'gone'] }, { id: 't4', ends: ['c', 'c'] }]);
  assert.deepEqual([...board.keys()].sort(), ['t1', 't2']);
  assert.notDeepEqual(board.get('t1').tracks[0].points, board.get('t2').tracks[0].points, 'side by side, not one over the other');
});

test('a track goes around the ground of a project it does not concern', () => {
  const { points } = laidAll([{ id: 't', ends: ['b', 'far'] }]).get('t').tracks[0];
  for (let k = 0; k <= 200; k++) {
    const [p] = pieceOf(points, k / 200, 1);
    if (p) assert.ok(Math.hypot(p.x - 520, p.z) > 145);
  }
});

test('a track keeps its bed while its ends stay, and moves with them', () => {
  const nets = [{ id: 't1', ends: ['a', 'b'] }, { id: 't2', ends: ['a', 'c'] }];
  const first = laidAll(nets), more = laidAll([{ id: 't0', ends: ['d', 'c'] }, ...nets], first);
  assert.equal(more.get('t1'), first.get('t1'));
  assert.equal(more.get('t2'), first.get('t2'));
  const moved = laidAll(nets, first, TOWERS.map((t) => (t.id === 'c' ? { ...t, x: 60 } : t)));
  assert.equal(moved.get('t1'), first.get('t1'));
  assert.notEqual(moved.get('t2'), first.get('t2'));
});

test('a draft has every track and round, and the board that follows is the one laid at once', () => {
  const nets = [{ id: 't1', ends: ['a', 'b'] }, { id: 't2', ends: ['a', 'c', 'd'] }, { id: 't3', ends: ['b', 'c'] }, { id: 't4', ends: ['a', 'far'] }];
  const router = trackRouter(TOWERS, PLOTS, nets);
  assert.equal(router.fresh, 4);
  assert.equal(router.lay(() => router.drafted), false);
  assert.deepEqual([...router.board.keys()].sort(), ['t1', 't2', 't3', 't4']);
  for (const laid of router.board.values()) assert.ok(laid.pad || laid.spot !== undefined);
  assert.equal(router.lay(), true);
  assert.deepEqual([...router.board].sort(), [...laidAll(nets)].sort());
  assert.equal(trackRouter(TOWERS, PLOTS, nets, router.board).fresh, 0);
});

test('tracks are laid a few at a time', () => {
  const r = trackRouter(TOWERS, PLOTS, [{ id: 't1', ends: ['a', 'b'] }, { id: 't2', ends: ['a', 'c'] }]);
  let calls = 0;
  assert.equal(r.lay(() => calls++ > 0), false);
  assert.equal(r.board.size, 1);
  assert.equal(r.lay(), true);
  assert.equal(r.board.size, 2);
});

test('the ways of the two ends of a track meet at its round', () => {
  const laid = laidAll([{ id: 't', ends: ['a', 'b'] }]).get('t');
  const { hub, ways } = waysOf(laid, ['a', 'b']);
  assert.equal(ways.get('a')[0].x, -150);
  assert.equal(ways.get('b')[0].x, 150);
  for (const way of ways.values()) assert.ok(Math.hypot(way.at(-1).x - hub.x, way.at(-1).z - hub.z) < 1e-6);
  assert.ok(Math.abs(lengthOf(ways.get('a')) - laid.spot * lengthOf(laid.tracks[0].points)) < 1e-6);
});

test('a piece of a way keeps its turns, and a ribbon lies flat', () => {
  const way = [{ x: 0, z: 0 }, { x: 100, z: 0 }, { x: 100, z: 100 }];
  assert.deepEqual(pieceOf(way, 0.25, 0.75), [{ x: 50, z: 0 }, { x: 100, z: 0 }, { x: 100, z: 50 }]);
  const flat = ribbonOf(way, 4, 1.3);
  assert.equal(flat.length, 2 * 18);
  assert.ok(flat.every((v, i) => i % 3 !== 1 || v === 1.3));
  assert.deepEqual(ribbonOf([way[0]], 4, 1.3), []);
});

test('the hour counts the last twelve slices of five minutes live, the slices read in a replay', () => {
  const thread = { recent_series: [9, ...Array(11).fill(0), 1, ...Array(11).fill(0)], series: [5, 2, 3, 4] };
  const w = { bucket_min: 30, recent: { bucket_min: 5 } };
  assert.equal(hourMessages(thread, w, null), 1);
  assert.equal(hourMessages(thread, w, 2), 5);
  assert.equal(hourMessages(null, w, null), 0);
  assert.ok(trackWidth(2) < trackWidth(3) && trackWidth(3) - trackWidth(2) > trackWidth(5) - trackWidth(4), 'less and less');
  assert.ok(trackWidth(1e6) < 11 / Math.SQRT2, 'two tracks side by side do not touch, even slanted');
});

test('a round stands on the clearest part of its track, away from towers and other tracks', () => {
  const track = (id, points) => [id, { sig: '', pad: null, cells: [], tracks: [{ net: id, end: 'a', points }] }];
  const board = new Map([track('t', [{ x: 0, z: 0 }, { x: 400, z: 0 }]), track('u', [{ x: 200, z: -80 }, { x: 200, z: 80 }])]);
  const at = 400 * clearSpot(board.get('t'), board, [{ id: 'k', repo: 'r', x: 130, z: 10, r: 12 }]);
  assert.ok(Math.abs(at - 200) > 2 * ROUND && Math.abs(at - 130) > 12 + ROUND, `stands at ${at}`);
  assert.ok(Math.abs(400 * clearSpot(board.get('t'), new Map([['t', board.get('t')]]), []) - 200) < 20, 'alone: the middle');
});

function scene(seed) {
  let s = seed;
  const rnd = () => (s = (s * 1103515245 + 12345) % 2147483648) / 2147483648, pick = (n) => Math.floor(rnd() * n);
  const plots = [], towers = [];
  for (let p = 0; p < 2 + pick(4); p++) {
    const R = 70 + pick(130), around = p * 2.4, far = p ? 260 + 190 * p : 0;
    const plot = { repo: `p${p}`, x: Math.cos(around) * far, z: Math.sin(around) * far, R };
    plots.push(plot);
    for (let i = 0; i < 3 + pick(12); i++) {
      const angle = rnd() * 2 * Math.PI, out = (rnd() < 0.5 ? 0.97 : rnd()) * R;
      towers.push({ id: `${plot.repo}-${i}`, repo: plot.repo, x: plot.x + Math.cos(angle) * out, z: plot.z + Math.sin(angle) * out, r: 6 + pick(8) });
    }
  }
  const nets = Array.from({ length: towers.length * 2 }, (_, i) => {
    const local = rnd() < 0.8, repo = towers[pick(towers.length)].repo;
    const from = local ? towers.filter((t) => t.repo === repo) : towers;
    return { id: `n${i}`, ends: [...new Set([pick(from.length), pick(from.length), ...(rnd() < 0.3 ? [pick(from.length)] : [])].map((j) => from[j].id))] };
  }).filter((n) => n.ends.length > 1);
  return { towers, plots, nets };
}

function leaving({ towers, plots, nets }, board) {
  const repoOf = new Map(towers.map((t) => [t.id, t.repo])), out = [];
  let inner = 0;
  for (const n of nets) {
    const repos = new Set(n.ends.map((e) => repoOf.get(e)));
    if (repos.size > 1) continue;
    inner++;
    const plot = plots.find((p) => repos.has(p.repo)), laid = board.get(n.id);
    const points = [...laid.tracks.flatMap((t) => [...t.points, ...(t.drawn || [])]), ...(laid.pad ? [laid.pad] : [])];
    if (points.some((p) => Math.hypot(p.x - plot.x, p.z - plot.z) > plot.R + 1e-9)) out.push(n.id);
  }
  return { inner, out };
}

for (const [name, how] of [['direct', {}], ['with trunks and rounds', { trunk: 0.35, rounds: 4 }]]) {
  test(`a track inside one project never leaves its circle, ${name}`, () => {
    let inner = 0;
    for (let seed = 1; seed <= 10; seed++) {
      const made = scene(seed), router = trackRouter(made.towers, made.plots, made.nets, new Map(), how);
      router.lay();
      const read = leaving(made, router.board);
      assert.deepEqual(read.out, [], `scene ${seed}`);
      inner += read.inner;
    }
    assert.ok(inner > 100);
  });
}

test('a kept track that its circle no longer holds is routed again', () => {
  const towers = [{ id: 'a', repo: 'p', x: -80, z: 0, r: 8 }, { id: 'b', repo: 'p', x: 80, z: 0, r: 8 }, { id: 'c', repo: 'p', x: 0, z: 0, r: 30 }];
  const nets = [{ id: 'ab', ends: ['a', 'b'] }], wide = { repo: 'p', x: 0, z: 0, R: 160 };
  const first = trackRouter(towers, [wide], nets);
  first.lay();
  const bent = first.board.get('ab').tracks[0].points;
  const off = Math.max(...bent.map((p) => Math.abs(p.z)));
  assert.ok(off > 0, 'the track goes round the tower in the middle');
  const moved = { repo: 'p', x: 0, z: bent.some((p) => p.z > 0) ? -90 : 90, R: 125 };
  const next = trackRouter(towers, [moved], nets, first.board);
  next.lay();
  assert.equal(next.fresh, 1);
  assert.deepEqual(leaving({ towers, plots: [moved], nets }, next.board).out, []);
  assert.equal(trackRouter(towers, [wide], nets, first.board).fresh, 0);
});

test('a track between two projects still crosses the open ground', () => {
  const towers = [{ id: 'a', repo: 'p', x: 0, z: 0, r: 8 }, { id: 'b', repo: 'q', x: 400, z: 0, r: 8 }];
  const router = trackRouter(towers, [{ repo: 'p', x: 0, z: 0, R: 60 }, { repo: 'q', x: 400, z: 0, R: 60 }], [{ id: 'ab', ends: ['a', 'b'] }]);
  router.lay();
  assert.equal(router.board.get('ab').tracks[0].points.at(-1).x, 400);
  assert.equal(router.board.get('ab').tracks[0].points.length, 2);
});
